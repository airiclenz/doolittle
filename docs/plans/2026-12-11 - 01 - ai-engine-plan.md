# Embedded AI engine, task tools and graceful degradation — plan

**Goal:** the hub embeds the apogee engine as `internal/assistant`, runs one AI job at a time from a bounded queue against the configured model server, and gives the AI the task operations as its only tools. Writes are refused until proposals exist, and with the model server stopped or slow the AI reports unavailable while every task operation keeps working.
**Date:** 2026-12-11
**Status:** unexecuted
**sized for:** ~200k-context host
**base:** fa725f7

**Regression check (2026-12-11, fa725f7):**
- 2: recast — `SetHang` holds only the chat route; guard folded (hung requests released on `Stop`/cleanup, client connections closed)
- 3: recast — cancel and upstream fault mapped to errors (`errUpstream`); guard folded (`Result.Text` from the final `MessageEvent`)
- 4: recast — `ToolSource` takes ctx, `Config.Efforts` is `map[Kind]string`; guard folded (cancellable waiting list, race-free `ErrBusy` test, fixed denial text)
- 5: guard folded (tool error text is the task error's own text)
- 6: recast — `Source` follows item 4's `ToolSource`; guard folded (author asserted only on `reopen_task` and `add_log_entry`)
- 7: recast — first probe always logs, `errUpstream` marks unavailable, degradation test uses `SetHang`; guard folded (nil Logger discards)
- 8: recast — no `ParseEffort`/`effort.go`, main logs `ai disabled` only; guard folded (key check before `OpenAll`, first `Check` off the bind path, doc comments, shutdown test)
- 9: guard folded (time to first output and first answer text both logged)
- 2 (round 2): Approach restated to the ratified design (`SetHang` holds only the chat route, `Stop` is the unreachable case); guard folded (`Stop` closes client connections before releasing held requests, a released handler aborts, `Stop` idempotent; Goal restated in wire terms)
- 4 (round 2): Approach restated to the ratified design (ctx-taking `ToolSource`, `Efforts` as `map[Kind]string` validated in `New`, mutex-guarded waiting list, reason-less `refuseWrites`); guard folded (end-to-end test of the default Approver's denial)
- 6 (round 2): guard folded (Log entries read from the store, space checked through `svc.Get` on the inbox, closing text turn in the integration test)
- 7 (round 2): recast — an `errUpstream` job error triggers an immediate probe and only a failed probe marks unavailable (supersedes round 1's "`errUpstream` marks unavailable"); guard folded (`Disabled().Check`/`Close` inert, a probe ended by its own ctx records nothing)
- 8 (round 2): guard folded (first `Check` under `context.WithoutCancel` and joined before `run` returns; `ParseEffort` clause removed from Approach)

**Sources:**
- apogee v0.38.1 source: `git -C ~/repos/apogee show v0.38.1:<path>`, or `$(go env GOMODCACHE)/github.com/airiclenz/apogee@v0.38.1/` once item 3 pins it (`apogee.go`, `internal/domain/config.go`, `internal/domain/approval.go`, `internal/domain/tools.go`). Where a Note disagrees with this source, the source wins.
- Issues `embed-apogee-engine`, `ai-task-tools`, `ai-graceful-degradation` (`capcom context <id>`)
- Notes `building-blocks` (apogee section), `d6-embed-not-shell`, `d8-one-operation-layer`, `d9-ai-proposes`, `d10-works-without-ai`, `d11-task-tools-only`, `d21-assistant-model-latency`, `dev-vs-runtime-store`, `product-name`

**Ratified design calls** (owner, 2026-12-11):
- **Scope:** `embed-apogee-engine`, `ai-task-tools`, `ai-graceful-degradation`; memory Notes and proposals come in a later plan.
- **AI writes:** every write tool is registered; an injected Approver refuses each write until `ai-proposal-format` replaces it.
- **AI config:** optional `ai:` block in `hub.yaml`; absent means AI disabled. `endpoint` required when present; `model` defaults to `local/Qwen4-35B-A3B-UD-IQ4_XS`; the API key comes only from the env var `api_key_env` names; effort per job kind (capture `low`, triage `high`, plan `high`).
- **Latency:** an env-gated probe test the owner runs; the plan never runs it, and `embed-apogee-engine` stays open until the owner has run it and tuned the effort defaults.
- **Tool set:** chosen in code, per job kind, from one catalogue of task operations; no `hub.yaml` key.
- **Remove:** the AI gets no Remove tool.
- **AI status:** Go API (`Status`, `ErrUnavailable`) and log lines only; HTTP exposure belongs to `rest-api`.
- **Queue:** bounded FIFO, 32 waiting jobs; one more fails at once with `ErrBusy`; a waiting job leaves the queue when its context ends.

**Standing requirements:**
- skills: coding-standards
- No code or test writes into this repository's `.capcom/` (Note `dev-vs-runtime-store`): tests open spaces under `t.TempDir()` with `space.OpenAll`, and skip with `t.Skip` when `exec.LookPath("git")` fails.
- apogee pinned at v0.38.1; only `internal/assistant` and `internal/tasktools` import `github.com/airiclenz/apogee`.
- Tests reach no model server: they use `internal/fakellm` on loopback. No item runs the latency probe (the model server is shared).
- The API key is never logged, put in an error or written to a file.
- The product name appears only in `cmd/doolittle` and `config.configDirName` (Note `product-name`) — not in the system prompt either.

**Out of scope:**
- Proposals and accept/reject (`ai-proposal-format`), memory Notes (`ai-memory-notes`), the capture, triage and plan features and their prompts.
- Any HTTP route for AI; the scheduler.
- Running the latency probe; closing `embed-apogee-engine`.

## 1. Optional `ai:` block in the hub configuration — ✅ DONE (2026-12-11)

NOTES (2026-12-11): default efforts are exported constants (`DefaultCaptureEffort`, `DefaultTriageEffort`, `DefaultPlanEffort`) beside `DefaultModel`; an empty query (`?`) and an empty fragment (`#`) are refused along with non-empty ones; a null `ai:` key (no mapping) decodes as no block and leaves AI disabled.

**What:**
**Goal:** `config.Load` accepts an optional `ai:` block and returns it validated with defaults applied; a file without it loads with `Config.AI == nil`.
**Approach (assumed at the header base):** extend `internal/config` (no new package). Add `AI *AI \`yaml:"ai"\`` to `Config` and types `AI{Endpoint, Model, APIKeyEnv (yaml api_key_env), Effort}` and `Effort{Capture, Triage, Plan string}` (structs, not maps, so `KnownFields` catches typos). Add `DefaultModel = "local/Qwen4-35B-A3B-UD-IQ4_XS"` and default efforts capture `low`, triage `high`, plan `high`, applied in `Load` per empty field. Validation in `validate` via a new `validateAI`, each error naming the key and value as the existing ones do:
- `ai.endpoint` required; `url.Parse` must give scheme `http` or `https`, a host, no query or fragment; a path ending in `/v1` or `/v1/` is refused with "give the server base URL without /v1".
- `ai.api_key_env` optional; matches `^[A-Za-z_][A-Za-z0-9_]*$`. Config never reads the variable.
- each effort is one of `off none minimal low medium high xhigh max` (apogee's names; config does not import apogee).
- an empty `ai:` mapping (`ai: {}`) fails as a missing endpoint.
Update the `Config`/`Load` doc comments to name the block.
**Files:** internal/config/config.go, internal/config/config_test.go
**Read first:** internal/config/config.go — Config, Load, validate, decode (KnownFields), validateSpaces; internal/config/config_test.go — TestLoad, writeConfigFile; cmd/doolittle/main.go — run (the only config.Load caller)
**Tests:** table tests: no block → nil; minimal block → defaults filled; each invalid value → error naming the key; `/v1` suffix refused; unknown key under `ai` refused; partial effort keeps the other defaults.
**Acceptance:**
- `go build ./... && go test ./internal/config/...`
- `go vet ./internal/config/...`
**Commit:** `feat(config): add the optional ai block for the model server`

## 2. Fake OpenAI-compatible model server for tests — ✅ DONE (2026-12-11)

NOTES (2026-12-11): the streamed reply sends no usage chunk, even when the request sets `stream_options.include_usage` (apogee treats usage as optional); text and tool-call arguments are each split into two fragments, and tool-call ids are `call_<turn>_<i>`, unique across the server.
NOTES (2026-12-11): an empty text turn (what the server answers past the script) is one apogee's agent loop faults as an empty reply (`replyFault`), so item 3's tests must script every turn the Agent will request.

**What:** Recast at the regression check (2026-12-11).
**Goal:** package `internal/fakellm` serves a scripted OpenAI-compatible model on an `httptest` server, streaming chunks shaped as apogee's provider decodes them (`sseChunk`/`sseDelta`/`sseToolCall`), tool calls included, and records every request body; the apogee Agent round trip is checked by item 3's tests.
**Approach (assumed at the header base):** new package, imported only from tests, no apogee import. `New(t testing.TB, model string, turns ...Turn) *Server`, closed by `t.Cleanup`. `Turn{Text string; ToolCalls []ToolCall}`, `ToolCall{Name string; Arguments string}`. Routes: `GET /v1/models` lists `model`; `POST /v1/chat/completions` answers the next scripted turn, as SSE chunks when the request has `stream: true` (text deltas, then tool-call deltas with ids, a `finish_reason`, `data: [DONE]`) and as one JSON body otherwise; past the script it answers an empty text turn. `URL()` is the base URL without `/v1`. `Requests() []json.RawMessage` returns the chat bodies in order. `SetHang(bool)`: while set, `POST /v1/chat/completions` holds the request until the client cancels or the server stops, while `GET /v1/models` keeps answering, so a hung fake models a slow but reachable server. `Stop()` is the unreachable case: it releases held requests and closes the server and every client connection, so the endpoint refuses connections; `t.Cleanup` runs it too. Read apogee's provider client at v0.38.1 (`internal/provider`) for the exact SSE shape it parses, and its own stub (`internal/stubllm`) as the reference — copy behaviour, not code.
**Regression guard.** `SetHang` holds only `POST /v1/chat/completions`; `GET /v1/models` keeps answering, so a hung fake looks reachable to a probe and models a slow server; `Stop` is the unreachable case.
A held request waits on `r.Context().Done()` and on a server-owned done channel; `Stop` calls `CloseClientConnections` BEFORE closing that channel, then `(*httptest.Server).Close`, and a handler released by the channel aborts with `panic(http.ErrAbortHandler)`: a released handler that returns having written nothing gets `200` with an empty body, not an error. `Close` alone waits on active requests without cancelling them, and closing only the listener leaves a keep-alive connection that still answers (GOROOT `net/http/httptest/server.go`). `Stop` runs once (`sync.Once`): `t.Cleanup` repeats it after an explicit `Stop`, and a second close of the done channel panics. A chat request is recorded before it is held.
**Files:** internal/fakellm/fakellm.go, internal/fakellm/fakellm_test.go
**Read first:** apogee v0.38.1 internal/provider/stream.go — sseChunk, sseDelta, sseToolCall; apogee v0.38.1 internal/provider/wire_openai.go — stream_options; GOROOT net/http/httptest/server.go — (*Server).Close, CloseClientConnections; apogee v0.38.1 internal/stubllm/server.go — New; apogee v0.38.1 internal/agent/loop.go — replyFault
**Tests:** a streamed text turn and a streamed tool-call turn decode as OpenAI chunks; `Requests` records bodies; `SetHang` blocks a chat request until the client cancels while `GET /v1/models` still answers; with a chat request held, `Stop` returns promptly and the request gets a transport error, never a `200`; `Stop` called twice, then the cleanup, does not panic; after `Stop` a request fails to connect, a keep-alive client that probed before included.
**Acceptance:**
- `go build ./... && go test ./internal/fakellm/...`
- `go vet ./internal/fakellm/...`
**Commit:** `test(fakellm): add a scripted OpenAI-compatible model server`

## 3. One apogee session per AI job — ✅ DONE (2026-12-11)

NOTES (2026-12-11): the plan leaves `settings` unspecified; it is an unexported struct {endpoint, model, apiKey string; efforts map[Kind]string} and runSession looks up the job kind's effort itself (a kind missing from the map sends no effort), so item 4 can build it straight from its Config.
NOTES (2026-12-11): per the regression guard, the event sink does not accumulate TokenEvent text into the result: Result.Text is the last MessageEvent's text, and the last ErrorEvent's text is the fault text wrapped with errUpstream ("turn abandoned" when apogee reported none); a Close failure after a successful run is returned as an error.
NOTES (2026-12-11): `go get` raised the go directive to 1.26.11 (apogee's minimum) and bumped golang.org/x/sys and x/text as indirect deps; go.mod is as `go mod tidy` wrote it.

**What:** Recast at the regression check (2026-12-11).
**Goal:** `internal/assistant` runs one job as one apogee Agent in Ask-Before mode with the hub's own system prompt, the job kind's effort and exactly the tool registry it is given, and returns the answer text; apogee v0.38.1 is required in `go.mod`.
**Approach (assumed at the header base):** `go get github.com/airiclenz/apogee@v0.38.1` (raises the `go` directive to apogee's; keep what `go mod tidy` writes). New package `internal/assistant` with exported `Kind` (`KindCapture "capture"`, `KindTriage "triage"`, `KindPlan "plan"`), `Job{Kind; SpaceID; Input string; Stream func(text string)}` and `Result{Text string}`. Unexported `runSession(ctx, settings, job, tools *apogee.ToolRegistry, approver apogee.Approver) (Result, error)`: builds `apogee.Config` with `Endpoint`, `Model`, `APIKey`, `Mode: apogee.ModeAskBefore`, `SystemPrompt` from `system_prompt.md` (`//go:embed`), `Tools` (never nil: an empty `apogee.NewToolRegistry()` when none, so no built-in tool is ever added), `WorkspaceDir` empty, `Approver`, the kind's effort on `Profile.Thinking.Effort`, `StreamIdleTimeout` 5 minutes, and an `Events` sink that appends each `TokenEvent.Text` to the result and passes it to `job.Stream` when set; then `New`, `Submit(UserInput{Text: job.Input})`, `Run(ctx)`, `Close`. The system prompt: a personal task assistant that acts only through its tools, never invents task ids, says that changes are proposals the user approves, answers briefly in the user's language; it names no product.
**Regression guard.** apogee's `Run` reports a cancel and an upstream fault in `StepResult` with a nil error, so `runSession` maps them: `StatusCancelled` (or a done ctx) returns `ctx.Err()`, and a faulted result returns an error wrapping an unexported sentinel `errUpstream` with the fault text; items 4 and 7 rely on this mapping.
`Result.Text` is the final `MessageEvent`'s text, not the sum of every `TokenEvent`: a re-stream after `StreamResetEvent` and a tool-call Turn's preamble would duplicate or pollute it (apogee `internal/agent/loop.go`); `job.Stream` still receives each `TokenEvent.Text`.
**Files:** go.mod, go.sum, internal/assistant/session.go, internal/assistant/system_prompt.md, internal/assistant/session_test.go
**Read first:** apogee v0.38.1 internal/agent/agent.go — New, Run; internal/domain/config.go — Config (SystemPrompt is a template, StreamIdleTimeout, Inspector, Tools), StepResult.Faulted; internal/agent/construct.go — resolveTools; internal/prompt/prompt.go — Render (no trim, so the system message equals a placeholder-free prompt); internal/provider/wire_openai.go — applyEffort (zero dialect emits chat_template_kwargs.reasoning_effort); internal/domain/events.go — MessageEvent
**Tests:** against `fakellm` with `Inspector: true` or the recorded bodies: the system message equals the embedded prompt; the request carries the kind's effort; with an empty registry the request offers no tools; streamed text reaches both `Result.Text` and `Stream`; a cancelled ctx ends the run with ctx's error; a faulted run (an empty reply past the script) returns an error wrapping `errUpstream`; a tool-call turn followed by a text turn gives `Result.Text` equal to the final text only.
**Acceptance:**
- `go build ./... && go test ./internal/assistant/...`
- `go vet ./internal/assistant/...`
**Commit:** `feat(assistant): run one AI job as an embedded apogee session`
Depends on items 1 and 2.

## 4. The assistant: one job at a time from a bounded queue — ✅ DONE (2026-12-11)

NOTES (2026-12-11): `Close` takes and returns nothing (no failure is possible; a second call only waits for the worker); a running job cancelled by `Close` ends with `ErrClosed` (via `context.WithCancelCause`), while one whose own ctx ended returns ctx's error.
NOTES (2026-12-11): `New` validates `Efforts` and keeps a copy as `map[Kind]string` in item 3's `settings`; the conversion to `apogee.ThinkingEffort` stays in `sessionConfig`, so session.go is unchanged. A `ToolSource` error fails the job with it wrapped; jobs log one `ai job done` / `ai job failed` line (kind, space, elapsed, error).
NOTES (2026-12-11): queue tests observe enqueueing only through public behaviour: the first `ErrBusy` return marks a full queue, and a short settle sleep lets a single Run join the queue (arrival-order, cancelled-waiting and Close tests); an extra arrival-order test pins FIFO beyond the plan's list.

**What:** Recast at the regression check (2026-12-11).
**Goal:** `assistant.New(Config)` returns an `*Assistant` whose `Run(ctx, Job)` runs jobs strictly one at a time in arrival order, refuses a job with `ErrBusy` when 32 are already waiting, lets a waiting job leave when its ctx ends, refuses writes through the default Approver, and stops on `Close`.
**Approach (assumed at the header base):** extends `internal/assistant`. `Config{Endpoint, Model, APIKey string; Efforts map[Kind]string; Tools ToolSource; Approver apogee.Approver; Logger *slog.Logger}`; `type ToolSource func(ctx context.Context, kind Kind, spaceID string) (*apogee.ToolRegistry, error)`; nil `Tools` means an empty registry. `New` validates each `Efforts` entry (unknown kind or an effort name apogee does not know → error) and converts it to `apogee.ThinkingEffort` internally, so callers never import apogee. One worker goroutine takes jobs from a mutex-guarded waiting list counted against `queueSize` (32), signalled on each add; `Run` adds without blocking (32 waiting → `ErrBusy`), then waits for its result or ctx; a job whose ctx ends while waiting leaves the list at once and frees its slot. Nil `Approver` → `refuseWrites`, an Approver answering `ApprovalDeny` with no reason, so the model reads apogee's fixed `tool call denied by approver`. `Close` stops taking jobs, cancels the running one, fails waiting ones with `ErrClosed`, and waits for the worker. Declare `ErrBusy`, `ErrClosed` in `errors.go`. One deep type: callers see `New`, `Run`, `Close` only.
**Regression guard.** `ToolSource` is `func(ctx context.Context, kind Kind, spaceID string) (*apogee.ToolRegistry, error)`; `Config.Efforts` is `map[Kind]string` holding apogee's effort names, and `New` validates each (unknown name or unknown kind → error) and converts to `apogee.ThinkingEffort` internally, so `cmd/doolittle` never imports apogee; `Approver` stays `apogee.Approver`, set only by tests (nil → `refuseWrites`).
Waiting jobs sit in a mutex-guarded list counted against `queueSize`, with a signal to the worker, not in a buffered channel: a job whose ctx ends leaves the list at once and frees its slot. `refuseWrites` returns `ApprovalDeny` with no reason; the model reads apogee's fixed `tool call denied by approver` (`internal/agent/dispatch.go`).
An end-to-end test pins the default: `New` with nil `Approver`, a `ToolSource` registering one non-read-only tool, and a fake scripting its call then text; the second recorded chat body carries the tool result `tool call denied by approver`, and the tool's `Execute` never runs.
**Files:** internal/assistant/assistant.go, internal/assistant/errors.go, internal/assistant/assistant_test.go
**Read first:** apogee@v0.38.1 internal/domain/approval.go — Approver, ApprovalDeny; apogee@v0.38.1 internal/agent/dispatch.go — approve (fixed denial text); apogee@v0.38.1 internal/agent/agent.go — Run (cancel → StatusCancelled); apogee@v0.38.1 internal/domain/config.go — ThinkingEffort.Valid ("" is valid); internal/fakellm (item 2) — SetHang, Requests, Stop
**Tests:** two concurrent jobs against a `fakellm` in hang mode: the second starts only after the first ends (the fake sees one request at a time); with job 1's chat request recorded by the fake, 33 concurrent Runs give exactly one `ErrBusy`; 32 jobs waiting behind a hung job, all cancelled → a new job is accepted; a waiting job whose ctx is cancelled returns ctx's error and never reaches the fake; `Close` with a running and a waiting job returns both `ErrClosed`/ctx errors and leaks no goroutine; `refuseWrites` returns `ApprovalDeny`; with nil `Approver`, a scripted call of a non-read-only tool gets the tool result `tool call denied by approver` in the next recorded chat body and the tool's `Execute` never runs; `New` refuses an unknown effort name and an unknown kind.
**Acceptance:**
- `go build ./... && go test -race ./internal/assistant/...`
- `go vet ./internal/assistant/...`
**Commit:** `feat(assistant): queue AI jobs and run them one at a time`
Depends on item 3.

## 5. Read-only task tools for the AI — ✅ DONE (2026-12-11)

NOTES (2026-12-11): the package's entry point is the exported `ReadTools(service *task.Service, spaceID string) []apogee.Tool` (get_task, task_tree, ready_tasks, search_tasks in that order); item 6's catalogue is expected to build on it. Results leave out `ETag` (task edits compare Seen values, not etags) and omit empty optional keys; `InvalidExt` is rendered as `invalid_time_fields`.
NOTES (2026-12-11): apogee v0.38.1 does not export `ErrorResult`/`OKResult` from its public package, so results are built as `apogee.ToolResult{..., IsError: true}` directly. Any non-ctx failure (task error or other) becomes an error result with `err.Error()`; a failure while ctx has ended, or one matching context.Canceled/DeadlineExceeded, is returned as a Go error. Blank `id` (get_task) and blank `text` (search_tasks) are refused as bad arguments.

**What:**
**Goal:** package `internal/tasktools` turns the read operations of `task.Service` into apogee tools bound to one space — `get_task`, `task_tree`, `ready_tasks`, `search_tasks` — each `ReadOnly()` true, with a JSON schema and a JSON result.
**Approach (assumed at the header base):** new package, an adapter over `task.Service` (D8: the operations stay defined once in `internal/task`; no logic is copied here). One unexported tool type per operation, each holding the `*task.Service` and the space id, implementing `apogee.Tool` plus `ReadOnly() bool`. Arguments decoded strictly (unknown fields refused); results marshalled from `task.Task` / `task.Summary` / `task.Node` into a stable JSON shape with snake_case keys, never Go field names. A `task` error becomes a tool result marked as an error with a plain message (`not found: <id>`, the `ErrInvalid` text), never a Go error from `Execute`, so the model can recover; ctx errors are returned as errors. Tools hold no mutable state (apogee's statelessness contract).
**Regression guard.** A `task` error's tool result carries that error's own `err.Error()` text (capcom's wording, e.g. `id "<id>" not found`, or `ambiguous name ...` with its candidates; `mappedError.Error` in `internal/task/errors.go`); no per-sentinel text is written. Tests assert the error flag and that the text names the id, never a pinned `not found: <id>`.
**Files:** internal/tasktools/read.go, internal/tasktools/result.go, internal/tasktools/read_test.go
**Read first:** internal/task/read.go — Service.Get, Service.Tree, Service.Ready, Service.Search; internal/task/errors.go — mappedError; apogee internal/domain/tools.go — Tool, ErrorResult; internal/task/testutil_test.go — newService (package-private, so copy its space.OpenAll and git-skip pattern; it cannot be imported)
**Tests:** over a temp space: each tool's `Execute` with valid args returns the expected JSON; an unknown id gives an error result whose text names the id; bad args give an error result; every tool reports `ReadOnly() == true` and a schema that parses as JSON.
**Acceptance:**
- `go build ./... && go test ./internal/tasktools/...`
- `go vet ./internal/tasktools/...`
**Commit:** `feat(tasktools): expose task reads to the AI as read-only tools`
Depends on item 3.

## 6. Write tools, the catalogue and the per-kind tool source — ✅ DONE (2026-12-11)

NOTES (2026-12-11): write tools are one generic type `writeTool[A]` (name, description, schema, apply func) with a single decode → apply → JSON Execute, instead of a type per tool as read.go has; each declares `ReadOnly() false` explicitly. Exported entry point `WriteTools(service, spaceID)`; `Source(service)` registers ReadTools+WriteTools in a fresh registry and returns `Subset(kindTools[kind]...)`, so the menu order is the catalogue's.
NOTES (2026-12-11): `Source` returns any error from `svc.Get(ctx, spaceID, space.InboxID)` as is (the guard names only the ErrUnknownSpace case; a ctx or store failure there is returned too rather than ignored), and fails with a plain error for a job kind absent from `kindTools`.
NOTES (2026-12-11): `update_task` takes each field as `{"seen", "new"}` (both required); time fields are text, "" for none, parsed with timefield.ParseMoment/ParseRule; a stale seen value surfaces as the ConflictError's own text. complete_task/drop_task answer `{"task", "made_ready"}`. read_test.go gains `newSpace(t) (*task.Service, *store.Store)`; `newService` now wraps it, so item 5's callers are unchanged.

**What:** Recast at the regression check (2026-12-11).
**Goal:** `internal/tasktools` also offers `create_task`, `update_task`, `move_task`, `add_dependency`, `remove_dependency`, `complete_task`, `drop_task`, `reopen_task`, `add_log_entry` (no remove tool), acting as `task.Actor{Kind: task.ActorAI}`; `tasktools.Source(svc)` returns an `assistant.ToolSource` giving each job kind its tools from one catalogue; and an AI job's tool menu is exactly that set, with every write refused by the assistant's default Approver.
**Approach (assumed at the header base):** extends `internal/tasktools`. Write tools are not `ReadOnly`, so apogee gates each through the Approver. `update_task` takes the D23 pairs (seen value, new value) per field and maps them onto `task.Edit` / `task.Change`. The catalogue is one ordered list of the 13 tool names; `kindTools map[assistant.Kind][]string` gives every kind the whole catalogue for now (later feature issues narrow it). `Source` builds a fresh `apogee.ToolRegistry` per call; an unknown space id fails with an error wrapping `task.ErrUnknownSpace`.
**Regression guard.** `Source(svc)` returns the item-4 `ToolSource` signature, ctx included, and passes ctx to nothing that outlives the call; it checks the space with `svc.Get(ctx, spaceID, space.InboxID)` (the inbox always exists) and returns that error when it wraps `task.ErrUnknownSpace`; `internal/task` stays untouched (`storeOf` is unexported).
Only `reopen_task` and `add_log_entry` record an author (a Log entry by `actor.Author()`, `internal/task/lifecycle.go`); create, update, move, the dependency tools, complete and drop record none, so their tests assert the written effect read back through `Service.Get`.
`Task` carries no Log (`notesOf` strips it), so the Log tests read the store: the tasktools test helper keeps the space's `*store.Store` (`Set.Get(id)`'s `Store`; item 5's helper is extended to return it) and asserts the Issue body holds ` ai: reopened: <reason>` / ` ai: <text>`.
The integration test scripts a closing text turn after the `create_task` call (past the script the fake's empty turn faults with `errUpstream`) and asserts `Run` returns a nil error.
**Files:** internal/tasktools/write.go, internal/tasktools/catalogue.go, internal/tasktools/write_test.go, internal/tasktools/catalogue_test.go, internal/tasktools/read_test.go (item 5's helper returns the store)
**Read first:** internal/task/update.go — Edit, Change; internal/task/lifecycle.go — Reopen, AddLogEntry; internal/task/structure.go — Move; internal/task/update_test.go — logOf; apogee internal/domain/tools.go — ToolRegistry.Register, ErrorResult
**Tests:** each write tool's `Execute` called directly applies its operation, read back through `Service.Get`; `reopen_task` and `add_log_entry` write a Log entry authored `ai`, read from the store's Issue body; `Source` with an unknown space id fails with an error wrapping `task.ErrUnknownSpace`; an integration test runs `assistant.New` with `Source` against `fakellm`: the recorded request's tool list is exactly the 13 names; a scripted `create_task` call followed by a closing text turn: the call is refused by the default Approver, `Run` returns a nil error, and the space holds no new task.
**Acceptance:**
- `go build ./... && go test ./internal/tasktools/... ./internal/assistant/...`
- `go vet ./internal/tasktools/...`
**Closes:** ai-task-tools
**Commit:** `feat(tasktools): add the write tools and the per-kind tool catalogue`
Depends on items 4 and 5.

## 7. AI status and failing fast when the model server is down — ✅ DONE (2026-12-11)

NOTES (2026-12-11): the plan left Check's return value open; it returns nil when the server answers, an error wrapping ErrUnavailable (with the reason) when it does not, ctx's error when ctx ended first, and nil on a Disabled assistant. The probe is GET <endpoint>/v1/models through http.DefaultClient; the pre-job and post-upstream-fault probes live in the new runChecked, which runJob now calls in place of runWithTools.
NOTES (2026-12-11): added one test beyond the plan's list: a non-2xx model list answer marks the server unavailable, and the probe sends the key as a bearer token.

**What:** Recast at the regression check (2026-12-11).
**Goal:** the assistant knows whether the model server answers: `Status()` returns `StatusDisabled`, `StatusAvailable` or `StatusUnavailable`; `Check(ctx)` probes and records it; a job whose probe fails returns `ErrUnavailable` at once; `assistant.Disabled()` returns an assistant whose `Run` always fails with `ErrUnavailable`; while a job hangs on a slow server, task operations on the same space still complete.
**Approach (assumed at the header base):** extends `internal/assistant`. The probe is `GET <endpoint>/v1/models` with the bearer key, 5-second timeout (`probeTimeout`); any transport error, timeout or non-2xx is unavailable. The worker probes before each job it takes, and again at once after a job fails with an upstream error (see Regression guard). `Status()` is the last recorded value, `StatusUnavailable` before the first probe. Every change of status is logged once (`ai available` info / `ai unavailable` warn with the reason, never the key). Declare `ErrUnavailable`.
**Regression guard.** `Status()` returns `StatusUnavailable` until the first probe; the first `Check` or pre-job probe always logs its result (`ai available` info / `ai unavailable` warn with the reason), and afterwards only a change of status logs a line; the degradation test uses `SetHang` (probe answers, job hangs).
A job error wrapping `errUpstream` does not by itself mark the status unavailable: the worker probes `/v1/models` at once; when the probe fails the status becomes unavailable and `Run` returns the error wrapped in `ErrUnavailable`; when the probe succeeds the status stays available and `Run` returns the job's error unwrapped (a model fault, a recovered panic or an overflow on a reachable server is not unavailability); add a test for each branch.
A nil `Config.Logger` becomes `slog.New(slog.DiscardHandler)`: logging through a nil `*slog.Logger` panics. `Disabled().Check` returns at once without probing, recording or logging (`Status` stays `StatusDisabled`), and `Disabled().Close` is a no-op.
A probe ended by its own ctx (`ctx.Err() != nil`) records and logs nothing and returns `ctx.Err()`, so a shutdown mid-probe never logs a false `ai unavailable`.
**Files:** internal/assistant/status.go, internal/assistant/assistant.go, internal/assistant/errors.go, internal/assistant/status_test.go, internal/assistant/degrade_test.go
**Read first:** apogee internal/provider/client.go — NewClient, resolveAPIPrefix, ModelsPath; apogee internal/domain/config.go — StepResult.Faulted; internal/task/create.go — Service.Create; internal/task/update.go — Service.Update; internal/task/lifecycle.go — Service.Complete; cmd/doolittle/main.go — run
**Tests:** `Check` against a live `fakellm` → available; after `Stop` → unavailable within the timeout; a queued job after `Stop` returns `ErrUnavailable` without waiting for apogee's re-stream budget; with a job's chat request held (`SetHang`), `Stop` → `Run` returns an error wrapping `ErrUnavailable` and `Status` is unavailable; a run that faults on a live fake (an empty reply past the script) returns an error wrapping `errUpstream` and not `ErrUnavailable`, and `Status` stays available; `Disabled().Run` → `ErrUnavailable`, `Status` → disabled, `Disabled().Check` logs nothing and leaves `Status` disabled, `Disabled().Close` returns; a `Check` with a cancelled ctx returns `ctx.Err()`, logs nothing and leaves `Status` unchanged; the first `Check` logs one line whether available or not, a repeated unchanged result logs none, and one status change logs one line. `degrade_test.go` (package `assistant_test`, with `tasktools.Source` over a temp space): with `SetHang` set and the job's chat request recorded by the fake, `task.Service` Create, Get, Update and Complete each return within 2 seconds.
**Acceptance:**
- `go build ./... && go test -race ./internal/assistant/...`
- `go vet ./internal/assistant/...`
**Commit:** `feat(assistant): report AI status and fail fast when the model server is down`
Depends on item 6.

## 8. Start the assistant with the hub — ✅ DONE (2026-12-11)

NOTES (2026-12-11): TestRunAICheckOutlivesCancel uses a plain httptest server whose model list answers after 300 ms instead of internal/fakellm: fakellm's model list never delays, so a fakellm-backed test passes even with the first-Check wait removed; the slow stand-in is loopback-only and is the test that fails when run stops waiting for the first probe.
NOTES (2026-12-11): the key check (apiKeyOf) runs after config load and logger setup but before signal.NotifyContext and space.OpenAll; an unset or empty variable fails with "ai.api_key_env: environment variable <NAME> is unset or empty", never the value.

**What:** Recast at the regression check (2026-12-11).
**Goal:** `doolittle` builds the assistant from the `ai:` block at start, logs its status, and closes it on shutdown; without the block it logs `ai disabled` and runs; with the model server down it logs `ai unavailable` and still serves; `api_key_env` naming an unset or empty variable stops start with exit 1 and a message naming the variable.
**Approach (assumed at the header base):** extend `run` in `cmd/doolittle/main.go`: after the spaces open, build `task.New(spaces)`, then a helper `newAssistant(hubConfig.AI, svc, logger)` returning `assistant.Disabled()` for a nil block, else `assistant.New` with the endpoint, model, key from `os.Getenv(APIKeyEnv)`, efforts as a `map[assistant.Kind]string` built from `config.Effort{Capture, Triage, Plan}`, and `tasktools.Source(svc)`. Call `Check` once (see Regression guard) and defer `Close`. Update the package doc comment.
**Regression guard.** No `assistant.ParseEffort` and no `internal/assistant/effort.go` — main passes the config effort strings as `map[assistant.Kind]string`; main logs `ai disabled` itself for a nil block and relies on item 7's first-`Check` log for available/unavailable; remove `internal/assistant/effort.go` from **Files:**
Resolve and check the `api_key_env` variable before `space.OpenAll`, so an unset key creates no space; only the assistant's construction follows the spaces. The first `Check` runs in a goroutine under `context.WithoutCancel(ctx)` (`probeTimeout` bounds it), so binding never waits on the probe (`probeTimeout` equals the tests' 5 s `startupTimeout`); `run` waits for that goroutine after `server.Run` returns and before it returns (`startHub`: stderr is read only after `run` returns), then closes the assistant and then the spaces, in that order (defer LIFO). Update every doc comment in `cmd/doolittle` that lists the exit-1 causes or the startup steps, `run`'s included.
**Files:** cmd/doolittle/main.go, cmd/doolittle/main_test.go
**Read first:** cmd/doolittle/main.go — run, closeSpaces, package doc; cmd/doolittle/main_test.go — startHub, waitForExit, TestRunCreatesSpace; internal/task/task.go — New; internal/config/config.go — Config
**Tests:** `run` with a config pointing at a `fakellm` logs `ai available` exactly once; with a stopped fake logs `ai unavailable` exactly once and still binds; without the block logs `ai disabled`; with `api_key_env` unset exits 1 naming it and creates no space; the key's value never appears in stderr; with an `ai:` block on a live fake, cancelling ctx returns `exitOK` within `returnTimeout`, and cancelling right after binding still logs `ai available`, never `ai unavailable`, before `run` returns.
**Acceptance:**
- `go build ./... && go test ./cmd/doolittle/... ./internal/assistant/...`
- `go vet ./cmd/doolittle/...`
**Closes:** ai-graceful-degradation
**Commit:** `feat(hub): start the assistant from the ai config`
Depends on items 1 and 7.

## 9. Latency probe the owner runs against the real model server — ✅ DONE (2026-12-11)

NOTES (2026-12-11): `Result.FirstOutput` is measured from the start of the session (after the queue wait and the pre-run probe), while the probe's time to first answer text and total time are measured from the `Run` call; the log line names both origins. The first answer text is the first streamed chunk, which may be the preamble of a reply that ends in tool calls (as `Job.Stream` documents).
NOTES (2026-12-11): projects are seeded as two inbox tasks with five child tasks each (`task.Service.Create` has no top-level project placement), giving 8 loose + 2 project + 10 child = 20 tasks; every third task gets a due date relative to today. The capture job runs under the default Approver, so its write tools are refused as the hub would refuse them.
NOTES (2026-12-11): the probe was never run against a model server; its seeding path was smoke-run only against a closed loopback port (jobs failed fast with ErrUnavailable, seeding succeeded).

**What:**
**Goal:** `go test ./internal/assistant/ -run TestLatencyProbe -v` skips unless `HUB_AI_PROBE_ENDPOINT` is set; when set it runs a capture-style job (effort `low`) and a plan-style job (effort `high`) with the real tools over a seeded temp space against that server and logs time to first token and total time for each; it asserts nothing about timing.
**Approach (assumed at the header base):** new test file in package `assistant_test`. Env: `HUB_AI_PROBE_ENDPOINT`, `HUB_AI_PROBE_MODEL` (default `config.DefaultModel`), `HUB_AI_PROBE_API_KEY` (optional). Seed 20 tasks across `inbox` and two projects with `task.Service`. Capture input: a short free-text line with two tasks and a date; plan input: "Plan my day from my open tasks." Log with `t.Logf`. A doc comment says the model server is shared: run it only when the owner knows the server is free. The executor never runs it with the variable set.
**Regression guard.** `Job.Stream` sees only `TokenEvent`s, so a high-effort job's first answer text arrives near its end (reasoning comes as `ReasoningEvent`; apogee `internal/domain/events.go`). The session also times the first `ReasoningEvent` or `TokenEvent` and exposes it on `Result` (e.g. `FirstOutput time.Duration`); the probe logs time to first output and time to first answer text, plus total time.
**Files:** internal/assistant/latency_probe_test.go, internal/assistant/session.go, internal/assistant/session_test.go
**Read first:** internal/task/create.go — NewTask.Parent, Service.Create; internal/space/space.go — InboxID, OpenAll; internal/task/testutil_test.go — newService (pattern: LookPath git, OpenAll under t.TempDir); apogee@v0.38.1 internal/domain/events.go — TokenEvent, ReasoningEvent; internal/config/config.go — DefaultModel (item 1)
**Tests:** the probe itself; without the variable it reports SKIP; against `fakellm` a streamed turn sets `Result.FirstOutput`.
**Acceptance:**
- `go vet ./internal/assistant/...`
- `go test ./internal/assistant/ -run TestLatencyProbe -v 2>&1 | grep -q SKIP`
**Commit:** `test(assistant): add an opt-in latency probe for the model server`
Depends on item 7.
