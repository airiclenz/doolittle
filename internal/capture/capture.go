// Package capture turns text the user jots down into a task: it saves the
// text in the inbox at once and then has the AI propose how to file it.
package capture

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"text/template"
	"time"
	"unicode"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/proposal"
	"github.com/airiclenz/doolittle/internal/task"
)

const (
	// titleLimit is the most runes a captured task's title takes from the
	// text's first line.
	titleLimit = 80

	// fenceCharacter is the character the fence around notes that would
	// otherwise open a Log is made of.
	fenceCharacter = "`"

	// minFenceLength is the shortest run of fenceCharacter that fences code.
	minFenceLength = 3

	// promptDateLayout is how the prompt writes today's date.
	promptDateLayout = "Monday, 2006-01-02"
)

//go:embed capture_prompt.md
var promptText string

// promptTemplate builds a capture job's input from the embedded prompt.
var promptTemplate = template.Must(template.New("capture").Parse(promptText))

// promptData is what promptTemplate fills in.
type promptData struct {
	// TaskID is the id of the task the text was saved as.
	TaskID string

	// Today is the date the job runs on, as promptDateLayout writes it.
	Today string

	// Text is the captured text, trimmed.
	Text string
}

// Service saves captured text as inbox tasks and runs one capture job per
// task in the background, each leaving a proposal for its task. It is safe
// for concurrent use.
type Service struct {
	tasks  *task.Service
	runner *proposal.Runner
	logger *slog.Logger

	// jobsCtx is the context capture jobs run under; Close cancels it.
	jobsCtx context.Context
	// cancelJobs cancels jobsCtx.
	cancelJobs context.CancelFunc
	// jobs counts the capture jobs still running.
	jobs sync.WaitGroup

	mu       sync.Mutex
	isClosed bool
}

// New returns a Service that writes tasks through tasks and proposes their
// parse through runner. logger receives a Warn line per capture job that
// fails; nil discards them.
func New(tasks *task.Service, runner *proposal.Runner, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	jobsCtx, cancelJobs := context.WithCancel(context.Background())
	return &Service{
		tasks:      tasks,
		runner:     runner,
		logger:     logger,
		jobsCtx:    jobsCtx,
		cancelJobs: cancelJobs,
	}
}

// Capture saves text as a task in the inbox of the space spaceID on behalf of
// actor and returns it as written, without waiting for the AI. The title is
// the first non-blank line, trimmed and cut at a word boundary to titleLimit
// runes; when the trimmed text holds more than that title, all of it also
// becomes the notes, inside a code fence when it holds a "## Log" line that
// would otherwise open the task's Log. A capture job then runs in the
// background and leaves a proposal for the task; its failure is logged, never
// returned. After Close, Capture still saves the task but starts no job.
//
// Capture fails with an error matching task.ErrInvalid for blank text, and
// otherwise as task.Service.Create does.
func (s *Service) Capture(
	ctx context.Context,
	spaceID string,
	actor task.Actor,
	text string,
) (task.Task, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return task.Task{}, fmt.Errorf("%w: nothing to capture", task.ErrInvalid)
	}
	created, err := s.save(ctx, spaceID, actor, text)
	if err != nil {
		return task.Task{}, err
	}

	s.startJob(spaceID, created.ID, text)
	return created, nil
}

// Close cancels the running capture jobs and returns once they have ended.
// Later calls return at once.
func (s *Service) Close() {
	s.mu.Lock()
	s.isClosed = true
	s.mu.Unlock()

	s.cancelJobs()
	s.jobs.Wait()
}

// save creates the inbox task for the trimmed, non-blank text.
func (s *Service) save(
	ctx context.Context,
	spaceID string,
	actor task.Actor,
	text string,
) (task.Task, error) {
	spec := task.NewTask{Title: titleOf(text)}
	if text != spec.Title {
		spec.Notes = text
	}
	created, err := s.tasks.Create(ctx, spaceID, actor, spec)
	if err == nil || spec.Notes == "" || !errors.Is(err, task.ErrInvalid) {
		return created, err
	}

	// Notes holding a "## Log" line would open the task's Log, which Create
	// refuses; fenced, the text is still saved as written. Were the refusal
	// for anything else, the retry fails the same way and reports it.
	spec.Notes = fenced(text)
	return s.tasks.Create(ctx, spaceID, actor, spec)
}

// startJob runs the capture job for the task taskID in the background, unless
// the service is closed.
func (s *Service) startJob(spaceID string, taskID string, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isClosed {
		return
	}
	s.jobs.Go(func() { s.runJob(spaceID, taskID, text) })
}

// runJob asks the AI to propose how to file the task taskID and logs a
// failure at Warn.
func (s *Service) runJob(spaceID string, taskID string, text string) {
	input, err := promptFor(taskID, text, time.Now())
	if err == nil {
		_, _, err = s.runner.Propose(s.jobsCtx, assistant.Job{
			Kind:    assistant.KindCapture,
			SpaceID: spaceID,
			Input:   input,
		})
	}
	if err != nil {
		s.logger.Warn(
			"capture job failed",
			slog.String("space", spaceID),
			slog.String("task", taskID),
			slog.Any("error", err),
		)
	}
}

// promptFor returns a capture job's input for the task taskID saved from
// text, on the day of now.
func promptFor(taskID string, text string, now time.Time) (string, error) {
	var input strings.Builder
	err := promptTemplate.Execute(&input, promptData{
		TaskID: taskID,
		Today:  now.Format(promptDateLayout),
		Text:   text,
	})
	if err != nil {
		return "", fmt.Errorf("build capture prompt: %w", err)
	}
	return input.String(), nil
}

// titleOf returns the title of a task captured from the trimmed, non-blank
// text: its first line, trimmed, cut to titleLimit runes at the last space
// that keeps it within them, or hard at titleLimit when there is none.
func titleOf(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	runes := []rune(strings.TrimSpace(line))
	if len(runes) <= titleLimit {
		return string(runes)
	}

	// A space right after the limit ends a word that still fits.
	cut := titleLimit
	for index := titleLimit; index > 0; index-- {
		if unicode.IsSpace(runes[index]) {
			cut = index
			break
		}
	}
	return strings.TrimRightFunc(string(runes[:cut]), unicode.IsSpace)
}

// fenced returns text inside a fenced code block whose fence is longer than
// any run of the fence character a line of text starts with, so no line of
// text can close it.
func fenced(text string) string {
	longest := 0
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		run := len(trimmed) - len(strings.TrimLeft(trimmed, fenceCharacter))
		longest = max(longest, run)
	}
	fence := strings.Repeat(fenceCharacter, max(minFenceLength, longest+1))
	return fence + "\n" + text + "\n" + fence
}
