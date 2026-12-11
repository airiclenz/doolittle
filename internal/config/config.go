// Package config loads and validates the hub configuration file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// configDirName is the directory under the user config directory that holds
// the hub configuration. It is the one place the product name appears in this
// package, so a rename touches only this constant.
const configDirName = "doolittle"

// configFileName is the hub configuration file inside configDirName.
const configFileName = "hub.yaml"

// DefaultLogLevel is the log level used when the file sets none.
const DefaultLogLevel = "info"

// validLogLevels is the allow-list for log.level.
var validLogLevels = map[string]bool{
	"debug": true,
	"info":  true,
	"warn":  true,
	"error": true,
}

// spaceIDPattern is the allow-list for spaces[].id: a lowercase letter, then
// up to 31 lowercase letters, digits or hyphens.
var spaceIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// DefaultModel is the model the hub asks the model server for when the ai
// block names none.
const DefaultModel = "local/Qwen4-35B-A3B-UD-IQ4_XS"

// Default reasoning efforts per AI job kind, used when the ai.effort block
// leaves a kind unset.
const (
	DefaultCaptureEffort = "low"
	DefaultTriageEffort  = "high"
	DefaultPlanEffort    = "high"
)

// validEfforts is the allow-list for the ai.effort values. It mirrors the
// effort names of the AI engine without importing it.
var validEfforts = map[string]bool{
	"off":     true,
	"none":    true,
	"minimal": true,
	"low":     true,
	"medium":  true,
	"high":    true,
	"xhigh":   true,
	"max":     true,
}

// envVarNamePattern is the allow-list for ai.api_key_env: a portable
// environment variable name.
var envVarNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Config is the validated hub configuration.
type Config struct {
	// Listen holds the host:port addresses the hub binds to. Every host is an
	// IP literal that is not an unspecified address; there is at least one
	// entry and no duplicates.
	Listen []string `yaml:"listen"`

	// Log holds the logging settings.
	Log Log `yaml:"log"`

	// Spaces holds the spaces the hub serves. There is at least one entry;
	// ids and paths are unique.
	Spaces []Space `yaml:"spaces"`

	// AI holds the model server settings. It is nil when the file has no ai
	// block, which means the AI is disabled.
	AI *AI `yaml:"ai"`
}

// AI holds the settings of the model server the hub's AI talks to.
type AI struct {
	// Endpoint is the base URL of the OpenAI-compatible model server: http or
	// https, with a host, no query or fragment, and no trailing /v1.
	Endpoint string `yaml:"endpoint"`

	// Model is the model name sent to the server; DefaultModel when the file
	// sets none.
	Model string `yaml:"model"`

	// APIKeyEnv names the environment variable that holds the API key, or is
	// empty when the server needs none. Load never reads the variable.
	APIKeyEnv string `yaml:"api_key_env"`

	// Effort holds the reasoning effort per AI job kind.
	Effort Effort `yaml:"effort"`
}

// Effort holds the reasoning effort for each AI job kind. Each value is one of
// off, none, minimal, low, medium, high, xhigh or max; an unset kind gets its
// default (DefaultCaptureEffort, DefaultTriageEffort, DefaultPlanEffort).
type Effort struct {
	// Capture is the effort for capture jobs.
	Capture string `yaml:"capture"`

	// Triage is the effort for triage jobs.
	Triage string `yaml:"triage"`

	// Plan is the effort for plan jobs.
	Plan string `yaml:"plan"`
}

// Space is one configured space: a data repository the hub serves.
type Space struct {
	// ID names the space: a lowercase letter followed by up to 31 lowercase
	// letters, digits or hyphens.
	ID string `yaml:"id"`

	// Path is the absolute, cleaned path of the space's data repository.
	Path string `yaml:"path"`
}

// Log holds the logging settings of the hub.
type Log struct {
	// Level is one of debug, info, warn or error; DefaultLogLevel when the
	// file sets none.
	Level string `yaml:"level"`
}

// Load reads the YAML file at path, decodes it into a Config and validates it.
// Unknown keys, more than one YAML document, a missing or empty listen list,
// an invalid listen address, an unknown log level, a missing or empty spaces
// list, a bad or duplicate space id and a missing, relative or duplicate space
// path are all errors; each error names the offending key and value. An absent
// log level becomes DefaultLogLevel, and every space path is returned cleaned
// (filepath.Clean). The ai block is optional: without it AI is nil; with it,
// a missing or malformed endpoint, a malformed api_key_env name and an unknown
// effort are errors, and an absent model or effort gets its default.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	config, err := decode(data)
	if err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}

	if config.Log.Level == "" {
		config.Log.Level = DefaultLogLevel
	}
	if config.AI != nil {
		applyAIDefaults(config.AI)
	}
	if err := validate(config); err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	for index := range config.Spaces {
		config.Spaces[index].Path = filepath.Clean(config.Spaces[index].Path)
	}
	return config, nil
}

// DefaultPath returns the conventional location of the hub configuration file
// inside the user config directory (os.UserConfigDir). It fails when that
// directory cannot be determined.
func DefaultPath() (string, error) {
	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config directory: %w", err)
	}
	return filepath.Join(userConfigDir, configDirName, configFileName), nil
}

// decode parses data as exactly one YAML document with no unknown keys. An
// empty document yields the zero Config, which validate then rejects.
func decode(data []byte) (Config, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	var config Config
	if err := decoder.Decode(&config); err != nil {
		if errors.Is(err, io.EOF) {
			return Config{}, nil
		}
		return Config{}, err
	}

	// A second document would otherwise be ignored silently, typos and all.
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return Config{}, errors.New("config must be a single YAML document")
	}
	return config, nil
}

// applyAIDefaults fills the model and each effort that ai leaves empty.
func applyAIDefaults(ai *AI) {
	if ai.Model == "" {
		ai.Model = DefaultModel
	}
	if ai.Effort.Capture == "" {
		ai.Effort.Capture = DefaultCaptureEffort
	}
	if ai.Effort.Triage == "" {
		ai.Effort.Triage = DefaultTriageEffort
	}
	if ai.Effort.Plan == "" {
		ai.Effort.Plan = DefaultPlanEffort
	}
}

// validate checks the listen addresses, the log level, the spaces and the ai
// block of config.
func validate(config Config) error {
	if len(config.Listen) == 0 {
		return errors.New("listen is required: give at least one host:port address")
	}

	seen := make(map[netip.AddrPort]bool, len(config.Listen))
	for index, address := range config.Listen {
		addrPort, err := parseListenAddress(address)
		if err != nil {
			return fmt.Errorf("listen[%d] %q: %w", index, address, err)
		}
		if seen[addrPort] {
			return fmt.Errorf("listen[%d] %q: duplicate address", index, address)
		}
		seen[addrPort] = true
	}

	if !validLogLevels[config.Log.Level] {
		return fmt.Errorf(
			"log.level %q: must be one of debug, info, warn, error",
			config.Log.Level,
		)
	}
	if err := validateSpaces(config.Spaces); err != nil {
		return err
	}
	if config.AI != nil {
		return validateAI(*config.AI)
	}
	return nil
}

// validateAI checks the endpoint, the api_key_env name and the efforts of an
// ai block whose defaults are already applied.
func validateAI(ai AI) error {
	if err := validateEndpoint(ai.Endpoint); err != nil {
		return fmt.Errorf("ai.endpoint %q: %w", redactUserinfo(ai.Endpoint), err)
	}
	if ai.APIKeyEnv != "" && !envVarNamePattern.MatchString(ai.APIKeyEnv) {
		return fmt.Errorf(
			"ai.api_key_env %q: must be an environment variable name (a letter or underscore followed by letters, digits or underscores)",
			ai.APIKeyEnv,
		)
	}

	efforts := []struct {
		key   string
		value string
	}{
		{key: "capture", value: ai.Effort.Capture},
		{key: "triage", value: ai.Effort.Triage},
		{key: "plan", value: ai.Effort.Plan},
	}
	for _, effort := range efforts {
		if !validEfforts[effort.value] {
			return fmt.Errorf(
				"ai.effort.%s %q: must be one of off, none, minimal, low, medium, high, xhigh, max",
				effort.key,
				effort.value,
			)
		}
	}
	return nil
}

// validateEndpoint checks that endpoint is an http or https URL with a host,
// no user name or password, no query or fragment, and no path ending in /v1:
// the client adds the API version itself.
func validateEndpoint(endpoint string) error {
	if endpoint == "" {
		return errors.New("endpoint is required: give the model server base URL")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return errors.New("not a valid URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("scheme must be http or https")
	}
	if parsed.Host == "" {
		return errors.New("host is required")
	}
	if parsed.User != nil {
		return errors.New("must not carry a user name or password: give the API key through api_key_env")
	}
	if parsed.RawQuery != "" || parsed.ForceQuery {
		return errors.New("must not have a query")
	}
	if parsed.Fragment != "" || strings.HasSuffix(endpoint, "#") {
		return errors.New("must not have a fragment")
	}
	if strings.HasSuffix(parsed.Path, "/v1") || strings.HasSuffix(parsed.Path, "/v1/") {
		return errors.New("give the server base URL without /v1")
	}
	return nil
}

// redactUserinfo returns endpoint with everything between its scheme and its
// last @ replaced by <redacted>, so an error can quote it without a password.
// It works on the text, not a parsed URL, because an endpoint that fails to
// parse can still carry a password.
func redactUserinfo(endpoint string) string {
	start := 0
	if index := strings.Index(endpoint, "://"); index >= 0 {
		start = index + len("://")
	}
	at := strings.LastIndex(endpoint[start:], "@")
	if at < 0 {
		return endpoint
	}
	return endpoint[:start] + "<redacted>" + endpoint[start+at:]
}

// validateSpaces checks that spaces is not empty, that every id matches
// spaceIDPattern, that every path is absolute, and that no id or path appears
// twice. Paths are compared cleaned, so /data/main and /data/main/ are one
// path; errors quote the path as written.
func validateSpaces(spaces []Space) error {
	if len(spaces) == 0 {
		return errors.New("spaces is required: give at least one space with an id and an absolute path")
	}

	seenIDs := make(map[string]bool, len(spaces))
	seenPaths := make(map[string]bool, len(spaces))
	for index, space := range spaces {
		if !spaceIDPattern.MatchString(space.ID) {
			return fmt.Errorf(
				"spaces[%d].id %q: must be a lowercase letter followed by up to 31 lowercase letters, digits or hyphens",
				index,
				space.ID,
			)
		}
		if seenIDs[space.ID] {
			return fmt.Errorf("spaces[%d].id %q: duplicate id", index, space.ID)
		}
		seenIDs[space.ID] = true

		if space.Path == "" {
			return fmt.Errorf("spaces[%d].path %q: path is required", index, space.Path)
		}
		if !filepath.IsAbs(space.Path) {
			return fmt.Errorf("spaces[%d].path %q: must be an absolute path", index, space.Path)
		}
		cleanedPath := filepath.Clean(space.Path)
		if seenPaths[cleanedPath] {
			return fmt.Errorf("spaces[%d].path %q: duplicate path", index, space.Path)
		}
		seenPaths[cleanedPath] = true
	}
	return nil
}

// parseListenAddress parses a host:port listen address whose host is an IP
// literal other than an unspecified address and whose port is 1-65535.
func parseListenAddress(address string) (netip.AddrPort, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return netip.AddrPort{}, fmt.Errorf("not a host:port address: %w", err)
	}
	if host == "" {
		return netip.AddrPort{}, errors.New("host is required; binding to all interfaces is not allowed")
	}

	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.AddrPort{}, errors.New("host must be an IP address, not a name")
	}
	// Drop the zone and unmap so that ::%lo and ::ffff:0.0.0.0, which
	// net.Listen binds as [::], are caught too.
	if addr.WithZone("").Unmap().IsUnspecified() {
		return netip.AddrPort{}, errors.New("host must not be an unspecified address; binding to all interfaces is not allowed")
	}

	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return netip.AddrPort{}, errors.New("port must be a number from 1 to 65535")
	}
	return netip.AddrPortFrom(addr, uint16(portNumber)), nil
}
