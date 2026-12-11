package proposal

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/assistant"
	"github.com/airiclenz/doolittle/internal/fakellm"
)

const (
	// testModel is the model the fake model server advertises.
	testModel = "test-model"

	// recordToolName is the name the recording tool is called by.
	recordToolName = "record_log"

	// recordedTaskID is the task the recording tool logs to.
	recordedTaskID = "task-a"

	// recordedText is the Log entry the recording tool records.
	recordedText = "noted"
)

// recordTool records one Log change into the draft its context carries. It
// reports itself read-only: with no Approver, the assistant refuses every
// other tool.
type recordTool struct {
	// afterRecord, when set, runs once the change is recorded.
	afterRecord func()
}

func (*recordTool) Name() string        { return recordToolName }
func (*recordTool) Description() string { return "Records a Log entry." }
func (*recordTool) ReadOnly() bool      { return true }

func (*recordTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{}}`)
}

func (r *recordTool) Execute(ctx context.Context, call apogee.ToolCall) (apogee.ToolResult, error) {
	draft, ok := DraftFrom(ctx)
	if !ok {
		return apogee.ToolResult{CallID: call.ID, Content: "no draft", IsError: true}, nil
	}
	if _, err := draft.Log(recordedTaskID, recordedText); err != nil {
		return apogee.ToolResult{}, err
	}
	if r.afterRecord != nil {
		r.afterRecord()
	}
	return apogee.ToolResult{CallID: call.ID, Content: "recorded"}, nil
}

// newTestRunner returns a Runner whose assistant asks server and offers every
// job only tool.
func newTestRunner(t *testing.T, server *fakellm.Server, tool *recordTool) *Runner {
	t.Helper()
	ai, err := assistant.New(assistant.Config{
		Endpoint: server.URL(),
		Model:    testModel,
		Tools: func(context.Context, assistant.Kind, string) (*apogee.ToolRegistry, error) {
			registry := apogee.NewToolRegistry()
			if err := registry.Register(tool); err != nil {
				return nil, err
			}
			return registry, nil
		},
	})
	if err != nil {
		t.Fatalf("assistant.New = %v", err)
	}
	t.Cleanup(ai.Close)
	return &Runner{Assistant: ai, Store: NewStore(nil)}
}

// captureJob returns a capture job in the test space.
func captureJob() assistant.Job {
	return assistant.Job{Kind: assistant.KindCapture, SpaceID: testSpaceID, Input: "note it"}
}

// recordCall is a model turn that calls the recording tool.
var recordCall = fakellm.Turn{ToolCalls: []fakellm.ToolCall{
	{Name: recordToolName, Arguments: `{}`},
}}

func TestRunner_Propose_RecordedChange_StoresTheProposal(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel, recordCall, fakellm.Turn{Text: "Logged a note."})
	runner := newTestRunner(t, server, &recordTool{})

	proposal, isStored, err := runner.Propose(context.Background(), captureJob())

	if err != nil || !isStored {
		t.Fatalf("Propose = (%v, %v), want (true, nil)", isStored, err)
	}
	if proposal.Summary != "Logged a note." || proposal.Kind != string(assistant.KindCapture) {
		t.Errorf("summary, kind = %q, %q, want %q, %q",
			proposal.Summary, proposal.Kind, "Logged a note.", assistant.KindCapture)
	}
	if proposal.SpaceID != testSpaceID || len(proposal.Changes) != 1 ||
		proposal.Changes[0].Op != OpLog || proposal.Changes[0].Text != recordedText {
		t.Errorf("proposal = %+v, want one Log change to %q", proposal, testSpaceID)
	}
	stored := runner.Store.List(testSpaceID)
	if len(stored) != 1 || stored[0].ID != proposal.ID {
		t.Errorf("stored = %v, want only %q", listIDs(stored), proposal.ID)
	}
}

func TestRunner_Propose_NoChange_ReturnsFalse(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel, fakellm.Turn{Text: "Nothing to do."})
	runner := newTestRunner(t, server, &recordTool{})

	_, isStored, err := runner.Propose(context.Background(), captureJob())

	if err != nil || isStored {
		t.Fatalf("Propose = (%v, %v), want (false, nil)", isStored, err)
	}
	if stored := runner.Store.List(testSpaceID); len(stored) != 0 {
		t.Errorf("stored = %v, want none", listIDs(stored))
	}
}

func TestRunner_Propose_FailingJob_StoresNothing(t *testing.T) {
	t.Parallel()
	server := fakellm.New(t, testModel, recordCall, fakellm.Turn{Text: "Logged a note."})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	// The job fails after its tool has recorded a change.
	runner := newTestRunner(t, server, &recordTool{afterRecord: cancel})

	_, isStored, err := runner.Propose(ctx, captureJob())

	if !errors.Is(err, context.Canceled) || isStored {
		t.Fatalf("Propose = (%v, %v), want (false, %v)", isStored, err, context.Canceled)
	}
	if stored := runner.Store.List(testSpaceID); len(stored) != 0 {
		t.Errorf("stored = %v, want none", listIDs(stored))
	}
}
