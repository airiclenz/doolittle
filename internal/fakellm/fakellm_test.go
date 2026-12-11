package fakellm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	testModel = "local/test-model"
	// waitTimeout bounds how long a test waits for a request to reach the server or end.
	waitTimeout = 5 * time.Second
	streamBody  = `{"model":"local/test-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	wholeBody   = `{"model":"local/test-model","messages":[{"role":"user","content":"hi"}]}`
)

// wireChunk mirrors the members of an SSE chunk apogee's OpenAI provider decodes.
type wireChunk struct {
	Model   string `json:"model"`
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Index    *int   `json:"index"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

// streamedReply is a decoded stream, folded the way an OpenAI client folds it.
type streamedReply struct {
	model        string
	text         string
	calls        []ToolCall
	callIDs      []string
	finishReason string
}

func TestServer_StreamedTextTurnDecodesAsOpenAIChunks(t *testing.T) {
	t.Parallel()
	server := New(t, testModel, Turn{Text: "Hello, wörld"})

	reply := streamChat(t, http.DefaultClient, server)

	if reply.text != "Hello, wörld" || reply.finishReason != finishStop || len(reply.calls) != 0 {
		t.Fatalf("reply = %+v, want text %q, finish %q, no calls", reply, "Hello, wörld", finishStop)
	}
	if reply.model != testModel {
		t.Fatalf("model = %q, want %q", reply.model, testModel)
	}
}

func TestServer_StreamedToolCallTurnDecodesAsOpenAIChunks(t *testing.T) {
	t.Parallel()
	calls := []ToolCall{
		{Name: "list_tasks", Arguments: `{"space":"inbox"}`},
		{Name: "get_task", Arguments: `{"id":"t1"}`},
	}
	server := New(t, testModel, Turn{Text: "Looking.", ToolCalls: calls})

	reply := streamChat(t, http.DefaultClient, server)

	if reply.text != "Looking." || reply.finishReason != finishToolCalls {
		t.Fatalf("reply = %+v, want text %q, finish %q", reply, "Looking.", finishToolCalls)
	}
	if len(reply.calls) != len(calls) {
		t.Fatalf("calls = %+v, want %+v", reply.calls, calls)
	}
	for i, call := range calls {
		if reply.calls[i] != call || reply.callIDs[i] == "" {
			t.Fatalf("call %d = %+v with id %q, want %+v with an id", i, reply.calls[i], reply.callIDs[i], call)
		}
	}
}

func TestServer_WholeReplyWhenNotStreamed(t *testing.T) {
	t.Parallel()
	server := New(t, testModel, Turn{Text: "Done.", ToolCalls: []ToolCall{{Name: "get_task", Arguments: `{}`}}})

	response := postChat(t, http.DefaultClient, server, wholeBody)
	defer response.Body.Close()
	var completion struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(response.Body).Decode(&completion); err != nil {
		t.Fatalf("decode completion: %v", err)
	}

	choice := completion.Choices[0]
	if choice.Message.Content != "Done." || choice.FinishReason != finishToolCalls ||
		len(choice.Message.ToolCalls) != 1 || choice.Message.ToolCalls[0].Function.Name != "get_task" ||
		choice.Message.ToolCalls[0].ID == "" {
		t.Fatalf("completion = %+v, want text, one get_task call with an id, finish %q", completion, finishToolCalls)
	}
}

func TestServer_PastTheScriptAnswersEmptyTextTurn(t *testing.T) {
	t.Parallel()
	server := New(t, testModel, Turn{Text: "only"})
	streamChat(t, http.DefaultClient, server)

	reply := streamChat(t, http.DefaultClient, server)

	if reply.text != "" || len(reply.calls) != 0 || reply.finishReason != finishStop {
		t.Fatalf("reply = %+v, want an empty text turn", reply)
	}
}

func TestServer_ListsTheModel(t *testing.T) {
	t.Parallel()
	server := New(t, testModel)

	ids := listModels(t, http.DefaultClient, server)

	if len(ids) != 1 || ids[0] != testModel {
		t.Fatalf("models = %v, want [%s]", ids, testModel)
	}
}

func TestServer_RequestsRecordsChatBodiesInOrder(t *testing.T) {
	t.Parallel()
	server := New(t, testModel)
	streamChat(t, http.DefaultClient, server)
	postChat(t, http.DefaultClient, server, wholeBody).Body.Close()

	requests := server.Requests()

	if len(requests) != 2 || string(requests[0]) != streamBody || string(requests[1]) != wholeBody {
		t.Fatalf("requests = %q, want the stream body then the whole body", requests)
	}
}

func TestServer_SetHangHoldsChatUntilClientCancels(t *testing.T) {
	t.Parallel()
	server := New(t, testModel, Turn{Text: "never sent"})
	server.SetHang(true)
	ctx, cancel := context.WithCancel(t.Context())
	result := startChat(ctx, server)
	awaitRequests(t, server, 1)

	ids := listModels(t, http.DefaultClient, server)
	cancel()
	err := awaitResult(t, result)

	if len(ids) != 1 {
		t.Fatalf("models while hung = %v, want the model listed", ids)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("held chat error = %v, want context.Canceled", err)
	}
}

func TestServer_StopEndsHeldRequestWithTransportError(t *testing.T) {
	t.Parallel()
	server := New(t, testModel, Turn{Text: "never sent"})
	server.SetHang(true)
	result := startChat(t.Context(), server)
	awaitRequests(t, server, 1)

	stopped := make(chan struct{})
	go func() {
		server.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(waitTimeout):
		t.Fatal("Stop did not return while a chat request was held")
	}
	err := awaitResult(t, result)

	if err == nil {
		t.Fatal("held chat request succeeded after Stop, want a transport error")
	}
}

func TestServer_StopTwiceDoesNotPanic(t *testing.T) {
	t.Parallel()
	server := New(t, testModel)

	server.Stop()
	server.Stop()

	// The test's cleanup runs Stop a third time; reaching the end without a panic passes.
}

func TestServer_AfterStopRequestsFailToConnect(t *testing.T) {
	t.Parallel()
	server := New(t, testModel)
	keepAlive := &http.Client{Transport: &http.Transport{}}
	t.Cleanup(keepAlive.CloseIdleConnections)
	listModels(t, keepAlive, server)

	server.Stop()

	for name, client := range map[string]*http.Client{"keep-alive": keepAlive, "fresh": {Transport: &http.Transport{}}} {
		response, err := client.Get(server.URL() + modelsPath)
		if err == nil {
			response.Body.Close()
			t.Fatalf("%s client: GET %s after Stop answered %s, want a connection error", name, modelsPath, response.Status)
		}
	}
}

// streamChat sends streamBody and folds the SSE reply, failing unless it ends in [DONE].
func streamChat(t *testing.T, client *http.Client, server *Server) streamedReply {
	t.Helper()
	response := postChat(t, client, server, streamBody)
	defer response.Body.Close()
	if contentType := response.Header.Get("Content-Type"); contentType != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", contentType)
	}

	var reply streamedReply
	isDone := false
	scanner := bufio.NewScanner(response.Body)
	for scanner.Scan() {
		data, isData := strings.CutPrefix(scanner.Text(), "data: ")
		if !isData {
			continue
		}
		if isDone {
			t.Fatalf("data after [DONE]: %s", data)
		}
		if data == "[DONE]" {
			isDone = true
			continue
		}
		var chunk wireChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			t.Fatalf("decode chunk %s: %v", data, err)
		}
		reply.fold(t, chunk)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read stream: %v", err)
	}
	if !isDone {
		t.Fatal("stream ended without [DONE]")
	}
	return reply
}

// fold adds one chunk to the reply: content appends, a tool-call fragment opens or extends the
// call at its index, and a non-empty finish_reason settles the reason.
func (r *streamedReply) fold(t *testing.T, chunk wireChunk) {
	t.Helper()
	r.model = chunk.Model
	for _, choice := range chunk.Choices {
		r.text += choice.Delta.Content
		for _, fragment := range choice.Delta.ToolCalls {
			if fragment.Index == nil {
				t.Fatalf("tool-call fragment without an index: %+v", fragment)
			}
			index := *fragment.Index
			if index == len(r.calls) {
				r.calls = append(r.calls, ToolCall{})
				r.callIDs = append(r.callIDs, "")
			}
			if fragment.ID != "" {
				r.callIDs[index] = fragment.ID
			}
			r.calls[index].Name += fragment.Function.Name
			r.calls[index].Arguments += fragment.Function.Arguments
		}
		if choice.FinishReason != "" {
			r.finishReason = choice.FinishReason
		}
	}
}

func postChat(t *testing.T, client *http.Client, server *Server, body string) *http.Response {
	t.Helper()
	response, err := client.Post(server.URL()+chatPath, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", chatPath, err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		t.Fatalf("POST %s: status %s, want 200", chatPath, response.Status)
	}
	return response
}

func listModels(t *testing.T, client *http.Client, server *Server) []string {
	t.Helper()
	response, err := client.Get(server.URL() + modelsPath)
	if err != nil {
		t.Fatalf("GET %s: %v", modelsPath, err)
	}
	defer response.Body.Close()
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&list); err != nil {
		t.Fatalf("decode models: %v", err)
	}
	ids := make([]string, 0, len(list.Data))
	for _, model := range list.Data {
		ids = append(ids, model.ID)
	}
	return ids
}

// startChat sends a streamed chat request in the background and delivers its outcome: nil
// only when the server answered 200 and the whole body read cleanly.
func startChat(ctx context.Context, server *Server) <-chan error {
	result := make(chan error, 1)
	go func() {
		result <- chatOutcome(ctx, server)
	}()
	return result
}

func chatOutcome(ctx context.Context, server *Server) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL()+chatPath, strings.NewReader(streamBody))
	if err != nil {
		return err
	}
	response, err := (&http.Client{Transport: &http.Transport{}}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if _, err := io.ReadAll(response.Body); err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return errors.New("status " + response.Status)
	}
	return nil
}

func awaitResult(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(waitTimeout):
		t.Fatal("chat request did not end")
		return nil
	}
}

// awaitRequests waits until the server has recorded count chat requests.
func awaitRequests(t *testing.T, server *Server, count int) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for len(server.Requests()) < count {
		if time.Now().After(deadline) {
			t.Fatalf("server recorded %d chat requests, want %d", len(server.Requests()), count)
		}
		time.Sleep(time.Millisecond)
	}
}
