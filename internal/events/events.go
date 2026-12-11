// Package events numbers, buffers and fans out the hub's change events.
//
// A Broker gives every published event an id, keeps the newest ReplaySize
// events for replay and offers each event to every Subscription without ever
// blocking the publisher. A subscriber that falls QueueSize events behind is
// overrun: its channel is closed and it is dropped, and the caller sends it a
// resync event before disconnecting it. Reconnecting with the id of the last
// event received replays what was missed while it is still buffered, and
// starts with a resync event when it is not.
package events

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
)

const (
	// ReplaySize is how many of the newest events a Broker keeps for replay.
	ReplaySize = 1000

	// QueueSize is how many live events a subscriber may fall behind before it
	// is overrun.
	QueueSize = 100

	// TypeResync is the type of the event telling a client to reload what it
	// shows, because the hub cannot say what changed.
	TypeResync = "resync"

	// runBytes is the number of random bytes in a Broker's run id.
	runBytes = 8

	// idSeparator joins the run id and the event number in an event id.
	idSeparator = "-"
)

// resyncData is the payload of every resync event.
var resyncData = []byte(`{}`)

// Event is one change event as it goes out to clients.
type Event struct {
	// ID is "<run>-<n>": the Broker's run id and the event's number, counted
	// from 1. A resync event carries the id of the newest event published
	// before it, "<run>-0" when there is none.
	ID string

	// Type names the kind of event, for example "task" or TypeResync.
	Type string

	// Data is the event's JSON payload. It is shared by every subscriber and
	// must not be modified.
	Data []byte
}

// Broker numbers, buffers and fans out events. Its methods are safe for
// concurrent use; the zero value is not usable, construct one with New.
type Broker struct {
	// run is the random id of this Broker, the prefix of every event id.
	run string

	// mu guards every field below and the state of each Subscription.
	mu sync.Mutex

	// newest is the number of the newest event published, 0 before any.
	newest uint64

	// ring keeps the newest ReplaySize events: event n sits at index
	// (n-1) % ReplaySize.
	ring []Event

	// subscribers holds every subscription not yet closed or overrun.
	subscribers map[*Subscription]struct{}
}

// Subscription receives the events a Broker publishes after it subscribed,
// preceded by any replayed or resync event Subscribe chose.
type Subscription struct {
	// broker is the Broker that feeds this subscription.
	broker *Broker

	// events is the subscription's queue; the broker closes it exactly once,
	// on overrun or on Close.
	events chan Event

	// isOverrun is set when a publish found the queue full; guarded by
	// broker.mu.
	isOverrun bool

	// isClosed is set once events is closed; guarded by broker.mu.
	isClosed bool
}

// New returns a Broker with a fresh random run id, so ids from an earlier
// Broker, such as one from before a hub restart, never match its own.
func New() *Broker {
	runID := make([]byte, runBytes)
	// crypto/rand.Read never returns an error: it crashes the program if the
	// system's random source fails.
	rand.Read(runID)

	return &Broker{
		run:         hex.EncodeToString(runID),
		ring:        make([]Event, ReplaySize),
		subscribers: make(map[*Subscription]struct{}),
	}
}

// Publish marshals data to JSON and sends it as an event of eventType to every
// subscriber. When data cannot be marshalled it publishes a resync event
// instead, so clients still learn that something changed.
//
// Publish never blocks on a subscriber: one whose queue is full is marked
// overrun, its channel is closed and it receives nothing more.
func (b *Broker) Publish(eventType string, data any) {
	payload, err := json.Marshal(data)
	if err != nil {
		eventType, payload = TypeResync, resyncData
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.newest++
	event := Event{ID: b.eventID(b.newest), Type: eventType, Data: payload}
	b.ring[(b.newest-1)%ReplaySize] = event
	for subscription := range b.subscribers {
		select {
		case subscription.events <- event:
		default:
			subscription.isOverrun = true
			b.closeLocked(subscription)
		}
	}
}

// Subscribe returns a subscription to the events published from now on.
// lastEventID is the id of the last event the client received:
//   - "" subscribes to live events only;
//   - an id of this Broker whose following events are all still buffered
//     replays those events first, in order;
//   - any other id (another run, older than the buffer, newer than the newest
//     event, malformed) starts with a resync event.
//
// Subscribe is atomic against Publish: no event is lost or delivered twice
// between the replay and the live events. The caller must Close the
// subscription when done with it.
func (b *Broker) Subscribe(lastEventID string) *Subscription {
	b.mu.Lock()
	defer b.mu.Unlock()

	initial := b.initialEventsLocked(lastEventID)
	subscription := &Subscription{
		broker: b,
		events: make(chan Event, len(initial)+QueueSize),
	}
	for _, event := range initial {
		subscription.events <- event
	}
	b.subscribers[subscription] = struct{}{}
	return subscription
}

// initialEventsLocked returns the events a new subscription starts with for
// lastEventID, as Subscribe describes. The caller holds b.mu.
func (b *Broker) initialEventsLocked(lastEventID string) []Event {
	if lastEventID == "" {
		return nil
	}

	number, isReplayable := b.replayStartLocked(lastEventID)
	if !isReplayable {
		return []Event{b.resyncLocked()}
	}

	backlog := make([]Event, 0, b.newest-number)
	for next := number + 1; next <= b.newest; next++ {
		backlog = append(backlog, b.ring[(next-1)%ReplaySize])
	}
	return backlog
}

// replayStartLocked parses lastEventID and reports its number and whether
// every event after it is still buffered: it must be of this run with
// oldest-1 <= n <= newest. The caller holds b.mu.
func (b *Broker) replayStartLocked(lastEventID string) (uint64, bool) {
	run, numberText, isFound := strings.Cut(lastEventID, idSeparator)
	if !isFound || run != b.run {
		return 0, false
	}
	number, err := strconv.ParseUint(numberText, 10, 64)
	if err != nil {
		return 0, false
	}

	buffered := min(b.newest, ReplaySize)
	return number, number >= b.newest-buffered && number <= b.newest
}

// resyncLocked returns a resync event carrying the id of the newest event.
// The caller holds b.mu.
func (b *Broker) resyncLocked() Event {
	return Event{ID: b.eventID(b.newest), Type: TypeResync, Data: resyncData}
}

// eventID formats the id of event number of this run.
func (b *Broker) eventID(number uint64) string {
	return b.run + idSeparator + strconv.FormatUint(number, 10)
}

// closeLocked closes subscription's channel once and drops it from the
// broker. The caller holds b.mu.
func (b *Broker) closeLocked(subscription *Subscription) {
	delete(b.subscribers, subscription)
	if subscription.isClosed {
		return
	}
	subscription.isClosed = true
	close(subscription.events)
}

// Events returns the subscription's channel. It is closed when the
// subscription is overrun or closed; buffered events can still be received
// after that.
func (s *Subscription) Events() <-chan Event {
	return s.events
}

// Overrun reports whether the subscription fell QueueSize events behind and
// was dropped; the client then needs a resync event and a disconnect.
func (s *Subscription) Overrun() bool {
	s.broker.mu.Lock()
	defer s.broker.mu.Unlock()
	return s.isOverrun
}

// Resync returns a resync event carrying the id of the newest event published
// so far ("<run>-0" before any), the event to send an overrun client before
// disconnecting it.
func (s *Subscription) Resync() Event {
	s.broker.mu.Lock()
	defer s.broker.mu.Unlock()
	return s.broker.resyncLocked()
}

// Close unsubscribes and closes the channel if the broker has not already. It
// is safe to call more than once and after an overrun.
func (s *Subscription) Close() {
	s.broker.mu.Lock()
	defer s.broker.mu.Unlock()
	s.broker.closeLocked(s)
}
