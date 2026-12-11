package proposal

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"sync"
	"testing"

	"github.com/airiclenz/doolittle/internal/task"
)

// published is one event a recordingPublisher received.
type published struct {
	eventType string
	data      any
}

// recordingPublisher keeps every event published to it, in order.
type recordingPublisher struct {
	mu     sync.Mutex
	events []published
}

// Publish records data as an event of type eventType.
func (r *recordingPublisher) Publish(eventType string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, published{eventType: eventType, data: data})
}

// proposalEvents returns the data of every event published, failing the test
// for an event that is not a proposal Event.
func (r *recordingPublisher) proposalEvents(t *testing.T) []Event {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	events := make([]Event, 0, len(r.events))
	for _, event := range r.events {
		data, ok := event.data.(Event)
		if event.eventType != EventType || !ok {
			t.Fatalf("published %s %T, want %s %T", event.eventType, event.data, EventType, Event{})
		}
		events = append(events, data)
	}
	return events
}

// newPublishingStore returns an empty store publishing to a new
// recordingPublisher, and that publisher.
func newPublishingStore() (*Store, *recordingPublisher) {
	publisher := &recordingPublisher{}
	return NewStore(nil, WithPublisher(publisher)), publisher
}

func TestStore_Add_PublishesCreated(t *testing.T) {
	t.Parallel()
	store, publisher := newPublishingStore()

	added := store.Add(logProposal(testSpaceID, "buy milk"))

	want := []Event{{Space: testSpaceID, ID: added.ID, Kind: EventCreated}}
	if events := publisher.proposalEvents(t); !reflect.DeepEqual(events, want) {
		t.Errorf("events = %+v, want %+v", events, want)
	}
}

func TestStore_Add_PastTheCap_PublishesDroppedThenCreated(t *testing.T) {
	t.Parallel()
	store, publisher := newPublishingStore()
	oldest := store.Add(logProposal(otherSpaceID, "oldest"))
	for i := 1; i < maxPending; i++ {
		store.Add(logProposal(testSpaceID, strconv.Itoa(i)))
	}

	newest := store.Add(logProposal(testSpaceID, "one more"))

	events := publisher.proposalEvents(t)
	want := []Event{
		{Space: otherSpaceID, ID: oldest.ID, Kind: EventDropped},
		{Space: testSpaceID, ID: newest.ID, Kind: EventCreated},
	}
	if len(events) != maxPending+2 || !reflect.DeepEqual(events[maxPending:], want) {
		t.Errorf("%d events ending %+v, want %d ending %+v",
			len(events), events[max(0, len(events)-2):], maxPending+2, want)
	}
}

func TestStore_Reject_PublishesRejected(t *testing.T) {
	t.Parallel()
	store, publisher := newPublishingStore()
	added := store.Add(logProposal(otherSpaceID, "buy milk"))

	if err := store.Reject(added.ID); err != nil {
		t.Fatalf("Reject(%s) = %v", added.ID, err)
	}

	want := []Event{
		{Space: otherSpaceID, ID: added.ID, Kind: EventCreated},
		{Space: otherSpaceID, ID: added.ID, Kind: EventRejected},
	}
	if events := publisher.proposalEvents(t); !reflect.DeepEqual(events, want) {
		t.Errorf("events = %+v, want %+v", events, want)
	}
}

func TestStore_Reject_UnknownID_PublishesNothing(t *testing.T) {
	t.Parallel()
	store, publisher := newPublishingStore()

	if err := store.Reject("p9"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Reject(p9) = %v, want %v", err, ErrNotFound)
	}

	if events := publisher.proposalEvents(t); len(events) != 0 {
		t.Errorf("events = %+v, want none", events)
	}
}

func TestAccept_StaleAndApplied_PublishesOneAccepted(t *testing.T) {
	t.Parallel()
	service, _ := newSpace(t)
	proposals, publisher := newPublishingStore()
	current := createTask(t, service, "Buy milk")
	proposal := addProposal(proposals,
		Change{Op: OpUpdate, Task: current.ID, Edit: &task.Edit{
			Title: &task.Change[string]{Seen: "Buy milk", New: "Buy oat milk"},
		}},
		Change{Op: OpUpdate, Task: current.ID, Edit: &task.Edit{
			Priority: &task.Change[int]{Seen: current.Priority, New: 0},
		}},
	)
	_, err := service.Update(context.Background(), testSpaceID, userActor, current.ID, task.Edit{
		Title: &task.Change[string]{Seen: "Buy milk", New: "Buy bread"},
	})
	if err != nil {
		t.Fatalf("Update() = %v", err)
	}

	accept(t, proposals, service, proposal, 1, 2)

	want := []Event{
		{Space: testSpaceID, ID: proposal.ID, Kind: EventCreated},
		{
			Space:      testSpaceID,
			ID:         proposal.ID,
			Kind:       EventAccepted,
			AcceptedBy: &EventActor{Kind: string(userActor.Kind), Name: userActor.Name},
			Outcomes: []EventOutcome{
				{Number: 1, State: StateStale, Fields: []string{task.FieldTitle}},
				{Number: 2, State: StateApplied, TaskID: current.ID},
			},
		},
	}
	if events := publisher.proposalEvents(t); !reflect.DeepEqual(events, want) {
		t.Errorf("events = %+v, want %+v", events, want)
	}
}

func TestAccept_NotTaken_PublishesNothing(t *testing.T) {
	t.Parallel()
	proposals, publisher := newPublishingStore()
	added := proposals.Add(logProposal(testSpaceID, "buy milk"))

	_, err := proposals.Accept(context.Background(), nil, added.ID, userActor, []int{7})
	if !errors.Is(err, task.ErrInvalid) {
		t.Fatalf("Accept(%s, [7]) = %v, want %v", added.ID, err, task.ErrInvalid)
	}

	if events := publisher.proposalEvents(t); len(events) != 1 || events[0].Kind != EventCreated {
		t.Errorf("events = %+v, want only %s", events, EventCreated)
	}
}

func TestNewStore_NoPublisher_StillWorks(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)

	added := store.Add(logProposal(testSpaceID, "buy milk"))
	if err := store.Reject(added.ID); err != nil {
		t.Fatalf("Reject(%s) = %v", added.ID, err)
	}

	if listed := store.List(testSpaceID); len(listed) != 0 {
		t.Errorf("List() = %v, want none", listIDs(listed))
	}
}

func TestEvent_JSON_SnakeCaseKeysEmptyOmitted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		event Event
		want  string
	}{
		{
			name:  "created carries no actor or outcomes",
			event: Event{Space: testSpaceID, ID: "p1", Kind: EventCreated},
			want:  `{"space":"home","id":"p1","kind":"created"}`,
		},
		{
			name: "accepted carries the actor and every outcome",
			event: Event{
				Space:      testSpaceID,
				ID:         "p1",
				Kind:       EventAccepted,
				AcceptedBy: &EventActor{Kind: "user"},
				Outcomes: []EventOutcome{
					{Number: 1, State: StateStale, Fields: []string{"title"}},
					{Number: 2, State: StateApplied, TaskID: "task-a"},
				},
			},
			want: `{"space":"home","id":"p1","kind":"accepted","accepted_by":{"kind":"user"},` +
				`"outcomes":[{"number":1,"state":"stale","fields":["title"]},` +
				`{"number":2,"state":"applied","task_id":"task-a"}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			encoded, err := json.Marshal(tt.event)
			if err != nil {
				t.Fatalf("Marshal() = %v", err)
			}
			if string(encoded) != tt.want {
				t.Errorf("Marshal() = %s, want %s", encoded, tt.want)
			}
		})
	}
}
