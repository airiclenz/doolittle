// Package task reads and writes the tasks of a space on behalf of a named
// actor. A task is one capcom Issue in the space's data repository; the
// package's exported API speaks only its own types, and every capcom error it
// returns is mapped onto one of its own sentinels.
package task

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/timefield"
)

// Spaces gives the open space a space id names; *space.Set satisfies it.
type Spaces interface {
	// Get returns the open space id, or an error when there is none.
	Get(id string) (*space.Space, error)
}

// Service reads and writes the tasks of the spaces it is given. It holds
// nothing but what New gives it, and changes none of it, so one Service serves
// concurrent callers as long as its Publisher does.
type Service struct {
	spaces    Spaces
	publisher Publisher
}

// New returns a Service over spaces, configured by options. Without
// WithPublisher it publishes no events.
func New(spaces Spaces, options ...Option) *Service {
	service := &Service{spaces: spaces}
	for _, option := range options {
		option(service)
	}
	return service
}

// storeOf returns the store of the space spaceID names, or an error matching
// ErrUnknownSpace that keeps the Spaces getter's own failure.
func (s *Service) storeOf(spaceID string) (*store.Store, error) {
	opened, err := s.spaces.Get(spaceID)
	if err != nil {
		return nil, &mappedError{sentinel: ErrUnknownSpace, cause: err}
	}
	return opened.Store, nil
}

// The keys of an Issue's ext map that hold a task's time fields.
const (
	extDue   = "due"
	extStart = "start"
	extRecur = "recur"
)

// Summary is a task as a list shows it: every field of a Task but its notes,
// its time fields and its etag. It carries no time fields because the store
// lists Issues without their ext map.
type Summary struct {
	// ID is the task's id, unique in its space.
	ID string

	// ParentID is the id of the task it sits under; "" at the top of the tree.
	ParentID string

	// Title is the task's title.
	Title string

	// Status is the task's status, one of the space's configured statuses.
	Status string

	// Category is the category of Status: todo, doing, waiting, done or
	// dropped.
	Category string

	// Priority runs from 0, the most urgent, to 4.
	Priority int

	// Labels are the task's labels, each once.
	Labels []string

	// Deps are the ids of the tasks this one depends on.
	Deps []string

	// IsStanding marks a task that only groups its children, such as the
	// inbox or an area; it is never claimed or closed.
	IsStanding bool

	// Created is when the task was created.
	Created time.Time

	// Closed is when the task was closed; the zero time while it is open.
	Closed time.Time

	// Reason is why the task was closed; "" while it is open.
	Reason string
}

// Task is one task read in full.
type Task struct {
	Summary

	// Notes is the task's markdown body without its Log section, trimmed of
	// leading and trailing blank lines and carrying no final newline.
	Notes string

	// Due is when the task is due; nil when it has no valid due value.
	Due *timefield.Moment

	// Start is when work on the task can start; nil when it has no valid
	// start value.
	Start *timefield.Moment

	// Recur is the task's recurrence rule; nil when it has no valid recur
	// value.
	Recur *timefield.Rule

	// InvalidExt names the time fields, by their ext keys due, start and
	// recur, whose stored value does not parse; that field is nil. An Update
	// whose New is nil clears such a value.
	InvalidExt []string

	// ETag identifies the content the task was read with; a later write
	// passes it to detect a change made in between.
	ETag string
}

// Node is a task in the task tree with the tasks shown below it.
type Node struct {
	Summary

	// Children are the tasks shown below this one, in tree order; nil when
	// there are none.
	Children []Node
}

// taskFrom converts an Issue read in full to a Task, copying its slices and
// parsing its time fields from its ext map.
func taskFrom(issue store.Issue) Task {
	task := Task{
		Summary: Summary{
			ID:         issue.ID,
			ParentID:   issue.ParentID,
			Title:      issue.Title,
			Status:     issue.Status,
			Category:   string(issue.Category),
			Priority:   issue.Priority,
			Labels:     slices.Clone(issue.Labels),
			Deps:       slices.Clone(issue.Deps),
			IsStanding: issue.IsStanding,
			Created:    issue.Created,
			Closed:     issue.Closed,
			Reason:     issue.Reason,
		},
		Notes: notesOf(issue.Body),
		ETag:  issue.ETag,
	}
	task.Due = extValue(issue.Ext, extDue, timefield.ParseMoment, &task.InvalidExt)
	task.Start = extValue(issue.Ext, extStart, timefield.ParseMoment, &task.InvalidExt)
	task.Recur = extValue(issue.Ext, extRecur, timefield.ParseRule, &task.InvalidExt)
	return task
}

// extValue parses the value ext holds under key with parse. It returns nil
// when ext has no such key, and nil after appending key to invalid when the
// value does not parse.
func extValue[T any](
	ext map[string]string,
	key string,
	parse func(string) (T, error),
	invalid *[]string,
) *T {
	text, isSet := ext[key]
	if !isSet {
		return nil
	}
	value, err := parse(text)
	if err != nil {
		*invalid = append(*invalid, key)
		return nil
	}
	return &value
}

// extText returns a time field's value as its ext key holds it; "" for nil
// and for the zero value, which hold no value.
func extText[T fmt.Stringer](value *T) string {
	if value == nil {
		return ""
	}
	return (*value).String()
}

// equalExt reports whether first and second hold the same time field value,
// compared with the type's Equal; nil and the zero value hold none.
func equalExt[T interface {
	fmt.Stringer
	Equal(T) bool
}](first *T, second *T) bool {
	if extText(first) == "" || extText(second) == "" {
		return extText(first) == extText(second)
	}
	return (*first).Equal(*second)
}

// summaryFrom converts an Issue summary to a Summary, copying its slices.
func summaryFrom(issue store.IssueSummary) Summary {
	return Summary{
		ID:         issue.ID,
		ParentID:   issue.ParentID,
		Title:      issue.Title,
		Status:     issue.Status,
		Category:   string(issue.Category),
		Priority:   issue.Priority,
		Labels:     slices.Clone(issue.Labels),
		Deps:       slices.Clone(issue.Deps),
		IsStanding: issue.IsStanding,
		Created:    issue.Created,
		Closed:     issue.Closed,
		Reason:     issue.Reason,
	}
}

// nodesFrom converts Issue tree nodes to Nodes, keeping their order; nil
// stays nil.
func nodesFrom(issueNodes []store.IssueNode) []Node {
	if issueNodes == nil {
		return nil
	}
	nodes := make([]Node, 0, len(issueNodes))
	for _, issueNode := range issueNodes {
		nodes = append(nodes, Node{
			Summary:  summaryFrom(issueNode.Issue),
			Children: nodesFrom(issueNode.Children),
		})
	}
	return nodes
}

// logHeading is the line that opens the Log section of an Issue body.
const logHeading = "## Log"

// The markdown code fences a fenced code block opens and closes with, and how
// far a fence may be indented.
const (
	backtickFence  = "```"
	tildeFence     = "~~~"
	maxFenceIndent = 3
)

// notesOf returns body as a task's notes: without its Log section and
// trimmed of leading and trailing blank lines.
func notesOf(body string) string {
	rest, _ := splitLog(body)
	return trimBlankLines(rest)
}

// validateNotes fails with ErrInvalid when notes hold a Log section, which
// would be read back as the task's Log and hide the text after it.
func validateNotes(notes string) error {
	if _, log := splitLog(notes); log != "" {
		return fmt.Errorf(
			"%w: notes cannot hold a %q line outside a fenced code block",
			ErrInvalid,
			logHeading,
		)
	}
	return nil
}

// splitLog cuts body in two as capcom's Issue.SplitLog does: everything
// outside its Log section, and the section itself. The section opens at the
// first logHeading line outside a fenced code block and runs to the next
// level-one or level-two heading outside one, or to the end of body. log is ""
// when body has no Log section; rest and log together hold every byte of body.
func splitLog(body string) (rest string, log string) {
	lines := strings.SplitAfter(body, "\n")
	texts := make([]string, 0, len(lines))
	for _, line := range lines {
		texts = append(texts, strings.TrimSuffix(line, "\n"))
	}

	start, end := logBounds(texts)
	if start < 0 {
		return body, ""
	}
	return strings.Join(lines[:start], "") + strings.Join(lines[end:], ""),
		strings.Join(lines[start:end], "")
}

// logBounds returns the index of the line, without its line ending, that
// opens the Log section of lines and the index of the line that ends it;
// start is -1 when there is no Log section.
func logBounds(lines []string) (start int, end int) {
	isCode := closedCodeLines(lines)
	start = -1
	for index, line := range lines {
		if isCode[index] {
			continue
		}
		switch {
		case start < 0 && strings.TrimRight(line, " \t") == logHeading:
			start = index
		case start >= 0 && isSectionBoundary(line):
			return start, index
		}
	}
	return start, len(lines)
}

// isSectionBoundary reports whether line is a level-one or level-two
// heading, which ends the Log section; deeper headings belong to it.
func isSectionBoundary(line string) bool {
	for _, prefix := range []string{"#", "##"} {
		if line == prefix || strings.HasPrefix(line, prefix+" ") {
			return true
		}
	}
	return false
}

// closedCodeLines reports, for each of lines without its line ending, whether
// it opens, lies inside or closes a fenced code block that a later line
// closes. An opening fence no later line closes is plain text, so a block left
// open hides nothing, as capcom reads a body.
func closedCodeLines(lines []string) []bool {
	longestClosers := longestClosersFrom(lines)
	isCode := make([]bool, len(lines))
	openFence := ""
	for index, line := range lines {
		if openFence != "" {
			isCode[index] = true
			if closingRunLength(line, openFence[0]) >= len(openFence) {
				openFence = ""
			}
			continue
		}

		opener := codeFenceOpener(line)
		if opener == "" || longestClosers[opener[0]][index+1] < len(opener) {
			continue
		}
		openFence = opener
		isCode[index] = true
	}
	return isCode
}

// longestClosersFrom returns, for backticks and for tildes, the longest run
// of the character any line from index i on could close a fenced code block
// with, at index i. Each slice holds len(lines)+1 entries, the last 0.
func longestClosersFrom(lines []string) map[byte][]int {
	longest := make(map[byte][]int, 2)
	for _, fence := range []string{backtickFence, tildeFence} {
		char := fence[0]
		runs := make([]int, len(lines)+1)
		for index := len(lines) - 1; index >= 0; index-- {
			runs[index] = max(runs[index+1], closingRunLength(lines[index], char))
		}
		longest[char] = runs
	}
	return longest
}

// codeFenceOpener returns the run of backticks or tildes that opens a fenced
// code block on line, or "" when line opens none. A backtick run followed by
// text holding another backtick is inline code and opens none.
func codeFenceOpener(line string) string {
	trimmed := trimFenceIndent(line)
	for _, fence := range []string{backtickFence, tildeFence} {
		if !strings.HasPrefix(trimmed, fence) {
			continue
		}
		info := strings.TrimLeft(trimmed, fence[:1])
		if fence == backtickFence && strings.Contains(info, fence[:1]) {
			return ""
		}
		return trimmed[:len(trimmed)-len(info)]
	}
	return ""
}

// closingRunLength returns the length of the run of char that opens line
// after its fence indent when nothing but whitespace follows the run, and 0
// otherwise: the longest fence of char that line closes.
func closingRunLength(line string, char byte) int {
	trimmed := trimFenceIndent(line)
	rest := strings.TrimLeft(trimmed, string(char))
	if strings.TrimSpace(rest) != "" {
		return 0
	}
	return len(trimmed) - len(rest)
}

// trimFenceIndent removes the up to three leading spaces a code fence may be
// indented by.
func trimFenceIndent(line string) string {
	for range maxFenceIndent {
		line = strings.TrimPrefix(line, " ")
	}
	return line
}

// trimBlankLines removes the leading and trailing lines of text that hold
// nothing but whitespace, along with the final line ending.
func trimBlankLines(text string) string {
	lines := strings.Split(text, "\n")
	first, last := 0, len(lines)
	for first < last && strings.TrimSpace(lines[first]) == "" {
		first++
	}
	for last > first && strings.TrimSpace(lines[last-1]) == "" {
		last--
	}
	return strings.Join(lines[first:last], "\n")
}
