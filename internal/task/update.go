package task

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/timefield"
)

// The names a ConflictError gives the fields of an Edit.
const (
	FieldTitle    = "title"
	FieldNotes    = "notes"
	FieldStatus   = "status"
	FieldPriority = "priority"
	FieldLabels   = "labels"
	FieldDue      = "due"
	FieldStart    = "start"
	FieldRecur    = "recur"
)

// maxUpdateAttempts is how often Update writes before a store conflict on
// every attempt is reported as a ConflictError.
const maxUpdateAttempts = 5

// Change is the edit of one field: the value the caller saw and the value to
// set.
type Change[T any] struct {
	// Seen is the value the caller read; the edit applies only while the
	// field still holds it.
	Seen T

	// New is the value to set.
	New T
}

// Edit names the fields Update changes; a nil field is left as it is.
type Edit struct {
	// Title changes the title; New must hold more than whitespace and is
	// stored trimmed.
	Title *Change[string]

	// Notes changes the notes, compared and written as Task.Notes holds
	// them; the Log section is kept byte for byte. New must hold no Log
	// heading outside a fenced code block.
	Notes *Change[string]

	// Status changes the status to one outside the done and dropped
	// categories; Complete, Drop and Reopen own those moves.
	Status *Change[string]

	// Priority changes the priority, from 0 to 4.
	Priority *Change[int]

	// Labels changes the labels, compared as sets.
	Labels *Change[[]string]

	// Due changes the due value, compared with timefield.Moment's Equal; nil,
	// or the zero Moment, holds no value, so a New holding none unsets it. A
	// value Task.InvalidExt lists reads as none and is unset by such a New.
	Due *Change[*timefield.Moment]

	// Start changes the start value as Due changes the due value.
	Start *Change[*timefield.Moment]

	// Recur changes the recurrence rule, compared with timefield.Rule's
	// Equal; a New holding none unsets it, an invalid stored value included.
	Recur *Change[*timefield.Rule]
}

// extEdit is the edit of one time field in the ext map: the field's name, its
// key, the text to set, "" to unset it, and whether the field already holds
// that value.
type extEdit struct {
	field  string
	key    string
	text   string
	isHeld bool
}

// Update applies edit to the task id names in the space spaceID on behalf of
// actor and returns the task as written. Each edited field must still hold
// its Seen value; edits to other fields made since are kept. A field whose New
// value it already holds is not written, and an edit that changes nothing
// returns the task as it is. It writes no Log entry.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor, an edit naming no field, a blank title, notes holding a Log
// heading, a done, dropped or undeclared status or a value the store does not
// accept, with ErrNotFound when nothing, or more than one task, answers to
// id, with ErrRefused when the store refuses the write, a time field
// included when the store's format admits no ext map, and with a
// *ConflictError naming the edited fields that no longer hold their Seen
// value, or every edited field when the task kept changing under all
// maxUpdateAttempts writes. Nothing is written then.
func (s *Service) Update(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	edit Edit,
) (Task, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, err
	}
	if err := edit.Validate(); err != nil {
		return Task{}, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}
	if edit.Status != nil {
		if err := checkOpenStatus(ctx, data, edit.Status.New); err != nil {
			return Task{}, err
		}
	}

	for range maxUpdateAttempts {
		updated, err := s.updateOnce(ctx, data, spaceID, actor, id, edit)
		if !errors.Is(err, store.ErrConflict) {
			return updated, err
		}
	}
	return Task{}, conflictOnEveryAttempt(ctx, data, id, edit)
}

// Validate fails with ErrInvalid when the edit names no field, sets a blank
// title or sets notes holding a Log section; Update checks it before reading
// the task.
func (e Edit) Validate() error {
	if len(e.fields()) == 0 {
		return fmt.Errorf("%w: the edit changes no field", ErrInvalid)
	}
	if e.Title != nil && strings.TrimSpace(e.Title.New) == "" {
		return fmt.Errorf("%w: a task needs a title", ErrInvalid)
	}
	if e.Notes != nil {
		return validateNotes(e.Notes.New)
	}
	return nil
}

// fields returns the names of the fields the edit changes, in Edit's order.
func (e Edit) fields() []string {
	candidates := []struct {
		name     string
		isEdited bool
	}{
		{FieldTitle, e.Title != nil},
		{FieldNotes, e.Notes != nil},
		{FieldStatus, e.Status != nil},
		{FieldPriority, e.Priority != nil},
		{FieldLabels, e.Labels != nil},
		{FieldDue, e.Due != nil},
		{FieldStart, e.Start != nil},
		{FieldRecur, e.Recur != nil},
	}
	var names []string
	for _, candidate := range candidates {
		if candidate.isEdited {
			names = append(names, candidate.name)
		}
	}
	return names
}

// StaleFields returns the names of the edited fields whose value in current
// is no longer the one the caller saw, as the Field constants name them and in
// Edit's order; nil when every edited field still holds its Seen value.
func (e Edit) StaleFields(current Task) []string {
	var names []string
	if e.Title != nil && e.Title.Seen != current.Title {
		names = append(names, FieldTitle)
	}
	if e.Notes != nil && trimBlankLines(e.Notes.Seen) != current.Notes {
		names = append(names, FieldNotes)
	}
	if e.Status != nil && e.Status.Seen != current.Status {
		names = append(names, FieldStatus)
	}
	if e.Priority != nil && e.Priority.Seen != current.Priority {
		names = append(names, FieldPriority)
	}
	if e.Labels != nil && !isSameLabelSet(e.Labels.Seen, current.Labels) {
		names = append(names, FieldLabels)
	}
	if e.Due != nil && !equalExt(e.Due.Seen, current.Due) {
		names = append(names, FieldDue)
	}
	if e.Start != nil && !equalExt(e.Start.Seen, current.Start) {
		names = append(names, FieldStart)
	}
	if e.Recur != nil && !equalExt(e.Recur.Seen, current.Recur) {
		names = append(names, FieldRecur)
	}
	return names
}

// issueUpdate returns the store update that brings current, whose Issue body
// is body, to the edit's New values, and the names of the fields it changes,
// in Edit's order; nil when it changes nothing. A field already holding its
// New value is left out.
func (e Edit) issueUpdate(current Task, body string) (store.IssueUpdate, []string) {
	var change store.IssueUpdate
	var changed []string
	if e.Title != nil && strings.TrimSpace(e.Title.New) != current.Title {
		title := strings.TrimSpace(e.Title.New)
		change.Title, changed = &title, append(changed, FieldTitle)
	}
	if e.Notes != nil && trimBlankLines(e.Notes.New) != current.Notes {
		change.Replacements, change.Appends = notesEdit(body, trimBlankLines(e.Notes.New))
		changed = append(changed, FieldNotes)
	}
	if e.Status != nil && e.Status.New != current.Status {
		status := e.Status.New
		change.Status, changed = &status, append(changed, FieldStatus)
	}
	if e.Priority != nil && e.Priority.New != current.Priority {
		priority := e.Priority.New
		change.Priority, changed = &priority, append(changed, FieldPriority)
	}
	if e.Labels != nil {
		change.AddLabels = missingFrom(current.Labels, e.Labels.New)
		change.RemoveLabels = missingFrom(e.Labels.New, current.Labels)
		if len(change.AddLabels) > 0 || len(change.RemoveLabels) > 0 {
			changed = append(changed, FieldLabels)
		}
	}
	for _, edit := range e.extEdits(current) {
		isInvalid := slices.Contains(current.InvalidExt, edit.key)
		switch {
		case edit.isHeld && !isInvalid:
			continue
		case edit.text == "":
			change.UnsetExt = append(change.UnsetExt, edit.key)
		default:
			if change.SetExt == nil {
				change.SetExt = make(map[string]string)
			}
			change.SetExt[edit.key] = edit.text
		}
		changed = append(changed, edit.field)
	}
	return change, changed
}

// extEdits returns the edits of the time fields the edit changes, in Edit's
// order, each marked held when current already holds its New value.
func (e Edit) extEdits(current Task) []extEdit {
	var edits []extEdit
	if e.Due != nil {
		edits = append(edits, extEdit{
			field:  FieldDue,
			key:    extDue,
			text:   extText(e.Due.New),
			isHeld: equalExt(e.Due.New, current.Due),
		})
	}
	if e.Start != nil {
		edits = append(edits, extEdit{
			field:  FieldStart,
			key:    extStart,
			text:   extText(e.Start.New),
			isHeld: equalExt(e.Start.New, current.Start),
		})
	}
	if e.Recur != nil {
		edits = append(edits, extEdit{
			field:  FieldRecur,
			key:    extRecur,
			text:   extText(e.Recur.New),
			isHeld: equalExt(e.Recur.New, current.Recur),
		})
	}
	return edits
}

// updateOnce reads the task id names in data, the store of the space spaceID,
// refuses the edit with a *ConflictError when an edited field no longer holds
// its Seen value, and otherwise writes the changes in one write checked
// against the etag it read and publishes an EventUpdated naming them on behalf
// of actor. A write that loses to another one in between fails matching
// store.ErrConflict and publishes nothing.
func (s *Service) updateOnce(
	ctx context.Context,
	data *store.Store,
	spaceID string,
	actor Actor,
	id string,
	edit Edit,
) (Task, error) {
	issue, err := data.Issue(ctx, id)
	if err != nil {
		return Task{}, mapStoreError(err)
	}
	current := taskFrom(issue)
	if stale := edit.StaleFields(current); len(stale) > 0 {
		return Task{}, &ConflictError{Fields: stale, Current: current}
	}

	change, changed := edit.issueUpdate(current, issue.Body)
	if len(changed) == 0 {
		return current, nil
	}
	change.IfMatch = issue.ETag
	if _, err := data.Update(ctx, issue.ID, change); err != nil {
		return Task{}, mapStoreError(err)
	}

	written, err := readTask(ctx, data, issue.ID)
	s.publish(spaceID, actor, Event{
		ID:     issue.ID,
		Kind:   EventUpdated,
		ETag:   written.ETag,
		Fields: changed,
	})
	return written, err
}

// conflictOnEveryAttempt returns the failure of an edit whose every write
// lost to another: a *ConflictError naming every edited field with the task
// as it stands now, or the failure to read it.
func conflictOnEveryAttempt(
	ctx context.Context,
	data *store.Store,
	id string,
	edit Edit,
) error {
	issue, err := data.Issue(ctx, id)
	if err != nil {
		return mapStoreError(err)
	}
	return &ConflictError{Fields: edit.fields(), Current: taskFrom(issue)}
}

// checkOpenStatus fails with ErrInvalid when status is not declared in the
// store's config or lies in the done or dropped category.
func checkOpenStatus(ctx context.Context, data *store.Store, status string) error {
	config, err := data.Config(ctx)
	if err != nil {
		return mapStoreError(err)
	}
	index := slices.IndexFunc(config.Statuses, func(declared store.Status) bool {
		return declared.Name == status
	})
	if index < 0 {
		return fmt.Errorf("%w: undeclared status %q", ErrInvalid, status)
	}
	category := config.Statuses[index].Category
	if category == store.CategoryDone || category == store.CategoryDropped {
		return fmt.Errorf(
			"%w: status %q closes a task; complete or drop it instead",
			ErrInvalid,
			status,
		)
	}
	return nil
}

// notesEdit returns the body edit that sets the notes of an Issue body to
// notes and keeps its Log section byte for byte: an append to a blank body,
// or else one replacement of the whole body.
func notesEdit(body string, notes string) ([]store.Replacement, []string) {
	if strings.TrimSpace(body) == "" {
		return nil, []string{notes}
	}
	_, log := splitLog(body)
	return []store.Replacement{{Old: body, New: bodyOf(notes, log)}}, nil
}

// bodyOf returns the Issue body holding notes and then the Log section log,
// shaped as capcom appends a block: the blank line a body opens with after
// its frontmatter, the notes with a final newline, a blank line, the log.
func bodyOf(notes string, log string) string {
	body := ""
	if notes != "" {
		body = "\n" + notes + "\n"
	}
	if log == "" {
		return body
	}
	return appendBlock(body, log)
}

// appendBlock appends block to body after a blank line, as capcom's
// edit.AppendBlock does; a blank body becomes a blank line and the block.
func appendBlock(body string, block string) string {
	if strings.TrimSpace(body) == "" {
		return "\n" + block
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if !strings.HasSuffix(body, "\n\n") {
		body += "\n"
	}
	return body + block
}

// isSameLabelSet reports whether first and second hold the same labels,
// regardless of order and repetition.
func isSameLabelSet(first []string, second []string) bool {
	return len(missingFrom(first, second)) == 0 && len(missingFrom(second, first)) == 0
}

// missingFrom returns the labels of wanted that labels lacks, each once, in
// wanted's order.
func missingFrom(labels []string, wanted []string) []string {
	var missing []string
	for _, label := range wanted {
		if !slices.Contains(labels, label) && !slices.Contains(missing, label) {
			missing = append(missing, label)
		}
	}
	return missing
}
