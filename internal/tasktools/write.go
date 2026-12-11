package tasktools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/task"
	"github.com/airiclenz/doolittle/internal/timefield"
)

// The names the model calls the write tools by.
const (
	createTaskName       = "create_task"
	updateTaskName       = "update_task"
	moveTaskName         = "move_task"
	addDependencyName    = "add_dependency"
	removeDependencyName = "remove_dependency"
	completeTaskName     = "complete_task"
	dropTaskName         = "drop_task"
	reopenTaskName       = "reopen_task"
	addLogEntryName      = "add_log_entry"
)

// aiActor is who every write tool acts as, so a Log entry a write records is
// authored "ai".
var aiActor = task.Actor{Kind: task.ActorAI}

// WriteTools returns the tools that change the tasks of the space spaceID
// through service, acting as the AI: create_task, update_task, move_task,
// add_dependency, remove_dependency, complete_task, drop_task, reopen_task and
// add_log_entry, in that order. None is read-only, so apogee asks its
// Approver before each call runs. No tool removes a task.
func WriteTools(service *task.Service, spaceID string) []apogee.Tool {
	return []apogee.Tool{
		createTaskTool(service, spaceID),
		updateTaskTool(service, spaceID),
		moveTaskTool(service, spaceID),
		addDependencyTool(service, spaceID),
		removeDependencyTool(service, spaceID),
		completeTaskTool(service, spaceID),
		dropTaskTool(service, spaceID),
		reopenTaskTool(service, spaceID),
		addLogEntryTool(service, spaceID),
	}
}

// writeTool is one write tool: what the model reads about it, and apply,
// which carries out a call whose arguments decoded into A and returns the
// value the tool answers with as JSON.
type writeTool[A any] struct {
	name        string
	description string
	schema      string
	apply       func(ctx context.Context, args A) (any, error)
}

// Name returns the name the model calls the tool by.
func (tool writeTool[A]) Name() string {
	return tool.name
}

// Description tells the model what the tool does.
func (tool writeTool[A]) Description() string {
	return tool.description
}

// Schema declares the tool's arguments.
func (tool writeTool[A]) Schema() json.RawMessage {
	return json.RawMessage(tool.schema)
}

// ReadOnly reports false: a write tool changes tasks, so each call needs
// approval.
func (writeTool[A]) ReadOnly() bool {
	return false
}

// Execute decodes the call's arguments, applies them and answers with the
// written result as JSON.
func (tool writeTool[A]) Execute(ctx context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	var args A
	if err := decodeArgs(call.Arguments, &args); err != nil {
		return errorResult(ctx, call.ID, err)
	}

	written, err := tool.apply(ctx, args)
	if err != nil {
		return errorResult(ctx, call.ID, err)
	}
	return jsonResult(call.ID, written)
}

// createArgs are create_task's arguments.
type createArgs struct {
	Title    string   `json:"title"`
	Parent   string   `json:"parent"`
	Notes    string   `json:"notes"`
	Priority *int     `json:"priority"`
	Labels   []string `json:"labels"`
	Due      string   `json:"due"`
	Start    string   `json:"start"`
	Recur    string   `json:"recur"`
}

// createTaskTool returns create_task, which creates a task.
func createTaskTool(service *task.Service, spaceID string) apogee.Tool {
	return writeTool[createArgs]{
		name: createTaskName,
		description: "Create a task and answer with it as written. Without a parent it goes " +
			"into the inbox. Its id is made from its title.",
		schema: `{
  "type": "object",
  "properties": {
    "title": {"type": "string", "description": "The task's title."},
    "parent": {"type": "string", "description": "The id of the task to create it below; omit for the inbox."},
    "notes": {"type": "string", "description": "The task's notes, in markdown."},
    "priority": {"type": "integer", "minimum": 0, "maximum": 4, "description": "0 is the most urgent, 4 the least; defaults to 2."},
    "labels": {"type": "array", "items": {"type": "string"}, "description": "The task's labels."},
    "due": {"type": "string", "description": "When it is due: a date (2006-01-02) or an RFC 3339 date-time with an offset."},
    "start": {"type": "string", "description": "When work on it can start, as due is written."},
    "recur": {"type": "string", "description": "Its recurrence, as an RRULE value such as FREQ=WEEKLY;BYDAY=MO."}
  },
  "required": ["title"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args createArgs) (any, error) {
			due, dueErr := parsedOf("due", args.Due, timefield.ParseMoment)
			start, startErr := parsedOf("start", args.Start, timefield.ParseMoment)
			recur, recurErr := parsedOf("recur", args.Recur, timefield.ParseRule)
			if err := errors.Join(dueErr, startErr, recurErr); err != nil {
				return nil, err
			}

			created, err := service.Create(ctx, spaceID, aiActor, task.NewTask{
				Parent:   args.Parent,
				Title:    args.Title,
				Notes:    args.Notes,
				Priority: args.Priority,
				Labels:   args.Labels,
				Due:      due,
				Start:    start,
				Recur:    recur,
			})
			if err != nil {
				return nil, err
			}
			return taskFrom(created), nil
		},
	}
}

// change is one field of an update_task call: the value the model read and
// the value to set. Both must be given.
type change[T any] struct {
	Seen *T `json:"seen"`
	New  *T `json:"new"`
}

// updateArgs are update_task's arguments; a field left out is not changed.
type updateArgs struct {
	ID       string            `json:"id"`
	Title    *change[string]   `json:"title"`
	Notes    *change[string]   `json:"notes"`
	Status   *change[string]   `json:"status"`
	Priority *change[int]      `json:"priority"`
	Labels   *change[[]string] `json:"labels"`
	Due      *change[string]   `json:"due"`
	Start    *change[string]   `json:"start"`
	Recur    *change[string]   `json:"recur"`
}

// edit returns the task.Edit the arguments ask for. It fails with an
// invalid-arguments error, naming every field at fault, when a field lacks
// its seen or new value or a time field's text does not parse.
func (args updateArgs) edit() (task.Edit, error) {
	title, titleErr := changeOf(task.FieldTitle, args.Title)
	notes, notesErr := changeOf(task.FieldNotes, args.Notes)
	status, statusErr := changeOf(task.FieldStatus, args.Status)
	priority, priorityErr := changeOf(task.FieldPriority, args.Priority)
	labels, labelsErr := changeOf(task.FieldLabels, args.Labels)
	due, dueErr := timeChangeOf(task.FieldDue, args.Due, timefield.ParseMoment)
	start, startErr := timeChangeOf(task.FieldStart, args.Start, timefield.ParseMoment)
	recur, recurErr := timeChangeOf(task.FieldRecur, args.Recur, timefield.ParseRule)
	err := errors.Join(
		titleErr, notesErr, statusErr, priorityErr, labelsErr, dueErr, startErr, recurErr,
	)
	if err != nil {
		return task.Edit{}, err
	}

	return task.Edit{
		Title:    title,
		Notes:    notes,
		Status:   status,
		Priority: priority,
		Labels:   labels,
		Due:      due,
		Start:    start,
		Recur:    recur,
	}, nil
}

// updateTaskTool returns update_task, which changes a task's fields, each
// only while it still holds the value the model read (decision D23).
func updateTaskTool(service *task.Service, spaceID string) apogee.Tool {
	pair := func(valueSchema string, meaning string) string {
		return `{"type": "object", "description": "` + meaning + `", "properties": ` +
			`{"seen": ` + valueSchema + `, "new": ` + valueSchema + `}, ` +
			`"required": ["seen", "new"], "additionalProperties": false}`
	}
	timeMeaning := ` As written by get_task; \"\" for none.`
	return writeTool[updateArgs]{
		name: updateTaskName,
		description: "Change fields of a task and answer with it as written. Give each field " +
			"to change as seen, the value you read with get_task, and new, the value to set; " +
			"fields left out stay as they are. When a field no longer holds its seen value " +
			"nothing is written: read the task again and retry. The status cannot close or " +
			"reopen a task; complete_task, drop_task and reopen_task do that.",
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id of the task to change."},
    "title": ` + pair(`{"type": "string"}`, "The title.") + `,
    "notes": ` + pair(`{"type": "string"}`, "The notes, in markdown, without the Log.") + `,
    "status": ` + pair(`{"type": "string"}`, "The status.") + `,
    "priority": ` + pair(`{"type": "integer", "minimum": 0, "maximum": 4}`, "The priority.") + `,
    "labels": ` + pair(`{"type": "array", "items": {"type": "string"}}`, "The labels.") + `,
    "due": ` + pair(`{"type": "string"}`, "When it is due."+timeMeaning) + `,
    "start": ` + pair(`{"type": "string"}`, "When work on it can start."+timeMeaning) + `,
    "recur": ` + pair(`{"type": "string"}`, "Its RRULE recurrence."+timeMeaning) + `
  },
  "required": ["id"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args updateArgs) (any, error) {
			if err := requireText("id", args.ID); err != nil {
				return nil, err
			}
			edit, err := args.edit()
			if err != nil {
				return nil, err
			}

			written, err := service.Update(ctx, spaceID, aiActor, args.ID, edit)
			if err != nil {
				return nil, err
			}
			return taskFrom(written), nil
		},
	}
}

// moveArgs are move_task's arguments.
type moveArgs struct {
	ID     string `json:"id"`
	Parent string `json:"parent"`
}

// moveTaskTool returns move_task, which moves a task in the tree.
func moveTaskTool(service *task.Service, spaceID string) apogee.Tool {
	return writeTool[moveArgs]{
		name: moveTaskName,
		description: "Move a task, with the tasks below it, under another task, or to the top " +
			"of the tree without a parent, and answer with it as written. Its id stays.",
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id of the task to move."},
    "parent": {"type": "string", "description": "The id of the task to move it under; omit for the top of the tree."}
  },
  "required": ["id"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args moveArgs) (any, error) {
			if err := requireText("id", args.ID); err != nil {
				return nil, err
			}

			moved, err := service.Move(ctx, spaceID, aiActor, args.ID, args.Parent)
			if err != nil {
				return nil, err
			}
			return taskFrom(moved), nil
		},
	}
}

// dependencyArgs are the arguments of add_dependency and remove_dependency.
type dependencyArgs struct {
	ID  string `json:"id"`
	Dep string `json:"dep"`
}

// dependencySchema declares the arguments of add_dependency and
// remove_dependency.
const dependencySchema = `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id of the task that depends."},
    "dep": {"type": "string", "description": "The id of the task it depends on."}
  },
  "required": ["id", "dep"],
  "additionalProperties": false
}`

// addDependencyTool returns add_dependency, which makes a task wait for
// another.
func addDependencyTool(service *task.Service, spaceID string) apogee.Tool {
	return writeTool[dependencyArgs]{
		name: addDependencyName,
		description: "Make a task depend on another, so it is not ready until that one is " +
			"closed, and answer with it as written.",
		schema: dependencySchema,
		apply: func(ctx context.Context, args dependencyArgs) (any, error) {
			if err := errors.Join(requireText("id", args.ID), requireText("dep", args.Dep)); err != nil {
				return nil, err
			}

			written, err := service.AddDependency(ctx, spaceID, aiActor, args.ID, args.Dep)
			if err != nil {
				return nil, err
			}
			return taskFrom(written), nil
		},
	}
}

// removeDependencyTool returns remove_dependency, which removes one of a
// task's dependencies.
func removeDependencyTool(service *task.Service, spaceID string) apogee.Tool {
	return writeTool[dependencyArgs]{
		name:        removeDependencyName,
		description: "Remove a task's dependency on another and answer with it as written.",
		schema:      dependencySchema,
		apply: func(ctx context.Context, args dependencyArgs) (any, error) {
			if err := errors.Join(requireText("id", args.ID), requireText("dep", args.Dep)); err != nil {
				return nil, err
			}

			written, err := service.RemoveDependency(ctx, spaceID, aiActor, args.ID, args.Dep)
			if err != nil {
				return nil, err
			}
			return taskFrom(written), nil
		},
	}
}

// closeResult is what complete_task and drop_task answer with: the closed
// task and the ids of the tasks the close made ready to work on.
type closeResult struct {
	Task      taskResult `json:"task"`
	MadeReady []string   `json:"made_ready"`
}

// idArgs are the arguments of a tool that takes nothing but a task id.
type idArgs struct {
	ID string `json:"id"`
}

// completeTaskTool returns complete_task, which closes a task as done.
func completeTaskTool(service *task.Service, spaceID string) apogee.Tool {
	return writeTool[idArgs]{
		name: completeTaskName,
		description: "Close a task as done. Answer with it as written and the ids of the " +
			"tasks this made ready to work on.",
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id of the task to complete."}
  },
  "required": ["id"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args idArgs) (any, error) {
			if err := requireText("id", args.ID); err != nil {
				return nil, err
			}

			closed, madeReady, err := service.Complete(ctx, spaceID, aiActor, args.ID)
			if err != nil {
				return nil, err
			}
			return closeResult{Task: taskFrom(closed), MadeReady: madeReady}, nil
		},
	}
}

// dropArgs are drop_task's arguments.
type dropArgs struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// dropTaskTool returns drop_task, which closes a task as abandoned.
func dropTaskTool(service *task.Service, spaceID string) apogee.Tool {
	return writeTool[dropArgs]{
		name: dropTaskName,
		description: "Close a task as dropped, work that will not be done. Answer with it as " +
			"written and the ids of the tasks this made ready to work on.",
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id of the task to drop."},
    "reason": {"type": "string", "description": "Why it is dropped; defaults to Dropped."}
  },
  "required": ["id"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args dropArgs) (any, error) {
			if err := requireText("id", args.ID); err != nil {
				return nil, err
			}

			closed, madeReady, err := service.Drop(ctx, spaceID, aiActor, args.ID, args.Reason)
			if err != nil {
				return nil, err
			}
			return closeResult{Task: taskFrom(closed), MadeReady: madeReady}, nil
		},
	}
}

// reopenArgs are reopen_task's arguments.
type reopenArgs struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// reopenTaskTool returns reopen_task, which opens a closed task again.
func reopenTaskTool(service *task.Service, spaceID string) apogee.Tool {
	return writeTool[reopenArgs]{
		name:        reopenTaskName,
		description: "Open a closed task again, logging why, and answer with it as written.",
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id of the closed task to reopen."},
    "reason": {"type": "string", "description": "Why it is reopened."}
  },
  "required": ["id", "reason"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args reopenArgs) (any, error) {
			if err := errors.Join(requireText("id", args.ID), requireText("reason", args.Reason)); err != nil {
				return nil, err
			}

			reopened, err := service.Reopen(ctx, spaceID, aiActor, args.ID, args.Reason)
			if err != nil {
				return nil, err
			}
			return taskFrom(reopened), nil
		},
	}
}

// logArgs are add_log_entry's arguments.
type logArgs struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// addLogEntryTool returns add_log_entry, which appends to a task's Log.
func addLogEntryTool(service *task.Service, spaceID string) apogee.Tool {
	return writeTool[logArgs]{
		name: addLogEntryName,
		description: "Append a dated entry to a task's Log, its record of progress, and " +
			"answer with the task as written.",
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id of the task to log on."},
    "text": {"type": "string", "description": "The entry's text."}
  },
  "required": ["id", "text"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args logArgs) (any, error) {
			if err := errors.Join(requireText("id", args.ID), requireText("text", args.Text)); err != nil {
				return nil, err
			}

			written, err := service.AddLogEntry(ctx, spaceID, aiActor, args.ID, args.Text)
			if err != nil {
				return nil, err
			}
			return taskFrom(written), nil
		},
	}
}

// requireText fails with an invalid-arguments error naming the argument name
// when its value holds nothing but whitespace.
func requireText(name string, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("invalid arguments: %s is required", name)
	}
	return nil
}

// changeOf returns the task.Change the pair given for the field name asks
// for; nil when the field was left out. It fails with an invalid-arguments
// error when the pair lacks its seen or new value.
func changeOf[T any](name string, pair *change[T]) (*task.Change[T], error) {
	if pair == nil {
		return nil, nil
	}
	if pair.Seen == nil || pair.New == nil {
		return nil, fmt.Errorf("invalid arguments: %s needs both seen and new", name)
	}
	return &task.Change[T]{Seen: *pair.Seen, New: *pair.New}, nil
}

// timeChangeOf returns the task.Change the pair of texts given for the time
// field name asks for, each text parsed by parse and "" holding no value; nil
// when the field was left out. It fails as changeOf does, and when a text
// does not parse.
func timeChangeOf[T any](
	name string,
	pair *change[string],
	parse func(string) (T, error),
) (*task.Change[*T], error) {
	texts, err := changeOf(name, pair)
	if texts == nil || err != nil {
		return nil, err
	}

	seen, err := parsedOf(name+".seen", texts.Seen, parse)
	if err != nil {
		return nil, err
	}
	next, err := parsedOf(name+".new", texts.New, parse)
	if err != nil {
		return nil, err
	}
	return &task.Change[*T]{Seen: seen, New: next}, nil
}

// parsedOf parses text, the value of the argument name, with parse; "" holds
// no value and parses as nil. It fails with an invalid-arguments error
// naming the argument when text does not parse.
func parsedOf[T any](name string, text string, parse func(string) (T, error)) (*T, error) {
	if text == "" {
		return nil, nil
	}
	value, err := parse(text)
	if err != nil {
		return nil, fmt.Errorf("invalid arguments: %s: %w", name, err)
	}
	return &value, nil
}
