package task

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
)

// NewTask describes the task Create makes.
type NewTask struct {
	// Parent names the task to create it below, as Get resolves an id; ""
	// places it under the inbox.
	Parent string

	// Title is the task's title; it must hold more than whitespace and is
	// stored trimmed.
	Title string

	// Notes is the task's markdown body; "" leaves it empty.
	Notes string

	// Priority runs from 0, the most urgent, to 4; nil takes 2.
	Priority *int

	// Labels are the task's labels, kept once each.
	Labels []string
}

// Create makes the task spec describes in the space spaceID on behalf of
// actor and returns it as written. Its id is generated from the title: the
// first three usable words, with a numeric suffix when that id is taken. It
// writes no Log entry. It fails with ErrUnknownSpace for an unknown space,
// with ErrInvalid for an invalid actor, a blank title or a value the store
// does not accept, with ErrNotFound for a parent that names no task or
// several, and with ErrRefused when the store refuses the write; nothing is
// written then.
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
