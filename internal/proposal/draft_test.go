package proposal

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/airiclenz/doolittle/internal/task"
)

// testSpaceID is the space the tests' drafts propose changes to.
const testSpaceID = "home"

// titleEdit returns an edit that renames a task seen as "Old" to title.
func titleEdit(title string) task.Edit {
	return task.Edit{Title: &task.Change[string]{Seen: "Old", New: title}}
}

func TestCreate_Refs_NumberedInCallOrder(t *testing.T) {
	t.Parallel()
	draft := NewDraft(testSpaceID)

	var refs []string
	for _, title := range []string{"First", "Second", "Third"} {
		ref, err := draft.Create(task.NewTask{Title: title})
		if err != nil {
			t.Fatalf("Create(%q) = %v", title, err)
		}
		refs = append(refs, ref)
	}

	want := []string{"@new-1", "@new-2", "@new-3"}
	if !slices.Equal(refs, want) {
		t.Errorf("refs = %v, want %v", refs, want)
	}
}

func TestDraft_Record_NumbersChangesInOrder(t *testing.T) {
	t.Parallel()
	draft := NewDraft(testSpaceID)
	ref, err := draft.Create(task.NewTask{Title: "Pack"})
	if err != nil {
		t.Fatalf("Create = %v", err)
	}

	numbers := make([]int, 0, 8)
	records := []func() (int, error){
		func() (int, error) { return draft.Update("task-a", titleEdit("New")) },
		func() (int, error) { return draft.Move(ref, "", "task-b") },
		func() (int, error) { return draft.AddDependency("task-a", ref) },
		func() (int, error) { return draft.RemoveDependency("task-a", "task-c") },
		func() (int, error) { return draft.Complete("task-a", "open") },
		func() (int, error) { return draft.Drop("task-b", "open", "not needed") },
		func() (int, error) { return draft.Reopen("task-c", "done", "again") },
		func() (int, error) { return draft.Log(ref, "noted") },
	}
	for _, record := range records {
		number, err := record()
		if err != nil {
			t.Fatalf("record = %v", err)
		}
		numbers = append(numbers, number)
	}

	if want := []int{2, 3, 4, 5, 6, 7, 8, 9}; !slices.Equal(numbers, want) {
		t.Errorf("numbers = %v, want %v", numbers, want)
	}
	wantOps := []Op{
		OpCreate, OpUpdate, OpMove, OpAddDependency, OpRemoveDependency,
		OpComplete, OpDrop, OpReopen, OpLog,
	}
	for i, change := range draft.Changes() {
		if change.Number != i+1 || change.Op != wantOps[i] || change.Outcome.State != StatePending {
			t.Errorf("change %d = %d %s %s, want %d %s pending",
				i, change.Number, change.Op, change.Outcome.State, i+1, wantOps[i])
		}
	}
}

func TestDraft_UnissuedRef_Refused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		record func(draft *Draft) error
	}{
		{"update task", func(draft *Draft) error {
			_, err := draft.Update("@new-2", titleEdit("New"))
			return err
		}},
		{"move task", func(draft *Draft) error {
			_, err := draft.Move("@new-2", "", "task-a")
			return err
		}},
		{"move parent", func(draft *Draft) error {
			_, err := draft.Move("task-a", "", "@new-2")
			return err
		}},
		{"move seen parent", func(draft *Draft) error {
			_, err := draft.Move("task-a", "@new-2", "")
			return err
		}},
		{"add dependency dep", func(draft *Draft) error {
			_, err := draft.AddDependency("task-a", "@new-2")
			return err
		}},
		{"remove dependency task", func(draft *Draft) error {
			_, err := draft.RemoveDependency("@new-2", "task-a")
			return err
		}},
		{"complete", func(draft *Draft) error {
			_, err := draft.Complete("@new-2", "open")
			return err
		}},
		{"drop", func(draft *Draft) error {
			_, err := draft.Drop("@new-2", "open", "")
			return err
		}},
		{"reopen", func(draft *Draft) error {
			_, err := draft.Reopen("@new-2", "done", "")
			return err
		}},
		{"log", func(draft *Draft) error {
			_, err := draft.Log("@new-2", "noted")
			return err
		}},
		{"zero ref", func(draft *Draft) error {
			_, err := draft.Log("@new-0", "noted")
			return err
		}},
		{"padded ref", func(draft *Draft) error {
			_, err := draft.Log("@new-01", "noted")
			return err
		}},
		{"other ref form", func(draft *Draft) error {
			_, err := draft.Log("@task-a", "noted")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			draft := NewDraft(testSpaceID)
			if _, err := draft.Create(task.NewTask{Title: "Pack"}); err != nil {
				t.Fatalf("Create = %v", err)
			}

			err := tt.record(draft)

			if !errors.Is(err, task.ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
			if got := len(draft.Changes()); got != 1 {
				t.Errorf("len(Changes) = %d, want 1", got)
			}
		})
	}
}

func TestCreate_ParentRef_CheckedAgainstIssuedRefs(t *testing.T) {
	t.Parallel()
	draft := NewDraft(testSpaceID)
	if _, err := draft.Create(task.NewTask{Title: "Trip"}); err != nil {
		t.Fatalf("Create(Trip) = %v", err)
	}

	_, issuedErr := draft.Create(task.NewTask{Parent: "@new-1", Title: "Pack"})
	_, unissuedErr := draft.Create(task.NewTask{Parent: "@new-3", Title: "Book"})

	if issuedErr != nil {
		t.Errorf("Create under @new-1 = %v, want nil", issuedErr)
	}
	if !errors.Is(unissuedErr, task.ErrInvalid) {
		t.Errorf("Create under @new-3 = %v, want ErrInvalid", unissuedErr)
	}
	changes := draft.Changes()
	if len(changes) != 2 || changes[1].Create.Parent != "@new-1" {
		t.Errorf("changes = %+v, want the create under @new-1 last", changes)
	}
}

func TestCreate_UnissuedParentRef_IssuesNoRef(t *testing.T) {
	t.Parallel()
	draft := NewDraft(testSpaceID)
	if _, err := draft.Create(task.NewTask{Parent: "@new-2", Title: "Pack"}); err == nil {
		t.Fatalf("Create under unissued @new-2 = nil, want ErrInvalid")
	}

	ref, err := draft.Create(task.NewTask{Title: "Trip"})

	if err != nil || ref != "@new-1" {
		t.Errorf("Create = %q, %v, want @new-1", ref, err)
	}
}

func TestDraft_IDWithoutMarker_TakenAsTaskID(t *testing.T) {
	t.Parallel()
	draft := NewDraft(testSpaceID)

	_, err := draft.AddDependency("new-2", "new-3")

	if err != nil {
		t.Fatalf("AddDependency(new-2, new-3) = %v, want nil", err)
	}
	change := draft.Changes()[0]
	if change.Task != "new-2" || change.Dep != "new-3" {
		t.Errorf("change = %+v, want task new-2 and dep new-3", change)
	}
}

func TestUpdate_InvalidEdit_Refused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit task.Edit
	}{
		{"no field", task.Edit{}},
		{"blank title", titleEdit("  ")},
		{"notes holding a log", task.Edit{
			Notes: &task.Change[string]{New: "text\n\n## Log\n\nentry"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			draft := NewDraft(testSpaceID)

			_, err := draft.Update("task-a", tt.edit)

			if !errors.Is(err, task.ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
			if got := len(draft.Changes()); got != 0 {
				t.Errorf("len(Changes) = %d, want 0", got)
			}
		})
	}
}

func TestDraft_ConcurrentRecords_KeepEveryChangeOnce(t *testing.T) {
	t.Parallel()
	const recorders = 16
	draft := NewDraft(testSpaceID)

	var group sync.WaitGroup
	for i := range recorders {
		group.Go(func() {
			title := "Task " + strconv.Itoa(i)
			if _, err := draft.Create(task.NewTask{Title: title}); err != nil {
				t.Errorf("Create(%q) = %v", title, err)
			}
			if _, err := draft.Log("task-a", title); err != nil {
				t.Errorf("Log(%q) = %v", title, err)
			}
		})
	}
	group.Wait()

	changes := draft.Changes()
	if len(changes) != 2*recorders {
		t.Fatalf("len(Changes) = %d, want %d", len(changes), 2*recorders)
	}
	titles := make(map[string]int)
	for i, change := range changes {
		if change.Number != i+1 {
			t.Errorf("change %d has number %d", i, change.Number)
		}
		if change.Op == OpCreate {
			titles[change.Create.Title]++
		} else {
			titles[change.Text]++
		}
	}
	for title, count := range titles {
		if count != 2 {
			t.Errorf("%q recorded %d times, want 2", title, count)
		}
	}
	if len(titles) != recorders {
		t.Errorf("distinct titles = %d, want %d", len(titles), recorders)
	}
}

func TestChanges_ReturnsCopy(t *testing.T) {
	t.Parallel()
	draft := NewDraft(testSpaceID)
	if _, err := draft.Log("task-a", "noted"); err != nil {
		t.Fatalf("Log = %v", err)
	}

	draft.Changes()[0].Text = "changed"

	if got := draft.Changes()[0].Text; got != "noted" {
		t.Errorf("Text = %q, want noted", got)
	}
}

func TestDraftFrom_BareContext_False(t *testing.T) {
	t.Parallel()

	draft, ok := DraftFrom(context.Background())

	if ok || draft != nil {
		t.Errorf("DraftFrom = %v, %t, want nil, false", draft, ok)
	}
}

func TestDraftFrom_WithDraft_SameDraft(t *testing.T) {
	t.Parallel()
	draft := NewDraft(testSpaceID)

	got, ok := DraftFrom(WithDraft(context.Background(), draft))

	if !ok || got != draft {
		t.Errorf("DraftFrom = %p, %t, want %p, true", got, ok, draft)
	}
}
