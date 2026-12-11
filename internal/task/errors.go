package task

import (
	"errors"
	"fmt"
	"strings"

	"github.com/airiclenz/capcom/store"
)

// ErrNotFound reports a task id that names no task of the space, or a prefix
// that names several.
var ErrNotFound = errors.New("not found")

// ErrInvalid reports a value the operation does not accept, such as an
// invalid id or an actor whose name a Log author cannot hold.
var ErrInvalid = errors.New("invalid value")

// ErrRefused reports a change the rules of a task or of its store refuse, so
// nothing is written: such as closing a closed or standing task, a dependency
// cycle, a taken id, or a store that is closed or of a format this hub cannot
// read or write.
var ErrRefused = errors.New("refused")

// ErrUnknownSpace reports a space id the Service's Spaces cannot give.
var ErrUnknownSpace = errors.New("unknown space")

// ErrConflict reports an edit refused because a field it changes no longer
// holds the value the caller saw; a *ConflictError carries the details.
var ErrConflict = errors.New("conflict")

// ConflictError is the failure of an edit whose fields changed since the
// caller read them. It matches ErrConflict; nothing is written.
type ConflictError struct {
	// Fields name the edited fields that changed, as the Field constants do.
	Fields []string

	// Current is the task as it stands now.
	Current Task
}

// Error names the task and the fields that changed.
func (e *ConflictError) Error() string {
	return fmt.Sprintf(
		"task %s changed since it was read: %s",
		e.Current.ID,
		strings.Join(e.Fields, ", "),
	)
}

// Unwrap returns ErrConflict, so errors.Is matches it.
func (e *ConflictError) Unwrap() error {
	return ErrConflict
}

// mappedError is a failure that matches one of this package's sentinels while
// reading as its cause, whose message names what failed.
type mappedError struct {
	sentinel error
	cause    error
}

// Error renders the cause's message.
func (e *mappedError) Error() string {
	return e.cause.Error()
}

// Unwrap exposes the sentinel and the cause.
func (e *mappedError) Unwrap() []error {
	return []error{e.sentinel, e.cause}
}

// mapStoreError maps a failure of the capcom store onto this package's
// sentinels, keeping capcom's message: a name nothing or several ids answer to
// onto ErrNotFound, an invalid id or value onto ErrInvalid, and a refused
// change, a taken id, a format refusal and a closed or too new store onto
// ErrRefused. Any other failure, such as a cancelled context, comes back
// unchanged; nil stays nil.
func mapStoreError(err error) error {
	if err == nil {
		return nil
	}
	sentinel := sentinelOf(err)
	if sentinel == nil {
		return err
	}
	return &mappedError{sentinel: sentinel, cause: err}
}

// sentinelOf returns this package's sentinel for a store failure, or nil when
// there is none. A *store.RefusalError and a *store.DependentsError match
// store.ErrNotFound or store.ErrRefused, so they map with those.
func sentinelOf(err error) error {
	var ambiguous *store.AmbiguousError
	var format *store.FormatError
	switch {
	case errors.Is(err, store.ErrNotFound), errors.As(err, &ambiguous):
		return ErrNotFound
	case errors.Is(err, store.ErrInvalidID), errors.Is(err, store.ErrInvalidValue):
		return ErrInvalid
	case errors.Is(err, store.ErrRefused), errors.Is(err, store.ErrExists),
		errors.As(err, &format), errors.Is(err, store.ErrFormatTooNew),
		errors.Is(err, store.ErrClosed):
		return ErrRefused
	}
	return nil
}
