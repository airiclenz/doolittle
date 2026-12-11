package task

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// createProject makes a project titled title below parent, "" for the top of
// the tree, and fails the test when that fails.
func createProject(t *testing.T, service *Service, parent, title string) Task {
	t.Helper()
	created, err := service.CreateProject(
		context.Background(),
		testSpaceID,
		testActor,
		NewTask{Parent: parent, Title: title},
	)
	if err != nil {
		t.Fatalf("CreateProject(%q) = %v", title, err)
	}
	return created
}

func TestProjects_AreasAndUnfiled_OpenProjectsInTreeOrder(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	ctx := context.Background()
	home := createArea(t, service, "Home")
	work := createArea(t, service, "Work")
	retired := createArea(t, service, "Old flat")
	kitchen := createProject(t, service, home.ID, "Renovate the kitchen")
	createTask(t, service, NewTask{Parent: home.ID, Title: "Water the plants"})
	fence := createProject(t, service, home.ID, "Paint the fence")
	if _, _, err := service.Complete(ctx, testSpaceID, testActor, fence.ID); err != nil {
		t.Fatalf("Complete(%s) = %v", fence.ID, err)
	}
	if _, err := service.RetireArea(ctx, testSpaceID, testActor, retired.ID, ""); err != nil {
		t.Fatalf("RetireArea(%s) = %v", retired.ID, err)
	}
	hiring := createTask(t, service, NewTask{Parent: work.ID, Title: "Hiring"})
	nested := createTask(t, service, NewTask{
		Parent: hiring.ID,
		Title:  "Hire a designer",
		Labels: []string{ProjectLabel},
	})
	unfiled := createProject(t, service, "", "Learn Spanish")

	got, err := service.Projects(ctx, testSpaceID)

	if err != nil {
		t.Fatalf("Projects() = %v", err)
	}
	areas := make([]string, 0, len(got.Areas))
	for _, area := range got.Areas {
		areas = append(areas, area.Area.ID)
	}
	if want := []string{home.ID, work.ID}; !slices.Equal(areas, want) {
		t.Fatalf("areas = %v, want %v", areas, want)
	}
	if ids, want := summaryIDs(got.Areas[0].Projects), []string{kitchen.ID}; !slices.Equal(ids, want) {
		t.Errorf("projects of %s = %v, want %v", home.ID, ids, want)
	}
	if ids, want := summaryIDs(got.Areas[1].Projects), []string{nested.ID}; !slices.Equal(ids, want) {
		t.Errorf("projects of %s = %v, want %v", work.ID, ids, want)
	}
	if ids, want := summaryIDs(got.Unfiled), []string{unfiled.ID}; !slices.Equal(ids, want) {
		t.Errorf("unfiled = %v, want %v", ids, want)
	}
}

func TestProjects_BuriedArea_ItsProjectsUnfiled(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)
	area := buriedArea(t, service)
	project := createTask(t, service, NewTask{
		Parent: area.ID,
		Title:  "Plant an apple tree",
		Labels: []string{ProjectLabel},
	})

	got, err := service.Projects(context.Background(), testSpaceID)

	if err != nil {
		t.Fatalf("Projects() = %v", err)
	}
	if len(got.Areas) != 0 {
		t.Errorf("areas = %+v, want none", got.Areas)
	}
	if ids, want := summaryIDs(got.Unfiled), []string{project.ID}; !slices.Equal(ids, want) {
		t.Errorf("unfiled = %v, want %v", ids, want)
	}
}

func TestProjects_UnknownSpace_FailsWithErrUnknownSpace(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)

	_, err := service.Projects(context.Background(), "no-such-space")

	if !errors.Is(err, ErrUnknownSpace) {
		t.Errorf("Projects() = %v, want %v", err, ErrUnknownSpace)
	}
}
