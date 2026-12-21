package secrets

import (
	"errors"
	"testing"
)

// failingStore refuses every write, as a locked Credential Manager would.
type failingStore struct{ *MemoryStore }

func (failingStore) Set(string, string) error { return errors.New("refused") }

func TestMigratingStoreMovesLegacySecrets(t *testing.T) {
	primary, legacy := NewMemoryStore(), NewMemoryStore()
	store := migratingStore{primary: primary, legacy: legacy}
	_ = legacy.Set("old", "secret")

	value, found, err := store.Get("old")
	if err != nil || !found || value != "secret" {
		t.Fatalf("reading an old secret gave %q, %v, %v", value, found, err)
	}
	if moved, found, _ := primary.Get("old"); !found || moved != "secret" {
		t.Fatal("the old secret is not in the primary store")
	}
	if _, found, _ := legacy.Get("old"); found {
		t.Fatal("the old copy is still there")
	}
	if _, found, err := store.Get("missing"); found || err != nil {
		t.Fatalf("a missing secret gave found %v, %v", found, err)
	}
}

func TestMigratingStoreWritesAndDeletesBoth(t *testing.T) {
	primary, legacy := NewMemoryStore(), NewMemoryStore()
	store := migratingStore{primary: primary, legacy: legacy}
	_ = legacy.Set("name", "old")
	if err := store.Set("name", "new"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := legacy.Get("name"); found {
		t.Fatal("saving leaves the old copy behind")
	}
	if value, _, _ := store.Get("name"); value != "new" {
		t.Fatalf("read %q after saving", value)
	}
	_ = legacy.Set("name", "old")
	if err := store.Delete("name"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Get("name"); found {
		t.Fatal("deleting leaves a copy that reads back")
	}
}

func TestMigratingStoreKeepsLegacyWhenTheMoveFails(t *testing.T) {
	legacy := NewMemoryStore()
	store := migratingStore{primary: failingStore{NewMemoryStore()}, legacy: legacy}
	_ = legacy.Set("old", "secret")
	if value, found, err := store.Get("old"); err != nil || !found || value != "secret" {
		t.Fatalf("reading gave %q, %v, %v", value, found, err)
	}
	if _, found, _ := legacy.Get("old"); !found {
		t.Fatal("the old copy is gone although the move failed")
	}
}
