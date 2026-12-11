// Package space opens the data repository of one space: a git working tree
// whose root holds a capcom store laid out per D20, with the statuses open,
// active, waiting, someday, done and dropped and a standing Issue inbox.
//
// Open creates the repository on first run, in an absent or empty directory:
// it runs git init, writes a bare capcom store, sets the D20 statuses and
// creates the inbox. It commits nothing and installs no merge driver; commits
// belong to the hub's git layer. A directory that is neither absent, empty, nor
// a capcom store at its git root is refused with ErrNotSpace.
package space

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/airiclenz/capcom/store"
)

// InboxID is the id of the standing Issue that captured tasks go under.
const InboxID = "inbox"

// inboxTitle is the title of the inbox Issue a first run creates.
const inboxTitle = "Inbox"

// repositoryMode is the permission of a space directory Open creates: the
// space holds personal data, so only its owner may read it.
const repositoryMode = 0o700

// defaultStatusLine is the status line of capcom's config.yaml template that
// D20 replaces; it occurs once in a store store.Init just wrote.
const defaultStatusLine = "  parked: waiting\n"

// spaceStatusLines replace defaultStatusLine, giving the D20 statuses in the
// order spaceStatuses lists them.
const spaceStatusLines = "  waiting: waiting\n  someday: waiting\n"

// ErrNotSpace reports a path that is neither absent, an empty directory, nor
// the git root of a capcom store, so Open will not create or open a space there.
var ErrNotSpace = errors.New("not empty and not a capcom store")

// spaceStatuses are the statuses of a space's config.yaml, in order, as D20
// sets them.
var spaceStatuses = []store.Status{
	{Name: "open", Category: store.CategoryTodo},
	{Name: "active", Category: store.CategoryDoing},
	{Name: "waiting", Category: store.CategoryWaiting},
	{Name: "someday", Category: store.CategoryWaiting},
	{Name: "done", Category: store.CategoryDone},
	{Name: "dropped", Category: store.CategoryDropped},
}

// gitLocationVariables are the variables that point git at a repository
// other than the one in its working directory; git init runs without them so
// it never initialises a repository the hub inherited from its environment.
var gitLocationVariables = []string{
	"GIT_DIR",
	"GIT_WORK_TREE",
	"GIT_INDEX_FILE",
	"GIT_COMMON_DIR",
	"GIT_OBJECT_DIRECTORY",
}

// Space is one open space: its configured id and the capcom store of its data
// repository. Close releases the store.
type Space struct {
	// ID is the space's configured id.
	ID string

	// Store is the open store of the space's data repository.
	Store *store.Store
}

// Open opens the space id whose data repository is at path, which must be
// absolute. An absent path or an empty directory is created as a new git
// repository holding a capcom store with the D20 statuses and the standing
// Issue inbox; a directory inside another git repository becomes a nested
// repository. A capcom store at its git root is opened, and a first run that
// stopped before the statuses or the inbox were written is finished when the
// store holds no Issue yet. Any other path fails with an error matching
// ErrNotSpace. A store whose statuses are not D20's, or whose inbox is missing
// or not standing, fails. Open needs the git binary.
func Open(ctx context.Context, id, path string) (*Space, error) {
	if id == "" {
		return nil, errors.New("space id is empty")
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("space %s: path %q is not absolute", id, path)
	}

	isFresh, err := isAbsentOrEmpty(path)
	if err != nil {
		return nil, fmt.Errorf("space %s: %w", id, err)
	}
	var opened *store.Store
	if isFresh {
		opened, err = create(ctx, path)
	} else {
		opened, err = openExisting(ctx, path)
	}
	if err != nil {
		return nil, fmt.Errorf("space %s: %w", id, err)
	}

	if err := verify(ctx, opened); err != nil {
		return nil, errors.Join(
			fmt.Errorf("space %s: %s: %w", id, path, err),
			opened.Close(),
		)
	}
	return &Space{ID: id, Store: opened}, nil
}

// Close releases the space's store.
func (s *Space) Close() error {
	return s.Store.Close()
}

// isAbsentOrEmpty reports whether path does not exist or is an empty
// directory. A path that exists but is not a directory fails with ErrNotSpace.
func isAbsentOrEmpty(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("%s: %w", path, ErrNotSpace)
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

// create makes path a new git repository holding a capcom store with the D20
// statuses and the inbox, and returns the store open.
func create(ctx context.Context, path string) (*store.Store, error) {
	if err := os.MkdirAll(path, repositoryMode); err != nil {
		return nil, err
	}
	if err := initGitRepository(ctx, path); err != nil {
		return nil, err
	}

	created, err := store.Init(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := completeFirstRun(ctx, created, path); err != nil {
		return nil, errors.Join(err, created.Close())
	}
	return created, nil
}

// openExisting opens the capcom store at path, finishing a first run that
// stopped part-way. A path that is not a store's git root fails with
// ErrNotSpace.
func openExisting(ctx context.Context, path string) (*store.Store, error) {
	opened, err := store.Open(ctx, path)
	if errors.Is(err, store.ErrNotStoreRoot) {
		return nil, fmt.Errorf("%s: %w", path, ErrNotSpace)
	}
	if err != nil {
		return nil, err
	}

	isUnfinished, err := isFirstRunUnfinished(ctx, opened, path)
	if err == nil && isUnfinished {
		err = completeFirstRun(ctx, opened, path)
	}
	if err != nil {
		return nil, errors.Join(err, opened.Close())
	}
	return opened, nil
}

// initGitRepository runs git init in path, without the variables that would
// point git at another repository.
func initGitRepository(ctx context.Context, path string) error {
	command := exec.CommandContext(ctx, "git", "init", "--quiet")
	command.Dir = path
	command.Env = slices.DeleteFunc(os.Environ(), isGitLocationVariable)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf(
			"git init in %s: %w: %s",
			path,
			err,
			strings.TrimSpace(string(output)),
		)
	}
	return nil
}

// isGitLocationVariable reports whether a NAME=value environment entry sets
// one of gitLocationVariables.
func isGitLocationVariable(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	return slices.Contains(gitLocationVariables, name)
}

// isFirstRunUnfinished reports whether the store at root is one a first run
// left part-way: it holds no Issue, and its config.yaml still holds capcom's
// default statuses or already holds D20's.
func isFirstRunUnfinished(
	ctx context.Context,
	opened *store.Store,
	root string,
) (bool, error) {
	nodes, err := opened.Tree(ctx, store.TreeOptions{IsClosedIncluded: true})
	if err != nil || len(nodes) > 0 {
		return false, err
	}

	content, err := os.ReadFile(configPath(root))
	if err != nil {
		return false, err
	}
	if strings.Contains(string(content), defaultStatusLine) {
		return true, nil
	}
	config, err := opened.Config(ctx)
	if err != nil {
		return false, err
	}
	return slices.Equal(config.Statuses, spaceStatuses), nil
}

// completeFirstRun writes the parts of the D20 layout a store with no Issue
// lacks: the D20 statuses in place of capcom's default, and the inbox.
func completeFirstRun(ctx context.Context, opened *store.Store, root string) error {
	if err := rewriteStatuses(root); err != nil {
		return err
	}
	_, err := opened.Create(ctx, store.NewIssue{
		ID:         InboxID,
		Title:      inboxTitle,
		IsStanding: true,
	})
	if err != nil {
		return fmt.Errorf("create the inbox: %w", err)
	}
	return nil
}

// rewriteStatuses replaces capcom's default parked status in root's
// config.yaml with D20's waiting and someday, leaving every other line as it
// is. A file without the default line is left alone, for verify to judge; one
// holding it more than once fails.
func rewriteStatuses(root string) error {
	path := configPath(root)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	text := string(content)
	switch strings.Count(text, defaultStatusLine) {
	case 0:
		return nil
	case 1:
		text = strings.Replace(text, defaultStatusLine, spaceStatusLines, 1)
		return os.WriteFile(path, []byte(text), info.Mode().Perm())
	default:
		return fmt.Errorf("%s: the default status line occurs more than once", path)
	}
}

// configPath returns the path of the config.yaml of the store at root.
func configPath(root string) string {
	return filepath.Join(root, ".capcom", "config.yaml")
}

// verify checks that the store has exactly the D20 statuses, in order, and a
// standing Issue inbox. It is the one place a space's status set is read.
func verify(ctx context.Context, opened *store.Store) error {
	config, err := opened.Config(ctx)
	if err != nil {
		return err
	}
	if !slices.Equal(config.Statuses, spaceStatuses) {
		return fmt.Errorf(
			"statuses are %v, want %v",
			config.Statuses,
			spaceStatuses,
		)
	}

	inbox, err := opened.Issue(ctx, InboxID)
	if err != nil {
		return fmt.Errorf("read the inbox: %w", err)
	}
	if inbox.ID != InboxID || !inbox.IsStanding {
		return fmt.Errorf("no standing Issue with the id %s", InboxID)
	}
	return nil
}
