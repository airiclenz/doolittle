package task

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/doolittle/internal/space"
)

// createArea makes an area titled title and fails the test when that fails.
func createArea(t *testing.T, service *Service, title string) Task {
	t.Helper()
	created, err := service.CreateArea(context.Background(), testSpaceID, testActor, title)
	if err != nil {
		t.Fatalf("CreateArea(%q) = %v", title, err)
	}
	return created
}

// buriedArea makes an area and moves it below a plain task, so it is standing
// but no longer at the top of the tree, and returns it.
func buriedArea(t *testing.T, service *Service) Task {
	t.Helper()
	ctx := context.Background()
	holder := createTask(t, service, NewTask{Title: "Errands"})
	area := createArea(t, service, "Garden")
	if _, err := service.Move(ctx, testSpaceID, testActor, area.ID, holder.ID); err != nil {
		t.Fatalf("Move(%s) = %v", area.ID, err)
	}
	return area
}

func TestCreateArea_Title_StandingAtTopLevel(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)

	got, err := service.CreateArea(context.Background(), testSpaceID, testActor, "  Health  ")

	if err != nil {
		t.Fatalf("CreateArea() = %v", err)
	}
	if !got.IsStanding || got.ParentID != "" || got.Title != "Health" {
		t.Errorf("CreateArea() = standing %v parent %q title %q, want standing at the top titled %q",
			got.IsStanding, got.ParentID, got.Title, "Health")
	}
}

func TestCreateArea_Invalid_Refused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		spaceID string
		actor   Actor
		title   string
		want    error
	}{
		{name: "blank title", spaceID: testSpaceID, actor: testActor, title: " \t", want: ErrInvalid},
		{name: "invalid actor", spaceID: testSpaceID, actor: Actor{Kind: "robot"}, title: "Health", want: ErrInvalid},
		{name: "unknown space", spaceID: "work", actor: testActor, title: "Health", want: ErrUnknownSpace},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)

			_, err := service.CreateArea(context.Background(), tt.spaceID, tt.actor, tt.title)

			if !errors.Is(err, tt.want) {
				t.Errorf("CreateArea() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCreateProject_TopLevelAndUnderArea_LabelledProject(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		isInArea bool
	}{
		{name: "at the top", isInArea: false},
		{name: "under an area", isInArea: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			parent := ""
			if tt.isInArea {
				parent = createArea(t, service, "Home").ID
			}

			got, err := service.CreateProject(context.Background(), testSpaceID, testActor, NewTask{
				Parent: parent,
				Title:  "Renovate the kitchen",
				Labels: []string{"diy", ProjectLabel},
			})

			if err != nil {
				t.Fatalf("CreateProject() = %v", err)
			}
			if got.ParentID != parent || got.IsStanding {
				t.Errorf("CreateProject() = parent %q standing %v, want parent %q not standing",
					got.ParentID, got.IsStanding, parent)
			}
			want := []string{"diy", ProjectLabel}
			if !slices.Equal(slices.Sorted(slices.Values(got.Labels)), want) {
				t.Errorf("labels = %v, want %v", got.Labels, want)
			}
		})
	}
}

func TestCreateProject_ParentNotArea_Refused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		parent func(t *testing.T, service *Service) string
		want   error
	}{
		{
			name:   "the inbox",
			parent: func(*testing.T, *Service) string { return space.InboxID },
			want:   ErrInvalid,
		},
		{
			name: "a plain task",
			parent: func(t *testing.T, service *Service) string {
				return createTask(t, service, NewTask{Title: "Errands"}).ID
			},
			want: ErrInvalid,
		},
		{
			name:   "an area moved below a task",
			parent: func(t *testing.T, service *Service) string { return buriedArea(t, service).ID },
			want:   ErrInvalid,
		},
		{
			name:   "an unknown task",
			parent: func(*testing.T, *Service) string { return "nowhere" },
			want:   ErrNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			parent := tt.parent(t, service)

			_, err := service.CreateProject(context.Background(), testSpaceID, testActor, NewTask{
				Parent: parent,
				Title:  "Renovate the kitchen",
			})

			if !errors.Is(err, tt.want) {
				t.Errorf("CreateProject(parent %s) = %v, want %v", parent, err, tt.want)
			}
		})
	}
}

func TestRetireArea_Empty_DroppedNotStanding(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	area := createArea(t, service, "Garden")
	done := createTask(t, service, NewTask{Title: "Mow the lawn", Parent: area.ID})
	if _, _, err := service.Complete(context.Background(), testSpaceID, testActor, done.ID); err != nil {
		t.Fatalf("Complete(%s) = %v", done.ID, err)
	}

	got, err := service.RetireArea(context.Background(), testSpaceID, testActor, area.ID, "Moved out")

	if err != nil {
		t.Fatalf("RetireArea() = %v", err)
	}
	if got.IsStanding || got.Category != "dropped" || got.Reason != "Moved out" {
		t.Errorf("RetireArea() = standing %v category %q reason %q, want dropped with %q",
			got.IsStanding, got.Category, got.Reason, "Moved out")
	}
}

func TestRetireArea_OpenTaskBelow_RefusedAndUnchanged(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	area := createArea(t, service, "Garden")
	project := createTask(t, service, NewTask{Title: "Build a shed", Parent: area.ID})
	subtask := createTask(t, service, NewTask{Title: "Buy timber", Parent: project.ID})

	_, err := service.RetireArea(ctx, testSpaceID, testActor, area.ID, "")

	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), subtask.ID) {
		t.Errorf("RetireArea() = %v, want %v naming %s", err, ErrRefused, subtask.ID)
	}
	got, getErr := service.Get(ctx, testSpaceID, area.ID)
	if getErr != nil {
		t.Fatalf("Get(%s) = %v", area.ID, getErr)
	}
	if !got.IsStanding || !got.Closed.IsZero() {
		t.Errorf("area after refusal = standing %v closed %v, want standing and open",
			got.IsStanding, got.Closed)
	}
}

func TestRetireArea_NotArea_Refused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		id   func(t *testing.T, service *Service) string
		want error
	}{
		{
			name: "the inbox",
			id:   func(*testing.T, *Service) string { return space.InboxID },
			want: ErrRefused,
		},
		{
			name: "a plain task",
			id: func(t *testing.T, service *Service) string {
				return createTask(t, service, NewTask{Title: "Errands"}).ID
			},
			want: ErrRefused,
		},
		{
			name: "an area moved below a task",
			id:   func(t *testing.T, service *Service) string { return buriedArea(t, service).ID },
			want: ErrRefused,
		},
		{
			name: "an unknown task",
			id:   func(*testing.T, *Service) string { return "nowhere" },
			want: ErrNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			id := tt.id(t, service)

			_, err := service.RetireArea(context.Background(), testSpaceID, testActor, id, "")

			if !errors.Is(err, tt.want) {
				t.Errorf("RetireArea(%s) = %v, want %v", id, err, tt.want)
			}
		})
	}
}

func TestUpdate_StatusSomeday_LeavesReady(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	current := createTask(t, service, NewTask{Title: "Learn the cello"})

	_, err := service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
		Status: &Change[string]{Seen: current.Status, New: "someday"},
	})

	if err != nil {
		t.Fatalf("Update() = %v", err)
	}
	ready, err := service.Ready(ctx, testSpaceID)
	if err != nil {
		t.Fatalf("Ready() = %v", err)
	}
	if slices.ContainsFunc(ready, func(summary Summary) bool { return summary.ID == current.ID }) {
		t.Errorf("Ready() holds %s after its status became someday", current.ID)
	}
}
