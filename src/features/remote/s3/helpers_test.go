package s3

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
)

const (
	testBucket     = "work"
	otherBucket    = "other"
	testAccessKey  = "test-access-key"
	testSecretKey  = "test-secret-key"
	smallPartSize  = 5 * mebibyte
	testUploadSize = 11 * mebibyte
)

// recordedRequest is what a test sees of a request sent to the fake server.
type recordedRequest struct {
	Method        string
	Path          string
	Query         string
	Header        http.Header
	ContentLength int64
	Chunked       bool
}

// fakeServer is an in-process S3 server that records the requests.
type fakeServer struct {
	*httptest.Server
	mutex    sync.Mutex
	requests []recordedRequest
}

func (server *fakeServer) recorded() []recordedRequest {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return append([]recordedRequest{}, server.requests...)
}

func (server *fakeServer) reset() {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	server.requests = nil
}

// newFakeServer starts gofakes3 on localhost with two buckets.
func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	backend := s3mem.New()
	for _, bucket := range []string{testBucket, otherBucket} {
		if err := backend.CreateBucket(bucket); err != nil {
			t.Fatal(err)
		}
	}
	server := &fakeServer{}
	handler := gofakes3.New(backend).Server()
	server.Server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		server.mutex.Lock()
		server.requests = append(server.requests, recordedRequest{
			Method: request.Method, Path: request.URL.Path, Query: request.URL.RawQuery,
			Header: request.Header.Clone(), ContentLength: request.ContentLength,
			Chunked: len(request.TransferEncoding) > 0,
		})
		server.mutex.Unlock()
		handler.ServeHTTP(writer, request)
	}))
	t.Cleanup(server.Close)
	return server
}

// testConnection is an S3 connection to an endpoint, with a bucket or none.
func testConnection(endpoint string, bucket string, provider string) domain.Connection {
	return domain.Connection{
		ID: "connection", Name: "test", Protocol: domain.ProtocolS3, Authentication: domain.AuthenticationAccessKey,
		S3: &domain.S3Options{Provider: provider, Endpoint: endpoint, AccessKeyID: testAccessKey, Bucket: bucket, Region: "us-east-1"},
	}
}

func testEnvironment(t *testing.T) remote.Environment {
	return remote.Environment{
		Secrets:       remote.MemorySecrets{domain.SecretSecretAccessKey: testSecretKey},
		HomeDirectory: t.TempDir(),
		Log:           remote.DiscardLogger{},
	}
}

// dialTest opens the S3 file system on the fake server.
func dialTest(t *testing.T, connection domain.Connection) *FileSystem {
	t.Helper()
	fileSystem, err := Dial(context.Background(), connection, testEnvironment(t))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { fileSystem.Close() })
	return fileSystem.(*FileSystem)
}

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return ctx
}

// put stores content through the adapter.
func put(t *testing.T, fileSystem remote.FileSystem, path string, content []byte, options remote.WriteOptions) remote.Stored {
	t.Helper()
	ctx := testContext(t)
	options.Size = int64(len(content))
	writer, err := fileSystem.OpenWrite(ctx, path, 0, options)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	if _, err := writer.Write(content); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	stored, err := writer.Commit(ctx)
	if err != nil {
		t.Fatalf("commit %s: %v", path, err)
	}
	return stored
}

// quietLogger drops the log lines of a test server.
func quietLogger() *log.Logger {
	return log.New(io.Discard, "", 0)
}
