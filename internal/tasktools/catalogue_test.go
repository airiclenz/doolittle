package tasktools

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/fakellm"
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

// chatRequest is the part of a chat request body the integration test reads:
// the tools it offers and its messages.
type chatRequest struct {
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	Tools []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
}

// countTasks returns how many tasks the test space holds, closed ones
// included.
func countTasks(t *testing.T, service *task.Service) int {
	t.Helper()
	nodes, err := service.Tree(context.Background(), testSpaceID, true)
	if err != nil {
		t.Fatalf("Tree() = %v", err)
	}
	count := 0
	for len(nodes) > 0 {
		count++
		nodes = append(nodes[1:], nodes[0].Children...)
	}
	return count
}

// isDenied reports whether a request after the first carries apogee's denial
// of a tool call as a tool result.
func isDenied(t *testing.T, requests []json.RawMessage) bool {
	t.Helper()
	for _, raw := range requests[1:] {
		var request chatRequest
		if err := json.Unmarshal(raw, &request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		for _, message := range request.Messages {
			if message.Role == "tool" && message.Content == "tool call denied by approver" {
				return true
			}
		}
	}
	return false
}

func TestSource_EveryKind_GetsTheWholeCatalogue(t *testing.T) {
	t.Parallel()
	service := newService(t)
	kinds := []assistant.Kind{assistant.KindCapture, assistant.KindTriage, assistant.KindPlan}
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()

			registry, err := Source(service)(context.Background(), kind, testSpaceID)

			if err != nil {
				t.Fatalf("Source() error = %v", err)
			}
			names := make([]string, 0, len(wantCatalogue))
			for _, tool := range registry.All() {
				names = append(names, tool.Name())
			}
			if !slices.Equal(names, wantCatalogue) {
				t.Errorf("names = %v, want %v", names, wantCatalogue)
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

func TestSource_AssistantJob_OffersTheCatalogueAndRefusesWrites(t *testing.T) {
	t.Parallel()
	service := newService(t)
	server := fakellm.New(
		t,
		testModel,
		fakellm.Turn{ToolCalls: []fakellm.ToolCall{
			{Name: createTaskName, Arguments: `{"title": "Buy oat milk"}`},
		}},
		fakellm.Turn{Text: "I could not add it."},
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
	before := countTasks(t, service)

	_, err = ai.Run(context.Background(), assistant.Job{
		Kind:    assistant.KindCapture,
		SpaceID: testSpaceID,
		Input:   "Buy oat milk",
	})

	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	requests := server.Requests()
	if len(requests) == 0 {
		t.Fatal("the server saw no request")
	}
	var first chatRequest
	if err := json.Unmarshal(requests[0], &first); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	names := make([]string, 0, len(first.Tools))
	for _, tool := range first.Tools {
		names = append(names, tool.Function.Name)
	}
	if !slices.Equal(names, wantCatalogue) {
		t.Errorf("tool menu = %v, want %v", names, wantCatalogue)
	}
	if !isDenied(t, requests) {
		t.Error("no request carries the Approver's denial of create_task")
	}
	if after := countTasks(t, service); after != before {
		t.Errorf("the space holds %d tasks after the job, want %d", after, before)
	}
}
