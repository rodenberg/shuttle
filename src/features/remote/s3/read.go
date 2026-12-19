package s3

import (
	"bytes"
	"context"
	"io"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"shuttle/src/shared/failures"
)

// invalidRangeCode is the error of a range that starts after the end.
const invalidRangeCode = "InvalidRange"

// OpenRead downloads an object from an offset with a Range request.
func (fileSystem *FileSystem) OpenRead(ctx context.Context, path string, offset int64) (io.ReadCloser, error) {
	target := fileSystem.locate(path)
	if target.key == "" {
		return nil, failures.New(failures.KindInvalidInput, "A bucket cannot be read as a file")
	}
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return nil, err
	}
	input := &s3.GetObjectInput{Bucket: aws.String(target.bucket), Key: aws.String(target.key)}
	if offset > 0 {
		input.Range = aws.String("bytes=" + strconv.FormatInt(offset, 10) + "-")
	}
	fileSystem.log("GET", target.bucket, target.key)
	output, err := client.GetObject(ctx, input)
	if err != nil {
		var apiError smithy.APIError
		if offset > 0 && errorAs(err, &apiError) && apiError.ErrorCode() == invalidRangeCode {
			return io.NopCloser(bytes.NewReader(nil)), nil
		}
		return nil, translate(err, target.key)
	}
	return &translatingReader{body: output.Body, key: target.key}, nil
}

// translatingReader gives typed failures for errors in the middle of a body.
type translatingReader struct {
	body io.ReadCloser
	key  string
}

func (reader *translatingReader) Read(buffer []byte) (int, error) {
	count, err := reader.body.Read(buffer)
	if err != nil && err != io.EOF {
		return count, translate(err, reader.key)
	}
	return count, err
}

func (reader *translatingReader) Close() error {
	return reader.body.Close()
}
