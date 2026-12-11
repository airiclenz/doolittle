// Command doolittle runs the hub: it loads the hub configuration, logs as text
// to stderr at the configured level, reads the model server's API key from the
// environment, opens or creates every configured space, starts the AI
// assistant, serves on the configured addresses and stops cleanly on SIGINT or
// SIGTERM, closing the assistant and then the spaces. Every committed task
// write is published to the clients streaming GET /events.
//
// The AI is optional: without an ai block in the configuration the hub logs
// "ai disabled" and runs without it. With the block, the hub probes the model
// server once at start, without delaying serving, and logs "ai available" or
// "ai unavailable"; an unreachable model server never stops the hub.
//
// Usage:
//
//	doolittle [-config <file>]
//
// Without -config the file is read from its default location in the user
// config directory. The exit code is 0 after a clean stop, 1 when the config
// is missing or invalid, the environment variable ai.api_key_env names is unset
// or empty, a space cannot be opened, the assistant cannot be built or the hub
// fails while running, and 2 on a usage error.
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

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/config"
	"github.com/airiclenz/doolittle/internal/events"
	"github.com/airiclenz/doolittle/internal/server"
	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
	"github.com/airiclenz/doolittle/internal/tasktools"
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

// run parses args, loads the configuration, reads the API key, opens or
// creates the configured spaces, starts the assistant and probes its model
// server in the background, and runs the hub until ctx is cancelled or the
// process receives SIGINT or SIGTERM. It then waits for that first probe,
// closes the assistant and closes the spaces, in that order. The API key is
// read before any space is opened, so a missing key creates no space.
//
// It writes logs and errors to stderr and returns the process exit code:
// exitOK after a clean stop or -h, exitFailure when the config cannot be
// loaded, the API key variable is unset or empty, a space cannot be opened,
// the assistant cannot be built or the server fails, exitUsage on a bad flag
// or argument.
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

	apiKey, err := apiKeyOf(hubConfig.AI)
	if err != nil {
		return fail(stderr, err)
	}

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

	broker := events.New()
	taskService := task.New(spaces, task.WithPublisher(broker))
	hubAssistant, err := newAssistant(hubConfig.AI, apiKey, taskService, logger)
	if err != nil {
		return fail(stderr, err)
	}
	defer hubAssistant.Close()
	// The probe outlives a cancel so its result is always logged; run waits for it
	// before closing the assistant, and stderr is complete once run returns.
	firstCheckDone := startFirstCheck(context.WithoutCancel(ctx), hubAssistant)
	defer func() { <-firstCheckDone }()

	if err := server.Run(ctx, hubConfig.Listen, logger, server.Deps{Events: broker}); err != nil {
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

// apiKeyOf returns the model server's API key from the environment variable
// ai.APIKeyEnv names, or "" when ai is nil or names none. It fails, naming the
// variable but never its value, when that variable is unset or empty.
func apiKeyOf(ai *config.AI) (string, error) {
	if ai == nil || ai.APIKeyEnv == "" {
		return "", nil
	}
	apiKey := os.Getenv(ai.APIKeyEnv)
	if apiKey == "" {
		return "", fmt.Errorf("ai.api_key_env: environment variable %s is unset or empty", ai.APIKeyEnv)
	}
	return apiKey, nil
}

// newAssistant returns the hub's assistant: assistant.Disabled, logged as
// "ai disabled", when ai is nil, else one talking to ai's model server with
// apiKey, giving each job the task tools of its kind acting through service.
// It fails when assistant.New refuses an effort.
func newAssistant(
	ai *config.AI,
	apiKey string,
	service *task.Service,
	logger *slog.Logger,
) (*assistant.Assistant, error) {
	if ai == nil {
		logger.Info("ai disabled")
		return assistant.Disabled(), nil
	}
	return assistant.New(assistant.Config{
		Endpoint: ai.Endpoint,
		Model:    ai.Model,
		APIKey:   apiKey,
		Efforts: map[assistant.Kind]string{
			assistant.KindCapture: ai.Effort.Capture,
			assistant.KindTriage:  ai.Effort.Triage,
			assistant.KindPlan:    ai.Effort.Plan,
		},
		Tools:  tasktools.Source(service),
		Logger: logger,
	})
}

// startFirstCheck probes hubAssistant's model server once in the background,
// so serving never waits on it; Check logs the result itself. The returned
// channel is closed when the probe has finished. A failed probe is no error
// for the hub, which serves on without the AI.
func startFirstCheck(ctx context.Context, hubAssistant *assistant.Assistant) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := hubAssistant.Check(ctx); err != nil {
			// Check has logged the failure and recorded it as the assistant's
			// Status; the hub serves on and later jobs probe again.
			return
		}
	}()
	return done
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
