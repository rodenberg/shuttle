package s3

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"hash"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

const (
	mebibyte = 1 << 20
	// defaultMultipartThreshold: files this size or larger go up in parts.
	defaultMultipartThreshold = 64 * mebibyte
	// maximumObjectSize is the largest object S3 stores, 5 TB.
	maximumObjectSize = 5 * 1000 * 1000 * mebibyte
)

// OpenWrite uploads an object: in one request below the multipart
// threshold, in parts above it or when an earlier upload can resume. S3
// cannot append, so a small upload always starts over (its ResumeOffset is
// zero).
func (fileSystem *FileSystem) OpenWrite(ctx context.Context, path string, _ int64, options remote.WriteOptions) (remote.Writer, error) {
	target := fileSystem.locate(path)
	if target.key == "" {
		return nil, failures.New(failures.KindInvalidInput, "Files go inside a bucket")
	}
	if options.Size > maximumObjectSize {
		return nil, failures.New(failures.KindInvalidInput, "S3 stores objects up to 5 TB; this file is larger")
	}
	client, err := fileSystem.bucketClient(ctx, target.bucket)
	if err != nil {
		return nil, err
	}
	threshold := options.MultipartThreshold
	if threshold <= 0 {
		threshold = defaultMultipartThreshold
	}
	if options.ResumeState != "" || options.Size >= threshold {
		return fileSystem.openMultipart(ctx, client, target, options)
	}
	return fileSystem.openSingle(ctx, client, target, options), nil
}

// objectSettings are the headers every new object gets.
type objectSettings struct {
	contentType string
	metadata    map[string]string
	headers     headers
}

func (fileSystem *FileSystem) settingsFor(key string, options remote.WriteOptions) objectSettings {
	metadata := map[string]string{}
	if !options.ModifiedAt.IsZero() {
		metadata[modifiedTimeMetadata] = modifiedTimeValue(options.ModifiedAt)
	}
	return objectSettings{
		contentType: contentTypeOf(key, options.ContentType),
		metadata:    metadata,
		headers:     uploadHeaders(fileSystem.options, fileSystem.preset, options.StorageClass),
	}
}

// singleWriter streams one PutObject through a pipe.
type singleWriter struct {
	fileSystem *FileSystem
	key        string
	pipe       *io.PipeWriter
	digest     hash.Hash
	pending    []byte
	written    int64
	done       chan struct{}
	output     *s3.PutObjectOutput
	err        error
	cancel     context.CancelFunc
}

func (fileSystem *FileSystem) openSingle(ctx context.Context, client *s3.Client, target location, options remote.WriteOptions) *singleWriter {
	reader, pipe := io.Pipe()
	uploadContext, cancel := context.WithCancel(ctx)
	writer := &singleWriter{fileSystem: fileSystem, key: target.key, pipe: pipe, digest: md5.New(), done: make(chan struct{}), cancel: cancel}
	settings := fileSystem.settingsFor(target.key, options)
	input := &s3.PutObjectInput{
		Bucket:               aws.String(target.bucket),
		Key:                  aws.String(target.key),
		Body:                 sizedStream{reader: reader},
		ContentLength:        aws.Int64(options.Size),
		ContentType:          aws.String(settings.contentType),
		Metadata:             settings.metadata,
		StorageClass:         settings.headers.storageClass(),
		ServerSideEncryption: settings.headers.encryption(),
		SSEKMSKeyId:          optional(settings.headers.KMSKeyID),
		ACL:                  settings.headers.acl(),
	}
	fileSystem.log("PUT", target.bucket, target.key)
	go func() {
		defer close(writer.done)
		output, err := client.PutObject(uploadContext, input, s3.WithAPIOptions(v4.SwapComputePayloadSHA256ForUnsignedPayloadMiddleware))
		writer.output, writer.err = output, err
		// Unblocks a Write waiting on a request that ended early.
		reader.CloseWithError(errUploadEnded(err))
	}()
	return writer
}

// sizedStream hides the pipe from the SDK, which would otherwise send it
// with chunked encoding and no Content-Length, which S3 refuses. The length
// comes from ContentLength instead.
type sizedStream struct {
	reader *io.PipeReader
}

func (stream sizedStream) Read(buffer []byte) (int, error) {
	return stream.reader.Read(buffer)
}

func errUploadEnded(err error) error {
	if err != nil {
		return err
	}
	return io.ErrClosedPipe
}

// Write sends the data on, always holding the last byte back until
// Commit: with every byte of a known length on the wire, the provider could
// store the object before an Abort, which must leave nothing.
func (writer *singleWriter) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	outgoing := append(writer.pending, data[:len(data)-1]...)
	writer.pending = []byte{data[len(data)-1]}
	if err := writer.send(outgoing); err != nil {
		return 0, err
	}
	writer.digest.Write(data)
	writer.written += int64(len(data))
	return len(data), nil
}

// send writes to the request body, reporting why the request ended if it
// did.
func (writer *singleWriter) send(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if _, err := writer.pipe.Write(data); err != nil {
		<-writer.done
		if writer.err != nil {
			return translate(writer.err, writer.key)
		}
		return failures.Wrap(failures.KindConnectionLost, "The upload ended early", err)
	}
	return nil
}

func (writer *singleWriter) Commit(context.Context) (remote.Stored, error) {
	if err := writer.send(writer.pending); err != nil {
		writer.cancel()
		return remote.Stored{}, err
	}
	writer.pending = nil
	writer.pipe.Close()
	<-writer.done
	defer writer.cancel()
	if writer.err != nil {
		return remote.Stored{}, translate(writer.err, writer.key)
	}
	etag := strings.Trim(aws.ToString(writer.output.ETag), `"`)
	stored := remote.Stored{Size: writer.written, ETag: etag}
	if strings.EqualFold(etag, hex.EncodeToString(writer.digest.Sum(nil))) {
		stored.Verified = domain.VerificationChecksum
	}
	return stored, nil
}

// Abort stops the request; nothing was stored, S3 being atomic.
func (writer *singleWriter) Abort(context.Context, bool) error {
	writer.pipe.CloseWithError(failures.New(failures.KindCanceled, "The upload was stopped"))
	writer.cancel()
	<-writer.done
	return nil
}

// ResumeOffset is zero: a single upload always starts over.
func (*singleWriter) ResumeOffset() int64 { return 0 }

// partSizeFor returns the part size for a file: the requested one, at least
// 5 MiB, doubled until the file needs at most 10,000 parts.
func partSizeFor(size int64, requested int64) int64 {
	if requested < minimumPartSize {
		requested = defaultPartSize
	}
	for size/requested >= maximumParts {
		requested *= 2
	}
	return requested
}

// timeNow is replaced in tests.
var timeNow = time.Now
