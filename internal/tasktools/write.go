package tasktools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/space"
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

// proposedNote closes every write tool's description: it tells the model that
// the tool proposes the change rather than making it.
const proposedNote = " The change is only proposed: it applies once the user accepts it. " +
	"The answer gives its number in the proposal."

// refMarker opens every ref, the name "@new-<n>" a proposal gives the task its
// n-th create makes. No task id starts with it.
const refMarker = "@"

// WriteTools returns the tools that propose changes to the tasks of the space
// spaceID: create_task, update_task, move_task, add_dependency,
// remove_dependency, complete_task, drop_task, reopen_task and add_log_entry,
// in that order. Each records its change into draft, after reading through
// service the tasks the call names, and writes nothing; the change applies
// only once the user accepts the proposal. So every tool is read-only and
// apogee asks no Approver before a call runs. A task id a call names may be
// the ref of a create recorded before it, except for complete_task,
// drop_task and reopen_task. No tool removes a task.
func WriteTools(service *task.Service, spaceID string, draft *proposal.Draft) []apogee.Tool {
	p := proposer{service: service, spaceID: spaceID, draft: draft}
	return []apogee.Tool{
		createTaskTool(p),
		updateTaskTool(p),
		moveTaskTool(p),
		addDependencyTool(p),
		removeDependencyTool(p),
		completeTaskTool(p),
		dropTaskTool(p),
		reopenTaskTool(p),
		addLogEntryTool(p),
	}
}

// writeTool is one write tool: what the model reads about it, and apply,
// which records the change a call whose arguments decoded into A proposes and
// returns the value the tool answers with as JSON.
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

// ReadOnly reports true: a write tool only records a proposed change and
// writes nothing, so a call needs no approval; the user decides when
// accepting the proposal.
func (writeTool[A]) ReadOnly() bool {
	return true
}

// Execute decodes the call's arguments, records the change they propose and
// answers with what apply returned as JSON. A call whose ctx has already ended
// records nothing and returns ctx's error.
func (tool writeTool[A]) Execute(ctx context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return apogee.ToolResult{}, err
	}
	var args A
	if err := decodeArgs(call.Arguments, &args); err != nil {
		return errorResult(ctx, call.ID, err)
	}

	answer, err := tool.apply(ctx, args)
	if err != nil {
		return errorResult(ctx, call.ID, err)
	}
	return jsonResult(call.ID, answer)
}

// proposedResult is what a write tool answers with: the number of the change
// it recorded and, for create_task, the ref of the task it proposes.
type proposedResult struct {
	Proposed int    `json:"proposed"`
	Ref      string `json:"ref,omitempty"`
}

// proposer is what every write tool holds: the Service it reads the tasks a
// call names through, the space it is bound to and the draft it records into.
type proposer struct {
	service *task.Service
	spaceID string
	draft   *proposal.Draft
}

// taskID returns the id to record for id: "" and a ref as they are, a ref left
// for the draft to check, and any other id as the full id of the task it names,
// read through the Service. It fails with the Service's error for an id that
// names no task or several.
func (p proposer) taskID(ctx context.Context, id string) (string, error) {
	if id == "" || isRef(id) {
		return id, nil
	}
	current, err := p.service.Get(ctx, p.spaceID, id)
	if err != nil {
		return "", err
	}
	return current.ID, nil
}

// parentAsSeen returns the id to record for id and the parent the task it
// names sits under: for a ref, the parent its create places it under, the inbox
// when that create gives none; for any other id, the parent of the task as read
// through the Service. It fails with the Service's error for an id that names
// no task or several.
func (p proposer) parentAsSeen(ctx context.Context, id string) (string, string, error) {
	if !isRef(id) {
		current, err := p.service.Get(ctx, p.spaceID, id)
		if err != nil {
			return "", "", err
		}
		return current.ID, current.ParentID, nil
	}

	created, isIssued := p.createOf(id)
	switch {
	case !isIssued:
		// No create made the ref, so the draft refuses the change it is recorded in.
		return id, "", nil
	case created.Create.Parent == "":
		return id, space.InboxID, nil
	}
	return id, created.Create.Parent, nil
}

// statusAsSeen returns the full id of the task id names and its status, as read
// through the Service. It fails with the Service's error for an id that names
// no task or several, and matching task.ErrInvalid for a ref: a task the
// proposal creates has no status the AI read.
func (p proposer) statusAsSeen(ctx context.Context, id string) (string, string, error) {
	if isRef(id) {
		return "", "", fmt.Errorf(
			"%w: %s is a task this proposal creates; it cannot be completed, dropped or reopened",
			task.ErrInvalid,
			id,
		)
	}
	current, err := p.service.Get(ctx, p.spaceID, id)
	if err != nil {
		return "", "", err
	}
	return current.ID, current.Status, nil
}

// createOf returns the create change of the draft that made ref and true, or
// false when none did.
func (p proposer) createOf(ref string) (proposal.Change, bool) {
	creates := 0
	for _, change := range p.draft.Changes() {
		if change.Op != proposal.OpCreate {
			continue
		}
		creates++
		if ref == refMarker+"new-"+strconv.Itoa(creates) {
			return change, true
		}
	}
	return proposal.Change{}, false
}

// isRef reports whether id is a ref rather than a task id.
func isRef(id string) bool {
	return strings.HasPrefix(id, refMarker)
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

// newTask returns the task.NewTask the arguments describe, its Parent as
// given. It fails with an invalid-arguments error naming every time field
// whose text does not parse, and as task.Edit.Validate does for a blank title
// or notes a task cannot hold.
func (args createArgs) newTask() (task.NewTask, error) {
	due, dueErr := parsedOf("due", args.Due, timefield.ParseMoment)
	start, startErr := parsedOf("start", args.Start, timefield.ParseMoment)
	recur, recurErr := parsedOf("recur", args.Recur, timefield.ParseRule)
	if err := errors.Join(dueErr, startErr, recurErr); err != nil {
		return task.NewTask{}, err
	}
	// Checked as an edit setting the same title and notes, so a create the
	// Service would refuse fails now rather than once the user accepts it.
	content := task.Edit{
		Title: &task.Change[string]{New: args.Title},
		Notes: &task.Change[string]{New: args.Notes},
	}
	if err := content.Validate(); err != nil {
		return task.NewTask{}, err
	}

	return task.NewTask{
		Parent:   args.Parent,
		Title:    args.Title,
		Notes:    args.Notes,
		Priority: args.Priority,
		Labels:   args.Labels,
		Due:      due,
		Start:    start,
		Recur:    recur,
	}, nil
}

// createTaskTool returns create_task, which proposes creating a task.
func createTaskTool(p proposer) apogee.Tool {
	return writeTool[createArgs]{
		name: createTaskName,
		description: "Propose creating a task. Without a parent it goes into the inbox. " +
			"The answer also gives the task's ref, such as @new-1: later calls may name the " +
			"task by it, as an id or a parent." + proposedNote,
		schema: `{
  "type": "object",
  "properties": {
    "title": {"type": "string", "description": "The task's title."},
    "parent": {"type": "string", "description": "The id or ref of the task to create it below; omit for the inbox."},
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
			spec, err := args.newTask()
			if err != nil {
				return nil, err
			}
			if spec.Parent, err = p.taskID(ctx, args.Parent); err != nil {
				return nil, err
			}

			ref, err := p.draft.Create(spec)
			if err != nil {
				return nil, err
			}
			created, _ := p.createOf(ref)
			return proposedResult{Proposed: created.Number, Ref: ref}, nil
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

// updateTaskTool returns update_task, which proposes changing a task's
// fields, each only while it still holds the value the model read (decision
// D23).
func updateTaskTool(p proposer) apogee.Tool {
	pair := func(valueSchema string, meaning string) string {
		return `{"type": "object", "description": "` + meaning + `", "properties": ` +
			`{"seen": ` + valueSchema + `, "new": ` + valueSchema + `}, ` +
			`"required": ["seen", "new"], "additionalProperties": false}`
	}
	timeMeaning := ` As written by get_task; \"\" for none.`
	return writeTool[updateArgs]{
		name: updateTaskName,
		description: "Propose changing fields of a task. Give each field to change as seen, " +
			"the value you read with get_task, and new, the value to set; fields left out " +
			"stay as they are. When a field no longer holds its seen value nothing is " +
			"proposed: read the task again and retry. The status cannot close or reopen a " +
			"task; complete_task, drop_task and reopen_task do that." + proposedNote,
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id or ref of the task to change."},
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

			// A ref names a task the proposal creates, which holds no value the
			// AI read; every other task must still hold the seen values.
			id := args.ID
			if !isRef(id) {
				current, err := p.service.Get(ctx, p.spaceID, id)
				if err != nil {
					return nil, err
				}
				if stale := edit.StaleFields(current); len(stale) > 0 {
					return nil, &task.ConflictError{Fields: stale, Current: current}
				}
				id = current.ID
			}

			number, err := p.draft.Update(id, edit)
			if err != nil {
				return nil, err
			}
			return proposedResult{Proposed: number}, nil
		},
	}
}

// moveArgs are move_task's arguments.
type moveArgs struct {
	ID     string `json:"id"`
	Parent string `json:"parent"`
}

// moveTaskTool returns move_task, which proposes moving a task in the tree.
func moveTaskTool(p proposer) apogee.Tool {
	return writeTool[moveArgs]{
		name: moveTaskName,
		description: "Propose moving a task, with the tasks below it, under another task, or " +
			"to the top of the tree without a parent. Its id stays." + proposedNote,
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id or ref of the task to move."},
    "parent": {"type": "string", "description": "The id or ref of the task to move it under; omit for the top of the tree."}
  },
  "required": ["id"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args moveArgs) (any, error) {
			if err := requireText("id", args.ID); err != nil {
				return nil, err
			}
			id, seenParent, err := p.parentAsSeen(ctx, args.ID)
			if err != nil {
				return nil, err
			}
			parent, err := p.taskID(ctx, args.Parent)
			if err != nil {
				return nil, err
			}

			number, err := p.draft.Move(id, seenParent, parent)
			if err != nil {
				return nil, err
			}
			return proposedResult{Proposed: number}, nil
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
    "id": {"type": "string", "description": "The id or ref of the task that depends."},
    "dep": {"type": "string", "description": "The id or ref of the task it depends on."}
  },
  "required": ["id", "dep"],
  "additionalProperties": false
}`

// dependencyIDs returns the ids to record for the task and the dependency
// args name, as taskID returns them. It fails with an invalid-arguments error
// when either is blank, and as taskID does.
func (p proposer) dependencyIDs(ctx context.Context, args dependencyArgs) (string, string, error) {
	if err := errors.Join(requireText("id", args.ID), requireText("dep", args.Dep)); err != nil {
		return "", "", err
	}
	id, err := p.taskID(ctx, args.ID)
	if err != nil {
		return "", "", err
	}
	dep, err := p.taskID(ctx, args.Dep)
	if err != nil {
		return "", "", err
	}
	return id, dep, nil
}

// addDependencyTool returns add_dependency, which proposes making a task wait
// for another.
func addDependencyTool(p proposer) apogee.Tool {
	return writeTool[dependencyArgs]{
		name: addDependencyName,
		description: "Propose making a task depend on another, so it is not ready until that " +
			"one is closed." + proposedNote,
		schema: dependencySchema,
		apply: func(ctx context.Context, args dependencyArgs) (any, error) {
			id, dep, err := p.dependencyIDs(ctx, args)
			if err != nil {
				return nil, err
			}

			number, err := p.draft.AddDependency(id, dep)
			if err != nil {
				return nil, err
			}
			return proposedResult{Proposed: number}, nil
		},
	}
}

// removeDependencyTool returns remove_dependency, which proposes removing one
// of a task's dependencies.
func removeDependencyTool(p proposer) apogee.Tool {
	return writeTool[dependencyArgs]{
		name:        removeDependencyName,
		description: "Propose removing a task's dependency on another." + proposedNote,
		schema:      dependencySchema,
		apply: func(ctx context.Context, args dependencyArgs) (any, error) {
			id, dep, err := p.dependencyIDs(ctx, args)
			if err != nil {
				return nil, err
			}

			number, err := p.draft.RemoveDependency(id, dep)
			if err != nil {
				return nil, err
			}
			return proposedResult{Proposed: number}, nil
		},
	}
}

// idArgs are the arguments of a tool that takes nothing but a task id.
type idArgs struct {
	ID string `json:"id"`
}

// completeTaskTool returns complete_task, which proposes closing a task as
// done.
func completeTaskTool(p proposer) apogee.Tool {
	return writeTool[idArgs]{
		name:        completeTaskName,
		description: "Propose closing a task as done." + proposedNote,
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
			id, seenStatus, err := p.statusAsSeen(ctx, args.ID)
			if err != nil {
				return nil, err
			}

			number, err := p.draft.Complete(id, seenStatus)
			if err != nil {
				return nil, err
			}
			return proposedResult{Proposed: number}, nil
		},
	}
}

// dropArgs are drop_task's arguments.
type dropArgs struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// dropTaskTool returns drop_task, which proposes closing a task as abandoned.
func dropTaskTool(p proposer) apogee.Tool {
	return writeTool[dropArgs]{
		name: dropTaskName,
		description: "Propose closing a task as dropped, work that will not be done." +
			proposedNote,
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
			id, seenStatus, err := p.statusAsSeen(ctx, args.ID)
			if err != nil {
				return nil, err
			}

			number, err := p.draft.Drop(id, seenStatus, args.Reason)
			if err != nil {
				return nil, err
			}
			return proposedResult{Proposed: number}, nil
		},
	}
}

// reopenArgs are reopen_task's arguments.
type reopenArgs struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// reopenTaskTool returns reopen_task, which proposes opening a closed task
// again.
func reopenTaskTool(p proposer) apogee.Tool {
	return writeTool[reopenArgs]{
		name:        reopenTaskName,
		description: "Propose opening a closed task again, logging why." + proposedNote,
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
			id, seenStatus, err := p.statusAsSeen(ctx, args.ID)
			if err != nil {
				return nil, err
			}

			number, err := p.draft.Reopen(id, seenStatus, args.Reason)
			if err != nil {
				return nil, err
			}
			return proposedResult{Proposed: number}, nil
		},
	}
}

// logArgs are add_log_entry's arguments.
type logArgs struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// addLogEntryTool returns add_log_entry, which proposes appending to a task's
// Log.
func addLogEntryTool(p proposer) apogee.Tool {
	return writeTool[logArgs]{
		name: addLogEntryName,
		description: "Propose appending a dated entry to a task's Log, its record of " +
			"progress." + proposedNote,
		schema: `{
  "type": "object",
  "properties": {
    "id": {"type": "string", "description": "The id or ref of the task to log on."},
    "text": {"type": "string", "description": "The entry's text."}
  },
  "required": ["id", "text"],
  "additionalProperties": false
}`,
		apply: func(ctx context.Context, args logArgs) (any, error) {
			if err := errors.Join(requireText("id", args.ID), requireText("text", args.Text)); err != nil {
				return nil, err
			}
			id, err := p.taskID(ctx, args.ID)
			if err != nil {
				return nil, err
			}

			number, err := p.draft.Log(id, args.Text)
			if err != nil {
				return nil, err
			}
			return proposedResult{Proposed: number}, nil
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
