package s3

import (
	"mime"
	"path"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"shuttle/src/domain"
)

// modifiedTimeMetadata keeps the modification time of the source, read back
// by downloads, as x-amz-meta-mtime.
const modifiedTimeMetadata = "mtime"

// defaultContentType is sent when the extension tells nothing.
const defaultContentType = "application/octet-stream"

// headers are the optional settings sent with an upload or a copy. Empty
// values are not sent.
type headers struct {
	StorageClass         string
	ServerSideEncryption string
	KMSKeyID             string
	ACL                  string
}

// uploadHeaders decides which optional headers an upload sends. It never
// sends one the provider rejects: no ACL where the preset lists none, no
// encryption where it offers none, no storage class where it has none.
// An explicit storage class (from the transfer) wins over the connection's.
func uploadHeaders(options domain.S3Options, preset domain.Provider, storageClassOverride string) headers {
	result := headers{}
	storageClass := options.StorageClass
	if storageClassOverride != "" {
		storageClass = storageClassOverride
	}
	if storageClass != "" && (preset.StorageClassTyped || contains(preset.StorageClasses, storageClass)) {
		result.StorageClass = storageClass
	}
	if options.ServerSideEncryption != "" && contains(preset.Encryptions, options.ServerSideEncryption) {
		result.ServerSideEncryption = options.ServerSideEncryption
		if options.ServerSideEncryption == string(types.ServerSideEncryptionAwsKms) {
			result.KMSKeyID = options.KMSKeyID
		}
	}
	if options.ACL != "" && contains(preset.ACLs, options.ACL) {
		result.ACL = options.ACL
	}
	return result
}

// contentTypeOf returns the type given, or the one of the extension.
func contentTypeOf(key string, given string) string {
	if given != "" {
		return given
	}
	if guessed := mime.TypeByExtension(path.Ext(key)); guessed != "" {
		return guessed
	}
	return defaultContentType
}

// modifiedTimeValue writes a time as the mtime metadata.
func modifiedTimeValue(modified time.Time) string {
	return strconv.FormatInt(modified.Unix(), 10)
}

// readModifiedTime reads the mtime metadata, which may hold a fraction.
func readModifiedTime(metadata map[string]string) (time.Time, bool) {
	value, found := metadata[modifiedTimeMetadata]
	if !found || value == "" {
		return time.Time{}, false
	}
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return time.Time{}, false
	}
	whole := int64(seconds)
	return time.Unix(whole, int64((seconds-float64(whole))*float64(time.Second))), true
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func (selected headers) storageClass() types.StorageClass {
	return types.StorageClass(selected.StorageClass)
}

func (selected headers) encryption() types.ServerSideEncryption {
	return types.ServerSideEncryption(selected.ServerSideEncryption)
}

func (selected headers) acl() types.ObjectCannedACL {
	return types.ObjectCannedACL(selected.ACL)
}

// optional returns a pointer to a text, or nil for an empty one.
func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
