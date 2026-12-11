package events

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// testTimeout bounds every wait, so a blocking broker fails the test instead
// of hanging it.
const testTimeout = 5 * time.Second

// payload is the data the tests publish.
type payload struct {
	Number int `json:"number"`
}

// runPrefix returns the "<run>-" prefix of broker's event ids.
func runPrefix(t *testing.T, broker *Broker) string {
	t.Helper()
	subscription := broker.Subscribe("")
	defer subscription.Close()
	run, _, _ := strings.Cut(subscription.Resync().ID, idSeparator)
	return run + idSeparator
}

// eventNumber returns the number n of an id "<run>-<n>".
func eventNumber(t *testing.T, id string) uint64 {
	t.Helper()
	_, numberText, isFound := strings.Cut(id, idSeparator)
	if !isFound {
		t.Fatalf("id %q has no separator", id)
	}
	number, err := strconv.ParseUint(numberText, 10, 64)
	if err != nil {
		t.Fatalf("id %q: %v", id, err)
	}
	return number
}

// publishMany publishes count events numbered from 1.
func publishMany(broker *Broker, count int) {
	for number := 1; number <= count; number++ {
		broker.Publish("task", payload{Number: number})
	}
}

// receive returns the next event on subscription, failing the test if none
// arrives in time or the channel is closed.
func receive(t *testing.T, subscription *Subscription) Event {
	t.Helper()
	select {
	case event, isOpen := <-subscription.Events():
		if !isOpen {
			t.Fatal("channel closed, want an event")
		}
		return event
	case <-time.After(testTimeout):
		t.Fatal("no event within the timeout")
	}
	return Event{}
}

// drainBuffered returns every event already buffered on subscription without
// waiting for more.
func drainBuffered(subscription *Subscription) []Event {
	var received []Event
	for {
		select {
		case event, isOpen := <-subscription.Events():
			if !isOpen {
				return received
			}
			received = append(received, event)
		default:
			return received
		}
	}
}

// assertNumbers fails unless received holds exactly the events numbered
// first..last, in order.
func assertNumbers(t *testing.T, received []Event, first uint64, last uint64) {
	t.Helper()
	if want := int(last - first + 1); len(received) != want {
		t.Fatalf("received %d events, want %d", len(received), want)
	}
	for index, event := range received {
		if got, want := eventNumber(t, event.ID), first+uint64(index); got != want {
			t.Fatalf("event %d has number %d, want %d", index, got, want)
		}
	}
}

func TestPublish_TwoSubscribersBothReceiveIncreasingIDs(t *testing.T) {
	t.Parallel()
	broker := New()
	first := broker.Subscribe("")
	defer first.Close()
	second := broker.Subscribe("")
	defer second.Close()

	broker.Publish("task", payload{Number: 1})
	broker.Publish("proposal", payload{Number: 2})

	for _, subscription := range []*Subscription{first, second} {
		one, two := receive(t, subscription), receive(t, subscription)
		if one.Type != "task" || two.Type != "proposal" {
			t.Errorf("types = %q, %q, want task, proposal", one.Type, two.Type)
		}
		if string(one.Data) != `{"number":1}` {
			t.Errorf("data = %s, want {\"number\":1}", one.Data)
		}
		if eventNumber(t, two.ID) <= eventNumber(t, one.ID) {
			t.Errorf("ids %q, %q do not increase", one.ID, two.ID)
		}
	}
}

func TestPublish_UnmarshallableDataPublishesResync(t *testing.T) {
	t.Parallel()
	broker := New()
	subscription := broker.Subscribe("")
	defer subscription.Close()

	broker.Publish("task", make(chan int))

	event := receive(t, subscription)
	if event.Type != TypeResync || string(event.Data) != "{}" {
		t.Errorf("event = %q %s, want %q {}", event.Type, event.Data, TypeResync)
	}
}

func TestSubscribe_LiveOnlyGetsNoBacklog(t *testing.T) {
	t.Parallel()
	broker := New()
	publishMany(broker, 3)

	subscription := broker.Subscribe("")
	defer subscription.Close()

	if received := drainBuffered(subscription); len(received) != 0 {
		t.Errorf("received %d events, want none", len(received))
	}
}

func TestSubscribe_IDInRingReplaysLaterEvents(t *testing.T) {
	t.Parallel()
	broker := New()
	publishMany(broker, 5)
	prefix := runPrefix(t, broker)

	subscription := broker.Subscribe(prefix + "2")
	defer subscription.Close()
	broker.Publish("task", payload{Number: 6})

	assertNumbers(t, drainBuffered(subscription), 3, 6)
}

func TestSubscribe_RunZeroReplaysFromFirstEvent(t *testing.T) {
	t.Parallel()
	broker := New()
	prefix := runPrefix(t, broker)
	publishMany(broker, 3)

	subscription := broker.Subscribe(prefix + "0")
	defer subscription.Close()

	assertNumbers(t, drainBuffered(subscription), 1, 3)
}

func TestSubscribe_IDAtOldestBoundaryReplays(t *testing.T) {
	t.Parallel()
	broker := New()
	publishMany(broker, ReplaySize+2)
	prefix := runPrefix(t, broker)

	subscription := broker.Subscribe(prefix + "2")
	defer subscription.Close()

	assertNumbers(t, drainBuffered(subscription), 3, ReplaySize+2)
	if subscription.Overrun() {
		t.Error("Overrun() = true after a full replay, want false")
	}
}

func TestSubscribe_UnreplayableIDStartsWithResync(t *testing.T) {
	t.Parallel()
	const published = ReplaySize + 2
	cases := map[string]func(prefix string) string{
		"another run": func(string) string {
			return New().Subscribe("").Resync().ID
		},
		"older than the ring": func(prefix string) string { return prefix + "1" },
		"newer than newest": func(prefix string) string {
			return prefix + strconv.Itoa(published+1)
		},
		"malformed number": func(prefix string) string { return prefix + "x" },
		"negative number":  func(prefix string) string { return prefix + "-1" },
		"no separator":     func(string) string { return "garbage" },
		"run without a number": func(prefix string) string {
			return strings.TrimSuffix(prefix, idSeparator)
		},
	}

	for name, lastEventID := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			broker := New()
			publishMany(broker, published)
			prefix := runPrefix(t, broker)
			subscription := broker.Subscribe(lastEventID(prefix))
			defer subscription.Close()
			broker.Publish("task", payload{})

			received := drainBuffered(subscription)

			if len(received) != 2 {
				t.Fatalf("received %d events, want resync then one live", len(received))
			}
			resync, wantID := received[0], prefix+strconv.Itoa(published)
			if resync.Type != TypeResync || resync.ID != wantID || string(resync.Data) != "{}" {
				t.Errorf("first event = %+v, want resync with id %q", resync, wantID)
			}
			if eventNumber(t, received[1].ID) != published+1 {
				t.Errorf("second event = %+v, want live event %d", received[1], published+1)
			}
		})
	}
}

func TestPublish_StalledSubscriberIsOverrunWithoutBlocking(t *testing.T) {
	t.Parallel()
	broker := New()
	stalled := broker.Subscribe("")
	defer stalled.Close()
	done := make(chan struct{})

	go func() {
		publishMany(broker, QueueSize+1)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(testTimeout):
		t.Fatal("Publish blocked on a stalled subscriber")
	}
	if !stalled.Overrun() {
		t.Error("Overrun() = false, want true")
	}
	assertNumbers(t, drainBuffered(stalled), 1, QueueSize)
	if _, isOpen := <-stalled.Events(); isOpen {
		t.Error("channel still open after overrun")
	}
}

func TestSubscription_OverrunThenResyncAndClose(t *testing.T) {
	t.Parallel()
	broker := New()
	subscription := broker.Subscribe("")
	publishMany(broker, QueueSize+3)
	newest := broker.Subscribe("")
	defer newest.Close()
	wantID := newest.Resync().ID

	resync := subscription.Resync()
	subscription.Close()
	subscription.Close()

	if !subscription.Overrun() {
		t.Fatal("Overrun() = false, want true")
	}
	if resync.ID != wantID || resync.Type != TypeResync {
		t.Errorf("Resync() = %+v, want resync with id %q", resync, wantID)
	}
	if eventNumber(t, resync.ID) != QueueSize+3 {
		t.Errorf("Resync().ID = %q, want number %d", resync.ID, QueueSize+3)
	}
}

func TestSubscription_CloseTwiceIsSafeAndStopsDelivery(t *testing.T) {
	t.Parallel()
	broker := New()
	subscription := broker.Subscribe("")

	subscription.Close()
	subscription.Close()
	broker.Publish("task", payload{})

	if _, isOpen := <-subscription.Events(); isOpen {
		t.Error("channel open after Close, want closed")
	}
	if subscription.Overrun() {
		t.Error("Overrun() = true after Close, want false")
	}
}

func TestSubscribe_ReplayLargerThanQueueDeliversAllWithoutOverrun(t *testing.T) {
	t.Parallel()
	broker := New()
	prefix := runPrefix(t, broker)
	publishMany(broker, 2*QueueSize)

	subscription := broker.Subscribe(prefix + "0")
	defer subscription.Close()

	assertNumbers(t, drainBuffered(subscription), 1, 2*QueueSize)
	if subscription.Overrun() {
		t.Error("Overrun() = true, want false")
	}
}

func TestBroker_ConcurrentPublishAndSubscribeLoseAndDuplicateNothing(t *testing.T) {
	t.Parallel()
	const publishers, perPublisher, subscribers = 4, QueueSize / 4, 8
	broker := New()
	prefix := runPrefix(t, broker)
	replaying := make([]*Subscription, subscribers)
	live := make([]*Subscription, subscribers)
	var wait sync.WaitGroup

	for range publishers {
		wait.Go(func() { publishMany(broker, perPublisher) })
	}
	for index := range subscribers {
		wait.Go(func() {
			replaying[index] = broker.Subscribe(prefix + "0")
			live[index] = broker.Subscribe("")
		})
	}
	wait.Wait()

	const total = publishers * perPublisher
	for index := range subscribers {
		assertNumbers(t, drainBuffered(replaying[index]), 1, total)
		received := drainBuffered(live[index])
		if len(received) > 0 {
			assertNumbers(t, received, eventNumber(t, received[0].ID), total)
		}
		for _, subscription := range []*Subscription{replaying[index], live[index]} {
			if subscription.Overrun() {
				t.Errorf("subscriber %d overrun, want none", index)
			}
			subscription.Close()
		}
	}
}

func TestPublish_DataIsJSON(t *testing.T) {
	t.Parallel()
	broker := New()
	subscription := broker.Subscribe("")
	defer subscription.Close()

	broker.Publish("task", map[string]string{"space_id": "home"})

	var decoded map[string]string
	if err := json.Unmarshal(receive(t, subscription).Data, &decoded); err != nil {
		t.Fatalf("data is not JSON: %v", err)
	}
	if decoded["space_id"] != "home" {
		t.Errorf("decoded = %v, want space_id home", decoded)
	}
}
