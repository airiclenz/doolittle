package task

import (
	"context"
	"fmt"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
)

// Move moves the task id names in the space spaceID, with the tasks below it,
// under the task parent names, or to the top of the tree when parent is "",
// on behalf of actor, and returns the task as written. Its id never changes.
// capcom records no author for a move, so no Log entry names actor.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor, with ErrNotFound when nothing, or more than one task, answers
// to id or to parent, and with ErrRefused for the inbox and for a parent that
// is the task itself or a task below it; nothing is moved then.
func (s *Service) Move(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	parent string,
) (Task, error) {
	data, current, err := s.movableTask(ctx, spaceID, actor, id, "moved")
	if err != nil {
		return Task{}, err
	}

	moved, err := data.Move(
		ctx,
		current.ID,
		store.Destination{Parent: parent, IsReparented: true},
		store.MoveOptions{},
	)
	if err != nil {
		return Task{}, mapRefusal(ctx, err, func() (bool, error) {
			return isInSubtree(ctx, data, parent, current.ID)
		})
	}
	written, err := readTask(ctx, data, moved.ID)
	// A task's parent lives in its file's path, not its content, so a move
	// leaves the etag as it was; capcom skips the rename of a move to the
	// task's current parent, which leaves the path too: nothing to publish.
	if moved.Path != moved.OldPath {
		s.publish(spaceID, actor, Event{
			ID:     moved.ID,
			Kind:   EventUpdated,
			ETag:   written.ETag,
			Fields: []string{FieldParent},
		})
	}
	return written, err
}

// Remove deletes the task id names in the space spaceID on behalf of actor;
// its links from other tasks' related lists go with it. capcom records no
// author for a removal.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor, with ErrNotFound when nothing, or more than one task, answers
// to id, and with ErrRefused for the inbox, for a task with tasks below it and
// for a task other tasks depend on, the error then naming them; nothing is
// removed then.
func (s *Service) Remove(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
) error {
	data, current, err := s.movableTask(ctx, spaceID, actor, id, "removed")
	if err != nil {
		return err
	}

	_, err = data.Remove(ctx, current.ID, store.RemoveOptions{})
	if err != nil {
		return mapRefusal(ctx, err, func() (bool, error) {
			return hasChildren(ctx, data, current.ID)
		})
	}
	s.publish(spaceID, actor, Event{ID: current.ID, Kind: EventRemoved})
	return nil
}

// AddDependency makes the task id names in the space spaceID depend on the
// task dep names, on behalf of actor, and returns the task as written; a
// dependency already there leaves it as it is. capcom records no author for
// it.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor, with ErrNotFound when nothing, or more than one task, answers
// to id or to dep, and with ErrRefused for a dependency on the task itself or
// one that would close a cycle; nothing is written then.
func (s *Service) AddDependency(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	dep string,
) (Task, error) {
	return s.editDependency(ctx, spaceID, actor, id, func(data *store.Store) (store.WriteResult, error) {
		return data.AddDep(ctx, id, dep, store.LinkOptions{})
	})
}

// RemoveDependency removes the dependency of the task id names in the space
// spaceID on the task dep names, on behalf of actor, and returns the task as
// written. capcom records no author for it.
//
// It fails with ErrUnknownSpace for an unknown space, with ErrInvalid for an
// invalid actor, and with ErrNotFound when nothing, or more than one task,
// answers to id, or when the task holds no dependency dep names; nothing is
// written then.
func (s *Service) RemoveDependency(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	dep string,
) (Task, error) {
	return s.editDependency(ctx, spaceID, actor, id, func(data *store.Store) (store.WriteResult, error) {
		return data.RemoveDep(ctx, id, dep, store.LinkOptions{})
	})
}

// editDependency makes edit, a write of one deps entry of the task id names,
// in the store of the space spaceID and returns the task it wrote, publishing
// an EventUpdated only when the write changed the task's file;
// AddDependency and RemoveDependency document its failures.
func (s *Service) editDependency(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	edit func(data *store.Store) (store.WriteResult, error),
) (Task, error) {
	if err := actor.Validate(); err != nil {
		return Task{}, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return Task{}, err
	}
	before, err := data.Issue(ctx, id)
	if err != nil {
		return Task{}, mapStoreError(err)
	}

	edited, err := edit(data)
	if err != nil {
		return Task{}, mapStoreError(err)
	}
	written, err := readTask(ctx, data, edited.ID)
	// capcom leaves the file as it is when the dependency is already held.
	if edited.ETag != before.ETag {
		s.publish(spaceID, actor, Event{
			ID:     edited.ID,
			Kind:   EventUpdated,
			ETag:   written.ETag,
			Fields: []string{FieldDeps},
		})
	}
	return written, err
}

// movableTask returns the store of the space spaceID and the task id names in
// it, once actor is valid and the task is not the inbox, which stays at the
// top of the tree. capcom has no standing check on a move or a removal, so
// the inbox is refused here, before the store is called; verb says what was
// refused.
func (s *Service) movableTask(
	ctx context.Context,
	spaceID string,
	actor Actor,
	id string,
	verb string,
) (*store.Store, store.Issue, error) {
	if err := actor.Validate(); err != nil {
		return nil, store.Issue{}, err
	}
	data, err := s.storeOf(spaceID)
	if err != nil {
		return nil, store.Issue{}, err
	}
	current, err := data.Issue(ctx, id)
	if err != nil {
		return nil, store.Issue{}, mapStoreError(err)
	}
	if current.ID == space.InboxID {
		return nil, store.Issue{}, fmt.Errorf("%w: the inbox cannot be %s", ErrRefused, verb)
	}
	return data, current, nil
}

// mapRefusal maps err, a failed move or removal, as mapStoreError does. capcom
// words some of their refusals, such as a task with tasks below it, as a bare
// error naming the file, with no sentinel: when err has none, the context is
// still live and isRefusal reports such a refusal, err maps onto ErrRefused,
// keeping capcom's message. A failure of isRefusal itself leaves err as
// mapStoreError maps it.
func mapRefusal(ctx context.Context, err error, isRefusal func() (bool, error)) error {
	if sentinelOf(err) != nil || ctx.Err() != nil {
		return mapStoreError(err)
	}
	isRefused, checkErr := isRefusal()
	if checkErr != nil || !isRefused {
		return mapStoreError(err)
	}
	return &mappedError{sentinel: ErrRefused, cause: err}
}

// isInSubtree reports whether the task name names is the task rootID or one
// below it; "" names the top of the tree, which is neither.
func isInSubtree(ctx context.Context, data *store.Store, name string, rootID string) (bool, error) {
	if name == "" {
		return false, nil
	}
	current, err := data.Issue(ctx, name)
	for err == nil {
		if current.ID == rootID {
			return true, nil
		}
		if current.ParentID == "" {
			return false, nil
		}
		current, err = data.Issue(ctx, current.ParentID)
	}
	return false, err
}

// hasChildren reports whether any task, open or closed, sits below the task
// id.
func hasChildren(ctx context.Context, data *store.Store, id string) (bool, error) {
	nodes, err := data.Tree(ctx, store.TreeOptions{IsClosedIncluded: true})
	if err != nil {
		return false, err
	}
	node, isFound := findNode(nodes, id)
	return isFound && len(node.Children) > 0, nil
}

// findNode returns the node of the task id among nodes and the nodes below
// them, and whether there is one.
func findNode(nodes []store.IssueNode, id string) (store.IssueNode, bool) {
	for _, node := range nodes {
		if node.Issue.ID == id {
			return node, true
		}
		if found, isFound := findNode(node.Children, id); isFound {
			return found, true
		}
	}
	return store.IssueNode{}, false
}
