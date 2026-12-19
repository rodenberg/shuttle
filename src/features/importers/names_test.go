package importers

import (
	"testing"

	"shuttle/src/domain"
)

func TestNameRegistryUnique(t *testing.T) {
	registry := newNameRegistry([]domain.Connection{{Name: "Prod"}})
	tests := []struct{ name, expected string }{
		{"prod", "prod (2)"},
		{"PROD", "PROD (3)"},
		{"staging", "staging"},
		{"Staging", "Staging (2)"},
		{"  ", "Imported connection"},
		{"", "Imported connection (2)"},
	}
	for _, test := range tests {
		if got := registry.unique(test.name); got != test.expected {
			t.Errorf("unique(%q) = %q, expected %q", test.name, got, test.expected)
		}
	}
}

func TestMatchesExisting(t *testing.T) {
	existing := []domain.Connection{
		{Name: "Prod", Protocol: domain.ProtocolSFTP, Host: "Prod.Example.com", User: "deploy"},
		{Name: "Exports", Protocol: domain.ProtocolS3, S3: &domain.S3Options{Provider: domain.ProviderAWS, Profile: "prod", Bucket: "exports"}},
	}
	tests := []struct {
		name       string
		connection domain.Connection
		expected   bool
	}{
		{"same name", domain.Connection{Name: "prod", Protocol: domain.ProtocolFTP, Host: "other"}, true},
		{"same address, default port", domain.Connection{Name: "x", Protocol: domain.ProtocolSFTP, Host: "prod.example.com", Port: 22, User: "deploy"}, true},
		{"other user", domain.Connection{Name: "x", Protocol: domain.ProtocolSFTP, Host: "prod.example.com", User: "root"}, false},
		{"other port", domain.Connection{Name: "x", Protocol: domain.ProtocolSFTP, Host: "prod.example.com", Port: 2222, User: "deploy"}, false},
		{"same S3 profile and bucket", domain.Connection{Name: "y", Protocol: domain.ProtocolS3, S3: &domain.S3Options{Provider: domain.ProviderAWS, Profile: "prod", Bucket: "exports"}}, true},
		{"other bucket", domain.Connection{Name: "y", Protocol: domain.ProtocolS3, S3: &domain.S3Options{Provider: domain.ProviderAWS, Profile: "prod", Bucket: "logs"}}, false},
	}
	for _, test := range tests {
		if got := matchesExisting(test.connection, existing); got != test.expected {
			t.Errorf("%s: matchesExisting = %v, expected %v", test.name, got, test.expected)
		}
	}
}
