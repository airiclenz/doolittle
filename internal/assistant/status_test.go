package assistant

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/airiclenz/doolittle/internal/fakellm"
)

const (
	// lineAvailable and lineUnavailable are the log lines a change of status writes.
	lineAvailable   = "ai available"
	lineUnavailable = "ai unavailable"
)

func TestStatus_BeforeFirstProbe_Unavailable(t *testing.T) {
	t.Parallel()
	assistant := newTestAssistant(t, fakellm.New(t, testModel), Config{})

	if got := assistant.Status(); got != StatusUnavailable {
		t.Errorf("Status() = %q, want %q", got, StatusUnavailable)
	}
}

func TestCheck_LiveServer_Available(t *testing.T) {
	t.Parallel()
	assistant := newTestAssistant(t, fakellm.New(t, testModel), Config{})

	err := assistant.Check(context.Background())

	if err != nil {
		t.Fatalf("Check() = %v, want nil", err)
	}
	if got := assistant.Status(); got != StatusAvailable {
		t.Errorf("Status() = %q, want %q", got, StatusAvailable)
	}
}

func TestCheck_StoppedServer_UnavailableWithinTimeout(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	assistant := newTestAssistant(t, server, Config{})
	server.Stop()

	started := time.Now()
	err := assistant.Check(context.Background())

	if elapsed := time.Since(started); elapsed > probeTimeout {
		t.Errorf("Check took %v, want at most %v", elapsed, probeTimeout)
	}
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("Check() = %v, want one wrapping ErrUnavailable", err)
	}
	if got := assistant.Status(); got != StatusUnavailable {
		t.Errorf("Status() = %q, want %q", got, StatusUnavailable)
	}
}

func TestCheck_ErrorStatus_UnavailableAndKeySent(t *testing.T) {
	t.Parallel()
	const apiKey = "test-key"
	authorizations := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorizations <- r.Header.Get("Authorization")
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	assistant, err := New(Config{Endpoint: server.URL, Model: testModel, APIKey: apiKey})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(assistant.Close)

	err = assistant.Check(context.Background())

	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("Check() = %v, want one wrapping ErrUnavailable", err)
	}
	if got := <-authorizations; got != "Bearer "+apiKey {
		t.Errorf("Authorization = %q, want the bearer key", got)
	}
}

func TestCheck_CancelledContext_RecordsAndLogsNothing(t *testing.T) {
	t.Parallel()
	logs := &logRecorder{}
	assistant := newTestAssistant(t, fakellm.New(t, testModel), Config{Logger: slog.New(logs)})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := assistant.Check(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Check() = %v, want %v", err, context.Canceled)
	}
	if got := assistant.Status(); got != StatusUnavailable {
		t.Errorf("Status() = %q, want it unchanged at %q", got, StatusUnavailable)
	}
	if got := logs.messages(); len(got) != 0 {
		t.Errorf("logged %q, want nothing", got)
	}
}

func TestCheck_Logging(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// isStoppedFirst stops the server before the first Check.
		isStoppedFirst bool
		// isStoppedBetween stops the server between the second and third Check.
		isStoppedBetween bool
		want             []string
	}{
		{
			name: "first check logs available, a repeat logs nothing",
			want: []string{lineAvailable},
		},
		{
			name:           "first check logs unavailable, a repeat logs nothing",
			isStoppedFirst: true,
			want:           []string{lineUnavailable},
		},
		{
			name:             "one change logs one line",
			isStoppedBetween: true,
			want:             []string{lineAvailable, lineUnavailable},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			logs := &logRecorder{}
			server := fakellm.New(t, testModel)
			assistant := newTestAssistant(t, server, Config{Logger: slog.New(logs)})
			if tt.isStoppedFirst {
				server.Stop()
			}

			checkIgnoringOutcome(t, assistant)
			checkIgnoringOutcome(t, assistant)
			if tt.isStoppedBetween {
				server.Stop()
				checkIgnoringOutcome(t, assistant)
			}

			if got := logs.messages(); !slices.Equal(got, tt.want) {
				t.Errorf("logged %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRun_QueuedJobAfterStop_FailsFast(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	assistant := newTestAssistant(t, server, Config{})
	server.Stop()

	started := time.Now()
	_, err := assistant.Run(context.Background(), captureJob())

	if elapsed := time.Since(started); elapsed > probeTimeout {
		t.Errorf("Run took %v, want at most %v", elapsed, probeTimeout)
	}
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("Run() = %v, want one wrapping ErrUnavailable", err)
	}
	if got := len(server.Requests()); got != 0 {
		t.Errorf("the server saw %d chat requests, want 0", got)
	}
}

func TestRun_ServerStopsMidJob_Unavailable(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	server.SetHang(true)
	assistant := newTestAssistant(t, server, Config{})
	running := startJob(t, assistant, captureJob())
	waitForRequests(t, server, 1)

	server.Stop()
	outcome := running.wait(t)

	if !errors.Is(outcome.err, ErrUnavailable) {
		t.Errorf("Run() = %v, want one wrapping ErrUnavailable", outcome.err)
	}
	if got := assistant.Status(); got != StatusUnavailable {
		t.Errorf("Status() = %q, want %q", got, StatusUnavailable)
	}
}

func TestRun_FaultOnLiveServer_UpstreamErrorOnly(t *testing.T) {
	t.Parallel()
	// Past its script the server answers empty replies, which apogee abandons as a fault.
	assistant := newTestAssistant(t, fakellm.New(t, testModel), Config{})

	_, err := assistant.Run(context.Background(), captureJob())

	if !errors.Is(err, errUpstream) || errors.Is(err, ErrUnavailable) {
		t.Errorf("Run() = %v, want one wrapping errUpstream and not ErrUnavailable", err)
	}
	if got := assistant.Status(); got != StatusAvailable {
		t.Errorf("Status() = %q, want %q", got, StatusAvailable)
	}
}

func TestDisabled_RunFailsAndCheckAndCloseDoNothing(t *testing.T) {
	t.Parallel()
	assistant := Disabled()

	_, runErr := assistant.Run(context.Background(), captureJob())
	checkErr := assistant.Check(context.Background())
	assistant.Close()

	if !errors.Is(runErr, ErrUnavailable) {
		t.Errorf("Run() = %v, want ErrUnavailable", runErr)
	}
	if checkErr != nil {
		t.Errorf("Check() = %v, want nil", checkErr)
	}
	if got := assistant.Status(); got != StatusDisabled {
		t.Errorf("Status() = %q, want %q", got, StatusDisabled)
	}
}

// checkIgnoringOutcome runs one Check whose result only its log line matters for.
func checkIgnoringOutcome(t *testing.T, assistant *Assistant) {
	t.Helper()
	err := assistant.Check(context.Background())
	if err != nil && !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Check() = %v, want nil or ErrUnavailable", err)
	}
}

// logRecorder is a slog.Handler that keeps the message of every record it handles.
type logRecorder struct {
	mu    sync.Mutex
	lines []string
}

func (*logRecorder) Enabled(context.Context, slog.Level) bool { return true }

func (r *logRecorder) Handle(_ context.Context, record slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, record.Message)
	return nil
}

func (r *logRecorder) WithAttrs([]slog.Attr) slog.Handler { return r }

func (r *logRecorder) WithGroup(string) slog.Handler { return r }

// messages returns the messages handled so far, in order.
func (r *logRecorder) messages() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.lines)
}
