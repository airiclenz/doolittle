# Event stream — plan

**Goal:** the hub pushes one Server-Sent Event to every connected client after each committed task or proposal write, at `GET /events`, with replay on reconnect and `resync` when it cannot replay. Writers never wait on a client; shutdown never waits on a stream.
**Date:** 2026-12-11
**Status:** executed 2026-12-11, all 4 items done (closeout 6ac57e8)
**sized for:** ~200k-context host
**base:** fb051a5
**Closes:** event-stream

**Regression check (2026-12-11, fb051a5):**
- 1: guard folded (writer's decision on the overrun contract, plus replay capacity and the replayable-id rule)
- 2: guard folded
- 3: guard folded
- 4: guard folded (writer's decision on the overrun ending, plus header flush, `Run` callers, heartbeat parameter, doc comments); supersedes `internal/server/server.go:7`

**Sources:**
- Issue `event-stream` (`capcom context event-stream`): body, Acceptance and Log are the spec
- Notes `d24-event-stream-sse`, `d23-concurrent-edits`, `d7-tailnet-no-accounts`, `dev-vs-runtime-store`

**Ratified design calls:**
- **Transport:** SSE at `GET /events`; the stream only pushes, writes stay on REST (owner, 2026-12-11, D24).
- **Task payload:** space, id, kind, new etag, changed field names, actor (owner, 2026-12-10, Q13 Log).
- **Task kinds:** `created`, `updated`, `closed`, `reopened`, `logged`, `removed`; a move is `updated` with field `parent`, a dependency edit `updated` with field `deps`; `removed` has no etag (owner, 2026-12-11).
- **Proposal events now:** kinds `created`, `accepted`, `rejected`, `dropped`; stale changes show in the `accepted` outcomes (owner, 2026-12-11).

**Standing requirements:**
- skills: coding-standards
- No code or test writes into this repository's `.capcom/` (Note `dev-vs-runtime-store`): task tests open spaces under `t.TempDir()` as the existing `internal/task` test helpers do.
- Every new or changed test package runs under `-race`.
- JSON keys in event payloads are snake_case.

**Out of scope:**
- REST routes; constructing the proposal store, capture and triage in `cmd/doolittle` (`rest-api`).
- Changes made outside the hub, e.g. a git pull (`data-repo-git` publishes for those).
- Reminder events (`reminder-scheduler`); any client; ids that survive a hub restart.

## 1. Event broker — ✅ DONE (2026-12-11)

**What:**
**Goal:** a new package `internal/events` holds a `Broker` that numbers, buffers and fans out events, replays from a `Last-Event-ID`, and never blocks a publisher.
**Approach (assumed at the header base):** new package, no dependencies inside this repo. One deep module; its interface is:
- `New() *Broker`. Constants `ReplaySize = 1000` (events kept for replay) and `QueueSize = 100` (per-subscriber queue).
- `Event{ID, Type string; Data []byte}`; `Data` is JSON.
- `(*Broker).Publish(eventType string, data any)`: marshals `data` to JSON (a marshal failure logs nothing and publishes `resync`), assigns the next id, appends to the replay ring, offers the event to every subscriber's queue without blocking. A subscriber whose queue is full is marked overrun, its channel closed and it is dropped.
- `(*Broker).Subscribe(lastEventID string) *Subscription`, atomic against `Publish`: `""` → live events only; an id of this broker still in the ring → the events after it, then live; any other id (another run, too old, malformed) → a `resync` event first, then live.
- `Subscription`: `Events() <-chan Event`, `Overrun() bool`, `Close()` (idempotent; unsubscribes).
- Ids are `<run>-<n>`: `<run>` is random per `New` (crypto/rand, hex), `<n>` counts from 1. Ids from another run never match, so a restarted hub answers `resync`.
- A `resync` event (`TypeResync = "resync"`) has `Data` `{}` and carries the id of the newest published event (`<run>-0` before any), so a client that reloads resumes from there.
**Regression guard.** The overrun contract lives in item 1. `Subscription` gains `Resync() Event`, which returns a `resync` event carrying the id of the newest event published so far (`<run>-0` before any); it is the same event shape Subscribe sends first for an unknown id. On overrun the broker marks the subscription overrun and closes its channel exactly once; a later `Close()` (and repeated `Close()`) is safe and never closes the channel twice. Tests add: after overrun, `Resync().ID` equals the newest published id and `Close()` does not panic.
Replay never sends into a full channel under the lock: the channel is sized len(backlog)+`QueueSize` (or the backlog sits in a pending slice the reader drains), so a backlog over `QueueSize` neither deadlocks nor overruns. An id is replayable when it is of this run and oldest-1 <= n <= newest, so `<run>-0` replays from event 1 while event 1 is in the ring; a newer id, or one of another run, gets `resync`.
**Files:** internal/events/events.go, internal/events/events_test.go
**Read first:** .capcom/issues/phase2-hub-service/event-stream.md — Acceptance (writer never waits, resync then disconnect); .capcom/knowledge/design-decisions/d24-event-stream-sse.md — Last-Event-ID replay;
cmd/doolittle/main.go — run (constructs the broker); internal/server/server.go — Run, newMux (the subscriber via item 4)
**Tests:** publish → two subscribers both receive it, ids increasing; subscribe with an id in the ring → exactly the later events; with a foreign-run id, a malformed id and an id older than the ring → `resync` first; a subscriber that never reads → `Overrun()` true and channel closed after `QueueSize`+1 publishes, while `Publish` returns at once (bounded by a test timeout); `Close` twice is safe; after overrun `Resync().ID` equals the newest published id and `Close()` does not panic; replaying 2×`QueueSize` missed events delivers them all, in order, with no overrun; `Subscribe("<run>-0")` with event 1 still in the ring replays from event 1; concurrent `Publish` and `Subscribe` under `-race` lose and duplicate nothing.
**Acceptance:**
- `go build ./... && go vet ./internal/events/...`
- `go test -race -count=1 ./internal/events/...`
**Commit:** `feat(events): add the event broker with replay and resync`

## 2. Task core publishes task events — ✅ DONE (2026-12-11)

NOTES (2026-12-11): re-derived from the regression guard's assumption that a real `Move` changes the task's etag: capcom keeps the parent in the file's path, not its content, so a move to another parent leaves the etag unchanged; `Move` publishes when `MoveResult.Path != MoveResult.OldPath` instead (a move to the current parent skips the rename and keeps the path, so it still publishes nothing). `AddDependency`/`RemoveDependency` compare etags as the guard says.
NOTES (2026-12-11): `Create` now goes through the shared `createAndRead` (made a `Service` method taking space and actor) so all three create writers publish from one place; `issueUpdate` returns the written field names instead of a bool, and `updateOnce` became a `Service` method that publishes right after its one committed write.
NOTES (2026-12-11): the read-back-failure path (publish with empty etag) and the one-event-per-Update-across-conflict-retries path are implemented but have no test: neither can be triggered without a fault-injecting store.

**What:**
**Goal:** a `task.Service` given a publisher sends exactly one `task` event after each committed write and none for a failed, conflicting or no-op write; a `Service` without one behaves as before.
**Approach (assumed at the header base):** extends `internal/task`; new file `events.go`. The seam is a consumer-defined interface `Publisher{ Publish(eventType string, data any) }` (`*events.Broker` satisfies it; `internal/task` does not import `internal/events`).
- `New(spaces Spaces, options ...Option) *Service`; `WithPublisher(p Publisher) Option`. Existing callers compile unchanged. Update the `Service` doc comment, which says it holds no state.
- Payload `Event{Space, ID, Kind, ETag string; Fields []string; Actor EventActor; NewlyReady []string}` with JSON keys `space`, `id`, `kind`, `etag`, `fields`, `actor` (`{kind, name}`), `newly_ready`; empty slices and `etag` omitted.
- Kinds per writer: `Create`, `CreateArea`, `CreateProject` → `created`; `Update` → `updated` with the fields actually written (not the fields the edit names), in `Field*` constant order, no event when nothing changed; `Move` → `updated` `["parent"]`; `AddDependency`/`RemoveDependency` → `updated` `["deps"]`; `Complete`, `Drop`, `RetireArea` → `closed` with `newly_ready`; `Reopen` → `reopened`; `AddLogEntry` → `logged`; `Remove` → `removed`.
- Publish once, after the commit: one event per `Update` call however many conflict retries it took. When the commit succeeded but the read back failed, still publish, with `etag` empty (the client refetches).
**Regression guard.** `Move`, `AddDependency` and `RemoveDependency` publish `updated` only when the etag written differs from the one read before: `Move` compares with `current` from `movableTask`; `editDependency` reads the task before `edit(data)`. Re-adding a held dependency (capcom `AddDep` leaves the file as it is) and moving a task to its current parent (capcom skips renames for an unchanged path) publish nothing.
**Files:** internal/task/events.go, internal/task/events_test.go, internal/task/create.go, internal/task/update.go, internal/task/lifecycle.go, internal/task/concepts.go, internal/task/structure.go, internal/task/task.go
**Read first:** internal/task/update.go — Update, Edit.fields; internal/task/structure.go — editDependency, movableTask; internal/task/lifecycle.go — closeTask;
internal/task/concepts.go — RetireArea (data.Apply's ApplyResult.NowReady); internal/task/task.go — New; internal/task/testutil_test.go — newService (builds New(set) with no options)
**Tests:** with a recording fake publisher, one test per writer checks kind, id, etag equals the returned task's, fields and actor; `Update` changing one of two named fields reports only it; a no-op update, a `ConflictError` and an `ErrInvalid` publish nothing; re-adding a dependency the task already holds and moving a task to its current parent publish nothing; `Complete` with a dependent lists it in `newly_ready`; `task.New(set)` with no option still works.
**Acceptance:**
- `go build ./... && go vet ./internal/task/...`
- `go test -race -count=1 ./internal/task/...`
**Commit:** `feat(task): publish an event after every committed write`

## 3. Proposal store publishes proposal events — ✅ DONE (2026-12-11)

NOTES (2026-12-11): `Event.Kind` and the kind constants (`EventCreated`, `EventAccepted`, `EventRejected`, `EventDropped`) are plain strings, and `EventOutcome.State` reuses the package's `State` type (it marshals as its string); `EventType = "proposal"` names the event type.
NOTES (2026-12-11): `EventActor` is `{kind, name}` with `name` omitted when empty; outcome `fields` are cloned into the event so a caller's edits to the returned proposal cannot reach a published event.
NOTES (2026-12-11): added two tests beyond the plan's list: accept rejected before take (bad change number) publishes nothing, and the JSON shape (snake_case keys, empty ones omitted).

**What:**
**Goal:** a `proposal.Store` given a publisher sends one `proposal` event when a proposal is added, accepted, rejected or dropped by the pending cap; a `Store` without one behaves as before.
**Approach (assumed at the header base):** extends `internal/proposal`; new file `events.go` with its own `Publisher` interface of the same shape as item 2's (consumer-defined, no import of `internal/events` or of item 2's type).
- `NewStore(logger *slog.Logger, options ...StoreOption) *Store`; `WithPublisher(p Publisher) StoreOption`.
- Payload `Event{Space, ID, Kind string; AcceptedBy *EventActor; Outcomes []EventOutcome}`, JSON `space`, `id`, `kind`, `accepted_by`, `outcomes` (`{number, state, task_id, fields}`); empty ones omitted.
- `Add` → `created`; when the cap pushes one out, `dropped` for it before `created`. `Reject` → `rejected` (none on `ErrNotFound`). `Accept` → `accepted` with every change's outcome, published once the proposal has left the store, even when `Accept` returns an error afterwards; none when it was never taken.
- Events leave in the order the store applied them. The task writes inside `Accept` publish their own `task` events through `task.Service`; this item adds nothing there.
**Regression guard.** The order promise covers `created`, `dropped` and `rejected`, which publish under `s.mu`; `accepted` publishes after `applyAll` without holding `s.mu` (holding it across the task writes would block `List`, `Get`, `Add` and `Reject` for a whole accept). A `dropped` event carries the dropped proposal's `SpaceID`, not the new one's.
**Files:** internal/proposal/events.go, internal/proposal/events_test.go, internal/proposal/store.go, internal/proposal/accept.go
**Read first:** internal/proposal/accept.go — Store.Accept, Store.take, acceptance.applyAll, outcomeOf; internal/proposal/store.go — NewStore, Add, Reject;
internal/proposal/accept_test.go — TestAccept_TitleEditedMeanwhile_TitleStalePriorityApplied
**Tests:** add → `created`; add past the cap → `dropped` (oldest id, its own space) then `created`; reject → `rejected`, reject unknown → nothing; accept with one stale and one applied change → one `accepted` with both outcomes and `accepted_by`; `NewStore(logger)` with no option still works.
**Acceptance:**
- `go build ./... && go vet ./internal/proposal/...`
- `go test -race -count=1 ./internal/proposal/...`
**Commit:** `feat(proposal): publish an event when a proposal changes`

## 4. Serve `GET /events` and wire the broker — ✅ DONE (2026-12-11)

Depends on item 1 and item 2.

**What:**
**Goal:** the running hub serves `GET /events` as SSE from one `events.Broker` that its `task.Service` publishes to; idle streams get a heartbeat; shutdown ends open streams at once and `Run` still returns nil.
**Approach (assumed at the header base):**
- `server.Run(ctx, listen []string, log *slog.Logger, deps Deps)`; `Deps{Events *events.Broker}`; a nil `Events` is an error from `Run` before binding. `newMux` registers `GET /events` beside `GET /health`; the handler lives in new `internal/server/events.go`.
- Handler: headers `Content-Type: text/event-stream`, `Cache-Control: no-cache`; subscribes with the `Last-Event-ID` request header; writes each event as `id:`, `event:`, `data:` lines and a blank line, flushing through `http.NewResponseController` (the request-logging wrapper is not an `http.Flusher` itself); a comment line `: ping` every 25 s when idle (`heartbeatInterval`, settable by in-package tests). On overrun it writes `resync` and returns.
- The handler returns on client disconnect and when shutdown starts: `Run` cancels a context the handlers watch via `httpServer.RegisterOnShutdown`, so `Shutdown` does not wait `shutdownTimeout` for streams.
- `cmd/doolittle`: one `events.New()`; `task.New(spaces, task.WithPublisher(broker))` held in a variable and given to `newAssistant`; `server.Run(..., server.Deps{Events: broker})`.
**Regression guard.** On a closed event channel the handler checks `Overrun()`; when true it writes `sub.Resync()` in SSE framing, flushes, and returns; when false (Close or shutdown) it returns without writing. A test covers an overrun stream ending with a `resync` event whose id is the newest published id.
The handler subscribes, then sets the headers, calls `WriteHeader(200)` and flushes at once; tests publish only after `http.Get` has returned. Every `Run` call in `server_test.go` (`TestRunAllOrNone`, `TestRunNoAddresses`, `TestRunShutdown`, `startRun`; find them with `grep -n 'Run(' internal/server/server_test.go`) passes `Deps{Events: events.New()}`.
The heartbeat interval is an unexported parameter of `newMux` or the handler (`Run` passes the 25 s constant), not a package variable: every server test calls `t.Parallel()`. Update `server.go`'s package doc (it serves only the health endpoint; line 7 "GET /health is the one unauthenticated endpoint by design" is superseded by the issue's "Same access rules as the other routes (D7)") and `Run`'s doc (ten-second wait for in-flight requests; streams end at once).
**Files:** internal/server/server.go, internal/server/events.go, internal/server/events_test.go, internal/server/server_test.go, cmd/doolittle/main.go, cmd/doolittle/main_test.go
**Read first:** internal/server/server.go — Run, shutdown, newMux, statusRecorder.Unwrap; internal/server/server_test.go — startRun;
cmd/doolittle/main.go — run, newAssistant; cmd/doolittle/main_test.go — startHub
**Tests:** server: a stream receives a published event in SSE framing; the 200 and `text/event-stream` header arrive before any event; `Last-Event-ID` replays; a foreign id gets `resync`; an overrun stream ends with a `resync` event whose id is the newest published id; a heartbeat arrives with a short interval passed to the handler; cancelling `Run` with a stream open returns nil within 2 s; nil `Events` refused; every `Run` call in `server_test.go` passes a broker. cmd: with a hub running, `GET /events` answers 200 `text/event-stream`, and the hub exits `exitOK` when its context is cancelled with the stream open.
**Acceptance:**
- `go build ./... && go vet ./internal/server/... ./cmd/...`
- `go test -race -count=1 ./internal/server/... ./cmd/doolittle/...`
**Commit:** `feat(server): stream hub events over SSE at /events`
