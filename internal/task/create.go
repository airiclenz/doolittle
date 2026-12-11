package task

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/timefield"
)

// NewTask describes the task Create makes.
type NewTask struct {
	// Parent names the task to create it below, as Get resolves an id; ""
	// places it under the inbox.
	Parent string

	// Title is the task's title; it must hold more than whitespace and is
	// stored trimmed.
	Title string

	// Notes is the task's markdown body; "" leaves it empty. It must not hold
	// a "## Log" line outside a fenced code block, which would open the Log.
	Notes string

	// Priority runs from 0, the most urgent, to 4; nil takes 2.
	Priority *int

	// Labels are the task's labels, kept once each.
	Labels []string

	// Due is when the task is due; nil, or the zero Moment, sets none.
	Due *timefield.Moment

	// Start is when work on the task can start; nil, or the zero Moment, sets
	// none.
	Start *timefield.Moment

	// Recur is the task's recurrence rule; nil, or the zero Rule, sets none.
	Recur *timefield.Rule
}

// Create makes the task spec describes in the space spaceID on behalf of
// actor and returns it as written. Its id is generated from the title: the
// first three usable words, with a numeric suffix when that id is taken. It
// writes no Log entry. It fails with ErrUnknownSpace for an unknown space,
// with ErrInvalid for an invalid actor, a blank title, notes holding a
// "## Log" line outside a fenced code block or a value the store does not
// accept, with ErrNotFound for a parent that names no task or several, and
// with ErrRefused when the store refuses the write; nothing is written then.
func (s *Service) Create(
	ctx context.Context,
	spaceID string,
	actor Actor,
	spec NewTask,
) (Task, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, err
	}
	title := strings.TrimSpace(spec.Title)
	if title == "" {
		return Task{}, fmt.Errorf("%w: a task needs a title", ErrInvalid)
	}
	if err := validateNotes(spec.Notes); err != nil {
		return Task{}, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}

	parent := spec.Parent
	if parent == "" {
		parent = space.InboxID
	}
	id, err := createWithFreeID(ctx, data, store.NewIssue{
		Parent:   parent,
		Title:    title,
		Priority: spec.Priority,
		Labels:   slices.Clone(spec.Labels),
		Body:     spec.Notes,
		Ext:      spec.ext(),
	})
	if err != nil {
		return Task{}, err
	}

	issue, err := data.Issue(ctx, id)
	if err != nil {
		return Task{}, mapStoreError(err)
	}
	return taskFrom(issue), nil
}

// ext returns the ext map holding the time fields nt sets; nil when it sets
// none.
func (nt NewTask) ext() map[string]string {
	values := map[string]string{
		extDue:   extText(nt.Due),
		extStart: extText(nt.Start),
		extRecur: extText(nt.Recur),
	}
	var ext map[string]string
	for key, text := range values {
		if text == "" {
			continue
		}
		if ext == nil {
			ext = make(map[string]string, len(values))
		}
		ext[key] = text
	}
	return ext
}

// createWithFreeID writes issue under the first id candidate generated from
// its title that no Issue, closed Issue or alias claims, and returns that id.
// A candidate the store reports as taken when written, because another write
// claimed it in between, gives way to the next.
func createWithFreeID(
	ctx context.Context,
	data *store.Store,
	issue store.NewIssue,
) (string, error) {
	base := generateID(issue.Title)
	for attempt := 0; ; attempt++ {
		issue.ID = idCandidate(base, attempt)
		isTaken, err := data.IDTaken(ctx, issue.ID)
		if err != nil {
			return "", mapStoreError(err)
		}
		if isTaken {
			continue
		}

		result, err := data.Create(ctx, issue)
		if errors.Is(err, store.ErrExists) {
			continue
		}
		if err != nil {
			return "", mapStoreError(err)
		}
		return result.ID, nil
	}
}
