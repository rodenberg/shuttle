package s3

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/smithy-go"

	"shuttle/src/shared/failures"
)

// Error codes of S3 and the compatible providers.
var (
	notFoundCodes       = []string{"NoSuchKey", "NotFound", "NoSuchBucket", "NoSuchUpload"}
	deniedCodes         = []string{"AccessDenied", "AllAccessDisabled", "Forbidden", "AccountProblem"}
	authenticationCodes = []string{"InvalidAccessKeyId", "SignatureDoesNotMatch", "InvalidClientTokenId", "UnrecognizedClientException", "AuthorizationHeaderMalformed", "InvalidToken"}
	expiredCodes        = []string{"ExpiredToken", "ExpiredTokenException", "TokenRefreshRequired", "RequestExpired"}
	unsupportedCodes    = []string{"NotImplemented", "MethodNotAllowed", "XNotImplemented"}
	noSpaceCodes        = []string{"QuotaExceeded", "StorageLimitExceeded", "EntityTooLarge"}
)

// translate turns an error of the SDK into a typed failure with a plain
// message about subject, such as a key or a bucket.
func translate(err error, subject string) error {
	if err == nil {
		return nil
	}
	var failure *failures.Failure
	if errors.As(err, &failure) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return failures.Wrap(failures.KindCanceled, "The operation was canceled", err)
	}
	var certificate *certificateError
	if errors.As(err, &certificate) {
		return failures.Wrap(failures.KindCertificateUntrusted, "The certificate of "+certificate.host+" is not trusted: "+certificate.problem, err)
	}
	if message, expired := ssoExpired(err); expired {
		return failures.Wrap(failures.KindExpiredCredentials, message, err)
	}

	code := ""
	var apiError smithy.APIError
	if errors.As(err, &apiError) {
		code = apiError.ErrorCode()
	}
	status := 0
	var responseError *awshttp.ResponseError
	if errors.As(err, &responseError) {
		status = responseError.HTTPStatusCode()
	}

	switch {
	case contains(notFoundCodes, code) || (code == "" && status == http.StatusNotFound):
		if code == "NoSuchBucket" {
			return failures.Wrap(failures.KindNotFound, fmt.Sprintf("The bucket %s does not exist", subject), err)
		}
		if code == "NoSuchUpload" {
			return failures.Wrap(failures.KindNotFound, "The unfinished upload no longer exists", err)
		}
		return failures.Wrap(failures.KindNotFound, fmt.Sprintf("%s does not exist", subject), err)
	case contains(expiredCodes, code):
		return failures.Wrap(failures.KindExpiredCredentials, "The credentials of this connection have expired", err)
	case contains(authenticationCodes, code):
		return failures.Wrap(failures.KindAuthenticationFailed, "The access key or secret was refused", err)
	case contains(deniedCodes, code) || status == http.StatusForbidden:
		return failures.Wrap(failures.KindPermissionDenied, fmt.Sprintf("Access to %s was denied", subject), err)
	case contains(unsupportedCodes, code) || status == http.StatusNotImplemented:
		return failures.Wrap(failures.KindNotSupported, "This provider does not support this operation", err)
	case contains(noSpaceCodes, code):
		return failures.Wrap(failures.KindNoSpace, "The storage quota is reached", err)
	case code == "BucketNotEmpty":
		return failures.Wrap(failures.KindConflict, fmt.Sprintf("%s is not empty", subject), err)
	case code == "SlowDown" || status == http.StatusServiceUnavailable:
		return failures.Wrap(failures.KindConnectionLost, "The provider asked to slow down", err)
	}
	if isNetworkError(err) {
		return failures.Wrap(failures.KindConnectionLost, "The connection to the provider dropped", err)
	}
	return err
}

// translateDial is translate for the first requests of a connection: a
// network error there means the endpoint cannot be reached.
func translateDial(err error, subject string) error {
	translated := translate(err, subject)
	if failures.Is(translated, failures.KindConnectionLost) && isNetworkError(err) {
		return failures.Wrap(failures.KindUnreachable, "The endpoint cannot be reached", err)
	}
	return translated
}

func isNetworkError(err error) bool {
	var networkError net.Error
	var operationError *net.OpError
	var dnsError *net.DNSError
	return errors.As(err, &networkError) || errors.As(err, &operationError) || errors.As(err, &dnsError)
}

// ssoExpired recognises the errors of an SSO sign-in that ran out, which the
// SDK reports as plain text.
func ssoExpired(err error) (string, bool) {
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "sso") && (strings.Contains(text, "expired") || strings.Contains(text, "refresh") || strings.Contains(text, "token")) {
		return "The SSO sign-in has expired", true
	}
	return "", false
}

// expiredProfileMessage tells how to sign in again with the AWS CLI.
func expiredProfileMessage(profile string) string {
	if profile == "" {
		profile = "default"
	}
	return fmt.Sprintf("The SSO sign-in of the profile %s has expired. Run `aws sso login --profile %s`, then reconnect.", profile, profile)
}

func isNotFound(err error) bool {
	return failures.Is(translate(err, ""), failures.KindNotFound)
}

// errorAs is errors.As, named so callers read naturally.
func errorAs(err error, target any) bool {
	return errors.As(err, target)
}
