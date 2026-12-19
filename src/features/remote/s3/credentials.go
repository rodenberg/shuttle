package s3

import (
	"context"
	"net/http"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/ec2/imds"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/awsconfiguration"
	"shuttle/src/shared/failures"
)

// Environment variables read by the "Environment" sign-in.
const (
	accessKeyVariable    = "AWS_ACCESS_KEY_ID"
	secretKeyVariable    = "AWS_SECRET_ACCESS_KEY"
	sessionTokenVariable = "AWS_SESSION_TOKEN"
)

// loadConfiguration builds the SDK configuration of a connection: its
// credentials, region and HTTP client. Only the profile sign-in reads the
// shared AWS files; the others never look at them.
func loadConfiguration(ctx context.Context, connection domain.Connection, environment remote.Environment, client *http.Client) (aws.Config, error) {
	options := *connection.S3
	loadOptions := []func(*config.LoadOptions) error{
		config.WithHTTPClient(client),
		config.WithEC2IMDSClientEnableState(imds.ClientDisabled),
		config.WithRequestChecksumCalculation(aws.RequestChecksumCalculationWhenRequired),
		config.WithResponseChecksumValidation(aws.ResponseChecksumValidationWhenRequired),
	}

	switch connection.Authentication {
	case domain.AuthenticationProfile:
		home := homeOf(environment)
		configFile, credentialsFile := awsconfiguration.Files(home)
		profile := options.Profile
		if profile == "" {
			profile = awsconfiguration.DefaultProfile
		}
		loadOptions = append(loadOptions,
			config.WithSharedConfigProfile(profile),
			config.WithSharedConfigFiles([]string{configFile}),
			config.WithSharedCredentialsFiles([]string{credentialsFile}),
		)
		if options.Region != "" {
			loadOptions = append(loadOptions, config.WithRegion(options.Region))
		}
	case domain.AuthenticationEnvironment:
		accessKey, secretKey := os.Getenv(accessKeyVariable), os.Getenv(secretKeyVariable)
		if accessKey == "" || secretKey == "" {
			return aws.Config{}, failures.New(failures.KindAuthenticationFailed, "AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are not set in the environment of the application")
		}
		loadOptions = append(loadOptions, withoutSharedFiles()...)
		loadOptions = append(loadOptions,
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, os.Getenv(sessionTokenVariable))),
			config.WithRegion(options.ResolveRegion()),
		)
	default:
		secret, err := secretAccessKey(ctx, connection, environment)
		if err != nil {
			return aws.Config{}, err
		}
		sessionToken, _ := secretOf(environment, domain.SecretSessionToken)
		loadOptions = append(loadOptions, withoutSharedFiles()...)
		loadOptions = append(loadOptions,
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(options.AccessKeyID, secret, sessionToken)),
			config.WithRegion(options.ResolveRegion()),
		)
	}

	configuration, err := config.LoadDefaultConfig(ctx, loadOptions...)
	if err != nil {
		if connection.Authentication == domain.AuthenticationProfile {
			return aws.Config{}, failures.Wrap(failures.KindAuthenticationFailed, "The profile "+options.Profile+" cannot be read: "+err.Error(), err)
		}
		return aws.Config{}, translateDial(err, "the configuration")
	}
	if configuration.Region == "" {
		configuration.Region = options.ResolveRegion()
	}
	return configuration, nil
}

// withoutSharedFiles keeps the SDK away from ~/.aws for the sign-ins that do
// not use it.
func withoutSharedFiles() []func(*config.LoadOptions) error {
	return []func(*config.LoadOptions) error{
		config.WithSharedConfigFiles([]string{}),
		config.WithSharedCredentialsFiles([]string{}),
	}
}

// secretAccessKey returns the stored secret, or asks for it.
func secretAccessKey(ctx context.Context, connection domain.Connection, environment remote.Environment) (string, error) {
	if secret, found := secretOf(environment, domain.SecretSecretAccessKey); found && secret != "" {
		return secret, nil
	}
	if !environment.Interactive || environment.Prompts == nil {
		return "", failures.New(failures.KindAuthenticationFailed, "No secret access key is stored for this connection")
	}
	answer, err := environment.Prompts.Ask(ctx, domain.Prompt{
		Kind:      domain.PromptSecret,
		SessionID: environment.SessionID,
		Title:     "Secret access key for " + connection.Name,
		Message:   "Type the secret access key of " + connection.S3.AccessKeyID + ".",
		Details:   map[string]string{"purpose": domain.SecretSecretAccessKey, "accessKeyId": connection.S3.AccessKeyID},
		Choices:   []string{domain.ChoiceCancel, domain.ChoiceContinue},
	})
	if err != nil {
		return "", err
	}
	if answer.Choice == domain.ChoiceCancel || answer.Value == "" {
		return "", failures.New(failures.KindCanceled, "No secret access key was given")
	}
	if environment.Secrets != nil {
		environment.Secrets.Remember(domain.SecretSecretAccessKey, answer.Value, answer.Remember)
	}
	return answer.Value, nil
}

func secretOf(environment remote.Environment, name string) (string, bool) {
	if environment.Secrets == nil {
		return "", false
	}
	return environment.Secrets.Secret(name)
}

func homeOf(environment remote.Environment) string {
	if environment.HomeDirectory != "" {
		return environment.HomeDirectory
	}
	home, _ := os.UserHomeDir()
	return home
}
