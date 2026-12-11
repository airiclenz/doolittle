package task

import (
	"context"
	"os/exec"
	"testing"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
)

// testSpaceID is the id of the one space newService opens.
const testSpaceID = "home"

// newService opens a fresh space under t.TempDir() and returns a Service over
// it and the space's store, for tests that write with the store directly. It
// skips the test when git is not installed and closes the space when the test
// ends.
func newService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	set, err := space.OpenAll(
		context.Background(),
		[]space.Config{{ID: testSpaceID, Path: t.TempDir()}},
	)
	if err != nil {
		t.Fatalf("OpenAll() = %v", err)
	}
	t.Cleanup(func() {
		if err := set.Close(); err != nil {
			t.Errorf("Close() = %v", err)
		}
	})

	opened, err := set.Get(testSpaceID)
	if err != nil {
		t.Fatalf("Get(%s) = %v", testSpaceID, err)
	}
	return New(set), opened.Store
}

// createIssue writes spec with the store directly and fails the test when the
// store refuses it.
func createIssue(t *testing.T, data *store.Store, spec store.NewIssue) {
	t.Helper()
	if _, err := data.Create(context.Background(), spec); err != nil {
		t.Fatalf("Create(%s) = %v", spec.ID, err)
	}
}
