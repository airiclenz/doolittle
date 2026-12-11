package config

import (
	"fmt"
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

// spacesDocument returns a spaces key listing spaces as written, in order.
func spacesDocument(spaces ...Space) string {
	var builder strings.Builder
	builder.WriteString("spaces:\n")
	for _, space := range spaces {
		fmt.Fprintf(&builder, "  - id: %q\n    path: %q\n", space.ID, space.Path)
	}
	return builder.String()
}

func TestLoad(t *testing.T) {
	t.Parallel()
	spaceRoot := t.TempDir()
	mainPath := filepath.Join(spaceRoot, "main")
	workPath := filepath.Join(spaceRoot, "work")
	oneSpace := spacesDocument(Space{ID: "main", Path: mainPath})
	wantOneSpace := []Space{{ID: "main", Path: mainPath}}
	separator := string(filepath.Separator)
	const validListen = "listen: [\"127.0.0.1:8080\"]\n"

	tests := []struct {
		name         string
		content      string
		wantListen   []string
		wantLevel    string
		wantSpaces   []Space
		wantErrParts []string
	}{
		{
			name:       "valid IPv4 address",
			content:    "listen: [\"100.64.0.1:8080\"]\nlog:\n  level: warn\n" + oneSpace,
			wantListen: []string{"100.64.0.1:8080"},
			wantLevel:  "warn",
			wantSpaces: wantOneSpace,
		},
		{
			name:       "valid IPv6 address",
			content:    "listen: [\"[fd7a:115c:a1e0::1]:8080\"]\n" + oneSpace,
			wantListen: []string{"[fd7a:115c:a1e0::1]:8080"},
			wantLevel:  "info",
			wantSpaces: wantOneSpace,
		},
		{
			name:       "loopback addresses",
			content:    "listen:\n  - 127.0.0.1:8080\n  - \"[::1]:8080\"\nlog:\n  level: debug\n" + oneSpace,
			wantListen: []string{"127.0.0.1:8080", "[::1]:8080"},
			wantLevel:  "debug",
			wantSpaces: wantOneSpace,
		},
		{
			name:       "absent level defaults to info",
			content:    validListen + oneSpace,
			wantListen: []string{"127.0.0.1:8080"},
			wantLevel:  DefaultLogLevel,
			wantSpaces: wantOneSpace,
		},
		{
			name:       "two spaces",
			content:    validListen + spacesDocument(Space{ID: "main", Path: mainPath}, Space{ID: "work-2", Path: workPath}),
			wantListen: []string{"127.0.0.1:8080"},
			wantLevel:  DefaultLogLevel,
			wantSpaces: []Space{{ID: "main", Path: mainPath}, {ID: "work-2", Path: workPath}},
		},
		{
			name:       "space path is cleaned",
			content:    validListen + spacesDocument(Space{ID: "main", Path: workPath + separator + ".." + separator + "main" + separator}),
			wantListen: []string{"127.0.0.1:8080"},
			wantLevel:  DefaultLogLevel,
			wantSpaces: wantOneSpace,
		},
		{
			name:         "missing spaces",
			content:      validListen,
			wantErrParts: []string{"spaces is required"},
		},
		{
			name:         "empty spaces list",
			content:      validListen + "spaces: []\n",
			wantErrParts: []string{"spaces is required"},
		},
		{
			name:         "missing space id",
			content:      validListen + "spaces:\n  - path: " + fmt.Sprintf("%q", mainPath) + "\n",
			wantErrParts: []string{`spaces[0].id ""`, "lowercase letter"},
		},
		{
			name:         "uppercase space id",
			content:      validListen + spacesDocument(Space{ID: "Main", Path: mainPath}),
			wantErrParts: []string{`spaces[0].id "Main"`, "lowercase letter"},
		},
		{
			name:         "space id starting with a digit",
			content:      validListen + spacesDocument(Space{ID: "1main", Path: mainPath}),
			wantErrParts: []string{`spaces[0].id "1main"`, "lowercase letter"},
		},
		{
			name:         "space id too long",
			content:      validListen + spacesDocument(Space{ID: "a" + strings.Repeat("b", 32), Path: mainPath}),
			wantErrParts: []string{`spaces[0].id "a` + strings.Repeat("b", 32) + `"`, "up to 31"},
		},
		{
			name:         "duplicate space id",
			content:      validListen + spacesDocument(Space{ID: "main", Path: mainPath}, Space{ID: "main", Path: workPath}),
			wantErrParts: []string{`spaces[1].id "main"`, "duplicate id"},
		},
		{
			name:         "missing space path",
			content:      validListen + "spaces:\n  - id: main\n",
			wantErrParts: []string{`spaces[0].path ""`, "path is required"},
		},
		{
			name:         "relative space path",
			content:      validListen + spacesDocument(Space{ID: "main", Path: mainPath}, Space{ID: "work", Path: "rel/dir"}),
			wantErrParts: []string{`spaces[1].path "rel/dir"`, "must be an absolute path"},
		},
		{
			name:         "duplicate space path",
			content:      validListen + spacesDocument(Space{ID: "main", Path: mainPath}, Space{ID: "work", Path: mainPath + separator}),
			wantErrParts: []string{`spaces[1].path`, "duplicate path"},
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
			content:      "listen: [\"127.0.0.1:8080\"]\nlog:\n  level: verbose\n" + oneSpace,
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
			if !slices.Equal(config.Spaces, tt.wantSpaces) {
				t.Errorf("Spaces = %+v, want %+v", config.Spaces, tt.wantSpaces)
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

func TestLoad_AI(t *testing.T) {
	t.Parallel()
	base := "listen: [\"127.0.0.1:8080\"]\n" +
		spacesDocument(Space{ID: "main", Path: filepath.Join(t.TempDir(), "main")})
	defaultEffort := Effort{
		Capture: DefaultCaptureEffort,
		Triage:  DefaultTriageEffort,
		Plan:    DefaultPlanEffort,
	}

	tests := []struct {
		name         string
		aiBlock      string
		wantAI       *AI
		wantErrParts []string
		notInErr     []string
	}{
		{
			name:    "no block disables AI",
			aiBlock: "",
			wantAI:  nil,
		},
		{
			name:    "minimal block gets defaults",
			aiBlock: "ai:\n  endpoint: http://127.0.0.1:8000\n",
			wantAI: &AI{
				Endpoint: "http://127.0.0.1:8000",
				Model:    DefaultModel,
				Effort:   defaultEffort,
			},
		},
		{
			name: "full block kept as written",
			aiBlock: "ai:\n  endpoint: https://models.example:8443/llm/\n  model: other\n" +
				"  api_key_env: MODEL_KEY\n" +
				"  effort:\n    capture: off\n    triage: medium\n    plan: max\n",
			wantAI: &AI{
				Endpoint:  "https://models.example:8443/llm/",
				Model:     "other",
				APIKeyEnv: "MODEL_KEY",
				Effort:    Effort{Capture: "off", Triage: "medium", Plan: "max"},
			},
		},
		{
			name:    "partial effort keeps the other defaults",
			aiBlock: "ai:\n  endpoint: http://127.0.0.1:8000\n  effort:\n    triage: low\n",
			wantAI: &AI{
				Endpoint: "http://127.0.0.1:8000",
				Model:    DefaultModel,
				Effort:   Effort{Capture: DefaultCaptureEffort, Triage: "low", Plan: DefaultPlanEffort},
			},
		},
		{
			name:         "empty block is a missing endpoint",
			aiBlock:      "ai: {}\n",
			wantErrParts: []string{`ai.endpoint ""`, "required"},
		},
		{
			name:         "block without endpoint",
			aiBlock:      "ai:\n  model: other\n",
			wantErrParts: []string{`ai.endpoint ""`, "required"},
		},
		{
			name:         "endpoint with an unsupported scheme",
			aiBlock:      "ai:\n  endpoint: ftp://127.0.0.1:8000\n",
			wantErrParts: []string{`ai.endpoint "ftp://127.0.0.1:8000"`, "http or https"},
		},
		{
			name:         "endpoint without a scheme",
			aiBlock:      "ai:\n  endpoint: 127.0.0.1:8000\n",
			wantErrParts: []string{`ai.endpoint "127.0.0.1:8000"`},
		},
		{
			name:         "endpoint without a host",
			aiBlock:      "ai:\n  endpoint: http:///path\n",
			wantErrParts: []string{`ai.endpoint "http:///path"`, "host"},
		},
		{
			name:         "endpoint with a query",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000/?key=1\n",
			wantErrParts: []string{`ai.endpoint "http://127.0.0.1:8000/?key=1"`, "query"},
		},
		{
			name:         "endpoint with an empty query",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000/?\n",
			wantErrParts: []string{`ai.endpoint "http://127.0.0.1:8000/?"`, "query"},
		},
		{
			name:         "endpoint with a fragment",
			aiBlock:      "ai:\n  endpoint: \"http://127.0.0.1:8000/#top\"\n",
			wantErrParts: []string{`ai.endpoint "http://127.0.0.1:8000/#top"`, "fragment"},
		},
		{
			name:         "endpoint ending in /v1",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000/v1\n",
			wantErrParts: []string{`ai.endpoint "http://127.0.0.1:8000/v1"`, "without /v1"},
		},
		{
			name:         "endpoint ending in /v1/",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000/llm/v1/\n",
			wantErrParts: []string{`ai.endpoint "http://127.0.0.1:8000/llm/v1/"`, "without /v1"},
		},
		{
			name:         "api_key_env with a hyphen",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000\n  api_key_env: MODEL-KEY\n",
			wantErrParts: []string{`ai.api_key_env "MODEL-KEY"`},
		},
		{
			name:         "api_key_env starting with a digit",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000\n  api_key_env: 1KEY\n",
			wantErrParts: []string{`ai.api_key_env "1KEY"`},
		},
		{
			name:         "unknown capture effort",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000\n  effort:\n    capture: extreme\n",
			wantErrParts: []string{`ai.effort.capture "extreme"`},
		},
		{
			name:         "unknown triage effort",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000\n  effort:\n    triage: High\n",
			wantErrParts: []string{`ai.effort.triage "High"`},
		},
		{
			name:         "unknown plan effort",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000\n  effort:\n    plan: ultra\n",
			wantErrParts: []string{`ai.effort.plan "ultra"`},
		},
		{
			name:         "endpoint with a user name and password",
			aiBlock:      "ai:\n  endpoint: http://user:s3cret@127.0.0.1:8000\n",
			wantErrParts: []string{`ai.endpoint "http://<redacted>@127.0.0.1:8000"`, "user name or password"},
			notInErr:     []string{"s3cret", "user:"},
		},
		{
			name:         "endpoint with a user name only",
			aiBlock:      "ai:\n  endpoint: https://user@models.example\n",
			wantErrParts: []string{`ai.endpoint "https://<redacted>@models.example"`, "user name or password"},
		},
		{
			name:         "endpoint with a password and another fault",
			aiBlock:      "ai:\n  endpoint: http://user:s3cret@127.0.0.1:8000/?key=1\n",
			wantErrParts: []string{`ai.endpoint "http://<redacted>@127.0.0.1:8000/?key=1"`},
			notInErr:     []string{"s3cret"},
		},
		{
			name:         "unparseable endpoint with a password",
			aiBlock:      "ai:\n  endpoint: http://user:s3cret@127.0.0.1:port\n",
			wantErrParts: []string{`ai.endpoint "http://<redacted>@127.0.0.1:port"`, "not a valid URL"},
			notInErr:     []string{"s3cret"},
		},
		{
			name:         "endpoint with a password and no scheme",
			aiBlock:      "ai:\n  endpoint: user:s3cret@127.0.0.1:8000\n",
			wantErrParts: []string{`ai.endpoint "<redacted>@127.0.0.1:8000"`},
			notInErr:     []string{"s3cret"},
		},
		{
			name:         "unknown key under ai",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000\n  modle: other\n",
			wantErrParts: []string{"modle"},
		},
		{
			name:         "unknown key under ai.effort",
			aiBlock:      "ai:\n  endpoint: http://127.0.0.1:8000\n  effort:\n    triag: low\n",
			wantErrParts: []string{"triag"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := writeConfigFile(t, base+tt.aiBlock)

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
				for _, part := range tt.notInErr {
					if strings.Contains(err.Error(), part) {
						t.Errorf("Load() error = %q, want it not to contain %q", err, part)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}
			if tt.wantAI == nil {
				if config.AI != nil {
					t.Errorf("AI = %+v, want nil", *config.AI)
				}
				return
			}
			if config.AI == nil {
				t.Fatalf("AI = nil, want %+v", *tt.wantAI)
			}
			if *config.AI != *tt.wantAI {
				t.Errorf("AI = %+v, want %+v", *config.AI, *tt.wantAI)
			}
		})
	}
}
