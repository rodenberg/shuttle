//go:build windows

package secrets

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credentialTypeGeneric    = 1
	credentialPersistMachine = 2
	credentialLibrary        = "advapi32.dll"
)

var (
	advapi32         = windows.NewLazySystemDLL(credentialLibrary)
	procCredReadW    = advapi32.NewProc("CredReadW")
	procCredWriteW   = advapi32.NewProc("CredWriteW")
	procCredDeleteW  = advapi32.NewProc("CredDeleteW")
	procCredFree     = advapi32.NewProc("CredFree")
	errNotFound      = windows.ERROR_NOT_FOUND
	errUnknownResult = errors.New("unknown error")
)

// credential is the CREDENTIALW structure of the Windows API.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// credentialManager keeps each secret as a generic credential of the
// current user, encrypted by Windows for that user and kept on this
// computer only.
type credentialManager struct{}

// NewStore returns the Credential Manager store. Secrets an older version
// kept in files under the directory move into it when first read.
func NewStore(directory string) Store {
	return migratingStore{primary: credentialManager{}, legacy: newFileStore(directory)}
}

func (credentialManager) Get(name string) (string, bool, error) {
	first, comment, found, err := readCredential(credentialTarget(name, 1))
	if err != nil {
		return "", false, fmt.Errorf("reading %s from Credential Manager: %w", name, err)
	}
	if !found {
		return "", false, nil
	}
	value := first
	for part := 2; part <= partsOf(comment); part++ {
		next, _, found, err := readCredential(credentialTarget(name, part))
		if err != nil || !found {
			return "", false, fmt.Errorf("reading part %d of %s from Credential Manager: %w", part, name, orMissing(err))
		}
		value = append(value, next...)
	}
	return string(value), true, nil
}

func (store credentialManager) Set(name string, value string) error {
	// A shorter value leaves no stale parts behind.
	if err := store.deleteParts(name, 2); err != nil {
		return err
	}
	parts := splitSecret([]byte(value), maximumCredentialSize)
	for index, part := range parts {
		comment := ""
		if index == 0 {
			comment = partsComment(len(parts))
		}
		if err := writeCredential(credentialTarget(name, index+1), name, comment, part); err != nil {
			return fmt.Errorf("saving %s in Credential Manager: %w", name, err)
		}
	}
	return nil
}

func (store credentialManager) Delete(name string) error {
	if err := store.deleteParts(name, 2); err != nil {
		return err
	}
	if err := deleteCredential(credentialTarget(name, 1)); err != nil {
		return fmt.Errorf("removing %s from Credential Manager: %w", name, err)
	}
	return nil
}

// deleteParts removes the parts of a stored secret from the given one on.
func (credentialManager) deleteParts(name string, from int) error {
	_, comment, found, err := readCredential(credentialTarget(name, 1))
	if err != nil {
		return fmt.Errorf("reading %s from Credential Manager: %w", name, err)
	}
	if !found {
		return nil
	}
	for part := from; part <= partsOf(comment); part++ {
		if err := deleteCredential(credentialTarget(name, part)); err != nil {
			return fmt.Errorf("removing part %d of %s from Credential Manager: %w", part, name, err)
		}
	}
	return nil
}

func readCredential(target string) ([]byte, string, bool, error) {
	targetName, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, "", false, err
	}
	var stored *credential
	result, _, callErr := procCredReadW.Call(uintptr(unsafe.Pointer(targetName)), credentialTypeGeneric, 0, uintptr(unsafe.Pointer(&stored)))
	if result == 0 {
		if errors.Is(callErr, errNotFound) {
			return nil, "", false, nil
		}
		return nil, "", false, callError(callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(stored)))
	value := make([]byte, stored.CredentialBlobSize)
	if stored.CredentialBlobSize > 0 {
		copy(value, unsafe.Slice(stored.CredentialBlob, stored.CredentialBlobSize))
	}
	return value, windows.UTF16PtrToString(stored.Comment), true, nil
}

func writeCredential(target string, name string, comment string, value []byte) error {
	targetName, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	userName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	written := credential{
		Type:               credentialTypeGeneric,
		TargetName:         targetName,
		CredentialBlobSize: uint32(len(value)),
		Persist:            credentialPersistMachine,
		UserName:           userName,
	}
	if comment != "" {
		if written.Comment, err = windows.UTF16PtrFromString(comment); err != nil {
			return err
		}
	}
	if len(value) > 0 {
		written.CredentialBlob = &value[0]
	}
	result, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&written)), 0)
	if result == 0 {
		return callError(callErr)
	}
	return nil
}

func deleteCredential(target string) error {
	targetName, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	result, _, callErr := procCredDeleteW.Call(uintptr(unsafe.Pointer(targetName)), credentialTypeGeneric, 0)
	if result == 0 && !errors.Is(callErr, errNotFound) {
		return callError(callErr)
	}
	return nil
}

// callError keeps the error of a failed call, which is never nil but can be
// the zero errno.
func callError(err error) error {
	var errno windows.Errno
	if err == nil || (errors.As(err, &errno) && errno == 0) {
		return errUnknownResult
	}
	return err
}

func orMissing(err error) error {
	if err == nil {
		return errors.New("the part is missing")
	}
	return err
}
