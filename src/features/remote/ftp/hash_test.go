package ftp

import (
	"testing"

	"shuttle/src/domain"
)

func TestHashCommandFromFeatures(t *testing.T) {
	cases := []struct {
		features  features
		algorithm string
		expected  string
	}{
		{features{"XSHA256": ""}, "sha256", "XSHA256"},
		{features{"XMD5": ""}, "MD5", "XMD5"},
		{features{"HASH": "SHA-1;SHA-256*;MD5"}, "sha256", "HASH"},
		{features{"HASH": "SHA-1;SHA-256*;MD5"}, "md5", "HASH"},
		{features{"HASH": "SHA-1"}, "sha256", ""},
		{features{"XSHA256": "", "HASH": "SHA-256"}, "sha256", "XSHA256"},
		{features{}, "sha256", ""},
		{features{"HASH": "SHA-256"}, "crc32", ""},
	}
	for _, current := range cases {
		fileSystem := &FileSystem{features: current.features}
		if got := fileSystem.hashCommand(current.algorithm); got != current.expected {
			t.Errorf("%v %s gave %q, expected %q", current.features, current.algorithm, got, current.expected)
		}
	}
}

func TestFindDigest(t *testing.T) {
	const sha256Digest = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	const md5Digest = "900150983cd24fb0d6963f7d28e17f72"
	cases := []struct {
		message  string
		length   int
		expected string
	}{
		{"SHA-256 0-2 " + sha256Digest + " /file.txt", 64, sha256Digest},
		{sha256Digest, 64, sha256Digest},
		{"/file.txt " + "900150983CD24FB0D6963F7D28E17F72", 32, md5Digest},
		{"Checksum not available", 32, ""},
		{"SHA-256 " + md5Digest, 64, ""},
	}
	for _, current := range cases {
		if got := findDigest(current.message, current.length); got != current.expected {
			t.Errorf("%q gave %q, expected %q", current.message, got, current.expected)
		}
	}
}

func TestReadFeaturesFromServer(t *testing.T) {
	port := startServer(t, serverOptions{})
	fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(savedPassword(), nil, nil))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	found := fileSystem.(*FileSystem).features
	// ftpserverlib lists its HASH algorithms without the HASH name, so only
	// the X commands are recognized; "These are my features" is the first
	// line of the reply, not a feature.
	if !found.has("MLST") || !found.has("XSHA256") || !found.has("REST") || found.has("THESE") || len(found) == 0 {
		t.Fatalf("features read: %v", found)
	}
	if !fileSystem.Capabilities().Checksums {
		t.Fatal("a server with XSHA256 must report checksums")
	}
}
