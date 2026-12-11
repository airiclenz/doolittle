package task

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/airiclenz/doolittle/internal/space"
)

// eventActor is the actor the publishing writes act for; its name shows the
// event carries the actor's name as well as its kind.
var eventActor = Actor{Kind: ActorMCP, Name: "laptop"}

// recordedEvent is one call of a recordingPublisher.
type recordedEvent struct {
	eventType string
	data      any
}

// recordingPublisher is a Publisher that keeps every event it is given.
type recordingPublisher struct {
	events []recordedEvent
}

// Publish records eventType and data.
func (r *recordingPublisher) Publish(eventType string, data any) {
	r.events = append(r.events, recordedEvent{eventType: eventType, data: data})
}

// newPublishingServices opens a fresh space and returns two Services over it:
// setup, with no Publisher, to arrange the tasks a test needs, and service,
// publishing to the returned recorder.
func newPublishingServices(t *testing.T) (setup *Service, service *Service, recorder *recordingPublisher) {
	t.Helper()
	setup, _ = newService(t)
	recorder = &recordingPublisher{}
	return setup, New(setup.spaces, WithPublisher(recorder)), recorder
}

// assertEvents fails the test unless recorder holds exactly want, each as a
// task event made in the test space by eventActor, compared as JSON so a nil
// and an empty slice match.
func assertEvents(t *testing.T, recorder *recordingPublisher, want ...Event) {
	t.Helper()
	wantData := make([]any, 0, len(want))
	for _, event := range want {
		event.Space = testSpaceID
		event.Actor = EventActor{Kind: string(eventActor.Kind), Name: eventActor.Name}
		wantData = append(wantData, event)
	}
	gotData := make([]any, 0, len(recorder.events))
	for _, recorded := range recorder.events {
		if recorded.eventType != EventType {
			t.Errorf("Publish() event type = %q, want %q", recorded.eventType, EventType)
		}
		gotData = append(gotData, recorded.data)
	}

	if got, wanted := marshal(t, gotData), marshal(t, wantData); got != wanted {
		t.Errorf("published events = %s, want %s", got, wanted)
	}
}

// marshal returns value as JSON, failing the test when it cannot.
func marshal(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal() = %v", err)
	}
	return string(encoded)
}

// mustTask returns a check of a write's results that fails the test when the
// write failed and returns the task it wrote otherwise.
func mustTask(t *testing.T) func(written Task, err error) Task {
	t.Helper()
	return func(written Task, err error) Task {
		t.Helper()
		if err != nil {
			t.Fatalf("write = %v", err)
		}
		return written
	}
}

func TestService_EveryWriter_PublishesOneEvent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tests := []struct {
		name  string
		write func(t *testing.T, setup *Service, service *Service) Event
	}{
		{name: "create", write: func(t *testing.T, _ *Service, service *Service) Event {
			got := mustTask(t)(service.Create(ctx, testSpaceID, eventActor, NewTask{Title: "Water the plants"}))
			return Event{ID: got.ID, Kind: EventCreated, ETag: got.ETag}
		}},
		{name: "create area", write: func(t *testing.T, _ *Service, service *Service) Event {
			got := mustTask(t)(service.CreateArea(ctx, testSpaceID, eventActor, "Health"))
			return Event{ID: got.ID, Kind: EventCreated, ETag: got.ETag}
		}},
		{name: "create project", write: func(t *testing.T, _ *Service, service *Service) Event {
			got := mustTask(t)(service.CreateProject(ctx, testSpaceID, eventActor, NewTask{Title: "Paint the fence"}))
			return Event{ID: got.ID, Kind: EventCreated, ETag: got.ETag}
		}},
		{name: "update", write: func(t *testing.T, setup *Service, service *Service) Event {
			current := createTask(t, setup, NewTask{Title: "Fix the kettle"})
			got := mustTask(t)(service.Update(ctx, testSpaceID, eventActor, current.ID, Edit{
				Title: &Change[string]{Seen: current.Title, New: "Fix the old kettle"},
			}))
			return Event{ID: got.ID, Kind: EventUpdated, ETag: got.ETag, Fields: []string{FieldTitle}}
		}},
		{name: "move", write: func(t *testing.T, setup *Service, service *Service) Event {
			area := mustTask(t)(setup.CreateArea(ctx, testSpaceID, testActor, "Home"))
			current := createTask(t, setup, NewTask{Title: "Mend the gate"})
			got := mustTask(t)(service.Move(ctx, testSpaceID, eventActor, current.ID, area.ID))
			return Event{ID: got.ID, Kind: EventUpdated, ETag: got.ETag, Fields: []string{FieldParent}}
		}},
		{name: "add dependency", write: func(t *testing.T, setup *Service, service *Service) Event {
			dependency := createTask(t, setup, NewTask{Title: "Buy the paint"})
			current := createTask(t, setup, NewTask{Title: "Paint the door"})
			got := mustTask(t)(service.AddDependency(ctx, testSpaceID, eventActor, current.ID, dependency.ID))
			return Event{ID: got.ID, Kind: EventUpdated, ETag: got.ETag, Fields: []string{FieldDeps}}
		}},
		{name: "remove dependency", write: func(t *testing.T, setup *Service, service *Service) Event {
			dependency := createTask(t, setup, NewTask{Title: "Buy the paint"})
			current := createTask(t, setup, NewTask{Title: "Paint the door"})
			mustTask(t)(setup.AddDependency(ctx, testSpaceID, testActor, current.ID, dependency.ID))
			got := mustTask(t)(service.RemoveDependency(ctx, testSpaceID, eventActor, current.ID, dependency.ID))
			return Event{ID: got.ID, Kind: EventUpdated, ETag: got.ETag, Fields: []string{FieldDeps}}
		}},
		{name: "complete", write: func(t *testing.T, setup *Service, service *Service) Event {
			current := createTask(t, setup, NewTask{Title: "Water the plants"})
			got, _, err := service.Complete(ctx, testSpaceID, eventActor, current.ID)
			got = mustTask(t)(got, err)
			return Event{ID: got.ID, Kind: EventClosed, ETag: got.ETag}
		}},
		{name: "drop", write: func(t *testing.T, setup *Service, service *Service) Event {
			current := createTask(t, setup, NewTask{Title: "Water the plants"})
			got, _, err := service.Drop(ctx, testSpaceID, eventActor, current.ID, "")
			got = mustTask(t)(got, err)
			return Event{ID: got.ID, Kind: EventClosed, ETag: got.ETag}
		}},
		{name: "retire area", write: func(t *testing.T, setup *Service, service *Service) Event {
			area := mustTask(t)(setup.CreateArea(ctx, testSpaceID, testActor, "Health"))
			got := mustTask(t)(service.RetireArea(ctx, testSpaceID, eventActor, area.ID, ""))
			return Event{ID: got.ID, Kind: EventClosed, ETag: got.ETag}
		}},
		{name: "reopen", write: func(t *testing.T, setup *Service, service *Service) Event {
			current := createTask(t, setup, NewTask{Title: "Water the plants"})
			if _, _, err := setup.Complete(ctx, testSpaceID, testActor, current.ID); err != nil {
				t.Fatalf("Complete() = %v", err)
			}
			got := mustTask(t)(service.Reopen(ctx, testSpaceID, eventActor, current.ID, "wilted again"))
			return Event{ID: got.ID, Kind: EventReopened, ETag: got.ETag}
		}},
		{name: "add log entry", write: func(t *testing.T, setup *Service, service *Service) Event {
			current := createTask(t, setup, NewTask{Title: "Water the plants"})
			got := mustTask(t)(service.AddLogEntry(ctx, testSpaceID, eventActor, current.ID, "watered"))
			return Event{ID: got.ID, Kind: EventLogged, ETag: got.ETag}
		}},
		{name: "remove", write: func(t *testing.T, setup *Service, service *Service) Event {
			current := createTask(t, setup, NewTask{Title: "Water the plants"})
			if err := service.Remove(ctx, testSpaceID, eventActor, current.ID); err != nil {
				t.Fatalf("Remove() = %v", err)
			}
			return Event{ID: current.ID, Kind: EventRemoved}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			setup, service, recorder := newPublishingServices(t)

			want := tt.write(t, setup, service)

			assertEvents(t, recorder, want)
		})
	}
}

func TestUpdate_OneOfTwoFieldsChanged_PublishesOnlyIt(t *testing.T) {
	t.Parallel()
	setup, service, recorder := newPublishingServices(t)
	current := createTask(t, setup, NewTask{Title: "Fix the kettle"})

	got := mustTask(t)(service.Update(context.Background(), testSpaceID, eventActor, current.ID, Edit{
		Title:    &Change[string]{Seen: current.Title, New: "Fix the old kettle"},
		Priority: &Change[int]{Seen: current.Priority, New: current.Priority},
	}))

	assertEvents(t, recorder, Event{ID: got.ID, Kind: EventUpdated, ETag: got.ETag, Fields: []string{FieldTitle}})
}

func TestService_WriteChangingNothing_PublishesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tests := []struct {
		name    string
		write   func(setup *Service, service *Service, current Task) error
		wantErr error
	}{
		{name: "no-op update", write: func(_ *Service, service *Service, current Task) error {
			_, err := service.Update(ctx, testSpaceID, eventActor, current.ID, Edit{
				Title: &Change[string]{Seen: current.Title, New: current.Title},
			})
			return err
		}},
		{name: "conflicting update", write: func(_ *Service, service *Service, current Task) error {
			_, err := service.Update(ctx, testSpaceID, eventActor, current.ID, Edit{
				Title: &Change[string]{Seen: "Something else", New: "Fix the old kettle"},
			})
			return err
		}, wantErr: ErrConflict},
		{name: "invalid update", write: func(_ *Service, service *Service, current Task) error {
			_, err := service.Update(ctx, testSpaceID, eventActor, current.ID, Edit{
				Title: &Change[string]{Seen: current.Title, New: " \t"},
			})
			return err
		}, wantErr: ErrInvalid},
		{name: "dependency already held", write: func(setup *Service, service *Service, current Task) error {
			dependency, err := setup.Create(ctx, testSpaceID, testActor, NewTask{Title: "Buy the paint"})
			if err != nil {
				return err
			}
			if _, err := setup.AddDependency(ctx, testSpaceID, testActor, current.ID, dependency.ID); err != nil {
				return err
			}
			_, err = service.AddDependency(ctx, testSpaceID, eventActor, current.ID, dependency.ID)
			return err
		}},
		{name: "move to current parent", write: func(_ *Service, service *Service, current Task) error {
			_, err := service.Move(ctx, testSpaceID, eventActor, current.ID, space.InboxID)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			setup, service, recorder := newPublishingServices(t)
			current := createTask(t, setup, NewTask{Title: "Fix the kettle"})

			err := tt.write(setup, service, current)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("write = %v, want %v", err, tt.wantErr)
			}
			assertEvents(t, recorder)
		})
	}
}

func TestComplete_WithDependent_PublishesNewlyReady(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	setup, service, recorder := newPublishingServices(t)
	dependency := createTask(t, setup, NewTask{Title: "Buy the paint"})
	dependent := createTask(t, setup, NewTask{Title: "Paint the door"})
	mustTask(t)(setup.AddDependency(ctx, testSpaceID, testActor, dependent.ID, dependency.ID))

	got, _, err := service.Complete(ctx, testSpaceID, eventActor, dependency.ID)

	got = mustTask(t)(got, err)
	assertEvents(t, recorder, Event{
		ID:         got.ID,
		Kind:       EventClosed,
		ETag:       got.ETag,
		NewlyReady: []string{dependent.ID},
	})
}

func TestNew_NoPublisher_Writes(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)

	got, err := service.Create(context.Background(), testSpaceID, testActor, NewTask{Title: "Water the plants"})

	if err != nil || got.ID == "" {
		t.Errorf("Create() = %+v, %v, want a task", got, err)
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
			name: "every field set",
			event: Event{
				Space:      "home",
				ID:         "paint-door",
				Kind:       EventClosed,
				ETag:       "0123456789abcdef",
				Fields:     []string{FieldDeps},
				Actor:      EventActor{Kind: "mcp", Name: "laptop"},
				NewlyReady: []string{"paint-wall"},
			},
			want: `{"space":"home","id":"paint-door","kind":"closed","etag":"0123456789abcdef",` +
				`"fields":["deps"],"actor":{"kind":"mcp","name":"laptop"},"newly_ready":["paint-wall"]}`,
		},
		{
			name: "empty slices and etag omitted",
			event: Event{
				Space:      "home",
				ID:         "paint-door",
				Kind:       EventRemoved,
				Fields:     []string{},
				Actor:      EventActor{Kind: "user"},
				NewlyReady: []string{},
			},
			want: `{"space":"home","id":"paint-door","kind":"removed","actor":{"kind":"user","name":""}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := marshal(t, tt.event)

			if got != tt.want {
				t.Errorf("json.Marshal() = %s, want %s", got, tt.want)
			}
		})
	}
}
