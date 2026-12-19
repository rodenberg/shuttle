// Package s3 is the adapter for Amazon S3 and the compatible providers
// (Cloudflare R2, Backblaze B2, Wasabi, DigitalOcean Spaces, MinIO). Folders
// are key prefixes; uploads above a size go up in parts we drive ourselves,
// so they can resume.
package s3

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

const (
	defaultTimeout     = 30 * time.Second
	identityTimeout    = 3 * time.Second
	httpsScheme        = "https://"
	httpScheme         = "http://"
	defaultHTTPPort    = 80
	certificateRetries = 1
)

// FileSystem is one connection to a provider, holding one client per
// region. It is safe for concurrent use.
type FileSystem struct {
	connection  domain.Connection
	options     domain.S3Options
	preset      domain.Provider
	environment remote.Environment
	logger      remote.Logger

	configuration aws.Config
	guard         *certificateGuard
	endpoint      string
	pathStyle     bool
	region        string
	temporary     bool
	identity      string

	mutex         sync.Mutex
	clients       map[string]*s3.Client
	bucketRegions map[string]string
}

// Dial opens a connection: it loads the credentials, checks them with one
// cheap request and resolves the region of the bucket. An untrusted
// certificate of a self-hosted endpoint is asked about once.
func Dial(ctx context.Context, connection domain.Connection, environment remote.Environment) (remote.FileSystem, error) {
	connection = connection.WithDefaults()
	preset, found := domain.ProviderPreset(connection.S3.Provider)
	if !found {
		return nil, failures.New(failures.KindInvalidInput, "Unknown provider "+connection.S3.Provider)
	}
	timeout := environment.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	logger := environment.Log
	if logger == nil {
		logger = remote.DiscardLogger{}
	}
	endpoint := normalizeEndpoint(connection.S3.ResolveEndpoint())
	guard := newCertificateGuard(endpointHost(endpoint), endpointPort(endpoint), environment.Certificates)

	dialContext, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	configuration, err := loadConfiguration(dialContext, connection, environment, newHTTPClient(guard, timeout, environment))
	if err != nil {
		return nil, err
	}

	fileSystem := &FileSystem{
		connection:    connection,
		options:       *connection.S3,
		preset:        preset,
		environment:   environment,
		logger:        logger,
		configuration: configuration,
		guard:         guard,
		endpoint:      endpoint,
		pathStyle:     connection.S3.UsePathStyle(),
		region:        configuration.Region,
		clients:       map[string]*s3.Client{},
		bucketRegions: map[string]string{},
	}

	credentialsValue, err := configuration.Credentials.Retrieve(dialContext)
	if err != nil {
		if _, expired := ssoExpired(err); expired {
			return nil, failures.Wrap(failures.KindExpiredCredentials, expiredProfileMessage(connection.S3.Profile), err)
		}
		return nil, failures.Wrap(failures.KindAuthenticationFailed, "The credentials cannot be loaded: "+err.Error(), err)
	}
	fileSystem.temporary = credentialsValue.CanExpire || credentialsValue.SessionToken != ""

	for attempt := 0; ; attempt++ {
		err = fileSystem.check(dialContext)
		var certificate *certificateError
		if err == nil || !errors.As(err, &certificate) || attempt >= certificateRetries {
			break
		}
		if askErr := fileSystem.askAboutCertificate(ctx, certificate); askErr != nil {
			return nil, askErr
		}
	}
	if err != nil {
		if failures.Is(translate(err, ""), failures.KindExpiredCredentials) && connection.Authentication == domain.AuthenticationProfile {
			return nil, failures.Wrap(failures.KindExpiredCredentials, expiredProfileMessage(connection.S3.Profile), err)
		}
		return nil, translateDial(err, fileSystem.options.Bucket)
	}
	fileSystem.identity = fileSystem.callerIdentity(ctx)
	logger.Log(remote.LogInfo, "Connected to "+fileSystem.describeEndpoint())
	return fileSystem, nil
}

// check sends the first request: the bucket of the connection, or the
// bucket list.
func (fileSystem *FileSystem) check(ctx context.Context) error {
	if fileSystem.options.Bucket != "" {
		if fileSystem.isAWS() {
			region, err := fileSystem.resolveBucketRegion(ctx, fileSystem.options.Bucket)
			if err != nil {
				return err
			}
			fileSystem.region = region
		}
		return fileSystem.Ping(ctx)
	}
	return fileSystem.Ping(ctx)
}

// askAboutCertificate shows the certificate prompt and remembers the answer.
func (fileSystem *FileSystem) askAboutCertificate(ctx context.Context, certificate *certificateError) error {
	if !fileSystem.environment.Interactive || fileSystem.environment.Prompts == nil {
		return translate(certificate, "")
	}
	answer, err := fileSystem.environment.Prompts.Ask(ctx, certificatePrompt(fileSystem.environment.SessionID, certificate))
	if err != nil {
		return err
	}
	switch answer.Choice {
	case domain.ChoiceTrust:
		if fileSystem.environment.Certificates != nil {
			if err := fileSystem.environment.Certificates.Trust(trustedCertificate(certificate)); err != nil {
				return err
			}
		}
		fileSystem.guard.accept(certificate.fingerprint)
	case domain.ChoiceConnectOnce:
		fileSystem.guard.accept(certificate.fingerprint)
	default:
		return failures.Wrap(failures.KindCertificateUntrusted, "The certificate was not trusted", certificate)
	}
	return nil
}

// client returns the client of a region, made on first use.
func (fileSystem *FileSystem) client(region string) *s3.Client {
	if region == "" || !fileSystem.isAWS() {
		region = fileSystem.region
	}
	fileSystem.mutex.Lock()
	defer fileSystem.mutex.Unlock()
	if client, found := fileSystem.clients[region]; found {
		return client
	}
	client := s3.NewFromConfig(fileSystem.configuration, func(options *s3.Options) {
		options.Region = region
		options.UsePathStyle = fileSystem.pathStyle
		if fileSystem.endpoint != "" {
			options.BaseEndpoint = aws.String(fileSystem.endpoint)
		}
		options.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		options.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	fileSystem.clients[region] = client
	return client
}

// bucketClient returns the client of the region holding a bucket.
func (fileSystem *FileSystem) bucketClient(ctx context.Context, bucket string) (*s3.Client, error) {
	if !fileSystem.isAWS() {
		return fileSystem.client(""), nil
	}
	region, err := fileSystem.resolveBucketRegion(ctx, bucket)
	if err != nil {
		return nil, err
	}
	return fileSystem.client(region), nil
}

// isAWS tells the endpoint is the one of AWS for the region, where buckets
// live in different regions.
func (fileSystem *FileSystem) isAWS() bool {
	return fileSystem.endpoint == "" && fileSystem.options.Provider == domain.ProviderAWS
}

// callerIdentity asks AWS who the credentials belong to, for the security
// details. Other providers have no such call.
func (fileSystem *FileSystem) callerIdentity(ctx context.Context) string {
	if !fileSystem.isAWS() {
		return ""
	}
	identityContext, cancel := context.WithTimeout(ctx, identityTimeout)
	defer cancel()
	output, err := sts.NewFromConfig(fileSystem.configuration).GetCallerIdentity(identityContext, &sts.GetCallerIdentityInput{})
	if err != nil || output.Arn == nil {
		return ""
	}
	return *output.Arn
}

// Info describes the connection for the tab chip.
func (fileSystem *FileSystem) Info() remote.Info {
	info := remote.Info{HomePath: "/", TemporaryCredentials: fileSystem.temporary, User: fileSystem.identity}
	if strings.HasPrefix(fileSystem.endpoint, httpScheme) {
		info.Security = "Not encrypted · " + fileSystem.region
		info.Insecure = true
	} else {
		info.Security = fileSystem.guard.version() + " · " + fileSystem.region
	}
	detail := "Endpoint: " + fileSystem.describeEndpoint() + "\nRegion: " + fileSystem.region
	if fileSystem.identity != "" {
		detail += "\nIdentity: " + fileSystem.identity
	}
	if fileSystem.temporary {
		detail += "\nThe credentials are temporary."
	}
	info.SecurityDetail = detail
	return info
}

func (fileSystem *FileSystem) describeEndpoint() string {
	if fileSystem.endpoint != "" {
		return fileSystem.endpoint
	}
	return "https://s3." + fileSystem.region + ".amazonaws.com"
}

// Capabilities of S3.
func (fileSystem *FileSystem) Capabilities() domain.Capabilities {
	return domain.Capabilities{
		Rename:          true,
		ServerSideCopy:  true,
		Checksums:       true,
		ResumeUploads:   true,
		ShareLinks:      true,
		StorageClasses:  append([]string{}, fileSystem.preset.StorageClasses...),
		Buckets:         fileSystem.options.Bucket == "",
		Paged:           true,
		SetModifiedTime: true,
		Metadata:        true,
	}
}

// AtomicWrites is true: an object is replaced only when its upload
// completes.
func (*FileSystem) AtomicWrites() bool { return true }

// Close releases the idle connections.
func (fileSystem *FileSystem) Close() error {
	if client, ok := fileSystem.configuration.HTTPClient.(interface{ CloseIdleConnections() }); ok {
		client.CloseIdleConnections()
	}
	return nil
}

// log writes a request line; keys are written, signatures and secrets never.
func (fileSystem *FileSystem) log(method string, bucket string, key string) {
	target := bucket
	if key != "" {
		target += "/" + key
	}
	fileSystem.logger.Log(remote.LogOut, method+" "+target)
}

// normalizeEndpoint adds https:// to an endpoint typed without a scheme.
func normalizeEndpoint(endpoint string) string {
	if endpoint == "" || strings.HasPrefix(endpoint, httpsScheme) || strings.HasPrefix(endpoint, httpScheme) {
		return endpoint
	}
	return httpsScheme + endpoint
}

// endpointHost returns the host name of the endpoint, without the port.
func endpointHost(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func endpointPort(endpoint string) int {
	if endpoint == "" {
		return defaultHTTPSPort
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return defaultHTTPSPort
	}
	if port, err := strconv.Atoi(parsed.Port()); err == nil {
		return port
	}
	if parsed.Scheme == "http" {
		return defaultHTTPPort
	}
	return defaultHTTPSPort
}
