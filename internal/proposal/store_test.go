package proposal

import (
	"bytes"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/airiclenz/doolittle/internal/task"
)

// otherSpaceID is a second space, whose proposals the tests keep apart.
const otherSpaceID = "work"

// logProposal returns a proposal to spaceID holding one Log change with text.
func logProposal(spaceID string, text string) Proposal {
	return Proposal{
		SpaceID: spaceID,
		Kind:    "capture",
		Summary: text,
		Changes: []Change{{Number: 1, Op: OpLog, Task: "task-a", Text: text}},
	}
}

// listIDs returns the ids of proposals, in order.
func listIDs(proposals []Proposal) []string {
	ids := make([]string, 0, len(proposals))
	for _, proposal := range proposals {
		ids = append(ids, proposal.ID)
	}
	return ids
}

func TestStore_Add_AssignsIDsCreatedAndPendingOutcomes(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)
	stale := logProposal(testSpaceID, "first")
	stale.Changes[0].Outcome = Outcome{State: StateApplied, TaskID: "task-a"}

	first := store.Add(stale)
	second := store.Add(logProposal(testSpaceID, "second"))

	if first.ID != "p1" || second.ID != "p2" {
		t.Errorf("ids = %q, %q, want %q, %q", first.ID, second.ID, "p1", "p2")
	}
	if first.Created.IsZero() {
		t.Error("Created is zero, want the time of Add")
	}
	if got := first.Changes[0].Outcome; got.State != StatePending || got.TaskID != "" {
		t.Errorf("outcome = %+v, want a bare %q outcome", got, StatePending)
	}
	if stale.Changes[0].Outcome.State != StateApplied {
		t.Error("Add changed the caller's changes")
	}
}

func TestStore_List_OnlyTheSpaceOldestFirst(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)
	store.Add(logProposal(testSpaceID, "a"))
	store.Add(logProposal(otherSpaceID, "b"))
	store.Add(logProposal(testSpaceID, "c"))

	listed := store.List(testSpaceID)

	if got, want := strings.Join(listIDs(listed), ","), "p1,p3"; got != want {
		t.Errorf("List(%q) ids = %s, want %s", testSpaceID, got, want)
	}
}

func TestStore_List_NoProposals_EmptyNotNil(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)

	listed := store.List(testSpaceID)

	if listed == nil || len(listed) != 0 {
		t.Errorf("List = %#v, want an empty, non-nil list", listed)
	}
}

func TestStore_Get_ReturnsACopy(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)
	added := store.Add(logProposal(testSpaceID, "a"))
	got, err := store.Get(added.ID)
	if err != nil {
		t.Fatalf("Get(%q) = %v", added.ID, err)
	}

	got.Summary = "changed"
	got.Changes[0].Outcome.State = StateApplied
	again, err := store.Get(added.ID)

	if err != nil {
		t.Fatalf("Get(%q) again = %v", added.ID, err)
	}
	if again.Summary != "a" || again.Changes[0].Outcome.State != StatePending {
		t.Errorf("stored proposal = %+v, want it unchanged by the caller's edit", again)
	}
}

func TestStore_UnknownID_ErrNotFound(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)
	store.Add(logProposal(testSpaceID, "a"))

	_, getErr := store.Get("p9")
	rejectErr := store.Reject("p9")

	if !errors.Is(getErr, ErrNotFound) {
		t.Errorf("Get(unknown) = %v, want %v", getErr, ErrNotFound)
	}
	if !errors.Is(rejectErr, ErrNotFound) {
		t.Errorf("Reject(unknown) = %v, want %v", rejectErr, ErrNotFound)
	}
}

func TestStore_Reject_RemovesOnlyThatProposal(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)
	first := store.Add(logProposal(testSpaceID, "a"))
	store.Add(logProposal(testSpaceID, "b"))

	err := store.Reject(first.ID)

	if err != nil {
		t.Fatalf("Reject(%q) = %v", first.ID, err)
	}
	if _, err := store.Get(first.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(rejected) = %v, want %v", err, ErrNotFound)
	}
	if got := strings.Join(listIDs(store.List(testSpaceID)), ","); got != "p2" {
		t.Errorf("ids after Reject = %s, want p2", got)
	}
}

func TestStore_Add_PastTheCap_DropsTheOldestAndLogs(t *testing.T) {
	t.Parallel()
	var logged bytes.Buffer
	store := NewStore(slog.New(slog.NewTextHandler(&logged, nil)))
	for i := range maxPending {
		store.Add(logProposal(testSpaceID, strconv.Itoa(i)))
	}

	newest := store.Add(logProposal(testSpaceID, "one more"))

	listed := store.List(testSpaceID)
	if len(listed) != maxPending {
		t.Fatalf("the store holds %d proposals, want %d", len(listed), maxPending)
	}
	if listed[0].ID != "p2" || listed[len(listed)-1].ID != newest.ID {
		t.Errorf("held ids run %s..%s, want p2..%s", listed[0].ID, listed[len(listed)-1].ID, newest.ID)
	}
	line := logged.String()
	if !strings.Contains(line, "level=WARN") || !strings.Contains(line, "proposal=p1") {
		t.Errorf("log = %q, want a Warn line naming p1", line)
	}
}

func TestStore_ConcurrentUse_IDsStayUnique(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)
	const writers = 8

	var wait sync.WaitGroup
	for range writers {
		wait.Go(func() {
			added := store.Add(logProposal(testSpaceID, "a"))
			store.List(testSpaceID)
			if _, err := store.Get(added.ID); err != nil {
				t.Errorf("Get(%q) = %v", added.ID, err)
			}
		})
	}
	wait.Wait()

	seen := make(map[string]bool)
	for _, proposal := range store.List(testSpaceID) {
		seen[proposal.ID] = true
	}
	if len(seen) != writers {
		t.Errorf("%d distinct ids, want %d", len(seen), writers)
	}
}

func TestStore_AcceptedBy_ReturnedAsACopy(t *testing.T) {
	t.Parallel()
	store := NewStore(nil)
	proposal := logProposal(testSpaceID, "a")
	proposal.AcceptedBy = &task.Actor{Kind: task.ActorUser}
	added := store.Add(proposal)

	added.AcceptedBy.Name = "changed"
	got, err := store.Get(added.ID)

	if err != nil {
		t.Fatalf("Get(%q) = %v", added.ID, err)
	}
	if got.AcceptedBy.Name != "" {
		t.Errorf("stored AcceptedBy = %+v, want it unchanged", got.AcceptedBy)
	}
}
