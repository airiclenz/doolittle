// Package assistant runs the hub's AI: each AI job is one embedded apogee session against
// the configured OpenAI-compatible model server, equipped with exactly the task tools the
// hub hands it and nothing of apogee's own.
package assistant

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/airiclenz/apogee"
)

// Kind names what an AI job is for; it selects the job's reasoning effort.
type Kind string

const (
	// KindCapture turns a quick note into a task.
	KindCapture Kind = "capture"
	// KindTriage sorts and prioritises existing tasks.
	KindTriage Kind = "triage"
	// KindPlan breaks a piece of work into tasks.
	KindPlan Kind = "plan"
)

// streamIdleTimeout bounds how long a streamed reply may stay silent before apogee cuts it
// and re-streams; a local model thinking hard can be quiet for minutes.
const streamIdleTimeout = 5 * time.Minute

// faultFallbackText describes an abandoned turn whose fault apogee reported no text for.
const faultFallbackText = "turn abandoned"

// systemPrompt is the hub's own system prompt. It holds no apogee placeholder, so the
// system message every request carries equals it byte for byte.
//
//go:embed system_prompt.md
var systemPrompt string

// errUpstream marks a job that ended because the model server failed it: unreachable, an
// error status, a cut stream or an unusable reply.
var errUpstream = errors.New("model server failed")

// Job is one request to the AI.
type Job struct {
	// Kind selects the job's reasoning effort.
	Kind Kind
	// SpaceID names the task space the job works in.
	SpaceID string
	// Input is the user's message.
	Input string
	// Stream, when set, receives each chunk of visible answer text as it arrives, from the
	// goroutine running the job. A chunk of a reply that is later re-streamed or that ends
	// in tool calls is passed on too, so the chunks need not add up to Result.Text.
	Stream func(text string)
}

// Result is what a finished job answers.
type Result struct {
	// Text is the AI's final answer: the text of the reply that ended the exchange.
	Text string
	// FirstOutput is how long after the session started the model sent its first output,
	// reasoning or answer text; zero when it sent none.
	FirstOutput time.Duration
}

// settings are the model server settings a session runs against.
type settings struct {
	endpoint string
	model    string
	apiKey   string
	// efforts maps each job kind to its reasoning effort; a kind it lacks sends none, which
	// leaves the model's own default.
	efforts map[Kind]string
}

// runSession runs job as one apogee Agent in Ask-Before mode with the hub's system prompt,
// the kind's effort and exactly the tools in tools (none when nil), and returns the final
// answer. approver decides every tool call that needs approval.
//
// A cancelled or expired ctx ends the run with ctx's error. A turn the model server failed
// ends it with an error wrapping errUpstream and the fault's text.
func runSession(
	ctx context.Context,
	server settings,
	job Job,
	tools *apogee.ToolRegistry,
	approver apogee.Approver,
) (result Result, err error) {
	if tools == nil {
		// A nil registry would let apogee fall back to its own built-in tools.
		tools = apogee.NewToolRegistry()
	}
	sink := &sessionSink{stream: job.Stream, started: time.Now()}
	agent, err := apogee.New(sessionConfig(server, job.Kind, tools, approver, sink))
	if err != nil {
		return Result{}, fmt.Errorf("start session: %w", err)
	}
	defer func() {
		if closeErr := agent.Close(); closeErr != nil && err == nil {
			result, err = Result{}, fmt.Errorf("close session: %w", closeErr)
		}
	}()

	if err := agent.Submit(apogee.UserInput{Text: job.Input}); err != nil {
		return Result{}, fmt.Errorf("submit job: %w", err)
	}
	step, runErr := agent.Run(ctx)
	return sink.outcome(ctx, step, runErr)
}

// sessionConfig builds the apogee configuration for one job.
func sessionConfig(
	server settings,
	kind Kind,
	tools *apogee.ToolRegistry,
	approver apogee.Approver,
	sink apogee.EventSink,
) apogee.Config {
	config := apogee.Config{
		Endpoint:          server.endpoint,
		Model:             server.model,
		APIKey:            server.apiKey,
		Mode:              apogee.ModeAskBefore,
		SystemPrompt:      systemPrompt,
		Tools:             tools,
		Approver:          approver,
		Events:            sink,
		StreamIdleTimeout: streamIdleTimeout,
	}
	config.Profile.Thinking.Effort = apogee.ThinkingEffort(server.efforts[kind])
	return config
}

// sessionSink collects what a session reports: it forwards visible text to the job's
// stream and keeps the time to the first output, the final answer and the last fault text.
type sessionSink struct {
	stream func(text string)
	// started is when the session began; firstOutput is measured from it.
	started time.Time

	mu          sync.Mutex
	firstOutput time.Duration
	answer      string
	fault       string
}

// Emit receives one apogee event.
func (s *sessionSink) Emit(event apogee.Event) {
	switch e := event.(type) {
	case apogee.ReasoningEvent:
		s.markOutput()
	case apogee.TokenEvent:
		s.markOutput()
		if s.stream != nil {
			s.stream(e.Text)
		}
	case apogee.MessageEvent:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.answer = e.Text
	case apogee.ErrorEvent:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.fault = e.Err
	}
}

// markOutput records the time to the first output; later calls keep it.
func (s *sessionSink) markOutput() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.firstOutput == 0 {
		s.firstOutput = max(time.Since(s.started), time.Nanosecond)
	}
}

// outcome maps how apogee's Run ended to the job's result. apogee reports a cancel and an
// abandoned turn in the step result with a nil error, so both are turned into errors here.
func (s *sessionSink) outcome(
	ctx context.Context,
	step apogee.StepResult,
	runErr error,
) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if step.Status == apogee.StatusCancelled {
		return Result{}, context.Canceled
	}
	if runErr != nil {
		return Result{}, fmt.Errorf("run session: %w", runErr)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if step.Faulted {
		fault := s.fault
		if fault == "" {
			fault = faultFallbackText
		}
		return Result{}, fmt.Errorf("%w: %s", errUpstream, fault)
	}
	return Result{Text: s.answer, FirstOutput: s.firstOutput}, nil
}
