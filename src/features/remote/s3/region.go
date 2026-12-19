package s3

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// resolveBucketRegion finds the region of a bucket once, from the region
// header AWS sends for any bucket, so the user never sees a redirect.
func (fileSystem *FileSystem) resolveBucketRegion(ctx context.Context, bucket string) (string, error) {
	fileSystem.mutex.Lock()
	region, found := fileSystem.bucketRegions[bucket]
	fileSystem.mutex.Unlock()
	if found {
		return region, nil
	}
	fileSystem.log("HEAD", bucket, "")
	region, err := manager.GetBucketRegion(ctx, fileSystem.client(fileSystem.region), bucket)
	if err != nil {
		return "", translate(err, bucket)
	}
	fileSystem.mutex.Lock()
	fileSystem.bucketRegions[bucket] = region
	fileSystem.mutex.Unlock()
	return region, nil
}

// Ping sends a cheap request, which tells whether the connection works.
func (fileSystem *FileSystem) Ping(ctx context.Context) error {
	if fileSystem.options.Bucket != "" {
		client, err := fileSystem.bucketClient(ctx, fileSystem.options.Bucket)
		if err != nil {
			return err
		}
		fileSystem.log("HEAD", fileSystem.options.Bucket, "")
		_, err = client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(fileSystem.options.Bucket)})
		return translateRaw(err)
	}
	fileSystem.log("GET", "(bucket list)", "")
	_, err := fileSystem.client("").ListBuckets(ctx, &s3.ListBucketsInput{MaxBuckets: aws.Int32(1)})
	return translateRaw(err)
}

// translateRaw keeps certificate errors as they are, so Dial can ask about
// them, and translates the others.
func translateRaw(err error) error {
	if err == nil {
		return nil
	}
	if certificate := asCertificateError(err); certificate != nil {
		return certificate
	}
	return err
}
