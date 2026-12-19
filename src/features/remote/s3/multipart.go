package s3

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
)

const (
	minimumPartSize        = 5 * mebibyte
	defaultPartSize        = 16 * mebibyte
	maximumParts           = 10000
	defaultPartConcurrency = 4
)

// resumeState is what is kept with a transfer to continue a multipart upload.
type resumeState struct {
	Bucket   string         `json:"bucket"`
	Key      string         `json:"key"`
	UploadID string         `json:"uploadId"`
	PartSize int64          `json:"partSize"`
	Parts    []finishedPart `json:"parts"`
}

// finishedPart is a part the provider confirmed.
type finishedPart struct {
	Number int32  `json:"number"`
	ETag   string `json:"etag"`
	Size   int64  `json:"size"`
}

// multipartWriter cuts the stream into parts and sends several at once.
type multipartWriter struct {
	fileSystem *FileSystem
	client     *s3.Client
	options    remote.WriteOptions
	bucket     string
	key        string
	uploadID   string
	partSize   int64
	resumeFrom int64

	buffer     []byte
	nextNumber int32
	slots      chan struct{}
	group      sync.WaitGroup
	context    context.Context
	cancel     context.CancelFunc

	// reportMutex makes the resume state callbacks run one at a time, each
	// with a state at least as complete as the one before.
	reportMutex sync.Mutex

	mutex    sync.Mutex
	parts    []finishedPart
	verified bool
	failure  error
}

func (fileSystem *FileSystem) openMultipart(ctx context.Context, client *s3.Client, target location, options remote.WriteOptions) (remote.Writer, error) {
	concurrency := options.PartConcurrency
	if concurrency <= 0 {
		concurrency = defaultPartConcurrency
	}
	uploadContext, cancel := context.WithCancel(ctx)
	writer := &multipartWriter{
		fileSystem: fileSystem, client: client, options: options,
		bucket: target.bucket, key: target.key,
		slots:   make(chan struct{}, concurrency),
		context: uploadContext, cancel: cancel,
		verified: true,
	}
	if options.ResumeState != "" && writer.resume(ctx, options.ResumeState) {
		return writer, nil
	}
	if err := writer.create(ctx); err != nil {
		cancel()
		return nil, err
	}
	return writer, nil
}

// create starts a new multipart upload.
func (writer *multipartWriter) create(ctx context.Context) error {
	settings := writer.fileSystem.settingsFor(writer.key, writer.options)
	writer.fileSystem.log("POST uploads", writer.bucket, writer.key)
	output, err := writer.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket:               aws.String(writer.bucket),
		Key:                  aws.String(writer.key),
		ContentType:          aws.String(settings.contentType),
		Metadata:             settings.metadata,
		StorageClass:         settings.headers.storageClass(),
		ServerSideEncryption: settings.headers.encryption(),
		SSEKMSKeyId:          optional(settings.headers.KMSKeyID),
		ACL:                  settings.headers.acl(),
	})
	if err != nil {
		return translate(err, writer.key)
	}
	writer.uploadID = aws.ToString(output.UploadId)
	writer.partSize = partSizeFor(writer.options.Size, writer.options.PartSize)
	writer.parts = nil
	writer.resumeFrom = 0
	writer.nextNumber = 1
	writer.reportState()
	return nil
}

// resume keeps the parts already on the server, contiguous from the first,
// that match what was recorded. It returns false when the upload is gone
// or belongs to another object, and a new one must start.
func (writer *multipartWriter) resume(ctx context.Context, encoded string) bool {
	var state resumeState
	if json.Unmarshal([]byte(encoded), &state) != nil || state.UploadID == "" || state.Bucket != writer.bucket || state.Key != writer.key || state.PartSize < minimumPartSize {
		return false
	}
	onServer := map[int32]types.Part{}
	paginator := s3.NewListPartsPaginator(writer.client, &s3.ListPartsInput{Bucket: aws.String(state.Bucket), Key: aws.String(state.Key), UploadId: aws.String(state.UploadID)})
	for paginator.HasMorePages() {
		writer.fileSystem.log("LIST parts", state.Bucket, state.Key)
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return false
		}
		for _, part := range page.Parts {
			onServer[aws.ToInt32(part.PartNumber)] = part
		}
	}
	recorded := map[int32]finishedPart{}
	for _, part := range state.Parts {
		recorded[part.Number] = part
	}
	kept := []finishedPart{}
	offset := int64(0)
	for number := int32(1); ; number++ {
		part, found := onServer[number]
		mine, wasRecorded := recorded[number]
		if !found || !wasRecorded || aws.ToInt64(part.Size) != state.PartSize || strings.Trim(aws.ToString(part.ETag), `"`) != mine.ETag {
			break
		}
		kept = append(kept, mine)
		offset += state.PartSize
	}
	writer.uploadID = state.UploadID
	writer.partSize = state.PartSize
	writer.parts = kept
	writer.resumeFrom = offset
	writer.nextNumber = int32(len(kept)) + 1
	writer.reportState()
	return true
}

// ResumeOffset is where the source must be read from: after the kept parts.
func (writer *multipartWriter) ResumeOffset() int64 {
	return writer.resumeFrom
}

func (writer *multipartWriter) Write(data []byte) (int, error) {
	if err := writer.currentFailure(); err != nil {
		return 0, err
	}
	written := 0
	for len(data) > 0 {
		room := int(writer.partSize) - len(writer.buffer)
		take := min(room, len(data))
		writer.buffer = append(writer.buffer, data[:take]...)
		data = data[take:]
		written += take
		if int64(len(writer.buffer)) == writer.partSize {
			if err := writer.sendBuffer(); err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

// sendBuffer uploads the buffer as the next part, waiting for a free slot.
func (writer *multipartWriter) sendBuffer() error {
	if len(writer.buffer) == 0 {
		return nil
	}
	select {
	case writer.slots <- struct{}{}:
	case <-writer.context.Done():
		return translate(writer.context.Err(), writer.key)
	}
	if err := writer.currentFailure(); err != nil {
		<-writer.slots
		return err
	}
	content := writer.buffer
	number := writer.nextNumber
	writer.buffer = make([]byte, 0, writer.partSize)
	writer.nextNumber++
	writer.group.Add(1)
	go func() {
		defer writer.group.Done()
		defer func() { <-writer.slots }()
		writer.uploadPart(number, content)
	}()
	return nil
}

func (writer *multipartWriter) uploadPart(number int32, content []byte) {
	digest := md5.Sum(content)
	writer.fileSystem.log("PUT part "+itoa(int(number)), writer.bucket, writer.key)
	output, err := writer.client.UploadPart(writer.context, &s3.UploadPartInput{
		Bucket:        aws.String(writer.bucket),
		Key:           aws.String(writer.key),
		UploadId:      aws.String(writer.uploadID),
		PartNumber:    aws.Int32(number),
		Body:          bytes.NewReader(content),
		ContentLength: aws.Int64(int64(len(content))),
		ContentMD5:    aws.String(base64.StdEncoding.EncodeToString(digest[:])),
	})
	writer.mutex.Lock()
	if err != nil {
		if writer.failure == nil {
			writer.failure = translate(err, writer.key)
		}
		writer.mutex.Unlock()
		writer.cancel()
		return
	}
	etag := strings.Trim(aws.ToString(output.ETag), `"`)
	if !strings.EqualFold(etag, hex.EncodeToString(digest[:])) {
		writer.verified = false
	}
	writer.parts = append(writer.parts, finishedPart{Number: number, ETag: etag, Size: int64(len(content))})
	writer.mutex.Unlock()
	writer.reportState()
}

// reportState tells the engine what can be resumed, after each part.
func (writer *multipartWriter) reportState() {
	if writer.options.OnResumeState == nil {
		return
	}
	writer.reportMutex.Lock()
	defer writer.reportMutex.Unlock()
	writer.mutex.Lock()
	state := resumeState{Bucket: writer.bucket, Key: writer.key, UploadID: writer.uploadID, PartSize: writer.partSize, Parts: append([]finishedPart{}, writer.parts...)}
	writer.mutex.Unlock()
	sort.Slice(state.Parts, func(first, second int) bool { return state.Parts[first].Number < state.Parts[second].Number })
	encoded, err := json.Marshal(state)
	if err == nil {
		writer.options.OnResumeState(string(encoded))
	}
}

func (writer *multipartWriter) currentFailure() error {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()
	return writer.failure
}

// Commit sends the last part, waits for all and completes the upload.
func (writer *multipartWriter) Commit(ctx context.Context) (remote.Stored, error) {
	if err := writer.sendBuffer(); err != nil {
		writer.group.Wait()
		return remote.Stored{}, err
	}
	writer.group.Wait()
	if err := writer.currentFailure(); err != nil {
		return remote.Stored{}, err
	}
	writer.mutex.Lock()
	parts := append([]finishedPart{}, writer.parts...)
	verified := writer.verified
	writer.mutex.Unlock()
	if len(parts) == 0 {
		// An empty file has no part to complete: store it in one request.
		writer.abortUpload(ctx)
		return writer.putEmpty(ctx)
	}
	sort.Slice(parts, func(first, second int) bool { return parts[first].Number < parts[second].Number })
	completed := make([]types.CompletedPart, 0, len(parts))
	size := int64(0)
	for _, part := range parts {
		completed = append(completed, types.CompletedPart{PartNumber: aws.Int32(part.Number), ETag: aws.String(`"` + part.ETag + `"`)})
		size += part.Size
	}
	writer.fileSystem.log("POST complete", writer.bucket, writer.key)
	output, err := writer.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:          aws.String(writer.bucket),
		Key:             aws.String(writer.key),
		UploadId:        aws.String(writer.uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{Parts: completed},
	})
	writer.cancel()
	if err != nil {
		return remote.Stored{}, translate(err, writer.key)
	}
	stored := remote.Stored{Size: size, ETag: strings.Trim(aws.ToString(output.ETag), `"`)}
	if verified {
		stored.Verified = domain.VerificationChecksum
	}
	return stored, nil
}

func (writer *multipartWriter) putEmpty(ctx context.Context) (remote.Stored, error) {
	settings := writer.fileSystem.settingsFor(writer.key, writer.options)
	writer.fileSystem.log("PUT", writer.bucket, writer.key)
	_, err := writer.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(writer.bucket), Key: aws.String(writer.key), Body: bytes.NewReader(nil),
		ContentLength: aws.Int64(0), ContentType: aws.String(settings.contentType), Metadata: settings.metadata,
		StorageClass: settings.headers.storageClass(), ServerSideEncryption: settings.headers.encryption(),
		SSEKMSKeyId: optional(settings.headers.KMSKeyID), ACL: settings.headers.acl(),
	})
	if err != nil {
		return remote.Stored{}, translate(err, writer.key)
	}
	return remote.Stored{Size: 0}, nil
}

// Abort stops the parts in flight. Without keep, the upload is aborted so
// its parts stop costing money; with keep, it stays for a resume.
func (writer *multipartWriter) Abort(ctx context.Context, keep bool) error {
	writer.cancel()
	writer.group.Wait()
	if keep {
		return nil
	}
	return writer.abortUpload(ctx)
}

func (writer *multipartWriter) abortUpload(ctx context.Context) error {
	writer.fileSystem.log("DELETE upload", writer.bucket, writer.key)
	_, err := writer.client.AbortMultipartUpload(context.WithoutCancel(ctx), &s3.AbortMultipartUploadInput{
		Bucket: aws.String(writer.bucket), Key: aws.String(writer.key), UploadId: aws.String(writer.uploadID),
	})
	if err != nil && !isNotFound(err) {
		return translate(err, writer.key)
	}
	return nil
}

func itoa(value int) string {
	return strconv.Itoa(value)
}
