package space

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// ErrUnknownSpace reports a space id the Set does not hold.
var ErrUnknownSpace = errors.New("unknown space")

// openSpace opens one space for OpenAll; tests replace it to observe the
// spaces OpenAll opened.
var openSpace = Open

// Config names one space to open: its id and the absolute path of its data
// repository.
type Config struct {
	// ID is the space's id, unique within one OpenAll call.
	ID string

	// Path is the absolute path of the space's data repository.
	Path string
}

// Set holds the open spaces the hub serves, in the order they were configured.
// Close releases them all.
type Set struct {
	spaces []*Space
}

// OpenAll opens or creates every configured space, in order, as Open does. When
// a space cannot be opened it closes the spaces it already opened and returns a
// nil Set with the failing space's error, which names its id. Two configs with
// the same id fail before any space is opened.
func OpenAll(ctx context.Context, configs []Config) (*Set, error) {
	if err := checkUniqueIDs(configs); err != nil {
		return nil, err
	}

	set := &Set{spaces: make([]*Space, 0, len(configs))}
	for _, config := range configs {
		opened, err := openSpace(ctx, config.ID, config.Path)
		if err != nil {
			return nil, errors.Join(err, set.Close())
		}
		set.spaces = append(set.spaces, opened)
	}
	return set, nil
}

// Get returns the open space id, or an error matching ErrUnknownSpace when the
// Set holds no space with that id.
func (s *Set) Get(id string) (*Space, error) {
	for _, opened := range s.spaces {
		if opened.ID == id {
			return opened, nil
		}
	}
	return nil, fmt.Errorf("space %s: %w", id, ErrUnknownSpace)
}

// IDs returns the ids of the spaces in the Set, in the order they were
// configured.
func (s *Set) IDs() []string {
	ids := make([]string, 0, len(s.spaces))
	for _, opened := range s.spaces {
		ids = append(ids, opened.ID)
	}
	return ids
}

// Close releases every space in the Set, the last opened first, and returns
// the errors of those that failed to close. A second Close fails with
// store.ErrClosed for each space.
func (s *Set) Close() error {
	var errs []error
	for _, opened := range slices.Backward(s.spaces) {
		if err := opened.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close space %s: %w", opened.ID, err))
		}
	}
	return errors.Join(errs...)
}

// checkUniqueIDs fails when two configs share an id, so OpenAll never holds
// two spaces Get cannot tell apart.
func checkUniqueIDs(configs []Config) error {
	seen := make(map[string]bool, len(configs))
	for _, config := range configs {
		if seen[config.ID] {
			return fmt.Errorf("space %s: configured twice", config.ID)
		}
		seen[config.ID] = true
	}
	return nil
}
