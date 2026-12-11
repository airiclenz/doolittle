package server

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/airiclenz/doolittle/internal/events"
)

// frameTimeout bounds how long a test waits for the next frame of a stream.
const frameTimeout = 5 * time.Second

// streamEndTimeout bounds how long a stream may take to end once shutdown
// begins.
const streamEndTimeout = 2 * time.Second

// testHeartbeat is the heartbeat interval of the heartbeat test's stream.
const testHeartbeat = 10 * time.Millisecond

func TestEventsStreamsPublishedEvent(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	broker := startRun(t, address)
	_, stream := openStream(t, address, "")
	published := watch(t, broker)

	broker.Publish("task", map[string]string{"id": "a"})

	want := fmt.Sprintf("id: %s\nevent: task\ndata: {\"id\":\"a\"}\n\n", nextEvent(t, published).ID)
	if got := readFrame(t, stream); got != want {
		t.Fatalf("got frame %q, want %q", got, want)
	}
}

func TestEventsHeadersBeforeEvents(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	startRun(t, address)

	response, _ := openStream(t, address, "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("got status %d, want 200", response.StatusCode)
	}
	if got := response.Header.Get("Content-Type"); got != eventStreamContentType {
		t.Fatalf("got Content-Type %q, want %q", got, eventStreamContentType)
	}
	if got := response.Header.Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("got Cache-Control %q, want no-cache", got)
	}
}

func TestEventsReplaysAfterLastEventID(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	broker := startRun(t, address)
	published := watch(t, broker)
	for index := range 3 {
		broker.Publish("task", map[string]int{"n": index})
	}
	first, second, third := nextEvent(t, published), nextEvent(t, published), nextEvent(t, published)

	_, stream := openStream(t, address, first.ID)

	for _, want := range []events.Event{second, third} {
		if got := readFrame(t, stream); !strings.HasPrefix(got, "id: "+want.ID+"\n") {
			t.Fatalf("got frame %q, want the replay of %s", got, want.ID)
		}
	}
}

func TestEventsForeignIDGetsResync(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	broker := startRun(t, address)
	published := watch(t, broker)
	broker.Publish("task", map[string]string{"id": "a"})
	newest := nextEvent(t, published)

	_, stream := openStream(t, address, "another-run-1")

	want := fmt.Sprintf("id: %s\nevent: %s\ndata: {}\n\n", newest.ID, events.TypeResync)
	if got := readFrame(t, stream); got != want {
		t.Fatalf("got frame %q, want %q", got, want)
	}
}

func TestEventsOverrunEndsWithResync(t *testing.T) {
	t.Parallel()
	broker := events.New()
	stream := &eventStream{
		broker:    broker,
		heartbeat: heartbeatInterval,
		shutdown:  make(chan struct{}),
		log:       discardLogger(),
	}
	writer := newBlockingWriter()
	served := make(chan struct{})
	go func() {
		defer close(served)
		stream.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/events", nil))
	}()
	waitFor(t, writer.headerWritten, "the stream's headers")
	broker.Publish("task", map[string]int{"n": 0})
	waitFor(t, writer.writing, "the stream's first write")
	for index := range events.QueueSize + 1 {
		broker.Publish("task", map[string]int{"n": index + 1})
	}
	newestID := newestEventID(broker)

	close(writer.release)

	waitFor(t, served, "the overrun stream to end")
	want := fmt.Sprintf("id: %s\nevent: %s\ndata: {}\n\n", newestID, events.TypeResync)
	if got := writer.String(); !strings.HasSuffix(got, want) {
		t.Fatalf("stream ended with %q, want a final %q", lastFrame(got), want)
	}
}

func TestEventsHeartbeat(t *testing.T) {
	t.Parallel()
	shutdown := make(chan struct{})
	stream := &eventStream{
		broker:    events.New(),
		heartbeat: testHeartbeat,
		shutdown:  shutdown,
		log:       discardLogger(),
	}
	server := httptest.NewServer(logRequests(newMux(discardLogger(), stream), discardLogger()))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(shutdown) })

	_, reader := openStream(t, strings.TrimPrefix(server.URL, "http://"), "")

	if got := readFrame(t, reader); got != heartbeatFrame {
		t.Fatalf("got frame %q, want heartbeat %q", got, heartbeatFrame)
	}
}

func TestRunEndsOpenStreams(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, []string{address}, discardLogger(), Deps{Events: events.New()}) }()
	waitForHealth(t, address)
	openStream(t, address, "")

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v, want nil", err)
		}
	case <-time.After(streamEndTimeout):
		t.Fatalf("Run did not return within %v with a stream open", streamEndTimeout)
	}
}

// openStream opens GET /events on address, sending lastEventID as
// Last-Event-ID when it is not empty, and returns the response once its
// headers have arrived, with a reader over its body. The stream is closed when
// the test ends.
func openStream(t *testing.T, address, lastEventID string) (*http.Response, *bufio.Reader) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/events", nil)
	if err != nil {
		cancel()
		t.Fatalf("build request: %v", err)
	}
	if lastEventID != "" {
		request.Header.Set(lastEventIDHeader, lastEventID)
	}

	headerDeadline := time.AfterFunc(frameTimeout, cancel)
	response, err := http.DefaultClient.Do(request)
	headerDeadline.Stop()
	if err != nil {
		cancel()
		t.Fatalf("GET /events: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		response.Body.Close()
	})
	return response, bufio.NewReader(response.Body)
}

// readFrame returns the next SSE frame from stream: its lines up to and
// including the blank line that ends it. It fails the test when no complete
// frame arrives within frameTimeout.
func readFrame(t *testing.T, stream *bufio.Reader) string {
	t.Helper()
	frames := make(chan string, 1)
	failures := make(chan error, 1)
	go func() {
		var frame strings.Builder
		for {
			line, err := stream.ReadString('\n')
			if err != nil {
				failures <- err
				return
			}
			frame.WriteString(line)
			if line == "\n" {
				frames <- frame.String()
				return
			}
		}
	}()

	select {
	case frame := <-frames:
		return frame
	case err := <-failures:
		t.Fatalf("read frame: %v", err)
	case <-time.After(frameTimeout):
		t.Fatalf("no frame within %v", frameTimeout)
	}
	return ""
}

// watch subscribes to broker for the rest of the test, so a test can learn the
// ids the broker gives the events it publishes.
func watch(t *testing.T, broker *events.Broker) *events.Subscription {
	t.Helper()
	subscription := broker.Subscribe("")
	t.Cleanup(subscription.Close)
	return subscription
}

// nextEvent returns the next event of subscription, failing the test when
// none arrives within frameTimeout.
func nextEvent(t *testing.T, subscription *events.Subscription) events.Event {
	t.Helper()
	select {
	case event := <-subscription.Events():
		return event
	case <-time.After(frameTimeout):
		t.Fatalf("no event within %v", frameTimeout)
		return events.Event{}
	}
}

// newestEventID returns the id of the newest event broker has published: the
// id of the resync event a subscription with a foreign id starts with.
func newestEventID(broker *events.Broker) string {
	subscription := broker.Subscribe("another-run-1")
	defer subscription.Close()
	return (<-subscription.Events()).ID
}

// waitFor waits until signal is closed or receives, failing the test with what
// it waited for when that takes longer than frameTimeout.
func waitFor(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(frameTimeout):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// lastFrame returns the last SSE frame of body, for failure messages.
func lastFrame(body string) string {
	frames := strings.Split(strings.TrimSuffix(body, "\n\n"), "\n\n")
	return frames[len(frames)-1]
}

// blockingWriter is a ResponseWriter whose writes wait until release is
// closed, standing in for a client that has stopped reading.
type blockingWriter struct {
	// header holds the response headers the handler sets.
	header http.Header

	// headerWritten is closed when the handler calls WriteHeader.
	headerWritten chan struct{}

	// writing receives once, when the first write starts waiting.
	writing chan struct{}

	// release is closed by the test to let every write through.
	release chan struct{}

	// mu guards body.
	mu sync.Mutex

	// body holds everything written once released.
	body bytes.Buffer
}

// newBlockingWriter returns a blockingWriter whose writes wait for release.
func newBlockingWriter() *blockingWriter {
	return &blockingWriter{
		header:        make(http.Header),
		headerWritten: make(chan struct{}),
		writing:       make(chan struct{}, 1),
		release:       make(chan struct{}),
	}
}

// Header returns the response headers.
func (w *blockingWriter) Header() http.Header {
	return w.header
}

// WriteHeader signals headerWritten; the status itself is not recorded.
func (w *blockingWriter) WriteHeader(int) {
	close(w.headerWritten)
}

// Write signals that a write is waiting, waits for release and records p.
func (w *blockingWriter) Write(p []byte) (int, error) {
	select {
	case w.writing <- struct{}{}:
	default:
	}
	<-w.release

	w.mu.Lock()
	defer w.mu.Unlock()
	return w.body.Write(p)
}

// Flush does nothing: written bytes are recorded at once.
func (w *blockingWriter) Flush() {}

// String returns everything written so far.
func (w *blockingWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.body.String()
}
