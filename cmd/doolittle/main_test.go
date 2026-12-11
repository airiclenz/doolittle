package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startupTimeout bounds how long a test waits for the hub to begin serving.
const startupTimeout = 5 * time.Second

// returnTimeout bounds how long a test waits for run to return.
const returnTimeout = 10 * time.Second

func TestRunMissingConfig(t *testing.T) {
	t.Parallel()
	configPath := filepath.Join(t.TempDir(), "absent.yaml")
	var stderr bytes.Buffer

	code := run(context.Background(), []string{"-config", configPath}, &stderr)

	if code != exitFailure || !strings.Contains(stderr.String(), configPath) {
		t.Fatalf("got %d %q, want %d and a message naming %s", code, stderr.String(), exitFailure, configPath)
	}
}

func TestRunInvalidConfig(t *testing.T) {
	t.Parallel()
	configPath := writeConfig(t, `listen: ["0.0.0.0:1"]`)
	var stderr bytes.Buffer

	code := run(context.Background(), []string{"-config", configPath}, &stderr)

	if code != exitFailure || !strings.HasPrefix(stderr.String(), programName+": ") {
		t.Fatalf("got %d %q, want %d and a %q message", code, stderr.String(), exitFailure, programName+": ")
	}
}

func TestRunBadFlag(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"unknown flag":        {"-no-such-flag"},
		"flag without value":  {"-config"},
		"positional argument": {"hub.yaml"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var stderr bytes.Buffer

			code := run(context.Background(), args, &stderr)

			if code != exitUsage {
				t.Fatalf("got %d, want %d; stderr %q", code, exitUsage, stderr.String())
			}
		})
	}
}

func TestRunConfigWithoutHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	address := freeAddress(t)
	configPath := writeConfig(t, listenConfig(t, address, "info"))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var stderr bytes.Buffer
	done := startHub(ctx, configPath, &stderr)
	waitForHealth(t, address)

	cancel()

	code := waitForExit(t, done)
	if code != exitOK || strings.Contains(stderr.String(), "user config directory") {
		t.Fatalf("got %d %q, want %d without a config directory error", code, stderr.String(), exitOK)
	}
}

func TestRunStartsAndStops(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	configPath := writeConfig(t, listenConfig(t, address, "info"))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var stderr bytes.Buffer
	done := startHub(ctx, configPath, &stderr)
	waitForHealth(t, address)

	cancel()

	if code := waitForExit(t, done); code != exitOK {
		t.Fatalf("got %d, want %d; stderr %q", code, exitOK, stderr.String())
	}
}

func TestRunBindFailure(t *testing.T) {
	t.Parallel()
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("hold a port: %v", err)
	}
	t.Cleanup(func() { held.Close() })
	address := held.Addr().String()
	configPath := writeConfig(t, listenConfig(t, address, "info"))
	var stderr bytes.Buffer

	code := run(context.Background(), []string{"-config", configPath}, &stderr)

	if code != exitFailure || countLinesContaining(stderr.String(), address) != 1 {
		t.Fatalf("got %d %q, want %d and one line naming %s", code, stderr.String(), exitFailure, address)
	}
}

// TestRunSigterm signals the whole test process, so it must never run in
// parallel with another test: no t.Parallel.
func TestRunSigterm(t *testing.T) {
	address := freeAddress(t)
	configPath := writeConfig(t, listenConfig(t, address, "info"))
	var stderr bytes.Buffer
	done := startHub(context.Background(), configPath, &stderr)
	waitForHealth(t, address)

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}

	if code := waitForExit(t, done); code != exitOK {
		t.Fatalf("got %d, want %d; stderr %q", code, exitOK, stderr.String())
	}
}

func TestRunDebugLevel(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	configPath := writeConfig(t, listenConfig(t, address, "debug"))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var stderr bytes.Buffer
	done := startHub(ctx, configPath, &stderr)
	waitForHealth(t, address)

	cancel()

	code := waitForExit(t, done)
	if code != exitOK || !strings.Contains(stderr.String(), "msg=request") {
		t.Fatalf("got %d %q, want %d and a request log line", code, stderr.String(), exitOK)
	}
}

func TestRunCreatesSpace(t *testing.T) {
	t.Parallel()
	requireGit(t)
	address := freeAddress(t)
	spacePath := filepath.Join(t.TempDir(), "home")
	configPath := writeConfig(t, spaceConfig(address, "home", spacePath))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var stderr bytes.Buffer
	done := startHub(ctx, configPath, &stderr)
	waitForHealth(t, address)

	cancel()

	if code := waitForExit(t, done); code != exitOK {
		t.Fatalf("got %d, want %d; stderr %q", code, exitOK, stderr.String())
	}
	for _, name := range []string{filepath.Join(".capcom", "config.yaml"), ".git"} {
		if _, err := os.Stat(filepath.Join(spacePath, name)); err != nil {
			t.Errorf("space has no %s: %v", name, err)
		}
	}
	if !strings.Contains(stderr.String(), `msg="space ready" id=home path=`+spacePath) {
		t.Errorf("stderr %q, want a space ready line for home at %s", stderr.String(), spacePath)
	}
}

func TestRunRefusedSpace(t *testing.T) {
	t.Parallel()
	requireGit(t)
	spacePath := t.TempDir()
	if err := os.WriteFile(filepath.Join(spacePath, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write notes: %v", err)
	}
	configPath := writeConfig(t, spaceConfig(freeAddress(t), "work", spacePath))
	var stderr bytes.Buffer

	code := run(context.Background(), []string{"-config", configPath}, &stderr)

	if code != exitFailure || !strings.Contains(stderr.String(), programName+": space work: ") {
		t.Fatalf("got %d %q, want %d and a message naming space work", code, stderr.String(), exitFailure)
	}
}

// requireGit skips the test when the git binary is not installed: the hub
// needs it to create a space.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

// writeConfig writes content to a config file in a per-test directory and
// returns its path.
func writeConfig(t *testing.T, content string) string {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "hub.yaml")
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return configPath
}

// countLinesContaining returns how many lines of text contain substring.
func countLinesContaining(text, substring string) int {
	count := 0
	for line := range strings.Lines(text) {
		if strings.Contains(line, substring) {
			count++
		}
	}
	return count
}

// listenConfig returns a config document listening on address at levelName
// with one space, main, under a per-test directory. It skips the test when git
// is not installed, since the hub cannot create the space without it.
func listenConfig(t *testing.T, address, levelName string) string {
	t.Helper()
	requireGit(t)
	return fmt.Sprintf(
		"listen: [%q]\nlog:\n  level: %s\nspaces:\n  - id: main\n    path: %q\n",
		address,
		levelName,
		t.TempDir(),
	)
}

// spaceConfig returns a config document listening on address with the one
// space id at spacePath.
func spaceConfig(address, id, spacePath string) string {
	return fmt.Sprintf("listen: [%q]\nspaces:\n  - id: %s\n    path: %q\n", address, id, spacePath)
}

// startHub runs the command with configPath in the background and returns a
// channel that receives its exit code. stderr must not be read before then.
func startHub(ctx context.Context, configPath string, stderr *bytes.Buffer) <-chan int {
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"-config", configPath}, stderr) }()
	return done
}

// waitForExit returns the exit code from done, failing the test if run does
// not return within returnTimeout.
func waitForExit(t *testing.T, done <-chan int) int {
	t.Helper()
	select {
	case code := <-done:
		return code
	case <-time.After(returnTimeout):
		t.Fatal("run did not return")
		return 0
	}
}

// waitForHealth polls the health endpoint on address until it answers 200.
func waitForHealth(t *testing.T, address string) {
	t.Helper()
	deadline := time.Now().Add(startupTimeout)
	for time.Now().Before(deadline) {
		response, err := http.Get("http://" + address + "/health")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("hub on %s did not answer /health within %v", address, startupTimeout)
}

// freeAddress returns a loopback address with a port that was free a moment
// ago; the test binds it again through run.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick free port: %v", err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release free port: %v", err)
	}
	return address
}
