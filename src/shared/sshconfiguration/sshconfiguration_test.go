package sshconfiguration

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// writeHome makes a home folder with .ssh files, relative to .ssh.
func writeHome(t *testing.T, files map[string]string) string {
	t.Helper()
	home := t.TempDir()
	for name, content := range files {
		path := filepath.Join(home, ".ssh", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

const sampleConfiguration = `Include conf.d/*
Host prod
  HostName 10.0.0.1
  User deploy
  Port 2222
  IdentityFile ~/.ssh/id_%h
  IdentityFile none
  IdentitiesOnly yes
  ProxyJump bastion
Host legacy
  HostName %h.example.com
  ProxyCommand nc %h %p
Host *.internal !skip.internal
  User wild
Match host matched
  User matcher
Host agent
  IdentityAgent "~/agent.sock"
Host *
  IdentityFile ~/.ssh/fallback
`

func TestResolve(t *testing.T) {
	home := writeHome(t, map[string]string{
		"config":       sampleConfiguration,
		"conf.d/extra": "Host bastion\n  HostName b.example.com\n  User jumper\n",
	})
	configuration, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		alias    string
		expected Host
	}{
		{"prod", Host{
			Alias: "prod", HostName: "10.0.0.1", Port: 2222, User: "deploy", Configured: true,
			IdentityFiles:  []string{filepath.Join(home, ".ssh", "id_10.0.0.1"), filepath.Join(home, ".ssh", "fallback")},
			IdentitiesOnly: true, ProxyJump: "bastion",
		}},
		{"bastion", Host{Alias: "bastion", HostName: "b.example.com", Port: 22, User: "jumper", Configured: true, IdentityFiles: []string{filepath.Join(home, ".ssh", "fallback")}}},
		{"legacy", Host{Alias: "legacy", HostName: "legacy.example.com", Port: 22, Configured: true, ProxyCommand: "nc %h %p", IdentityFiles: []string{filepath.Join(home, ".ssh", "fallback")}}},
		{"db.internal", Host{Alias: "db.internal", HostName: "db.internal", Port: 22, User: "wild", IdentityFiles: []string{filepath.Join(home, ".ssh", "fallback")}}},
		{"skip.internal", Host{Alias: "skip.internal", HostName: "skip.internal", Port: 22, IdentityFiles: []string{filepath.Join(home, ".ssh", "fallback")}}},
		{"agent", Host{Alias: "agent", HostName: "agent", Port: 22, Configured: true, IdentityAgent: filepath.Join(home, "agent.sock"), IdentityFiles: []string{filepath.Join(home, ".ssh", "fallback")}}},
		{"unknown.example.com", Host{Alias: "unknown.example.com", HostName: "unknown.example.com", Port: 22, IdentityFiles: []string{filepath.Join(home, ".ssh", "fallback")}}},
	}
	for _, current := range cases {
		t.Run(current.alias, func(t *testing.T) {
			if got := configuration.Resolve(current.alias); !reflect.DeepEqual(got, current.expected) {
				t.Fatalf("Resolve(%q)\n got %+v\nwant %+v", current.alias, got, current.expected)
			}
		})
	}
}

func TestHostsSkipsWildcardsAndMatchBlocks(t *testing.T) {
	home := writeHome(t, map[string]string{
		"config":       sampleConfiguration,
		"conf.d/extra": "Host bastion\n  HostName b.example.com\n",
	})
	configuration, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"bastion", "prod", "legacy", "agent"}
	if got := configuration.Hosts(); !reflect.DeepEqual(got, expected) {
		t.Fatalf("Hosts gave %v, expected %v", got, expected)
	}
}

func TestIncludeRelativeToHome(t *testing.T) {
	home := writeHome(t, map[string]string{
		"config":            "Include ~/.ssh/nested/*.conf\nInclude relative.conf\n",
		"nested/a.conf":     "Host from-glob\n  Port 2200\n",
		"relative.conf":     "Include nested/deeper.inc\n",
		"nested/deeper.inc": "Host from-deeper\n  User deep\n",
	})
	configuration, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if got := configuration.Resolve("from-glob").Port; got != 2200 {
		t.Fatalf("included port %d", got)
	}
	if got := configuration.Resolve("from-deeper").User; got != "deep" {
		t.Fatalf("nested include user %q", got)
	}
}

func TestIncludeLoopFails(t *testing.T) {
	home := writeHome(t, map[string]string{"config": "Include config\n"})
	if _, err := Load(home); err == nil {
		t.Fatal("an Include loop must fail")
	}
}

func TestMissingConfigurationIsEmpty(t *testing.T) {
	configuration, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(configuration.Hosts()) != 0 {
		t.Fatalf("hosts %v", configuration.Hosts())
	}
	host := configuration.Resolve("server")
	if host.HostName != "server" || host.Port != 22 || host.Configured {
		t.Fatalf("resolve without configuration gave %+v", host)
	}
}

func TestExpandPath(t *testing.T) {
	cases := map[string]string{
		"~":           "/home/user",
		"~/.ssh/id":   "/home/user/.ssh/id",
		`"~/quoted"`:  "/home/user/quoted",
		"/absolute":   "/absolute",
		"relative/id": "relative/id",
	}
	for path, expected := range cases {
		if got := ExpandPath(path, "/home/user"); got != expected {
			t.Errorf("ExpandPath(%q) gave %q, expected %q", path, got, expected)
		}
	}
}

func TestDefaultIdentityFiles(t *testing.T) {
	home := writeHome(t, map[string]string{"id_rsa": "rsa", "id_ed25519": "ed25519", "id_dsa": "dsa"})
	expected := []string{filepath.Join(home, ".ssh", "id_ed25519"), filepath.Join(home, ".ssh", "id_rsa")}
	if got := DefaultIdentityFiles(home); !reflect.DeepEqual(got, expected) {
		t.Fatalf("default keys %v, expected %v", got, expected)
	}
}
