package task

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/airiclenz/capcom/store"
)

// createTask creates the task spec describes through service and fails the
// test when Create does.
func createTask(t *testing.T, service *Service, spec NewTask) Task {
	t.Helper()
	created, err := service.Create(context.Background(), testSpaceID, testActor, spec)
	if err != nil {
		t.Fatalf("Create(%q) = %v", spec.Title, err)
	}
	return created
}

// appendLog adds a Log entry holding text to the task id with the store
// directly and returns the task's Log section as the store then holds it.
func appendLog(t *testing.T, data *store.Store, id string, text string) string {
	t.Helper()
	ctx := context.Background()
	if _, err := data.AppendLog(ctx, id, text, store.LogOptions{Author: "user"}); err != nil {
		t.Fatalf("AppendLog(%s) = %v", id, err)
	}
	return logOf(t, data, id)
}

// logOf returns the Log section of the body of the task id as the store holds
// it.
func logOf(t *testing.T, data *store.Store, id string) string {
	t.Helper()
	issue, err := data.Issue(context.Background(), id)
	if err != nil {
		t.Fatalf("Issue(%s) = %v", id, err)
	}
	_, log := splitLog(issue.Body)
	return log
}

func TestUpdate_EachField_Applied(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		edit  func(current Task) Edit
		check func(got Task) bool
	}{
		{
			name: "title",
			edit: func(current Task) Edit {
				return Edit{Title: &Change[string]{Seen: current.Title, New: " Buy oat milk "}}
			},
			check: func(got Task) bool { return got.Title == "Buy oat milk" },
		},
		{
			name: "notes",
			edit: func(current Task) Edit {
				return Edit{Notes: &Change[string]{Seen: current.Notes, New: "Two litres."}}
			},
			check: func(got Task) bool { return got.Notes == "Two litres." },
		},
		{
			name: "status",
			edit: func(current Task) Edit {
				return Edit{Status: &Change[string]{Seen: current.Status, New: "active"}}
			},
			check: func(got Task) bool { return got.Status == "active" && got.Category == "doing" },
		},
		{
			name: "priority",
			edit: func(current Task) Edit {
				return Edit{Priority: &Change[int]{Seen: current.Priority, New: 0}}
			},
			check: func(got Task) bool { return got.Priority == 0 },
		},
		{
			name: "labels",
			edit: func(current Task) Edit {
				return Edit{Labels: &Change[[]string]{Seen: current.Labels, New: []string{"shop"}}}
			},
			check: func(got Task) bool { return slices.Equal(got.Labels, []string{"shop"}) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			current := createTask(t, service, NewTask{Title: "Buy milk", Notes: "Semi-skimmed."})
			ctx := context.Background()

			updated, err := service.Update(ctx, testSpaceID, testActor, current.ID, tt.edit(current))

			if err != nil {
				t.Fatalf("Update() = %v", err)
			}
			got, err := service.Get(ctx, testSpaceID, current.ID)
			if err != nil {
				t.Fatalf("Get() = %v", err)
			}
			if !tt.check(updated) || !tt.check(got) {
				t.Errorf("Update() = %+v, Get() = %+v, want the %s changed", updated, got, tt.name)
			}
		})
	}
}

func TestUpdate_StaleSeen_ConflictNamingField(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	current := createTask(t, service, NewTask{Title: "Paint the fence", Notes: "Green."})
	ctx := context.Background()

	_, err := service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
		Title: &Change[string]{Seen: "Paint the shed", New: "Paint the gate"},
		Notes: &Change[string]{Seen: "Green.\n\n", New: "Blue."},
	})

	var conflict *ConflictError
	if !errors.As(err, &conflict) || !errors.Is(err, ErrConflict) {
		t.Fatalf("Update() = %v, want a *ConflictError matching ErrConflict", err)
	}
	if !slices.Equal(conflict.Fields, []string{FieldTitle}) ||
		conflict.Current.Title != "Paint the fence" {
		t.Errorf("ConflictError = %+v, want title changed and the current task", conflict)
	}
	got, err := service.Get(ctx, testSpaceID, current.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}
	if got.ETag != current.ETag {
		t.Errorf("Get() etag = %q, want %q unchanged", got.ETag, current.ETag)
	}
}

func TestUpdate_ConcurrentEditsToDifferentFields_BothLand(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	current := createTask(t, service, NewTask{Title: "Fix the bike", Notes: "Back tyre."})
	ctx := context.Background()
	edits := []Edit{
		{Title: &Change[string]{Seen: current.Title, New: "Fix the bicycle"}},
		{Priority: &Change[int]{Seen: current.Priority, New: 1}},
		{Notes: &Change[string]{Seen: current.Notes, New: "Front tyre."}},
		{Labels: &Change[[]string]{Seen: current.Labels, New: []string{"repair"}}},
	}

	var group sync.WaitGroup
	failures := make([]error, len(edits))
	for index, edit := range edits {
		group.Go(func() {
			_, failures[index] = service.Update(ctx, testSpaceID, testActor, current.ID, edit)
		})
	}
	group.Wait()

	if err := errors.Join(failures...); err != nil {
		t.Fatalf("Update() = %v", err)
	}
	got, err := service.Get(ctx, testSpaceID, current.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}
	isEveryEditLanded := got.Title == "Fix the bicycle" && got.Priority == 1 &&
		got.Notes == "Front tyre." && slices.Equal(got.Labels, []string{"repair"})
	if !isEveryEditLanded {
		t.Errorf("Get() = %+v, want every edit landed", got)
	}
}

func TestUpdate_Notes_GetReturnsNew(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		notes string
	}{
		{name: "set on an empty body", notes: ""},
		{name: "replaced on a non-empty body", notes: "Old notes.\n\nMore of them."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			current := createTask(t, service, NewTask{Title: "Plan the trip", Notes: tt.notes})
			ctx := context.Background()
			newNotes := "Book the train.\n\n- tickets\n- seats"

			_, err := service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
				Notes: &Change[string]{Seen: current.Notes, New: newNotes},
			})

			if err != nil {
				t.Fatalf("Update() = %v", err)
			}
			got, err := service.Get(ctx, testSpaceID, current.ID)
			if err != nil {
				t.Fatalf("Get() = %v", err)
			}
			if got.Notes != newNotes {
				t.Errorf("Get().Notes = %q, want %q", got.Notes, newNotes)
			}
		})
	}
}

func TestUpdate_NotesAfterLogEntry_LogSurvivesByteForByte(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	current := createTask(t, service, NewTask{Title: "Fix the roof", Notes: "Leaks."})
	wantLog := appendLog(t, data, current.ID, "called the roofer")
	ctx := context.Background()
	current, err := service.Get(ctx, testSpaceID, current.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}

	_, err = service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
		Notes: &Change[string]{Seen: current.Notes, New: "Leaks above the attic.\n"},
	})

	if err != nil {
		t.Fatalf("Update() = %v", err)
	}
	if got := logOf(t, data, current.ID); got != wantLog {
		t.Errorf("Log after Update() = %q, want %q", got, wantLog)
	}
	got, err := service.Get(ctx, testSpaceID, current.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}
	if got.Notes != "Leaks above the attic." {
		t.Errorf("Get().Notes = %q, want the new notes", got.Notes)
	}
}

func TestUpdate_NewWithoutFinalNewlineOnLogOnlyBody_LogIntact(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	current := createTask(t, service, NewTask{Title: "Sort the shed"})
	wantLog := appendLog(t, data, current.ID, "cleared the floor")
	ctx := context.Background()

	_, err := service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
		Notes: &Change[string]{Seen: "", New: "Shelves next"},
	})

	if err != nil {
		t.Fatalf("Update() = %v", err)
	}
	issue, err := data.Issue(ctx, current.ID)
	if err != nil {
		t.Fatalf("Issue() = %v", err)
	}
	if want := "\nShelves next\n\n" + wantLog; issue.Body != want {
		t.Errorf("body after Update() = %q, want %q", issue.Body, want)
	}
}

func TestUpdate_NotesHoldingLogHeading(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		notes   string
		wantErr error
	}{
		{name: "outside a fence refused", notes: "Steps.\n\n## Log\n\n- forged\n", wantErr: ErrInvalid},
		{name: "inside a fence accepted", notes: "Steps.\n\n```\n## Log\n```", wantErr: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			current := createTask(t, service, NewTask{Title: "Write the guide"})

			_, err := service.Update(context.Background(), testSpaceID, testActor, current.ID, Edit{
				Notes: &Change[string]{Seen: current.Notes, New: tt.notes},
			})

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Update() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestUpdate_Refusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		spaceID string
		actor   Actor
		edit    Edit
		want    error
	}{
		{name: "no field", spaceID: testSpaceID, actor: testActor, edit: Edit{}, want: ErrInvalid},
		{name: "blank title", spaceID: testSpaceID, actor: testActor, edit: Edit{Title: &Change[string]{Seen: "Mend the sock", New: " "}}, want: ErrInvalid},
		{name: "status done", spaceID: testSpaceID, actor: testActor, edit: Edit{Status: &Change[string]{Seen: "open", New: "done"}}, want: ErrInvalid},
		{name: "status dropped", spaceID: testSpaceID, actor: testActor, edit: Edit{Status: &Change[string]{Seen: "open", New: "dropped"}}, want: ErrInvalid},
		{name: "undeclared status", spaceID: testSpaceID, actor: testActor, edit: Edit{Status: &Change[string]{Seen: "open", New: "pondering"}}, want: ErrInvalid},
		{name: "priority out of range", spaceID: testSpaceID, actor: testActor, edit: Edit{Priority: &Change[int]{Seen: 2, New: 9}}, want: ErrInvalid},
		{name: "invalid actor", spaceID: testSpaceID, actor: Actor{Kind: "robot"}, edit: Edit{Priority: &Change[int]{Seen: 2, New: 1}}, want: ErrInvalid},
		{name: "unknown space", spaceID: "work", actor: testActor, edit: Edit{Priority: &Change[int]{Seen: 2, New: 1}}, want: ErrUnknownSpace},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			current := createTask(t, service, NewTask{Title: "Mend the sock"})

			_, err := service.Update(context.Background(), tt.spaceID, tt.actor, current.ID, tt.edit)

			if !errors.Is(err, tt.want) {
				t.Errorf("Update() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUpdate_UnknownID_ErrNotFound(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)

	_, err := service.Update(context.Background(), testSpaceID, testActor, "nowhere", Edit{
		Priority: &Change[int]{Seen: 2, New: 1},
	})

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Update() = %v, want %v", err, ErrNotFound)
	}
}

func TestUpdate_Labels_DiffedAsSets(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	current := createTask(t, service, NewTask{Title: "Pack the bag", Labels: []string{"trip", "home"}})
	ctx := context.Background()

	got, err := service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
		Labels: &Change[[]string]{Seen: []string{"home", "trip", "home"}, New: []string{"trip", "urgent"}},
	})

	if err != nil {
		t.Fatalf("Update() = %v", err)
	}
	if labels := slices.Sorted(slices.Values(got.Labels)); !slices.Equal(labels, []string{"trip", "urgent"}) {
		t.Errorf("Update() labels = %v, want [trip urgent]", got.Labels)
	}
}

func TestUpdate_NothingChanges_TaskUnchanged(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	current := createTask(t, service, NewTask{Title: "Feed the cat", Labels: []string{"pets"}})

	got, err := service.Update(context.Background(), testSpaceID, testActor, current.ID, Edit{
		Title:  &Change[string]{Seen: current.Title, New: current.Title},
		Labels: &Change[[]string]{Seen: current.Labels, New: []string{"pets", "pets"}},
	})

	if err != nil {
		t.Fatalf("Update() = %v", err)
	}
	if got.ETag != current.ETag {
		t.Errorf("Update() etag = %q, want %q unchanged", got.ETag, current.ETag)
	}
}
