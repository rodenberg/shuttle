// Package secrets keeps credentials, such as passwords and access keys, out
// of the database: in the macOS Keychain, in Windows Credential Manager, or
// on Linux in files only the user can read.
package secrets

// serviceName groups the secrets of the application in the Keychain and in
// Credential Manager.
const serviceName = "shuttle"

// Store reads and writes secrets by name.
type Store interface {
	// Get returns the secret and whether it exists.
	Get(name string) (string, bool, error)
	// Set stores the secret, replacing any previous value.
	Set(name string, value string) error
	// Delete removes the secret; a missing secret is not an error.
	Delete(name string) error
}
