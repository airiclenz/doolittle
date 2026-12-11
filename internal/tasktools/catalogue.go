package tasktools

import (
	"context"
	"fmt"
	"slices"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
)

// catalogue names every tool a job can be given, in the order a job's tool
// menu lists them: the reads, then the writes.
var catalogue = []string{
	getTaskName,
	taskTreeName,
	readyTasksName,
	searchTasksName,
	listProjectsName,
	createTaskName,
	updateTaskName,
	moveTaskName,
	addDependencyName,
	removeDependencyName,
	completeTaskName,
	dropTaskName,
	reopenTaskName,
	addLogEntryName,
}

// kindTools names the tools each job kind gets, in catalogue order: capture
// files new tasks, triage sorts the inbox's open tasks without creating any,
// and plan gets the whole catalogue.
var kindTools = map[assistant.Kind][]string{
	assistant.KindCapture: {
		getTaskName, searchTasksName, listProjectsName,
		createTaskName, updateTaskName, moveTaskName,
	},
	assistant.KindTriage: {
		getTaskName, taskTreeName, searchTasksName, listProjectsName,
		updateTaskName, moveTaskName,
	},
	assistant.KindPlan: catalogue,
}

// Source returns the assistant.ToolSource that gives each job the tools its
// kind gets, bound to the job's space and reading through service. A job whose
// ctx carries a proposal.Draft gets the write tools of its kind, which record
// into that draft; any other job gets the read tools of its kind only. Each
// call builds a fresh registry and keeps nothing of ctx but the draft past its
// return.
//
// It fails for a kind it has no tools for, and with the Service's error, one
// wrapping task.ErrUnknownSpace, for an unknown space.
func Source(service *task.Service) assistant.ToolSource {
	return func(ctx context.Context, kind assistant.Kind, spaceID string) (*apogee.ToolRegistry, error) {
		names, isKnown := kindTools[kind]
		if !isKnown {
			return nil, fmt.Errorf("no tools for job kind %q", kind)
		}
		// The inbox exists in every space, so reading it fails only for a space
		// that does not.
		if _, err := service.Get(ctx, spaceID, space.InboxID); err != nil {
			return nil, err
		}

		tools := ReadTools(service, spaceID)
		if draft, hasDraft := proposal.DraftFrom(ctx); hasDraft {
			tools = slices.Concat(tools, WriteTools(service, spaceID, draft))
		}
		every := apogee.NewToolRegistry()
		for _, tool := range tools {
			if err := every.Register(tool); err != nil {
				return nil, fmt.Errorf("register tool %s: %w", tool.Name(), err)
			}
		}
		return every.Subset(names...), nil
	}
}
