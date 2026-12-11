package assistant_test

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/config"
	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/task"
	"github.com/airiclenz/doolittle/internal/tasktools"
	"github.com/airiclenz/doolittle/internal/timefield"
)

const (
	// probeEndpointEnv names the model server's base URL; the probe skips when it is unset.
	probeEndpointEnv = "HUB_AI_PROBE_ENDPOINT"
	// probeModelEnv names the model to ask; config.DefaultModel when unset.
	probeModelEnv = "HUB_AI_PROBE_MODEL"
	// probeAPIKeyEnv holds the model server's API key; none is sent when unset.
	probeAPIKeyEnv = "HUB_AI_PROBE_API_KEY"

	// probeSpaceID is the id of the one space the probe opens.
	probeSpaceID = "home"
	// probeJobTimeout bounds each probe job.
	probeJobTimeout = 15 * time.Minute

	// probeCaptureInput is a short free-text line naming two tasks and a date.
	probeCaptureInput = "Call the plumber about the leaking tap and renew the car insurance by 2026-12-18."
	// probePlanInput asks for a day plan over the seeded tasks.
	probePlanInput = "Plan my day from my open tasks."
)

// TestLatencyProbe measures how fast the real model server answers a capture-style job
// (effort low) and a plan-style job (effort high), each with its kind's real task tools over
// a seeded temp space. For each it logs the time to the first output (reasoning or answer
// text), the time to the first answer text and the total time; it asserts nothing about
// timing.
//
// It skips unless HUB_AI_PROBE_ENDPOINT is set. HUB_AI_PROBE_MODEL overrides the model and
// HUB_AI_PROBE_API_KEY supplies an API key. The model server is shared: set the variable only
// when the owner knows the server is free, or both the timings and the server's other users
// suffer. Run it with
//
//	HUB_AI_PROBE_ENDPOINT=http://host:port go test ./internal/assistant/ -run TestLatencyProbe -v
func TestLatencyProbe(t *testing.T) {
	endpoint := os.Getenv(probeEndpointEnv)
	if endpoint == "" {
		t.Skipf("%s is not set; the probe runs only against a model server the owner knows is free", probeEndpointEnv)
	}
	model := os.Getenv(probeModelEnv)
	if model == "" {
		model = config.DefaultModel
	}
	service := newProbeService(t)
	seedProbeTasks(t, service)
	ai, err := assistant.New(assistant.Config{
		Endpoint: endpoint,
		Model:    model,
		APIKey:   os.Getenv(probeAPIKeyEnv),
		Efforts: map[assistant.Kind]string{
			assistant.KindCapture: "low",
			assistant.KindPlan:    "high",
		},
		Tools: tasktools.Source(service),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(ai.Close)
	t.Logf("model server %s, model %s", endpoint, model)

	runProbeJob(t, ai, assistant.KindCapture, "low", probeCaptureInput)
	runProbeJob(t, ai, assistant.KindPlan, "high", probePlanInput)
}

// runProbeJob runs one job of kind on ai, with a proposal draft in its context so the job
// gets its write tools as it would in the hub, and logs its timings. A job that fails is
// reported as a test error.
func runProbeJob(t *testing.T, ai *assistant.Assistant, kind assistant.Kind, effort, input string) {
	t.Helper()
	timed, cancel := context.WithTimeout(context.Background(), probeJobTimeout)
	defer cancel()
	ctx := proposal.WithDraft(timed, proposal.NewDraft(probeSpaceID))
	var firstAnswer firstTime
	started := time.Now()

	result, err := ai.Run(ctx, assistant.Job{
		Kind:    kind,
		SpaceID: probeSpaceID,
		Input:   input,
		Stream:  func(string) { firstAnswer.mark() },
	})
	total := time.Since(started)

	if err != nil {
		t.Errorf("%s job (effort %s) failed after %v: %v", kind, effort, total, err)
		return
	}
	t.Logf(
		"%s job (effort %s): first output %v after the session started; "+
			"first answer text %v and total %v after Run was called",
		kind, effort, result.FirstOutput, firstAnswer.since(started), total,
	)
	t.Logf("%s job answer: %s", kind, result.Text)
}

// firstTime records when something first happened; it is safe for concurrent use.
type firstTime struct {
	mu sync.Mutex
	at time.Time
}

// mark records the current time unless a time is already recorded.
func (f *firstTime) mark() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.at.IsZero() {
		f.at = time.Now()
	}
}

// since describes how long after start the recorded time lies, or that none was recorded.
func (f *firstTime) since(start time.Time) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.at.IsZero() {
		return "never"
	}
	return f.at.Sub(start).String()
}

// newProbeService opens a fresh space under t.TempDir() and returns a Service over it. It
// skips the test when git is not installed and closes the space when the test ends.
func newProbeService(t *testing.T) *task.Service {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	set, err := space.OpenAll(
		context.Background(),
		[]space.Config{{ID: probeSpaceID, Path: t.TempDir()}},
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

// seedProbeTasks writes 20 tasks: eight loose ones in the inbox and two projects of five
// tasks each, some of them due soon.
func seedProbeTasks(t *testing.T, service *task.Service) {
	t.Helper()
	inbox := []string{
		"Water the plants",
		"Book a haircut",
		"Reply to the landlord's email",
		"Pick up the dry cleaning",
		"Back up the laptop",
		"Return the library books",
		"Buy a birthday present for Sam",
		"Schedule the annual check-up",
	}
	projects := map[string][]string{
		"Move to the new flat": {
			"Order moving boxes",
			"Book the moving van",
			"Cancel the old internet contract",
			"Register the new address",
			"Pack the kitchen",
		},
		"File the tax return": {
			"Collect last year's payslips",
			"Find the donation receipts",
			"Download the bank statements",
			"Fill in the tax form",
			"Submit the tax return",
		},
	}

	for index, title := range inbox {
		createProbeTask(t, service, task.NewTask{Title: title, Due: probeDue(t, index)})
	}
	for project, children := range projects {
		parent := createProbeTask(t, service, task.NewTask{Title: project})
		for index, title := range children {
			createProbeTask(t, service, task.NewTask{
				Parent: parent.ID,
				Title:  title,
				Due:    probeDue(t, index),
			})
		}
	}
}

// probeDue gives every third task a due date index days from today; nil for the rest.
func probeDue(t *testing.T, index int) *timefield.Moment {
	t.Helper()
	if index%3 != 0 {
		return nil
	}
	day := time.Now().AddDate(0, 0, index).Format(time.DateOnly)
	due, err := timefield.ParseMoment(day)
	if err != nil {
		t.Fatalf("ParseMoment(%q) = %v", day, err)
	}
	return &due
}

// createProbeTask creates spec in the probe space as the user and fails the test when the
// write fails.
func createProbeTask(t *testing.T, service *task.Service, spec task.NewTask) task.Task {
	t.Helper()
	actor := task.Actor{Kind: task.ActorUser}
	created, err := service.Create(context.Background(), probeSpaceID, actor, spec)
	if err != nil {
		t.Fatalf("Create(%q) = %v", spec.Title, err)
	}
	return created
}
