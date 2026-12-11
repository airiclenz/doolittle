package task

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
)

func TestComplete_ThenReopen_ReopenLoggedByUser(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	ctx := context.Background()
	current := createTask(t, service, NewTask{Title: "Water the plants"})

	completed, _, err := service.Complete(ctx, testSpaceID, testActor, current.ID)
	if err != nil {
		t.Fatalf("Complete() = %v", err)
	}
	reopened, err := service.Reopen(ctx, testSpaceID, testActor, current.ID, "wilted again")

	if err != nil {
		t.Fatalf("Reopen() = %v", err)
	}
	if completed.Status != "done" || completed.Category != string(store.CategoryDone) ||
		completed.Reason != completedReason || completed.Closed.IsZero() {
		t.Errorf("Complete() = status %q category %q reason %q closed %v, want done, done, %q, set",
			completed.Status, completed.Category, completed.Reason, completed.Closed, completedReason)
	}
	if reopened.Category != string(store.CategoryTodo) || reopened.Reason != "" ||
		!reopened.Closed.IsZero() {
		t.Errorf("Reopen() = category %q reason %q closed %v, want todo, empty, zero",
			reopened.Category, reopened.Reason, reopened.Closed)
	}
	if log := logOf(t, data, current.ID); !strings.Contains(log, " user: reopened: wilted again\n") {
		t.Errorf("Log after Reopen() = %q, want an entry by user", log)
	}
}

func TestDrop_Reason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		reason     string
		wantReason string
	}{
		{name: "given reason kept", reason: "Bought a new one", wantReason: "Bought a new one"},
		{name: "empty reason defaulted", reason: "", wantReason: droppedReason},
		{name: "blank reason defaulted", reason: " \t", wantReason: droppedReason},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			current := createTask(t, service, NewTask{Title: "Fix the kettle"})

			dropped, _, err := service.Drop(
				context.Background(),
				testSpaceID,
				testActor,
				current.ID,
				tt.reason,
			)

			if err != nil {
				t.Fatalf("Drop() = %v", err)
			}
			if dropped.Status != "dropped" || dropped.Category != string(store.CategoryDropped) ||
				dropped.Reason != tt.wantReason {
				t.Errorf("Drop() = status %q category %q reason %q, want dropped, dropped, %q",
					dropped.Status, dropped.Category, dropped.Reason, tt.wantReason)
			}
		})
	}
}

func TestComplete_ClosedTask_ErrRefused(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	current := createTask(t, service, NewTask{Title: "Post the letter"})
	if _, _, err := service.Complete(ctx, testSpaceID, testActor, current.ID); err != nil {
		t.Fatalf("first Complete() = %v", err)
	}

	_, _, err := service.Complete(ctx, testSpaceID, testActor, current.ID)

	if !errors.Is(err, ErrRefused) {
		t.Errorf("second Complete() = %v, want %v", err, ErrRefused)
	}
}

func TestComplete_Inbox_ErrRefused(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)

	_, _, err := service.Complete(context.Background(), testSpaceID, testActor, space.InboxID)

	if !errors.Is(err, ErrRefused) {
		t.Errorf("Complete(%s) = %v, want %v", space.InboxID, err, ErrRefused)
	}
}

func TestReopen_OpenTask_ErrRefused(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	current := createTask(t, service, NewTask{Title: "Sweep the porch"})

	_, err := service.Reopen(context.Background(), testSpaceID, testActor, current.ID, "again")

	if !errors.Is(err, ErrRefused) {
		t.Errorf("Reopen() = %v, want %v", err, ErrRefused)
	}
}

func TestAddLogEntry_NamedActor_AuthoredWithName(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	current := createTask(t, service, NewTask{Title: "Book the dentist", Notes: "Call before noon."})
	actor := Actor{Kind: ActorMCP, Name: "laptop"}

	logged, err := service.AddLogEntry(
		context.Background(),
		testSpaceID,
		actor,
		current.ID,
		"left a voicemail",
	)

	if err != nil {
		t.Fatalf("AddLogEntry() = %v", err)
	}
	if logged.Notes != current.Notes {
		t.Errorf("AddLogEntry() notes = %q, want %q", logged.Notes, current.Notes)
	}
	if log := logOf(t, data, current.ID); !strings.Contains(log, " mcp (laptop): left a voicemail\n") {
		t.Errorf("Log after AddLogEntry() = %q, want an entry by mcp (laptop)", log)
	}
}

func TestComplete_DependencyClosed_DependentNewlyReady(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	dependency := createTask(t, service, NewTask{Title: "Buy the paint"})
	createIssue(t, data, store.NewIssue{
		ID:     "paint-the-fence",
		Parent: space.InboxID,
		Title:  "Paint the fence",
		Deps:   []string{dependency.ID},
	})

	_, newlyReady, err := service.Complete(
		context.Background(),
		testSpaceID,
		testActor,
		dependency.ID,
	)

	if err != nil {
		t.Fatalf("Complete() = %v", err)
	}
	if !slices.Equal(newlyReady, []string{"paint-the-fence"}) {
		t.Errorf("Complete() newly ready = %v, want [paint-the-fence]", newlyReady)
	}
}

func TestLifecycle_Refusals(t *testing.T) {
	t.Parallel()
	invalidActor := Actor{Kind: "robot"}
	tests := []struct {
		name string
		act  func(service *Service, id string) error
		want error
	}{
		{
			name: "complete by invalid actor",
			act: func(service *Service, id string) error {
				_, _, err := service.Complete(context.Background(), testSpaceID, invalidActor, id)
				return err
			},
			want: ErrInvalid,
		},
		{
			name: "complete in unknown space",
			act: func(service *Service, id string) error {
				_, _, err := service.Complete(context.Background(), "work", testActor, id)
				return err
			},
			want: ErrUnknownSpace,
		},
		{
			name: "complete unknown id",
			act: func(service *Service, _ string) error {
				_, _, err := service.Complete(context.Background(), testSpaceID, testActor, "nowhere")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "drop inbox",
			act: func(service *Service, _ string) error {
				_, _, err := service.Drop(context.Background(), testSpaceID, testActor, space.InboxID, "")
				return err
			},
			want: ErrRefused,
		},
		{
			name: "reopen with blank reason",
			act: func(service *Service, id string) error {
				if _, _, err := service.Complete(context.Background(), testSpaceID, testActor, id); err != nil {
					return err
				}
				_, err := service.Reopen(context.Background(), testSpaceID, testActor, id, " ")
				return err
			},
			want: ErrInvalid,
		},
		{
			name: "log blank text",
			act: func(service *Service, id string) error {
				_, err := service.AddLogEntry(context.Background(), testSpaceID, testActor, id, " \n")
				return err
			},
			want: ErrInvalid,
		},
		{
			name: "log by invalid actor",
			act: func(service *Service, id string) error {
				_, err := service.AddLogEntry(context.Background(), testSpaceID, Actor{Kind: ActorMCP, Name: "a:b"}, id, "note")
				return err
			},
			want: ErrInvalid,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			current := createTask(t, service, NewTask{Title: "Tidy the shed"})

			err := tt.act(service, current.ID)

			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
