// Package tasktools gives the AI the operations of task.Service as apogee
// tools bound to one space. It is an adapter only: every operation stays
// defined once in internal/task, and a tool decodes the model's arguments,
// calls the Service and renders its answer as JSON.
//
// A tool answers a failure the model can act on, such as an unknown id or bad
// arguments, with a tool result marked as an error that carries the failure's
// own text; it returns a Go error only when its context ended. Tools hold no
// mutable state, so one serves any number of calls.
package tasktools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/task"
)

// The names the model calls the read tools by.
const (
	getTaskName     = "get_task"
	taskTreeName    = "task_tree"
	readyTasksName  = "ready_tasks"
	searchTasksName = "search_tasks"
)

// ReadTools returns the tools that read the tasks of the space spaceID
// through service, each read-only: get_task, task_tree, ready_tasks and
// search_tasks, in that order.
func ReadTools(service *task.Service, spaceID string) []apogee.Tool {
	base := readTool{service: service, spaceID: spaceID}
	return []apogee.Tool{
		getTask{base},
		taskTree{base},
		readyTasks{base},
		searchTasks{base},
	}
}

// readTool is what every read tool holds: the Service it reads through and
// the space it is bound to. It declares the tool read-only.
type readTool struct {
	service *task.Service
	spaceID string
}

// ReadOnly reports true: a read tool writes nothing.
func (readTool) ReadOnly() bool {
	return true
}

// getTask reads one task in full.
type getTask struct {
	readTool
}

// Name returns get_task.
func (getTask) Name() string {
	return getTaskName
}

// Description tells the model what get_task answers.
func (getTask) Description() string {
	return "Read one task in full: its fields, notes and time fields. " +
		"The id may be the task's id, one of its former ids, or a prefix of one id."
}

// Schema declares get_task's one argument, the task id.
func (getTask) Schema() json.RawMessage {
	return json.RawMessage(`{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id of the task to read."}
  },
  "required": ["id"],
  "additionalProperties": false
}`)
}

// Execute reads the task the call's id names and answers with it as JSON.
func (tool getTask) Execute(ctx context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	var args struct {
		ID string `json:"id"`
	}
	if err := decodeArgs(call.Arguments, &args); err != nil {
		return errorResult(ctx, call.ID, err)
	}
	if strings.TrimSpace(args.ID) == "" {
		return errorResult(ctx, call.ID, errors.New("invalid arguments: id is required"))
	}

	current, err := tool.service.Get(ctx, tool.spaceID, args.ID)
	if err != nil {
		return errorResult(ctx, call.ID, err)
	}
	return jsonResult(call.ID, taskFrom(current))
}

// taskTree reads the task tree.
type taskTree struct {
	readTool
}

// Name returns task_tree.
func (taskTree) Name() string {
	return taskTreeName
}

// Description tells the model what task_tree answers.
func (taskTree) Description() string {
	return "List the task tree: the top-level tasks, each with the tasks below it " +
		"under children, in tree order. Closed tasks are left out unless include_closed is true."
}

// Schema declares task_tree's one optional argument, include_closed.
func (taskTree) Schema() json.RawMessage {
	return json.RawMessage(`{
  "type": "object",
  "properties": {
    "include_closed": {
      "type": "boolean",
      "description": "Also list closed tasks and the tasks below them. Defaults to false."
    }
  },
  "additionalProperties": false
}`)
}

// Execute reads the task tree and answers with it as a JSON array.
func (tool taskTree) Execute(ctx context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	var args struct {
		IsClosedIncluded bool `json:"include_closed"`
	}
	if err := decodeArgs(call.Arguments, &args); err != nil {
		return errorResult(ctx, call.ID, err)
	}

	nodes, err := tool.service.Tree(ctx, tool.spaceID, args.IsClosedIncluded)
	if err != nil {
		return errorResult(ctx, call.ID, err)
	}
	return jsonResult(call.ID, nodesFrom(nodes))
}

// readyTasks lists the tasks ready to work on.
type readyTasks struct {
	readTool
}

// Name returns ready_tasks.
func (readyTasks) Name() string {
	return readyTasksName
}

// Description tells the model what ready_tasks answers.
func (readyTasks) Description() string {
	return "List the tasks ready to work on: open, not started and blocked by no " +
		"open dependency, most urgent first."
}

// Schema declares that ready_tasks takes no arguments.
func (readyTasks) Schema() json.RawMessage {
	return json.RawMessage(`{
  "type": "object",
  "properties": {},
  "additionalProperties": false
}`)
}

// Execute lists the ready tasks and answers with them as a JSON array.
func (tool readyTasks) Execute(ctx context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	var args struct{}
	if err := decodeArgs(call.Arguments, &args); err != nil {
		return errorResult(ctx, call.ID, err)
	}

	summaries, err := tool.service.Ready(ctx, tool.spaceID)
	if err != nil {
		return errorResult(ctx, call.ID, err)
	}
	return jsonResult(call.ID, summariesFrom(summaries))
}

// searchTasks finds tasks by words.
type searchTasks struct {
	readTool
}

// Name returns search_tasks.
func (searchTasks) Name() string {
	return searchTasksName
}

// Description tells the model what search_tasks answers.
func (searchTasks) Description() string {
	return "Find tasks, open or closed, whose id, title or notes hold every word of " +
		"text, best match first; when none holds every word, those holding some of them."
}

// Schema declares search_tasks' one argument, the text to search for.
func (searchTasks) Schema() json.RawMessage {
	return json.RawMessage(`{
  "type": "object",
  "properties": {
    "text": {"type": "string", "description": "The words to search for."}
  },
  "required": ["text"],
  "additionalProperties": false
}`)
}

// Execute searches for the call's text and answers with the matching tasks
// as a JSON array.
func (tool searchTasks) Execute(ctx context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	var args struct {
		Text string `json:"text"`
	}
	if err := decodeArgs(call.Arguments, &args); err != nil {
		return errorResult(ctx, call.ID, err)
	}
	if strings.TrimSpace(args.Text) == "" {
		return errorResult(ctx, call.ID, errors.New("invalid arguments: text is required"))
	}

	summaries, err := tool.service.Search(ctx, tool.spaceID, args.Text)
	if err != nil {
		return errorResult(ctx, call.ID, err)
	}
	return jsonResult(call.ID, summariesFrom(summaries))
}

// decodeArgs decodes the argument object raw into target strictly: a key
// target has no field for, a value of the wrong type or anything after the
// object fails. Empty arguments decode as an empty object.
func decodeArgs(raw json.RawMessage, target any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = json.RawMessage(`{}`)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("invalid arguments: more than one JSON value")
	}
	return nil
}
