package task

// Publisher receives the events a Service sends after each committed write;
// *events.Broker satisfies it. Publish must not block on a reader: the
// Service calls it on the writer's goroutine, after the write has landed.
type Publisher interface {
	// Publish sends data, marshalled as JSON, as an event of eventType.
	Publish(eventType string, data any)
}

// EventType is the event type a Service publishes every Event under.
const EventType = "task"

// The kinds of Event, one per kind of committed write.
const (
	// EventCreated follows Create, CreateArea and CreateProject.
	EventCreated = "created"

	// EventUpdated follows an Update that changed a field, a Move to another
	// parent and a dependency edit that changed the deps.
	EventUpdated = "updated"

	// EventClosed follows Complete, Drop and RetireArea.
	EventClosed = "closed"

	// EventReopened follows Reopen.
	EventReopened = "reopened"

	// EventLogged follows AddLogEntry.
	EventLogged = "logged"

	// EventRemoved follows Remove; it carries no etag.
	EventRemoved = "removed"
)

// The names an EventUpdated gives the fields a Move and a dependency edit
// write; an Update names its fields as the Field constants do.
const (
	FieldParent = "parent"
	FieldDeps   = "deps"
)

// Event is what a Service publishes after a committed write to a task.
type Event struct {
	// Space is the id of the space the task lives in.
	Space string `json:"space"`

	// ID is the task's id.
	ID string `json:"id"`

	// Kind is what the write did, one of the Event kinds.
	Kind string `json:"kind"`

	// ETag is the task's etag as written; "" for a removal, and when the
	// task could not be read back after the write, so a client refetches it.
	ETag string `json:"etag,omitempty"`

	// Fields names the fields an EventUpdated changed, in the order of the
	// Field constants; nil for the other kinds.
	Fields []string `json:"fields,omitempty"`

	// Actor is who made the write.
	Actor EventActor `json:"actor"`

	// NewlyReady are the ids of the tasks an EventClosed made ready to work
	// on, in tree order; nil when it made none ready, and for the other kinds.
	NewlyReady []string `json:"newly_ready,omitempty"`
}

// EventActor is the Actor of an Event as its JSON shows it.
type EventActor struct {
	// Kind is the actor's kind.
	Kind string `json:"kind"`

	// Name tells actors of one kind apart; "" for none.
	Name string `json:"name"`
}

// Option configures a Service New returns.
type Option func(*Service)

// WithPublisher makes the Service send an Event to publisher after each
// committed write, and none after a write that failed or changed nothing.
func WithPublisher(publisher Publisher) Option {
	return func(s *Service) {
		s.publisher = publisher
	}
}

// publish sends event, made in the space spaceID on behalf of actor, to the
// Service's Publisher; it does nothing when the Service has none.
func (s *Service) publish(spaceID string, actor Actor, event Event) {
	if s.publisher == nil {
		return
	}
	event.Space = spaceID
	event.Actor = EventActor{Kind: string(actor.Kind), Name: actor.Name}
	s.publisher.Publish(EventType, event)
}
