package domain

import "strings"

// S3 provider identifiers.
const (
	ProviderAWS     = "aws"
	ProviderR2      = "r2"
	ProviderB2      = "b2"
	ProviderWasabi  = "wasabi"
	ProviderSpaces  = "spaces"
	ProviderMinIO   = "minio"
	ProviderOther   = "other"
	regionToken     = "<region>"
	accountIDToken  = "<account>"
	defaultS3Region = "us-east-1"
)

// Provider describes what an S3-compatible provider accepts, so that the
// application never sends a header the provider rejects.
type Provider struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// EndpointPattern holds <region> or <account>; empty means the AWS
	// endpoint of the region.
	EndpointPattern string `json:"endpointPattern"`
	// EndpointTyped tells the user must type the endpoint.
	EndpointTyped  bool     `json:"endpointTyped"`
	NeedsAccountID bool     `json:"needsAccountId"`
	Regions        []string `json:"regions"`
	// FixedRegion is the only region the provider uses, such as auto.
	FixedRegion string `json:"fixedRegion"`
	// RegionTyped lets the user type any region.
	RegionTyped    bool     `json:"regionTyped"`
	Addressing     string   `json:"addressing"`
	StorageClasses []string `json:"storageClasses"`
	// StorageClassTyped lets the user type any storage class.
	StorageClassTyped bool     `json:"storageClassTyped"`
	Encryptions       []string `json:"encryptions"`
	ACLs              []string `json:"acls"`
	Versions          bool     `json:"versions"`
}

var awsRegions = []string{
	"us-east-1", "us-east-2", "us-west-1", "us-west-2", "ca-central-1",
	"eu-west-1", "eu-west-2", "eu-west-3", "eu-central-1", "eu-central-2", "eu-north-1", "eu-south-1",
	"ap-northeast-1", "ap-northeast-2", "ap-northeast-3", "ap-southeast-1", "ap-southeast-2", "ap-south-1",
	"sa-east-1", "me-south-1", "af-south-1",
}

var awsStorageClasses = []string{
	"STANDARD", "INTELLIGENT_TIERING", "STANDARD_IA", "ONEZONE_IA",
	"GLACIER_IR", "GLACIER", "DEEP_ARCHIVE", "REDUCED_REDUNDANCY",
}

// ArchiveStorageClasses are classes whose objects must be restored before a
// download.
var ArchiveStorageClasses = []string{"GLACIER", "DEEP_ARCHIVE"}

var providers = []Provider{
	{
		ID: ProviderAWS, Name: "Amazon S3", Regions: awsRegions, Addressing: AddressingVirtual,
		StorageClasses: awsStorageClasses, Encryptions: []string{"AES256", "aws:kms"}, Versions: true,
	},
	{
		ID: ProviderR2, Name: "Cloudflare R2", EndpointPattern: "https://" + accountIDToken + ".r2.cloudflarestorage.com",
		NeedsAccountID: true, FixedRegion: "auto", Addressing: AddressingVirtual,
		StorageClasses: []string{"STANDARD", "STANDARD_IA"},
	},
	{
		ID: ProviderB2, Name: "Backblaze B2", EndpointPattern: "https://s3." + regionToken + ".backblazeb2.com",
		Regions: []string{"us-west-001", "us-west-002", "us-west-004", "us-east-005", "eu-central-003"}, Addressing: AddressingVirtual,
	},
	{
		ID: ProviderWasabi, Name: "Wasabi", EndpointPattern: "https://s3." + regionToken + ".wasabisys.com",
		Regions:    []string{"us-east-1", "us-east-2", "us-central-1", "us-west-1", "eu-central-1", "eu-central-2", "eu-west-1", "eu-west-2", "ap-northeast-1", "ap-northeast-2", "ap-southeast-1", "ap-southeast-2", "ca-central-1"},
		Addressing: AddressingVirtual,
	},
	{
		ID: ProviderSpaces, Name: "DigitalOcean Spaces", EndpointPattern: "https://" + regionToken + ".digitaloceanspaces.com",
		Regions: []string{"nyc3", "sfo2", "sfo3", "ams3", "sgp1", "fra1", "syd1", "blr1", "lon1", "tor1"}, Addressing: AddressingVirtual,
		ACLs: []string{"private", "public-read"},
	},
	{
		ID: ProviderMinIO, Name: "MinIO", EndpointTyped: true, FixedRegion: defaultS3Region, Addressing: AddressingPath,
	},
	{
		ID: ProviderOther, Name: "Other", EndpointTyped: true, RegionTyped: true, Addressing: AddressingAuto, StorageClassTyped: true,
	},
}

// Providers returns every known provider, in the order of the menu.
func Providers() []Provider {
	return append([]Provider{}, providers...)
}

// ProviderPreset returns the provider with this identifier.
func ProviderPreset(identifier string) (Provider, bool) {
	for _, provider := range providers {
		if provider.ID == identifier {
			return provider, true
		}
	}
	return Provider{}, false
}

// ResolveEndpoint returns the endpoint of the options: the one typed, the
// pattern of the provider filled in, or empty for the AWS default.
func (options S3Options) ResolveEndpoint() string {
	if strings.TrimSpace(options.Endpoint) != "" {
		return strings.TrimRight(strings.TrimSpace(options.Endpoint), "/")
	}
	preset, found := ProviderPreset(options.Provider)
	if !found || preset.EndpointPattern == "" {
		return ""
	}
	endpoint := strings.ReplaceAll(preset.EndpointPattern, regionToken, options.ResolveRegion())
	return strings.ReplaceAll(endpoint, accountIDToken, options.AccountID)
}

// ResolveRegion returns the region of the options, the fixed region of the
// provider, or us-east-1.
func (options S3Options) ResolveRegion() string {
	preset, _ := ProviderPreset(options.Provider)
	if preset.FixedRegion != "" && strings.TrimSpace(options.Region) == "" {
		return preset.FixedRegion
	}
	if strings.TrimSpace(options.Region) != "" {
		return strings.TrimSpace(options.Region)
	}
	if preset.FixedRegion != "" {
		return preset.FixedRegion
	}
	return defaultS3Region
}

// UsePathStyle tells whether requests put the bucket in the path. Auto uses
// path style for a typed endpoint that is an address or localhost.
func (options S3Options) UsePathStyle() bool {
	addressing := options.Addressing
	if addressing == "" || addressing == AddressingAuto {
		preset, _ := ProviderPreset(options.Provider)
		addressing = preset.Addressing
	}
	switch addressing {
	case AddressingPath:
		return true
	case AddressingVirtual:
		return false
	}
	endpoint := strings.ToLower(options.Endpoint)
	return strings.Contains(endpoint, "localhost") || strings.Contains(endpoint, "127.0.0.1") || strings.HasPrefix(endpoint, "http://")
}

// r2HostSuffix ends the host of every Cloudflare R2 endpoint.
const r2HostSuffix = ".r2.cloudflarestorage.com"

// r2Jurisdictions are the labels R2 puts between the account and the suffix
// for buckets kept in one jurisdiction.
var r2Jurisdictions = []string{"eu", "fedramp"}

// R2Host is what a Cloudflare R2 host names: ACCOUNT.r2.cloudflarestorage.com,
// ACCOUNT.eu.r2.cloudflarestorage.com, or the same with BUCKET. in front.
type R2Host struct {
	AccountID    string
	Jurisdiction string
	Bucket       string
}

// ParseR2Host reads an R2 host. With suffixOptional it also takes the short
// form ACCOUNT or ACCOUNT.eu that r2:// addresses use.
func ParseR2Host(host string, suffixOptional bool) (R2Host, bool) {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	prefix, found := strings.CutSuffix(host, r2HostSuffix)
	if !found {
		if !suffixOptional || strings.Contains(host, "cloudflarestorage.com") {
			return R2Host{}, false
		}
		prefix = host
	}
	labels := strings.Split(prefix, ".")
	parsed := R2Host{}
	if len(labels) > 1 && containsText(r2Jurisdictions, labels[len(labels)-1]) {
		parsed.Jurisdiction = labels[len(labels)-1]
		labels = labels[:len(labels)-1]
	}
	parsed.AccountID = labels[len(labels)-1]
	parsed.Bucket = strings.Join(labels[:len(labels)-1], ".")
	if parsed.AccountID == "" || strings.ContainsAny(parsed.AccountID, ":/@[]") {
		return R2Host{}, false
	}
	return parsed, true
}

// R2Options returns the S3 options that reach this R2 host. The endpoint is
// typed only for a jurisdiction, which the account pattern cannot express.
func (host R2Host) R2Options() S3Options {
	options := S3Options{Provider: ProviderR2, AccountID: host.AccountID, Bucket: host.Bucket, Addressing: AddressingAuto}
	if host.Jurisdiction != "" {
		options.Endpoint = "https://" + host.AccountID + "." + host.Jurisdiction + r2HostSuffix
	}
	return options
}

// R2ShortHost writes the account, and the jurisdiction of a typed R2
// endpoint, as r2:// addresses write them: ACCOUNT or ACCOUNT.eu.
func (options S3Options) R2ShortHost() string {
	if parsed, ok := ParseR2Host(EndpointHost(options.Endpoint), false); ok {
		if parsed.Jurisdiction != "" {
			return parsed.AccountID + "." + parsed.Jurisdiction
		}
		return parsed.AccountID
	}
	return strings.ToLower(strings.TrimSpace(options.AccountID))
}

// EndpointHost returns the host of an endpoint URL or bare host.
func EndpointHost(endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	if _, rest, found := strings.Cut(endpoint, "://"); found {
		endpoint = rest
	}
	host, _, _ := strings.Cut(endpoint, "/")
	host, _, _ = strings.Cut(host, ":")
	return host
}
