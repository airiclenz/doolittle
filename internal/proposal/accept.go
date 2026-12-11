package proposal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/airiclenz/doolittle/internal/task"
)

// fieldParent names the parent of a task among a stale change's fields, beside
// the task.Field constants an update's conflict names.
const fieldParent = "parent"

// aiActor is the actor every accepted change is written as: the AI chose the
// change, the user only let it through.
var aiActor = task.Actor{Kind: task.ActorAI}

// Accept takes the pending proposal id names out of the store and runs the
// changes whose numbers selected holds, in the proposal's order, through
// service as the AI actor, and returns the proposal with one outcome per
// change and AcceptedBy set to accepting. A change selected leaves out is
// StateDeclined. A change naming the ref of a create that did not apply is
// StateSkipped. A change that would land over a value changed since the AI
// read it is StateStale, naming the changed fields and the task as it stands
// now: an update's edited fields that no longer hold their Seen value, a
// move's parent when the task no longer sits under SeenParent, and a
// completion's, drop's or reopen's status when it no longer is SeenStatus. A
// change the service refuses is StateFailed with the service's error text.
// Every other selected change is StateApplied with the id of the task it
// wrote; a change that does not apply never stops the ones after it.
//
// The proposal leaves the store before any change runs, so a second Accept or
// a Reject of it fails matching ErrNotFound. Once every selected change has
// run, Accept publishes EventAccepted with every change's outcome, without
// holding the store's lock: an Add or Reject meanwhile may publish first. Accept fails matching
// task.ErrInvalid, keeping the proposal and running nothing, for an invalid
// accepting actor, an empty selected or a number in it that names no change of
// the proposal, and matching ErrNotFound when the store does not hold id.
func (s *Store) Accept(
	ctx context.Context,
	service *task.Service,
	id string,
	accepting task.Actor,
	selected []int,
) (Proposal, error) {
	if err := accepting.Validate(); err != nil {
		return Proposal{}, err
	}
	if len(selected) == 0 {
		return Proposal{}, fmt.Errorf("%w: accept selects no change", task.ErrInvalid)
	}
	proposal, err := s.take(id, selected)
	if err != nil {
		return Proposal{}, err
	}

	run := &acceptance{
		ctx:     ctx,
		service: service,
		spaceID: proposal.SpaceID,
		created: make(map[string]string),
	}
	run.applyAll(proposal.Changes, selected)
	proposal.AcceptedBy = &accepting
	s.publish(EventAccepted, proposal)
	return proposal, nil
}

// take removes the proposal id names from the store and returns a copy of it,
// once every number in selected names one of its changes. It fails matching
// ErrNotFound for an id the store does not hold and matching task.ErrInvalid
// for a number naming no change, leaving the proposal stored.
func (s *Store) take(id string, selected []int) (Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.indexOf(id)
	if err != nil {
		return Proposal{}, err
	}

	proposal := s.proposals[index]
	for _, number := range selected {
		if !slices.ContainsFunc(proposal.Changes, func(change Change) bool {
			return change.Number == number
		}) {
			return Proposal{}, fmt.Errorf(
				"%w: proposal %s holds no change %d",
				task.ErrInvalid,
				id,
				number,
			)
		}
	}
	s.proposals = slices.Delete(s.proposals, index, index+1)
	return copyOf(proposal), nil
}

// acceptance runs the changes of one accepted proposal against one space and
// keeps the ids its applied creates returned, by their refs.
type acceptance struct {
	ctx     context.Context
	service *task.Service
	spaceID string
	created map[string]string
}

// applyAll sets the outcome of every change in changes, in order: declined
// when selected leaves it out, else what running it gave.
func (a *acceptance) applyAll(changes []Change, selected []int) {
	creates := 0
	for i := range changes {
		change := &changes[i]
		ref := ""
		if change.Op == OpCreate {
			creates++
			ref = refPrefix + strconv.Itoa(creates)
		}
		if !slices.Contains(selected, change.Number) {
			change.Outcome = Outcome{State: StateDeclined}
			continue
		}

		change.Outcome = a.apply(*change)
		if ref != "" && change.Outcome.State == StateApplied {
			a.created[ref] = change.Outcome.TaskID
		}
	}
}

// apply runs change, its refs first replaced by the ids their creates
// returned, and returns its outcome.
func (a *acceptance) apply(change Change) Outcome {
	change, err := a.resolve(change)
	if err != nil {
		return Outcome{State: StateSkipped, Error: err.Error()}
	}

	switch change.Op {
	case OpCreate:
		return a.create(change)
	case OpUpdate:
		return a.update(change)
	case OpMove:
		return a.unlessChanged(change.Task, fieldParent, change.SeenParent, parentOf,
			func(id string) (task.Task, error) {
				return a.service.Move(a.ctx, a.spaceID, aiActor, id, change.Parent)
			})
	case OpAddDependency:
		return outcomeOf(a.service.AddDependency(a.ctx, a.spaceID, aiActor, change.Task, change.Dep))
	case OpRemoveDependency:
		return outcomeOf(a.service.RemoveDependency(a.ctx, a.spaceID, aiActor, change.Task, change.Dep))
	case OpComplete, OpDrop, OpReopen:
		return a.unlessChanged(change.Task, task.FieldStatus, change.SeenStatus, statusOf,
			func(id string) (task.Task, error) {
				return a.changeStatus(change, id)
			})
	case OpLog:
		return outcomeOf(a.service.AddLogEntry(a.ctx, a.spaceID, aiActor, change.Task, change.Text))
	}
	return failedOutcome(fmt.Errorf("%w: unknown change op %q", task.ErrInvalid, change.Op))
}

// resolve returns change with every ref among its task ids replaced by the id
// its create returned, or an error naming the first ref whose create did not
// apply. The Create it returns is its own copy.
func (a *acceptance) resolve(change Change) (Change, error) {
	ids := []*string{&change.Task, &change.Parent, &change.SeenParent, &change.Dep}
	if change.Create != nil {
		spec := *change.Create
		change.Create = &spec
		ids = append(ids, &change.Create.Parent)
	}
	for _, id := range ids {
		if !strings.HasPrefix(*id, refMarker) {
			continue
		}
		created, ok := a.created[*id]
		if !ok {
			return Change{}, fmt.Errorf("%s names a task whose create did not apply", *id)
		}
		*id = created
	}
	return change, nil
}

// create runs an OpCreate change.
func (a *acceptance) create(change Change) Outcome {
	if change.Create == nil {
		return failedOutcome(fmt.Errorf("%w: create change describes no task", task.ErrInvalid))
	}
	return outcomeOf(a.service.Create(a.ctx, a.spaceID, aiActor, *change.Create))
}

// update runs an OpUpdate change; a conflict makes it stale with the fields
// that changed and the task as it stands.
func (a *acceptance) update(change Change) Outcome {
	if change.Edit == nil {
		return failedOutcome(fmt.Errorf("%w: update change holds no edit", task.ErrInvalid))
	}
	written, err := a.service.Update(a.ctx, a.spaceID, aiActor, change.Task, *change.Edit)
	var conflict *task.ConflictError
	if errors.As(err, &conflict) {
		current := conflict.Current
		return Outcome{State: StateStale, Fields: slices.Clone(conflict.Fields), Current: &current}
	}
	return outcomeOf(written, err)
}

// unlessChanged reads the task id names and, when value gives seen for it,
// runs write on its id; else the change is stale on field with the task as it
// stands.
func (a *acceptance) unlessChanged(
	id string,
	field string,
	seen string,
	value func(task.Task) string,
	write func(id string) (task.Task, error),
) Outcome {
	current, err := a.service.Get(a.ctx, a.spaceID, id)
	if err != nil {
		return failedOutcome(err)
	}
	if value(current) != seen {
		return Outcome{State: StateStale, Fields: []string{field}, Current: &current}
	}
	return outcomeOf(write(current.ID))
}

// changeStatus completes, drops or reopens the task id names, as change.Op
// says.
func (a *acceptance) changeStatus(change Change, id string) (task.Task, error) {
	switch change.Op {
	case OpComplete:
		written, _, err := a.service.Complete(a.ctx, a.spaceID, aiActor, id)
		return written, err
	case OpDrop:
		written, _, err := a.service.Drop(a.ctx, a.spaceID, aiActor, id, change.Reason)
		return written, err
	}
	return a.service.Reopen(a.ctx, a.spaceID, aiActor, id, change.Reason)
}

// parentOf returns the id of the task current sits under.
func parentOf(current task.Task) string {
	return current.ParentID
}

// statusOf returns the status of current.
func statusOf(current task.Task) string {
	return current.Status
}

// outcomeOf returns StateApplied naming the task written, or StateFailed with
// err's text when err is not nil.
func outcomeOf(written task.Task, err error) Outcome {
	if err != nil {
		return failedOutcome(err)
	}
	return Outcome{State: StateApplied, TaskID: written.ID}
}

// failedOutcome returns StateFailed with err's text.
func failedOutcome(err error) Outcome {
	return Outcome{State: StateFailed, Error: err.Error()}
}
