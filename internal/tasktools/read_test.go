package tasktools

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/apogee"
	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
)

// testSpaceID is the id of the one space newService opens.
const testSpaceID = "home"

// testActor is the actor the tests create and close tasks as.
var testActor = task.Actor{Kind: task.ActorUser}

// newService opens a fresh space under t.TempDir() and returns a Service over
// it. It skips the test when git is not installed and closes the space when
// the test ends.
func newService(t *testing.T) *task.Service {
	t.Helper()
	service, _ := newSpace(t)
	return service
}

// newSpace opens a fresh space as newService does and returns a Service over
// it with the space's store, for tests that read what the Service hides.
func newSpace(t *testing.T) (*task.Service, *store.Store) {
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
	opened, err := set.Get(testSpaceID)
	if err != nil {
		t.Fatalf("Get(%s) = %v", testSpaceID, err)
	}
	return task.New(set), opened.Store
}

// createTask creates spec in the test space and fails the test when the
// Service refuses it.
func createTask(t *testing.T, service *task.Service, spec task.NewTask) task.Task {
	t.Helper()
	created, err := service.Create(context.Background(), testSpaceID, testActor, spec)
	if err != nil {
		t.Fatalf("Create(%s) = %v", spec.Title, err)
	}
	return created
}

// toolNamed returns the read tool called name, bound to the test space.
func toolNamed(t *testing.T, service *task.Service, name string) apogee.Tool {
	t.Helper()
	for _, tool := range ReadTools(service, testSpaceID) {
		if tool.Name() == name {
			return tool
		}
	}
	t.Fatalf("no read tool named %s", name)
	return nil
}

// execute runs tool with the argument object args and fails the test when it
// returns a Go error.
func execute(t *testing.T, tool apogee.Tool, args string) apogee.ToolResult {
	t.Helper()
	result, err := tool.Execute(
		context.Background(),
		apogee.ToolCall{ID: "call-1", Tool: tool.Name(), Arguments: json.RawMessage(args)},
	)
	if err != nil {
		t.Fatalf("%s.Execute(%s) error = %v", tool.Name(), args, err)
	}
	if result.CallID != "call-1" {
		t.Errorf("%s.Execute() call id = %q, want call-1", tool.Name(), result.CallID)
	}
	return result
}

// decodeContent unmarshals a successful result's content into target and
// fails the test when the result is an error or not JSON.
func decodeContent(t *testing.T, result apogee.ToolResult, target any) {
	t.Helper()
	if result.IsError {
		t.Fatalf("result is an error: %s", result.Content)
	}
	if err := json.Unmarshal([]byte(result.Content), target); err != nil {
		t.Fatalf("result %q is not JSON: %v", result.Content, err)
	}
}

// listedIDs returns the ids of a list result, in order.
func listedIDs(t *testing.T, result apogee.ToolResult) []string {
	t.Helper()
	var listed []struct {
		ID string `json:"id"`
	}
	decodeContent(t, result, &listed)
	ids := make([]string, 0, len(listed))
	for _, entry := range listed {
		ids = append(ids, entry.ID)
	}
	return ids
}

// treeNode is a task_tree result node as the tests read it.
type treeNode struct {
	ID       string     `json:"id"`
	Children []treeNode `json:"children"`
}

// findNode returns the node id names anywhere in nodes, or nil.
func findNode(nodes []treeNode, id string) *treeNode {
	for index := range nodes {
		if nodes[index].ID == id {
			return &nodes[index]
		}
		if found := findNode(nodes[index].Children, id); found != nil {
			return found
		}
	}
	return nil
}

func TestReadTools_Every_ReadOnlyWithObjectSchema(t *testing.T) {
	t.Parallel()
	tools := ReadTools(task.New(nil), testSpaceID)

	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name())
		if !apogee.IsReadOnly(tool) {
			t.Errorf("%s is not read-only", tool.Name())
		}
		var schema map[string]any
		if err := json.Unmarshal(tool.Schema(), &schema); err != nil {
			t.Errorf("%s schema is not JSON: %v", tool.Name(), err)
			continue
		}
		if schema["type"] != "object" {
			t.Errorf("%s schema type = %v, want object", tool.Name(), schema["type"])
		}
		if tool.Description() == "" {
			t.Errorf("%s has no description", tool.Name())
		}
	}

	want := []string{"get_task", "task_tree", "ready_tasks", "search_tasks", "list_projects"}
	if !slices.Equal(names, want) {
		t.Errorf("ReadTools() names = %v, want %v", names, want)
	}
}

func TestGetTask_KnownID_ReturnsTaskJSON(t *testing.T) {
	t.Parallel()
	service := newService(t)
	priority := 1
	created := createTask(t, service, task.NewTask{
		Title:    "Buy milk",
		Notes:    "Semi-skimmed.",
		Priority: &priority,
		Labels:   []string{"errand"},
	})

	result := execute(t, toolNamed(t, service, getTaskName), `{"id":"`+created.ID+`"}`)

	var got map[string]any
	decodeContent(t, result, &got)
	want := map[string]any{
		"id":        created.ID,
		"parent_id": space.InboxID,
		"title":     "Buy milk",
		"notes":     "Semi-skimmed.",
		"priority":  float64(1),
		"category":  "todo",
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("get_task %s = %v, want %v", key, got[key], value)
		}
	}
	if labels, _ := got["labels"].([]any); len(labels) != 1 || labels[0] != "errand" {
		t.Errorf("get_task labels = %v, want [errand]", got["labels"])
	}
	if createdText, _ := got["created"].(string); createdText == "" {
		t.Error("get_task created is empty")
	}
}

func TestTaskTree_ClosedSubtask_ShownOnlyWithIncludeClosed(t *testing.T) {
	t.Parallel()
	service := newService(t)
	parent := createTask(t, service, task.NewTask{Title: "Plan the trip"})
	subtask := createTask(t, service, task.NewTask{Title: "Book the train", Parent: parent.ID})
	if _, _, err := service.Complete(
		context.Background(),
		testSpaceID,
		testActor,
		subtask.ID,
	); err != nil {
		t.Fatalf("Complete(%s) = %v", subtask.ID, err)
	}
	tool := toolNamed(t, service, taskTreeName)

	var openTree, fullTree []treeNode
	decodeContent(t, execute(t, tool, `{}`), &openTree)
	decodeContent(t, execute(t, tool, `{"include_closed":true}`), &fullTree)

	if node := findNode(openTree, parent.ID); node == nil || len(node.Children) != 0 {
		t.Errorf("task_tree {} node %s = %+v, want it without children", parent.ID, node)
	}
	node := findNode(fullTree, parent.ID)
	if node == nil || findNode(node.Children, subtask.ID) == nil {
		t.Errorf("task_tree include_closed node %s = %+v, want %s below it",
			parent.ID, node, subtask.ID)
	}
}

func TestReadyTasks_OpenTask_Listed(t *testing.T) {
	t.Parallel()
	service := newService(t)
	created := createTask(t, service, task.NewTask{Title: "Water the plants"})

	ids := listedIDs(t, execute(t, toolNamed(t, service, readyTasksName), `{}`))

	if !slices.Contains(ids, created.ID) {
		t.Errorf("ready_tasks ids = %v, want %s among them", ids, created.ID)
	}
}

func TestSearchTasks_TitleWord_FindsTask(t *testing.T) {
	t.Parallel()
	service := newService(t)
	wanted := createTask(t, service, task.NewTask{Title: "Renew the passport"})
	createTask(t, service, task.NewTask{Title: "Water the plants"})

	ids := listedIDs(t, execute(t, toolNamed(t, service, searchTasksName), `{"text":"passport"}`))

	if !slices.Equal(ids, []string{wanted.ID}) {
		t.Errorf("search_tasks ids = %v, want [%s]", ids, wanted.ID)
	}
}

// projectMapAnswer is a list_projects result as the tests read it, each list
// kept raw so a test can tell [] from null.
type projectMapAnswer struct {
	Areas []struct {
		Area struct {
			ID string `json:"id"`
		} `json:"area"`
		Projects json.RawMessage `json:"projects"`
	} `json:"areas"`
	Unfiled json.RawMessage `json:"unfiled"`
}

// idsOf decodes the raw summary list raw and returns its ids, in order.
func idsOf(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var listed []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &listed); err != nil {
		t.Fatalf("list %s is not a JSON array: %v", raw, err)
	}
	ids := make([]string, 0, len(listed))
	for _, entry := range listed {
		ids = append(ids, entry.ID)
	}
	return ids
}

func TestListProjects_AreasAndUnfiled_ProjectsByArea(t *testing.T) {
	t.Parallel()
	service := newService(t)
	ctx := context.Background()
	area, err := service.CreateArea(ctx, testSpaceID, testActor, "Home")
	if err != nil {
		t.Fatalf("CreateArea() = %v", err)
	}
	inArea, err := service.CreateProject(ctx, testSpaceID, testActor,
		task.NewTask{Parent: area.ID, Title: "Renovate the kitchen"})
	if err != nil {
		t.Fatalf("CreateProject() = %v", err)
	}
	unfiled, err := service.CreateProject(ctx, testSpaceID, testActor,
		task.NewTask{Title: "Learn Spanish"})
	if err != nil {
		t.Fatalf("CreateProject() = %v", err)
	}

	result := execute(t, toolNamed(t, service, listProjectsName), `{}`)

	var got projectMapAnswer
	decodeContent(t, result, &got)
	if len(got.Areas) != 1 || got.Areas[0].Area.ID != area.ID {
		t.Fatalf("list_projects areas = %+v, want only %s", got.Areas, area.ID)
	}
	if ids := idsOf(t, got.Areas[0].Projects); !slices.Equal(ids, []string{inArea.ID}) {
		t.Errorf("list_projects projects of %s = %v, want [%s]", area.ID, ids, inArea.ID)
	}
	if ids := idsOf(t, got.Unfiled); !slices.Equal(ids, []string{unfiled.ID}) {
		t.Errorf("list_projects unfiled = %v, want [%s]", ids, unfiled.ID)
	}
}

func TestListProjects_NoProjects_EmptyListsNotNull(t *testing.T) {
	t.Parallel()
	service := newService(t)
	area, err := service.CreateArea(context.Background(), testSpaceID, testActor, "Home")
	if err != nil {
		t.Fatalf("CreateArea() = %v", err)
	}

	result := execute(t, toolNamed(t, service, listProjectsName), `{}`)

	var got projectMapAnswer
	decodeContent(t, result, &got)
	if len(got.Areas) != 1 || got.Areas[0].Area.ID != area.ID {
		t.Fatalf("list_projects areas = %+v, want only %s", got.Areas, area.ID)
	}
	if projects := string(got.Areas[0].Projects); projects != "[]" {
		t.Errorf("list_projects projects of %s = %s, want []", area.ID, projects)
	}
	if unfiled := string(got.Unfiled); unfiled != "[]" {
		t.Errorf("list_projects unfiled = %s, want []", unfiled)
	}
}

func TestListProjects_NoAreas_AreasEmptyNotNull(t *testing.T) {
	t.Parallel()
	service := newService(t)

	result := execute(t, toolNamed(t, service, listProjectsName), `{}`)

	if !strings.Contains(result.Content, `"areas":[]`) {
		t.Errorf("list_projects = %s, want areas as []", result.Content)
	}
}

func TestGetTask_UnknownID_ErrorResultNamesID(t *testing.T) {
	t.Parallel()
	service := newService(t)

	result := execute(t, toolNamed(t, service, getTaskName), `{"id":"no-such-task"}`)

	if !result.IsError {
		t.Fatalf("get_task unknown id = %q, want an error result", result.Content)
	}
	if !strings.Contains(result.Content, "no-such-task") {
		t.Errorf("get_task unknown id text = %q, want it to name no-such-task", result.Content)
	}
}

func TestReadTools_BadArguments_ErrorResult(t *testing.T) {
	t.Parallel()
	service := newService(t)
	tests := []struct {
		name string
		tool string
		args string
	}{
		{name: "get_task without id", tool: getTaskName, args: `{}`},
		{name: "get_task with a blank id", tool: getTaskName, args: `{"id":"  "}`},
		{name: "get_task with a number id", tool: getTaskName, args: `{"id":7}`},
		{name: "get_task with an unknown key", tool: getTaskName, args: `{"id":"x","extra":1}`},
		{name: "task_tree with a text flag", tool: taskTreeName, args: `{"include_closed":"yes"}`},
		{name: "ready_tasks with an unknown key", tool: readyTasksName, args: `{"limit":3}`},
		{name: "search_tasks without text", tool: searchTasksName, args: `{}`},
		{name: "search_tasks with an array", tool: searchTasksName, args: `["passport"]`},
		{name: "search_tasks with two objects", tool: searchTasksName, args: `{"text":"a"}{}`},
		{name: "list_projects with an unknown key", tool: listProjectsName, args: `{"area":"home"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := execute(t, toolNamed(t, service, tt.tool), tt.args)

			if !result.IsError || result.Content == "" {
				t.Errorf("%s(%s) = %+v, want an error result with text", tt.tool, tt.args, result)
			}
		})
	}
}

func TestReadTools_UnknownSpace_ErrorResult(t *testing.T) {
	t.Parallel()
	service := newService(t)
	tool := ReadTools(service, "nowhere")[2]

	result, err := tool.Execute(context.Background(), apogee.ToolCall{ID: "call-1"})

	if err != nil {
		t.Fatalf("%s.Execute() error = %v", tool.Name(), err)
	}
	if !result.IsError {
		t.Errorf("%s.Execute() = %q, want an error result", tool.Name(), result.Content)
	}
}

func TestGetTask_CancelledContext_ReturnsError(t *testing.T) {
	t.Parallel()
	service := newService(t)
	created := createTask(t, service, task.NewTask{Title: "Call the plumber"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := toolNamed(t, service, getTaskName).Execute(ctx, apogee.ToolCall{
		ID:        "call-1",
		Arguments: json.RawMessage(`{"id":"` + created.ID + `"}`),
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("get_task with a cancelled context error = %v, want context.Canceled", err)
	}
}
