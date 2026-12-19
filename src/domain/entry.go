package domain

import "time"

// Entry kinds.
const (
	EntryFile   = "file"
	EntryFolder = "folder"
	EntryLink   = "link"
	EntryBucket = "bucket"
)

// Entry is one row of a listing, local or remote.
type Entry struct {
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	Kind        string    `json:"kind"`
	Size        int64     `json:"size"`
	ModifiedAt  time.Time `json:"modifiedAt"`
	Permissions string    `json:"permissions"`
	Owner       string    `json:"owner"`
	Group       string    `json:"group"`
	LinkTarget  string    `json:"linkTarget"`
	// LinkToFolder tells that a link points at a folder, which can be entered.
	LinkToFolder bool   `json:"linkToFolder"`
	StorageClass string `json:"storageClass"`
	ETag         string `json:"etag"`
	// ContentMD5 is the MD5 of the content in hex, when the server states it.
	// An S3 ETag is one only for a single-part object stored without KMS or
	// customer-key encryption, so it is never read from the ETag elsewhere.
	ContentMD5 string `json:"contentMd5,omitempty"`
	Hidden     bool   `json:"hidden"`
	// Region is set on buckets.
	Region string `json:"region"`
}

// IsFolder tells whether the entry can be entered.
func (entry Entry) IsFolder() bool {
	return entry.Kind == EntryFolder || entry.Kind == EntryBucket || (entry.Kind == EntryLink && entry.LinkToFolder)
}

// Listing is one page of a folder.
type Listing struct {
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
	// NextToken is set when the server has more (S3). Empty when complete.
	NextToken string `json:"nextToken"`
	// FreeSpace is the free space of the folder in bytes, -1 when unknown.
	FreeSpace int64 `json:"freeSpace"`
}

// ObjectDetails is what the inspector shows of one S3 object.
type ObjectDetails struct {
	Key                  string            `json:"key"`
	Bucket               string            `json:"bucket"`
	URI                  string            `json:"uri"`
	HTTPSAddress         string            `json:"httpsAddress"`
	Size                 int64             `json:"size"`
	ModifiedAt           time.Time         `json:"modifiedAt"`
	ETag                 string            `json:"etag"`
	ContentType          string            `json:"contentType"`
	CacheControl         string            `json:"cacheControl"`
	StorageClass         string            `json:"storageClass"`
	ServerSideEncryption string            `json:"serverSideEncryption"`
	VersionID            string            `json:"versionId"`
	Metadata             map[string]string `json:"metadata"`
	Archived             bool              `json:"archived"`
}

// ObjectMetadata is what the metadata editor changes on an object.
type ObjectMetadata struct {
	ContentType  string            `json:"contentType"`
	CacheControl string            `json:"cacheControl"`
	Metadata     map[string]string `json:"metadata"`
}

// UnfinishedUpload is an S3 multipart upload that was never completed.
type UnfinishedUpload struct {
	Key       string    `json:"key"`
	UploadID  string    `json:"uploadId"`
	StartedAt time.Time `json:"startedAt"`
	Size      int64     `json:"size"`
}

// ShareLink is a presigned address of an object.
type ShareLink struct {
	Address string    `json:"address"`
	Expires time.Time `json:"expires"`
	// Temporary tells the credentials expire on their own, possibly before
	// the link.
	Temporary bool `json:"temporary"`
}
