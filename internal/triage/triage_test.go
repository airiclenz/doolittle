package triage_test

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/fakellm"
	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
	"github.com/airiclenz/doolittle/internal/tasktools"
	"github.com/airiclenz/doolittle/internal/triage"
)

const (
	// testSpaceID is the id of the one space each test opens.
	testSpaceID = "home"
	// testModel is the model the fake server advertises.
	testModel = "test-model"
	// userRole is the role of the user's message in a chat request.
	userRole = "user"
)

// testActor is the actor every test writes and accepts as.
var testActor = task.Actor{Kind: task.ActorUser}

// chatRequest is the part of a chat request body the tests read: its
// messages.
type chatRequest struct {
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

// fixture is a triage Service over a fresh space, with what the tests reach
// around it.
type fixture struct {
	service   *triage.Service
	tasks     *task.Service
	proposals *proposal.Store
	server    *fakellm.Server
}

func TestTriage_EmptyInbox_RunsNoJob(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	_, isProposed, err := f.service.Triage(context.Background(), testSpaceID)

	if err != nil || isProposed {
		t.Fatalf("Triage() = %v, %v, want false and no error", isProposed, err)
	}
	if got := len(f.server.Requests()); got != 0 {
		t.Errorf("chat requests = %d, want none", got)
	}
}

func TestTriage_TwoInboxTasks_InputNamesBoth(t *testing.T) {
	t.Parallel()
	f := newFixture(t, fakellm.Turn{Text: "Nothing to propose."})
	first := createTask(t, f.tasks, "Buy milk")
	second := createTask(t, f.tasks, "Call the plumber")

	if _, _, err := f.service.Triage(context.Background(), testSpaceID); err != nil {
		t.Fatalf("Triage() = %v", err)
	}

	input := userInput(t, f.server)
	for _, id := range []string{first.ID, second.ID} {
		if !strings.Contains(input, id) {
			t.Errorf("input = %q, want it to name %s", input, id)
		}
	}
}

func TestTriage_ScriptedMove_ProposesOneMoveFromTheInbox(t *testing.T) {
	t.Parallel()
	f, inboxTask, _ := newMoveFixture(t)

	stored, isProposed, err := f.service.Triage(context.Background(), testSpaceID)

	if err != nil || !isProposed {
		t.Fatalf("Triage() = %v, %v, want a proposal", isProposed, err)
	}
	changes := stored.Changes
	if len(changes) != 1 || changes[0].Op != proposal.OpMove || changes[0].Task != inboxTask.ID {
		t.Fatalf("changes = %+v, want one move of %s", changes, inboxTask.ID)
	}
	if changes[0].SeenParent != space.InboxID {
		t.Errorf("seen parent = %q, want %q", changes[0].SeenParent, space.InboxID)
	}
}

func TestTriage_ScriptedMoveAccepted_TaskLeavesTheInbox(t *testing.T) {
	t.Parallel()
	f, inboxTask, project := newMoveFixture(t)
	stored, _, err := f.service.Triage(context.Background(), testSpaceID)
	if err != nil {
		t.Fatalf("Triage() = %v", err)
	}

	_, err = f.proposals.Accept(context.Background(), f.tasks, stored.ID, testActor, []int{1})

	if err != nil {
		t.Fatalf("Accept() = %v", err)
	}
	moved, err := f.tasks.Get(context.Background(), testSpaceID, inboxTask.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}
	if moved.ParentID != project.ID {
		t.Errorf("parent = %q, want the project %q", moved.ParentID, project.ID)
	}
}

func TestTriage_UnknownSpace_ErrUnknownSpace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	_, _, err := f.service.Triage(context.Background(), "elsewhere")

	if !errors.Is(err, task.ErrUnknownSpace) {
		t.Errorf("Triage() = %v, want ErrUnknownSpace", err)
	}
}

// newMoveFixture returns a fixture with one inbox task and one project, whose
// model proposes moving the task under the project and then answers.
func newMoveFixture(t *testing.T) (fixture, task.Task, task.Task) {
	t.Helper()
	const (
		taskID    = "renew-the-passport"
		projectID = "travel"
	)
	f := newFixture(
		t,
		fakellm.Turn{ToolCalls: []fakellm.ToolCall{{
			Name:      "move_task",
			Arguments: `{"id": "` + taskID + `", "parent": "` + projectID + `"}`,
		}}},
		fakellm.Turn{Text: "I proposed filing the passport under travel."},
	)
	inboxTask := createTask(t, f.tasks, "Renew the passport")
	project, err := f.tasks.CreateProject(
		context.Background(),
		testSpaceID,
		testActor,
		task.NewTask{Title: "Travel"},
	)
	if err != nil {
		t.Fatalf("CreateProject() = %v", err)
	}
	if inboxTask.ID != taskID || project.ID != projectID {
		t.Fatalf(
			"ids = %q, %q; want %q, %q, which the script names",
			inboxTask.ID, project.ID, taskID, projectID,
		)
	}
	return f, inboxTask, project
}

// newFixture returns a fixture over a fresh space whose model replies with
// turns. Everything it opens closes when the test ends; it skips the test
// when git is not installed.
func newFixture(t *testing.T, turns ...fakellm.Turn) fixture {
	t.Helper()
	tasks := newTaskService(t)
	server := fakellm.New(t, testModel, turns...)
	ai, err := assistant.New(assistant.Config{
		Endpoint: server.URL(),
		Model:    testModel,
		Tools:    tasktools.Source(tasks),
	})
	if err != nil {
		t.Fatalf("assistant.New() = %v", err)
	}
	t.Cleanup(ai.Close)

	proposals := proposal.NewStore(nil)
	runner := &proposal.Runner{Assistant: ai, Store: proposals}
	return fixture{
		service:   triage.New(tasks, runner),
		tasks:     tasks,
		proposals: proposals,
		server:    server,
	}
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

// createTask creates a task titled title in the inbox.
func createTask(t *testing.T, tasks *task.Service, title string) task.Task {
	t.Helper()
	created, err := tasks.Create(
		context.Background(),
		testSpaceID,
		testActor,
		task.NewTask{Title: title},
	)
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	return created
}

// userInput returns the user's message of the first chat request server got.
func userInput(t *testing.T, server *fakellm.Server) string {
	t.Helper()
	requests := server.Requests()
	if len(requests) == 0 {
		t.Fatal("the triage job sent no chat request")
	}
	var first chatRequest
	if err := json.Unmarshal(requests[0], &first); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	for _, message := range first.Messages {
		if message.Role == userRole {
			return message.Content
		}
	}
	t.Fatal("the first chat request holds no user message")
	return ""
}
