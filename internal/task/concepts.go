package task

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
)

// ProjectLabel is the reserved label that marks a task as a project.
const ProjectLabel = "project"

// CreateArea makes an area titled title in the space spaceID on behalf of
// actor and returns it as written: a standing task at the top of the tree,
// which only groups the tasks below it. Its id is generated from the title as
// Create generates one. It writes no Log entry.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor or a blank title, and with ErrRefused when the store refuses
// the write; nothing is written then.
func (s *Service) CreateArea(
	ctx context.Context,
	spaceID string,
	actor Actor,
	title string,
) (Task, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, err
	}
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return Task{}, fmt.Errorf("%w: an area needs a title", ErrInvalid)
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}

	return s.createAndRead(ctx, data, spaceID, actor, store.NewIssue{Title: trimmed, IsStanding: true})
}

// CreateProject makes the project spec describes in the space spaceID on
// behalf of actor and returns it as written: a task carrying ProjectLabel,
// once, beside spec's own labels. Unlike Create, a spec.Parent of "" places
// it at the top of the tree, not under the inbox; any other parent must name
// an area. Its id is generated from the title as Create generates one. It
// writes no Log entry.
//
// It fails as Create does, and with ErrInvalid for a parent that is not an
// area, the error naming it; nothing is written then.
func (s *Service) CreateProject(
	ctx context.Context,
	spaceID string,
	actor Actor,
	spec NewTask,
) (Task, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, err
	}
	title := strings.TrimSpace(spec.Title)
	if title == "" {
		return Task{}, fmt.Errorf("%w: a project needs a title", ErrInvalid)
	}
	if err := validateNotes(spec.Notes); err != nil {
		return Task{}, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}
	parent, err := areaParent(ctx, data, spec.Parent)
	if err != nil {
		return Task{}, err
	}

	labels := slices.Clone(spec.Labels)
	if !slices.Contains(labels, ProjectLabel) {
		labels = append(labels, ProjectLabel)
	}
	return s.createAndRead(ctx, data, spaceID, actor, store.NewIssue{
		Parent:   parent,
		Title:    title,
		Priority: spec.Priority,
		Labels:   labels,
		Body:     spec.Notes,
		Ext:      spec.ext(),
	})
}

// RetireArea retires the area id names in the space spaceID on behalf of
// actor and returns it as written: in one write it stops being standing and
// is closed with the first status of the dropped category and reason. A
// reason holding nothing but whitespace records "Dropped", as Drop does.
// capcom records no author for a close, so no Log entry names actor.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor, with ErrNotFound when nothing, or more than one task,
// answers to id, and with ErrRefused for a task that is not an area, the
// inbox included, for an area with an open task anywhere below it, the error
// then naming those tasks, and when the space declares no dropped status;
// nothing is written then.
func (s *Service) RetireArea(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	reason string,
) (Task, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}
	area, err := readTask(ctx, data, id)
	if err != nil {
		return Task{}, err
	}
	if !isArea(area.Summary) {
		return Task{}, fmt.Errorf("%w: %s is not an area", ErrRefused, area.ID)
	}
	if err := checkNothingOpenBelow(ctx, data, area.ID); err != nil {
		return Task{}, err
	}
	status, err := firstStatusOf(ctx, data, store.CategoryDropped)
	if err != nil {
		return Task{}, err
	}

	if strings.TrimSpace(reason) == "" {
		reason = droppedReason
	}
	isStanding := false
	applied, err := data.Apply(ctx, []store.Op{
		store.UpdateOp{Ref: area.ID, Change: store.IssueUpdate{IsStanding: &isStanding}},
		store.CloseOp{Ref: area.ID, Reason: reason, Options: store.CloseOptions{Status: status}},
	})
	if err != nil {
		return Task{}, mapStoreError(err)
	}
	written, err := readTask(ctx, data, area.ID)
	s.publish(spaceID, actor, Event{
		ID:         area.ID,
		Kind:       EventClosed,
		ETag:       written.ETag,
		NewlyReady: applied.NowReady,
	})
	return written, err
}

// isArea reports whether summary is an area: a standing task at the top of
// the tree other than the inbox.
func isArea(summary Summary) bool {
	return summary.IsStanding && summary.ParentID == "" && summary.ID != space.InboxID
}

// areaParent returns the id of the area name names in data, the parent a
// project goes under, or "" for a name of "", the top of the tree. It fails
// with ErrNotFound when nothing, or more than one task, answers to name, and
// with ErrInvalid for a task that is not an area.
func areaParent(ctx context.Context, data *store.Store, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	parent, err := readTask(ctx, data, name)
	if err != nil {
		return "", err
	}
	if !isArea(parent.Summary) {
		return "", fmt.Errorf("%w: a project goes under an area, and %s is none", ErrInvalid, parent.ID)
	}
	return parent.ID, nil
}

// checkNothingOpenBelow fails with ErrRefused, naming them in tree order, when
// any open task sits anywhere below the task id in data.
func checkNothingOpenBelow(ctx context.Context, data *store.Store, id string) error {
	nodes, err := data.Tree(ctx, store.TreeOptions{IsClosedIncluded: true})
	if err != nil {
		return mapStoreError(err)
	}
	node, _ := findNode(nodes, id)
	open := openBelow(node.Children)
	if len(open) > 0 {
		return fmt.Errorf(
			"%w: %s still holds open tasks: %s",
			ErrRefused,
			id,
			strings.Join(open, ", "),
		)
	}
	return nil
}

// openBelow returns the ids of the open tasks among nodes and the nodes below
// them, in tree order.
func openBelow(nodes []store.IssueNode) []string {
	var open []string
	for _, node := range nodes {
		if node.Issue.Closed.IsZero() {
			open = append(open, node.Issue.ID)
		}
		open = append(open, openBelow(node.Children)...)
	}
	return open
}

// createAndRead writes issue in data, the store of the space spaceID, under
// an id generated from its title, as createWithFreeID does, publishes an
// EventCreated on behalf of actor once it is written, and returns the task as
// written.
func (s *Service) createAndRead(
	ctx context.Context,
	data *store.Store,
	spaceID string,
	actor Actor,
	issue store.NewIssue,
) (Task, error) {
	id, err := createWithFreeID(ctx, data, issue)
	if err != nil {
		return Task{}, err
	}
	written, err := readTask(ctx, data, id)
	s.publish(spaceID, actor, Event{ID: id, Kind: EventCreated, ETag: written.ETag})
	return written, err
}
