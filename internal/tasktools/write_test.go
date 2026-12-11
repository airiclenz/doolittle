package tasktools

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/apogee"
	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
)

// writeToolNamed returns the write tool called name, bound to the test space.
func writeToolNamed(t *testing.T, service *task.Service, name string) apogee.Tool {
	t.Helper()
	for _, tool := range WriteTools(service, testSpaceID) {
		if tool.Name() == name {
			return tool
		}
	}
	t.Fatalf("no write tool named %s", name)
	return nil
}

// readTask reads the task id names through service and fails the test when it
// cannot.
func readTask(t *testing.T, service *task.Service, id string) task.Task {
	t.Helper()
	current, err := service.Get(context.Background(), testSpaceID, id)
	if err != nil {
		t.Fatalf("Get(%s) = %v", id, err)
	}
	return current
}

// issueBody returns the body of the task id as the store holds it, Log
// included.
func issueBody(t *testing.T, data *store.Store, id string) string {
	t.Helper()
	issue, err := data.Issue(context.Background(), id)
	if err != nil {
		t.Fatalf("Issue(%s) = %v", id, err)
	}
	return issue.Body
}

func TestWriteTools_Every_NotReadOnlyWithObjectSchema(t *testing.T) {
	t.Parallel()
	tools := WriteTools(task.New(nil), testSpaceID)

	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name())
		if apogee.IsReadOnly(tool) {
			t.Errorf("%s is read-only", tool.Name())
		}
		var schema map[string]any
		decodeContent(t, apogee.ToolResult{Content: string(tool.Schema())}, &schema)
		if schema["type"] != "object" {
			t.Errorf("%s schema type = %v, want object", tool.Name(), schema["type"])
		}
	}

	want := []string{
		"create_task", "update_task", "move_task", "add_dependency", "remove_dependency",
		"complete_task", "drop_task", "reopen_task", "add_log_entry",
	}
	if !slices.Equal(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
}

func TestCreateTask_AllFields_Created(t *testing.T) {
	t.Parallel()
	service := newService(t)
	tool := writeToolNamed(t, service, createTaskName)

	result := execute(t, tool, `{"title": "Buy oat milk", "notes": "The barista kind.",
		"priority": 1, "labels": ["shop"], "due": "2026-12-24", "recur": "FREQ=WEEKLY"}`)

	var answered struct {
		ID string `json:"id"`
	}
	decodeContent(t, result, &answered)
	created := readTask(t, service, answered.ID)
	if created.Title != "Buy oat milk" || created.Notes != "The barista kind." ||
		created.Priority != 1 || !slices.Equal(created.Labels, []string{"shop"}) ||
		fieldText(created.Due) != "2026-12-24" || fieldText(created.Recur) != "FREQ=WEEKLY" ||
		created.ParentID != space.InboxID {
		t.Errorf("created = %+v", created)
	}
}

func TestUpdateTask_SeenValuesHeld_FieldsChanged(t *testing.T) {
	t.Parallel()
	service := newService(t)
	current := createTask(t, service, task.NewTask{Title: "Buy milk"})
	tool := writeToolNamed(t, service, updateTaskName)

	execute(t, tool, `{"id": "`+current.ID+`",
		"title": {"seen": "Buy milk", "new": "Buy oat milk"},
		"priority": {"seen": 2, "new": 0},
		"labels": {"seen": [], "new": ["shop"]},
		"due": {"seen": "", "new": "2026-12-24"}}`)

	updated := readTask(t, service, current.ID)
	if updated.Title != "Buy oat milk" || updated.Priority != 0 ||
		!slices.Equal(updated.Labels, []string{"shop"}) || fieldText(updated.Due) != "2026-12-24" {
		t.Errorf("updated = %+v", updated)
	}
}

func TestUpdateTask_StaleSeenValue_ErrorResultAndNothingWritten(t *testing.T) {
	t.Parallel()
	service := newService(t)
	current := createTask(t, service, task.NewTask{Title: "Buy milk"})
	tool := writeToolNamed(t, service, updateTaskName)

	result := execute(t, tool, `{"id": "`+current.ID+`",
		"title": {"seen": "Buy bread", "new": "Buy oat milk"}}`)

	if !result.IsError || !strings.Contains(result.Content, "changed since it was read") {
		t.Errorf("result = %+v, want a conflict error", result)
	}
	if got := readTask(t, service, current.ID).Title; got != "Buy milk" {
		t.Errorf("title = %q, want it unchanged", got)
	}
}

func TestMoveTask_UnderAnotherTask_ParentChanged(t *testing.T) {
	t.Parallel()
	service := newService(t)
	parent := createTask(t, service, task.NewTask{Title: "Plan the trip"})
	child := createTask(t, service, task.NewTask{Title: "Book the train"})
	tool := writeToolNamed(t, service, moveTaskName)

	execute(t, tool, `{"id": "`+child.ID+`", "parent": "`+parent.ID+`"}`)

	if got := readTask(t, service, child.ID).ParentID; got != parent.ID {
		t.Errorf("parent = %q, want %q", got, parent.ID)
	}
}

func TestAddDependency_OtherTask_DependsOnIt(t *testing.T) {
	t.Parallel()
	service := newService(t)
	first := createTask(t, service, task.NewTask{Title: "Buy paint"})
	second := createTask(t, service, task.NewTask{Title: "Paint the fence"})
	tool := writeToolNamed(t, service, addDependencyName)

	execute(t, tool, `{"id": "`+second.ID+`", "dep": "`+first.ID+`"}`)

	if got := readTask(t, service, second.ID).Deps; !slices.Equal(got, []string{first.ID}) {
		t.Errorf("deps = %v, want [%s]", got, first.ID)
	}
}

func TestRemoveDependency_HeldDependency_Removed(t *testing.T) {
	t.Parallel()
	service := newService(t)
	first := createTask(t, service, task.NewTask{Title: "Buy paint"})
	second := createTask(t, service, task.NewTask{Title: "Paint the fence"})
	_, err := service.AddDependency(context.Background(), testSpaceID, testActor, second.ID, first.ID)
	if err != nil {
		t.Fatalf("AddDependency() = %v", err)
	}
	tool := writeToolNamed(t, service, removeDependencyName)

	execute(t, tool, `{"id": "`+second.ID+`", "dep": "`+first.ID+`"}`)

	if got := readTask(t, service, second.ID).Deps; len(got) != 0 {
		t.Errorf("deps = %v, want none", got)
	}
}

func TestCompleteTask_OpenTask_DoneAndDependentReady(t *testing.T) {
	t.Parallel()
	service := newService(t)
	first := createTask(t, service, task.NewTask{Title: "Buy paint"})
	second := createTask(t, service, task.NewTask{Title: "Paint the fence"})
	_, err := service.AddDependency(context.Background(), testSpaceID, testActor, second.ID, first.ID)
	if err != nil {
		t.Fatalf("AddDependency() = %v", err)
	}
	tool := writeToolNamed(t, service, completeTaskName)

	result := execute(t, tool, `{"id": "`+first.ID+`"}`)

	var answered struct {
		MadeReady []string `json:"made_ready"`
	}
	decodeContent(t, result, &answered)
	if !slices.Equal(answered.MadeReady, []string{second.ID}) {
		t.Errorf("made_ready = %v, want [%s]", answered.MadeReady, second.ID)
	}
	if got := readTask(t, service, first.ID).Category; got != string(store.CategoryDone) {
		t.Errorf("category = %q, want done", got)
	}
}

func TestDropTask_WithReason_DroppedWithIt(t *testing.T) {
	t.Parallel()
	service := newService(t)
	current := createTask(t, service, task.NewTask{Title: "Paint the fence"})
	tool := writeToolNamed(t, service, dropTaskName)

	execute(t, tool, `{"id": "`+current.ID+`", "reason": "The fence is gone."}`)

	dropped := readTask(t, service, current.ID)
	if dropped.Category != string(store.CategoryDropped) || dropped.Reason != "The fence is gone." {
		t.Errorf("dropped = %+v", dropped.Summary)
	}
}

func TestReopenTask_ClosedTask_ReopenedAndLoggedByAI(t *testing.T) {
	t.Parallel()
	service, data := newSpace(t)
	current := createTask(t, service, task.NewTask{Title: "Paint the fence"})
	_, _, err := service.Complete(context.Background(), testSpaceID, testActor, current.ID)
	if err != nil {
		t.Fatalf("Complete() = %v", err)
	}
	tool := writeToolNamed(t, service, reopenTaskName)

	execute(t, tool, `{"id": "`+current.ID+`", "reason": "It peeled."}`)

	if got := readTask(t, service, current.ID).Category; got != string(store.CategoryTodo) {
		t.Errorf("category = %q, want todo", got)
	}
	if body := issueBody(t, data, current.ID); !strings.Contains(body, " ai: reopened: It peeled.") {
		t.Errorf("body holds no Log entry by ai:\n%s", body)
	}
}

func TestAddLogEntry_Text_LoggedByAI(t *testing.T) {
	t.Parallel()
	service, data := newSpace(t)
	current := createTask(t, service, task.NewTask{Title: "Paint the fence"})
	tool := writeToolNamed(t, service, addLogEntryName)

	execute(t, tool, `{"id": "`+current.ID+`", "text": "First coat done."}`)

	if body := issueBody(t, data, current.ID); !strings.Contains(body, " ai: First coat done.") {
		t.Errorf("body holds no Log entry by ai:\n%s", body)
	}
}

func TestWriteTools_BadArguments_ErrorResult(t *testing.T) {
	t.Parallel()
	service := newService(t)
	current := createTask(t, service, task.NewTask{Title: "Buy milk"})
	tests := []struct {
		name     string
		tool     string
		args     string
		wantText string
	}{
		{"missing id", completeTaskName, `{}`, "id is required"},
		{"missing dep", addDependencyName, `{"id": "` + current.ID + `"}`, "dep is required"},
		{"blank reopen reason", reopenTaskName, `{"id": "x", "reason": " "}`, "reason is required"},
		{"unknown key", moveTaskName, `{"id": "x", "under": "y"}`, "invalid arguments"},
		{"bad due", createTaskName, `{"title": "a", "due": "soon"}`, "due"},
		{
			"change without seen",
			updateTaskName,
			`{"id": "` + current.ID + `", "title": {"new": "b"}}`,
			"title needs both seen and new",
		},
		{
			"bad recur",
			updateTaskName,
			`{"id": "` + current.ID + `", "recur": {"seen": "", "new": "often"}}`,
			"recur.new",
		},
		{"unknown task", addLogEntryName, `{"id": "no-such-task", "text": "hi"}`, "no-such-task"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := execute(t, writeToolNamed(t, service, tt.tool), tt.args)

			if !result.IsError || !strings.Contains(result.Content, tt.wantText) {
				t.Errorf("result = %+v, want an error holding %q", result, tt.wantText)
			}
		})
	}
}

func TestWriteTools_CancelledContext_ReturnsError(t *testing.T) {
	t.Parallel()
	service := newService(t)
	tool := writeToolNamed(t, service, createTaskName)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := tool.Execute(ctx, apogee.ToolCall{ID: "call-1", Arguments: []byte(`{"title": "a"}`)})

	if err == nil {
		t.Error("Execute() error = nil, want the context's error")
	}
}
