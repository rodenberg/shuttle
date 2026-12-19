package s3

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
)

func TestUploadHeadersPerPreset(t *testing.T) {
	requested := domain.S3Options{StorageClass: "STANDARD_IA", ServerSideEncryption: "AES256", ACL: "private"}
	cases := []struct {
		provider                 string
		storageClass, encryption string
		acl                      string
	}{
		{domain.ProviderAWS, "STANDARD_IA", "AES256", ""},
		{domain.ProviderR2, "STANDARD_IA", "", ""},
		{domain.ProviderB2, "", "", ""},
		{domain.ProviderWasabi, "", "", ""},
		{domain.ProviderSpaces, "", "", "private"},
		{domain.ProviderMinIO, "", "", ""},
		{domain.ProviderOther, "STANDARD_IA", "", ""},
	}
	for _, current := range cases {
		preset, found := domain.ProviderPreset(current.provider)
		if !found {
			t.Fatalf("no preset %s", current.provider)
		}
		got := uploadHeaders(requested, preset, "")
		if got.StorageClass != current.storageClass || got.ServerSideEncryption != current.encryption || got.ACL != current.acl {
			t.Errorf("%s sends %+v", current.provider, got)
		}
	}
}

func TestUploadHeadersKMSAndOverride(t *testing.T) {
	preset, _ := domain.ProviderPreset(domain.ProviderAWS)
	got := uploadHeaders(domain.S3Options{ServerSideEncryption: "aws:kms", KMSKeyID: "key-1", StorageClass: "STANDARD"}, preset, "GLACIER")
	if got.KMSKeyID != "key-1" || got.StorageClass != "GLACIER" {
		t.Fatalf("got %+v", got)
	}
	got = uploadHeaders(domain.S3Options{ServerSideEncryption: "AES256", KMSKeyID: "key-1"}, preset, "")
	if got.KMSKeyID != "" {
		t.Fatal("a KMS key is sent without KMS encryption")
	}
	got = uploadHeaders(domain.S3Options{StorageClass: "MADE_UP"}, preset, "")
	if got.StorageClass != "" {
		t.Fatal("an unknown storage class is sent to AWS")
	}
}

func TestRecordedRequestsPerPreset(t *testing.T) {
	headerNames := []string{"X-Amz-Storage-Class", "X-Amz-Server-Side-Encryption", "X-Amz-Acl"}
	cases := []struct {
		provider string
		sent     map[string]bool
	}{
		{domain.ProviderAWS, map[string]bool{"X-Amz-Storage-Class": true, "X-Amz-Server-Side-Encryption": true}},
		{domain.ProviderR2, map[string]bool{"X-Amz-Storage-Class": true}},
		{domain.ProviderB2, map[string]bool{}},
		{domain.ProviderSpaces, map[string]bool{"X-Amz-Acl": true}},
		{domain.ProviderMinIO, map[string]bool{}},
	}
	for _, current := range cases {
		t.Run(current.provider, func(t *testing.T) {
			server := newFakeServer(t)
			connection := testConnection(server.URL, testBucket, current.provider)
			connection.S3.StorageClass = "STANDARD"
			connection.S3.ServerSideEncryption = "AES256"
			connection.S3.ACL = "private"
			connection.S3.Addressing = domain.AddressingPath
			fileSystem := dialTest(t, connection)
			server.reset()
			put(t, fileSystem, "/headers.txt", []byte("x"), remote.WriteOptions{ModifiedAt: time.Now()})
			for _, request := range server.recorded() {
				if request.Method != "PUT" {
					continue
				}
				for _, name := range headerNames {
					if present := request.Header.Get(name) != ""; present != current.sent[name] {
						t.Errorf("%s: header %s present=%v", current.provider, name, present)
					}
				}
				if request.Header.Get("X-Amz-Meta-Mtime") == "" {
					t.Error("the modification time is not sent")
				}
				if request.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
					t.Errorf("content type %q", request.Header.Get("Content-Type"))
				}
			}
		})
	}
}

func TestContentTypeOf(t *testing.T) {
	if got := contentTypeOf("a.json", "text/custom"); got != "text/custom" {
		t.Errorf("given type lost: %s", got)
	}
	if got := contentTypeOf("folder/a.html", ""); got != "text/html; charset=utf-8" {
		t.Errorf("html guessed as %s", got)
	}
	if got := contentTypeOf("data.unknownextension", ""); got != defaultContentType {
		t.Errorf("unknown guessed as %s", got)
	}
}

func TestReadModifiedTime(t *testing.T) {
	if got, found := readModifiedTime(map[string]string{"mtime": "1700000000"}); !found || got.Unix() != 1700000000 {
		t.Errorf("integer seconds read as %v", got)
	}
	if got, found := readModifiedTime(map[string]string{"mtime": "1700000000.5"}); !found || got.UnixMilli() != 1700000000500 {
		t.Errorf("fractional seconds read as %v", got)
	}
	for _, metadata := range []map[string]string{{}, {"mtime": ""}, {"mtime": "yesterday"}} {
		if _, found := readModifiedTime(metadata); found {
			t.Errorf("%v gave a time", metadata)
		}
	}
	if modifiedTimeValue(time.Unix(42, 0)) != "42" {
		t.Error("written time is not seconds")
	}
}

func TestContentMD5OnlyWhenTheETagIsOne(t *testing.T) {
	const etag = `"2C1743A391305FBF367DF8E4F069F9F9"`
	tests := []struct {
		name     string
		head     s3.HeadObjectOutput
		expected string
	}{
		{"plain", s3.HeadObjectOutput{ETag: aws.String(etag)}, "2c1743a391305fbf367df8e4f069f9f9"},
		{"S3-managed keys", s3.HeadObjectOutput{ETag: aws.String(etag), ServerSideEncryption: types.ServerSideEncryptionAes256}, "2c1743a391305fbf367df8e4f069f9f9"},
		{"KMS", s3.HeadObjectOutput{ETag: aws.String(etag), ServerSideEncryption: types.ServerSideEncryptionAwsKms}, ""},
		{"KMS dual layer", s3.HeadObjectOutput{ETag: aws.String(etag), ServerSideEncryption: types.ServerSideEncryptionAwsKmsDsse}, ""},
		{"customer key", s3.HeadObjectOutput{ETag: aws.String(etag), SSECustomerAlgorithm: aws.String("AES256")}, ""},
		{"multipart", s3.HeadObjectOutput{ETag: aws.String(`"2c1743a391305fbf367df8e4f069f9f9-3"`)}, ""},
		{"none", s3.HeadObjectOutput{}, ""},
	}
	for _, test := range tests {
		if got := contentMD5Of(&test.head); got != test.expected {
			t.Errorf("%s: %q, expected %q", test.name, got, test.expected)
		}
	}
}
