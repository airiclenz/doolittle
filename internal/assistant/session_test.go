package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/fakellm"
)

const testModel = "test-model"

// testEfforts gives every kind a distinct effort, so a request shows which kind it ran as.
var testEfforts = map[Kind]string{
	KindCapture: "low",
	KindTriage:  "medium",
	KindPlan:    "high",
}

// wireRequest is the part of a chat request body the tests read.
type wireRequest struct {
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	Tools              []json.RawMessage `json:"tools"`
	ChatTemplateKwargs map[string]any    `json:"chat_template_kwargs"`
}

func TestRunSession_SystemMessageIsTheEmbeddedPrompt(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel, fakellm.Turn{Text: "ok"})

	_, err := runSession(context.Background(), testSettings(server), captureJob(), nil, allowAll{})

	if err != nil {
		t.Fatalf("runSession: %v", err)
	}
	request := firstRequest(t, server)
	if len(request.Messages) == 0 || request.Messages[0].Role != "system" {
		t.Fatalf("first message is not a system message: %+v", request.Messages)
	}
	if got := request.Messages[0].Content; got != systemPrompt {
		t.Errorf("system message = %q, want the embedded prompt %q", got, systemPrompt)
	}
}

func TestRunSession_RequestCarriesTheKindsEffort(t *testing.T) {
	t.Parallel()
	for kind, effort := range testEfforts {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			server := fakellm.New(t, testModel, fakellm.Turn{Text: "ok"})
			job := Job{Kind: kind, Input: "hello"}

			_, err := runSession(context.Background(), testSettings(server), job, nil, allowAll{})

			if err != nil {
				t.Fatalf("runSession: %v", err)
			}
			got := firstRequest(t, server).ChatTemplateKwargs["reasoning_effort"]
			if got != effort {
				t.Errorf("reasoning_effort = %v, want %q", got, effort)
			}
		})
	}
}

func TestRunSession_EmptyRegistryOffersNoTools(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel, fakellm.Turn{Text: "ok"})

	_, err := runSession(
		context.Background(),
		testSettings(server),
		captureJob(),
		apogee.NewToolRegistry(),
		allowAll{},
	)

	if err != nil {
		t.Fatalf("runSession: %v", err)
	}
	if tools := firstRequest(t, server).Tools; len(tools) != 0 {
		t.Errorf("request offers %d tools, want none", len(tools))
	}
}

func TestRunSession_StreamedTextReachesResultAndStream(t *testing.T) {
	t.Parallel()
	const answer = "Three tasks are due today."
	server := fakellm.New(t, testModel, fakellm.Turn{Text: answer})
	var streamed recorder
	job := captureJob()
	job.Stream = streamed.add

	result, err := runSession(context.Background(), testSettings(server), job, nil, allowAll{})

	if err != nil {
		t.Fatalf("runSession: %v", err)
	}
	if result.Text != answer {
		t.Errorf("Result.Text = %q, want %q", result.Text, answer)
	}
	if got := streamed.text(); got != answer {
		t.Errorf("streamed text = %q, want %q", got, answer)
	}
}

func TestRunSession_StreamedTurnSetsFirstOutput(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel, fakellm.Turn{Text: "ok"})
	started := time.Now()

	result, err := runSession(context.Background(), testSettings(server), captureJob(), nil, allowAll{})

	if err != nil {
		t.Fatalf("runSession: %v", err)
	}
	if result.FirstOutput <= 0 || result.FirstOutput > time.Since(started) {
		t.Errorf("Result.FirstOutput = %v, want a positive duration within the run", result.FirstOutput)
	}
}

func TestSessionSink_FirstReasoningSetsFirstOutput(t *testing.T) {
	t.Parallel()
	sink := &sessionSink{started: time.Now()}

	sink.Emit(apogee.ReasoningEvent{Text: "thinking"})
	first := sink.firstOutput
	sink.Emit(apogee.TokenEvent{Text: "answer"})

	if first <= 0 {
		t.Fatalf("firstOutput after a ReasoningEvent = %v, want a positive duration", first)
	}
	if sink.firstOutput != first {
		t.Errorf("firstOutput = %v after a later TokenEvent, want it kept at %v", sink.firstOutput, first)
	}
}

func TestRunSession_CancelledContextEndsWithItsError(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel)
	server.SetHang(true)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	_, err := runSession(ctx, testSettings(server), captureJob(), nil, allowAll{})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("runSession error = %v, want %v", err, context.DeadlineExceeded)
	}
}

func TestRunSession_FaultedRunWrapsErrUpstream(t *testing.T) {
	t.Parallel()
	// Past its script the server answers empty replies, which apogee abandons as a fault.
	server := fakellm.New(t, testModel)

	_, err := runSession(context.Background(), testSettings(server), captureJob(), nil, allowAll{})

	if !errors.Is(err, errUpstream) {
		t.Errorf("runSession error = %v, want one wrapping errUpstream", err)
	}
}

func TestRunSession_ResultIsTheFinalTextOnly(t *testing.T) {
	t.Parallel()
	const answer = "You have one open task."
	server := fakellm.New(
		t,
		testModel,
		fakellm.Turn{
			Text:      "Let me look that up.",
			ToolCalls: []fakellm.ToolCall{{Name: lookupToolName, Arguments: `{}`}},
		},
		fakellm.Turn{Text: answer},
	)
	tools := apogee.NewToolRegistry()
	if err := tools.Register(lookupTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	result, err := runSession(context.Background(), testSettings(server), captureJob(), tools, allowAll{})

	if err != nil {
		t.Fatalf("runSession: %v", err)
	}
	if result.Text != answer {
		t.Errorf("Result.Text = %q, want only the final text %q", result.Text, answer)
	}
}

func testSettings(server *fakellm.Server) settings {
	return settings{endpoint: server.URL(), model: testModel, efforts: testEfforts}
}

func captureJob() Job {
	return Job{Kind: KindCapture, SpaceID: "home", Input: "What is due today?"}
}

// firstRequest decodes the first chat request the server received.
func firstRequest(t *testing.T, server *fakellm.Server) wireRequest {
	t.Helper()
	requests := server.Requests()
	if len(requests) == 0 {
		t.Fatal("the server received no chat request")
	}
	var request wireRequest
	if err := json.Unmarshal(requests[0], &request); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	return request
}

// recorder collects streamed chunks.
type recorder struct {
	mu     sync.Mutex
	chunks []string
}

func (r *recorder) add(text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chunks = append(r.chunks, text)
}

func (r *recorder) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.chunks, "")
}

// allowAll approves every tool call.
type allowAll struct{}

func (allowAll) Approve(context.Context, apogee.ApprovalRequest) (apogee.ApprovalDecision, error) {
	return apogee.ApprovalAllow, nil
}

const lookupToolName = "lookup_tasks"

// lookupTool is a read-only tool that answers a fixed task list.
type lookupTool struct{}

func (lookupTool) Name() string        { return lookupToolName }
func (lookupTool) Description() string { return "Lists the open tasks." }
func (lookupTool) ReadOnly() bool      { return true }

func (lookupTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{}}`)
}

func (lookupTool) Execute(_ context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	return apogee.ToolResult{CallID: call.ID, Content: "1 open task: water the plants"}, nil
}
