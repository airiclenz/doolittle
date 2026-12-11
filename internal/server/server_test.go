package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/airiclenz/doolittle/internal/events"
)

// startupTimeout bounds how long a test waits for Run to begin serving.
const startupTimeout = 5 * time.Second

// returnTimeout bounds how long a test waits for Run to return.
const returnTimeout = 5 * time.Second

func TestRunServesHealth(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	startRun(t, address)

	response, err := http.Get("http://" + address + "/health")

	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if response.StatusCode != http.StatusOK || string(body) != healthBody {
		t.Fatalf("got %d %q, want 200 %q", response.StatusCode, body, healthBody)
	}
}

func TestRunHealthWrongMethod(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	startRun(t, address)

	response, err := http.Post("http://"+address+"/health", "text/plain", nil)

	if err != nil {
		t.Fatalf("POST /health: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("got status %d, want 405", response.StatusCode)
	}
}

func TestRunAllOrNone(t *testing.T) {
	t.Parallel()
	first := freeAddress(t)
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupy address: %v", err)
	}
	t.Cleanup(func() { occupied.Close() })
	second := occupied.Addr().String()

	err = Run(context.Background(), []string{first, second}, discardLogger(), Deps{Events: events.New()})

	if err == nil || !strings.Contains(err.Error(), second) {
		t.Fatalf("got error %v, want one naming %s", err, second)
	}
	released, err := net.Listen("tcp", first)
	if err != nil {
		t.Fatalf("first address not released: %v", err)
	}
	released.Close()
}

func TestRunNoAddresses(t *testing.T) {
	t.Parallel()

	err := Run(context.Background(), nil, discardLogger(), Deps{Events: events.New()})

	if err == nil {
		t.Fatal("got nil error, want one for an empty address list")
	}
}

func TestRunNoBroker(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)

	err := Run(context.Background(), []string{address}, discardLogger(), Deps{})

	if err == nil {
		t.Fatal("got nil error, want one for a nil event broker")
	}
	released, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("address bound despite the refusal: %v", err)
	}
	released.Close()
}

func TestRunShutdown(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, []string{address}, discardLogger(), Deps{Events: events.New()}) }()
	waitForHealth(t, address)

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v, want nil", err)
		}
	case <-time.After(returnTimeout):
		t.Fatal("Run did not return after cancellation")
	}
}

// startRun runs Run on address with a new broker until the test ends, waits
// until it serves and returns the broker.
func startRun(t *testing.T, address string) *events.Broker {
	t.Helper()
	broker := events.New()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, []string{address}, discardLogger(), Deps{Events: broker}) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run returned %v, want nil", err)
		}
	})
	waitForHealth(t, address)
	return broker
}

// waitForHealth polls the health endpoint on address until it answers.
func waitForHealth(t *testing.T, address string) {
	t.Helper()
	deadline := time.Now().Add(startupTimeout)
	for time.Now().Before(deadline) {
		response, err := http.Get("http://" + address + "/health")
		if err == nil {
			response.Body.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server on %s did not start within %v", address, startupTimeout)
}

// freeAddress returns a loopback address with a port that was free a moment
// ago; the test binds it again through Run.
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

// discardLogger returns a logger that drops every record.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
