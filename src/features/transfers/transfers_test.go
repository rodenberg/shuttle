package transfers

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote/memory"
	"shuttle/src/shared/database"
	"shuttle/src/shared/failures"
)

func TestDecide(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	entry := func(size int64, modified time.Time) domain.Entry {
		return domain.Entry{Size: size, ModifiedAt: modified}
	}
	tests := []struct {
		name            string
		policy          string
		source          domain.Entry
		destination     domain.Entry
		minutePrecision bool
		expected        string
	}{
		{"overwrite", domain.ConflictOverwrite, entry(1, base), entry(1, base), false, actionWrite},
		{"newer source", domain.ConflictOverwriteIfNewer, entry(1, base.Add(time.Minute)), entry(1, base), false, actionWrite},
		{"older source", domain.ConflictOverwriteIfNewer, entry(1, base), entry(1, base.Add(time.Minute)), false, actionSkip},
		{"within two seconds is equal", domain.ConflictOverwriteIfNewer, entry(1, base.Add(time.Second)), entry(1, base), false, actionSkip},
		{"minute precision tolerance", domain.ConflictOverwriteIfNewer, entry(1, base.Add(50*time.Second)), entry(1, base), true, actionSkip},
		{"beyond the minute tolerance", domain.ConflictOverwriteIfNewer, entry(1, base.Add(2*time.Minute)), entry(1, base), true, actionWrite},
		{"size differs", domain.ConflictOverwriteIfSizeDiffers, entry(2, base), entry(1, base), false, actionWrite},
		{"same size", domain.ConflictOverwriteIfSizeDiffers, entry(1, base), entry(1, base), false, actionSkip},
		{"resume a shorter file", domain.ConflictResume, entry(10, base), entry(4, base), false, actionResume},
		{"resume a complete file", domain.ConflictResume, entry(10, base), entry(10, base), false, actionSkip},
		{"resume a longer file", domain.ConflictResume, entry(10, base), entry(12, base), false, actionWrite},
		{"keep both", domain.ConflictKeepBoth, entry(1, base), entry(1, base), false, actionKeepBoth},
		{"skip", domain.ConflictSkip, entry(1, base), entry(1, base), false, actionSkip},
		{"ask", domain.ConflictAsk, entry(1, base), entry(1, base), false, actionAsk},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := decide(test.policy, test.source, test.destination, test.minutePrecision); got != test.expected {
				t.Fatalf("decide gave %s, expected %s", got, test.expected)
			}
		})
	}
}

func TestNewer(t *testing.T) {
	base := time.Now()
	if newer(domain.Entry{ModifiedAt: base.Add(time.Hour)}, domain.Entry{ModifiedAt: base}, false) != "source" {
		t.Fatal("source should be newer")
	}
	if newer(domain.Entry{ModifiedAt: base}, domain.Entry{ModifiedAt: base.Add(time.Hour)}, false) != "destination" {
		t.Fatal("destination should be newer")
	}
	if newer(domain.Entry{ModifiedAt: base}, domain.Entry{ModifiedAt: base.Add(time.Second)}, false) != "same" {
		t.Fatal("a second apart is the same")
	}
}

func TestPickRoundRobinOverBatches(t *testing.T) {
	h := newHarnessOn(t, mustDatabase(t), memory.New(), map[string]string{keyMaximumConcurrent: "4"})
	queued := []row{}
	for index := 0; index < 5; index++ {
		queued = append(queued, row{Transfer: domain.Transfer{ID: "large-" + string(rune('a'+index)), BatchID: "large", SessionID: "one"}})
	}
	queued = append(queued, row{Transfer: domain.Transfer{ID: "small-a", BatchID: "small", SessionID: "one"}})
	picked := h.service.pick(queued, 3)
	identifiers := []string{}
	for _, candidate := range picked {
		identifiers = append(identifiers, candidate.ID)
	}
	if strings.Join(identifiers, ",") != "large-a,small-a,large-b" {
		t.Fatalf("picked %v, expected the small batch served second", identifiers)
	}
}

func TestPickRespectsTheConnectionLimit(t *testing.T) {
	h := newHarnessOn(t, mustDatabase(t), memory.New(), nil)
	h.service.dependencies.Sessions.(*fakeSessions).target.MaximumTransfers = 1
	queued := []row{
		{Transfer: domain.Transfer{ID: "a", BatchID: "batch", SessionID: "one"}},
		{Transfer: domain.Transfer{ID: "b", BatchID: "batch", SessionID: "one"}},
	}
	if picked := h.service.pick(queued, 4); len(picked) != 1 {
		t.Fatalf("picked %d, the connection allows 1", len(picked))
	}
}

func TestUploadFolderSkipsPatternsAndCreatesEmptyFolders(t *testing.T) {
	h := newHarness(t, nil)
	h.writeLocal(t, "site/index.html", "<html>")
	h.writeLocal(t, "site/.DS_Store", "junk")
	h.writeLocal(t, "site/.git/config", "junk")
	h.writeLocal(t, "site/css/app.css", "body{}")
	if err := makeDirectory(filepath.Join(h.local, "site", "empty")); err != nil {
		t.Fatal(err)
	}
	alone := h.writeLocal(t, ".DS_Store", "picked by itself")
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{filepath.Join(h.local, "site"), alone}, RemoteFolder: "/www"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	for _, path := range []string{"/www/site/index.html", "/www/site/css/app.css", "/www/.DS_Store"} {
		if _, found := h.remote.Content(path); !found {
			t.Errorf("%s was not uploaded; server has %v", path, h.remote.Paths())
		}
	}
	for _, path := range []string{"/www/site/.DS_Store", "/www/site/.git/config"} {
		if _, found := h.remote.Content(path); found {
			t.Errorf("%s should have been skipped", path)
		}
	}
	if entry, err := h.remote.Stat(context.Background(), "/www/site/empty"); err != nil || !entry.IsFolder() {
		t.Errorf("the empty folder was not created: %v", err)
	}
	if finished := h.transfersOf(t, domain.TransferFinished); len(finished) != 3 {
		t.Errorf("%d finished, expected 3", len(finished))
	}
}

func TestTransferUnderTemporaryNameAndVerification(t *testing.T) {
	h := newHarness(t, nil)
	local := h.writeLocal(t, "report.csv", "a,b,c")
	h.remote.SetFaults(memory.Faults{RefuseRename: true})
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{local}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	failed := h.transfersOf(t, domain.TransferFailed)
	if len(failed) != 1 || failed[0].FailureKind != string(failures.KindPermissionDenied) {
		t.Fatalf("expected a refused rename to fail the transfer, got %+v", failed)
	}
	if _, found := h.remote.Content("/report.csv.filepart"); !found {
		t.Fatalf("the partial upload should stay under its temporary name: %v", h.remote.Paths())
	}
	if _, found := h.remote.Content("/report.csv"); found {
		t.Fatal("the final name must not hold a file that was never renamed")
	}
	if !strings.Contains(failed[0].FailureDetail, "last line") {
		t.Fatalf("failure detail %q should carry the last protocol lines", failed[0].FailureDetail)
	}

	h.remote.SetFaults(memory.Faults{})
	if err := h.service.Retry(failed[0].ID); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	finished := h.transfersOf(t, domain.TransferFinished)
	if len(finished) != 1 || finished[0].Verification != domain.VerificationSize {
		t.Fatalf("expected a finished transfer checked by size, got %+v", finished)
	}
	if content, _ := h.remote.Content("/report.csv"); string(content) != "a,b,c" {
		t.Fatalf("the server holds %q", content)
	}
}

func TestResumeAfterADroppedConnection(t *testing.T) {
	h := newHarness(t, map[string]string{keyRetryCount: "2"})
	content := strings.Repeat("0123456789", 100_000)
	local := h.writeLocal(t, "big.bin", content)
	h.remote.SetFaults(memory.Faults{FailWriteAfter: 300_000, Times: 1})
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{local}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	finished := h.transfersOf(t, domain.TransferFinished)
	if len(finished) != 1 || finished[0].Attempts != 2 {
		t.Fatalf("expected one finished transfer after a retry, got %+v", finished)
	}
	if got, _ := h.remote.Content("/big.bin"); string(got) != content {
		t.Fatalf("the resumed file has %d bytes, expected %d identical bytes", len(got), len(content))
	}
}

func TestWrongSizeFailsVerificationAfterOneRetry(t *testing.T) {
	h := newHarness(t, map[string]string{keyRetryCount: "5"})
	local := h.writeLocal(t, "file.txt", "content")
	h.remote.SetFaults(memory.Faults{WrongSize: true})
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{local}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	failed := h.transfersOf(t, domain.TransferFailed)
	if len(failed) != 1 || failed[0].FailureKind != string(failures.KindVerificationFailed) || failed[0].Attempts != 2 {
		t.Fatalf("expected a verification failure after 2 attempts, got %+v", failed)
	}
}

func TestWaitBatchWaitsForAWholeFolder(t *testing.T) {
	h := newHarness(t, nil)
	h.remote.Put("/tree/a.txt", []byte("alpha"), time.Now())
	h.remote.Put("/tree/sub/b.txt", []byte("beta"), time.Now())
	batchID, err := h.service.Download(DownloadRequest{SessionID: testSessionID, Targets: []DownloadTarget{{Path: "/tree", IsFolder: true}}, LocalFolder: h.local})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.service.WaitBatch(ctx, batchID); err != nil {
		t.Fatal(err)
	}
	for _, relative := range []string{"tree/a.txt", "tree/sub/b.txt"} {
		if _, err := statFile(filepath.Join(h.local, relative)); err != nil {
			t.Fatalf("%s is not there when WaitBatch returns: %v", relative, err)
		}
	}
}

func TestWaitBatchReportsAFailure(t *testing.T) {
	h := newHarness(t, map[string]string{keyRetryCount: "1"})
	h.remote.Put("/wrong.txt", []byte("alpha"), time.Now())
	h.remote.SetContentMD5("/wrong.txt", "00000000000000000000000000000000")
	batchID, err := h.service.Download(DownloadRequest{SessionID: testSessionID, Targets: []DownloadTarget{{Path: "/wrong.txt"}}, LocalFolder: h.local})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.service.WaitBatch(ctx, batchID); err == nil {
		t.Fatal("a failed batch was reported as done")
	}
}

func TestDownloadChecksTheStatedMD5(t *testing.T) {
	h := newHarness(t, nil)
	h.remote.Put("/right.txt", []byte("alpha"), time.Now())
	h.remote.SetContentMD5("/right.txt", "2C1743A391305FBF367DF8E4F069F9F9")
	if _, err := h.service.Download(DownloadRequest{SessionID: testSessionID, Targets: []DownloadTarget{{Path: "/right.txt"}}, LocalFolder: h.local}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	finished := h.transfersOf(t, domain.TransferFinished)
	if len(finished) != 1 || finished[0].Verification != domain.VerificationChecksum {
		t.Fatalf("expected a checksum-verified download, got %+v", finished)
	}
}

func TestFailedChecksumLeavesNoTemporaryFile(t *testing.T) {
	h := newHarness(t, map[string]string{keyRetryCount: "1"})
	h.remote.Put("/wrong.txt", []byte("alpha"), time.Now())
	h.remote.SetContentMD5("/wrong.txt", "00000000000000000000000000000000")
	if _, err := h.service.Download(DownloadRequest{SessionID: testSessionID, Targets: []DownloadTarget{{Path: "/wrong.txt"}}, LocalFolder: h.local}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	failed := h.transfersOf(t, domain.TransferFailed)
	if len(failed) != 1 || failed[0].FailureKind != string(failures.KindVerificationFailed) {
		t.Fatalf("expected a verification failure, got %+v", failed)
	}
	for _, name := range []string{"wrong.txt.download", "wrong.txt"} {
		if _, err := statFile(filepath.Join(h.local, name)); err == nil {
			t.Fatalf("%s was left behind", name)
		}
	}
}

func TestPermanentFailuresAreNotRetried(t *testing.T) {
	h := newHarness(t, map[string]string{keyRetryCount: "5"})
	local := h.writeLocal(t, "file.txt", "content")
	h.remote.SetFaults(memory.Faults{FailWriteAfter: 2, FailWith: failures.New(failures.KindPermissionDenied, "denied")})
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{local}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	failed := h.transfersOf(t, domain.TransferFailed)
	if len(failed) != 1 || failed[0].Attempts != 1 {
		t.Fatalf("expected one attempt only, got %+v", failed)
	}
}

func TestDownloadPreservesTimes(t *testing.T) {
	h := newHarness(t, nil)
	modified := time.Date(2020, 5, 6, 7, 8, 9, 0, time.UTC)
	h.remote.Put("/data/a.txt", []byte("alpha"), modified)
	h.remote.Put("/data/sub/b.txt", []byte("beta"), modified)
	if _, err := h.service.Download(DownloadRequest{SessionID: testSessionID, Targets: []DownloadTarget{{Path: "/data", IsFolder: true}}, LocalFolder: h.local}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	for relative, expected := range map[string]string{"data/a.txt": "alpha", "data/sub/b.txt": "beta"} {
		path := filepath.Join(h.local, relative)
		content, err := readFile(path)
		if err != nil || content != expected {
			t.Fatalf("%s holds %q (%v)", relative, content, err)
		}
		if information, _ := statFile(path); !information.ModTime().Equal(modified) {
			t.Errorf("%s modified at %s, expected %s", relative, information.ModTime(), modified)
		}
	}
	if _, err := statFile(filepath.Join(h.local, "data", "a.txt.download")); err == nil {
		t.Fatal("the temporary download name was left behind")
	}
}

func TestConflictAskAppliesToTheBatch(t *testing.T) {
	h := newHarness(t, map[string]string{keyMaximumConcurrent: "1"})
	h.prompter.answer = domain.PromptAnswer{Choice: domain.ConflictSkip, ApplyToAll: true}
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		h.remote.Put("/"+name, []byte("old"), time.Now())
	}
	paths := []string{h.writeLocal(t, "a.txt", "new"), h.writeLocal(t, "b.txt", "new"), h.writeLocal(t, "c.txt", "new")}
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: paths, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	if h.prompter.count() != 1 {
		t.Fatalf("asked %d times, expected once for the whole batch", h.prompter.count())
	}
	if skipped := h.transfersOf(t, domain.TransferSkipped); len(skipped) != 3 {
		t.Fatalf("%d skipped, expected 3", len(skipped))
	}
	if content, _ := h.remote.Content("/a.txt"); string(content) != "old" {
		t.Fatal("a skipped file was overwritten")
	}
}

func TestKeepBothNames(t *testing.T) {
	h := newHarness(t, map[string]string{keyUploadConflict: domain.ConflictKeepBoth})
	h.remote.Put("/photo.jpg", []byte("first"), time.Now())
	h.remote.Put("/photo (2).jpg", []byte("second"), time.Now())
	local := h.writeLocal(t, "photo.jpg", "third")
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{local}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	if content, _ := h.remote.Content("/photo (3).jpg"); string(content) != "third" {
		t.Fatalf("expected photo (3).jpg, server has %v", h.remote.Paths())
	}
}

func TestPauseResumeAndCancel(t *testing.T) {
	h := newHarness(t, map[string]string{keyUploadLimit: "100000"})
	local := h.writeLocal(t, "slow.bin", strings.Repeat("x", 400_000))
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{local}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the transfer to run", func() bool { return len(h.transfersOf(t, domain.TransferActive)) == 1 })
	active := h.transfersOf(t, domain.TransferActive)[0]
	if err := h.service.Pause(active.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the transfer to pause", func() bool { return len(h.transfersOf(t, domain.TransferPaused)) == 1 })
	if _, found := h.remote.Content("/slow.bin.filepart"); !found {
		t.Fatal("pause must keep the partial file")
	}
	if err := h.service.SetSpeedLimits(SpeedLimits{}); err != nil {
		t.Fatal(err)
	}
	if err := h.service.Resume(active.ID); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	if content, _ := h.remote.Content("/slow.bin"); len(content) != 400_000 {
		t.Fatalf("resumed file has %d bytes", len(content))
	}

	if err := h.service.SetSpeedLimits(SpeedLimits{Upload: 50_000}); err != nil {
		t.Fatal(err)
	}
	other := h.writeLocal(t, "other.bin", strings.Repeat("y", 400_000))
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{other}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the second transfer to run", func() bool { return len(h.transfersOf(t, domain.TransferActive)) == 1 })
	if err := h.service.Cancel(h.transfersOf(t, domain.TransferActive)[0].ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the transfer to cancel", func() bool { return len(h.transfersOf(t, domain.TransferCanceled)) == 1 })
	if _, found := h.remote.Content("/other.bin.filepart"); found {
		t.Fatal("cancel must remove the partial file")
	}
}

func TestRestartRestoresTheQueuePaused(t *testing.T) {
	connection := mustDatabase(t)
	server := memory.New()
	first := newHarnessOn(t, connection, server, map[string]string{keyUploadLimit: "20000"})
	first.start(t)
	local := first.writeLocal(t, "file.bin", strings.Repeat("z", 200_000))
	if _, err := first.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{local}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the transfer to run", func() bool { return len(first.transfersOf(t, domain.TransferActive)) == 1 })
	first.service.Shutdown()

	second := newHarnessOn(t, connection, server, nil)
	second.start(t)
	summary, err := second.service.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if summary.Restored != 1 || summary.Paused != 1 {
		t.Fatalf("expected one restored paused transfer, got %+v", summary)
	}
	if err := second.service.ResumeAll(); err != nil {
		t.Fatal(err)
	}
	second.settle(t)
	if content, _ := server.Content("/file.bin"); len(content) != 200_000 {
		t.Fatalf("after the restart the file has %d bytes", len(content))
	}
}

func TestBatchFinishedNotifies(t *testing.T) {
	h := newHarness(t, nil)
	paths := []string{h.writeLocal(t, "one.txt", "1"), h.writeLocal(t, "two.txt", "2")}
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: paths, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	waitFor(t, "the batch event", func() bool { return h.events.count(domain.EventBatchFinished) == 1 })
	h.notifier.mutex.Lock()
	defer h.notifier.mutex.Unlock()
	if len(h.notifier.sent) != 1 || h.notifier.sent[0].kind != domain.NotificationBatchFinished || h.notifier.sent[0].title != "2 files uploaded to server" {
		t.Fatalf("notifications %+v", h.notifier.sent)
	}
}

func TestQueuePairsAndWait(t *testing.T) {
	h := newHarness(t, nil)
	local := h.writeLocal(t, "edit.txt", "edited")
	_, identifiers, err := h.service.QueuePairs(PairsRequest{SessionID: testSessionID, Direction: domain.DirectionUpload, Pairs: []Pair{{Source: local, Destination: "/edit.txt"}}, Origin: domain.OriginEdit, Policy: domain.ConflictOverwrite})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	transfer, err := h.service.Wait(ctx, identifiers[0])
	if err != nil || transfer.Status != domain.TransferFinished {
		t.Fatalf("wait gave %+v, %v", transfer, err)
	}
}

func TestClearAndDismiss(t *testing.T) {
	h := newHarness(t, nil)
	local := h.writeLocal(t, "a.txt", "a")
	if _, err := h.service.Upload(UploadRequest{SessionID: testSessionID, LocalPaths: []string{local}, RemoteFolder: "/"}); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	if err := h.service.ClearFinished(); err != nil {
		t.Fatal(err)
	}
	if left := h.transfersOf(t); len(left) != 0 {
		t.Fatalf("%d transfers left after clearing", len(left))
	}
}

func TestPreferencesRoundTripAndClamp(t *testing.T) {
	h := newHarnessOn(t, mustDatabase(t), memory.New(), nil)
	values := h.service.Preferences()
	values.MaximumConcurrent = 99
	values.UploadConflict = "nonsense"
	values.PartSize = 1
	if err := h.service.SetPreferences(values); err != nil {
		t.Fatal(err)
	}
	stored := h.service.Preferences()
	if stored.MaximumConcurrent != maximumConcurrent || stored.UploadConflict != domain.ConflictAsk || stored.PartSize != minimumPartSize {
		t.Fatalf("stored %+v", stored)
	}
}

func mustDatabase(t *testing.T) *sqlDatabase {
	t.Helper()
	connection, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	return connection
}
