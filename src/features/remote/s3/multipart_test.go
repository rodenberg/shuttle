package s3

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

func randomContent(t *testing.T, size int) []byte {
	t.Helper()
	content := make([]byte, size)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	return content
}

func multipartOptions(content []byte) remote.WriteOptions {
	return remote.WriteOptions{Size: int64(len(content)), MultipartThreshold: smallPartSize, PartSize: smallPartSize, PartConcurrency: 2}
}

func readAll(t *testing.T, fileSystem remote.FileSystem, path string) []byte {
	t.Helper()
	reader, err := fileSystem.OpenRead(context.Background(), path, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var buffer bytes.Buffer
	if _, err := buffer.ReadFrom(reader); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// waitForFirstPart returns write options whose resume state callback
// signals once a part is confirmed, and the last reported state.
func waitForFirstPart(content []byte) (remote.WriteOptions, <-chan struct{}, func() string) {
	options := multipartOptions(content)
	confirmed := make(chan struct{})
	var mutex sync.Mutex
	last := ""
	once := sync.Once{}
	options.OnResumeState = func(state string) {
		mutex.Lock()
		last = state
		mutex.Unlock()
		var decoded resumeState
		if json.Unmarshal([]byte(state), &decoded) == nil && len(decoded.Parts) > 0 {
			once.Do(func() { close(confirmed) })
		}
	}
	return options, confirmed, func() string {
		mutex.Lock()
		defer mutex.Unlock()
		return last
	}
}

func awaitPart(t *testing.T, confirmed <-chan struct{}) {
	t.Helper()
	select {
	case <-confirmed:
	case <-time.After(10 * time.Second):
		t.Fatal("the first part was never confirmed")
	}
}

func TestMultipartUpload(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	content := randomContent(t, testUploadSize)
	states := []string{}
	options := multipartOptions(content)
	options.OnResumeState = func(state string) { states = append(states, state) }
	stored := put(t, fileSystem, "/big.bin", content, options)
	if stored.Size != int64(len(content)) || stored.Verified != domain.VerificationChecksum {
		t.Fatalf("stored %+v", stored)
	}
	if !bytes.Equal(readAll(t, fileSystem, "/big.bin"), content) {
		t.Fatal("the multipart object differs from the source")
	}
	parts := 0
	for _, request := range server.recorded() {
		if request.Method == "PUT" && bytes.Contains([]byte(request.Query), []byte("partNumber")) {
			parts++
			if request.Header.Get("Content-Md5") == "" {
				t.Error("a part was sent without Content-MD5")
			}
		}
	}
	if parts != 3 {
		t.Fatalf("an 11 MiB file in 5 MiB parts took %d parts", parts)
	}
	if len(states) == 0 {
		t.Fatal("no resume state was reported")
	}
}

func TestMultipartResume(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	content := randomContent(t, testUploadSize)
	ctx := context.Background()

	options, confirmed, lastState := waitForFirstPart(content)
	writer, err := fileSystem.OpenWrite(ctx, "/resumed.bin", 0, options)
	if err != nil {
		t.Fatal(err)
	}
	// Six MiB fill the first part, which is sent; the rest stays buffered.
	if _, err := writer.Write(content[:6*mebibyte]); err != nil {
		t.Fatal(err)
	}
	awaitPart(t, confirmed)
	state := lastState()
	if err := writer.Abort(ctx, true); err != nil {
		t.Fatal(err)
	}
	var decoded resumeState
	if err := json.Unmarshal([]byte(state), &decoded); err != nil || len(decoded.Parts) != 1 {
		t.Fatalf("resume state %q: %v", state, err)
	}

	resumedOptions := multipartOptions(content)
	resumedOptions.ResumeState = state
	writer, err = fileSystem.OpenWrite(ctx, "/resumed.bin", 0, resumedOptions)
	if err != nil {
		t.Fatal(err)
	}
	offset := writer.(remote.Resumable).ResumeOffset()
	if offset != smallPartSize {
		t.Fatalf("resume starts at %d, expected after the first part", offset)
	}
	if _, err := writer.Write(content[offset:]); err != nil {
		t.Fatal(err)
	}
	stored, err := writer.Commit(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Size != int64(len(content)) || !bytes.Equal(readAll(t, fileSystem, "/resumed.bin"), content) {
		t.Fatalf("the resumed object differs (%d bytes stored)", stored.Size)
	}
}

func TestMultipartResumeOfMissingUploadStartsOver(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	content := randomContent(t, testUploadSize)
	stale, _ := json.Marshal(resumeState{Bucket: testBucket, Key: "fresh.bin", UploadID: "gone", PartSize: smallPartSize, Parts: []finishedPart{{Number: 1, ETag: "x", Size: smallPartSize}}})
	options := multipartOptions(content)
	options.ResumeState = string(stale)
	writer, err := fileSystem.OpenWrite(context.Background(), "/fresh.bin", 0, options)
	if err != nil {
		t.Fatal(err)
	}
	if offset := writer.(remote.Resumable).ResumeOffset(); offset != 0 {
		t.Fatalf("a missing upload resumes at %d", offset)
	}
	if _, err := writer.Write(content); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readAll(t, fileSystem, "/fresh.bin"), content) {
		t.Fatal("content differs")
	}
}

func TestMultipartAbortRemovesParts(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	content := randomContent(t, testUploadSize)
	ctx := context.Background()
	writer, err := fileSystem.OpenWrite(ctx, "/dropped.bin", 0, multipartOptions(content))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(content[:6*mebibyte]); err != nil {
		t.Fatal(err)
	}
	if err := writer.Abort(ctx, false); err != nil {
		t.Fatal(err)
	}
	uploads, err := fileSystem.UnfinishedUploads(ctx, "/", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(uploads) != 0 {
		t.Fatalf("an aborted upload is still listed: %+v", uploads)
	}
	if _, err := fileSystem.Stat(ctx, "/dropped.bin"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("an aborted upload left an object: %v", err)
	}
}

func TestUnfinishedUploadsListedAndAborted(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	content := randomContent(t, testUploadSize)
	ctx := context.Background()
	options, confirmed, _ := waitForFirstPart(content)
	writer, err := fileSystem.OpenWrite(ctx, "/kept.bin", 0, options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(content[:6*mebibyte]); err != nil {
		t.Fatal(err)
	}
	awaitPart(t, confirmed)
	if err := writer.Abort(ctx, true); err != nil {
		t.Fatal(err)
	}
	uploads, err := fileSystem.UnfinishedUploads(ctx, "/", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(uploads) != 1 || uploads[0].Key != "kept.bin" || uploads[0].Size != smallPartSize {
		t.Fatalf("unfinished uploads %+v", uploads)
	}
	if err := fileSystem.AbortUploads(ctx, "/", uploads); err != nil {
		t.Fatal(err)
	}
	uploads, _ = fileSystem.UnfinishedUploads(ctx, "/", 0)
	if len(uploads) != 0 {
		t.Fatalf("uploads remain after AbortUploads: %+v", uploads)
	}
}

func TestPartSizeFor(t *testing.T) {
	const gibibyte = 1024 * mebibyte
	cases := []struct {
		size, requested, expected int64
	}{
		{100 * mebibyte, 16 * mebibyte, 16 * mebibyte},
		{100 * mebibyte, 1 * mebibyte, defaultPartSize},
		{100 * mebibyte, 0, defaultPartSize},
		{6 * mebibyte, 5 * mebibyte, 5 * mebibyte},
		{200 * gibibyte, 16 * mebibyte, 32 * mebibyte},
		{4 * 1024 * gibibyte, 16 * mebibyte, 512 * mebibyte},
	}
	for _, current := range cases {
		got := partSizeFor(current.size, current.requested)
		if got != current.expected {
			t.Errorf("partSizeFor(%d, %d) = %d, expected %d", current.size, current.requested, got, current.expected)
		}
		if got < minimumPartSize || current.size/got >= maximumParts {
			t.Errorf("partSizeFor(%d) = %d breaks the limits", current.size, got)
		}
	}
}

func TestRefusesObjectsOverFiveTerabytes(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	server.reset()
	_, err := fileSystem.OpenWrite(context.Background(), "/huge.bin", 0, remote.WriteOptions{Size: maximumObjectSize + 1})
	if !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("a file over 5 TB gave %v", err)
	}
	if requests := server.recorded(); len(requests) != 0 {
		t.Fatalf("requests were sent for a refused file: %+v", requests)
	}
}

func TestSingleUploadSendsContentLength(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	server.reset()
	put(t, fileSystem, "/small.txt", []byte("twelve bytes"), remote.WriteOptions{})
	for _, request := range server.recorded() {
		if request.Method == "PUT" {
			if request.Chunked || request.ContentLength != 12 {
				t.Fatalf("the upload was sent chunked=%v with length %d", request.Chunked, request.ContentLength)
			}
			return
		}
	}
	t.Fatal("no PUT was recorded")
}

func TestAbortBeforeCommitStoresNothing(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderMinIO))
	ctx := context.Background()
	content := []byte("complete but aborted")
	writer, err := fileSystem.OpenWrite(ctx, "/aborted.txt", 0, remote.WriteOptions{Size: int64(len(content))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Abort(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := fileSystem.Stat(ctx, "/aborted.txt"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("an upload with every byte written then aborted was stored: %v", err)
	}
}
