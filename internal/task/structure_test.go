package task

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/doolittle/internal/space"
)

func TestMove_OutOfInbox_ToTopAndUnderTask(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		isTopLevel bool
	}{
		{name: "to the top", isTopLevel: true},
		{name: "under another task", isTopLevel: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			current := createTask(t, service, NewTask{Title: "Paint the fence"})
			parent := ""
			if !tt.isTopLevel {
				parent = createTask(t, service, NewTask{Title: "Garden"}).ID
			}

			moved, err := service.Move(context.Background(), testSpaceID, testActor, current.ID, parent)

			if err != nil {
				t.Fatalf("Move() = %v", err)
			}
			if moved.ID != current.ID || moved.ParentID != parent {
				t.Errorf("Move() = id %q parent %q, want %q under %q",
					moved.ID, moved.ParentID, current.ID, parent)
			}
		})
	}
}

func TestMove_WithSubtask_SubtaskMovesAlong(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	current := createTask(t, service, NewTask{Title: "Plan the trip"})
	subtask := createTask(t, service, NewTask{Title: "Book the train", Parent: current.ID})

	if _, err := service.Move(ctx, testSpaceID, testActor, current.ID, ""); err != nil {
		t.Fatalf("Move() = %v", err)
	}
	got, err := service.Get(ctx, testSpaceID, subtask.ID)

	if err != nil {
		t.Fatalf("Get(%s) = %v", subtask.ID, err)
	}
	if got.ParentID != current.ID {
		t.Errorf("subtask parent = %q, want %q", got.ParentID, current.ID)
	}
}

func TestRemove_Task_GoneAfterwards(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	current := createTask(t, service, NewTask{Title: "Return the drill"})

	err := service.Remove(ctx, testSpaceID, testActor, current.ID)

	if err != nil {
		t.Fatalf("Remove() = %v", err)
	}
	if _, err := service.Get(ctx, testSpaceID, current.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get() after Remove() = %v, want %v", err, ErrNotFound)
	}
}

func TestRemove_DependedOn_ErrRefusedNamingDependent(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	dependency := createTask(t, service, NewTask{Title: "Buy paint"})
	dependent := createTask(t, service, NewTask{Title: "Paint the wall"})
	if _, err := service.AddDependency(ctx, testSpaceID, testActor, dependent.ID, dependency.ID); err != nil {
		t.Fatalf("AddDependency() = %v", err)
	}

	err := service.Remove(ctx, testSpaceID, testActor, dependency.ID)

	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), dependent.ID) {
		t.Errorf("Remove() = %v, want %v naming %s", err, ErrRefused, dependent.ID)
	}
}

func TestDependency_AddThenRemove(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	dependency := createTask(t, service, NewTask{Title: "Buy flour"})
	current := createTask(t, service, NewTask{Title: "Bake bread"})

	added, addErr := service.AddDependency(ctx, testSpaceID, testActor, current.ID, dependency.ID)
	removed, removeErr := service.RemoveDependency(ctx, testSpaceID, testActor, current.ID, dependency.ID)

	if addErr != nil || removeErr != nil {
		t.Fatalf("AddDependency() = %v, RemoveDependency() = %v", addErr, removeErr)
	}
	if !slices.Equal(added.Deps, []string{dependency.ID}) {
		t.Errorf("AddDependency() deps = %v, want [%s]", added.Deps, dependency.ID)
	}
	if len(removed.Deps) != 0 {
		t.Errorf("RemoveDependency() deps = %v, want none", removed.Deps)
	}
}

func TestStructure_Refusals(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tests := []struct {
		name string
		act  func(t *testing.T, service *Service, id string) error
		want error
	}{
		{
			name: "move inbox",
			act: func(_ *testing.T, service *Service, _ string) error {
				_, err := service.Move(ctx, testSpaceID, testActor, space.InboxID, "")
				return err
			},
			want: ErrRefused,
		},
		{
			name: "remove inbox",
			act: func(_ *testing.T, service *Service, _ string) error {
				return service.Remove(ctx, testSpaceID, testActor, space.InboxID)
			},
			want: ErrRefused,
		},
		{
			name: "remove task with subtask",
			act: func(t *testing.T, service *Service, id string) error {
				createTask(t, service, NewTask{Title: "Sand the door", Parent: id})
				return service.Remove(ctx, testSpaceID, testActor, id)
			},
			want: ErrRefused,
		},
		{
			name: "move under itself",
			act: func(_ *testing.T, service *Service, id string) error {
				_, err := service.Move(ctx, testSpaceID, testActor, id, id)
				return err
			},
			want: ErrRefused,
		},
		{
			name: "move under own subtask",
			act: func(t *testing.T, service *Service, id string) error {
				subtask := createTask(t, service, NewTask{Title: "Sand the door", Parent: id})
				_, err := service.Move(ctx, testSpaceID, testActor, id, subtask.ID)
				return err
			},
			want: ErrRefused,
		},
		{
			name: "move under unknown parent",
			act: func(_ *testing.T, service *Service, id string) error {
				_, err := service.Move(ctx, testSpaceID, testActor, id, "nowhere")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "remove unknown id",
			act: func(_ *testing.T, service *Service, _ string) error {
				return service.Remove(ctx, testSpaceID, testActor, "nowhere")
			},
			want: ErrNotFound,
		},
		{
			name: "dependency on itself",
			act: func(_ *testing.T, service *Service, id string) error {
				_, err := service.AddDependency(ctx, testSpaceID, testActor, id, id)
				return err
			},
			want: ErrRefused,
		},
		{
			name: "dependency cycle",
			act: func(t *testing.T, service *Service, id string) error {
				other := createTask(t, service, NewTask{Title: "Buy sandpaper"})
				if _, err := service.AddDependency(ctx, testSpaceID, testActor, id, other.ID); err != nil {
					t.Fatalf("AddDependency() = %v", err)
				}
				_, err := service.AddDependency(ctx, testSpaceID, testActor, other.ID, id)
				return err
			},
			want: ErrRefused,
		},
		{
			name: "add unknown dependency",
			act: func(_ *testing.T, service *Service, id string) error {
				_, err := service.AddDependency(ctx, testSpaceID, testActor, id, "nowhere")
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "remove absent dependency",
			act: func(t *testing.T, service *Service, id string) error {
				other := createTask(t, service, NewTask{Title: "Buy sandpaper"})
				_, err := service.RemoveDependency(ctx, testSpaceID, testActor, id, other.ID)
				return err
			},
			want: ErrNotFound,
		},
		{
			name: "move by invalid actor",
			act: func(_ *testing.T, service *Service, id string) error {
				_, err := service.Move(ctx, testSpaceID, Actor{Kind: "robot"}, id, "")
				return err
			},
			want: ErrInvalid,
		},
		{
			name: "dependency in unknown space",
			act: func(_ *testing.T, service *Service, id string) error {
				_, err := service.AddDependency(ctx, "work", testActor, id, space.InboxID)
				return err
			},
			want: ErrUnknownSpace,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, _ := newService(t)
			current := createTask(t, service, NewTask{Title: "Fix the door"})

			err := tt.act(t, service, current.ID)

			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
