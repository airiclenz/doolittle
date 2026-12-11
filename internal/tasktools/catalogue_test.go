package tasktools

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/fakellm"
	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/task"
)

// testModel is the model name the integration test asks the fake server for.
const testModel = "test-model"

// wantCatalogue is every tool name, in the order a job's tool menu lists them.
var wantCatalogue = []string{
	"get_task", "task_tree", "ready_tasks", "search_tasks", "list_projects",
	"create_task", "update_task", "move_task", "add_dependency", "remove_dependency",
	"complete_task", "drop_task", "reopen_task", "add_log_entry",
}

// wantTriageTools is the tool menu of a triage job that records a proposal.
var wantTriageTools = []string{
	"get_task", "task_tree", "search_tasks", "list_projects", "update_task", "move_task",
}

// chatRequest is the part of a chat request body the integration test reads:
// the tools it offers.
type chatRequest struct {
	Tools []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
}

// toolNames returns the names of the tools registry holds, in its order.
func toolNames(registry *apogee.ToolRegistry) []string {
	names := make([]string, 0, len(registry.All()))
	for _, tool := range registry.All() {
		names = append(names, tool.Name())
	}
	return names
}

func TestSource_KindWithDraft_GetsItsTools(t *testing.T) {
	t.Parallel()
	service := newService(t)
	tests := []struct {
		kind      assistant.Kind
		wantNames []string
	}{
		{assistant.KindCapture, []string{
			"get_task", "search_tasks", "list_projects", "create_task", "update_task", "move_task",
		}},
		{assistant.KindTriage, wantTriageTools},
		{assistant.KindPlan, wantCatalogue},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			t.Parallel()
			ctx := proposal.WithDraft(context.Background(), proposal.NewDraft(testSpaceID))

			registry, err := Source(service)(ctx, tt.kind, testSpaceID)

			if err != nil {
				t.Fatalf("Source() error = %v", err)
			}
			if names := toolNames(registry); !slices.Equal(names, tt.wantNames) {
				t.Errorf("names = %v, want %v", names, tt.wantNames)
			}
		})
	}
}

func TestSource_NoDraft_GetsReadToolsOnly(t *testing.T) {
	t.Parallel()
	service := newService(t)
	tests := []struct {
		kind      assistant.Kind
		wantNames []string
	}{
		{assistant.KindCapture, []string{"get_task", "search_tasks", "list_projects"}},
		{assistant.KindTriage, []string{"get_task", "task_tree", "search_tasks", "list_projects"}},
		{assistant.KindPlan, []string{
			"get_task", "task_tree", "ready_tasks", "search_tasks", "list_projects",
		}},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			t.Parallel()

			registry, err := Source(service)(context.Background(), tt.kind, testSpaceID)

			if err != nil {
				t.Fatalf("Source() error = %v", err)
			}
			if names := toolNames(registry); !slices.Equal(names, tt.wantNames) {
				t.Errorf("names = %v, want %v", names, tt.wantNames)
			}
		})
	}
}

func TestSource_UnknownSpace_FailsWithErrUnknownSpace(t *testing.T) {
	t.Parallel()
	service := newService(t)

	_, err := Source(service)(context.Background(), assistant.KindCapture, "no-such-space")

	if !errors.Is(err, task.ErrUnknownSpace) {
		t.Errorf("Source() error = %v, want one matching ErrUnknownSpace", err)
	}
}

func TestSource_UnknownKind_Fails(t *testing.T) {
	t.Parallel()
	service := newService(t)

	_, err := Source(service)(context.Background(), "summarise", testSpaceID)

	if err == nil {
		t.Error("Source() gave tools to an unknown job kind")
	}
}

func TestSource_ProposingJob_UpdateBecomesAProposalTheUserAccepts(t *testing.T) {
	t.Parallel()
	service := newService(t)
	current := createTask(t, service, task.NewTask{Title: "Buy milk"})
	server := fakellm.New(
		t,
		testModel,
		fakellm.Turn{ToolCalls: []fakellm.ToolCall{{
			Name:      updateTaskName,
			Arguments: `{"id": "` + current.ID + `", "title": {"seen": "Buy milk", "new": "Buy oat milk"}}`,
		}}},
		fakellm.Turn{Text: "I proposed a clearer title."},
	)
	ai, err := assistant.New(assistant.Config{
		Endpoint: server.URL(),
		Model:    testModel,
		Tools:    Source(service),
	})
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	t.Cleanup(ai.Close)
	proposals := proposal.NewStore(nil)
	runner := proposal.Runner{Assistant: ai, Store: proposals}

	stored, isStored, err := runner.Propose(context.Background(), assistant.Job{
		Kind:    assistant.KindTriage,
		SpaceID: testSpaceID,
		Input:   "Sort the inbox.",
	})

	if err != nil || !isStored {
		t.Fatalf("Propose() = %v, %v, want a stored proposal", isStored, err)
	}
	if got := readTask(t, service, current.ID).Title; got != "Buy milk" {
		t.Errorf("title before the accept = %q, want it unchanged", got)
	}
	var first chatRequest
	if err := json.Unmarshal(server.Requests()[0], &first); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	names := make([]string, 0, len(first.Tools))
	for _, tool := range first.Tools {
		names = append(names, tool.Function.Name)
	}
	if !slices.Equal(names, wantTriageTools) {
		t.Errorf("tool menu = %v, want %v", names, wantTriageTools)
	}
	accepted, err := proposals.Accept(context.Background(), service, stored.ID, testActor, []int{1})
	if err != nil {
		t.Fatalf("Accept() = %v", err)
	}
	if state := accepted.Changes[0].Outcome.State; state != proposal.StateApplied {
		t.Errorf("change state = %s, want applied", state)
	}
	if got := readTask(t, service, current.ID).Title; got != "Buy oat milk" {
		t.Errorf("title after the accept = %q, want Buy oat milk", got)
	}
}
