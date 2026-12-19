package s3

import (
	"context"
	"fmt"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/remotetest"
	"shuttle/src/shared/failures"
)

func TestConformanceWithBucket(t *testing.T) {
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		server := newFakeServer(t)
		return dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO)), "/conformance"
	}, remotetest.Options{NoResume: true})
}

func TestConformanceWithoutBucket(t *testing.T) {
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		server := newFakeServer(t)
		return dialTest(t, testConnection(server.URL, "", domain.ProviderMinIO)), "/" + testBucket + "/conformance"
	}, remotetest.Options{NoResume: true})
}

func TestRootListsBuckets(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, "", domain.ProviderMinIO))
	listing, err := fileSystem.List(testContext(t), "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != 2 {
		t.Fatalf("root lists %+v", listing.Entries)
	}
	for _, entry := range listing.Entries {
		if entry.Kind != domain.EntryBucket || entry.Path != "/"+entry.Name {
			t.Fatalf("bucket entry %+v", entry)
		}
	}
	if !fileSystem.Capabilities().Buckets {
		t.Fatal("a connection without bucket must list buckets")
	}
	withBucket := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	if withBucket.Capabilities().Buckets {
		t.Fatal("a connection with a bucket never lists buckets")
	}
}

func TestListPagesAndFolders(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	previous := listPageSize
	listPageSize = 3
	t.Cleanup(func() { listPageSize = previous })

	if err := fileSystem.MakeFolder(testContext(t), "/many"); err != nil {
		t.Fatal(err)
	}
	const fileCount = 7
	for index := range fileCount {
		put(t, fileSystem, fmt.Sprintf("/many/file-%02d.txt", index), []byte("x"), remote.WriteOptions{})
	}
	if err := fileSystem.MakeFolder(testContext(t), "/many/sub"); err != nil {
		t.Fatal(err)
	}

	pages := 0
	entries := []domain.Entry{}
	token := ""
	for {
		listing, err := fileSystem.List(testContext(t), "/many", token)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		entries = append(entries, listing.Entries...)
		if listing.NextToken == "" {
			break
		}
		token = listing.NextToken
	}
	if pages < 2 {
		t.Fatalf("expected several pages, got %d", pages)
	}
	files, folders := 0, 0
	for _, entry := range entries {
		switch entry.Kind {
		case domain.EntryFile:
			files++
		case domain.EntryFolder:
			folders++
			if entry.Name != "sub" || entry.Path != "/many/sub" {
				t.Fatalf("folder entry %+v", entry)
			}
		}
		if entry.Name == "" || entry.Name == "many" {
			t.Fatalf("the folder marker is listed: %+v", entry)
		}
	}
	if files != fileCount || folders != 1 {
		t.Fatalf("listed %d files and %d folders", files, folders)
	}
}

func TestKeyWithTrailingSlashAndDataIsAFile(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	put(t, fileSystem, "/odd/", []byte("data"), remote.WriteOptions{})
	listing, err := fileSystem.List(testContext(t), "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != 1 || listing.Entries[0].Name != "odd" || listing.Entries[0].Kind != domain.EntryFolder {
		t.Fatalf("the prefix odd/ should list as a folder: %+v", listing.Entries)
	}
	inside, err := fileSystem.List(testContext(t), "/odd", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(inside.Entries) != 1 || inside.Entries[0].Name != "odd/" || inside.Entries[0].Kind != domain.EntryFile || inside.Entries[0].Size != 4 {
		t.Fatalf("inside the prefix the key with data shows as %+v", inside.Entries)
	}
	entry, err := fileSystem.Stat(testContext(t), "/odd/")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Kind != domain.EntryFile || entry.Name != "odd/" || entry.Size != 4 {
		t.Fatalf("a slash-ended key with data is %+v", entry)
	}
}

func TestStatFallsBackToPrefix(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	put(t, fileSystem, "/implicit/inside.txt", []byte("x"), remote.WriteOptions{})
	entry, err := fileSystem.Stat(testContext(t), "/implicit")
	if err != nil || entry.Kind != domain.EntryFolder || entry.Name != "implicit" {
		t.Fatalf("a prefix without marker gave %+v, %v", entry, err)
	}
	if _, err := fileSystem.Stat(testContext(t), "/nothing"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("missing key gave %v", err)
	}
}

func TestModifiedTimeMetadata(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	source := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	put(t, fileSystem, "/dated.txt", []byte("x"), remote.WriteOptions{ModifiedAt: source})
	entry, err := fileSystem.Stat(testContext(t), "/dated.txt")
	if err != nil || !entry.ModifiedAt.Equal(source) {
		t.Fatalf("stat gave %s, %v; expected the source time %s", entry.ModifiedAt, err, source)
	}
	later := source.Add(48 * time.Hour)
	if err := fileSystem.SetModifiedTime(testContext(t), "/dated.txt", later); err != nil {
		t.Fatal(err)
	}
	entry, _ = fileSystem.Stat(testContext(t), "/dated.txt")
	if !entry.ModifiedAt.Equal(later) {
		t.Fatalf("after SetModifiedTime the date is %s", entry.ModifiedAt)
	}
}

func TestReadPastTheEndIsEmpty(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	put(t, fileSystem, "/short.txt", []byte("abc"), remote.WriteOptions{})
	reader, err := fileSystem.OpenRead(context.Background(), "/short.txt", 3)
	if err != nil {
		t.Fatalf("a read at the end gave %v", err)
	}
	reader.Close()
}
