package compare

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/memory"
)

func TestRowsUpload(t *testing.T) {
	base := time.Now()
	local := map[string]file{"new.txt": {size: 1, modified: base}, "changed.txt": {size: 2, modified: base}, "newer.txt": {size: 1, modified: base.Add(time.Hour)}, "same.txt": {size: 1, modified: base}}
	remoteFiles := map[string]file{"changed.txt": {size: 3, modified: base}, "newer.txt": {size: 1, modified: base}, "same.txt": {size: 1, modified: base}, "only.txt": {size: 1, modified: base}}
	rows := Rows(local, remoteFiles, Options{Direction: domain.DirectionUpload, Criterion: CriterionSizeOrDate}, dateTolerance)
	actions := map[string]string{}
	for _, row := range rows {
		actions[row.RelativePath] = row.Action
	}
	expected := map[string]string{"new.txt": ActionNew, "changed.txt": ActionChanged, "newer.txt": ActionChanged, "same.txt": ActionSame, "only.txt": ActionOnlyDestination}
	for path, action := range expected {
		if actions[path] != action {
			t.Errorf("%s: %s, expected %s", path, actions[path], action)
		}
	}
	sizeOnly := Rows(local, remoteFiles, Options{Direction: domain.DirectionUpload, Criterion: CriterionSize}, dateTolerance)
	for _, row := range sizeOnly {
		if row.RelativePath == "newer.txt" && row.Action != ActionSame {
			t.Error("comparing by size ignores dates")
		}
	}
}

func TestRowsDownloadSwapsSides(t *testing.T) {
	rows := Rows(map[string]file{"local.txt": {size: 1}}, map[string]file{"remote.txt": {size: 1}}, Options{Direction: domain.DirectionDownload}, dateTolerance)
	for _, row := range rows {
		if row.RelativePath == "remote.txt" && row.Action != ActionNew || row.RelativePath == "local.txt" && row.Action != ActionOnlyDestination {
			t.Errorf("%s: %s", row.RelativePath, row.Action)
		}
	}
}

func TestDateTolerance(t *testing.T) {
	base := time.Now()
	local := map[string]file{"a": {size: 1, modified: base.Add(30 * time.Second)}}
	remoteFiles := map[string]file{"a": {size: 1, modified: base}}
	if Rows(local, remoteFiles, Options{Direction: domain.DirectionUpload}, minuteDateTolerance)[0].Action != ActionSame {
		t.Error("within a minute is the same with minute precision")
	}
	if Rows(local, remoteFiles, Options{Direction: domain.DirectionUpload}, dateTolerance)[0].Action != ActionChanged {
		t.Error("30 s is a change with second precision")
	}
}

type fakePorts struct {
	server  *memory.FileSystem
	queued  [][2]string
	deleted []string
}

func (ports *fakePorts) Open(ctx context.Context, _ string) (remote.FileSystem, func(), error) {
	fileSystem, err := ports.server.Dialer().Dial(ctx, domain.Connection{}, remote.Environment{})
	return fileSystem, func() {}, err
}

func (ports *fakePorts) Queue(_ string, _ string, pairs [][2]string) (string, error) {
	ports.queued = pairs
	return "batch", nil
}

func (ports *fakePorts) Delete(_ string, paths []string) (string, error) {
	ports.deleted = paths
	return "operation", nil
}

type discard struct{}

func (discard) Publish(string, any) {}

func TestCompareAndApply(t *testing.T) {
	localRoot := t.TempDir()
	for name, content := range map[string]string{"new.txt": "n", "sub/same.txt": "s", ".DS_Store": "junk"} {
		path := filepath.Join(localRoot, filepath.FromSlash(name))
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, []byte(content), 0o644)
	}
	sameTime := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(localRoot, "sub", "same.txt"), sameTime, sameTime)
	server := memory.New()
	server.Put("/site/sub/same.txt", []byte("s"), sameTime)
	server.Put("/site/old.txt", []byte("o"), sameTime)
	ports := &fakePorts{server: server}
	service := NewService(ports, discard{})
	comparison, err := service.Compare("session", localRoot, "/site", Options{Direction: domain.DirectionUpload, SkipPatterns: []string{".DS_Store"}})
	if err != nil {
		t.Fatal(err)
	}
	if comparison.Compared != 3 {
		t.Fatalf("compared %d rows: %+v", comparison.Compared, comparison.Rows)
	}
	result, err := service.Apply(comparison.ID, []string{"new.txt", "old.txt", "sub/same.txt"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Queued != 1 || len(ports.queued) != 1 || ports.queued[0][1] != "/site/new.txt" {
		t.Fatalf("queued %v", ports.queued)
	}
	if result.Deleted != 1 || ports.deleted[0] != "/site/old.txt" {
		t.Fatalf("deleted %v", ports.deleted)
	}
	if _, err := service.Apply("unknown", nil, false); err == nil {
		t.Fatal("an unknown comparison is refused")
	}
}
