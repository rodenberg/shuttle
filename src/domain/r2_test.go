package domain

import "testing"

func TestParseR2Host(t *testing.T) {
	tests := []struct {
		host           string
		suffixOptional bool
		want           R2Host
		ok             bool
	}{
		{"abc123.r2.cloudflarestorage.com", false, R2Host{AccountID: "abc123"}, true},
		{"ABC123.R2.cloudflarestorage.com.", false, R2Host{AccountID: "abc123"}, true},
		{"abc123.eu.r2.cloudflarestorage.com", false, R2Host{AccountID: "abc123", Jurisdiction: "eu"}, true},
		{"photos.abc123.r2.cloudflarestorage.com", false, R2Host{AccountID: "abc123", Bucket: "photos"}, true},
		{"my.photos.abc123.fedramp.r2.cloudflarestorage.com", false, R2Host{AccountID: "abc123", Jurisdiction: "fedramp", Bucket: "my.photos"}, true},
		{"abc123", true, R2Host{AccountID: "abc123"}, true},
		{"abc123.eu", true, R2Host{AccountID: "abc123", Jurisdiction: "eu"}, true},
		{"abc123", false, R2Host{}, false},
		{"r2.cloudflarestorage.com", false, R2Host{}, false},
		{"s3.amazonaws.com", false, R2Host{}, false},
		{"abc.cloudflarestorage.com", true, R2Host{}, false},
		{"", true, R2Host{}, false},
	}
	for _, test := range tests {
		got, ok := ParseR2Host(test.host, test.suffixOptional)
		if ok != test.ok || got != test.want {
			t.Errorf("ParseR2Host(%q, %v) = %+v, %v; want %+v, %v", test.host, test.suffixOptional, got, ok, test.want, test.ok)
		}
	}
}

func TestR2Options(t *testing.T) {
	plain := R2Host{AccountID: "abc123", Bucket: "photos"}.R2Options()
	if plain.Provider != ProviderR2 || plain.AccountID != "abc123" || plain.Bucket != "photos" || plain.Endpoint != "" {
		t.Fatalf("plain %+v", plain)
	}
	if plain.ResolveEndpoint() != "https://abc123.r2.cloudflarestorage.com" || plain.ResolveRegion() != "auto" {
		t.Fatalf("plain resolves to %q in %q", plain.ResolveEndpoint(), plain.ResolveRegion())
	}
	eu := R2Host{AccountID: "abc123", Jurisdiction: "eu"}.R2Options()
	if eu.ResolveEndpoint() != "https://abc123.eu.r2.cloudflarestorage.com" || eu.R2ShortHost() != "abc123.eu" {
		t.Fatalf("eu %+v resolves to %q", eu, eu.ResolveEndpoint())
	}
}

func TestR2Address(t *testing.T) {
	connection := Connection{
		Protocol:       ProtocolS3,
		Authentication: AuthenticationAccessKey,
		S3:             &S3Options{Provider: ProviderR2, AccountID: "ABC123", Bucket: "photos", AccessKeyID: "key"},
	}
	if address := connection.Address(); address != "r2://key@abc123/photos" {
		t.Fatalf("address %q", address)
	}
	connection.Authentication = AuthenticationEnvironment
	connection.S3.Bucket = ""
	connection.S3.Endpoint = "https://abc123.eu.r2.cloudflarestorage.com"
	if address := connection.Address(); address != "r2://abc123.eu" {
		t.Fatalf("address %q", address)
	}
}
