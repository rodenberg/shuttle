package ftp

import (
	"testing"

	"shuttle/src/shared/failures"
)

func TestNewNameEncoding(t *testing.T) {
	for _, name := range []string{"", "utf-8", "UTF8", " utf-8 "} {
		conversion, err := newNameEncoding(name)
		if err != nil || conversion != nil {
			t.Errorf("%q gave %v, %v; expected no conversion", name, conversion, err)
		}
	}
	for _, name := range []string{"latin1", "ISO-8859-1", "windows-1252", "cp1252", "iso-8859-15", "Shift_JIS"} {
		conversion, err := newNameEncoding(name)
		if err != nil || conversion == nil {
			t.Errorf("%q gave %v, %v; expected a conversion", name, conversion, err)
		}
	}
	if _, err := newNameEncoding("klingon-1"); !failures.Is(err, failures.KindInvalidInput) {
		t.Errorf("an unknown encoding gave %v", err)
	}
}

func TestLatin1NamesRoundTrip(t *testing.T) {
	conversion, err := newNameEncoding("latin1")
	if err != nil {
		t.Fatal(err)
	}
	name := "/données/café.txt"
	onServer := conversion.toServer(name)
	if onServer == name || len(onServer) != len("/donnees/cafe.txt") {
		t.Fatalf("latin1 bytes are %q", onServer)
	}
	if onServer[len("/donn")] != 0xe9 {
		t.Fatalf("é is %x in latin1, expected e9", onServer[len("/donn")])
	}
	if back := conversion.fromServer(onServer); back != name {
		t.Fatalf("round trip gave %q", back)
	}
}

func TestUTF8NeedsNoConversion(t *testing.T) {
	var conversion *nameEncoding
	if conversion.toServer("/日本語") != "/日本語" || conversion.fromServer("é") != "é" {
		t.Fatal("a nil conversion changed a name")
	}
}
