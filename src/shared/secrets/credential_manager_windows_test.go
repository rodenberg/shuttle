//go:build windows

package secrets

import (
	"os"
	"strings"
	"testing"
)

// The test writes to the Credential Manager of the user running it, so it
// runs only when asked: SHUTTLE_CREDENTIAL_MANAGER_TEST=1 go test ./src/shared/secrets
func TestCredentialManagerRoundTrip(t *testing.T) {
	if os.Getenv("SHUTTLE_CREDENTIAL_MANAGER_TEST") != "1" {
		t.Skip("set SHUTTLE_CREDENTIAL_MANAGER_TEST=1 to write to Credential Manager")
	}
	store := credentialManager{}
	name := "test." + t.Name()
	t.Cleanup(func() { _ = store.Delete(name) })

	for _, value := range []string{"short", strings.Repeat("token", 1500), "short again", ""} {
		if err := store.Set(name, value); err != nil {
			t.Fatal(err)
		}
		got, found, err := store.Get(name)
		if err != nil || !found || got != value {
			t.Fatalf("a secret of %d bytes read back as %d bytes, %v, %v", len(value), len(got), found, err)
		}
	}
	if _, _, found, _ := readCredential(credentialTarget(name, 2)); found {
		t.Fatal("a shorter secret left a part of the longer one")
	}
	if err := store.Delete(name); err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.Get(name); found || err != nil {
		t.Fatalf("a deleted secret gave found %v, %v", found, err)
	}
	if err := store.Delete(name); err != nil {
		t.Fatalf("deleting twice gave %v", err)
	}
}
