// Package proposal holds the changes the AI proposes to a space's tasks: a
// Proposal is an ordered list of task.Service writes, each carrying the values
// the AI saw when it chose it, that waits until the user accepts it in whole or
// in part. An AI job records its changes into a Draft reached from its context.
package proposal

import (
	"time"

	"github.com/airiclenz/doolittle/internal/task"
)

// Op names the task.Service write a Change makes.
type Op string

// The writes a Change can make, one per task.Service operation.
const (
	// OpCreate creates the task Change.Create describes.
	OpCreate Op = "create"

	// OpUpdate applies Change.Edit to Change.Task.
	OpUpdate Op = "update"

	// OpMove moves Change.Task from Change.SeenParent under Change.Parent.
	OpMove Op = "move"

	// OpAddDependency makes Change.Task depend on Change.Dep.
	OpAddDependency Op = "add_dependency"

	// OpRemoveDependency removes the dependency of Change.Task on Change.Dep.
	OpRemoveDependency Op = "remove_dependency"

	// OpComplete completes Change.Task, seen with Change.SeenStatus.
	OpComplete Op = "complete"

	// OpDrop drops Change.Task, seen with Change.SeenStatus, for
	// Change.Reason.
	OpDrop Op = "drop"

	// OpReopen reopens Change.Task, seen with Change.SeenStatus, for
	// Change.Reason.
	OpReopen Op = "reopen"

	// OpLog adds Change.Text to the Log of Change.Task.
	OpLog Op = "log"
)

// State is where a Change stands.
type State string

// The states of a Change.
const (
	// StatePending is a change not yet accepted or declined.
	StatePending State = "pending"

	// StateApplied is a change accepted and written.
	StateApplied State = "applied"

	// StateStale is a change refused because a value it was chosen against
	// changed since the AI read it; nothing is written.
	StateStale State = "stale"

	// StateFailed is a change the task.Service operation refused.
	StateFailed State = "failed"

	// StateSkipped is a change not run because one it builds on did not
	// apply.
	StateSkipped State = "skipped"

	// StateDeclined is a change the user left out of an accept.
	StateDeclined State = "declined"
)

// Proposal is the set of changes one AI job proposes to one space.
type Proposal struct {
	// ID identifies the proposal among the pending ones.
	ID string

	// SpaceID names the space the changes apply to.
	SpaceID string

	// Kind is the kind of AI job that made the proposal.
	Kind string

	// Created is when the job finished the proposal.
	Created time.Time

	// Summary is the job's account of what the changes do.
	Summary string

	// Changes are the proposed writes, in the order they run.
	Changes []Change

	// AcceptedBy is the actor that accepted the proposal; nil until then.
	AcceptedBy *task.Actor
}

// Change is one proposed task.Service write with the values the AI saw. Which
// fields it uses depends on Op; the others stay zero. A task id field may hold
// a ref, "@new-<n>", naming the task the proposal's n-th create makes.
type Change struct {
	// Number is the change's place in its proposal, from 1.
	Number int

	// Op is the write the change makes.
	Op Op

	// Task names the task the change writes; "" for OpCreate.
	Task string

	// Create is the task an OpCreate creates; nil for every other Op.
	Create *task.NewTask

	// Edit is the edit an OpUpdate applies; nil for every other Op.
	Edit *task.Edit

	// Parent is the task an OpMove places Task under; "" for the top of the
	// tree.
	Parent string

	// SeenParent is the parent of Task when the AI read it, for OpMove.
	SeenParent string

	// Dep is the task OpAddDependency and OpRemoveDependency name.
	Dep string

	// SeenStatus is the status of Task when the AI read it, for OpComplete,
	// OpDrop and OpReopen.
	SeenStatus string

	// Reason is why OpDrop drops or OpReopen reopens Task.
	Reason string

	// Text is the Log entry OpLog adds.
	Text string

	// Outcome is what became of the change.
	Outcome Outcome
}

// Outcome is what became of one Change.
type Outcome struct {
	// State is where the change stands.
	State State

	// TaskID is the id of the task the change wrote, the created one for
	// OpCreate; "" until it is applied.
	TaskID string

	// Fields name the values that changed since the AI read them, for
	// StateStale.
	Fields []string

	// Current is the task as it stood when the change went stale; nil
	// otherwise.
	Current *task.Task

	// Error tells why the change failed or was skipped; "" otherwise.
	Error string
}
