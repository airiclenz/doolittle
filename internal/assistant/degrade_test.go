package assistant_test

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/fakellm"
	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
	"github.com/airiclenz/doolittle/internal/tasktools"
)

const (
	// degradeSpaceID is the id of the one space the test opens.
	degradeSpaceID = "home"
	// degradeModel is the model the fake server advertises.
	degradeModel = "test-model"
	// operationBound is how long a task operation may take while the AI hangs.
	operationBound = 2 * time.Second
	// requestWait bounds how long the test waits for the job to reach the server.
	requestWait = 10 * time.Second
)

func TestTaskOperations_AIHanging_StillComplete(t *testing.T) {
	t.Parallel()
	service := newDegradeService(t)
	server := fakellm.New(t, degradeModel)
	server.SetHang(true)
	ai, err := assistant.New(assistant.Config{
		Endpoint: server.URL(),
		Model:    degradeModel,
		Tools:    tasktools.Source(service),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(ai.Close)
	startHangingJob(t, ai, server)
	ctx := context.Background()
	actor := task.Actor{Kind: task.ActorUser}

	var created task.Task
	withinBound(t, "Create", func() error {
		created, err = service.Create(ctx, degradeSpaceID, actor, task.NewTask{Title: "Water the plants"})
		return err
	})
	withinBound(t, "Get", func() error {
		_, err := service.Get(ctx, degradeSpaceID, created.ID)
		return err
	})
	withinBound(t, "Update", func() error {
		edit := task.Edit{Title: &task.Change[string]{Seen: created.Title, New: "Water the garden"}}
		_, err := service.Update(ctx, degradeSpaceID, actor, created.ID, edit)
		return err
	})
	withinBound(t, "Complete", func() error {
		_, _, err := service.Complete(ctx, degradeSpaceID, actor, created.ID)
		return err
	})
}

// newDegradeService opens a fresh space under t.TempDir() and returns a Service over it. It
// skips the test when git is not installed and closes the space when the test ends.
func newDegradeService(t *testing.T) *task.Service {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	set, err := space.OpenAll(
		context.Background(),
		[]space.Config{{ID: degradeSpaceID, Path: t.TempDir()}},
	)
	if err != nil {
		t.Fatalf("OpenAll() = %v", err)
	}
	t.Cleanup(func() {
		if err := set.Close(); err != nil {
			t.Errorf("Close() = %v", err)
		}
	})
	return task.New(set)
}

// startHangingJob runs a job on ai and waits until the server holds its chat request. The
// job is cancelled when the test ends.
func startHangingJob(t *testing.T, ai *assistant.Assistant, server *fakellm.Server) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		<-finished
	})
	go func() {
		defer close(finished)
		job := assistant.Job{Kind: assistant.KindCapture, SpaceID: degradeSpaceID, Input: "Tidy up."}
		// The job is cancelled at cleanup; how it ends is not under test.
		if _, err := ai.Run(ctx, job); err == nil {
			t.Error("the hanging job succeeded")
		}
	}()

	deadline := time.Now().Add(requestWait)
	for len(server.Requests()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the job's chat request never reached the server")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// withinBound runs operation and fails the test when it errs or takes longer than
// operationBound.
func withinBound(t *testing.T, name string, operation func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- operation() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s() = %v", name, err)
		}
	case <-time.After(operationBound):
		t.Fatalf("%s did not return within %v", name, operationBound)
	}
}
