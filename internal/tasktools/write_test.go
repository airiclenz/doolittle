package tasktools

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
	"github.com/airiclenz/doolittle/internal/timefield"
)

// writeToolNamed returns the write tool called name, bound to the test space
// and recording into draft.
func writeToolNamed(
	t *testing.T,
	service *task.Service,
	draft *proposal.Draft,
	name string,
) apogee.Tool {
	t.Helper()
	for _, tool := range WriteTools(service, testSpaceID, draft) {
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

// etags returns the etag of every task the test space holds, closed ones
// included, by task id: two equal results mean nothing was written between
// them.
func etags(t *testing.T, service *task.Service) map[string]string {
	t.Helper()
	nodes, err := service.Tree(context.Background(), testSpaceID, true)
	if err != nil {
		t.Fatalf("Tree() = %v", err)
	}
	tags := make(map[string]string)
	for len(nodes) > 0 {
		tags[nodes[0].ID] = readTask(t, service, nodes[0].ID).ETag
		nodes = append(nodes[1:], nodes[0].Children...)
	}
	return tags
}

// pending returns change as a draft records it: numbered and pending.
func pending(number int, change proposal.Change) proposal.Change {
	change.Number = number
	change.Outcome = proposal.Outcome{State: proposal.StatePending}
	return change
}

// moment parses text as a timefield.Moment and fails the test when it does
// not parse.
func moment(t *testing.T, text string) *timefield.Moment {
	t.Helper()
	value, err := timefield.ParseMoment(text)
	if err != nil {
		t.Fatalf("ParseMoment(%s) = %v", text, err)
	}
	return &value
}

func TestWriteTools_Every_ReadOnlyWithObjectSchema(t *testing.T) {
	t.Parallel()
	tools := WriteTools(task.New(nil), testSpaceID, proposal.NewDraft(testSpaceID))

	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name())
		if !apogee.IsReadOnly(tool) {
			t.Errorf("%s is not read-only", tool.Name())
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

func TestWriteTools_EachTool_RecordsItsChangeAndWritesNothing(t *testing.T) {
	t.Parallel()
	service := newService(t)
	trip := createTask(t, service, task.NewTask{Title: "Plan the trip"})
	paint := createTask(t, service, task.NewTask{Title: "Buy paint"})
	fence := createTask(t, service, task.NewTask{Title: "Paint the fence"})
	brushes := createTask(t, service, task.NewTask{Title: "Clean the brushes"})
	sanded := createTask(t, service, task.NewTask{Title: "Sand the fence"})
	ctx := context.Background()
	if _, err := service.AddDependency(ctx, testSpaceID, testActor, fence.ID, paint.ID); err != nil {
		t.Fatalf("AddDependency() = %v", err)
	}
	if _, _, err := service.Complete(ctx, testSpaceID, testActor, sanded.ID); err != nil {
		t.Fatalf("Complete() = %v", err)
	}
	openStatus := readTask(t, service, paint.ID).Status
	closedStatus := readTask(t, service, sanded.ID).Status
	priority := 1
	tests := []struct {
		name string
		tool string
		args string
		want proposal.Change
	}{
		{
			"create_task with every field",
			createTaskName,
			`{"title": "Buy oat milk", "parent": "` + trip.ID + `", "notes": "The barista kind.",
				"priority": 1, "labels": ["shop"], "due": "2026-12-24"}`,
			proposal.Change{Op: proposal.OpCreate, Create: &task.NewTask{
				Parent:   trip.ID,
				Title:    "Buy oat milk",
				Notes:    "The barista kind.",
				Priority: &priority,
				Labels:   []string{"shop"},
				Due:      moment(t, "2026-12-24"),
			}},
		},
		{
			"update_task with seen values held",
			updateTaskName,
			`{"id": "` + paint.ID + `", "title": {"seen": "Buy paint", "new": "Buy oil paint"}}`,
			proposal.Change{Op: proposal.OpUpdate, Task: paint.ID, Edit: &task.Edit{
				Title: &task.Change[string]{Seen: "Buy paint", New: "Buy oil paint"},
			}},
		},
		{
			"move_task named by id prefixes",
			moveTaskName,
			`{"id": "` + fence.ID[:len(fence.ID)-1] + `", "parent": "` + trip.ID[:len(trip.ID)-1] + `"}`,
			proposal.Change{
				Op: proposal.OpMove, Task: fence.ID, SeenParent: space.InboxID, Parent: trip.ID,
			},
		},
		{
			"add_dependency",
			addDependencyName,
			`{"id": "` + fence.ID + `", "dep": "` + brushes.ID + `"}`,
			proposal.Change{Op: proposal.OpAddDependency, Task: fence.ID, Dep: brushes.ID},
		},
		{
			"remove_dependency",
			removeDependencyName,
			`{"id": "` + fence.ID + `", "dep": "` + paint.ID + `"}`,
			proposal.Change{Op: proposal.OpRemoveDependency, Task: fence.ID, Dep: paint.ID},
		},
		{
			"complete_task",
			completeTaskName,
			`{"id": "` + paint.ID + `"}`,
			proposal.Change{Op: proposal.OpComplete, Task: paint.ID, SeenStatus: openStatus},
		},
		{
			"drop_task",
			dropTaskName,
			`{"id": "` + fence.ID + `", "reason": "The fence is gone."}`,
			proposal.Change{
				Op: proposal.OpDrop, Task: fence.ID, SeenStatus: openStatus, Reason: "The fence is gone.",
			},
		},
		{
			"reopen_task",
			reopenTaskName,
			`{"id": "` + sanded.ID + `", "reason": "It peeled."}`,
			proposal.Change{
				Op: proposal.OpReopen, Task: sanded.ID, SeenStatus: closedStatus, Reason: "It peeled.",
			},
		},
		{
			"add_log_entry",
			addLogEntryName,
			`{"id": "` + fence.ID + `", "text": "First coat done."}`,
			proposal.Change{Op: proposal.OpLog, Task: fence.ID, Text: "First coat done."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			draft := proposal.NewDraft(testSpaceID)
			before := etags(t, service)

			result := execute(t, writeToolNamed(t, service, draft, tt.tool), tt.args)

			if result.IsError {
				t.Fatalf("result = %+v, want the change proposed", result)
			}
			var answered proposedResult
			decodeContent(t, result, &answered)
			if answered.Proposed != 1 {
				t.Errorf("proposed = %d, want 1", answered.Proposed)
			}
			want := []proposal.Change{pending(1, tt.want)}
			if got := draft.Changes(); !reflect.DeepEqual(got, want) {
				t.Errorf("changes = %+v, want %+v", got, want)
			}
			if after := etags(t, service); !maps.Equal(after, before) {
				t.Errorf("tasks after the call = %v, want them unwritten: %v", after, before)
			}
		})
	}
}

func TestCreateTask_TwoCreates_AnswersEachRef(t *testing.T) {
	t.Parallel()
	service := newService(t)
	draft := proposal.NewDraft(testSpaceID)
	tool := writeToolNamed(t, service, draft, createTaskName)

	execute(t, tool, `{"title": "Plan the trip"}`)
	result := execute(t, tool, `{"title": "Book the train", "parent": "@new-1"}`)

	var answered proposedResult
	decodeContent(t, result, &answered)
	if answered != (proposedResult{Proposed: 2, Ref: "@new-2"}) {
		t.Errorf("answer = %+v, want change 2 with ref @new-2", answered)
	}
}

func TestUpdateTask_StaleSeenValue_ErrorResultAndNothingWritten(t *testing.T) {
	t.Parallel()
	service := newService(t)
	current := createTask(t, service, task.NewTask{Title: "Buy milk"})
	draft := proposal.NewDraft(testSpaceID)
	tool := writeToolNamed(t, service, draft, updateTaskName)

	result := execute(t, tool, `{"id": "`+current.ID+`",
		"title": {"seen": "Buy bread", "new": "Buy oat milk"}}`)

	if !result.IsError || !strings.Contains(result.Content, "changed since it was read: title") {
		t.Errorf("result = %+v, want a conflict error naming title", result)
	}
	if changes := draft.Changes(); len(changes) != 0 {
		t.Errorf("changes = %+v, want none recorded", changes)
	}
	if got := readTask(t, service, current.ID).Title; got != "Buy milk" {
		t.Errorf("title = %q, want it unchanged", got)
	}
}

func TestUpdateTask_ProposedTask_RecordedWithoutReading(t *testing.T) {
	t.Parallel()
	service := newService(t)
	draft := proposal.NewDraft(testSpaceID)
	execute(t, writeToolNamed(t, service, draft, createTaskName), `{"title": "Buy milk"}`)

	result := execute(t, writeToolNamed(t, service, draft, updateTaskName),
		`{"id": "@new-1", "title": {"seen": "Buy milk", "new": "Buy oat milk"}}`)

	changes := draft.Changes()
	if result.IsError || len(changes) != 2 || changes[1].Task != "@new-1" {
		t.Errorf("result = %+v, changes = %+v, want an update of @new-1", result, changes)
	}
}

func TestMoveTask_ProposedTask_SeenParentFromItsCreate(t *testing.T) {
	t.Parallel()
	service := newService(t)
	trip := createTask(t, service, task.NewTask{Title: "Plan the trip"})
	tests := []struct {
		name           string
		createArgs     string
		wantSeenParent string
	}{
		{"created below a task", `{"title": "Book the train", "parent": "` + trip.ID + `"}`, trip.ID},
		{"created in the inbox", `{"title": "Book the train"}`, space.InboxID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			draft := proposal.NewDraft(testSpaceID)
			execute(t, writeToolNamed(t, service, draft, createTaskName), tt.createArgs)

			execute(t, writeToolNamed(t, service, draft, moveTaskName), `{"id": "@new-1"}`)

			want := pending(2, proposal.Change{
				Op: proposal.OpMove, Task: "@new-1", SeenParent: tt.wantSeenParent,
			})
			if changes := draft.Changes(); len(changes) != 2 || !reflect.DeepEqual(changes[1], want) {
				t.Errorf("changes = %+v, want the move %+v", changes, want)
			}
		})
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
		{"blank title", createTaskName, `{"title": " "}`, "needs a title"},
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
		{"unissued ref", addLogEntryName, `{"id": "@new-1", "text": "hi"}`, "@new-1"},
		{"close a proposed task", completeTaskName, `{"id": "@new-1"}`, "this proposal creates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			draft := proposal.NewDraft(testSpaceID)

			result := execute(t, writeToolNamed(t, service, draft, tt.tool), tt.args)

			if !result.IsError || !strings.Contains(result.Content, tt.wantText) {
				t.Errorf("result = %+v, want an error holding %q", result, tt.wantText)
			}
			if changes := draft.Changes(); len(changes) != 0 {
				t.Errorf("changes = %+v, want none recorded", changes)
			}
		})
	}
}

func TestWriteTools_CancelledContext_ReturnsError(t *testing.T) {
	t.Parallel()
	service := newService(t)
	tool := writeToolNamed(t, service, proposal.NewDraft(testSpaceID), createTaskName)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := tool.Execute(ctx, apogee.ToolCall{ID: "call-1", Arguments: []byte(`{"title": "a"}`)})

	if err == nil {
		t.Error("Execute() error = nil, want the context's error")
	}
}
