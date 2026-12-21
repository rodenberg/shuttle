package importers

import (
	"strconv"
	"strings"

	"shuttle/src/domain"
)

// firstCopyNumber is the number given to the second connection of a name.
const firstCopyNumber = 2

// nameRegistry hands out names unique without regard to case.
type nameRegistry struct {
	used map[string]bool
}

func newNameRegistry(existing []domain.Connection) *nameRegistry {
	registry := &nameRegistry{used: map[string]bool{}}
	for _, connection := range existing {
		registry.used[strings.ToLower(connection.Name)] = true
	}
	return registry
}

// unique returns the name, or the name with " (2)", " (3)" when taken, and
// reserves it.
func (registry *nameRegistry) unique(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Imported connection"
	}
	candidate := name
	for number := firstCopyNumber; registry.used[strings.ToLower(candidate)]; number++ {
		candidate = name + " (" + strconv.Itoa(number) + ")"
	}
	registry.used[strings.ToLower(candidate)] = true
	return candidate
}

// matchesExisting tells whether a saved connection has the same name, or
// reaches the same place as the same user.
func matchesExisting(connection domain.Connection, existing []domain.Connection) bool {
	identity := identityOf(connection)
	for _, saved := range existing {
		if strings.EqualFold(saved.Name, connection.Name) || identityOf(saved) == identity {
			return true
		}
	}
	return false
}

func identityOf(connection domain.Connection) string {
	if connection.Protocol == domain.ProtocolS3 && connection.S3 != nil {
		return strings.Join([]string{"s3", connection.S3.Provider, connection.S3.Endpoint, connection.S3.Profile, connection.S3.AccessKeyID, connection.S3.Bucket}, "|")
	}
	return strings.Join([]string{
		string(connection.Protocol),
		strings.ToLower(connection.Host),
		strconv.Itoa(connection.EffectivePort()),
		connection.User,
	}, "|")
}

// applyR2 turns S3 options of a Cloudflare R2 host into R2 options, keeping
// the region-free defaults of the provider. It tells whether the host was R2.
func applyR2(options *domain.S3Options, host string) bool {
	parsed, ok := domain.ParseR2Host(host, false)
	if !ok {
		return false
	}
	r2 := parsed.R2Options()
	options.Provider, options.AccountID, options.Endpoint, options.Region = r2.Provider, r2.AccountID, r2.Endpoint, ""
	options.Addressing = domain.AddressingAuto
	if options.Bucket == "" {
		options.Bucket = r2.Bucket
	}
	return true
}
