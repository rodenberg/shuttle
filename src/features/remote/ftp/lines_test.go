package ftp

import (
	"testing"
	"time"

	ftplibrary "github.com/jlaffaye/ftp"

	"shuttle/src/domain"
)

func TestParseUnixLine(t *testing.T) {
	cases := []struct {
		line   string
		name   string
		detail lineDetails
		ok     bool
	}{
		{"-rw-r--r--   1 deploy www   4210 Dec 16 18:04 index.html", "index.html", lineDetails{permissions: "-rw-r--r--", owner: "deploy", group: "www"}, true},
		{"drwxr-xr-x   2 deploy www   4096 Dec 16 18:04 assets", "assets", lineDetails{permissions: "drwxr-xr-x", owner: "deploy", group: "www"}, true},
		{"lrwxrwxrwx   1 root   root    11 Jan  2  2024 current -> releases/42", "current", lineDetails{permissions: "lrwxrwxrwx", owner: "root", group: "root", link: true, linkTarget: "releases/42"}, true},
		{"-rw-r--r--+  1 deploy www    12 Dec 16 18:04 with acl.txt", "with acl.txt", lineDetails{permissions: "-rw-r--r--", owner: "deploy", group: "www"}, true},
		{"-rw-r--r--   1 deploy www    12 Dec 16 18:04 two  spaces.txt", "two  spaces.txt", lineDetails{permissions: "-rw-r--r--", owner: "deploy", group: "www"}, true},
		{"crw-rw-rw-   1 root   root    0 Dec 16 18:04 null", "null", lineDetails{permissions: "crw-rw-rw-", owner: "root", group: "root"}, true},
		{"12-16-26  06:04PM       <DIR>          assets", "", lineDetails{}, false},
		{"type=file;size=3; a.txt", "", lineDetails{}, false},
		{"-rw-r--r-- 1 deploy", "", lineDetails{}, false},
	}
	for _, current := range cases {
		name, detail, ok := parseUnixLine(current.line)
		if ok != current.ok || name != current.name || detail != current.detail {
			t.Errorf("%q gave %q %+v %v, expected %q %+v %v", current.line, name, detail, ok, current.name, current.detail, current.ok)
		}
	}
}

func TestParseMachineLine(t *testing.T) {
	cases := []struct {
		line   string
		name   string
		detail lineDetails
		ok     bool
	}{
		{"type=file;size=3;modify=20261216180400;UNIX.mode=0644;UNIX.owner=deploy;UNIX.group=www; a.txt", "a.txt", lineDetails{permissions: "-rw-r--r--", owner: "deploy", group: "www"}, true},
		{"Type=dir;Modify=20261216180400;UNIX.mode=0755; my folder", "my folder", lineDetails{permissions: "drwxr-xr-x"}, true},
		{"type=OS.unix=slink:/var/www/releases/42;UNIX.mode=0777; current", "current", lineDetails{permissions: "lrwxrwxrwx", link: true, linkTarget: "/var/www/releases/42"}, true},
		{"type=file;UNIX.uid=1000;UNIX.gid=1000; numeric", "numeric", lineDetails{owner: "1000", group: "1000"}, true},
		{"type=cdir;modify=20261216180400; .", ".", lineDetails{}, true},
		{"-rw-r--r--   1 deploy www   4210 Dec 16 18:04 index.html", "", lineDetails{}, false},
	}
	for _, current := range cases {
		name, detail, ok := parseMachineLine(current.line)
		if ok != current.ok || name != current.name || detail != current.detail {
			t.Errorf("%q gave %q %+v %v, expected %q %+v %v", current.line, name, detail, ok, current.name, current.detail, current.ok)
		}
	}
}

func TestParseDetailsSkipsWindowsLines(t *testing.T) {
	details := parseDetails([]string{
		"12-16-26  06:04PM       <DIR>          assets",
		"12-16-26  06:04PM                 4210 index.html",
		"-rw-r--r--   1 deploy www   4210 Dec 16 18:04 robots.txt",
	})
	if len(details) != 1 || details["robots.txt"].permissions != "-rw-r--r--" {
		t.Fatalf("details: %+v", details)
	}
}

func TestConvertMergesLineDetails(t *testing.T) {
	fileSystem := &FileSystem{}
	modified := time.Date(2026, 12, 16, 18, 4, 0, 0, time.UTC)
	cases := []struct {
		name     string
		library  ftplibrary.Entry
		detail   lineDetails
		expected domain.Entry
	}{
		{
			"windows file without details",
			ftplibrary.Entry{Name: "index.html", Type: ftplibrary.EntryTypeFile, Size: 4210, Time: modified},
			lineDetails{},
			domain.Entry{Name: "index.html", Path: "/site/index.html", Kind: domain.EntryFile, Size: 4210, ModifiedAt: modified},
		},
		{
			"unix folder with permissions",
			ftplibrary.Entry{Name: ".config", Type: ftplibrary.EntryTypeFolder, Size: 4096, Time: modified},
			lineDetails{permissions: "drwx------", owner: "deploy", group: "www"},
			domain.Entry{Name: ".config", Path: "/site/.config", Kind: domain.EntryFolder, ModifiedAt: modified, Permissions: "drwx------", Owner: "deploy", Group: "www", Hidden: true},
		},
		{
			"machine listing link the library saw as a file",
			ftplibrary.Entry{Name: "current", Type: ftplibrary.EntryTypeFile, Time: modified},
			lineDetails{link: true, linkTarget: "/releases/42"},
			domain.Entry{Name: "current", Path: "/site/current", Kind: domain.EntryLink, ModifiedAt: modified, LinkTarget: "/releases/42"},
		},
	}
	for _, current := range cases {
		library := current.library
		if got := fileSystem.convert("/site", &library, current.detail); got != current.expected {
			t.Errorf("%s: got %+v, expected %+v", current.name, got, current.expected)
		}
	}
}

func TestPermissionText(t *testing.T) {
	cases := []struct {
		mode     uint32
		kind     byte
		expected string
	}{
		{0o644, '-', "-rw-r--r--"},
		{0o755, 'd', "drwxr-xr-x"},
		{0o700, '-', "-rwx------"},
		{0o777, 'l', "lrwxrwxrwx"},
		{0, '-', "----------"},
	}
	for _, current := range cases {
		if got := permissionText(current.mode, current.kind); got != current.expected {
			t.Errorf("%o %c gave %q, expected %q", current.mode, current.kind, got, current.expected)
		}
	}
}
