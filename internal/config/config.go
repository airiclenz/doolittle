// Package config loads and validates the hub configuration file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"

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

// Config is the validated hub configuration.
type Config struct {
	// Listen holds the host:port addresses the hub binds to. Every host is an
	// IP literal that is not an unspecified address; there is at least one
	// entry and no duplicates.
	Listen []string `yaml:"listen"`

	// Log holds the logging settings.
	Log Log `yaml:"log"`
}

// Log holds the logging settings of the hub.
type Log struct {
	// Level is one of debug, info, warn or error; DefaultLogLevel when the
	// file sets none.
	Level string `yaml:"level"`
}

// Load reads the YAML file at path, decodes it into a Config and validates it.
// Unknown keys, more than one YAML document, a missing or empty listen list,
// an invalid listen address and an unknown log level are all errors; each
// error names the offending key and value. An absent log level becomes
// DefaultLogLevel.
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
	if err := validate(config); err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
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

// validate checks the listen addresses and the log level of config.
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
