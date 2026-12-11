package task

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/airiclenz/capcom/store"
)

// The reasons Complete records, and Drop records when given no reason of its
// own.
const (
	completedReason = "Completed"
	droppedReason   = "Dropped"
)

// Complete closes the task id names in the space spaceID with the first
// status of the done category and the reason "Completed", on behalf of actor,
// and returns the task as written with the ids of the tasks the close made
// ready to work on, in tree order and never nil. capcom records no author for
// a close, so no Log entry names actor.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor, with ErrNotFound when nothing, or more than one task,
// answers to id, and with ErrRefused for a closed or a standing task, such as
// the inbox; nothing is written then.
func (s *Service) Complete(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
) (Task, []string, error) {
	return s.closeTask(ctx, spaceID, actor, id, completedReason, store.CategoryDone)
}

// Drop closes the task id names in the space spaceID with the first status of
// the dropped category and reason, on behalf of actor, and returns the task as
// written with the ids of the tasks the close made ready to work on, in tree
// order and never nil. A reason holding nothing but whitespace records
// "Dropped". capcom records no author for a close, so no Log entry names
// actor.
//
// It fails as Complete does, and with ErrRefused when the space declares no
// dropped status.
func (s *Service) Drop(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	reason string,
) (Task, []string, error) {
	if strings.TrimSpace(reason) == "" {
		reason = droppedReason
	}
	return s.closeTask(ctx, spaceID, actor, id, reason, store.CategoryDropped)
}

// Reopen moves the closed task id names in the space spaceID to the first
// status of the todo category, clears its closed time and reason, logs
// "reopened: <reason>" authored by actor, and returns the task as written.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor or a blank reason, with ErrNotFound when nothing, or more than
// one task, answers to id, and with ErrRefused for a task that is not closed;
// nothing is written then.
func (s *Service) Reopen(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	reason string,
) (Task, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}

	reopened, err := data.Reopen(ctx, id, reason, store.ReopenOptions{Author: actor.Author()})
	if err != nil {
		return Task{}, mapStoreError(err)
	}
	written, err := readTask(ctx, data, reopened.ID)
	s.publish(spaceID, actor, Event{ID: reopened.ID, Kind: EventReopened, ETag: written.ETag})
	return written, err
}

// AddLogEntry appends text to the Log of the task id names in the space
// spaceID, dated today in the local time zone and authored by actor, and
// returns the task as written; a text of several lines becomes one entry.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor or a blank text, and with ErrNotFound when nothing, or more
// than one task, answers to id; nothing is written then.
func (s *Service) AddLogEntry(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	text string,
) (Task, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}

	logged, err := data.AppendLog(ctx, id, text, store.LogOptions{Author: actor.Author()})
	if err != nil {
		return Task{}, mapStoreError(err)
	}
	written, err := readTask(ctx, data, logged.ID)
	s.publish(spaceID, actor, Event{ID: logged.ID, Kind: EventLogged, ETag: written.ETag})
	return written, err
}

// closeTask closes the task id names in the space spaceID with the first
// status of category and reason, and returns the task as written with the ids
// the close made ready; Complete and Drop document its failures.
func (s *Service) closeTask(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	reason string,
	category store.Category,
) (Task, []string, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, nil, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, nil, err
	}
	status, err := firstStatusOf(ctx, data, category)
	if err != nil {
		return Task{}, nil, err
	}

	closed, err := data.CloseIssue(ctx, id, reason, store.CloseOptions{Status: status})
	if err != nil {
		return Task{}, nil, mapStoreError(err)
	}
	written, err := readTask(ctx, data, closed.ID)
	s.publish(spaceID, actor, Event{
		ID:         closed.ID,
		Kind:       EventClosed,
		ETag:       written.ETag,
		NewlyReady: closed.NewlyReady,
	})
	if err != nil {
		return Task{}, nil, err
	}
	return written, closed.NewlyReady, nil
}

// firstStatusOf returns the first status the store's config declares in
// category, or an error matching ErrRefused when it declares none.
func firstStatusOf(
	ctx context.Context,
	data *store.Store,
	category store.Category,
) (string, error) {
	config, err := data.Config(ctx)
	if err != nil {
		return "", mapStoreError(err)
	}
	index := slices.IndexFunc(config.Statuses, func(declared store.Status) bool {
		return declared.Category == category
	})
	if index < 0 {
		return "", fmt.Errorf("%w: the space declares no %s status", ErrRefused, category)
	}
	return config.Statuses[index].Name, nil
}

// readTask returns the task id names in data, as Get reads it.
func readTask(ctx context.Context, data *store.Store, id string) (Task, error) {
	issue, err := data.Issue(ctx, id)
	if err != nil {
		return Task{}, mapStoreError(err)
	}
	return taskFrom(issue), nil
}
