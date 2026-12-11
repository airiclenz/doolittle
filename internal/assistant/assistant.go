package assistant

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/airiclenz/apogee"
)

// queueSize is how many jobs may wait behind the running one; one more is refused with
// ErrBusy.
const queueSize = 32

// ToolSource hands a job the tools it may use, chosen by the job's kind and task space. The
// registry it returns is the job's whole tool set: nil or empty means the job has no tools.
type ToolSource func(ctx context.Context, kind Kind, spaceID string) (*apogee.ToolRegistry, error)

// Config configures an Assistant.
type Config struct {
	// Endpoint is the OpenAI-compatible model server's base URL.
	Endpoint string
	// Model names the model to ask.
	Model string
	// APIKey authenticates against the model server; empty sends none.
	APIKey string
	// Efforts maps a job kind to the name of its reasoning effort ("low", "high", ...); a
	// kind it lacks sends none, which leaves the model's own default.
	Efforts map[Kind]string
	// Tools hands each job its tools; nil gives every job none.
	Tools ToolSource
	// Approver decides each tool call that needs approval; nil refuses every one of them.
	Approver apogee.Approver
	// Logger receives a line per finished job and per change of AI status; nil discards them.
	Logger *slog.Logger
}

// Assistant runs AI jobs strictly one at a time, in arrival order. Up to queueSize jobs wait
// behind the running one; a waiting job leaves the queue as soon as its context ends. Before
// each job it probes the model server, and a job the server does not answer for fails at
// once with ErrUnavailable.
type Assistant struct {
	// isDisabled marks an assistant made by Disabled: it has no model server and no worker.
	isDisabled bool

	server   settings
	tools    ToolSource
	approver apogee.Approver
	logger   *slog.Logger

	// wake tells the worker a job was added; it holds at most one pending signal.
	wake chan struct{}
	// stop is closed by Close to end the worker.
	stop chan struct{}
	// workerDone is closed when the worker has returned.
	workerDone chan struct{}

	mu       sync.Mutex
	waiting  []*pendingJob
	isClosed bool
	// cancelRunning cancels the running job, with ErrClosed as its cause; nil while idle.
	cancelRunning context.CancelCauseFunc

	statusMu sync.Mutex
	// status is what the last probe recorded.
	status Status
	// hasProbed is set once a probe has recorded a status, which is always logged.
	hasProbed bool
}

// pendingJob is one accepted job and the channel its outcome is delivered on.
type pendingJob struct {
	ctx  context.Context
	job  Job
	done chan jobOutcome
}

// jobOutcome is how a job ended.
type jobOutcome struct {
	result Result
	err    error
}

// New validates config and starts an Assistant. It refuses an Efforts entry for a kind it
// does not know or with an effort name apogee does not know.
func New(config Config) (*Assistant, error) {
	efforts, err := validEfforts(config.Efforts)
	if err != nil {
		return nil, err
	}
	approver := config.Approver
	if approver == nil {
		approver = refuseWrites{}
	}
	logger := config.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	assistant := &Assistant{
		server: settings{
			endpoint: config.Endpoint,
			model:    config.Model,
			apiKey:   config.APIKey,
			efforts:  efforts,
		},
		tools:      config.Tools,
		approver:   approver,
		logger:     logger,
		wake:       make(chan struct{}, 1),
		stop:       make(chan struct{}),
		workerDone: make(chan struct{}),
		status:     StatusUnavailable,
	}
	go assistant.work()
	return assistant, nil
}

// Disabled returns the assistant of a hub with no model server configured: its Run always
// fails with ErrUnavailable, its Status is always StatusDisabled, and its Check and Close do
// nothing.
func Disabled() *Assistant {
	return &Assistant{isDisabled: true, status: StatusDisabled}
}

// validEfforts checks each configured effort and returns a copy of the map.
func validEfforts(efforts map[Kind]string) (map[Kind]string, error) {
	checked := make(map[Kind]string, len(efforts))
	for kind, effort := range efforts {
		switch kind {
		case KindCapture, KindTriage, KindPlan:
		default:
			return nil, fmt.Errorf("effort for unknown job kind %q", kind)
		}
		if !apogee.ThinkingEffort(effort).Valid() {
			return nil, fmt.Errorf("unknown effort %q for job kind %q", effort, kind)
		}
		checked[kind] = effort
	}
	return checked, nil
}

// Run queues job and waits for its result. It fails at once with ErrBusy when queueSize jobs
// are already waiting, and with ErrClosed once the assistant is closed. When ctx ends while
// the job waits, the job leaves the queue and Run returns ctx's error; when it ends while the
// job runs, the run is cancelled. A job still waiting or running when Close is called ends
// with ErrClosed.
//
// A job whose pre-run probe of the model server fails ends at once with an error wrapping
// ErrUnavailable. A job the server fails mid-run is followed by another probe: when that
// fails too, the job's error is returned wrapped in ErrUnavailable; when it succeeds, the
// job's error is returned as it is. On an assistant made by Disabled, Run always fails with
// ErrUnavailable.
func (a *Assistant) Run(ctx context.Context, job Job) (Result, error) {
	if a.isDisabled {
		return Result{}, ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	pending := &pendingJob{ctx: ctx, job: job, done: make(chan jobOutcome, 1)}
	if err := a.enqueue(pending); err != nil {
		return Result{}, err
	}

	select {
	case outcome := <-pending.done:
		return outcome.result, outcome.err
	case <-ctx.Done():
		if a.withdraw(pending) {
			return Result{}, ctx.Err()
		}
		// The worker has taken the job: its run follows ctx and ends shortly.
		outcome := <-pending.done
		return outcome.result, outcome.err
	}
}

// Close stops taking jobs, cancels the running job, fails every waiting job with ErrClosed
// and returns once the worker has stopped. Later calls only wait for the worker. On an
// assistant made by Disabled it does nothing.
func (a *Assistant) Close() {
	if a.isDisabled {
		return
	}
	a.mu.Lock()
	if a.isClosed {
		a.mu.Unlock()
		<-a.workerDone
		return
	}
	a.isClosed = true
	waiting := a.waiting
	a.waiting = nil
	cancelRunning := a.cancelRunning
	a.mu.Unlock()

	close(a.stop)
	if cancelRunning != nil {
		cancelRunning(ErrClosed)
	}
	for _, pending := range waiting {
		pending.done <- jobOutcome{err: ErrClosed}
	}
	<-a.workerDone
}

// enqueue adds pending to the waiting list and wakes the worker.
func (a *Assistant) enqueue(pending *pendingJob) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.isClosed {
		return ErrClosed
	}
	if len(a.waiting) >= queueSize {
		return ErrBusy
	}
	a.waiting = append(a.waiting, pending)
	select {
	case a.wake <- struct{}{}:
	default:
		// A signal is already pending; the worker drains the whole list on it.
	}
	return nil
}

// withdraw removes pending from the waiting list and reports whether it was still there.
func (a *Assistant) withdraw(pending *pendingJob) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	index := slices.Index(a.waiting, pending)
	if index < 0 {
		return false
	}
	a.waiting = slices.Delete(a.waiting, index, index+1)
	return true
}

// work runs waiting jobs one at a time until Close.
func (a *Assistant) work() {
	defer close(a.workerDone)
	for {
		pending, runCtx, ok := a.next()
		if !ok {
			return
		}
		pending.done <- a.runJob(runCtx, pending)
		a.finishRunning()
	}
}

// next blocks until a job waits or the assistant closes. It takes the first waiting job and
// returns it with the context its run follows: the job's own, also cancelled by Close.
func (a *Assistant) next() (*pendingJob, context.Context, bool) {
	for {
		a.mu.Lock()
		if a.isClosed {
			a.mu.Unlock()
			return nil, nil, false
		}
		if len(a.waiting) > 0 {
			pending := a.waiting[0]
			a.waiting = slices.Delete(a.waiting, 0, 1)
			runCtx, cancel := context.WithCancelCause(pending.ctx)
			a.cancelRunning = cancel
			a.mu.Unlock()
			return pending, runCtx, true
		}
		a.mu.Unlock()

		select {
		case <-a.wake:
		case <-a.stop:
		}
	}
}

// finishRunning releases the finished job's context.
func (a *Assistant) finishRunning() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancelRunning(nil)
	a.cancelRunning = nil
}

// runJob runs one job and logs how it ended. A run cancelled by Close ends with ErrClosed.
func (a *Assistant) runJob(runCtx context.Context, pending *pendingJob) jobOutcome {
	started := time.Now()
	result, err := a.runChecked(runCtx, pending.job)
	if err != nil && pending.ctx.Err() == nil && context.Cause(runCtx) == ErrClosed {
		err = ErrClosed
	}

	attributes := []any{
		slog.String("kind", string(pending.job.Kind)),
		slog.String("space", pending.job.SpaceID),
		slog.Duration("elapsed", time.Since(started)),
	}
	if err != nil {
		a.logger.Warn("ai job failed", append(attributes, slog.Any("error", err))...)
	} else {
		a.logger.Info("ai job done", attributes...)
	}
	return jobOutcome{result: result, err: err}
}

// runChecked runs job when a probe finds the model server answering. When the run fails
// upstream it probes again, and wraps the run's error in ErrUnavailable when that probe
// fails: a fault on a server that still answers is the job's own.
func (a *Assistant) runChecked(ctx context.Context, job Job) (Result, error) {
	if err := a.probe(ctx); err != nil {
		return Result{}, err
	}
	result, err := a.runWithTools(ctx, job)
	if !errors.Is(err, errUpstream) {
		return result, err
	}
	if probeErr := a.probe(ctx); errors.Is(probeErr, ErrUnavailable) {
		return Result{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return result, err
}

// runWithTools fetches the job's tools and runs it as one session.
func (a *Assistant) runWithTools(ctx context.Context, job Job) (Result, error) {
	var tools *apogee.ToolRegistry
	if a.tools != nil {
		registry, err := a.tools(ctx, job.Kind, job.SpaceID)
		if err != nil {
			return Result{}, fmt.Errorf("tools for %s job: %w", job.Kind, err)
		}
		tools = registry
	}
	return runSession(ctx, a.server, job, tools, a.approver)
}

// refuseWrites is the default Approver: it denies every tool call that needs approval, which
// in Ask-Before mode is every call of a tool that is not read-only. No task tool asks for
// approval now, since the write tools only record proposed changes the user accepts later;
// it stays as the safety default for any tool that would write. It gives no reason, so the
// model reads apogee's own fixed denial text.
type refuseWrites struct{}

// Approve denies the call.
func (refuseWrites) Approve(context.Context, apogee.ApprovalRequest) (apogee.ApprovalDecision, error) {
	return apogee.ApprovalDeny, nil
}
