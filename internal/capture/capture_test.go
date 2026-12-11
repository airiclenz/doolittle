package capture_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/capture"
	"github.com/airiclenz/doolittle/internal/fakellm"
	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
	"github.com/airiclenz/doolittle/internal/tasktools"
)

const (
	// testSpaceID is the id of the one space each test opens.
	testSpaceID = "home"
	// testModel is the model the fake server advertises.
	testModel = "test-model"
	// returnBound is how long Capture and Close may take while the AI hangs.
	returnBound = 2 * time.Second
	// waitBound bounds how long a test waits for a background job's effect.
	waitBound = 10 * time.Second
)

// testActor is the actor every test captures as.
var testActor = task.Actor{Kind: task.ActorUser}

func TestCapture_Text_SavedWithTitleAndNotes(t *testing.T) {
	t.Parallel()
	longWords := strings.Repeat("word ", 20)
	longRun := strings.Repeat("x", 100)
	tests := []struct {
		name      string
		text      string
		wantTitle string
		wantNotes string
	}{
		{
			name:      "short line becomes the title alone",
			text:      "  Buy milk  ",
			wantTitle: "Buy milk",
		},
		{
			name:      "multi-line text gives its first non-blank line and keeps all as notes",
			text:      "\n\n  Call the plumber\nabout the kitchen sink\n",
			wantTitle: "Call the plumber",
			wantNotes: "Call the plumber\nabout the kitchen sink",
		},
		{
			name:      "long line with spaces is cut at a word boundary",
			text:      longWords,
			wantTitle: strings.TrimSpace(longWords[:80]),
			wantNotes: strings.TrimSpace(longWords),
		},
		{
			name:      "long line without spaces is cut hard",
			text:      longRun,
			wantTitle: longRun[:80],
			wantNotes: longRun,
		},
		{
			name:      "word ending at the limit is kept whole",
			text:      strings.Repeat("y", 80) + " tail",
			wantTitle: strings.Repeat("y", 80),
			wantNotes: strings.Repeat("y", 80) + " tail",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newCapture(t, assistant.Disabled(), nil)

			created, err := service.Capture(context.Background(), testSpaceID, testActor, tt.text)

			if err != nil {
				t.Fatalf("Capture() = %v", err)
			}
			if created.Title != tt.wantTitle || created.Notes != tt.wantNotes {
				t.Errorf(
					"task = title %q, notes %q; want title %q, notes %q",
					created.Title, created.Notes, tt.wantTitle, tt.wantNotes,
				)
			}
		})
	}
}

func TestCapture_BlankText_ErrInvalid(t *testing.T) {
	t.Parallel()
	service, _ := newCapture(t, assistant.Disabled(), nil)

	_, err := service.Capture(context.Background(), testSpaceID, testActor, " \n\t ")

	if !errors.Is(err, task.ErrInvalid) {
		t.Errorf("Capture() = %v, want ErrInvalid", err)
	}
}

func TestCapture_TextHoldingALogLine_SavedWithTheNotesFenced(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		text      string
		wantNotes string
	}{
		{
			name:      "plain text",
			text:      "Sort the receipts\n## Log\nfrom March",
			wantNotes: "```\nSort the receipts\n## Log\nfrom March\n```",
		},
		{
			name:      "text holding a fence",
			text:      "Fix the build\n```\nmake all\n```\n## Log",
			wantNotes: "````\nFix the build\n```\nmake all\n```\n## Log\n````",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, tasks := newCapture(t, assistant.Disabled(), nil)

			created, err := service.Capture(context.Background(), testSpaceID, testActor, tt.text)

			if err != nil {
				t.Fatalf("Capture() = %v", err)
			}
			stored, err := tasks.Get(context.Background(), testSpaceID, created.ID)
			if err != nil {
				t.Fatalf("Get() = %v", err)
			}
			if stored.Notes != tt.wantNotes {
				t.Errorf("notes = %q, want %q", stored.Notes, tt.wantNotes)
			}
		})
	}
}

func TestCapture_AIHanging_ReturnsTheInboxTask(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	server.SetHang(true)
	service, _ := newCapture(t, nil, server)

	var created task.Task
	withinBound(t, "Capture", func() error {
		var err error
		created, err = service.Capture(context.Background(), testSpaceID, testActor, "Water the plants")
		return err
	})

	if created.ParentID != space.InboxID {
		t.Errorf("parent = %q, want the inbox %q", created.ParentID, space.InboxID)
	}
	waitForRequest(t, server)
}

func TestCapture_JobProposesAnUpdate_OneProposalForTheTask(t *testing.T) {
	t.Parallel()
	const wantID = "buy-milk"
	server := fakellm.New(
		t,
		testModel,
		fakellm.Turn{ToolCalls: []fakellm.ToolCall{{
			Name:      "update_task",
			Arguments: `{"id": "` + wantID + `", "title": {"seen": "Buy milk", "new": "Buy oat milk"}}`,
		}}},
		fakellm.Turn{Text: "I proposed a clearer title."},
	)
	proposals := proposal.NewStore(nil)
	service, _ := newCaptureWithStore(t, nil, server, proposals, nil)

	created, err := service.Capture(context.Background(), testSpaceID, testActor, "Buy milk")
	if err != nil {
		t.Fatalf("Capture() = %v", err)
	}
	if created.ID != wantID {
		t.Fatalf("task id = %q, want %q, which the script names", created.ID, wantID)
	}
	listed := waitForProposals(t, proposals)

	if len(listed) != 1 {
		t.Fatalf("proposals = %d, want 1", len(listed))
	}
	changes := listed[0].Changes
	if len(changes) != 1 || changes[0].Op != proposal.OpUpdate || changes[0].Task != wantID {
		t.Errorf("changes = %+v, want one update of %s", changes, wantID)
	}
	if listed[0].Kind != string(assistant.KindCapture) {
		t.Errorf("kind = %q, want %q", listed[0].Kind, assistant.KindCapture)
	}
}

func TestCapture_DisabledAssistant_TaskSavedNoProposalWarnLogged(t *testing.T) {
	t.Parallel()
	proposals := proposal.NewStore(nil)
	logs := &syncBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	service, tasks := newCaptureWithStore(t, assistant.Disabled(), nil, proposals, logger)

	created, err := service.Capture(context.Background(), testSpaceID, testActor, "Renew the passport")
	if err != nil {
		t.Fatalf("Capture() = %v", err)
	}
	service.Close()

	if _, err := tasks.Get(context.Background(), testSpaceID, created.ID); err != nil {
		t.Errorf("Get() = %v, want the task saved", err)
	}
	if listed := proposals.List(testSpaceID); len(listed) != 0 {
		t.Errorf("proposals = %d, want none", len(listed))
	}
	logged := logs.String()
	if !strings.Contains(logged, "level=WARN") || !strings.Contains(logged, "task="+created.ID) {
		t.Errorf("log = %q, want a Warn line naming task %s", logged, created.ID)
	}
}

func TestClose_JobHanging_Returns(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	server.SetHang(true)
	service, _ := newCapture(t, nil, server)
	if _, err := service.Capture(context.Background(), testSpaceID, testActor, "Tidy up"); err != nil {
		t.Fatalf("Capture() = %v", err)
	}
	waitForRequest(t, server)

	withinBound(t, "Close", func() error {
		service.Close()
		return nil
	})
}

func TestCapture_AfterClose_SavesTheTaskAndStartsNoJob(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	service, tasks := newCapture(t, nil, server)
	service.Close()

	created, err := service.Capture(context.Background(), testSpaceID, testActor, "Feed the cat")

	if err != nil {
		t.Fatalf("Capture() = %v", err)
	}
	if _, err := tasks.Get(context.Background(), testSpaceID, created.ID); err != nil {
		t.Errorf("Get() = %v, want the task saved", err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := len(server.Requests()); got != 0 {
		t.Errorf("chat requests = %d, want none", got)
	}
}

// newCapture returns a capture Service over a fresh space and the task
// Service under it, with a fresh proposal store and no logger. The assistant
// is ai when it is non-nil, else one that asks server. Both close when the
// test ends.
func newCapture(
	t *testing.T,
	ai *assistant.Assistant,
	server *fakellm.Server,
) (*capture.Service, *task.Service) {
	t.Helper()
	return newCaptureWithStore(t, ai, server, proposal.NewStore(nil), nil)
}

// newCaptureWithStore is newCapture with the proposal store and logger given.
func newCaptureWithStore(
	t *testing.T,
	ai *assistant.Assistant,
	server *fakellm.Server,
	proposals *proposal.Store,
	logger *slog.Logger,
) (*capture.Service, *task.Service) {
	t.Helper()
	tasks := newTaskService(t)
	if ai == nil {
		var err error
		ai, err = assistant.New(assistant.Config{
			Endpoint: server.URL(),
			Model:    testModel,
			Tools:    tasktools.Source(tasks),
		})
		if err != nil {
			t.Fatalf("assistant.New() = %v", err)
		}
	}
	t.Cleanup(ai.Close)

	service := capture.New(tasks, &proposal.Runner{Assistant: ai, Store: proposals}, logger)
	t.Cleanup(service.Close)
	return service, tasks
}

// newTaskService opens a fresh space under t.TempDir() and returns a task
// Service over it. It skips the test when git is not installed and closes the
// space when the test ends.
func newTaskService(t *testing.T) *task.Service {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	set, err := space.OpenAll(
		context.Background(),
		[]space.Config{{ID: testSpaceID, Path: t.TempDir()}},
	)
	if err != nil {
		t.Fatalf("OpenAll() = %v", err)
	}
	t.Cleanup(func() {
		if err := set.Close(); err != nil {
			t.Errorf("Close() = %v", err)
		}
	})
	return task.New(set)
}

// waitForRequest waits until server has received a chat request.
func waitForRequest(t *testing.T, server *fakellm.Server) {
	t.Helper()
	deadline := time.Now().Add(waitBound)
	for len(server.Requests()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the capture job's chat request never reached the server")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitForProposals waits until proposals holds a proposal for the test space
// and returns the space's proposals.
func waitForProposals(t *testing.T, proposals *proposal.Store) []proposal.Proposal {
	t.Helper()
	deadline := time.Now().Add(waitBound)
	for {
		if listed := proposals.List(testSpaceID); len(listed) > 0 {
			return listed
		}
		if time.Now().After(deadline) {
			t.Fatal("the capture job stored no proposal")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// withinBound runs operation and fails the test when it errs or takes longer
// than returnBound.
func withinBound(t *testing.T, name string, operation func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- operation() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s() = %v", name, err)
		}
	case <-time.After(returnBound):
		t.Fatalf("%s did not return within %v", name, returnBound)
	}
}

// syncBuffer is a bytes.Buffer safe for the concurrent writes of a logger.
type syncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

// Write appends p to the buffer.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

// String returns everything written so far.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}
