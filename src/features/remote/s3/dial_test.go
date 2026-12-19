package s3

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// scriptedPrompter answers every prompt with the same answer and keeps
// what it was asked.
type scriptedPrompter struct {
	mutex  sync.Mutex
	answer domain.PromptAnswer
	asked  []domain.Prompt
}

func (prompter *scriptedPrompter) Ask(_ context.Context, prompt domain.Prompt) (domain.PromptAnswer, error) {
	prompter.mutex.Lock()
	defer prompter.mutex.Unlock()
	prompter.asked = append(prompter.asked, prompt)
	return prompter.answer, nil
}

// memoryTrust is a CertificateTrust in memory.
type memoryTrust struct {
	trusted []domain.TrustedCertificate
}

func (trust *memoryTrust) IsTrusted(host string, port int, fingerprint string) bool {
	for _, certificate := range trust.trusted {
		if certificate.Host == host && certificate.Port == port && certificate.FingerprintSHA256 == fingerprint {
			return true
		}
	}
	return false
}

func (trust *memoryTrust) Trust(certificate domain.TrustedCertificate) error {
	trust.trusted = append(trust.trusted, certificate)
	return nil
}

func newTLSServer(t *testing.T) *httptest.Server {
	backend := s3mem.New()
	if err := backend.CreateBucket(testBucket); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(gofakes3.New(backend).Server())
	// The handshake errors of refused certificates are expected.
	server.Config.ErrorLog = quietLogger()
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func TestDialCertificatePrompt(t *testing.T) {
	server := newTLSServer(t)
	connection := testConnection(server.URL, testBucket, domain.ProviderMinIO)

	t.Run("connect once", func(t *testing.T) {
		prompter := &scriptedPrompter{answer: domain.PromptAnswer{Choice: domain.ChoiceConnectOnce}}
		trust := &memoryTrust{}
		environment := testEnvironment(t)
		environment.Interactive, environment.Prompts, environment.Certificates = true, prompter, trust
		fileSystem, err := Dial(context.Background(), connection, environment)
		if err != nil {
			t.Fatal(err)
		}
		defer fileSystem.Close()
		if len(prompter.asked) != 1 || prompter.asked[0].Kind != domain.PromptCertificate {
			t.Fatalf("prompts %+v", prompter.asked)
		}
		details := prompter.asked[0].Details
		for _, key := range []string{"host", "port", "subject", "issuer", "validFrom", "validUntil", "fingerprintSha256", "problem"} {
			if details[key] == "" {
				t.Errorf("the certificate prompt lacks %s", key)
			}
		}
		if details["host"] != "127.0.0.1" {
			t.Errorf("host %q", details["host"])
		}
		if len(trust.trusted) != 0 {
			t.Error("connect once saved the certificate")
		}
		if _, err := fileSystem.List(context.Background(), "/", ""); err != nil {
			t.Fatalf("the accepted connection cannot list: %v", err)
		}
		if !strings.HasPrefix(fileSystem.Info().Security, "TLS") {
			t.Errorf("security %q", fileSystem.Info().Security)
		}
	})

	t.Run("trust", func(t *testing.T) {
		prompter := &scriptedPrompter{answer: domain.PromptAnswer{Choice: domain.ChoiceTrust}}
		trust := &memoryTrust{}
		environment := testEnvironment(t)
		environment.Interactive, environment.Prompts, environment.Certificates = true, prompter, trust
		fileSystem, err := Dial(context.Background(), connection, environment)
		if err != nil {
			t.Fatal(err)
		}
		fileSystem.Close()
		if len(trust.trusted) != 1 {
			t.Fatalf("trusted %+v", trust.trusted)
		}
		// The next connection does not ask again.
		second := &scriptedPrompter{answer: domain.PromptAnswer{Choice: domain.ChoiceCancel}}
		environment.Prompts = second
		fileSystem, err = Dial(context.Background(), connection, environment)
		if err != nil {
			t.Fatalf("a trusted certificate was refused: %v", err)
		}
		fileSystem.Close()
		if len(second.asked) != 0 {
			t.Fatal("a trusted certificate was asked about again")
		}
	})

	t.Run("cancel", func(t *testing.T) {
		environment := testEnvironment(t)
		environment.Interactive = true
		environment.Prompts = &scriptedPrompter{answer: domain.PromptAnswer{Choice: domain.ChoiceCancel}}
		_, err := Dial(context.Background(), connection, environment)
		if !failures.Is(err, failures.KindCertificateUntrusted) {
			t.Fatalf("cancel gave %v", err)
		}
	})

	t.Run("not interactive", func(t *testing.T) {
		prompter := &scriptedPrompter{answer: domain.PromptAnswer{Choice: domain.ChoiceTrust}}
		environment := testEnvironment(t)
		environment.Prompts = prompter
		_, err := Dial(context.Background(), connection, environment)
		if !failures.Is(err, failures.KindCertificateUntrusted) || len(prompter.asked) != 0 {
			t.Fatalf("a pool connection gave %v and asked %d times", err, len(prompter.asked))
		}
	})
}

func TestDialAsksForMissingSecret(t *testing.T) {
	server := newFakeServer(t)
	connection := testConnection(server.URL, testBucket, domain.ProviderMinIO)

	secrets := remote.MemorySecrets{}
	prompter := &scriptedPrompter{answer: domain.PromptAnswer{Choice: domain.ChoiceContinue, Value: "typed-secret", Remember: true}}
	environment := remote.Environment{Secrets: secrets, Prompts: prompter, Interactive: true, HomeDirectory: t.TempDir()}
	fileSystem, err := Dial(context.Background(), connection, environment)
	if err != nil {
		t.Fatal(err)
	}
	fileSystem.Close()
	if len(prompter.asked) != 1 || prompter.asked[0].Kind != domain.PromptSecret || prompter.asked[0].Details["accessKeyId"] != testAccessKey {
		t.Fatalf("prompts %+v", prompter.asked)
	}
	if secrets[domain.SecretSecretAccessKey] != "typed-secret" {
		t.Fatal("the typed secret was not remembered")
	}

	_, err = Dial(context.Background(), connection, remote.Environment{Secrets: remote.MemorySecrets{}, Prompts: prompter, HomeDirectory: t.TempDir()})
	if !failures.Is(err, failures.KindAuthenticationFailed) {
		t.Fatalf("a non-interactive dial without secret gave %v", err)
	}

	canceling := &scriptedPrompter{answer: domain.PromptAnswer{Choice: domain.ChoiceCancel}}
	_, err = Dial(context.Background(), connection, remote.Environment{Secrets: remote.MemorySecrets{}, Prompts: canceling, Interactive: true, HomeDirectory: t.TempDir()})
	if !failures.Is(err, failures.KindCanceled) {
		t.Fatalf("a canceled secret prompt gave %v", err)
	}
}

func TestDialWrongCredentials(t *testing.T) {
	refusing := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/xml")
		writer.WriteHeader(http.StatusForbidden)
		_, _ = writer.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>InvalidAccessKeyId</Code><Message>The key does not exist</Message></Error>`))
	}))
	t.Cleanup(refusing.Close)
	_, err := Dial(context.Background(), testConnection(refusing.URL, "", domain.ProviderMinIO), testEnvironment(t))
	if !failures.Is(err, failures.KindAuthenticationFailed) {
		t.Fatalf("a refused key gave %v", err)
	}
}

func TestDialUnreachable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := server.URL
	server.Close()
	environment := testEnvironment(t)
	environment.Timeout = 2 * time.Second
	_, err := Dial(context.Background(), testConnection(address, "", domain.ProviderMinIO), environment)
	if !failures.Is(err, failures.KindUnreachable) {
		t.Fatalf("a closed endpoint gave %v", err)
	}
}

func TestShareLink(t *testing.T) {
	server := newFakeServer(t)
	connection := testConnection(server.URL, testBucket, domain.ProviderMinIO)
	fileSystem := dialTest(t, connection)
	put(t, fileSystem, "/shared file.txt", []byte("x"), remote.WriteOptions{})

	link, err := fileSystem.ShareLink(context.Background(), "/shared file.txt", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(link.Address)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("X-Amz-Expires") != "3600" || query.Get("X-Amz-Signature") == "" || query.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" {
		t.Fatalf("link query %v", query)
	}
	if parsed.Path != "/"+testBucket+"/shared file.txt" {
		t.Fatalf("link path %q", parsed.Path)
	}
	if strings.Contains(link.Address, testSecretKey) {
		t.Fatal("the secret is in the link")
	}
	if until := time.Until(link.Expires); until < 59*time.Minute || until > time.Hour {
		t.Fatalf("expires in %s", until)
	}
	if link.Temporary {
		t.Fatal("static keys are not temporary")
	}
	response, err := http.Get(link.Address)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("the link does not download: %v %v", response, err)
	}
	response.Body.Close()

	capped, err := fileSystem.ShareLink(context.Background(), "/shared file.txt", 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cappedURL, _ := url.Parse(capped.Address)
	if cappedURL.Query().Get("X-Amz-Expires") != "604800" {
		t.Fatalf("a 30 day link lasts %s seconds", cappedURL.Query().Get("X-Amz-Expires"))
	}

	environment := testEnvironment(t)
	environment.Secrets.Remember(domain.SecretSessionToken, "session-token", false)
	temporary, err := Dial(context.Background(), connection, environment)
	if err != nil {
		t.Fatal(err)
	}
	defer temporary.Close()
	if !temporary.Info().TemporaryCredentials {
		t.Fatal("a session token is not reported as temporary")
	}
	temporaryLink, err := temporary.(remote.Sharer).ShareLink(context.Background(), "/shared file.txt", time.Hour)
	if err != nil || !temporaryLink.Temporary {
		t.Fatalf("a link signed with a session token: %+v, %v", temporaryLink, err)
	}
}

func TestObjectStore(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderOther))
	ctx := context.Background()
	modified := time.Date(2022, 5, 6, 7, 8, 9, 0, time.UTC)
	put(t, fileSystem, "/reports/q1.csv", []byte("a,b\n"), remote.WriteOptions{ModifiedAt: modified})

	details, err := fileSystem.ObjectDetails(ctx, "/reports/q1.csv")
	if err != nil {
		t.Fatal(err)
	}
	if details.URI != "s3://work/reports/q1.csv" || details.Key != "reports/q1.csv" || details.Size != 4 || details.ETag == "" || details.StorageClass != "STANDARD" || !details.ModifiedAt.Equal(modified) {
		t.Fatalf("details %+v", details)
	}
	if !strings.HasSuffix(details.HTTPSAddress, "/work/reports/q1.csv") {
		t.Fatalf("address %q", details.HTTPSAddress)
	}

	err = fileSystem.SetMetadata(ctx, "/reports/q1.csv", domain.ObjectMetadata{ContentType: "text/csv", CacheControl: "max-age=60", Metadata: map[string]string{"Owner": "finance"}})
	if err != nil {
		t.Fatal(err)
	}
	details, _ = fileSystem.ObjectDetails(ctx, "/reports/q1.csv")
	if details.ContentType != "text/csv" || details.CacheControl != "max-age=60" || details.Metadata["owner"] != "finance" || !details.ModifiedAt.Equal(modified) {
		t.Fatalf("after SetMetadata %+v", details)
	}
	if err := fileSystem.SetStorageClass(ctx, "/reports/q1.csv", "STANDARD_IA"); err != nil {
		t.Fatal(err)
	}

	aws := dialTest(t, testConnection(server.URL, testBucket, domain.ProviderB2))
	if err := aws.SetStorageClass(ctx, "/reports/q1.csv", "GLACIER"); !failures.Is(err, failures.KindNotSupported) {
		t.Fatalf("B2 storage class change gave %v", err)
	}
}

func TestRenameAndCopyPrefix(t *testing.T) {
	server := newFakeServer(t)
	fileSystem := dialTest(t, testConnection(server.URL, "", domain.ProviderMinIO))
	ctx := context.Background()
	if err := fileSystem.MakeFolder(ctx, "/work/tree"); err != nil {
		t.Fatal(err)
	}
	put(t, fileSystem, "/work/tree/a.txt", []byte("a"), remote.WriteOptions{})
	put(t, fileSystem, "/work/tree/deep/b.txt", []byte("b"), remote.WriteOptions{})

	if err := fileSystem.Copy(ctx, "/work/tree", "/other/copied"); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, fileSystem, "/other/copied/deep/b.txt"); string(got) != "b" {
		t.Fatalf("copied content %q", got)
	}
	if err := fileSystem.Rename(ctx, "/work/tree", "/work/tree/inside"); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("a move into itself gave %v", err)
	}
	if err := fileSystem.Rename(ctx, "/work/tree", "/other/moved"); err != nil {
		t.Fatal(err)
	}
	if _, err := fileSystem.Stat(ctx, "/work/tree"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("the old prefix remains: %v", err)
	}
	for _, path := range []string{"/other/moved/a.txt", "/other/moved/deep/b.txt"} {
		if _, err := fileSystem.Stat(ctx, path); err != nil {
			t.Fatalf("%s after the move: %v", path, err)
		}
	}
	if err := fileSystem.Remove(ctx, "/other"); !failures.Is(err, failures.KindNotSupported) {
		t.Fatalf("removing a bucket gave %v", err)
	}
	if err := fileSystem.MakeFolder(ctx, "/newbucket"); !failures.Is(err, failures.KindNotSupported) {
		t.Fatalf("creating a bucket gave %v", err)
	}
}

func TestNormalizeEndpointAndPort(t *testing.T) {
	if normalizeEndpoint("minio.local:9000") != "https://minio.local:9000" || normalizeEndpoint("http://x") != "http://x" || normalizeEndpoint("") != "" {
		t.Error("normalizeEndpoint")
	}
	cases := map[string]int{"": 443, "https://a": 443, "http://a": 80, "https://a:9000": 9000}
	for endpoint, expected := range cases {
		if got := endpointPort(endpoint); got != expected {
			t.Errorf("endpointPort(%q) = %d", endpoint, got)
		}
	}
	if endpointHost("https://minio.local:9000") != "minio.local" {
		t.Error("endpointHost")
	}
}
