package space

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
)

// requireGit skips the test when the git binary is not installed.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

// openAll opens configs and closes the Set when the test ends.
func openAll(t *testing.T, configs []Config) *Set {
	t.Helper()
	set, err := OpenAll(context.Background(), configs)
	if err != nil {
		t.Fatalf("OpenAll() = %v", err)
	}
	t.Cleanup(func() {
		if err := set.Close(); err != nil {
			t.Errorf("Close() = %v", err)
		}
	})
	return set
}

func TestOpenAll_TwoSpaces_OpensBoth(t *testing.T) {
	requireGit(t)
	t.Parallel()
	configs := []Config{
		{ID: "home", Path: t.TempDir()},
		{ID: "work", Path: filepath.Join(t.TempDir(), "work")},
	}

	set := openAll(t, configs)

	if got, want := set.IDs(), []string{"home", "work"}; !slices.Equal(got, want) {
		t.Errorf("IDs() = %v, want %v", got, want)
	}
	for _, config := range configs {
		opened, err := set.Get(config.ID)
		if err != nil {
			t.Fatalf("Get(%s) = %v", config.ID, err)
		}
		if opened.ID != config.ID {
			t.Errorf("Get(%s).ID = %q", config.ID, opened.ID)
		}
		if _, err := opened.Store.Issue(context.Background(), InboxID); err != nil {
			t.Errorf("space %s has no inbox: %v", config.ID, err)
		}
	}
}

// TestOpenAll_SecondSpaceFails_ClosesFirst replaces the openSpace seam, so it
// must never run in parallel with another test: no t.Parallel.
func TestOpenAll_SecondSpaceFails_ClosesFirst(t *testing.T) {
	requireGit(t)
	refusedPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(refusedPath, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var opened []*Space
	t.Cleanup(func() { openSpace = Open })
	openSpace = func(ctx context.Context, id, path string) (*Space, error) {
		next, err := Open(ctx, id, path)
		if err == nil {
			opened = append(opened, next)
		}
		return next, err
	}

	set, err := OpenAll(context.Background(), []Config{
		{ID: "home", Path: t.TempDir()},
		{ID: "work", Path: refusedPath},
	})

	if set != nil {
		t.Errorf("OpenAll() Set = %v, want nil", set)
	}
	if !errors.Is(err, ErrNotSpace) || !strings.Contains(err.Error(), "work") {
		t.Errorf("OpenAll() = %v, want an ErrNotSpace error naming work", err)
	}
	if len(opened) != 1 || opened[0].ID != "home" {
		t.Fatalf("opened %d spaces, want home only", len(opened))
	}
	if err := opened[0].Close(); !errors.Is(err, store.ErrClosed) {
		t.Errorf("second Close() of home = %v, want ErrClosed", err)
	}
}

func TestOpenAll_DuplicateID_FailsBeforeOpening(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "absent")

	set, err := OpenAll(context.Background(), []Config{
		{ID: "home", Path: path},
		{ID: "home", Path: path},
	})

	if set != nil || err == nil || !strings.Contains(err.Error(), "home") {
		t.Errorf("OpenAll() = %v, %v, want nil and an error naming home", set, err)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("OpenAll created %s before refusing: %v", path, statErr)
	}
}

func TestSetGet_UnknownID_FailsWithErrUnknownSpace(t *testing.T) {
	requireGit(t)
	t.Parallel()
	set := openAll(t, []Config{{ID: "home", Path: t.TempDir()}})

	opened, err := set.Get("work")

	if opened != nil || !errors.Is(err, ErrUnknownSpace) || !strings.Contains(err.Error(), "work") {
		t.Errorf("Get(work) = %v, %v, want nil and an ErrUnknownSpace error naming work", opened, err)
	}
}
