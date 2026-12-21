package secrets

import (
	"bytes"
	"strings"
	"testing"
)

func TestSplitSecret(t *testing.T) {
	short := []byte("password")
	if parts := splitSecret(short, maximumCredentialSize); len(parts) != 1 || !bytes.Equal(parts[0], short) {
		t.Fatalf("a short secret gave %d parts", len(parts))
	}
	if parts := splitSecret(nil, maximumCredentialSize); len(parts) != 1 || len(parts[0]) != 0 {
		t.Fatalf("an empty secret gave %d parts", len(parts))
	}
	exact := bytes.Repeat([]byte("a"), maximumCredentialSize)
	if parts := splitSecret(exact, maximumCredentialSize); len(parts) != 1 {
		t.Fatalf("a secret of the maximum size gave %d parts", len(parts))
	}
	long := []byte(strings.Repeat("0123456789", 600))
	parts := splitSecret(long, maximumCredentialSize)
	if len(parts) != 3 {
		t.Fatalf("6000 bytes gave %d parts, expected 3", len(parts))
	}
	for _, part := range parts {
		if len(part) > maximumCredentialSize {
			t.Fatalf("a part has %d bytes", len(part))
		}
	}
	if joined := bytes.Join(parts, nil); !bytes.Equal(joined, long) {
		t.Fatal("the parts do not join back into the secret")
	}
}

func TestPartsComment(t *testing.T) {
	if partsComment(1) != "" || partsOf("") != 1 {
		t.Fatal("a secret in one part has no comment")
	}
	for _, count := range []int{2, 3, 12} {
		if got := partsOf(partsComment(count)); got != count {
			t.Fatalf("%d parts read back as %d", count, got)
		}
	}
	for _, comment := range []string{"parts:", "parts:x", "parts:0", "parts:-2", "note"} {
		if partsOf(comment) != 1 {
			t.Fatalf("%q reads as more than one part", comment)
		}
	}
}

func TestCredentialTarget(t *testing.T) {
	if got := credentialTarget("connection.a.password", 1); got != "shuttle:connection.a.password" {
		t.Fatalf("the first part is %q", got)
	}
	if got := credentialTarget("connection.a.sessionToken", 3); got != "shuttle:connection.a.sessionToken#3" {
		t.Fatalf("the third part is %q", got)
	}
}
