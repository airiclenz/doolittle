package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/fakellm"
)

const (
	// waitTimeout bounds how long a test waits for something it expects to happen.
	waitTimeout = 10 * time.Second
	// settleTime gives a goroutine the chance to do something it must not do.
	settleTime = 150 * time.Millisecond
)

func TestAssistant_RunsOneJobAtATime(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	server.SetHang(true)
	assistant := newTestAssistant(t, server, Config{})
	first := startJob(t, assistant, captureJob())
	waitForRequests(t, server, 1)

	second := startJob(t, assistant, captureJob())
	time.Sleep(settleTime)
	if got := len(server.Requests()); got != 1 {
		t.Fatalf("the server saw %d requests while the first job ran, want 1", got)
	}

	first.cancel()
	first.wait(t)
	waitForRequests(t, server, 2)
	second.cancel()
	second.wait(t)
}

func TestAssistant_RunsJobsInArrivalOrder(t *testing.T) {
	t.Parallel()
	server := fakellm.New(
		t,
		testModel,
		fakellm.Turn{Text: "first"},
		fakellm.Turn{Text: "second"},
		fakellm.Turn{Text: "third"},
	)
	server.SetHang(true)
	assistant := newTestAssistant(t, server, Config{})
	blocker := startJob(t, assistant, captureJob())
	waitForRequests(t, server, 1)
	server.SetHang(false)

	var queued []*runningJob
	for range 3 {
		queued = append(queued, startJob(t, assistant, captureJob()))
		// Lets each Run join the queue before the next one arrives.
		time.Sleep(settleTime)
	}
	blocker.cancel()

	for i, want := range []string{"first", "second", "third"} {
		outcome := queued[i].wait(t)
		if outcome.err != nil || outcome.result.Text != want {
			t.Errorf("job %d = (%q, %v), want (%q, nil)", i+1, outcome.result.Text, outcome.err, want)
		}
	}
}

func TestAssistant_RefusesOneJobPastAFullQueue(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	server.SetHang(true)
	assistant := newTestAssistant(t, server, Config{})
	running := startJob(t, assistant, captureJob())
	waitForRequests(t, server, 1)

	jobs := startJobs(t, assistant, queueSize+1)
	// Once one Run has returned, every other Run has joined the queue or been refused.
	firstFinished(t, jobs)
	cancelAll(append(jobs, running))

	busy := 0
	for _, job := range jobs {
		outcome := job.wait(t)
		switch {
		case errors.Is(outcome.err, ErrBusy):
			busy++
		case !errors.Is(outcome.err, context.Canceled):
			t.Errorf("Run error = %v, want %v or %v", outcome.err, ErrBusy, context.Canceled)
		}
	}
	if busy != 1 {
		t.Errorf("%d jobs refused with ErrBusy, want exactly 1", busy)
	}
	running.wait(t)
}

func TestAssistant_CancelledWaitingJobsFreeTheirSlots(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel, fakellm.Turn{Text: "accepted"})
	server.SetHang(true)
	assistant := newTestAssistant(t, server, Config{})
	running := startJob(t, assistant, captureJob())
	waitForRequests(t, server, 1)

	jobs := startJobs(t, assistant, queueSize+1)
	// A refusal means the other queueSize jobs fill the queue.
	refused := firstFinished(t, jobs)
	if !errors.Is(refused.outcome.err, ErrBusy) {
		t.Fatalf("first job to finish ended with %v, want %v", refused.outcome.err, ErrBusy)
	}
	for _, job := range jobs {
		if job == refused {
			continue
		}
		job.cancel()
		if outcome := job.wait(t); !errors.Is(outcome.err, context.Canceled) {
			t.Fatalf("waiting job ended with %v, want %v", outcome.err, context.Canceled)
		}
	}

	server.SetHang(false)
	next := startJob(t, assistant, captureJob())
	running.cancel()
	running.wait(t)
	if outcome := next.wait(t); outcome.err != nil || outcome.result.Text != "accepted" {
		t.Errorf("job after the queue emptied = (%q, %v), want (%q, nil)",
			outcome.result.Text, outcome.err, "accepted")
	}
}

func TestAssistant_CancelledWaitingJobNeverReachesTheServer(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel, fakellm.Turn{Text: "ok"})
	server.SetHang(true)
	assistant := newTestAssistant(t, server, Config{})
	running := startJob(t, assistant, captureJob())
	waitForRequests(t, server, 1)
	waiting := startJob(t, assistant, captureJob())
	time.Sleep(settleTime)

	waiting.cancel()
	if outcome := waiting.wait(t); !errors.Is(outcome.err, context.Canceled) {
		t.Fatalf("waiting job ended with %v, want %v", outcome.err, context.Canceled)
	}
	server.SetHang(false)
	running.cancel()
	running.wait(t)
	after := startJob(t, assistant, captureJob())
	if outcome := after.wait(t); outcome.err != nil {
		t.Fatalf("job after the cancelled one: %v", outcome.err)
	}

	if got := len(server.Requests()); got != 2 {
		t.Errorf("the server saw %d requests, want 2: the cancelled job must send none", got)
	}
}

func TestAssistant_CloseEndsRunningAndWaitingJobs(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	server.SetHang(true)
	assistant := newTestAssistant(t, server, Config{})
	running := startJob(t, assistant, captureJob())
	waitForRequests(t, server, 1)
	waiting := startJob(t, assistant, captureJob())
	time.Sleep(settleTime)

	closed := make(chan struct{})
	go func() {
		assistant.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(waitTimeout):
		t.Fatal("Close did not return")
	}

	for name, job := range map[string]*runningJob{"running": running, "waiting": waiting} {
		if outcome := job.wait(t); !errors.Is(outcome.err, ErrClosed) {
			t.Errorf("%s job ended with %v, want %v", name, outcome.err, ErrClosed)
		}
	}
	if _, err := assistant.Run(context.Background(), captureJob()); !errors.Is(err, ErrClosed) {
		t.Errorf("Run after Close = %v, want %v", err, ErrClosed)
	}
	assistant.Close()
}

func TestRefuseWrites_Denies(t *testing.T) {
	t.Parallel()

	decision, err := refuseWrites{}.Approve(context.Background(), apogee.ApprovalRequest{Tool: "write"})

	if err != nil || decision != apogee.ApprovalDeny {
		t.Errorf("Approve = (%q, %v), want (%q, nil)", decision, err, apogee.ApprovalDeny)
	}
}

func TestAssistant_DefaultApproverDeniesAWrite(t *testing.T) {
	t.Parallel()
	server := fakellm.New(
		t,
		testModel,
		fakellm.Turn{ToolCalls: []fakellm.ToolCall{{Name: writeToolName, Arguments: `{}`}}},
		fakellm.Turn{Text: "I could not add it."},
	)
	tool := &writeTool{}
	tools := func(context.Context, Kind, string) (*apogee.ToolRegistry, error) {
		registry := apogee.NewToolRegistry()
		if err := registry.Register(tool); err != nil {
			return nil, err
		}
		return registry, nil
	}
	assistant := newTestAssistant(t, server, Config{Tools: tools})

	if _, err := assistant.Run(context.Background(), captureJob()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if tool.executions.Load() != 0 {
		t.Error("the denied tool ran")
	}
	requests := server.Requests()
	if len(requests) < 2 {
		t.Fatalf("the server saw %d requests, want the tool result in a second one", len(requests))
	}
	var second wireRequest
	if err := json.Unmarshal(requests[1], &second); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	if !hasToolResult(second, "tool call denied by approver") {
		t.Errorf("second request carries no denial tool result: %+v", second.Messages)
	}
}

func TestNew_RefusesAnUnknownEffort(t *testing.T) {
	t.Parallel()

	_, err := New(Config{Efforts: map[Kind]string{KindCapture: "enormous"}})

	if err == nil {
		t.Error("New accepted an unknown effort name")
	}
}

func TestNew_RefusesAnUnknownKind(t *testing.T) {
	t.Parallel()

	_, err := New(Config{Efforts: map[Kind]string{"summarise": "low"}})

	if err == nil {
		t.Error("New accepted an effort for an unknown job kind")
	}
}

func newTestAssistant(t *testing.T, server *fakellm.Server, config Config) *Assistant {
	t.Helper()
	config.Endpoint = server.URL()
	config.Model = testModel
	config.Efforts = testEfforts
	assistant, err := New(config)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(assistant.Close)
	return assistant
}

// runningJob is one Run call in flight on its own goroutine.
type runningJob struct {
	cancel   context.CancelFunc
	finished chan struct{}
	outcome  jobOutcome
}

// startJob calls Run with job on a new goroutine, under a context the test cancels.
func startJob(t *testing.T, assistant *Assistant, job Job) *runningJob {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	running := &runningJob{cancel: cancel, finished: make(chan struct{})}
	go func() {
		defer close(running.finished)
		running.outcome.result, running.outcome.err = assistant.Run(ctx, job)
	}()
	return running
}

// startJobs starts count jobs at once.
func startJobs(t *testing.T, assistant *Assistant, count int) []*runningJob {
	t.Helper()
	jobs := make([]*runningJob, 0, count)
	for range count {
		jobs = append(jobs, startJob(t, assistant, captureJob()))
	}
	return jobs
}

// wait returns the job's outcome once its Run has returned.
func (r *runningJob) wait(t *testing.T) jobOutcome {
	t.Helper()
	select {
	case <-r.finished:
		return r.outcome
	case <-time.After(waitTimeout):
		t.Fatal("Run did not return")
		return jobOutcome{}
	}
}

func cancelAll(jobs []*runningJob) {
	for _, job := range jobs {
		job.cancel()
	}
}

// firstFinished returns the first of jobs whose Run returns.
func firstFinished(t *testing.T, jobs []*runningJob) *runningJob {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		for _, job := range jobs {
			select {
			case <-job.finished:
				return job
			default:
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("no Run returned")
	return nil
}

// waitForRequests waits until the server has received count chat requests.
func waitForRequests(t *testing.T, server *fakellm.Server, count int) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for len(server.Requests()) < count {
		if time.Now().After(deadline) {
			t.Fatalf("the server saw %d chat requests, want %d", len(server.Requests()), count)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// hasToolResult reports whether request carries a tool message with exactly content.
func hasToolResult(request wireRequest, content string) bool {
	for _, message := range request.Messages {
		if message.Role == "tool" && message.Content == content {
			return true
		}
	}
	return false
}

const writeToolName = "add_task"

// writeTool is a write tool that counts how often it runs.
type writeTool struct {
	executions atomic.Int32
}

func (*writeTool) Name() string        { return writeToolName }
func (*writeTool) Description() string { return "Adds a task." }
func (*writeTool) ReadOnly() bool      { return false }

func (*writeTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{}}`)
}

func (w *writeTool) Execute(_ context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	w.executions.Add(1)
	return apogee.ToolResult{CallID: call.ID, Content: "added"}, nil
}
