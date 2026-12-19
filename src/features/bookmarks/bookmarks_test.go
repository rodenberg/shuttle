package bookmarks

import (
	"path/filepath"
	"testing"

	"shuttle/src/domain"
	"shuttle/src/shared/database"
)

type discard struct{}

func (discard) Publish(string, any) {}

func newService(t *testing.T) *Service {
	t.Helper()
	connection, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	return NewService(connection, discard{})
}

func TestSaveListDelete(t *testing.T) {
	service := newService(t)
	saved, err := service.Save(domain.Bookmark{Path: "/var/www/current/"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Name != "current" {
		t.Fatalf("default name %q", saved.Name)
	}
	if found, _ := service.IsBookmarked("", "/var/www/current/"); !found {
		t.Fatal("IsBookmarked")
	}
	if err := service.Delete(saved.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := service.Bookmarks(); len(list) != 0 {
		t.Fatal("still listed")
	}
}

func TestMoveRenumbers(t *testing.T) {
	service := newService(t)
	first, _ := service.Save(domain.Bookmark{Name: "a", Path: "/a"})
	_, _ = service.Save(domain.Bookmark{Name: "b", Path: "/b"})
	if err := service.Move(first.ID, 5); err != nil {
		t.Fatal(err)
	}
	list, _ := service.Bookmarks()
	if list[0].Name != "b" || list[1].Name != "a" {
		t.Fatalf("order %v", list)
	}
}
