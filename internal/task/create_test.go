package task

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
)

// testActor is the actor the create tests act as.
var testActor = Actor{Kind: ActorUser}

func TestCreate_NoParent_UnderInboxWithGeneratedID(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	priority := 1

	got, err := service.Create(context.Background(), testSpaceID, testActor, NewTask{
		Title:    "  Buy milk and eggs ",
		Notes:    "Semi-skimmed.",
		Priority: &priority,
		Labels:   []string{"errand"},
	})

	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	isAsSpecified := got.ID == "buy-milk-and" && got.ParentID == space.InboxID &&
		got.Title == "Buy milk and eggs" && got.Notes == "Semi-skimmed." &&
		got.Priority == priority && slices.Equal(got.Labels, []string{"errand"}) &&
		got.ETag != ""
	if !isAsSpecified {
		t.Errorf("Create() = %+v, want buy-milk-and under the inbox as specified", got)
	}
}

func TestCreate_SameTitleTwice_SecondTakesSuffix(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	spec := NewTask{Title: "Water the plants"}
	if _, err := service.Create(ctx, testSpaceID, testActor, spec); err != nil {
		t.Fatalf("first Create() = %v", err)
	}

	got, err := service.Create(ctx, testSpaceID, testActor, spec)

	if err != nil {
		t.Fatalf("second Create() = %v", err)
	}
	if got.ID != "water-the-plants-2" {
		t.Errorf("second Create() id = %q, want water-the-plants-2", got.ID)
	}
}

func TestCreate_IDTakenByClosedIssue_SkipsIt(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	ctx := context.Background()
	createIssue(t, data, store.NewIssue{ID: "call-mum", Title: "Call mum"})
	if _, err := data.CloseIssue(ctx, "call-mum", "Completed", store.CloseOptions{}); err != nil {
		t.Fatalf("CloseIssue() = %v", err)
	}

	got, err := service.Create(ctx, testSpaceID, testActor, NewTask{Title: "Call mum"})

	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if got.ID != "call-mum-2" {
		t.Errorf("Create() id = %q, want call-mum-2", got.ID)
	}
}

func TestCreate_NoUsableWord_FallbackIDs(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	if _, err := service.Create(ctx, testSpaceID, testActor, NewTask{Title: "!!!"}); err != nil {
		t.Fatalf("first Create() = %v", err)
	}

	got, err := service.Create(ctx, testSpaceID, testActor, NewTask{Title: "???"})

	if err != nil {
		t.Fatalf("second Create() = %v", err)
	}
	if got.ID != "task-2" {
		t.Errorf("second Create() id = %q, want task-2", got.ID)
	}
}

func TestCreate_ExplicitParent_UnderIt(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	createIssue(t, data, store.NewIssue{ID: "garden", Title: "Garden", IsStanding: true})

	got, err := service.Create(context.Background(), testSpaceID, testActor, NewTask{
		Parent: "garden",
		Title:  "Mow the lawn",
	})

	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if got.ParentID != "garden" {
		t.Errorf("Create() parent = %q, want garden", got.ParentID)
	}
}

func TestCreate_NotesHoldingLogHeading_RefusedAndNothingWritten(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		notes string
	}{
		{name: "outside a fence", notes: "Steps.\n\n## Log\n\n- forged\n"},
		{name: "inside a fence left open", notes: "Steps.\n\n```\n## Log\n- forged\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, data := newService(t)

			_, err := service.Create(context.Background(), testSpaceID, testActor, NewTask{
				Title: "Write the guide",
				Notes: tt.notes,
			})

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Create() = %v, want ErrInvalid", err)
			}
			isTaken, err := data.IDTaken(context.Background(), "write-the-guide")
			if err != nil {
				t.Fatalf("IDTaken() = %v", err)
			}
			if isTaken {
				t.Error("Create() wrote the task, want nothing written")
			}
		})
	}
}

func TestCreate_NotesHoldingLogHeadingInFence_Accepted(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	notes := "Steps.\n\n```\n## Log\n```"

	got, err := service.Create(context.Background(), testSpaceID, testActor, NewTask{
		Title: "Write the guide",
		Notes: notes,
	})

	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if got.Notes != notes {
		t.Errorf("Create() notes = %q, want %q", got.Notes, notes)
	}
}

func TestCreate_Refusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		spaceID string
		actor   Actor
		spec    NewTask
		want    error
	}{
		{name: "empty title", spaceID: testSpaceID, actor: testActor, spec: NewTask{Title: ""}, want: ErrInvalid},
		{name: "blank title", spaceID: testSpaceID, actor: testActor, spec: NewTask{Title: " \t"}, want: ErrInvalid},
		{name: "invalid actor", spaceID: testSpaceID, actor: Actor{Kind: "robot"}, spec: NewTask{Title: "Fly"}, want: ErrInvalid},
		{name: "unknown parent", spaceID: testSpaceID, actor: testActor, spec: NewTask{Parent: "nowhere", Title: "Fly"}, want: ErrNotFound},
		{name: "unknown space", spaceID: "work", actor: testActor, spec: NewTask{Title: "Fly"}, want: ErrUnknownSpace},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)

			_, err := service.Create(context.Background(), tt.spaceID, tt.actor, tt.spec)

			if !errors.Is(err, tt.want) {
				t.Errorf("Create() = %v, want %v", err, tt.want)
			}
		})
	}
}
