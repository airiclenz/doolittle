# REST API — plan

**Goal:** the hub serves every task operation, the proposal operations, capture and triage as JSON over REST under `/api/v1/`, one route per task-core operation (D8). Edits are per-field compare-and-set and answer 409 with the current task on a real conflict (D23). Every write still publishes its event through the existing broker.
**Date:** 2026-12-11
**Status:** unexecuted
**sized for:** ~200k-context host
**base:** 4d9c732
**Closes:** rest-api

**Regression check (2026-12-11, 4d9c732):**
- 1: guard folded (writer decision: FromSummaries, FromNewTask/FromEdit, taskjson.ErrInvalid; golden JSON pins)
- 2: guard folded (writer decision: taskjson.ErrInvalid → 400; events_test.go newMux call; hub wiring test)
- 3: guard folded (writer decision: ready and search through taskjson.FromSummaries)
- 4: guard folded (convert errors → 400; PATCH refuses a body id)
- 6: guard folded (Change.Create/Edit encode through item 1's FromNewTask/FromEdit)
- 7: recast (writer decision: triage ends with the hub's context, ErrClosed → 503, Goal qualified); supersedes the stop-order prose in cmd/doolittle/main.go doc comments
- 7: guard folded (re-check: capture-job proposal and running-hub wiring tests; nil Deps.Context → context.Background(); literal 2 s bound in ai_test.go)

**Sources:**
- Issue `rest-api` (`capcom context rest-api`): its Log is the spec
- Notes `d23-concurrent-edits`, `d8-one-operation-layer`, `d7-tailnet-no-accounts`, `d24-event-stream-sse`, `dev-vs-runtime-store`, `product-name`

**Ratified design calls:**
- **Scope:** tasks, proposals (list/get/accept/reject), capture and triage; `cmd/doolittle` constructs the proposal store, runner, capture and triage (owner, 2026-12-11).
- **Prefix:** every route is under `/api/v1/`; space-scoped routes under `/api/v1/spaces/{space}/` (owner, 2026-12-11).
- **Actor:** REST writes act as `task.Actor{Kind: task.ActorUser, Name: <X-Doolittle-Client header, "" when absent>}`; the header name is one constant (owner, 2026-12-11).
- **Date views:** no new query; `frontend-views` owns it (owner, 2026-12-11; logged there).
- **Error body:** `{"error":"<code>","message":"<text>"}`; a conflict adds `"fields":[...]` and `"current":<task>` (writer, 2026-12-11).

**Standing requirements:**
- skills: coding-standards
- No code or test writes into this repository's `.capcom/` (Note `dev-vs-runtime-store`): tests open spaces under `t.TempDir()`.
- Every new or changed test package runs under `-race`. JSON keys are snake_case.
- The REST handlers live in one new package `internal/api`; `internal/server` only mounts it. Handlers hold no business logic: each decodes, calls one operation, encodes.
- The package doc comment of `internal/api` lists every route with method, path, body and answer; each item adds its routes to it.

**Out of scope:**
- A list-by-date query or dates in summaries (`frontend-views`); authentication (D7); MCP; pagination; an AI status route; the daily plan (`ai-daily-plan`).
- A seen-parent check on move (the task core's `Move` takes none).

## 1. Shared JSON encoding of tasks

**What:**
**Goal:** a package `internal/taskjson` holds the JSON wire shapes of tasks and of task inputs, and `internal/tasktools` uses them; the AI tools' JSON input and output stay byte-for-byte as they were.
**Approach (assumed at the header base):** move, do not copy, the unexported shapes of `internal/tasktools` into exported ones in `internal/taskjson`: `summaryResult`, `taskResult`, `nodeResult` (result.go), `projectMapResult` (read.go), `createArgs`, `updateArgs`, `change[T]` and their converters `newTask()`, `edit()`, `changeOf`, `timeChangeOf` (write.go), and the strict decoder `decodeArgs` as `taskjson.Decode(data []byte, v any) error`. Export constructors from the task types (`taskjson.FromTask`, `FromSummary`, `FromNodes`, `FromProjectMap`) and the input converters as methods (`Create.NewTask() (task.NewTask, error)`, `Update.Edit() (task.Edit, error)`). One module, one reason to change: the wire form of a task. tasktools keeps only its tool-specific shapes (`proposedResult` and the like). No behaviour change; no new field.
**Regression guard.** taskjson also exports the list form FromSummaries (the moved summariesFrom, never nil, encodes []) and the encode direction of inputs, FromNewTask(task.NewTask) Create and FromEdit(task.Edit) Update, for item 6's proposal changes; every decode or convert failure in taskjson wraps one exported sentinel taskjson.ErrInvalid whose error text keeps the current "invalid arguments: ..." wording, so the AI tool output is unchanged; test both directions round-trip.
No tasktools test pins whole documents (read_test.go checks a key subset), so taskjson_test.go pins golden literal JSON strings, captured from the base encoder and compared with ==: a task with due, start, recur, labels, closed, reason and invalid_time_fields; a node with children; an empty project map (`[]`, not `null`).
**Files:** internal/taskjson/taskjson.go, internal/taskjson/taskjson_test.go, internal/tasktools/result.go, internal/tasktools/read.go, internal/tasktools/write.go
**Read first:** internal/tasktools/result.go — taskResult, summariesFrom, nodesFrom; internal/tasktools/read.go — decodeArgs, projectMapFrom; internal/tasktools/write.go — updateArgs.edit, changeOf; internal/tasktools/write_test.go — TestWriteTools_BadArguments_ErrorResult
**Tests:** taskjson round-trips: a task with due, start and recur encodes to the same JSON the tasktools tests pin; golden literal JSON for the task, node and empty project map above, compared with ==; `FromSummaries(nil)` encodes `[]`; `Create.NewTask()` of `FromNewTask(n)` equals `n` and `Update.Edit()` of `FromEdit(e)` equals `e`; `Decode` rejects unknown fields and trailing values; `Update.Edit()` rejects a pair with only `seen` or only `new`; every decode and convert failure matches `errors.Is(err, taskjson.ErrInvalid)` and its text starts `invalid arguments`. The existing tasktools tests pass unchanged.
**Acceptance:**
- `go build ./... && go vet ./internal/taskjson/... ./internal/tasktools/...`
- `go test -race -count=1 ./internal/taskjson/... ./internal/tasktools/...`
**Commit:** `refactor(tasktools): move the task wire shapes into internal/taskjson`

## 2. API package, error mapping, spaces and get-task routes

Depends on item 1.

**What:**
**Goal:** `GET /api/v1/spaces` and `GET /api/v1/spaces/{space}/tasks/{id}` answer from the running hub with JSON, and every task-core error maps to a fixed status and code.
**Approach (assumed at the header base):** new package `internal/api`: `New(deps Deps) http.Handler`, `Deps{Spaces []string; Tasks *task.Service; Log *slog.Logger}` (later items add fields). It owns a `*http.ServeMux` with full method patterns. Shared helpers in `internal/api`: strict body decoding through `taskjson.Decode` with a 1 MiB `http.MaxBytesReader` cap; `writeJSON(w, status, v)`; `writeError(w, log, err)`; `actorOf(r)` reading header `X-Doolittle-Client` (constant `clientHeader`).
Error mapping (`errors.Is`/`errors.As`): `task.ErrNotFound`, `task.ErrUnknownSpace` → 404 `not_found`; `task.ErrInvalid`, `timefield.ErrInvalid`, a decode failure → 400 `invalid`; an oversize body → 413 `too_large`; `*task.ConflictError` → 409 `conflict` with `fields` and `current` (via `taskjson.FromTask`); `task.ErrRefused` → 409 `refused`; a cancelled request context → no body written; anything else → 500 `internal` with a fixed message, the error logged at Error.
Routes: `GET /api/v1/spaces` → `{"spaces":[ids]}` in config order; `GET /api/v1/spaces/{space}/tasks/{id}` → the task (`Get` accepts a former id or unique prefix).
Wiring: `server.Deps` gains `API http.Handler`; `newMux` mounts it at `/api/` when non-nil. `cmd/doolittle` builds it with `spaces.IDs()` and the task service.
**Regression guard.** writeError maps taskjson.ErrInvalid to 400 invalid alongside task.ErrInvalid and timefield.ErrInvalid, with a table row for it.
`newMux`'s new signature breaks `internal/server/events_test.go:137` (TestEventsHeartbeat calls `newMux(discardLogger(), stream)`): update that call in this item. The hub wiring is tested: `cmd/doolittle/main_test.go` gains a test modelled on TestRunServesEvents in which `GET /api/v1/spaces` on the running hub answers `{"spaces":["main"]}`.
**Files:** internal/api/api.go, internal/api/errors.go, internal/api/tasks.go, internal/api/api_test.go, internal/server/server.go, internal/server/server_test.go, internal/server/events_test.go, cmd/doolittle/main.go, cmd/doolittle/main_test.go
**Read first:** internal/server/server.go — Deps, Run, newMux; internal/server/events_test.go — TestEventsHeartbeat; internal/task/errors.go — ErrInvalid, ConflictError; cmd/doolittle/main.go — run; cmd/doolittle/main_test.go — TestRunServesEvents
**Tests:** over `httptest.NewServer(api.New(...))` with a real `task.Service` on a temp space: spaces list; get by id and by prefix; unknown task and unknown space → 404 `not_found` body; every mapping row above through a table test on `writeError`, including a `taskjson.ErrInvalid` row → 400 `invalid`; a server test that `Run` with `Deps.API` set routes `/api/v1/spaces` to it and still serves `/health`; TestEventsHeartbeat compiles and passes with the new `newMux`; a `cmd/doolittle` test that `GET /api/v1/spaces` on the running hub answers `{"spaces":["main"]}`.
**Acceptance:**
- `go build ./... && go vet ./internal/api/... ./internal/server/... ./cmd/...`
- `go test -race -count=1 ./internal/api/... ./internal/server/... ./cmd/...`
**Commit:** `feat(api): serve spaces and tasks over REST under /api/v1`

## 3. Read routes: tree, ready, search, projects

Depends on item 2.

**What:**
**Goal:** the four list reads of the task core are served as JSON under `/api/v1/spaces/{space}/`.
**Approach (assumed at the header base):** extends `internal/api/tasks.go`; no new module. `GET .../tree` (`?closed=true` includes closed tasks; any other value of `closed` but `false` → 400) → `{"tree":[nodes]}`; `GET .../ready` → `{"tasks":[summaries]}`; `GET .../search?q=<text>` (missing or blank `q` → 400) → `{"tasks":[summaries]}`; `GET .../projects` → the project map. An empty list encodes as `[]`, never `null`. Encodings come from `internal/taskjson` only.
**Regression guard.** ready and search encode through taskjson.FromSummaries; no re-loop in internal/api.
**Files:** internal/api/tasks.go, internal/api/reads_test.go, internal/api/api.go
**Read first:** internal/task/read.go — Service.Tree, Service.Ready, Service.Search; internal/task/projects.go — Service.Projects, ProjectMap; internal/tasktools/read.go — projectMapFrom; internal/tasktools/result.go — summariesFrom; internal/tasktools/read_test.go — TestListProjects_NoProjects_EmptyListsNotNull
**Tests:** each route on a seeded temp space (an area with a project and a task, a closed task, a dependency): tree with and without closed; ready order; search hit and no hit (`[]`); projects; bad `closed` and blank `q` → 400; unknown space → 404.
**Acceptance:**
- `go vet ./internal/api/...`
- `go test -race -count=1 ./internal/api/...`
**Commit:** `feat(api): serve tree, ready, search and projects`

## 4. Create and edit routes

Depends on item 2.

**What:**
**Goal:** tasks, areas and projects are created over REST, and `PATCH` edits a task field by field with compare-and-set, answering 409 with the current task on a real conflict (D23).
**Approach (assumed at the header base):** extends `internal/api/tasks.go`. `POST .../tasks` body `taskjson.Create` → 201 + task (`Create`); `POST .../areas` body `{"title"}` → 201 + task (`CreateArea`); `POST .../projects` body `taskjson.Create` → 201 + task (`CreateProject`); `PATCH .../tasks/{id}` body `taskjson.Update` → 200 + task (`Update`). An empty edit is 400. The actor comes from `actorOf`. Conflicts map through `writeError` (item 2) unchanged.
**Regression guard.** A failure of `Create.NewTask()` or `Update.Edit()` (e.g. `{"title":{"new":"x"}}`) wraps `taskjson.ErrInvalid` (item 1) and answers 400 `invalid`, never 500, keeping the wording `write_test.go` pins ("title needs both seen and new").
`taskjson.Update` keeps the tool's `id` field (write.go:306), so `PATCH .../tasks/{id}` refuses a body that sets `id` with 400 `invalid`; the task id comes from the path only.
**Files:** internal/api/tasks.go, internal/api/writes_test.go, internal/api/api.go
**Read first:** internal/tasktools/write.go — updateArgs, updateArgs.edit, changeOf, createArgs.newTask; internal/task/update.go — Service.Update; internal/task/create.go — Service.Create; internal/task/concepts.go — CreateArea, CreateProject
**Tests:** create in inbox (no parent) and under a parent; with due/start/recur strings; unknown field → 400; a PATCH pair missing `seen` → 400 `invalid`; a PATCH body with `id` → 400 `invalid`, nothing written; area and project (label `project`); PATCH title with matching `seen` → 200; two PATCHes of different fields from the same stale read both land; a PATCH whose `seen` title is stale → 409 `conflict`, `fields` `["title"]`, `current` the stored task, nothing written; status into done via PATCH → 400; the `X-Doolittle-Client` value reaches the published event's actor (subscribe a test `task.Publisher`); an invalid header name (containing `:`) → 400.
**Acceptance:**
- `go vet ./internal/api/...`
- `go test -race -count=1 ./internal/api/...`
**Commit:** `feat(api): create and edit tasks with per-field conflict checks`

## 5. Lifecycle and structure routes

Depends on item 4.

**What:**
**Goal:** complete, drop, reopen, log, retire, move, dependency edits and removal are served under `/api/v1/spaces/{space}/tasks/{id}`.
**Approach (assumed at the header base):** new file `internal/api/lifecycle.go`, same helpers. `POST .../complete` → `{"task":..,"newly_ready":[ids]}`; `POST .../drop` body `{"reason"}` → same shape; `POST .../reopen` body `{"reason"}` → task; `POST .../log` body `{"text"}` → task; `POST .../retire` body `{"reason"}` → task (`RetireArea`); `POST .../move` body `{"parent"}` (`""` = top of tree) → task; `PUT .../deps/{dep}` → task (`AddDependency`); `DELETE .../deps/{dep}` → task (`RemoveDependency`); `DELETE .../tasks/{id}` → 204 (`Remove`). `newly_ready` encodes `[]` when empty.
**Files:** internal/api/lifecycle.go, internal/api/lifecycle_test.go, internal/api/api.go
**Read first:** internal/task/lifecycle.go — Complete, Drop, Reopen, AddLogEntry; internal/task/structure.go — Move, Remove, AddDependency; internal/task/concepts.go — RetireArea
**Tests:** complete a task that unblocks another → `newly_ready` names it; complete twice → 409 `refused`; drop and reopen with reason; reopen without reason → 400; log entry appears in the task; retire an area with open work → 409 `refused`; move under a project and to the top; add a dependency cycle → 409 `refused`; add and remove a dep; delete a leaf → 204 then 404; delete the inbox → 409 `refused`.
**Acceptance:**
- `go vet ./internal/api/...`
- `go test -race -count=1 ./internal/api/...`
**Commit:** `feat(api): serve task lifecycle and structure operations`

## 6. Proposal routes and the proposal store in the hub

Depends on item 2.

**What:**
**Goal:** the hub holds one proposal store publishing to the broker, and its pending proposals are listed, read, accepted and rejected over REST.
**Approach (assumed at the header base):** `api.Deps` gains `Proposals *proposal.Store`. New file `internal/api/proposals.go` with the proposal wire shapes (`proposal.Proposal`, `Change`, `Outcome` have no JSON tags; their task parts encode through `internal/taskjson`; these shapes have one consumer and stay in `internal/api`). `GET .../proposals` → `{"proposals":[...]}` (`List`, oldest first); `GET .../proposals/{id}` → proposal; `POST .../proposals/{id}/accept` body `{"selected":[numbers]}` → proposal with outcomes (`Accept` with `actorOf`); `POST .../proposals/{id}/reject` → 204. A proposal of another space answers 404. `proposal.ErrNotFound` maps to 404 `not_found` in `writeError`. `cmd/doolittle` builds `proposal.NewStore(logger, proposal.WithPublisher(broker))` and passes it.
**Regression guard.** No converter from `task.NewTask` or `task.Edit` to a wire shape exists at the base: `Change.Create` encodes through `taskjson.FromNewTask` and `Change.Edit` through `taskjson.FromEdit`, both exported by item 1 (this item changes no taskjson file).
**Files:** internal/api/proposals.go, internal/api/proposals_test.go, internal/api/api.go, internal/api/errors.go, cmd/doolittle/main.go
**Read first:** internal/proposal/store.go — Store, NewStore, List, Get, Reject, ErrNotFound; internal/proposal/accept.go — Store.Accept; internal/proposal/proposal.go — Change
**Tests:** a store seeded through `Store.Add` with a create and an update change: list, get (its create and update change decode back through `Create.NewTask()` and `Update.Edit()` to the stored values), get from the wrong space → 404; accept all → outcomes `applied` and the tasks written; accept with a stale update → outcome `stale` with `current`; accept with an empty `selected` → 400; reject → 204 then 404.
**Acceptance:**
- `go build ./... && go vet ./internal/api/... ./cmd/...`
- `go test -race -count=1 ./internal/api/... ./cmd/...`
**Commit:** `feat(api): serve proposals and keep them in the hub`

## 7. Capture and triage routes

Depends on item 6.

**What:**
Recast at the regression check (2026-12-11).
**Goal:** `POST /api/v1/spaces/{space}/capture` saves text as an inbox task and starts its AI job, and `POST /api/v1/spaces/{space}/triage` runs triage and answers its proposal; with the AI off, capture still saves, and with the AI off and an open inbox task, triage answers 503.
**Approach (assumed at the header base):** `api.Deps` gains `Capture *capture.Service` and `Triage *triage.Service`. New file `internal/api/ai.go`. Capture: body `{"text"}` → 201 + task, not waiting for the job. Triage runs synchronously under the request context: a stored proposal → 200 + proposal (item 6 shapes); nothing proposed or an empty inbox → 204. `writeError` maps `assistant.ErrUnavailable` → 503 `ai_unavailable` and `assistant.ErrBusy` → 503 `ai_busy`. `cmd/doolittle` builds `proposal.Runner{Assistant: hubAssistant, Store: store}`, `capture.New(taskService, runner, logger)` and `triage.New(taskService, runner)`, and defers `captureService.Close()` after the assistant's deferred Close so capture jobs end before the assistant closes.
**Regression guard.** api.Deps gains Context context.Context (the hub's run context); the triage handler runs under a context that ends when either the request context or Deps.Context ends, and when it ended for either reason writes no body, as item 2's cancelled-context rule does; assistant.ErrClosed maps to 503 ai_unavailable. Test: an assistant on internal/fakellm made to hang, triage in flight, cancel Deps.Context -> the handler returns well under shutdownTimeout (a literal bound; see below). The Goal reads "with the AI off and an open inbox task, triage answers 503", and the Disabled triage test seeds an inbox task first. Item 7 updates every doc comment in cmd/doolittle/main.go that states the stop order (rule: grep main.go for "close" in doc comments) so it names capture closing before the assistant and then the spaces.
This supersedes the stop order recorded in `cmd/doolittle/main.go`'s package doc ("closing the assistant and then the spaces", main.go:3-5) and in `run`'s doc (main.go:65-67); the "exit code is 0 after a clean stop" prose (main.go:18) stands.
`api.New` treats a nil `Deps.Context` as `context.Background()`, so the item 2–6 tests and helpers that build `Deps` without it keep working; a triage test whose `Deps` has no Context pins it. The hang test's bound is a literal in `ai_test.go` (2 s): `shutdownTimeout` is unexported in `internal/server` (server.go:36) and stays prose only.
Capture's job and the hub wiring are tested: with `internal/fakellm` scripted to answer one tool call (as `newMoveFixture` in internal/triage/triage_test.go does), capture leaves a `"capture"`-kind proposal listed by `GET .../proposals`; a `cmd/doolittle/main_test.go` test on the running hub with no `ai` block gets `POST .../capture` → 201 and then `POST .../triage` → 503 `ai_unavailable`.
**Files:** internal/api/ai.go, internal/api/ai_test.go, internal/api/api.go, internal/api/errors.go, cmd/doolittle/main.go, cmd/doolittle/main_test.go
**Read first:** internal/triage/triage.go — Service.Triage, inboxTasks; internal/capture/capture.go — New, Service.Capture, Service.Close, runJob; internal/assistant/assistant.go — Run, Disabled, Close, runJob; internal/assistant/errors.go — ErrUnavailable, ErrBusy, ErrClosed
internal/fakellm/fakellm.go — Server.SetHang, Turn, ToolCall; internal/triage/triage_test.go — newMoveFixture, newFixture; cmd/doolittle/main.go — run, newAssistant; internal/server/server.go — shutdown, shutdownTimeout
**Tests:** with `assistant.Disabled()`: capture → 201 and the task is in the inbox; blank text → 400; with an inbox task seeded first, triage → 503 `ai_unavailable`; `assistant.ErrClosed` → 503 `ai_unavailable` (a `writeError` table row). With an assistant on `internal/fakellm` made to hang, triage in flight: cancelling `Deps.Context` makes the handler return within a literal 2 s bound (well under the server's `shutdownTimeout`), writing no body. With an assistant on `internal/fakellm` scripted to propose one move: triage → 200 with the proposal, also listed by `GET .../proposals`; an empty inbox → 204. A triage test whose `Deps` sets no `Context` reaches the Disabled 503 without a panic. With `internal/fakellm` scripted to answer one tool call: capture → 201, then a `"capture"`-kind proposal is listed by `GET .../proposals`. A `cmd/doolittle` test on the running hub with no `ai` block: `POST .../capture` → 201, then `POST .../triage` → 503 `ai_unavailable`.
**Acceptance:**
- `go build ./... && go vet ./internal/api/... ./cmd/...`
- `go test -race -count=1 ./internal/api/... ./cmd/...`
**Commit:** `feat(api): capture and triage over REST`
