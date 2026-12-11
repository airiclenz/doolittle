package task

import (
	"fmt"
	"slices"
	"strings"
)

// ActorKind says what kind of client acts on a task.
type ActorKind string

// The kinds of actor; each is also the author text a Log entry records.
const (
	// ActorUser is the person using the frontend.
	ActorUser ActorKind = "user"

	// ActorAI is the hub's AI assistant.
	ActorAI ActorKind = "ai"

	// ActorScheduler is the hub's own scheduler, such as for recurrence.
	ActorScheduler ActorKind = "scheduler"

	// ActorMCP is a client connected over MCP.
	ActorMCP ActorKind = "mcp"
)

// actorKinds are the kinds Validate accepts.
var actorKinds = []ActorKind{ActorUser, ActorAI, ActorScheduler, ActorMCP}

// forbiddenNameCharacters are the characters a capcom Log author cannot hold,
// so an actor's name cannot either.
const forbiddenNameCharacters = ":\r\n"

// Actor names who acts on a task: a kind and, optionally, a name telling
// actors of one kind apart, such as the device an MCP client runs on.
type Actor struct {
	// Kind is what kind of client acts.
	Kind ActorKind

	// Name tells actors of one kind apart; "" for none.
	Name string
}

// Validate fails with an error matching ErrInvalid when the actor's kind is
// not one of the declared kinds, or its name holds a colon, a carriage return
// or a newline, which a Log author cannot hold.
func (a Actor) Validate() error {
	if !slices.Contains(actorKinds, a.Kind) {
		return fmt.Errorf("%w: unknown actor kind %q", ErrInvalid, a.Kind)
	}
	if strings.ContainsAny(a.Name, forbiddenNameCharacters) {
		return fmt.Errorf(
			"%w: actor name %q holds a colon, a carriage return or a newline",
			ErrInvalid,
			a.Name,
		)
	}
	return nil
}

// Author returns the text a Log entry records for the actor: its kind, then
// its name in parentheses when it has one, as in "mcp (laptop)".
func (a Actor) Author() string {
	if a.Name == "" {
		return string(a.Kind)
	}
	return string(a.Kind) + " (" + a.Name + ")"
}
