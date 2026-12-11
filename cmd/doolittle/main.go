// Command doolittle runs the hub: it loads the hub configuration, logs as text
// to stderr at the configured level, opens or creates every configured space,
// serves on the configured addresses and stops cleanly on SIGINT or SIGTERM,
// closing the spaces.
//
// Usage:
//
//	doolittle [-config <file>]
//
// Without -config the file is read from its default location in the user
// config directory. The exit code is 0 after a clean stop, 1 when the config
// is missing or invalid, a space cannot be opened or the hub fails while
// running, and 2 on a usage error.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/airiclenz/doolittle/internal/config"
	"github.com/airiclenz/doolittle/internal/server"
	"github.com/airiclenz/doolittle/internal/space"
)

// programName prefixes every error the command prints and names its flag set.
const programName = "doolittle"

// Exit codes of the command.
const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// errUsage marks a command-line error whose message the flag set has already
// printed.
var errUsage = errors.New("usage error")

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stderr))
}

// run parses args, loads the configuration, opens or creates the configured
// spaces and runs the hub until ctx is cancelled or the process receives
// SIGINT or SIGTERM, then closes the spaces. It writes logs and errors to
// stderr and returns the process exit code: exitOK after a clean stop or -h,
// exitFailure when the config cannot be loaded, a space cannot be opened or
// the server fails, exitUsage on a bad flag or argument.
func run(ctx context.Context, args []string, stderr io.Writer) int {
	configPath, err := parseArgs(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return exitUsage
	}

	configPath, err = resolveConfigPath(configPath)
	if err != nil {
		return fail(stderr, err)
	}
	hubConfig, err := config.Load(configPath)
	if err != nil {
		return fail(stderr, err)
	}

	logger, err := newLogger(stderr, hubConfig.Log.Level)
	if err != nil {
		return fail(stderr, err)
	}
	logger.Info("config loaded", "path", configPath)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	spaces, err := space.OpenAll(ctx, spaceConfigs(hubConfig.Spaces))
	if err != nil {
		return fail(stderr, err)
	}
	defer closeSpaces(spaces, logger)
	for _, configured := range hubConfig.Spaces {
		logger.Info("space ready", "id", configured.ID, "path", configured.Path)
	}

	if err := server.Run(ctx, hubConfig.Listen, logger); err != nil {
		return fail(stderr, err)
	}
	return exitOK
}

// parseArgs parses the command line and returns the -config value, empty when
// the flag is not given. A bad flag or a positional argument is reported on
// stderr and returned as errUsage; -h prints usage and returns flag.ErrHelp.
func parseArgs(args []string, stderr io.Writer) (string, error) {
	flagSet := flag.NewFlagSet(programName, flag.ContinueOnError)
	flagSet.SetOutput(stderr)
	configPath := flagSet.String(
		"config",
		"",
		"path of the hub configuration file (default: the hub file in the user config directory)",
	)

	if err := flagSet.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", err
		}
		return "", errUsage
	}
	if flagSet.NArg() > 0 {
		fmt.Fprintf(stderr, "%s: unexpected argument %q\n", programName, flagSet.Arg(0))
		flagSet.Usage()
		return "", errUsage
	}
	return *configPath, nil
}

// resolveConfigPath returns configPath, or config.DefaultPath when configPath
// is empty. The default is resolved only then, so a given path works without
// a user config directory.
func resolveConfigPath(configPath string) (string, error) {
	if configPath != "" {
		return configPath, nil
	}
	return config.DefaultPath()
}

// spaceConfigs returns the spaces of the hub configuration as the configs
// space.OpenAll takes, in the same order.
func spaceConfigs(configured []config.Space) []space.Config {
	configs := make([]space.Config, 0, len(configured))
	for _, entry := range configured {
		configs = append(configs, space.Config{ID: entry.ID, Path: entry.Path})
	}
	return configs
}

// closeSpaces closes spaces when the hub stops and logs a space that fails to
// close; the hub has stopped serving by then, so the exit code stays as is.
func closeSpaces(spaces *space.Set, logger *slog.Logger) {
	if err := spaces.Close(); err != nil {
		logger.Error("close spaces", "error", err)
	}
}

// newLogger returns a text logger writing to stderr that drops records below
// levelName, one of the levels config.Load accepts.
func newLogger(stderr io.Writer, levelName string) (*slog.Logger, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(levelName)); err != nil {
		return nil, fmt.Errorf("log.level %q: %w", levelName, err)
	}
	handler := slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level})
	return slog.New(handler), nil
}

// fail prints err as one "doolittle: <error>" line on stderr and returns
// exitFailure.
func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "%s: %v\n", programName, err)
	return exitFailure
}
