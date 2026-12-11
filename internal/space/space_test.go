package space_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/capcom/store"
	"go.yaml.in/yaml/v3"

	"github.com/airiclenz/doolittle/internal/space"
)

// wantStatuses are the D20 statuses every opened space must carry, in order.
var wantStatuses = []store.Status{
	{Name: "open", Category: store.CategoryTodo},
	{Name: "active", Category: store.CategoryDoing},
	{Name: "waiting", Category: store.CategoryWaiting},
	{Name: "someday", Category: store.CategoryWaiting},
	{Name: "done", Category: store.CategoryDone},
	{Name: "dropped", Category: store.CategoryDropped},
}

// requireGit skips the test when the git binary is not installed.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

// initGitRepository runs git init in dir, creating dir when absent, without
// any GIT_ variable of the test's environment.
func initGitRepository(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("git", "init", "--quiet")
	command.Dir = dir
	command.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "GIT_")
	})
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git init %s: %v: %s", dir, err, output)
	}
}

// writeFile writes content to path, failing the test on error.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// openSpace opens the space at path and closes it when the test ends.
func openSpace(t *testing.T, path string) *space.Space {
	t.Helper()
	opened, err := space.Open(context.Background(), "home", path)
	if err != nil {
		t.Fatalf("Open(%s) = %v", path, err)
	}
	t.Cleanup(func() {
		if err := opened.Close(); err != nil && !errors.Is(err, store.ErrClosed) {
			t.Errorf("Close() = %v", err)
		}
	})
	return opened
}

// assertSpaceLayout fails the test unless the space has the D20 statuses and
// exactly one Issue, the standing inbox.
func assertSpaceLayout(t *testing.T, opened *space.Space) {
	t.Helper()
	ctx := context.Background()

	config, err := opened.Store.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(config.Statuses, wantStatuses) {
		t.Errorf("statuses = %v, want %v", config.Statuses, wantStatuses)
	}

	nodes, err := opened.Store.Tree(ctx, store.TreeOptions{IsClosedIncluded: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("tree has %d Issues, want only the inbox", len(nodes))
	}
	inbox, err := opened.Store.Issue(ctx, space.InboxID)
	if err != nil {
		t.Fatal(err)
	}
	if inbox.ID != space.InboxID || !inbox.IsStanding {
		t.Errorf("inbox = %q standing %v, want %q standing", inbox.ID, inbox.IsStanding, space.InboxID)
	}
}

func TestOpen_FreshDirectory_CreatesSpace(t *testing.T) {
	requireGit(t)
	t.Parallel()

	testCases := []struct {
		name    string
		prepare func(t *testing.T) string
	}{
		{
			name: "absent directory",
			prepare: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "absent", "space")
			},
		},
		{
			name: "empty directory",
			prepare: func(t *testing.T) string {
				return t.TempDir()
			},
		},
		{
			name: "empty directory inside another git repository",
			prepare: func(t *testing.T) string {
				outer := t.TempDir()
				initGitRepository(t, outer)
				inner := filepath.Join(outer, "space")
				if err := os.Mkdir(inner, 0o700); err != nil {
					t.Fatal(err)
				}
				return inner
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			path := testCase.prepare(t)

			opened := openSpace(t, path)

			if opened.ID != "home" {
				t.Errorf("ID = %q, want home", opened.ID)
			}
			if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
				t.Errorf("no git repository at %s: %v", path, err)
			}
			assertSpaceLayout(t, opened)
		})
	}
}

func TestOpen_CreatedSpace_ReopensWithoutSecondInbox(t *testing.T) {
	requireGit(t)
	t.Parallel()
	path := t.TempDir()
	first := openSpace(t, path)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openSpace(t, path)

	assertSpaceLayout(t, reopened)
}

func TestOpen_NotASpace_Refuses(t *testing.T) {
	requireGit(t)
	t.Parallel()

	testCases := []struct {
		name    string
		prepare func(t *testing.T) string
	}{
		{
			name: "non-empty directory outside git",
			prepare: func(t *testing.T) string {
				dir := t.TempDir()
				writeFile(t, filepath.Join(dir, "notes.txt"), "hello\n")
				return dir
			},
		},
		{
			name: "non-empty directory below another repository's root",
			prepare: func(t *testing.T) string {
				outer := t.TempDir()
				initGitRepository(t, outer)
				inner := filepath.Join(outer, "space")
				if err := os.Mkdir(inner, 0o700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(inner, "notes.txt"), "hello\n")
				return inner
			},
		},
		{
			name: "git repository without a store",
			prepare: func(t *testing.T) string {
				dir := t.TempDir()
				initGitRepository(t, dir)
				return dir
			},
		},
		{
			name: "regular file",
			prepare: func(t *testing.T) string {
				path := filepath.Join(t.TempDir(), "space")
				writeFile(t, path, "hello\n")
				return path
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			path := testCase.prepare(t)

			opened, err := space.Open(context.Background(), "home", path)

			if !errors.Is(err, space.ErrNotSpace) {
				t.Errorf("Open(%s) = %v, want ErrNotSpace", path, err)
			}
			if err != nil && !strings.Contains(err.Error(), path) {
				t.Errorf("error %q does not name %s", err, path)
			}
			if opened != nil {
				t.Errorf("Open returned a space for a refused path")
				if closeErr := opened.Close(); closeErr != nil {
					t.Errorf("Close() = %v", closeErr)
				}
			}
			if _, statErr := os.Stat(filepath.Join(path, ".capcom")); statErr == nil {
				t.Errorf("Open wrote a store into the refused path %s", path)
			}
		})
	}
}

func TestOpen_InvalidArguments_Fails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		id   string
		path string
	}{
		{name: "empty id", id: "", path: t.TempDir()},
		{name: "relative path", id: "home", path: filepath.Join("relative", "space")},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			opened, err := space.Open(context.Background(), testCase.id, testCase.path)

			if err == nil {
				if closeErr := opened.Close(); closeErr != nil {
					t.Errorf("Close() = %v", closeErr)
				}
				t.Fatalf("Open(%q, %q) succeeded, want an error", testCase.id, testCase.path)
			}
		})
	}
}

func TestOpen_GitDirSet_LeavesThatRepositoryUntouched(t *testing.T) {
	requireGit(t)
	other := t.TempDir()
	initGitRepository(t, other)
	otherConfig := filepath.Join(other, ".git", "config")
	before, err := os.ReadFile(otherConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	path := filepath.Join(t.TempDir(), "space")

	opened := openSpace(t, path)

	assertSpaceLayout(t, opened)
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		t.Errorf("no git repository at %s: %v", path, err)
	}
	after, err := os.ReadFile(otherConfig)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("the GIT_DIR repository's config changed:\n%s", after)
	}
	if _, err := os.Stat(filepath.Join(other, ".capcom")); err == nil {
		t.Errorf("a store was written into the GIT_DIR repository %s", other)
	}
}

func TestOpen_FirstRunStoppedPartWay_CompletesSpace(t *testing.T) {
	requireGit(t)
	t.Parallel()

	testCases := []struct {
		name    string
		prepare func(t *testing.T, path string)
	}{
		{
			name:    "after store.Init",
			prepare: func(t *testing.T, path string) {},
		},
		{
			name: "after the status rewrite",
			prepare: func(t *testing.T, path string) {
				configFile := filepath.Join(path, ".capcom", "config.yaml")
				content, err := os.ReadFile(configFile)
				if err != nil {
					t.Fatal(err)
				}
				rewritten := strings.Replace(
					string(content),
					"  parked: waiting\n",
					"  waiting: waiting\n  someday: waiting\n",
					1,
				)
				writeFile(t, configFile, rewritten)
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			path := t.TempDir()
			initGitRepository(t, path)
			bare, err := store.Init(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			if err := bare.Close(); err != nil {
				t.Fatal(err)
			}
			testCase.prepare(t, path)

			opened := openSpace(t, path)

			assertSpaceLayout(t, opened)
		})
	}
}

func TestOpen_CreatedConfig_ParsesAndKeepsCapcomKeys(t *testing.T) {
	requireGit(t)
	t.Parallel()
	path := t.TempDir()
	openSpace(t, path)

	content, err := os.ReadFile(filepath.Join(path, ".capcom", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	err = yaml.Unmarshal(content, &parsed)

	if err != nil {
		t.Fatalf("config.yaml does not parse: %v", err)
	}
	for _, key := range []string{"format", "statuses", "types", "plans", "ready", "lock", "elsewhere"} {
		if _, ok := parsed[key]; !ok {
			t.Errorf("config.yaml lost the key %s", key)
		}
	}
	if strings.Contains(string(content), "parked") {
		t.Errorf("config.yaml still holds the parked status")
	}
}
