package proposal

import (
	"context"
	"fmt"

	"github.com/airiclenz/doolittle/internal/assistant"
)

// Runner runs AI jobs that propose changes and keeps what they propose.
type Runner struct {
	// Assistant runs the jobs.
	Assistant *assistant.Assistant

	// Store keeps the proposals the jobs make.
	Store *Store
}

// Propose runs job with a fresh Draft of changes to job.SpaceID in its
// context, where the job's tools find it with DraftFrom. When the job records
// at least one change, Propose stores them as a proposal of the job's kind,
// summarised by the job's final answer, and returns the stored proposal and
// true. A job that records no change stores nothing and returns false. A job
// that fails stores nothing, whatever it recorded, and returns an error
// wrapping the Assistant's, so assistant.ErrUnavailable and assistant.ErrBusy
// still match it.
func (r *Runner) Propose(ctx context.Context, job assistant.Job) (Proposal, bool, error) {
	draft := NewDraft(job.SpaceID)
	result, err := r.Assistant.Run(WithDraft(ctx, draft), job)
	if err != nil {
		return Proposal{}, false, fmt.Errorf("run %s job: %w", job.Kind, err)
	}

	changes := draft.Changes()
	if len(changes) == 0 {
		return Proposal{}, false, nil
	}
	stored := r.Store.Add(Proposal{
		SpaceID: job.SpaceID,
		Kind:    string(job.Kind),
		Summary: result.Text,
		Changes: changes,
	})
	return stored, true, nil
}
