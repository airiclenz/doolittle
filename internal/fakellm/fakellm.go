// Package fakellm serves a scripted OpenAI-compatible model server for tests.
//
// A Server answers on loopback through httptest: GET /v1/models lists one model, and
// POST /v1/chat/completions plays the next scripted Turn, streamed as SSE chunks when the
// request asks for `stream: true` and as one JSON completion otherwise. The chunks carry the
// members apogee's OpenAI provider decodes: content deltas, tool-call fragments addressed by
// index (an id-bearing head with the name, then an argument tail), a finish_reason and the
// `data: [DONE]` terminator. No usage chunk is sent, as from a server that omits usage.
//
// Two failure modes are scripted. SetHang models a slow but reachable server: chat requests
// are held while the model list keeps answering. Stop models an unreachable one: held
// requests fail with a transport error and the endpoint refuses connections.
package fakellm

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

const (
	modelsPath        = "/v1/models"
	chatPath          = "/v1/chat/completions"
	completionID      = "chatcmpl-fakellm"
	functionType      = "function"
	finishStop        = "stop"
	finishToolCalls   = "tool_calls"
	sseDone           = "data: [DONE]\n\n"
	maxRequestBodyLen = 16 << 20
)

// ToolCall is one tool call a scripted Turn makes: the tool's name and its arguments as the
// raw JSON string the model would emit.
type ToolCall struct {
	Name      string
	Arguments string
}

// Turn is one scripted model reply: its text, then its tool calls. The zero Turn is an
// empty text reply.
type Turn struct {
	Text      string
	ToolCalls []ToolCall
}

// Server is a scripted OpenAI-compatible model server on loopback. It is safe for concurrent
// use; chat requests take the scripted turns in arrival order.
type Server struct {
	model    string
	http     *httptest.Server
	done     chan struct{}
	stopOnce sync.Once

	mu        sync.Mutex
	turns     []Turn
	answered  int
	requests  []json.RawMessage
	isHanging bool
}

// New starts a Server that advertises model and answers chat requests with turns in order;
// past the script it answers empty text turns. The server stops when the test ends.
func New(t testing.TB, model string, turns ...Turn) *Server {
	t.Helper()
	s := &Server{
		model: model,
		done:  make(chan struct{}),
		turns: append([]Turn(nil), turns...),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+modelsPath, s.handleModels)
	mux.HandleFunc("POST "+chatPath, s.handleChat)
	s.http = httptest.NewServer(mux)
	t.Cleanup(s.Stop)
	return s
}

// URL returns the server's base URL, without the `/v1` prefix.
func (s *Server) URL() string {
	return s.http.URL
}

// Requests returns the bodies of the chat requests received so far, in arrival order. A held
// request is recorded before it is held.
func (s *Server) Requests() []json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]json.RawMessage(nil), s.requests...)
}

// SetHang sets whether chat requests that arrive from now on are held. A held request waits
// until its client gives up or the server stops, and is never answered; clearing the flag
// does not release requests already held. The model list keeps answering throughout.
func (s *Server) SetHang(isHanging bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isHanging = isHanging
}

// Stop makes the server unreachable: it closes every client connection, aborts held requests
// and shuts the listener, so a held request ends in a transport error and later requests fail
// to connect. It returns once every handler has finished, and later calls do nothing.
func (s *Server) Stop() {
	s.stopOnce.Do(func() {
		// Connections close before held handlers are released: a released handler that
		// returned on a live connection would complete the response as an empty 200.
		s.http.CloseClientConnections()
		close(s.done)
		s.http.Close()
	})
}

func (s *Server) handleModels(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, modelList{
		Object: "list",
		Data:   []modelEntry{{ID: s.model, Object: "model"}},
	})
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBodyLen))
	if err != nil {
		http.Error(w, "fakellm: read request: "+err.Error(), http.StatusBadRequest)
		return
	}
	var request chatRequest
	if err := json.Unmarshal(body, &request); err != nil {
		http.Error(w, "fakellm: decode request: "+err.Error(), http.StatusBadRequest)
		return
	}

	if s.record(body) {
		s.hold(r)
		return
	}

	turn, number := s.nextTurn()
	if request.Stream {
		writeStream(w, turn, number, s.model)
		return
	}
	writeJSON(w, wholeCompletion(turn, number, s.model))
}

// record appends a chat request body and reports whether the request is to be held.
func (s *Server) record(body []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, json.RawMessage(body))
	return s.isHanging
}

// hold blocks until the client gives up or the server stops. A stop aborts the handler, so
// net/http drops the connection instead of finishing the response as an empty 200.
func (s *Server) hold(r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-s.done:
		panic(http.ErrAbortHandler)
	}
}

// nextTurn takes the next scripted turn, or an empty one past the script, with its 1-based
// number among the turns answered.
func (s *Server) nextTurn() (Turn, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answered++
	if len(s.turns) == 0 {
		return Turn{}, s.answered
	}
	turn := s.turns[0]
	s.turns = s.turns[1:]
	return turn, s.answered
}

func writeJSON(w http.ResponseWriter, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(w, "fakellm: encode reply: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// A failed write means the client has gone: nobody is left to tell.
	if _, err := w.Write(data); err != nil {
		return
	}
}

// writeStream plays a turn as SSE: the text in two content deltas, each tool call as a head
// and a tail fragment, the finish_reason chunk and the [DONE] terminator.
func writeStream(w http.ResponseWriter, turn Turn, number int, model string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "fakellm: response writer cannot flush", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	finish := finishReason(turn)
	for _, choice := range append(streamDeltas(turn, number), chunkChoice{FinishReason: &finish}) {
		data, err := json.Marshal(chunk{
			ID:      completionID,
			Object:  "chat.completion.chunk",
			Model:   model,
			Choices: []chunkChoice{choice},
		})
		if err != nil {
			// The 200 header is already out: only a dropped connection can still say so.
			panic(http.ErrAbortHandler)
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return
		}
		flusher.Flush()
	}
	if _, err := io.WriteString(w, sseDone); err != nil {
		return
	}
	flusher.Flush()
}

// streamDeltas lists the choices a turn streams before its finish_reason chunk.
func streamDeltas(turn Turn, number int) []chunkChoice {
	var choices []chunkChoice
	head, tail := splitHalf(turn.Text)
	for _, part := range []string{head, tail} {
		if part != "" {
			choices = append(choices, chunkChoice{Delta: delta{Content: part}})
		}
	}
	for i, call := range turn.ToolCalls {
		index := i
		head, tail := splitHalf(call.Arguments)
		choices = append(choices, chunkChoice{Delta: delta{ToolCalls: []toolCall{{
			Index:    &index,
			ID:       callID(number, i),
			Type:     functionType,
			Function: function{Name: call.Name, Arguments: head},
		}}}})
		if tail != "" {
			choices = append(choices, chunkChoice{Delta: delta{ToolCalls: []toolCall{{
				Index:    &index,
				Function: function{Arguments: tail},
			}}}})
		}
	}
	return choices
}

// wholeCompletion renders a turn as one non-streamed chat completion.
func wholeCompletion(turn Turn, number int, model string) completion {
	message := wholeMessage{Role: "assistant", Content: turn.Text}
	for i, call := range turn.ToolCalls {
		message.ToolCalls = append(message.ToolCalls, toolCall{
			ID:       callID(number, i),
			Type:     functionType,
			Function: function{Name: call.Name, Arguments: call.Arguments},
		})
	}
	return completion{
		ID:     completionID,
		Object: "chat.completion",
		Model:  model,
		Choices: []completionChoice{{
			Message:      message,
			FinishReason: finishReason(turn),
		}},
	}
}

// splitHalf splits s at its middle rune, so text and arguments arrive in more than one
// fragment, as from a real server.
func splitHalf(s string) (string, string) {
	runes := []rune(s)
	middle := len(runes) / 2
	return string(runes[:middle]), string(runes[middle:])
}

// callID names the i-th tool call of the given answered turn, unique across the server.
func callID(number, i int) string {
	return fmt.Sprintf("call_%d_%d", number, i)
}

func finishReason(turn Turn) string {
	if len(turn.ToolCalls) > 0 {
		return finishToolCalls
	}
	return finishStop
}

// chatRequest is the part of a chat request body the server reads.
type chatRequest struct {
	Stream bool `json:"stream"`
}

type modelList struct {
	Object string       `json:"object"`
	Data   []modelEntry `json:"data"`
}

type modelEntry struct {
	ID     string `json:"id"`
	Object string `json:"object"`
}

type chunk struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Model   string        `json:"model"`
	Choices []chunkChoice `json:"choices"`
}

// chunkChoice is one streamed choice; FinishReason is null on every chunk but the last.
type chunkChoice struct {
	Index        int     `json:"index"`
	Delta        delta   `json:"delta"`
	FinishReason *string `json:"finish_reason"`
}

type delta struct {
	Content   string     `json:"content,omitempty"`
	ToolCalls []toolCall `json:"tool_calls,omitempty"`
}

// toolCall is a tool call on the wire: a streamed fragment carries an Index, and only its
// head carries the ID, type and name; a whole completion's call carries no Index.
type toolCall struct {
	Index    *int     `json:"index,omitempty"`
	ID       string   `json:"id,omitempty"`
	Type     string   `json:"type,omitempty"`
	Function function `json:"function"`
}

type function struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type completion struct {
	ID      string             `json:"id"`
	Object  string             `json:"object"`
	Model   string             `json:"model"`
	Choices []completionChoice `json:"choices"`
}

type completionChoice struct {
	Index        int          `json:"index"`
	Message      wholeMessage `json:"message"`
	FinishReason string       `json:"finish_reason"`
}

type wholeMessage struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	ToolCalls []toolCall `json:"tool_calls,omitempty"`
}
