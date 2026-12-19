package s3

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

// listPageSize is how many keys one listing request asks for. Tests lower
// it to see several pages.
var listPageSize int32 = 1000

// unknownFreeSpace tells the listing has no free space to show.
const unknownFreeSpace = -1

// List returns one page of a folder, or the buckets at the root.
func (fileSystem *FileSystem) List(ctx context.Context, path string, token string) (domain.Listing, error) {
	if fileSystem.isRoot(path) {
		return fileSystem.listBuckets(ctx)
	}
	target := fileSystem.locate(path)
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return domain.Listing{}, err
	}
	prefix := folderPrefix(target.key)
	input := &s3.ListObjectsV2Input{
		Bucket:    aws.String(target.bucket),
		Prefix:    aws.String(prefix),
		Delimiter: aws.String(folderSeparator),
		MaxKeys:   aws.Int32(listPageSize),
	}
	if token != "" {
		input.ContinuationToken = aws.String(token)
	}
	fileSystem.log("LIST", target.bucket, prefix)
	output, err := client.ListObjectsV2(ctx, input)
	if err != nil {
		return domain.Listing{}, translate(err, target.bucket)
	}

	entries := make([]domain.Entry, 0, len(output.CommonPrefixes)+len(output.Contents))
	folders := map[string]bool{}
	addFolder := func(key string) {
		name := strings.TrimSuffix(strings.TrimPrefix(key, prefix), folderSeparator)
		if name == "" || folders[name] {
			return
		}
		folders[name] = true
		entries = append(entries, domain.Entry{
			Name:   name,
			Path:   fileSystem.pathOf(target.bucket, strings.TrimSuffix(key, folderSeparator)),
			Kind:   domain.EntryFolder,
			Hidden: strings.HasPrefix(name, "."),
		})
	}
	for _, common := range output.CommonPrefixes {
		addFolder(aws.ToString(common.Prefix))
	}
	for _, object := range output.Contents {
		key := aws.ToString(object.Key)
		relative := strings.TrimPrefix(key, prefix)
		switch {
		case key == prefix:
			// The marker of the folder itself, or a slash-ended key that
			// holds data, shown as a file named with its slash.
			if aws.ToInt64(object.Size) > 0 {
				entry := fileSystem.objectEntry(target.bucket, key, prefix, object)
				entry.Name = lastSegment(strings.TrimSuffix(key, folderSeparator)) + folderSeparator
				entries = append(entries, entry)
			}
		case strings.HasSuffix(relative, folderSeparator):
			// Some compatible servers list "name/" markers as objects
			// instead of rolling them into common prefixes.
			addFolder(key)
		default:
			entries = append(entries, fileSystem.objectEntry(target.bucket, key, prefix, object))
		}
	}
	listing := domain.Listing{Path: path, Entries: entries, FreeSpace: unknownFreeSpace}
	if aws.ToBool(output.IsTruncated) {
		listing.NextToken = aws.ToString(output.NextContinuationToken)
	}
	return listing, nil
}

// objectEntry describes an object of a listing. A key ending with a slash
// that holds data is a file whose name keeps the slash.
func (fileSystem *FileSystem) objectEntry(bucket string, key string, prefix string, object types.Object) domain.Entry {
	name := strings.TrimPrefix(key, prefix)
	storageClass := string(object.StorageClass)
	if storageClass == "" {
		storageClass = string(types.StorageClassStandard)
	}
	return domain.Entry{
		Name:         name,
		Path:         fileSystem.pathOf(bucket, key),
		Kind:         domain.EntryFile,
		Size:         aws.ToInt64(object.Size),
		ModifiedAt:   aws.ToTime(object.LastModified),
		StorageClass: storageClass,
		ETag:         strings.Trim(aws.ToString(object.ETag), `"`),
		Hidden:       strings.HasPrefix(name, "."),
	}
}

func (fileSystem *FileSystem) listBuckets(ctx context.Context) (domain.Listing, error) {
	fileSystem.log("GET", "(bucket list)", "")
	output, err := fileSystem.client("").ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return domain.Listing{}, translate(err, "the bucket list")
	}
	entries := make([]domain.Entry, 0, len(output.Buckets))
	for _, bucket := range output.Buckets {
		name := aws.ToString(bucket.Name)
		entries = append(entries, domain.Entry{
			Name:       name,
			Path:       fileSystem.pathOf(name, ""),
			Kind:       domain.EntryBucket,
			ModifiedAt: aws.ToTime(bucket.CreationDate),
			Region:     aws.ToString(bucket.BucketRegion),
		})
	}
	return domain.Listing{Path: "/", Entries: entries, FreeSpace: unknownFreeSpace}, nil
}

// Stat describes an object, a folder prefix or a bucket.
func (fileSystem *FileSystem) Stat(ctx context.Context, path string) (domain.Entry, error) {
	if fileSystem.isRoot(path) {
		return domain.Entry{Name: "", Path: "/", Kind: domain.EntryFolder}, nil
	}
	target := fileSystem.locate(path)
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return domain.Entry{}, err
	}
	if strings.Trim(target.key, folderSeparator) == "" {
		if fileSystem.options.Bucket != "" {
			return domain.Entry{Name: "", Path: "/", Kind: domain.EntryFolder}, nil
		}
		region, _ := fileSystem.resolveBucketRegion(ctx, target.bucket)
		return domain.Entry{Name: target.bucket, Path: fileSystem.pathOf(target.bucket, ""), Kind: domain.EntryBucket, Region: region}, nil
	}

	fileSystem.log("HEAD", target.bucket, target.key)
	head, err := client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(target.bucket), Key: aws.String(target.key)})
	if err == nil {
		return fileSystem.headEntry(target, head), nil
	}
	if !isNotFound(err) {
		return domain.Entry{}, translate(err, target.key)
	}
	isFolder, folderErr := fileSystem.prefixExists(ctx, client, target.bucket, folderPrefix(target.key))
	if folderErr != nil {
		return domain.Entry{}, folderErr
	}
	if !isFolder {
		return domain.Entry{}, failures.New(failures.KindNotFound, target.key+" does not exist")
	}
	name := lastSegment(strings.TrimSuffix(target.key, folderSeparator))
	return domain.Entry{Name: name, Path: fileSystem.pathOf(target.bucket, strings.TrimSuffix(target.key, folderSeparator)), Kind: domain.EntryFolder, Hidden: strings.HasPrefix(name, ".")}, nil
}

// headEntry describes an object from its headers, with the modification
// time of its source when it was uploaded with one.
func (fileSystem *FileSystem) headEntry(target location, head *s3.HeadObjectOutput) domain.Entry {
	modified := aws.ToTime(head.LastModified)
	if source, found := readModifiedTime(head.Metadata); found {
		modified = source
	}
	storageClass := string(head.StorageClass)
	if storageClass == "" {
		storageClass = string(types.StorageClassStandard)
	}
	name := lastSegment(target.key)
	if strings.HasSuffix(target.key, folderSeparator) {
		name = lastSegment(strings.TrimSuffix(target.key, folderSeparator)) + folderSeparator
	}
	kind := domain.EntryFile
	if strings.HasSuffix(target.key, folderSeparator) && aws.ToInt64(head.ContentLength) == 0 {
		kind = domain.EntryFolder
		name = strings.TrimSuffix(name, folderSeparator)
	}
	entry := domain.Entry{
		Name:         name,
		Path:         fileSystem.pathOf(target.bucket, target.key),
		Kind:         kind,
		Size:         aws.ToInt64(head.ContentLength),
		ModifiedAt:   modified,
		StorageClass: storageClass,
		ETag:         strings.Trim(aws.ToString(head.ETag), `"`),
		ContentMD5:   contentMD5Of(head),
		Hidden:       strings.HasPrefix(name, "."),
	}
	if kind == domain.EntryFolder {
		entry.Path = fileSystem.pathOf(target.bucket, strings.TrimSuffix(target.key, folderSeparator))
		entry.Size = 0
	}
	return entry
}

// contentMD5Of returns the ETag when it is the MD5 of the content: a
// single-part object stored in plain text or with S3-managed keys. With KMS
// or a customer key, and for multipart uploads, the ETag is something else.
func contentMD5Of(head *s3.HeadObjectOutput) string {
	etag := strings.ToLower(strings.Trim(aws.ToString(head.ETag), `"`))
	if len(etag) != md5.Size*2 {
		return ""
	}
	if _, err := hex.DecodeString(etag); err != nil {
		return ""
	}
	switch head.ServerSideEncryption {
	case types.ServerSideEncryptionAwsKms, types.ServerSideEncryptionAwsKmsDsse:
		return ""
	}
	if aws.ToString(head.SSECustomerAlgorithm) != "" {
		return ""
	}
	return etag
}

// prefixExists tells whether any object starts with the prefix.
func (fileSystem *FileSystem) prefixExists(ctx context.Context, client *s3.Client, bucket string, prefix string) (bool, error) {
	fileSystem.log("LIST", bucket, prefix)
	output, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(bucket), Prefix: aws.String(prefix), MaxKeys: aws.Int32(1)})
	if err != nil {
		return false, translate(err, bucket)
	}
	return len(output.Contents) > 0, nil
}

// keysUnder lists every key under a prefix, without delimiter.
func (fileSystem *FileSystem) keysUnder(ctx context.Context, client *s3.Client, bucket string, prefix string) ([]types.Object, error) {
	objects := []types.Object{}
	paginator := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{Bucket: aws.String(bucket), Prefix: aws.String(prefix)})
	for paginator.HasMorePages() {
		fileSystem.log("LIST", bucket, prefix)
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, translate(err, bucket)
		}
		objects = append(objects, page.Contents...)
	}
	return objects, nil
}

func lastSegment(key string) string {
	if index := strings.LastIndex(key, folderSeparator); index >= 0 {
		return key[index+1:]
	}
	return key
}

// SetModifiedTime stores the time as metadata, by copying the object onto
// itself.
func (fileSystem *FileSystem) SetModifiedTime(ctx context.Context, path string, modified time.Time) error {
	target := fileSystem.locate(path)
	if target.key == "" || strings.HasSuffix(target.key, folderSeparator) {
		return nil
	}
	return fileSystem.copyOntoItself(ctx, target, func(head *s3.HeadObjectOutput, input *s3.CopyObjectInput) {
		metadata := map[string]string{}
		for key, value := range head.Metadata {
			metadata[key] = value
		}
		metadata[modifiedTimeMetadata] = modifiedTimeValue(modified)
		input.Metadata = metadata
	})
}
