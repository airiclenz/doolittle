package task

import (
	"context"

	"github.com/airiclenz/capcom/store"
)

// Get returns the task id names in the space spaceID: its id, one of its
// former ids or a prefix of one id. It fails with ErrUnknownSpace for an
// unknown space and with ErrNotFound when nothing, or more than one task,
// answers to id.
func (s *Service) Get(ctx context.Context, spaceID, id string) (Task, error) {
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}

	issue, err := data.Issue(ctx, id)
	if err != nil {
		return Task{}, mapStoreError(err)
	}
	return taskFrom(issue), nil
}

// Tree returns the task tree of the space spaceID: the top-level tasks, each
// with the tasks below it, in tree order. A closed task and the tasks below it
// are left out unless isClosedIncluded is set. It fails with ErrUnknownSpace
// for an unknown space.
func (s *Service) Tree(
	ctx context.Context,
	spaceID string,
	isClosedIncluded bool,
) ([]Node, error) {
	data, err := s.storeOf(spaceID)
	if err != nil {
		return nil, err
	}

	issueNodes, err := data.Tree(ctx, store.TreeOptions{IsClosedIncluded: isClosedIncluded})
	if err != nil {
		return nil, mapStoreError(err)
	}
	return nodesFrom(issueNodes), nil
}

// Ready returns the tasks of the space spaceID that are ready to work on: open,
// in the todo category and blocked by no open dependency, most urgent first.
// It fails with ErrUnknownSpace for an unknown space.
func (s *Service) Ready(ctx context.Context, spaceID string) ([]Summary, error) {
	data, err := s.storeOf(spaceID)
	if err != nil {
		return nil, err
	}

	items, err := data.Ready(ctx, store.ReadyOptions{})
	if err != nil {
		return nil, mapStoreError(err)
	}
	summaries := make([]Summary, 0, len(items))
	for _, item := range items {
		summaries = append(summaries, summaryFrom(item.Issue))
	}
	return summaries, nil
}

// Search returns the tasks of the space spaceID, open or closed, whose id,
// title or notes hold every word of text, best match first; when none holds
// every word, those holding some of them. Blank text finds nothing. It fails
// with ErrUnknownSpace for an unknown space.
func (s *Service) Search(ctx context.Context, spaceID, text string) ([]Summary, error) {
	data, err := s.storeOf(spaceID)
	if err != nil {
		return nil, err
	}

	result, err := data.Search(ctx, text, store.SearchOptions{})
	if err != nil {
		return nil, mapStoreError(err)
	}
	summaries := make([]Summary, 0, len(result.Issues))
	for _, hit := range result.Issues {
		summaries = append(summaries, summaryFrom(hit.Issue))
	}
	return summaries, nil
}
