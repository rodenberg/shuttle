package ftp

import (
	"fmt"
	"net/textproto"
	"reflect"
	"strings"
	"unsafe"

	ftplibrary "github.com/jlaffaye/ftp"

	"shuttle/src/shared/failures"
)

// controlConnectionField is the unexported field of the library's
// ServerConn that holds the control connection (jlaffaye/ftp v0.2.4).
const controlConnectionField = "conn"

// anyReply accepts every reply code.
const anyReply = -1

// errRawUnavailable tells the library changed and raw commands are gone.
var errRawUnavailable = failures.New(failures.KindNotSupported, "This command is not available with this FTP library")

// controlConnection reaches the text connection the library keeps private.
// The library offers no way to send SITE CHMOD, HASH or FEAT itself, and
// this is the only part of the adapter that relies on its internals. The
// caller must hold the operation lock, so the library is between two
// commands.
func controlConnection(connection *ftplibrary.ServerConn) (*textproto.Conn, error) {
	field := reflect.ValueOf(connection).Elem().FieldByName(controlConnectionField)
	if !field.IsValid() || field.Type() != reflect.TypeFor[*textproto.Conn]() {
		return nil, errRawUnavailable
	}
	value := reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Interface()
	textConnection, _ := value.(*textproto.Conn)
	if textConnection == nil {
		return nil, errRawUnavailable
	}
	return textConnection, nil
}

// rawCommand sends one command and reads its reply. Expected is the reply
// code wanted, or anyReply.
func rawCommand(connection *ftplibrary.ServerConn, expected int, format string, arguments ...any) (int, string, error) {
	command := fmt.Sprintf(format, arguments...)
	if strings.ContainsAny(command, "\r\n") {
		return 0, "", failures.New(failures.KindInvalidInput, "A name cannot hold a line break")
	}
	textConnection, err := controlConnection(connection)
	if err != nil {
		return 0, "", err
	}
	if _, err := textConnection.Cmd("%s", command); err != nil {
		return 0, "", err
	}
	return textConnection.ReadResponse(expected)
}

// features are the extensions the server announces in its FEAT reply.
type features map[string]string

// readFeatures asks FEAT. A server without FEAT has no extension.
func readFeatures(connection *ftplibrary.ServerConn) features {
	found := features{}
	code, message, err := rawCommand(connection, anyReply, "FEAT")
	if err != nil || code != ftplibrary.StatusSystem {
		return found
	}
	// The first line is the text after "211-", which some servers start
	// with a space too: it is not a feature.
	lines := strings.Split(message, "\n")
	for _, line := range lines[1:] {
		if !strings.HasPrefix(line, " ") {
			continue
		}
		name, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		found[strings.ToUpper(name)] = value
	}
	return found
}

func (found features) has(name string) bool {
	_, present := found[name]
	return present
}
