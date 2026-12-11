package proposal

import "slices"

// EventType is the type of every event a Store publishes.
const EventType = "proposal"

// The kinds of change an Event reports.
const (
	// EventCreated reports a proposal added to the store.
	EventCreated = "created"

	// EventAccepted reports a proposal taken out of the store and run.
	EventAccepted = "accepted"

	// EventRejected reports a proposal removed without running any change.
	EventRejected = "rejected"

	// EventDropped reports a proposal the pending cap pushed out of the store.
	EventDropped = "dropped"
)

// Publisher receives the events a Store publishes. Publish must not block on
// a slow reader: the store calls it while holding its lock for every kind but
// EventAccepted.
type Publisher interface {
	// Publish sends data as one event of type eventType.
	Publish(eventType string, data any)
}

// StoreOption configures a Store that NewStore returns.
type StoreOption func(*Store)

// WithPublisher makes the store publish one Event to p each time a proposal is
// added, accepted, rejected or dropped.
func WithPublisher(p Publisher) StoreOption {
	return func(s *Store) {
		s.publisher = p
	}
}

// Event is the data of one proposal event.
type Event struct {
	// Space names the space the proposal changes.
	Space string `json:"space"`

	// ID is the proposal's id.
	ID string `json:"id"`

	// Kind is one of the Event kinds: EventCreated and so on.
	Kind string `json:"kind"`

	// AcceptedBy is the actor that accepted the proposal, for EventAccepted.
	AcceptedBy *EventActor `json:"accepted_by,omitempty"`

	// Outcomes hold every change's outcome, in the proposal's order, for
	// EventAccepted.
	Outcomes []EventOutcome `json:"outcomes,omitempty"`
}

// EventActor names the actor an Event reports.
type EventActor struct {
	// Kind is what kind of client acted.
	Kind string `json:"kind"`

	// Name tells actors of one kind apart; "" for none.
	Name string `json:"name,omitempty"`
}

// EventOutcome is where one change of an accepted proposal ended up.
type EventOutcome struct {
	// Number is the change's place in its proposal, from 1.
	Number int `json:"number"`

	// State is where the change stands.
	State State `json:"state"`

	// TaskID is the id of the task the change wrote; "" unless it applied.
	TaskID string `json:"task_id,omitempty"`

	// Fields name the values that changed since the AI read them, for
	// StateStale.
	Fields []string `json:"fields,omitempty"`
}

// publish sends the event of kind for proposal when the store has a publisher.
// An EventAccepted event carries the accepting actor and every change's
// outcome, in copies the caller's edits to proposal do not reach.
func (s *Store) publish(kind string, proposal Proposal) {
	if s.publisher == nil {
		return
	}
	event := Event{Space: proposal.SpaceID, ID: proposal.ID, Kind: kind}
	if kind == EventAccepted {
		event.AcceptedBy = eventActorOf(proposal)
		event.Outcomes = make([]EventOutcome, 0, len(proposal.Changes))
		for _, change := range proposal.Changes {
			event.Outcomes = append(event.Outcomes, EventOutcome{
				Number: change.Number,
				State:  change.Outcome.State,
				TaskID: change.Outcome.TaskID,
				Fields: slices.Clone(change.Outcome.Fields),
			})
		}
	}
	s.publisher.Publish(EventType, event)
}

// eventActorOf returns the actor that accepted proposal, or nil when none did.
func eventActorOf(proposal Proposal) *EventActor {
	if proposal.AcceptedBy == nil {
		return nil
	}
	return &EventActor{
		Kind: string(proposal.AcceptedBy.Kind),
		Name: proposal.AcceptedBy.Name,
	}
}
