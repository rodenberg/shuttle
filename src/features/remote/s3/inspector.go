package s3

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

// maximumShareLinkExpiry is the longest a Signature V4 link lasts.
const maximumShareLinkExpiry = 7 * 24 * time.Hour

// ObjectDetails reads what the inspector shows of an object.
func (fileSystem *FileSystem) ObjectDetails(ctx context.Context, path string) (domain.ObjectDetails, error) {
	target := fileSystem.locate(path)
	if target.key == "" {
		return domain.ObjectDetails{}, failures.New(failures.KindInvalidInput, "Choose an object")
	}
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return domain.ObjectDetails{}, err
	}
	fileSystem.log("HEAD", target.bucket, target.key)
	head, err := client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(target.bucket), Key: aws.String(target.key)})
	if err != nil {
		return domain.ObjectDetails{}, translate(err, target.key)
	}
	storageClass := string(head.StorageClass)
	if storageClass == "" {
		storageClass = string(types.StorageClassStandard)
	}
	modified := aws.ToTime(head.LastModified)
	if source, found := readModifiedTime(head.Metadata); found {
		modified = source
	}
	metadata := map[string]string{}
	for key, value := range head.Metadata {
		metadata[key] = value
	}
	return domain.ObjectDetails{
		Key:                  target.key,
		Bucket:               target.bucket,
		URI:                  "s3://" + target.bucket + folderSeparator + target.key,
		HTTPSAddress:         fileSystem.objectAddress(target),
		Size:                 aws.ToInt64(head.ContentLength),
		ModifiedAt:           modified,
		ETag:                 strings.Trim(aws.ToString(head.ETag), `"`),
		ContentType:          aws.ToString(head.ContentType),
		CacheControl:         aws.ToString(head.CacheControl),
		StorageClass:         storageClass,
		ServerSideEncryption: string(head.ServerSideEncryption),
		VersionID:            aws.ToString(head.VersionId),
		Metadata:             metadata,
		Archived:             contains(domain.ArchiveStorageClasses, storageClass),
	}, nil
}

// objectAddress is the plain HTTPS address of an object, which works only
// for public objects.
func (fileSystem *FileSystem) objectAddress(target location) string {
	escapedKey := (&url.URL{Path: target.key}).EscapedPath()
	if fileSystem.endpoint == "" {
		return "https://" + target.bucket + ".s3." + fileSystem.region + ".amazonaws.com/" + escapedKey
	}
	parsed, err := url.Parse(fileSystem.endpoint)
	if err != nil {
		return fileSystem.endpoint + folderSeparator + target.bucket + folderSeparator + escapedKey
	}
	if fileSystem.pathStyle {
		return parsed.Scheme + "://" + parsed.Host + folderSeparator + target.bucket + folderSeparator + escapedKey
	}
	return parsed.Scheme + "://" + target.bucket + "." + parsed.Host + folderSeparator + escapedKey
}

// SetMetadata replaces the content type, cache control and custom metadata.
// The modification time is kept unless the new metadata sets it.
func (fileSystem *FileSystem) SetMetadata(ctx context.Context, path string, metadata domain.ObjectMetadata) error {
	return fileSystem.copyOntoItself(ctx, fileSystem.locate(path), func(head *s3.HeadObjectOutput, input *s3.CopyObjectInput) {
		replaced := map[string]string{}
		for key, value := range metadata.Metadata {
			replaced[strings.ToLower(key)] = value
		}
		if _, set := replaced[modifiedTimeMetadata]; !set {
			if value, found := head.Metadata[modifiedTimeMetadata]; found {
				replaced[modifiedTimeMetadata] = value
			}
		}
		input.Metadata = replaced
		input.ContentType = optional(metadata.ContentType)
		input.CacheControl = optional(metadata.CacheControl)
	})
}

// SetStorageClass moves an object to another storage class.
func (fileSystem *FileSystem) SetStorageClass(ctx context.Context, path string, storageClass string) error {
	if !fileSystem.preset.StorageClassTyped && !contains(fileSystem.preset.StorageClasses, storageClass) {
		return failures.New(failures.KindNotSupported, fileSystem.preset.Name+" does not offer the storage class "+storageClass)
	}
	return fileSystem.copyOntoItself(ctx, fileSystem.locate(path), func(_ *s3.HeadObjectOutput, input *s3.CopyObjectInput) {
		input.StorageClass = types.StorageClass(storageClass)
	})
}

// UnfinishedUploads lists the multipart uploads under a path started before
// the given age, with the size of their parts.
func (fileSystem *FileSystem) UnfinishedUploads(ctx context.Context, path string, olderThan time.Duration) ([]domain.UnfinishedUpload, error) {
	target := fileSystem.locate(path)
	if target.bucket == "" {
		return nil, failures.New(failures.KindInvalidInput, "Choose a bucket")
	}
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return nil, err
	}
	cutoff := timeNow().Add(-olderThan)
	uploads := []domain.UnfinishedUpload{}
	input := &s3.ListMultipartUploadsInput{Bucket: aws.String(target.bucket), Prefix: aws.String(folderPrefix(target.key))}
	for {
		fileSystem.log("LIST uploads", target.bucket, folderPrefix(target.key))
		output, err := client.ListMultipartUploads(ctx, input)
		if err != nil {
			return nil, translate(err, target.bucket)
		}
		for _, upload := range output.Uploads {
			started := aws.ToTime(upload.Initiated)
			if started.After(cutoff) {
				continue
			}
			size, err := fileSystem.uploadedSize(ctx, client, target.bucket, aws.ToString(upload.Key), aws.ToString(upload.UploadId))
			if err != nil {
				return nil, err
			}
			uploads = append(uploads, domain.UnfinishedUpload{Key: aws.ToString(upload.Key), UploadID: aws.ToString(upload.UploadId), StartedAt: started, Size: size})
		}
		if !aws.ToBool(output.IsTruncated) {
			return uploads, nil
		}
		input.KeyMarker = output.NextKeyMarker
		input.UploadIdMarker = output.NextUploadIdMarker
	}
}

func (fileSystem *FileSystem) uploadedSize(ctx context.Context, client *s3.Client, bucket string, key string, uploadID string) (int64, error) {
	size := int64(0)
	paginator := s3.NewListPartsPaginator(client, &s3.ListPartsInput{Bucket: aws.String(bucket), Key: aws.String(key), UploadId: aws.String(uploadID)})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			if isNotFound(err) {
				return size, nil
			}
			return 0, translate(err, key)
		}
		for _, part := range page.Parts {
			size += aws.ToInt64(part.Size)
		}
	}
	return size, nil
}

// AbortUploads removes unfinished uploads of the bucket of the path.
func (fileSystem *FileSystem) AbortUploads(ctx context.Context, path string, uploads []domain.UnfinishedUpload) error {
	target := fileSystem.locate(path)
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return err
	}
	for _, upload := range uploads {
		fileSystem.log("DELETE upload", target.bucket, upload.Key)
		_, err := client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: aws.String(target.bucket), Key: aws.String(upload.Key), UploadId: aws.String(upload.UploadID)})
		if err != nil && !isNotFound(err) {
			return translate(err, upload.Key)
		}
	}
	return nil
}

// ShareLink signs a download link that works without credentials until it
// expires, at most 7 days.
func (fileSystem *FileSystem) ShareLink(ctx context.Context, path string, expiry time.Duration) (domain.ShareLink, error) {
	target := fileSystem.locate(path)
	if target.key == "" {
		return domain.ShareLink{}, failures.New(failures.KindInvalidInput, "Choose an object to share")
	}
	if expiry <= 0 || expiry > maximumShareLinkExpiry {
		expiry = min(max(expiry, time.Second), maximumShareLinkExpiry)
	}
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return domain.ShareLink{}, err
	}
	request, err := s3.NewPresignClient(client).PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(target.bucket), Key: aws.String(target.key)}, s3.WithPresignExpires(expiry))
	if err != nil {
		return domain.ShareLink{}, translate(err, target.key)
	}
	fileSystem.logger.Log("info", "Signed a share link for "+target.bucket+"/"+target.key)
	return domain.ShareLink{Address: request.URL, Expires: timeNow().Add(expiry), Temporary: fileSystem.temporary}, nil
}
