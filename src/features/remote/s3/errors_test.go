package s3

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"

	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"shuttle/src/shared/failures"
)

func responseError(status int, code string) error {
	return &smithy.OperationError{ServiceID: "S3", OperationName: "Test", Err: &awshttp.ResponseError{
		ResponseError: &smithyhttp.ResponseError{
			Response: &smithyhttp.Response{Response: &http.Response{StatusCode: status}},
			Err:      &smithy.GenericAPIError{Code: code, Message: code},
		},
	}}
}

func TestTranslate(t *testing.T) {
	cases := []struct {
		err  error
		kind failures.Kind
	}{
		{responseError(404, "NoSuchKey"), failures.KindNotFound},
		{responseError(404, "NoSuchBucket"), failures.KindNotFound},
		{responseError(404, ""), failures.KindNotFound},
		{responseError(403, "AccessDenied"), failures.KindPermissionDenied},
		{responseError(403, ""), failures.KindPermissionDenied},
		{responseError(403, "InvalidAccessKeyId"), failures.KindAuthenticationFailed},
		{responseError(403, "SignatureDoesNotMatch"), failures.KindAuthenticationFailed},
		{responseError(400, "ExpiredToken"), failures.KindExpiredCredentials},
		{responseError(501, "NotImplemented"), failures.KindNotSupported},
		{responseError(409, "BucketNotEmpty"), failures.KindConflict},
		{responseError(503, "SlowDown"), failures.KindConnectionLost},
		{&net.OpError{Op: "read", Err: errors.New("connection reset")}, failures.KindConnectionLost},
		{context.Canceled, failures.KindCanceled},
		{errors.New("refreshing the SSO token failed: token expired"), failures.KindExpiredCredentials},
		{&certificateError{host: "minio.local", problem: "it is self-signed"}, failures.KindCertificateUntrusted},
	}
	for _, current := range cases {
		got := translate(current.err, "subject")
		if !failures.Is(got, current.kind) {
			t.Errorf("translate(%v) = %v, expected %s", current.err, got, current.kind)
		}
	}
	if translate(nil, "x") != nil {
		t.Error("nil stays nil")
	}
	already := failures.New(failures.KindDenied, "kept")
	if translate(already, "x") != already {
		t.Error("a failure passes unchanged")
	}
}

func TestTranslateDialNetworkErrorsAreUnreachable(t *testing.T) {
	refused := &net.OpError{Op: "dial", Err: errors.New("connection refused")}
	if got := translateDial(refused, ""); !failures.Is(got, failures.KindUnreachable) {
		t.Errorf("dial error gave %v", got)
	}
	if got := translate(refused, ""); !failures.Is(got, failures.KindConnectionLost) {
		t.Errorf("mid-operation error gave %v", got)
	}
}

func TestSSOExpiryMessageNamesTheProfile(t *testing.T) {
	if got := expiredProfileMessage("corp"); got != "The SSO sign-in of the profile corp has expired. Run `aws sso login --profile corp`, then reconnect." {
		t.Errorf("message %q", got)
	}
	if got := expiredProfileMessage(""); !contains([]string{got}, got) || got == "" {
		t.Error("empty profile gives no message")
	}
}
