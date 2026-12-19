package ftp

import (
	"slices"
	"testing"

	"shuttle/src/features/remote"
)

func TestProtocolLoggerSortsAndMasksLines(t *testing.T) {
	recorder := &recordingLogger{}
	logger := newProtocolLogger(recorder)
	writes := []string{
		"220-Welcome to\r\n220 the server\r\n",
		"USER bob\r\n",
		"331 Password required\r\n",
		"PA", "SS hunter2\r", "\n",
		"230 Logged in\r\n",
		"211-Features:\r\n MLST type*;size*;\r\n211 End\r\n",
	}
	for _, write := range writes {
		if _, err := logger.Write([]byte(write)); err != nil {
			t.Fatal(err)
		}
	}
	expected := []string{
		remote.LogIn + " 220-Welcome to",
		remote.LogIn + " 220 the server",
		remote.LogOut + " USER bob",
		remote.LogIn + " 331 Password required",
		remote.LogOut + " " + maskedPassword,
		remote.LogIn + " 230 Logged in",
		remote.LogIn + " 211-Features:",
		remote.LogIn + "  MLST type*;size*;",
		remote.LogIn + " 211 End",
	}
	if got := recorder.all(); !slices.Equal(got, expected) {
		t.Fatalf("lines:\n%q\nexpected:\n%q", got, expected)
	}
	if banner := logger.bannerText(); banner != "Welcome to\nthe server" {
		t.Fatalf("banner %q", banner)
	}
}

func TestProtocolLoggerCapturesListingLines(t *testing.T) {
	recorder := &recordingLogger{}
	logger := newProtocolLogger(recorder)
	logger.startCapture()
	for _, write := range []string{
		"MLSD /site\r\n",
		"150 Opening data connection\r\n",
		"type=file;size=3;UNIX.mode=0644; a.txt\r\n",
		"-rw-r--r--   1 deploy www   4210 Dec 16 18:04 index.html\r\n",
		"226 Transfer complete\r\n",
	} {
		_, _ = logger.Write([]byte(write))
	}
	captured := logger.stopCapture()
	if !slices.Equal(captured, []string{"type=file;size=3;UNIX.mode=0644; a.txt", "-rw-r--r--   1 deploy www   4210 Dec 16 18:04 index.html"}) {
		t.Fatalf("captured %q", captured)
	}
	expected := []string{remote.LogOut + " MLSD /site", remote.LogIn + " 150 Opening data connection", remote.LogIn + " 226 Transfer complete"}
	if got := recorder.all(); !slices.Equal(got, expected) {
		t.Fatalf("logged %q", got)
	}
}
