// Package triage has the AI propose where the tasks waiting in a space's
// inbox belong.
package triage

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"text/template"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
)

//go:embed triage_prompt.md
var promptText string

// promptTemplate builds a triage job's input from the embedded prompt.
var promptTemplate = template.Must(template.New("triage").Parse(promptText))

// promptData is what promptTemplate fills in.
type promptData struct {
	// Tasks are the open tasks in the inbox, in tree order.
	Tasks []task.Summary
}

// Service runs triage jobs, each proposing where the open tasks in one
// space's inbox belong. It is safe for concurrent use as far as its task
// Service and Runner are.
type Service struct {
	tasks  *task.Service
	runner *proposal.Runner
}

// New returns a Service that reads the inbox through tasks and runs its jobs
// through runner.
func New(tasks *task.Service, runner *proposal.Runner) *Service {
	return &Service{tasks: tasks, runner: runner}
}

// Triage runs one triage job over every open task directly in the inbox of
// the space spaceID and returns the proposal it stored and true. The job may
// propose moving each task under a project or area and setting the priority,
// due and start the task states; it creates no task. An empty inbox runs no
// job and returns false, as does a job that proposes no change.
//
// Triage fails with an error wrapping task.ErrUnknownSpace for an unknown
// space, with the task Service's error when the inbox cannot be read, and
// with the Runner's error, as it is, when the job fails.
func (s *Service) Triage(ctx context.Context, spaceID string) (proposal.Proposal, bool, error) {
	inbox, err := s.inboxTasks(ctx, spaceID)
	if err != nil {
		return proposal.Proposal{}, false, err
	}
	if len(inbox) == 0 {
		return proposal.Proposal{}, false, nil
	}

	input, err := promptFor(inbox)
	if err != nil {
		return proposal.Proposal{}, false, err
	}
	return s.runner.Propose(ctx, assistant.Job{
		Kind:    assistant.KindTriage,
		SpaceID: spaceID,
		Input:   input,
	})
}

// inboxTasks returns the open tasks directly under the inbox of the space
// spaceID, in tree order.
func (s *Service) inboxTasks(ctx context.Context, spaceID string) ([]task.Summary, error) {
	nodes, err := s.tasks.Tree(ctx, spaceID, false)
	if err != nil {
		return nil, fmt.Errorf("read the inbox of space %s: %w", spaceID, err)
	}

	for _, node := range nodes {
		if node.ID != space.InboxID {
			continue
		}
		inbox := make([]task.Summary, 0, len(node.Children))
		for _, child := range node.Children {
			inbox = append(inbox, child.Summary)
		}
		return inbox, nil
	}
	return nil, nil
}

// promptFor returns a triage job's input listing the inbox tasks inbox.
func promptFor(inbox []task.Summary) (string, error) {
	var input strings.Builder
	if err := promptTemplate.Execute(&input, promptData{Tasks: inbox}); err != nil {
		return "", fmt.Errorf("build triage prompt: %w", err)
	}
	return input.String(), nil
}
