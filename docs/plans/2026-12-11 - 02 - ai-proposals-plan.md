# AI proposals, personal concepts, capture and triage — plan

**Goal:** the AI's writes become proposals: structured changes that wait in the hub until the user accepts them, in whole or in part, and that never land over a newer user edit. Areas and projects get their operations. Natural-language capture and inbox triage use proposals as their only output.
**Date:** 2026-12-11
**Status:** unexecuted
**sized for:** ~200k-context host
**base:** ab97422

**Sources:**
- Issues `ai-proposal-format`, `map-personal-concepts`, `ai-natural-capture`, `ai-inbox-triage` (`capcom context <id>`)
- Notes `d9-ai-proposes`, `d20-personal-concepts-mapping`, `d21-assistant-model-latency`, `d23-concurrent-edits`, `d14-personal-data-repo`, `dev-vs-runtime-store`
- capcom v0.19.0 `store/batch.go` (`Apply`: no move op), `store/types.go` (`NewIssue.IsStanding`, `IssueUpdate.IsStanding`)

**Ratified design calls** (owner, 2026-12-11):
- **Storage:** pending proposals live in hub memory, capped; a restart loses them.
- **AI side:** the write tools record a change into the job's proposal instead of writing; a proposed new task gets the ref `@new-<n>` that later changes of the same proposal may name.
- **Accept:** the user accepts all changes or a subset; each runs in order through the `task.Service` operation; a field changed since the AI read it marks that change stale (D23). One Accept is one operation.
- **Author:** accepted changes are written as the AI actor; the proposal records the accepting actor.
- **Raw capture:** title is the first non-blank line, cut at a word boundary to 80 characters; when the text holds more than that title, the whole text also becomes the notes.
- **Triage:** on demand per space; one job reads every open inbox task and yields one proposal.
- **Concepts:** `CreateArea`, `RetireArea`, `CreateProject` and a projects read with the AI tool `list_projects`; someday stays a plain status update.
- **Surface:** Go API only; HTTP routes and hub wiring belong to `rest-api`.

**Standing requirements:**
- skills: coding-standards
- No code or test writes into this repository's `.capcom/` (Note `dev-vs-runtime-store`): tests open spaces under `t.TempDir()` with `space.OpenAll` and skip with `t.Skip` when `exec.LookPath("git")` fails.
- Tests reach no model server: they use `internal/fakellm` on loopback. Only `internal/assistant` and `internal/tasktools` import apogee.
- The product name appears only in `cmd/doolittle` and `config.configDirName` (Note `product-name`), prompts included.

**Out of scope:**
- HTTP routes, the event stream, constructing these services in `cmd/doolittle` (`rest-api`, `event-stream`).
- Redoing a stale change with the AI; persisting proposals; git commits per Accept (`data-repo-git`).
- `ai-daily-plan` (no scheduler exists at the base) and its `plan` job kind's tool set.

**Regression check (2026-12-11, ab97422):**
- 1: guard folded (shared `isArea` predicate; `CreateProject` builds its own `store.NewIssue`)
- 2: guard folded (`isArea` reused; lists never nil; `ReadTools` test and doc comment)
- 3: recast (refs are `@new-<n>`; `Create.Parent` checked)
- 4: guard folded (read-only recording tool; test-only apogee import)
- 5: guard folded (two update changes in the stale test; `Create.Parent` refs resolved)
- 6: guard folded (write tools read-only, binding; supersedes Note `d9-ai-proposes` and `.capcom/knowledge/product/building-blocks.md` on the Approver)
- 7: guard folded (notes holding a `## Log` line are fenced)
- 3: guard folded (positive `WithDraft` → `DraftFrom` test)
- 5: guard folded (Read first names the exported `Edit.StaleFields`)
- 6: guard folded (Read first names the exported `Edit.StaleFields` / `Edit.Validate`; item 6 amends Note `d9-ai-proposes` and the Approver line of `building-blocks.md`)

## 1. Areas and projects as task operations — ✅ DONE (2026-12-11)
NOTES (2026-12-11): `RetireArea` records "Dropped" for a blank reason, as `Drop` does (the plan left blank reasons unspecified; capcom's CloseOp refuses a blank one). `isArea` takes a task `Summary`, so item 2 can apply it to read results. Status `someday` already sits in the waiting category, so `Ready` excluded it without a code change; the item adds only the test.
NOTES (2026-12-11): internal/task now holds 19 files with no doc.go package map (pre-existing; not added here).

**What:**
**Goal:** `task.Service` creates areas (standing Issues at the top of the tree), retires them, and creates projects (Issues carrying the reserved label `project`) as Note D20 defines them; a task set to status `someday` drops out of `Ready`.
**Approach (assumed at the header base):** extends `internal/task` in a new file `concepts.go`; no new package. Add `const ProjectLabel = "project"`.
- `CreateArea(ctx, spaceID, actor, title string) (Task, error)`: top level (`store.NewIssue{Parent: ""}`), `IsStanding: true`, id generated as `Create` does (reuse `createWithFreeID`). Blank title → `ErrInvalid`.
- `CreateProject(ctx, spaceID, actor, spec NewTask) (Task, error)`: as `Create` with `ProjectLabel` added once to `spec.Labels`; `spec.Parent` "" means the top level (not the inbox); a parent must be an area (standing, not `space.InboxID`) else `ErrInvalid` naming it.
- `RetireArea(ctx, spaceID, actor, id, reason string) (Task, error)`: `id` must name an area (standing, top level, not the inbox) else `ErrRefused`; an open task below it → `ErrRefused` naming them, nothing written; else one `store.Apply` batch: `UpdateOp{IsStanding: false}` then `CloseOp` with the first status of the dropped category (`firstStatusOf`) and `reason`.
- Each validates `actor` first, as the existing operations do; errors map through `mapStoreError`.
**Regression guard.** Item 1 adds one unexported predicate `isArea` in internal/task (standing, top level, not space.InboxID) used by CreateProject and RetireArea. `CreateProject` builds its `store.NewIssue` itself (trimmed title, `validateNotes`, `spec.ext()`, `createWithFreeID` with `Parent: ""` at the top level), since `Create` maps a `""` parent to the inbox.
**Files:** internal/task/concepts.go, internal/task/concepts_test.go
**Read first:** internal/task/create.go — Create, createWithFreeID, NewTask.ext; internal/task/lifecycle.go — closeTask, firstStatusOf; internal/task/errors.go — mapStoreError, sentinelOf; internal/task/structure.go — movableTask, findNode; internal/task/update.go — Update, Change, checkOpenStatus; internal/task/testutil_test.go — newService, createIssue;
capcom@v0.19.0 store/batch.go — Apply, UpdateOp, CloseOp; internal/space/space.go — InboxID, spaceStatuses
**Tests:** create area → standing, top level; create project top level and under an area; project under the inbox or a plain task refused; an area moved below another task refused as a project parent and by `RetireArea`; retire empty area → dropped, not standing; retire with an open task below refused and the area unchanged; retire the inbox refused; update status to `someday` → task absent from `Ready`.
**Acceptance:**
- `go build ./... && go test ./internal/task/...`
- `go vet ./internal/task/...`
**Commit:** `feat(task): add area and project operations`

## 2. Projects read and the `list_projects` AI tool — ✅ DONE (2026-12-11)
NOTES (2026-12-11): the Goal says each area comes "with the open projects directly below it" while the Approach and Tests say a project nested at any depth counts under its area; implemented the Approach (any depth, tree order, a project under a project listed too). A project below a non-area top-level task (the inbox, a plain task, a buried area) is unfiled.
NOTES (2026-12-11): `task.ProjectMap` leaves empty lists nil (documented); the tool's result shapes (`areaProjectsResult`, `projectMapResult`, `projectMapFrom`) live in read.go beside the tool rather than result.go, which the item's Files line does not name; they make every list non-nil so it marshals as `[]`.
NOTES (2026-12-11): the task tests reuse the existing `summaryIDs` helper in task_test.go; a `list_projects` unknown-key case was added to `TestReadTools_BadArguments_ErrorResult`, and a buried area's projects are tested as unfiled.

Depends on item 1.

**What:**
**Goal:** `task.Service.Projects` answers the open areas of a space, each with the open projects directly below it, plus the open projects in no area; the read-only AI tool `list_projects` answers the same as JSON and is in the catalogue.
**Approach (assumed at the header base):** in `internal/task`, new file `projects.go`: `type AreaProjects struct{ Area Summary; Projects []Summary }`, `type ProjectMap struct{ Areas []AreaProjects; Unfiled []Summary }`, `Projects(ctx, spaceID) (ProjectMap, error)` built from one `Tree` read (open only, tree order). An area is a standing top-level task other than the inbox; a project is any open task carrying `ProjectLabel`; a project nested under an area at any depth counts under that area. In `internal/tasktools/read.go` add `listProjects` (`readTool`, no arguments, `additionalProperties: false`), answering `{"areas":[{"area":summary,"projects":[summary]}],"unfiled":[summary]}` via `summaryFrom`; add `listProjectsName` to `catalogue` after `searchTasksName` and to `ReadTools`.
**Regression guard.** Projects classifies areas with item 1's `isArea` predicate, never a second definition. Build `projects` and `unfiled` with `summariesFrom` and make `areas` non-nil, so every list marshals as `[]` (the package rule in `result.go`). Update the `ReadTools` doc comment to list `list_projects`.
**Files:** internal/task/projects.go, internal/task/projects_test.go, internal/tasktools/read.go, internal/tasktools/read_test.go, internal/tasktools/catalogue.go, internal/tasktools/catalogue_test.go
**Read first:** internal/task/read.go — Tree; internal/task/task.go — Summary, Node, nodesFrom; internal/tasktools/read.go — ReadTools, readTool, readyTasks, decodeArgs;
internal/tasktools/result.go — summaryFrom, summariesFrom, jsonResult; internal/tasktools/catalogue.go — catalogue, kindTools, Source;
internal/tasktools/catalogue_test.go — wantCatalogue; internal/tasktools/read_test.go — TestReadTools_Every_ReadOnlyWithObjectSchema, toolNamed, newSpace, createTask
**Closes:** `map-personal-concepts`
**Tests:** `Projects` with two areas, a nested project, an unfiled project, a closed project (left out) and a retired area (left out); tool answer decoded from JSON; an area with no project and an empty unfiled list answer `[]`, not `null`; catalogue order test updated; `want` in `TestReadTools_Every_ReadOnlyWithObjectSchema` updated.
**Acceptance:**
- `go build ./... && go test ./internal/task/... ./internal/tasktools/...`
- `go vet ./internal/task/... ./internal/tasktools/...`
**Commit:** `feat(tasktools): list areas and projects for the AI`

## 3. Proposal format and the job's draft — ✅ DONE (2026-12-11)
NOTES (2026-12-11): Draft also checks refs in Move's seenParent (beyond the listed Task, Parent, Dep and Create.Parent), so a move seen under an unissued `@new-<n>` is refused like the rest.
NOTES (2026-12-11): added `Draft.SpaceID()` so the space NewDraft stores is reachable (item 4 builds the Proposal from the draft); refs are accepted only in the exact form Create returns (`@new-01`, `@new-0` refused).
NOTES (2026-12-11): a Change records a copy of the given NewTask/Edit; `Changes()` copies the slice only, so Create/Edit pointers are shared with the draft and documented as not to be modified.

**What:** Recast at the regression check (2026-12-11).
**Goal:** package `internal/proposal` defines a proposal (an ordered list of changes, each one `task.Service` write with the values the AI saw) and a `Draft` an AI job records changes into, safe for concurrent use and reachable from the job's context.
**Approach (assumed at the header base):** new package `internal/proposal` (imports `task`, never apogee). `proposal.go`: `Proposal{ID string; SpaceID string; Kind string; Created time.Time; Summary string; Changes []Change; AcceptedBy *task.Actor}`; `Change{Number int; Op Op; Task string; Create *task.NewTask; Edit *task.Edit; Parent, SeenParent, Dep, SeenStatus, Reason, Text string; Outcome Outcome}`; `Op` constants `create update move add_dependency remove_dependency complete drop reopen log`; `Outcome{State State; TaskID string; Fields []string; Current *task.Task; Error string}` with `State` `pending applied stale failed skipped declined`. `draft.go`: `NewDraft(spaceID)`, methods `Create(spec) (ref string, err)` returning `@new-1`, `@new-2`… in call order, `Update(id, edit)`, `Move(id, seenParent, parent)`, `AddDependency(id, dep)`, `RemoveDependency(id, dep)`, `Complete(id, seenStatus)`, `Drop(id, seenStatus, reason)`, `Reopen(id, seenStatus, reason)`, `Log(id, text)`, each returning the change's number; a `@new-<n>` not yet issued in `Task`, `Parent` or `Dep` → `task.ErrInvalid`; `Changes()` returns a copy. `WithDraft(ctx, *Draft) context.Context` and `DraftFrom(ctx) (*Draft, bool)`. In `internal/task/update.go` export `Edit.Validate` (was `validate`) and `Edit.StaleFields` (was `staleFields`) and update their callers; `Draft.Update` calls `Validate`.
**Regression guard.** A proposed new task's ref is `@new-<n>` (e.g. `@new-1`), a form no task id can hold since generated ids keep only a-z, 0-9 and hyphens; only a string starting with `@` is treated as a ref, every other string is a real task id; this replaces `new-<n>` everywhere in the plan (header ratified call, items 3, 5, 6) and keeps the owner's ratified intent (a temporary id later changes may name). `Draft` checks refs in a create's `Create.Parent` as well as in `Task`, `Parent` and `Dep`, and item 5 resolves them there. A positive context test is binding: `WithDraft(ctx, d)` then `DraftFrom` returns the same `*Draft` and true.
**Files:** internal/proposal/proposal.go, internal/proposal/draft.go, internal/proposal/draft_test.go, internal/task/update.go
**Read first:** internal/task/update.go — Edit, Edit.validate, Edit.staleFields, Service.Update, updateOnce, conflictOnEveryAttempt; internal/task/create.go — NewTask, Service.Create; internal/task/errors.go — ErrInvalid, ConflictError;
internal/task/task.go — Summary, Task, validateNotes; internal/task/structure.go — Service.Move, AddDependency, RemoveDependency; internal/task/lifecycle.go — Complete, Drop, Reopen, AddLogEntry;
capcom store/read.go — ValidID (tree.ValidateID refuses '@')
**Tests:** refs numbered in order; a change naming an unissued ref refused; a create under issued `@new-1` recorded, under unissued `@new-2` refused; a string not starting with `@` (e.g. `new-2`) taken as a real task id, never as a ref; invalid edit refused; concurrent records under `-race` keep every change once; `DraftFrom` on a bare context → false; `WithDraft(ctx, d)` then `DraftFrom` → the same `*Draft` and true.
**Acceptance:**
- `go build ./... && go test -race ./internal/proposal/... ./internal/task/...`
- `go vet ./internal/proposal/... ./internal/task/...`
**Commit:** `feat(proposal): define proposals and the job draft`

## 4. Proposal store and the job runner — ✅ DONE (2026-12-11)
NOTES (2026-12-11): `Runner.Propose` returns a failing job's error wrapped as `run <kind> job: %w` rather than bare, so `assistant.ErrUnavailable`/`ErrBusy`/`context.Canceled` still match with `errors.Is`; `NewStore(nil)` discards the drop log like `assistant.New`.
NOTES (2026-12-11): returned proposals copy the Changes slice, each Outcome.Fields and AcceptedBy; Create, Edit and Outcome.Current pointers stay shared with the store (documented on `Store`), matching `Draft.Changes`.

Depends on item 3.

**What:**
**Goal:** `proposal.Store` keeps up to 100 pending proposals in memory (adding one more drops the oldest), lists them per space, and removes one on `Reject`; `proposal.Runner.Propose` runs one assistant job with a fresh draft and stores the proposal when the job recorded at least one change.
**Approach (assumed at the header base):** `store.go`: `NewStore(logger *slog.Logger)`; `Add(Proposal) Proposal` assigns `ID` `p<n>` from a counter and `Created`, every change `Outcome.State` `pending`; `List(spaceID) []Proposal` oldest first; `Get(id) (Proposal, error)`; `Reject(id) error`; unknown id → `ErrNotFound` (package sentinel). A dropped proposal is logged at Warn with its id. Mutex-guarded; returned values are copies. `runner.go`: `Runner{Assistant *assistant.Assistant; Store *Store}`; `Propose(ctx, job assistant.Job) (Proposal, bool, error)`: draft := `NewDraft(job.SpaceID)`, run `Assistant.Run(WithDraft(ctx, draft), job)`; on error return it and store nothing; on zero changes return `false`; else `Store.Add` with `Kind` from `job.Kind` and `Summary` from `Result.Text`.
**Regression guard.** The runner test's recording tool returns `ReadOnly() == true`: with no `Config.Approver` the default `refuseWrites` denies any other tool (`TestAssistant_DefaultApproverDeniesAWrite`). `runner_test.go` imports apogee for its test tool; non-test code of `internal/proposal` never does.
**Files:** internal/proposal/store.go, internal/proposal/store_test.go, internal/proposal/runner.go, internal/proposal/runner_test.go
**Read first:** internal/assistant/assistant.go — Assistant.Run, Config, ToolSource, refuseWrites, Disabled; internal/assistant/session.go — Job, Result, Kind, runSession;
internal/assistant/assistant_test.go — newTestAssistant, writeTool, TestAssistant_DefaultApproverDeniesAWrite; internal/fakellm/fakellm.go — New, Turn, ToolCall, Server.URL;
internal/tasktools/catalogue_test.go — TestSource_AssistantJob_OffersTheCatalogueAndRefusesWrites
**Tests:** add/list/get/reject; cap drops the oldest and logs; a failing job stores nothing; a job recording no change returns false; with fakellm, a job whose tool source records one change yields a stored proposal whose summary is the final text (test registers a minimal read-only recording tool via `assistant.Config.Tools`).
**Acceptance:**
- `go build ./... && go test -race ./internal/proposal/...`
- `go vet ./internal/proposal/...`
**Commit:** `feat(proposal): keep pending proposals and run proposing jobs`

## 5. Accepting a proposal — ✅ DONE (2026-12-11)
NOTES (2026-12-11): every task id of a change is resolved from refs (`Task`, `Parent`, `SeenParent`, `Dep`, `Create.Parent`); a move or close checks the seen value against the task `Get` returns and writes by that task's full id. An unknown op, or a create/update change missing its `Create`/`Edit`, is `failed` rather than a panic. The stale-parent field name is the package constant `fieldParent` ("parent"), since `task` declares no parent field constant; the status one is `task.FieldStatus`.
NOTES (2026-12-11): the accepting actor and an empty selection are checked before the store is touched; a selected number naming no change is checked under the mutex before the proposal is removed. Tests add a close-stale case (drop after the user completed the task) and an every-op applied case beyond the plan's list.

Depends on item 4.

**What:**
**Goal:** `Store.Accept(ctx, service, id, accepting task.Actor, selected []int)` applies the selected changes in order through `task.Service` as the AI actor, never over a field changed since the AI read it, removes the proposal from the store and returns it with one outcome per change and `AcceptedBy` set.
**Approach (assumed at the header base):** `accept.go`. Take the proposal out of the store under the mutex before applying, so a second Accept or a Reject gets `ErrNotFound`. Empty `selected` or a number not in the proposal → `task.ErrInvalid`, proposal kept. Unselected → `declined`. Resolve `@new-<n>` refs to the ids their applied creates returned; a change naming a ref whose create did not apply → `skipped`. Per op: `create` → `Create`; `update` → `Update` with the stored `Edit`, a `*task.ConflictError` → `stale` with its `Fields` and `Current`; `move`/`complete`/`drop`/`reopen` → `Get` first, a parent or status other than `SeenParent`/`SeenStatus` → `stale` with field `parent`/`status` and the current task, else the operation; deps and log → their operation. Any other error → `failed` with its text; later changes still run. Actor `task.Actor{Kind: task.ActorAI}`; `accepting` is validated and stored.
**Regression guard.** The stale-title test records two update changes on the same task (title; priority) and expects the first `stale` with the current title and the second `applied`: `Update` refuses one `Edit` holding both whole on a `ConflictError`. Refs in a create's `Create.Parent` are resolved too (item 3's guard).
**Files:** internal/proposal/accept.go, internal/proposal/accept_test.go
**Read first:** internal/task/update.go — Service.Update, updateOnce, Edit.StaleFields; internal/task/structure.go — Service.Move, movableTask, AddDependency, RemoveDependency; internal/task/lifecycle.go — Complete, Drop, Reopen, AddLogEntry;
internal/task/read.go — Service.Get; internal/task/errors.go — ConflictError, ErrNotFound; internal/task/testutil_test.go — newService; internal/tasktools/write_test.go — issueBody, TestAddLogEntry_Text_LoggedByAI
**Tests:** against a real space: all applied; subset → others declined; title and priority recorded as two update changes on the same task, user edit to the title after the proposal → the title change stale with current title, the priority change applied; moved meanwhile → move stale; a create under `@new-1` lands under the id its create returned; failed create → dependent change skipped; double Accept → `ErrNotFound`; Log entry authored by the AI actor.
**Acceptance:**
- `go build ./... && go test -race ./internal/proposal/...`
- `go vet ./internal/proposal/...`
**Commit:** `feat(proposal): accept proposals change by change`

## 6. AI write tools record proposals — ✅ DONE (2026-12-11)
NOTES (2026-12-11): complete_task, drop_task and reopen_task refuse a `@new-<k>` ref with an error result matching task.ErrInvalid ("is a task this proposal creates"), even though the draft accepts refs there. A proposed task has no status the AI read, and the store's default todo status is not reachable through task.Service, so any seen status recorded for it would go stale on every accept. Every other id/parent/dep argument accepts refs.
NOTES (2026-12-11): create_task checks its title and notes with `task.Edit{Title, Notes}.Validate()`, so a blank title or notes holding a `## Log` line is refused when the AI proposes the create, not when the user accepts it. It answers `{"proposed": n, "ref": "@new-k"}`; n is the Number of the create in the draft, found from the ref. Every other write tool answers `{"proposed": n}`. Write tools share one `proposer` (service, space, draft) with `taskID` / `parentAsSeen` / `statusAsSeen` helpers. The ref format `@`/`@new-<n>` is spelled locally because the proposal package keeps it unexported.
NOTES (2026-12-11): tests: `TestWriteTools_Every_NotReadOnlyWithObjectSchema` is renamed `..._ReadOnlyWithObjectSchema`. The store-asserting per-tool tests are replaced by one table test, `TestWriteTools_EachTool_RecordsItsChangeAndWritesNothing`: it checks the exact recorded Change and that every task's etag is unchanged, and it resolves id prefixes to full ids. The BadArguments table gains rows for a blank title, an unissued ref and a ref passed to complete_task, and now also asserts that nothing was recorded. The stale test now also asserts the draft stays empty. `TestSource_EveryKind_GetsTheWholeCatalogue` and `TestSource_AssistantJob_OffersTheCatalogueAndRefusesWrites` are replaced by `TestSource_KindWithDraft_GetsItsTools`, `TestSource_NoDraft_GetsReadToolsOnly` and the fakellm end-to-end `TestSource_ProposingJob_UpdateBecomesAProposalTheUserAccepts`. That test runs a triage job through Runner, checks the menu and that the task is unchanged, then accepts and checks the title. The now-unused helpers `isDenied`, `countTasks` and `issueBody` are deleted.
NOTES (2026-12-11): `runProbeJob`'s doc comment now says the job runs with a draft. internal/tasktools/write.go is now ~600 lines (it was 557), above the ~400-line guideline.

Depends on items 2 and 5.

**What:**
**Goal:** every AI write tool records its change into the job's draft and writes nothing to the store; a job without a draft gets the read tools only; the capture and triage kinds get their narrowed tool sets.
**Approach (assumed at the header base):** in `internal/tasktools`, `Source` reads `proposal.DraftFrom(ctx)`; with no draft it registers `ReadTools` only, else `WriteTools(service, spaceID, draft)`. Each write tool's `ReadOnly` returns true (it no longer writes, so no approval is asked) and its `apply` validates as today, then records: `create_task` → `draft.Create`, answers `{"proposed": <n>, "ref": "@new-<k>"}`; `update_task` → `service.Get`, `Edit.StaleFields` non-empty → error result naming the fields (reread and retry), else `draft.Update`; `move_task`, `complete_task`, `drop_task`, `reopen_task` read the task and record its current parent or status as seen; ids accept `@new-<k>` refs where the draft does. Descriptions say the change is proposed and applies only once the user accepts it. `kindTools`: capture → `get_task list_projects search_tasks create_task update_task move_task`; triage → `get_task task_tree list_projects search_tasks update_task move_task`; plan keeps the catalogue. Update the `refuseWrites` doc comment in `internal/assistant/assistant.go`: no tool asks for approval now; it stays as the safety default.
**Regression guard.** Flipping each write tool's ReadOnly to true is binding (the hub sets no Approver, so refuseWrites would deny every recorded write otherwise); the item updates the tests that pin the write tools as non-read-only (internal/tasktools/write_test.go and internal/tasktools/catalogue_test.go) to assert read-only instead. This supersedes Note `d9-ai-proposes` ("corresponds to apogee's Ask-Before mode") and `.capcom/knowledge/product/building-blocks.md` ("the Approver is where a proposal reaches the user"). `writeTool.Execute` checks `ctx.Err()` first. An id starting with `@` is a ref, detected before any `Get`: no stale check, its seen parent taken from the draft's create (its `Parent`, or `space.InboxID` when ""). Every other id the call names (task, parent, dep) is read with `service.Get` before recording, its error returned as the error result, and the resolved `current.ID` recorded, not the model's prefix. Non-empty `StaleFields` → `&task.ConflictError{Fields: stale, Current: current}` as the error result (its "changed since it was read" wording kept). Kind lists follow catalogue order: capture → `get_task search_tasks list_projects create_task update_task move_task`; triage → `get_task task_tree search_tasks list_projects update_task move_task`. `runProbeJob` wraps its ctx with `proposal.WithDraft(ctx, proposal.NewDraft(probeSpaceID))`. Item 6 also owns the doc amendment its guard names: update Note `d9-ai-proposes` (`.capcom/knowledge/design-decisions/d9-ai-proposes.md`, via `capcom know` update or a hand edit followed by `capcom check`) so it says the AI's write tools record changes into a proposal the user accepts in the hub, with no apogee approval step, and update the Approver line of `.capcom/knowledge/product/building-blocks.md` to match (Note edits are development knowledge, not personal task data, so the dev-vs-runtime-store rule permits them).
**Files:** internal/tasktools/write.go, internal/tasktools/write_test.go, internal/tasktools/catalogue.go, internal/tasktools/catalogue_test.go, internal/assistant/assistant.go, internal/assistant/latency_probe_test.go, .capcom/knowledge/design-decisions/d9-ai-proposes.md, .capcom/knowledge/product/building-blocks.md
**Read first:** internal/tasktools/catalogue.go — Source, kindTools, catalogue; internal/tasktools/write.go — WriteTools, writeTool.Execute, writeTool.ReadOnly, updateTaskTool, moveTaskTool; internal/task/update.go — Edit.StaleFields, Edit.Validate, Service.Update; internal/task/errors.go — ConflictError;
internal/tasktools/write_test.go — writeToolNamed, TestWriteTools_BadArguments_ErrorResult, TestWriteTools_CancelledContext_ReturnsError; internal/tasktools/catalogue_test.go — TestSource_AssistantJob_OffersTheCatalogueAndRefusesWrites, chatRequest, countTasks;
internal/assistant/assistant.go — refuseWrites, Assistant.next; internal/assistant/latency_probe_test.go — runProbeJob
**Closes:** `ai-proposal-format`
**Tests:** each tool records the expected change and the store is unchanged (task etag equal before and after), replacing each store-asserting write test; stale `seen` → error result, nothing recorded; no draft → write tools absent from the registry (replaces `TestSource_AssistantJob_OffersTheCatalogueAndRefusesWrites`); per-kind menus (replaces `TestSource_EveryKind_GetsTheWholeCatalogue`); `TestWriteTools_Every_NotReadOnlyWithObjectSchema` asserts read-only; kept as they are: the `unknown task` row of `TestWriteTools_BadArguments_ErrorResult`, `TestWriteTools_CancelledContext_ReturnsError`, `TestUpdateTask_StaleSeenValue_ErrorResultAndNothingWritten`; a move of `@new-1` records the parent of its draft create as seen; fakellm end-to-end: a job's `update_task` call becomes a stored proposal via `Runner`, accepting it changes the task.
**Acceptance:**
- `go build ./... && go test -race ./internal/tasktools/... ./internal/assistant/...`
- `go vet ./internal/tasktools/... ./internal/assistant/...`
**Commit:** `feat(tasktools): turn AI writes into proposed changes`

## 7. Natural-language capture — ✅ DONE (2026-12-11)
NOTES (2026-12-11): the capture prompt also carries today's date ("Monday, 2006-01-02", local time), so the AI can turn "tomorrow" or "Friday" into the due and start dates the item asks it to propose; the plan named only the task id and the raw text.
NOTES (2026-12-11): the `## Log` guard retries Create with the notes fenced on any task.ErrInvalid while notes are set; a refusal for another reason (such as an invalid actor) fails the retry the same way and is returned. The fence is a backtick run one longer than the longest run any text line starts with (at least three).
NOTES (2026-12-11): a word boundary at the limit counts: when rune 81 is a space, the title keeps all 80 runes. Tests add `TestCapture_BlankText_ErrInvalid` and `TestCapture_AfterClose_SavesTheTaskAndStartsNoJob` beyond the listed ones; the scripted-update test names the task by its generated id `buy-milk` and fails fast when generation differs.

Depends on item 6.

**What:**
**Goal:** `capture.Service.Capture(ctx, spaceID, actor, text)` saves the text as a task in the inbox and returns it without waiting for the AI; a capture job then runs in the background and leaves a proposal (title, notes, priority, dates, project, extra tasks) for that task.
**Approach (assumed at the header base):** new package `internal/capture`: `New(tasks *task.Service, runner *proposal.Runner, logger *slog.Logger) *Service`, `Capture`, `Close()`. Blank text → `task.ErrInvalid`. Title per the ratified raw-capture rule (first non-blank line trimmed; over 80 runes → cut at the last space at or before rune 80, hard cut when none); `Notes` = the whole trimmed text when it differs from the title. Created with `task.Service.Create` (parent "" = inbox) as `actor`. The job (`assistant.KindCapture`, the space, input from the embedded template `capture_prompt.md` holding the task id and the raw text) runs on a goroutine under the service's own context, not the caller's; its error (`ErrUnavailable`, `ErrBusy`, …) is logged at Warn with the task id, never returned. `Close` cancels running captures and waits for them; `Capture` after `Close` still saves the task and starts no job. The template tells the AI to read the task, propose its title, notes, priority, due and start, a move into a project only when one in `list_projects` clearly fits, and one `create_task` per further task the text names.
**Regression guard.** When `Create` refuses the notes with `task.ErrInvalid` (a `## Log` line outside a fenced code block), `Capture` stores the notes wrapped in a fence the text does not contain, so the captured text is still saved.
**Files:** internal/capture/capture.go, internal/capture/capture_prompt.md, internal/capture/capture_test.go
**Read first:** internal/task/create.go — Service.Create, NewTask; internal/task/task.go — validateNotes, splitLog; internal/assistant/assistant.go — Disabled, Assistant.Run, Assistant.Close;
internal/fakellm/fakellm.go — New, Server.SetHang, Server.Requests; internal/assistant/degrade_test.go — newDegradeService, startHangingJob; internal/space/space.go — InboxID
**Closes:** `ai-natural-capture`
**Tests:** title rule table (short, multi-line, long with and without spaces); text holding a `## Log` line outside a fence → task saved with the notes fenced; `Capture` returns the inbox task while fakellm `SetHang(true)` holds the job; scripted `update_task` turn → one stored proposal for the task; disabled assistant → task saved, no proposal, Warn logged; `Close` returns with a hung job.
**Acceptance:**
- `go build ./... && go test -race ./internal/capture/...`
- `go vet ./internal/capture/...`
**Commit:** `feat(capture): save captured text at once and propose its parse`

## 8. Inbox triage — ✅ DONE (2026-12-11)
NOTES (2026-12-11): "every open task in the inbox" is read as the open tasks directly under the inbox node (`Tree(ctx, spaceID, false)`, top-level node `space.InboxID`); subtasks of an inbox task are not listed separately, since moving their parent moves them. A tree without an inbox node counts as an empty inbox. The tree-read error is wrapped ("read the inbox of space <id>: %w"); the runner's error is returned unwrapped.
NOTES (2026-12-11): the move and accept outcomes are two tests (`TestTriage_ScriptedMove_ProposesOneMoveFromTheInbox`, `TestTriage_ScriptedMoveAccepted_TaskLeavesTheInbox`) sharing a fixture; the script names the generated ids `renew-the-passport` and `travel` and fails fast when generation differs. The prompt carries no date, unlike capture's, as the plan lists only ids and titles.

Depends on item 6.

**What:**
**Goal:** `triage.Service.Triage(ctx, spaceID)` runs one triage job over every open task in the inbox and returns its proposal; an empty inbox runs no job.
**Approach (assumed at the header base):** new package `internal/triage`: `New(tasks *task.Service, runner *proposal.Runner) *Service`; `Triage(ctx, spaceID) (proposal.Proposal, bool, error)`. Read the inbox's open children from `task.Service.Tree`; none → `(zero, false, nil)`. Else `runner.Propose(ctx, assistant.Job{Kind: assistant.KindTriage, SpaceID, Input})`, input from the embedded template `triage_prompt.md` listing each inbox task's id and title. The template tells the AI to read each task, propose a move into the fitting project or area from `list_projects`, and its priority, due and start when the task states them; to leave a task it cannot place untouched; never to create tasks. Errors from the runner are returned as they are.
**Files:** internal/triage/triage.go, internal/triage/triage_prompt.md, internal/triage/triage_test.go
**Read first:** internal/task/read.go — Service.Tree, Service.Get; internal/space/space.go — InboxID; internal/task/structure.go — Service.Move, movableTask; internal/assistant/session.go — Job, KindTriage;
internal/fakellm/fakellm.go — New, Server.Requests; internal/tasktools/catalogue_test.go — chatRequest
**Closes:** `ai-inbox-triage`
**Tests:** empty inbox → false and fakellm got no request; two inbox tasks → input names both ids; scripted `move_task` turn → proposal with one move whose `SeenParent` is `inbox`; accepting it moves the task out of the inbox; unknown space → error wrapping `task.ErrUnknownSpace`.
**Acceptance:**
- `go build ./... && go test -race ./internal/triage/...`
- `go vet ./internal/triage/...`
**Commit:** `feat(triage): propose where inbox tasks belong`
