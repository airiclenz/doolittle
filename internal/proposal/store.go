package proposal

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"
)

// maxPending is how many proposals a Store keeps; adding one more drops the
// oldest.
const maxPending = 100

// idPrefix opens every proposal id: "p<n>" names the n-th proposal a Store
// added.
const idPrefix = "p"

// ErrNotFound reports a proposal id the store does not hold: never added,
// rejected or dropped.
var ErrNotFound = errors.New("proposal not found")

// Store keeps the pending proposals of every space in memory, oldest first, up
// to maxPending of them; a restart loses them. Its methods are safe for
// concurrent use, and every Proposal it returns is a copy: changing one leaves
// the stored proposal as it was. The copies share the Create, Edit and
// Outcome.Current values of their changes with the store; the caller must not
// modify those.
type Store struct {
	logger    *slog.Logger
	publisher Publisher

	mu        sync.Mutex
	proposals []Proposal
	added     int
}

// NewStore returns an empty store that logs each proposal it drops to logger;
// a nil logger discards those lines. Without WithPublisher among options it
// publishes no events.
func NewStore(logger *slog.Logger, options ...StoreOption) *Store {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &Store{logger: logger}
	for _, option := range options {
		option(s)
	}
	return s
}

// Add stores proposal with a new ID, "p1" for the store's first, "p2" for the
// second and so on, Created set to now and every change's Outcome reset to
// StatePending, and returns the stored proposal. When the store already holds
// maxPending proposals it first drops the oldest, logs its id at Warn and
// publishes EventDropped for it; then it publishes EventCreated.
func (s *Store) Add(proposal Proposal) Proposal {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.added++
	proposal.ID = idPrefix + strconv.Itoa(s.added)
	proposal.Created = time.Now()
	proposal.Changes = slices.Clone(proposal.Changes)
	for i := range proposal.Changes {
		proposal.Changes[i].Outcome = Outcome{State: StatePending}
	}

	if len(s.proposals) >= maxPending {
		dropped := s.proposals[0]
		s.proposals = slices.Delete(s.proposals, 0, 1)
		s.logger.Warn(
			"pending proposal dropped",
			slog.String("proposal", dropped.ID),
			slog.String("space", dropped.SpaceID),
		)
		s.publish(EventDropped, dropped)
	}
	s.proposals = append(s.proposals, proposal)
	s.publish(EventCreated, proposal)
	return copyOf(proposal)
}

// List returns the pending proposals to the space spaceID, oldest first; an
// empty, non-nil list when there are none.
func (s *Store) List(spaceID string) []Proposal {
	s.mu.Lock()
	defer s.mu.Unlock()
	listed := make([]Proposal, 0, len(s.proposals))
	for _, proposal := range s.proposals {
		if proposal.SpaceID == spaceID {
			listed = append(listed, copyOf(proposal))
		}
	}
	return listed
}

// Get returns the pending proposal id names, or an error matching ErrNotFound
// when the store does not hold it.
func (s *Store) Get(id string) (Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.indexOf(id)
	if err != nil {
		return Proposal{}, err
	}
	return copyOf(s.proposals[index]), nil
}

// Reject removes the pending proposal id names without running any of its
// changes and publishes EventRejected for it, or fails matching ErrNotFound
// when the store does not hold it.
func (s *Store) Reject(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.indexOf(id)
	if err != nil {
		return err
	}
	rejected := s.proposals[index]
	s.proposals = slices.Delete(s.proposals, index, index+1)
	s.publish(EventRejected, rejected)
	return nil
}

// indexOf returns the place of the proposal id names in s.proposals, or an
// error matching ErrNotFound. The caller holds s.mu.
func (s *Store) indexOf(id string) (int, error) {
	index := slices.IndexFunc(s.proposals, func(proposal Proposal) bool {
		return proposal.ID == id
	})
	if index < 0 {
		return 0, fmt.Errorf("%w: %q", ErrNotFound, id)
	}
	return index, nil
}

// copyOf returns proposal with its own copies of the changes, their stale
// fields and the accepting actor, so a caller's edits do not reach the store.
func copyOf(proposal Proposal) Proposal {
	proposal.Changes = slices.Clone(proposal.Changes)
	for i := range proposal.Changes {
		proposal.Changes[i].Outcome.Fields = slices.Clone(proposal.Changes[i].Outcome.Fields)
	}
	if proposal.AcceptedBy != nil {
		actor := *proposal.AcceptedBy
		proposal.AcceptedBy = &actor
	}
	return proposal
}
