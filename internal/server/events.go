package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/airiclenz/doolittle/internal/events"
)

const (
	// eventsRoute is the method-qualified pattern of the event stream.
	eventsRoute = "GET /events"

	// heartbeatInterval is how long an event stream may stay silent before
	// the hub sends a heartbeat, short enough that proxies and the tailnet
	// keep an idle stream open.
	heartbeatInterval = 25 * time.Second

	// lastEventIDHeader names the request header in which a reconnecting
	// client sends the id of the last event it received.
	lastEventIDHeader = "Last-Event-ID"

	// eventStreamContentType is the media type of a Server-Sent Events stream.
	eventStreamContentType = "text/event-stream"

	// heartbeatFrame is an SSE comment: clients ignore it, but it keeps the
	// connection from looking idle.
	heartbeatFrame = ": ping\n\n"
)

// eventStream serves the hub's change events as Server-Sent Events, one
// stream per request, until the client disconnects, shutdown begins or the
// client falls too far behind.
type eventStream struct {
	// broker is the source of the events every stream sends.
	broker *events.Broker

	// heartbeat is how long a stream may stay silent before a heartbeat.
	heartbeat time.Duration

	// shutdown is closed when the server begins shutting down; every open
	// stream then ends at once, so shutdown never waits on one.
	shutdown <-chan struct{}

	// log receives a debug record when a stream cannot be written.
	log *slog.Logger
}

// ServeHTTP subscribes to the broker from the request's Last-Event-ID header,
// sends the 200 and headers at once and then writes every event as an SSE
// frame, and a heartbeat whenever the stream has been silent for heartbeat.
//
// A stream the broker drops for falling behind ends with a resync event
// carrying the newest event id; a stream ended by a disconnect, a write
// failure or shutdown ends without one.
func (s *eventStream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Subscribing before the headers go out means an event published once the
	// client has its 200 is never missed.
	subscription := s.broker.Subscribe(r.Header.Get(lastEventIDHeader))
	defer subscription.Close()

	controller := http.NewResponseController(w)
	w.Header().Set("Content-Type", eventStreamContentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if err := controller.Flush(); err != nil {
		s.log.Debug("flush event stream headers", "error", err)
		return
	}

	heartbeat := time.NewTicker(s.heartbeat)
	defer heartbeat.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case <-s.shutdown:
			return
		case <-heartbeat.C:
			err = writeFrame(controller, w, heartbeatFrame)
		case event, isOpen := <-subscription.Events():
			if !isOpen {
				s.endStream(controller, w, subscription)
				return
			}
			err = writeFrame(controller, w, eventFrame(event))
			heartbeat.Reset(s.heartbeat)
		}
		if err != nil {
			s.log.Debug("write event stream", "error", err)
			return
		}
	}
}

// endStream writes the resync event to a subscription the broker dropped for
// falling behind; a subscription closed for any other reason gets nothing.
func (s *eventStream) endStream(
	controller *http.ResponseController,
	w http.ResponseWriter,
	subscription *events.Subscription,
) {
	if !subscription.Overrun() {
		return
	}
	if err := writeFrame(controller, w, eventFrame(subscription.Resync())); err != nil {
		s.log.Debug("write event stream resync", "error", err)
	}
}

// eventFrame formats event as one SSE frame. Event data is JSON from
// json.Marshal, which never contains a newline, so one data line holds it.
func eventFrame(event events.Event) string {
	return fmt.Sprintf("id: %s\nevent: %s\ndata: %s\n\n", event.ID, event.Type, event.Data)
}

// writeFrame writes frame to w and flushes it to the client at once.
func writeFrame(controller *http.ResponseController, w http.ResponseWriter, frame string) error {
	if _, err := w.Write([]byte(frame)); err != nil {
		return fmt.Errorf("write frame: %w", err)
	}
	if err := controller.Flush(); err != nil {
		return fmt.Errorf("flush frame: %w", err)
	}
	return nil
}
