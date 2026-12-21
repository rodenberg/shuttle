package importers

import (
	"fmt"
	"path/filepath"

	"shuttle/src/domain"
	"shuttle/src/shared/awsconfiguration"
)

// awsFolder holds the connections imported from the AWS profiles.
const awsFolder = "AWS"

// readAWS makes one S3 connection per profile that signs in with the
// profile, so nothing is copied out of the AWS files.
func readAWS(home string) ([]found, string, error) {
	location := filepath.Join(home, ".aws")
	profiles, err := awsconfiguration.Profiles(home)
	if err != nil {
		return nil, location, fmt.Errorf("reading the AWS profiles: %w", err)
	}
	entries := []found{}
	for _, profile := range profiles {
		options := &domain.S3Options{
			Provider:   domain.ProviderAWS,
			Region:     profile.Region,
			Profile:    profile.Name,
			Addressing: domain.AddressingAuto,
		}
		if profile.Endpoint != "" && !applyR2(options, domain.EndpointHost(profile.Endpoint)) {
			options.Provider = domain.ProviderOther
			options.Endpoint = profile.Endpoint
		}
		connection := domain.Connection{
			Name:           "aws-" + profile.Name,
			Protocol:       domain.ProtocolS3,
			Authentication: domain.AuthenticationProfile,
			S3:             options,
		}.WithDefaults()
		entries = append(entries, found{folder: awsFolder, connection: connection})
	}
	return entries, location, nil
}
