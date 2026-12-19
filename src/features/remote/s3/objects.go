package s3

import (
	"bytes"
	"context"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

// MakeFolder creates the zero-byte "name/" object that marks a folder.
func (fileSystem *FileSystem) MakeFolder(ctx context.Context, path string) error {
	target := fileSystem.locate(path)
	if strings.Trim(target.key, folderSeparator) == "" {
		if fileSystem.options.Bucket == "" && target.bucket != "" && target.key == "" {
			return failures.New(failures.KindNotSupported, "Creating buckets is not supported; create it in the console of the provider")
		}
		return nil
	}
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return err
	}
	marker := folderPrefix(target.key)
	fileSystem.log("PUT", target.bucket, marker)
	_, err = client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(target.bucket), Key: aws.String(marker),
		Body: bytes.NewReader(nil), ContentLength: aws.Int64(0),
	})
	return translate(err, marker)
}

// Remove deletes an object, or the marker of an empty folder. A folder
// holding objects is refused: remote.RemoveAll deletes its content first.
func (fileSystem *FileSystem) Remove(ctx context.Context, path string) error {
	entry, err := fileSystem.Stat(ctx, path)
	if err != nil {
		return err
	}
	target := fileSystem.locate(path)
	if entry.Kind == domain.EntryBucket || strings.Trim(target.key, folderSeparator) == "" {
		return failures.New(failures.KindNotSupported, "Deleting buckets is not supported; delete it in the console of the provider")
	}
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return err
	}
	key := target.key
	if entry.Kind == domain.EntryFolder {
		key = folderPrefix(target.key)
		fileSystem.log("LIST", target.bucket, key)
		output, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(target.bucket), Prefix: aws.String(key), MaxKeys: aws.Int32(2)})
		if err != nil {
			return translate(err, target.bucket)
		}
		for _, object := range output.Contents {
			if aws.ToString(object.Key) != key {
				return failures.New(failures.KindConflict, strings.TrimSuffix(key, folderSeparator)+" is not empty")
			}
		}
	}
	fileSystem.log("DELETE", target.bucket, key)
	_, err = client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(target.bucket), Key: aws.String(key)})
	return translate(err, key)
}

// Rename copies then deletes. For a folder, every object under the prefix
// moves.
func (fileSystem *FileSystem) Rename(ctx context.Context, from string, to string) error {
	entry, err := fileSystem.Stat(ctx, from)
	if err != nil {
		return err
	}
	if entry.Kind == domain.EntryBucket {
		return failures.New(failures.KindNotSupported, "Buckets cannot be renamed")
	}
	if entry.Kind == domain.EntryFolder {
		return fileSystem.movePrefix(ctx, from, to)
	}
	if err := fileSystem.Copy(ctx, from, to); err != nil {
		return err
	}
	return fileSystem.deleteKey(ctx, fileSystem.locate(from))
}

func (fileSystem *FileSystem) movePrefix(ctx context.Context, from string, to string) error {
	source := fileSystem.locate(from)
	destination := fileSystem.locate(to)
	sourcePrefix := folderPrefix(source.key)
	destinationPrefix := folderPrefix(destination.key)
	if strings.HasPrefix(destinationPrefix, sourcePrefix) && source.bucket == destination.bucket {
		return failures.New(failures.KindInvalidInput, "A folder cannot move inside itself")
	}
	client, err := fileSystem.bucketClient(ctx, source.bucket)
	if err != nil {
		return err
	}
	objects, err := fileSystem.keysUnder(ctx, client, source.bucket, sourcePrefix)
	if err != nil {
		return err
	}
	for _, object := range objects {
		key := aws.ToString(object.Key)
		target := location{bucket: destination.bucket, key: destinationPrefix + strings.TrimPrefix(key, sourcePrefix)}
		if err := fileSystem.copyObject(ctx, location{bucket: source.bucket, key: key}, target, aws.ToInt64(object.Size)); err != nil {
			return err
		}
		if err := fileSystem.deleteKey(ctx, location{bucket: source.bucket, key: key}); err != nil {
			return err
		}
	}
	return nil
}

// Copy copies on the server, across buckets of the same account too. A
// folder is copied object by object.
func (fileSystem *FileSystem) Copy(ctx context.Context, from string, to string) error {
	entry, err := fileSystem.Stat(ctx, from)
	if err != nil {
		return err
	}
	source := fileSystem.locate(from)
	destination := fileSystem.locate(to)
	if entry.Kind != domain.EntryFile {
		client, err := fileSystem.bucketClient(ctx, source.bucket)
		if err != nil {
			return err
		}
		sourcePrefix, destinationPrefix := folderPrefix(source.key), folderPrefix(destination.key)
		objects, err := fileSystem.keysUnder(ctx, client, source.bucket, sourcePrefix)
		if err != nil {
			return err
		}
		for _, object := range objects {
			key := aws.ToString(object.Key)
			target := location{bucket: destination.bucket, key: destinationPrefix + strings.TrimPrefix(key, sourcePrefix)}
			if err := fileSystem.copyObject(ctx, location{bucket: source.bucket, key: key}, target, aws.ToInt64(object.Size)); err != nil {
				return err
			}
		}
		return nil
	}
	return fileSystem.copyObject(ctx, source, destination, entry.Size)
}

func (fileSystem *FileSystem) deleteKey(ctx context.Context, target location) error {
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return err
	}
	fileSystem.log("DELETE", target.bucket, target.key)
	_, err = client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(target.bucket), Key: aws.String(target.key)})
	return translate(err, target.key)
}

// copySource writes "bucket/key" URL-encoded, as CopyObject wants it.
func copySource(source location) string {
	return (&url.URL{Path: source.bucket + folderSeparator + source.key}).EscapedPath()
}

// copyOntoItself rewrites an object with new settings, which is how S3
// changes metadata and storage classes.
func (fileSystem *FileSystem) copyOntoItself(ctx context.Context, target location, change func(head *s3.HeadObjectOutput, input *s3.CopyObjectInput)) error {
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return err
	}
	fileSystem.log("HEAD", target.bucket, target.key)
	head, err := client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(target.bucket), Key: aws.String(target.key)})
	if err != nil {
		return translate(err, target.key)
	}
	if aws.ToInt64(head.ContentLength) > maximumSingleCopySize {
		return failures.New(failures.KindNotSupported, "Objects over 5 GB cannot be changed in place")
	}
	input := &s3.CopyObjectInput{
		Bucket:             aws.String(target.bucket),
		Key:                aws.String(target.key),
		CopySource:         aws.String(copySource(target)),
		MetadataDirective:  types.MetadataDirectiveReplace,
		Metadata:           head.Metadata,
		ContentType:        head.ContentType,
		CacheControl:       head.CacheControl,
		ContentDisposition: head.ContentDisposition,
		ContentEncoding:    head.ContentEncoding,
		ContentLanguage:    head.ContentLanguage,
	}
	if head.StorageClass != "" && (fileSystem.preset.StorageClassTyped || len(fileSystem.preset.StorageClasses) > 0) {
		input.StorageClass = head.StorageClass
	}
	if head.ServerSideEncryption != "" && len(fileSystem.preset.Encryptions) > 0 {
		input.ServerSideEncryption = head.ServerSideEncryption
		input.SSEKMSKeyId = head.SSEKMSKeyId
	}
	change(head, input)
	fileSystem.log("COPY", target.bucket, target.key)
	_, err = client.CopyObject(ctx, input)
	return translate(err, target.key)
}
