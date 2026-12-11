package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeConfigFile writes content to a hub.yaml in a fresh temporary directory
// and returns its path.
func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hub.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	return path
}

func TestLoad(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		content      string
		wantListen   []string
		wantLevel    string
		wantErrParts []string
	}{
		{
			name:       "valid IPv4 address",
			content:    "listen: [\"100.64.0.1:8080\"]\nlog:\n  level: warn\n",
			wantListen: []string{"100.64.0.1:8080"},
			wantLevel:  "warn",
		},
		{
			name:       "valid IPv6 address",
			content:    "listen: [\"[fd7a:115c:a1e0::1]:8080\"]\n",
			wantListen: []string{"[fd7a:115c:a1e0::1]:8080"},
			wantLevel:  "info",
		},
		{
			name:       "loopback addresses",
			content:    "listen:\n  - 127.0.0.1:8080\n  - \"[::1]:8080\"\nlog:\n  level: debug\n",
			wantListen: []string{"127.0.0.1:8080", "[::1]:8080"},
			wantLevel:  "debug",
		},
		{
			name:       "absent level defaults to info",
			content:    "listen: [\"127.0.0.1:8080\"]\n",
			wantListen: []string{"127.0.0.1:8080"},
			wantLevel:  DefaultLogLevel,
		},
		{
			name:         "empty file",
			content:      "",
			wantErrParts: []string{"listen is required"},
		},
		{
			name:         "missing listen",
			content:      "log:\n  level: info\n",
			wantErrParts: []string{"listen is required"},
		},
		{
			name:         "empty listen list",
			content:      "listen: []\n",
			wantErrParts: []string{"listen is required"},
		},
		{
			name:         "IPv4 unspecified host",
			content:      "listen: [\"0.0.0.0:8080\"]\n",
			wantErrParts: []string{`listen[0] "0.0.0.0:8080"`, "unspecified"},
		},
		{
			name:         "IPv6 unspecified host",
			content:      "listen: [\"[::]:8080\"]\n",
			wantErrParts: []string{`listen[0] "[::]:8080"`, "unspecified"},
		},
		{
			name:         "IPv4-mapped unspecified host",
			content:      "listen: [\"[::ffff:0.0.0.0]:8080\"]\n",
			wantErrParts: []string{`listen[0] "[::ffff:0.0.0.0]:8080"`, "unspecified"},
		},
		{
			name:         "zoned IPv6 unspecified host",
			content:      "listen: [\"[::%lo]:8080\"]\n",
			wantErrParts: []string{`listen[0] "[::%lo]:8080"`, "unspecified"},
		},
		{
			name:         "empty host",
			content:      "listen: [\":8080\"]\n",
			wantErrParts: []string{`listen[0] ":8080"`, "host is required"},
		},
		{
			name:         "hostname",
			content:      "listen: [\"localhost:8080\"]\n",
			wantErrParts: []string{`listen[0] "localhost:8080"`, "IP address"},
		},
		{
			name:         "port zero",
			content:      "listen: [\"127.0.0.1:0\"]\n",
			wantErrParts: []string{`listen[0] "127.0.0.1:0"`, "port"},
		},
		{
			name:         "port out of range",
			content:      "listen: [\"127.0.0.1:65536\"]\n",
			wantErrParts: []string{`listen[0] "127.0.0.1:65536"`, "port"},
		},
		{
			name:         "missing port",
			content:      "listen: [\"127.0.0.1\"]\n",
			wantErrParts: []string{`listen[0] "127.0.0.1"`, "host:port"},
		},
		{
			name:         "duplicate address",
			content:      "listen:\n  - 127.0.0.1:8080\n  - 127.0.0.1:8080\n",
			wantErrParts: []string{`listen[1] "127.0.0.1:8080"`, "duplicate"},
		},
		{
			name:         "unknown key",
			content:      "listen: [\"127.0.0.1:8080\"]\nlisten_extra: true\n",
			wantErrParts: []string{"listen_extra"},
		},
		{
			name:         "bad level",
			content:      "listen: [\"127.0.0.1:8080\"]\nlog:\n  level: verbose\n",
			wantErrParts: []string{`log.level "verbose"`},
		},
		{
			name:         "second YAML document",
			content:      "listen: [\"127.0.0.1:8080\"]\n---\nlistne: [\"127.0.0.1:9090\"]\n",
			wantErrParts: []string{"single YAML document"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := writeConfigFile(t, tt.content)

			config, err := Load(path)

			if tt.wantErrParts != nil {
				if err == nil {
					t.Fatalf("Load() error = nil, want error containing %q", tt.wantErrParts)
				}
				for _, part := range tt.wantErrParts {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("Load() error = %q, want it to contain %q", err, part)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}
			if !slices.Equal(config.Listen, tt.wantListen) {
				t.Errorf("Listen = %q, want %q", config.Listen, tt.wantListen)
			}
			if config.Log.Level != tt.wantLevel {
				t.Errorf("Log.Level = %q, want %q", config.Log.Level, tt.wantLevel)
			}
		})
	}
}

func TestLoad_MissingFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "absent.yaml")

	_, err := Load(path)

	if err == nil {
		t.Fatal("Load() error = nil, want an error for a missing file")
	}
}

func TestDefaultPath(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	path, err := DefaultPath()

	if err != nil {
		t.Fatalf("DefaultPath() error = %v", err)
	}
	if !strings.HasSuffix(filepath.ToSlash(path), "doolittle/hub.yaml") {
		t.Errorf("DefaultPath() = %q, want it to end with doolittle/hub.yaml", path)
	}
}
