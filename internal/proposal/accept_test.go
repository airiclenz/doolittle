package proposal

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
)

// userActor is the actor who accepts, and who edits tasks behind the AI's
// back, in these tests.
var userActor = task.Actor{Kind: task.ActorUser, Name: "phone"}

// newSpace opens a fresh space under t.TempDir() and returns a Service over it
// and the space's store, for reading Log entries. It skips the test when git
// is not installed and closes the space when the test ends.
func newSpace(t *testing.T) (*task.Service, *store.Store) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	set, err := space.OpenAll(
		context.Background(),
		[]space.Config{{ID: testSpaceID, Path: t.TempDir()}},
	)
	if err != nil {
		t.Fatalf("OpenAll() = %v", err)
	}
	t.Cleanup(func() {
		if err := set.Close(); err != nil {
			t.Errorf("Close() = %v", err)
		}
	})
	opened, err := set.Get(testSpaceID)
	if err != nil {
		t.Fatalf("Get(%s) = %v", testSpaceID, err)
	}
	return task.New(set), opened.Store
}

// createTask creates a task titled title in the inbox as the user.
func createTask(t *testing.T, service *task.Service, title string) task.Task {
	t.Helper()
	created, err := service.Create(
		context.Background(),
		testSpaceID,
		userActor,
		task.NewTask{Title: title},
	)
	if err != nil {
		t.Fatalf("Create(%q) = %v", title, err)
	}
	return created
}

// getTask reads the task id names and fails the test when it cannot.
func getTask(t *testing.T, service *task.Service, id string) task.Task {
	t.Helper()
	current, err := service.Get(context.Background(), testSpaceID, id)
	if err != nil {
		t.Fatalf("Get(%s) = %v", id, err)
	}
	return current
}

// addProposal stores a proposal to the test space holding changes, numbered
// from 1 in order.
func addProposal(proposals *Store, changes ...Change) Proposal {
	for i := range changes {
		changes[i].Number = i + 1
	}
	return proposals.Add(Proposal{SpaceID: testSpaceID, Kind: "capture", Changes: changes})
}

// accept accepts the changes selected names of proposal as the user and fails
// the test when Accept fails.
func accept(
	t *testing.T,
	proposals *Store,
	service *task.Service,
	proposal Proposal,
	selected ...int,
) Proposal {
	t.Helper()
	accepted, err := proposals.Accept(context.Background(), service, proposal.ID, userActor, selected)
	if err != nil {
		t.Fatalf("Accept(%s) = %v", proposal.ID, err)
	}
	return accepted
}

// states returns the outcome state of every change of proposal, in order.
func states(proposal Proposal) []State {
	listed := make([]State, 0, len(proposal.Changes))
	for _, change := range proposal.Changes {
		listed = append(listed, change.Outcome.State)
	}
	return listed
}

func TestAccept_EveryOp_AllApplied(t *testing.T) {
	t.Parallel()
	service, _ := newSpace(t)
	proposals := NewStore(nil)
	first := createTask(t, service, "Paint the fence")
	second := createTask(t, service, "Buy paint")
	third := createTask(t, service, "Borrow a ladder")
	fourth := createTask(t, service, "Hire a painter")
	closed := createTask(t, service, "Sand the fence")
	if _, _, err := service.Complete(context.Background(), testSpaceID, userActor, closed.ID); err != nil {
		t.Fatalf("Complete(%s) = %v", closed.ID, err)
	}
	closed = getTask(t, service, closed.ID)
	proposal := addProposal(proposals,
		Change{Op: OpCreate, Create: &task.NewTask{Title: "Buy brushes"}},
		Change{Op: OpUpdate, Task: first.ID, Edit: &task.Edit{
			Title: &task.Change[string]{Seen: first.Title, New: "Paint the garden fence"},
		}},
		Change{Op: OpMove, Task: second.ID, SeenParent: second.ParentID, Parent: first.ID},
		Change{Op: OpAddDependency, Task: first.ID, Dep: third.ID},
		Change{Op: OpRemoveDependency, Task: first.ID, Dep: third.ID},
		Change{Op: OpComplete, Task: third.ID, SeenStatus: third.Status},
		Change{Op: OpDrop, Task: fourth.ID, SeenStatus: fourth.Status, Reason: "Doing it myself"},
		Change{Op: OpReopen, Task: closed.ID, SeenStatus: closed.Status, Reason: "Missed a spot"},
		Change{Op: OpLog, Task: first.ID, Text: "Paint bought."},
	)

	accepted := accept(t, proposals, service, proposal, 1, 2, 3, 4, 5, 6, 7, 8, 9)

	for _, change := range accepted.Changes {
		if change.Outcome.State != StateApplied || change.Outcome.TaskID == "" {
			t.Errorf("change %d (%s) outcome = %+v, want applied with a task id",
				change.Number, change.Op, change.Outcome)
		}
	}
	got := []string{
		getTask(t, service, first.ID).Title,
		getTask(t, service, second.ID).ParentID,
		getTask(t, service, third.ID).Category,
		getTask(t, service, fourth.ID).Category,
		getTask(t, service, closed.ID).Category,
	}
	want := []string{"Paint the garden fence", first.ID, "done", "dropped", "todo"}
	if !slices.Equal(got, want) {
		t.Errorf("title, parent and categories = %q, want %q", got, want)
	}
}

func TestAccept_Subset_OthersDeclined(t *testing.T) {
	t.Parallel()
	service, data := newSpace(t)
	proposals := NewStore(nil)
	current := createTask(t, service, "Paint the fence")
	proposal := addProposal(proposals,
		Change{Op: OpLog, Task: current.ID, Text: "First coat done."},
		Change{Op: OpLog, Task: current.ID, Text: "Second coat done."},
	)

	accepted := accept(t, proposals, service, proposal, 2)

	if got, want := states(accepted), []State{StateDeclined, StateApplied}; !slices.Equal(got, want) {
		t.Errorf("states = %v, want %v", got, want)
	}
	if body := issueBody(t, data, current.ID); strings.Contains(body, "First coat done.") {
		t.Errorf("declined Log entry written:\n%s", body)
	}
}

func TestAccept_TitleEditedMeanwhile_TitleStalePriorityApplied(t *testing.T) {
	t.Parallel()
	service, _ := newSpace(t)
	proposals := NewStore(nil)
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

	accepted := accept(t, proposals, service, proposal, 1, 2)

	stale := accepted.Changes[0].Outcome
	if stale.State != StateStale || !slices.Equal(stale.Fields, []string{task.FieldTitle}) ||
		stale.Current == nil || stale.Current.Title != "Buy bread" {
		t.Errorf("title change outcome = %+v, want stale on title with the current title", stale)
	}
	if state := accepted.Changes[1].Outcome.State; state != StateApplied {
		t.Errorf("priority change state = %s, want %s", state, StateApplied)
	}
	if written := getTask(t, service, current.ID); written.Title != "Buy bread" || written.Priority != 0 {
		t.Errorf("task = %q priority %d, want \"Buy bread\" priority 0", written.Title, written.Priority)
	}
}

func TestAccept_MovedMeanwhile_MoveStale(t *testing.T) {
	t.Parallel()
	service, _ := newSpace(t)
	proposals := NewStore(nil)
	proposedParent := createTask(t, service, "Garden")
	userParent := createTask(t, service, "House")
	current := createTask(t, service, "Paint the fence")
	proposal := addProposal(proposals,
		Change{Op: OpMove, Task: current.ID, SeenParent: current.ParentID, Parent: proposedParent.ID},
	)
	if _, err := service.Move(context.Background(), testSpaceID, userActor, current.ID, userParent.ID); err != nil {
		t.Fatalf("Move() = %v", err)
	}

	accepted := accept(t, proposals, service, proposal, 1)

	outcome := accepted.Changes[0].Outcome
	if outcome.State != StateStale || !slices.Equal(outcome.Fields, []string{fieldParent}) ||
		outcome.Current == nil || outcome.Current.ParentID != userParent.ID {
		t.Errorf("move outcome = %+v, want stale on parent under %s", outcome, userParent.ID)
	}
	if parent := getTask(t, service, current.ID).ParentID; parent != userParent.ID {
		t.Errorf("parent = %s, want %s", parent, userParent.ID)
	}
}

func TestAccept_ClosedMeanwhile_DropStale(t *testing.T) {
	t.Parallel()
	service, _ := newSpace(t)
	proposals := NewStore(nil)
	current := createTask(t, service, "Paint the fence")
	proposal := addProposal(proposals,
		Change{Op: OpDrop, Task: current.ID, SeenStatus: current.Status, Reason: "Not needed"},
	)
	if _, _, err := service.Complete(context.Background(), testSpaceID, userActor, current.ID); err != nil {
		t.Fatalf("Complete() = %v", err)
	}

	accepted := accept(t, proposals, service, proposal, 1)

	outcome := accepted.Changes[0].Outcome
	if outcome.State != StateStale || !slices.Equal(outcome.Fields, []string{task.FieldStatus}) {
		t.Errorf("drop outcome = %+v, want stale on status", outcome)
	}
	if category := getTask(t, service, current.ID).Category; category != "done" {
		t.Errorf("category = %s, want done", category)
	}
}

func TestAccept_CreateUnderRef_LandsUnderTheCreatedTask(t *testing.T) {
	t.Parallel()
	service, _ := newSpace(t)
	proposals := NewStore(nil)
	proposal := addProposal(proposals,
		Change{Op: OpCreate, Create: &task.NewTask{Title: "Plan the trip"}},
		Change{Op: OpCreate, Create: &task.NewTask{Parent: refPrefix + "1", Title: "Book flights"}},
	)

	accepted := accept(t, proposals, service, proposal, 1, 2)

	parentID := accepted.Changes[0].Outcome.TaskID
	child := getTask(t, service, accepted.Changes[1].Outcome.TaskID)
	if parentID == "" || child.ParentID != parentID {
		t.Errorf("child parent = %q, want the created task %q", child.ParentID, parentID)
	}
	if stored := proposal.Changes[1].Create.Parent; stored != refPrefix+"1" {
		t.Errorf("stored create parent = %q, want the ref kept", stored)
	}
}

func TestAccept_FailedCreate_DependentsSkippedLaterChangesRun(t *testing.T) {
	t.Parallel()
	service, _ := newSpace(t)
	proposals := NewStore(nil)
	current := createTask(t, service, "Paint the fence")
	proposal := addProposal(proposals,
		Change{Op: OpCreate, Create: &task.NewTask{Title: "  "}},
		Change{Op: OpCreate, Create: &task.NewTask{Parent: refPrefix + "1", Title: "Book flights"}},
		Change{Op: OpLog, Task: refPrefix + "1", Text: "Planned."},
		Change{Op: OpLog, Task: current.ID, Text: "First coat done."},
	)

	accepted := accept(t, proposals, service, proposal, 1, 2, 3, 4)

	want := []State{StateFailed, StateSkipped, StateSkipped, StateApplied}
	if got := states(accepted); !slices.Equal(got, want) {
		t.Errorf("states = %v, want %v", got, want)
	}
	if accepted.Changes[0].Outcome.Error == "" || accepted.Changes[1].Outcome.Error == "" {
		t.Errorf("failed and skipped outcomes carry no error: %+v", accepted.Changes[:2])
	}
}

func TestAccept_Twice_ErrNotFound(t *testing.T) {
	t.Parallel()
	service, _ := newSpace(t)
	proposals := NewStore(nil)
	current := createTask(t, service, "Paint the fence")
	proposal := addProposal(proposals, Change{Op: OpLog, Task: current.ID, Text: "First coat done."})
	accept(t, proposals, service, proposal, 1)

	_, err := proposals.Accept(context.Background(), service, proposal.ID, userActor, []int{1})

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("second Accept() = %v, want ErrNotFound", err)
	}
	if err := proposals.Reject(proposal.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Reject() after Accept = %v, want ErrNotFound", err)
	}
}

func TestAccept_Log_AuthoredByAIAcceptedByUser(t *testing.T) {
	t.Parallel()
	service, data := newSpace(t)
	proposals := NewStore(nil)
	current := createTask(t, service, "Paint the fence")
	proposal := addProposal(proposals, Change{Op: OpLog, Task: current.ID, Text: "First coat done."})

	accepted := accept(t, proposals, service, proposal, 1)

	if body := issueBody(t, data, current.ID); !strings.Contains(body, " ai: First coat done.") {
		t.Errorf("body holds no Log entry by ai:\n%s", body)
	}
	if accepted.AcceptedBy == nil || *accepted.AcceptedBy != userActor {
		t.Errorf("AcceptedBy = %v, want %v", accepted.AcceptedBy, userActor)
	}
}

func TestAccept_InvalidRequest_ErrInvalidProposalKept(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		accepting task.Actor
		selected  []int
	}{
		{"no change selected", userActor, nil},
		{"number zero", userActor, []int{0}},
		{"number past the last change", userActor, []int{1, 3}},
		{"invalid accepting actor", task.Actor{Kind: "robot"}, []int{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			proposals := NewStore(nil)
			proposal := addProposal(proposals,
				Change{Op: OpLog, Task: "task-a", Text: "First coat done."},
				Change{Op: OpLog, Task: "task-a", Text: "Second coat done."},
			)

			_, err := proposals.Accept(context.Background(), task.New(nil), proposal.ID, tt.accepting, tt.selected)

			if !errors.Is(err, task.ErrInvalid) {
				t.Errorf("Accept() = %v, want task.ErrInvalid", err)
			}
			if _, err := proposals.Get(proposal.ID); err != nil {
				t.Errorf("Get() after a refused Accept = %v, want the proposal kept", err)
			}
		})
	}
}

func TestAccept_UnknownID_ErrNotFound(t *testing.T) {
	t.Parallel()
	proposals := NewStore(nil)

	_, err := proposals.Accept(context.Background(), task.New(nil), "p9", userActor, []int{1})

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Accept() = %v, want ErrNotFound", err)
	}
}

// issueBody returns the stored body of the task id names, Log included.
func issueBody(t *testing.T, data *store.Store, id string) string {
	t.Helper()
	issue, err := data.Issue(context.Background(), id)
	if err != nil {
		t.Fatalf("Issue(%s) = %v", id, err)
	}
	return issue.Body
}
