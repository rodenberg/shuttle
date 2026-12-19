package s3

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const (
	// maximumSingleCopySize is the largest object CopyObject copies, 5 GB.
	maximumSingleCopySize = 5 * 1000 * mebibyte
	// copyPartSize is the size of the parts of a large copy.
	copyPartSize = 512 * mebibyte
)

// copyObject copies one object on the server, with UploadPartCopy above
// 5 GB.
func (fileSystem *FileSystem) copyObject(ctx context.Context, source location, destination location, size int64) error {
	client, err := fileSystem.bucketClient(ctx, destination.bucket)
	if err != nil {
		return err
	}
	if size <= maximumSingleCopySize {
		fileSystem.log("COPY", destination.bucket, destination.key)
		_, err := client.CopyObject(ctx, &s3.CopyObjectInput{
			Bucket:     aws.String(destination.bucket),
			Key:        aws.String(destination.key),
			CopySource: aws.String(copySource(source)),
		})
		return translate(err, source.key)
	}
	return fileSystem.copyInParts(ctx, client, source, destination, size)
}

func (fileSystem *FileSystem) copyInParts(ctx context.Context, client *s3.Client, source location, destination location, size int64) error {
	fileSystem.log("POST uploads", destination.bucket, destination.key)
	created, err := client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: aws.String(destination.bucket), Key: aws.String(destination.key)})
	if err != nil {
		return translate(err, destination.key)
	}
	uploadID := created.UploadId
	abort := func() {
		_, _ = client.AbortMultipartUpload(context.WithoutCancel(ctx), &s3.AbortMultipartUploadInput{Bucket: aws.String(destination.bucket), Key: aws.String(destination.key), UploadId: uploadID})
	}
	parts := []types.CompletedPart{}
	partSize := partSizeFor(size, copyPartSize)
	for number, start := int32(1), int64(0); start < size; number, start = number+1, start+partSize {
		end := min(start+partSize, size) - 1
		fileSystem.log("COPY part", destination.bucket, destination.key)
		output, err := client.UploadPartCopy(ctx, &s3.UploadPartCopyInput{
			Bucket:          aws.String(destination.bucket),
			Key:             aws.String(destination.key),
			UploadId:        uploadID,
			PartNumber:      aws.Int32(number),
			CopySource:      aws.String(copySource(source)),
			CopySourceRange: aws.String(fmt.Sprintf("bytes=%d-%d", start, end)),
		})
		if err != nil {
			abort()
			return translate(err, source.key)
		}
		parts = append(parts, types.CompletedPart{PartNumber: aws.Int32(number), ETag: output.CopyPartResult.ETag})
	}
	_, err = client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: aws.String(destination.bucket), Key: aws.String(destination.key), UploadId: uploadID,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
	})
	if err != nil {
		abort()
		return translate(err, destination.key)
	}
	return nil
}
