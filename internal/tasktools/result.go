package tasktools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/airiclenz/apogee"

	"github.com/airiclenz/doolittle/internal/task"
)

// summaryResult is a task.Summary as the model reads it: snake_case keys, an
// RFC 3339 created time, and every empty optional field left out.
type summaryResult struct {
	ID         string   `json:"id"`
	ParentID   string   `json:"parent_id,omitempty"`
	Title      string   `json:"title"`
	Status     string   `json:"status"`
	Category   string   `json:"category"`
	Priority   int      `json:"priority"`
	Labels     []string `json:"labels,omitempty"`
	Deps       []string `json:"deps,omitempty"`
	IsStanding bool     `json:"standing,omitempty"`
	Created    string   `json:"created"`
	Closed     string   `json:"closed,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

// taskResult is a task.Task as the model reads it: its summary's keys, its
// notes, and its time fields as the text they are stored as.
type taskResult struct {
	summaryResult
	Notes      string   `json:"notes,omitempty"`
	Due        string   `json:"due,omitempty"`
	Start      string   `json:"start,omitempty"`
	Recur      string   `json:"recur,omitempty"`
	InvalidExt []string `json:"invalid_time_fields,omitempty"`
}

// nodeResult is a task.Node as the model reads it: its summary's keys and
// the tasks below it.
type nodeResult struct {
	summaryResult
	Children []nodeResult `json:"children,omitempty"`
}

// summaryFrom converts summary to its result shape.
func summaryFrom(summary task.Summary) summaryResult {
	return summaryResult{
		ID:         summary.ID,
		ParentID:   summary.ParentID,
		Title:      summary.Title,
		Status:     summary.Status,
		Category:   summary.Category,
		Priority:   summary.Priority,
		Labels:     summary.Labels,
		Deps:       summary.Deps,
		IsStanding: summary.IsStanding,
		Created:    timeText(summary.Created),
		Closed:     timeText(summary.Closed),
		Reason:     summary.Reason,
	}
}

// summariesFrom converts summaries to their result shape, keeping their
// order; the result is never nil, so an empty list marshals as [].
func summariesFrom(summaries []task.Summary) []summaryResult {
	results := make([]summaryResult, 0, len(summaries))
	for _, summary := range summaries {
		results = append(results, summaryFrom(summary))
	}
	return results
}

// taskFrom converts current to its result shape.
func taskFrom(current task.Task) taskResult {
	return taskResult{
		summaryResult: summaryFrom(current.Summary),
		Notes:         current.Notes,
		Due:           fieldText(current.Due),
		Start:         fieldText(current.Start),
		Recur:         fieldText(current.Recur),
		InvalidExt:    current.InvalidExt,
	}
}

// nodesFrom converts nodes to their result shape, keeping their order; the
// result is never nil, so an empty tree marshals as [].
func nodesFrom(nodes []task.Node) []nodeResult {
	results := make([]nodeResult, 0, len(nodes))
	for _, node := range nodes {
		results = append(results, nodeResult{
			summaryResult: summaryFrom(node.Summary),
			Children:      nodesFrom(node.Children),
		})
	}
	return results
}

// timeText renders moment in RFC 3339; "" for the zero time.
func timeText(moment time.Time) string {
	if moment.IsZero() {
		return ""
	}
	return moment.Format(time.RFC3339)
}

// fieldText renders a time field as its stored text; "" for nil.
func fieldText[T fmt.Stringer](value *T) string {
	if value == nil {
		return ""
	}
	return (*value).String()
}

// jsonResult answers the call callID with value marshalled as JSON.
func jsonResult(callID string, value any) (apogee.ToolResult, error) {
	content, err := json.Marshal(value)
	if err != nil {
		return apogee.ToolResult{}, fmt.Errorf("marshal result: %w", err)
	}
	return apogee.ToolResult{CallID: callID, Content: string(content)}, nil
}

// errorResult answers the call callID with the failure err as a tool error
// the model can recover from, worded as err's own text. A failure that the
// end of ctx caused is returned as a Go error instead, which the loop keeps
// for cancellation.
func errorResult(ctx context.Context, callID string, err error) (apogee.ToolResult, error) {
	if ctx.Err() != nil || errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		return apogee.ToolResult{}, err
	}
	return apogee.ToolResult{CallID: callID, Content: err.Error(), IsError: true}, nil
}
