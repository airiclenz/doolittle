package proposal

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/airiclenz/doolittle/internal/task"
)

// refMarker opens every ref. Generated task ids hold only a-z, 0-9 and
// hyphens and capcom refuses '@' in an id, so no task id can start with it.
const refMarker = "@"

// refPrefix opens the ref of a proposed new task: "@new-<n>" names the task the
// n-th create of the proposal makes.
const refPrefix = refMarker + "new-"

// Draft collects the changes one AI job proposes to one space, in the order
// the job records them. Its methods are safe for concurrent use. Each records
// a pending change and fails with an error matching task.ErrInvalid, recording
// nothing, when a task id it is given is a ref that names no create recorded
// before it: any string starting with "@" is taken as a ref, every other string
// as a task id.
type Draft struct {
	spaceID string

	mu      sync.Mutex
	changes []Change
	creates int
}

// NewDraft returns an empty draft of changes to the space spaceID.
func NewDraft(spaceID string) *Draft {
	return &Draft{spaceID: spaceID}
}

// SpaceID names the space the draft's changes apply to.
func (d *Draft) SpaceID() string {
	return d.spaceID
}

// Changes returns a copy of the changes recorded so far, in the order they
// were recorded. Their Create and Edit point to values the draft keeps; the
// caller must not modify them.
func (d *Draft) Changes() []Change {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.changes)
}

// Create records the creation of the task spec describes and returns its ref,
// "@new-1" for the draft's first create, "@new-2" for the second, and so on.
// spec.Parent may be the ref of an earlier create.
func (d *Draft) Create(spec task.NewTask) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.checkRefs(spec.Parent); err != nil {
		return "", err
	}
	d.creates++
	d.add(Change{Op: OpCreate, Create: &spec})
	return refPrefix + strconv.Itoa(d.creates), nil
}

// Update records edit to the task id names and returns the change's number. It
// also fails matching task.ErrInvalid for an edit task.Edit.Validate refuses.
func (d *Draft) Update(id string, edit task.Edit) (int, error) {
	if err := edit.Validate(); err != nil {
		return 0, err
	}
	return d.record(Change{Op: OpUpdate, Task: id, Edit: &edit}, id)
}

// Move records the move of the task id names from under seenParent, where the
// AI saw it, to under parent, "" for the top of the tree, and returns the
// change's number.
func (d *Draft) Move(id string, seenParent string, parent string) (int, error) {
	change := Change{Op: OpMove, Task: id, SeenParent: seenParent, Parent: parent}
	return d.record(change, id, seenParent, parent)
}

// AddDependency records that the task id names comes to depend on the task dep
// names and returns the change's number.
func (d *Draft) AddDependency(id string, dep string) (int, error) {
	return d.record(Change{Op: OpAddDependency, Task: id, Dep: dep}, id, dep)
}

// RemoveDependency records that the task id names stops depending on the task
// dep names and returns the change's number.
func (d *Draft) RemoveDependency(id string, dep string) (int, error) {
	return d.record(Change{Op: OpRemoveDependency, Task: id, Dep: dep}, id, dep)
}

// Complete records the completion of the task id names, seen with the status
// seenStatus, and returns the change's number.
func (d *Draft) Complete(id string, seenStatus string) (int, error) {
	return d.record(Change{Op: OpComplete, Task: id, SeenStatus: seenStatus}, id)
}

// Drop records dropping the task id names, seen with the status seenStatus,
// for reason and returns the change's number.
func (d *Draft) Drop(id string, seenStatus string, reason string) (int, error) {
	change := Change{Op: OpDrop, Task: id, SeenStatus: seenStatus, Reason: reason}
	return d.record(change, id)
}

// Reopen records reopening the task id names, seen with the status
// seenStatus, for reason and returns the change's number.
func (d *Draft) Reopen(id string, seenStatus string, reason string) (int, error) {
	change := Change{Op: OpReopen, Task: id, SeenStatus: seenStatus, Reason: reason}
	return d.record(change, id)
}

// Log records a Log entry holding text for the task id names and returns the
// change's number.
func (d *Draft) Log(id string, text string) (int, error) {
	return d.record(Change{Op: OpLog, Task: id, Text: text}, id)
}

// record adds change once every one of ids is a task id or an issued ref, and
// returns its number.
func (d *Draft) record(change Change, ids ...string) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.checkRefs(ids...); err != nil {
		return 0, err
	}
	return d.add(change), nil
}

// add appends change as a pending change and returns its number. The caller
// holds d.mu.
func (d *Draft) add(change Change) int {
	change.Number = len(d.changes) + 1
	change.Outcome = Outcome{State: StatePending}
	d.changes = append(d.changes, change)
	return change.Number
}

// checkRefs fails matching task.ErrInvalid when one of ids is a ref that names
// no create recorded so far. The caller holds d.mu.
func (d *Draft) checkRefs(ids ...string) error {
	for _, id := range ids {
		if !strings.HasPrefix(id, refMarker) {
			continue
		}
		if !d.isIssued(id) {
			return fmt.Errorf(
				"%w: %q names no task this proposal creates before it",
				task.ErrInvalid,
				id,
			)
		}
	}
	return nil
}

// isIssued reports whether ref is "@new-<n>", written as Create returns it,
// for an n Create has returned. The caller holds d.mu.
func (d *Draft) isIssued(ref string) bool {
	number, err := strconv.Atoi(strings.TrimPrefix(ref, refPrefix))
	if err != nil {
		return false
	}
	return number >= 1 && number <= d.creates && ref == refPrefix+strconv.Itoa(number)
}

// draftKey is the context key WithDraft stores a draft under.
type draftKey struct{}

// WithDraft returns a copy of ctx carrying draft, for the tools of the AI job
// that records into it.
func WithDraft(ctx context.Context, draft *Draft) context.Context {
	return context.WithValue(ctx, draftKey{}, draft)
}

// DraftFrom returns the draft ctx carries and true, or nil and false when it
// carries none.
func DraftFrom(ctx context.Context) (*Draft, bool) {
	draft, ok := ctx.Value(draftKey{}).(*Draft)
	return draft, ok && draft != nil
}
