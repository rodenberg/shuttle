package remote_test

import (
	"context"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/memory"
)

func TestJoinParentBaseClean(t *testing.T) {
	tests := []struct{ got, expected string }{
		{remote.Join("/var", "www", "index.html"), "/var/www/index.html"},
		{remote.Join("/", ".."), "/"},
		{remote.Parent("/var/www"), "/var"},
		{remote.Parent("/var"), "/"},
		{remote.Parent("/"), "/"},
		{remote.Base("/var/www/"), "www"},
		{remote.Base("/"), ""},
		{remote.Clean("var//www/"), "/var/www"},
		{remote.Clean(""), "/"},
	}
	for _, test := range tests {
		if test.got != test.expected {
			t.Errorf("got %q, expected %q", test.got, test.expected)
		}
	}
}

func TestRelative(t *testing.T) {
	if relative, inside := remote.Relative("/a", "/a/b/c"); !inside || relative != "b/c" {
		t.Errorf("inside gave %q %v", relative, inside)
	}
	if relative, inside := remote.Relative("/a", "/a"); !inside || relative != "" {
		t.Errorf("equal gave %q %v", relative, inside)
	}
	if _, inside := remote.Relative("/a", "/ab/c"); inside {
		t.Error("/ab is not inside /a")
	}
	if relative, inside := remote.Relative("/", "/x"); !inside || relative != "x" {
		t.Errorf("root gave %q %v", relative, inside)
	}
}

func TestKeepBothName(t *testing.T) {
	tests := map[string]string{
		"photo.jpg": "photo (2).jpg",
		"archive":   "archive (2)",
		".env":      ".env (2)",
		"a.tar.gz":  "a.tar (2).gz",
	}
	for name, expected := range tests {
		if got := remote.KeepBothName(name, 2); got != expected {
			t.Errorf("%s gave %s, expected %s", name, got, expected)
		}
	}
	if remote.KeepBothName("x", 12) != "x (12)" {
		t.Error("two digit copies")
	}
}

func TestWalkCountAndRemoveAll(t *testing.T) {
	fileSystem := memory.New()
	for _, path := range []string{"/root/a.txt", "/root/sub/b.txt", "/root/sub/deeper/c.txt"} {
		fileSystem.Put(path, []byte("x"), time.Now())
	}
	ctx := context.Background()
	visited := []string{}
	if err := remote.Walk(ctx, fileSystem, "/root", func(entry domain.Entry) (bool, error) {
		visited = append(visited, entry.Path)
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(visited) != 5 {
		t.Fatalf("visited %v", visited)
	}
	if count, err := remote.Count(ctx, fileSystem, "/root", 3); err != nil || count != 3 {
		t.Fatalf("count with a limit gave %d, %v", count, err)
	}
	removed := 0
	if err := remote.RemoveAll(ctx, fileSystem, "/root", true, func(string) { removed++ }); err != nil {
		t.Fatal(err)
	}
	if removed != 6 || len(fileSystem.Paths()) != 1 {
		t.Fatalf("removed %d, left %v", removed, fileSystem.Paths())
	}
}
