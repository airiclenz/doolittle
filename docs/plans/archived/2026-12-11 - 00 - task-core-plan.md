# Spaces, task core and time fields — plan

**Goal:** the hub opens or creates its configured spaces on start, each a capcom data repository
laid out per D20, and an operation layer `internal/task` reads and writes tasks in a space on behalf
of a named actor, with per-field conflict checks and the due/start/recur time fields.
**Date:** 2026-12-11
**Status:** unexecuted
**sized for:** ~200k-context host
**base:** 7557ae1

**Regression check (2026-12-11, 7557ae1):**
- 1: guard folded (supersedes D19's "configures exactly one", per the ratified Spaces config call)
- 2: guard folded
- 3: guard folded
- 4: recast (decision: Notes without the Log section; mapStoreError maps typed errors)
- 5: guard folded
- 6: recast (decision: a notes edit keeps the Log section byte for byte)
- 8: guard folded (yields to d20-personal-concepts-mapping, Inbox row)
- 9: guard folded
- 10: guard folded (the InvalidExt and Equal guards, and the format-7 test)
- 4: guard folded (round 2: `*store.AmbiguousError` → `ErrNotFound`, `ErrFormatTooNew`/`ErrClosed` → `ErrRefused`, Spaces failure wraps `ErrUnknownSpace`, Validate refuses `\r`, Notes trimmed of blank lines; supersedes Note `task-model`'s notes row)
- 6: guard folded (round 2: Log join as `edit.AppendBlock`, Notes rule as item 4's, `## Log` in new notes refused, `ErrConflict` declared, conflict after the 5th retry)
- 10: rejected — mapping `*store.FormatError` to `ErrRefused` is a change to `internal/task/errors.go` that item 10's **Files:** must list; decision 4 already maps `*store.FormatError` in item 4's mapStoreError (errors.As), so item 10 changes no errors.go

**Sources:**
- capcom v0.19.0 source: `$(go env GOMODCACHE)/github.com/airiclenz/capcom@v0.19.0/store/` (`doc.go`, `types.go`, `write.go`, `write_links.go`, `errors.go`) and its `CHANGELOG.md`. Where a Note disagrees with this source, the source wins.
- Issues `task-core`, `data-repo-layout`, `implement-time-fields` (`capcom context <id>`)
- Notes `d8-one-operation-layer`, `d7-tailnet-no-accounts`, `d10-works-without-ai`, `d14-personal-data-repo`, `d18-time-fields-ext`, `d19-spaces-single-user`, `d20-personal-concepts-mapping`, `d23-concurrent-edits`, `task-model`, `dev-vs-runtime-store`, `product-name`

**Ratified design calls** (owner, 2026-12-11):
- **Spaces config:** `spaces: [{id, path}]` in `hub.yaml`; at least one entry, unique ids, absolute paths, no default path; several allowed.
- **First run:** absent or empty directory → `git init` (git binary), `store.Init`, D20 statuses, standing Issue `inbox`; no merge driver (the hub never pulls, D14), no commit (`data-repo-git`). A capcom store at the git root → open it. Anything else → the hub refuses to start.
- **Dependencies:** separate `AddDependency` / `RemoveDependency` operations, one store write each, never part of `Update` (refines D23's "deps count as one field").
- **Time fields:** `ext.due` / `ext.start` hold an ISO date (`2026-12-24`) or an RFC 3339 date-time with offset; `ext.recur` holds an RFC 5545 RRULE kept as text after an in-house syntax check; full RRULE parsing belongs to `implement-recurrence`.
- **Capture parent (from D20):** a created task with no parent goes under `inbox`.
- **Item order:** dependency order (spaces before tasks), so `data-repo-layout` closes before `task-core`.

**Standing requirements:**
- skills: coding-standards
- No code or test writes into this repository's `.capcom/` (Note `dev-vs-runtime-store`): every test creates its git repository and store under `t.TempDir()`.
- Packages under `internal/`; the product name only in `cmd/doolittle` and `config.configDirName` (Note `product-name`).
- Only `internal/space` and `internal/task` import `github.com/airiclenz/capcom/store`; nothing imports capcom's `internal/` (Go forbids it) or runs the `capcom` binary (D6, D17).
- Tests that need git skip with `t.Skip` when `exec.LookPath("git")` fails.

**Out of scope:**
- Commits, undo and push (`data-repo-git`); REST, events, AI tools, MCP (`rest-api`, `event-stream`, `ai-task-tools`, `mcp-server`).
- Creating areas and projects as operations (`map-personal-concepts`); recurrence behaviour (`implement-recurrence`); reminders (`reminder-scheduler`).
- Wiring `internal/task` into `cmd/doolittle` (its first caller is `rest-api`).

**NOTES:**
- capcom is `// indirect` in `go.mod` at the base because nothing imports it yet. Item 2, the first to import it, runs `go mod tidy` and commits `go.mod` and `go.sum` with it.
- Loose ends, not in scope: the archived hub-skeleton plan's header still says "Status: unexecuted"; `internal/config`'s duplicate-listen check does not normalise addresses, so `127.0.0.1:8080` and `[::ffff:127.0.0.1]:8080` both pass (binding fails later; minor).

## 1. Config: the spaces list — ✅ DONE (2026-12-11)

NOTES (2026-12-11): space paths are validated as written and cleaned (filepath.Clean) after validation, so errors quote the path the user wrote while duplicates compare cleaned (`/x/main` and `/x/main/` are one path); an absent path gets its own "path is required" error rather than the "must be an absolute path" one.

NOTES (2026-12-11): consequential edit — .capcom/knowledge/design-decisions/d19-spaces-single-user.md: made necessary by allowing several spaces (the plan names D19's "configures exactly one" as superseded by the ratified Spaces config call)

NOTES (2026-12-11): consequential edit — .capcom/knowledge/design-decisions/d14-personal-data-repo.md: made necessary by allowing several spaces ("the first version has one" became false)

**What:**
**Goal:** `config.Load` returns the configured spaces; a missing or empty `spaces` list, a bad or duplicate id, and a missing, relative or duplicate path are errors naming the key and value.
**Approach (assumed at the header base):**
- Extends `internal/config`; no new package. Add `Spaces []Space \`yaml:"spaces"\`` to `Config` and `type Space struct { ID string \`yaml:"id"\`; Path string \`yaml:"path"\` }`.
- `validate` checks: at least one space; `ID` matches `^[a-z][a-z0-9-]{0,31}$`; `Path` absolute after `filepath.Clean`; ids and cleaned paths unique. `Load` stores the cleaned path. Error shape as the listen errors: `spaces[1].path "rel/dir": must be an absolute path`.
- `cmd/doolittle/main_test.go` helper `listenConfig` adds one space under `t.TempDir()` so the command tests keep passing.

**Regression guard.** Every existing `TestLoad` case that gets past `listen` (the four valid cases and "bad level") gains a one-space entry with an absolute temp path, and the table gains a `wantSpaces` comparison. `listenConfig` becomes `listenConfig(t, address, levelName)` writing `spaces: [{id: main, path: <t.TempDir()>}]`; its five callers (`TestRunConfigWithoutHome`, `TestRunStartsAndStops`, `TestRunBindFailure`, `TestRunSigterm`, `TestRunDebugLevel`) change with it.
Allowing several spaces follows the ratified Spaces config call (owner, 2026-12-11), which supersedes D19's "The first version configures exactly one" (`.capcom/knowledge/design-decisions/d19-spaces-single-user.md:15`).
**Files:** internal/config/config.go, internal/config/config_test.go, cmd/doolittle/main_test.go
**Read first:** internal/config/config.go — Config, Load, validate, decode; internal/config/config_test.go — TestLoad, writeConfigFile; cmd/doolittle/main_test.go — listenConfig, writeConfig
**Tests:** table cases in `TestLoad` for each rule above and for a valid two-space file; the existing valid and "bad level" cases carry one space and are checked with `wantSpaces`; the five command tests call `listenConfig(t, …)`.
**Acceptance:**
- `go test -race -count=1 ./internal/config/ ./cmd/doolittle/`
- `go vet ./internal/config/ ./cmd/doolittle/`
**Commit:** `feat(config): list the spaces the hub serves`

## 2. Space: open or create one data repository — ✅ DONE (2026-12-11)

NOTES (2026-12-11): the unfinished-first-run check on open also covers a store with no Issue whose config.yaml already holds the D20 statuses (a run stopped between the status rewrite and the inbox create), so that stop does not refuse the space for good either; a store with foreign statuses is never written to.

NOTES (2026-12-11): the status rewrite leaves a config.yaml without capcom's default `  parked: waiting` line untouched and lets verify refuse it (still a failure on create), and fails when the line occurs more than once.

NOTES (2026-12-11): added exported `space.ErrNotSpace` (refusal sentinel, wrapped with the path) and `space.InboxID`, and Open rejects an empty id or a relative path up front; a regular file at the path is refused with ErrNotSpace.

**What:**
**Goal:** `space.Open(ctx, id, path)` returns an open space whose store has the D20 statuses and a standing Issue `inbox`, creating the repository on first run and refusing a path that is neither absent, empty, nor a capcom store at its git root.
**Approach (assumed at the header base):**
- New package `internal/space`: `type Space struct { ID string; Store *store.Store }`, `func Open(ctx context.Context, id, path string) (*Space, error)`, `func (s *Space) Close() error`.
- Path absent or an empty directory: `os.MkdirAll(path, 0o700)`, run `git init --quiet` there with `exec.CommandContext` (git is already required by capcom's `store`), then `store.Init`. Replace the exact text `"  parked: waiting\n"` in `<path>/.capcom/config.yaml` with `"  waiting: waiting\n  someday: waiting\n"`; fail if it does not occur exactly once. Create `store.NewIssue{ID: "inbox", Title: "Inbox", IsStanding: true}`.
- Otherwise `store.Open`; `store.ErrNotStoreRoot` → refuse with an error naming the path and saying it is not empty and not a capcom store.
- After open or create, `Store.Config` must list `open, active, waiting, someday, done, dropped` in the D20 categories and `Issue(ctx, "inbox")` must be standing; otherwise fail. This verification is the one place the status set is read.
- First importer of capcom: run `go mod tidy`; capcom becomes a direct requirement.

**Regression guard.** Run `git init` with `cmd.Env` set to `os.Environ()` minus `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_OBJECT_DIRECTORY` (capcom strips these only for its own git commands).
An empty or absent dir inside another git repo is created as a nested repo (intended by the First run call); only a non-empty one is refused.
On open, when `.capcom/config.yaml` still holds capcom's default `  parked: waiting` line and no Issue exists, finish the first-run steps (status rewrite, inbox) before verifying, so a first run stopped after `store.Init` does not refuse the space for good.
**Files:** internal/space/space.go, internal/space/space_test.go, go.mod, go.sum
**Read first:** …/store/store.go — Init, Open; …/store/errors.go — ErrNotStoreRoot; …/internal/config/config.go — templateBody (the `  parked: waiting` line); …/store/read.go — Store.Config, Store.Issue; …/store/types.go — NewIssue; …/store/write.go — Create
**Tests:** create in an absent dir; create in an empty dir; reopen a created space (no second inbox, no error); refuse a non-empty non-store dir; refuse a dir inside another git repo that is not its root (the test writes a file into that dir first); an empty dir inside another git repo is created as a nested repo; create with `GIT_DIR` set to another repo leaves that repo untouched; a store left after `store.Init` alone is completed on open; created `config.yaml` still parses and keeps capcom's other keys.
**Acceptance:**
- `go test -race -count=1 ./internal/space/`
- `go vet ./internal/space/`
- `grep -q 'github.com/airiclenz/capcom v0.19.0$' go.mod` (no `// indirect`)
**Commit:** `feat(space): open or create a space's data repository`

## 3. Hub: open the configured spaces at start — ✅ DONE (2026-12-11)

NOTES (2026-12-11): OpenAll also refuses two configs with the same id before it opens anything, so no space is opened twice and none is left unclosed (config.Load already rejects duplicate ids, so this only guards other callers); test TestOpenAll_DuplicateID_FailsBeforeOpening.

NOTES (2026-12-11): the openSpace seam test wraps the real Open rather than a fake, and the second space is a real refused path, so the error checked is Open's own (`space work: ...`, matching ErrNotSpace). OpenAll adds no id prefix of its own because Open already names the id, and a second prefix would print it twice.

NOTES (2026-12-11): run opens the spaces after signal.NotifyContext, so a SIGINT or SIGTERM while a space is being created cancels the open, and the deferred close still runs. A close failure on stop is logged (`close spaces`) and leaves the exit code unchanged.

NOTES (2026-12-11): consequential edit — README.md: made necessary by run now opening or creating the spaces (the Roadmap's description of the hub skeleton's startup steps).

**What:**
**Goal:** `doolittle` opens or creates every configured space before it serves, logs each space's id and path, exits 1 naming the space when one cannot be opened, and closes every space on stop.
**Approach (assumed at the header base):**
- In `internal/space` add `type Set struct` with `func OpenAll(ctx, []Config) (*Set, error)` (`type Config struct{ ID, Path string }`), `func (s *Set) Get(id string) (*Space, error)` (unknown id → `ErrUnknownSpace`), `IDs() []string`, `Close() error`. `OpenAll` closes what it opened when a later space fails.
- `cmd/doolittle` `run`: after the logger, map `hubConfig.Spaces` to `[]space.Config`, call `space.OpenAll`, `defer set.Close()`, log `space ready` with `id` and `path`, then `server.Run`. `internal/space` does not import `internal/config`.

**Regression guard.** A git-skip helper (`exec.LookPath("git")` fails → `t.Skip`) guards `listenConfig` or each of `TestRunConfigWithoutHome`, `TestRunStartsAndStops`, `TestRunBindFailure`, `TestRunSigterm`, `TestRunDebugLevel`, and the new command and Set tests.
`OpenAll` opens each space through a package var seam `openSpace = Open`, which the close test swaps to record and check closes (`OpenAll` returns a nil Set on failure, so the test holds no handle otherwise).
The package doc and `run`'s doc comment (`cmd/doolittle/main.go:1-11`, `:47-51`) name opening or creating the spaces as a step and exit 1 when a space cannot be opened.
**Files:** internal/space/set.go, internal/space/set_test.go, cmd/doolittle/main.go, cmd/doolittle/main_test.go
**Read first:** cmd/doolittle/main.go — run, package doc; cmd/doolittle/main_test.go — listenConfig, startHub, TestRunBindFailure (countLinesContaining); internal/space/space.go — Open, Space.Close (item 2); $GOMODCACHE/github.com/airiclenz/capcom@v0.19.0/store/store.go — Store.Close (second Close → ErrClosed)
**Tests:** `OpenAll` with two spaces; failure on the second closes the first (through the `openSpace` seam) and returns a nil Set and an error naming the second id; `Get` of an unknown id; the five existing command tests and the new ones skip without git. Command: a fresh temp path is created on start (the dir holds `.capcom/config.yaml` and `.git`); a refused path exits 1 with the space id in stderr.
**Acceptance:**
- `go test -race -count=1 ./internal/space/ ./cmd/doolittle/`
- `go vet ./internal/space/ ./cmd/doolittle/`
**Closes:** data-repo-layout
**Commit:** `feat(hub): open or create the configured spaces on start`
Depends on items 1 and 2.

## 4. Task core: the model, actors and reads — ✅ DONE (2026-12-11)

NOTES (2026-12-11): consequential edit — .capcom/knowledge/product/task-model.md: made necessary by Task.Notes excluding the Log section and trimming blank lines (the regression guard supersedes the Note's "notes | the Issue body" row)

NOTES (2026-12-11): Task and Node embed Summary instead of repeating its fields; field access (task.ID, node.Title) is as the plan lists it, only composite literals nest

NOTES (2026-12-11): Actor.Validate also refuses an undeclared Kind (the zero Kind included) with ErrInvalid; ActorKind is a string type whose values are the author texts

NOTES (2026-12-11): mapStoreError also maps store.ErrExists to ErrRefused so no store sentinel but ErrConflict (item 6) escapes unmapped; mapped errors read as capcom's message and unwrap to both the task sentinel and the cause; other errors (context cancellation) pass through unchanged

NOTES (2026-12-11): the Log split and the fenced-code-block rule are ported from capcom's internal/issue SplitLog and internal/rawfm ClosedCodeLines into task.go (splitLog, notesOf), since capcom's internal packages cannot be imported; item 6 can reuse splitLog

**What:**
Recast at the regression check (2026-12-11).
**Goal:** package `internal/task` reads tasks of a named space as its own types (no capcom type in its exported API), and maps capcom's errors onto its own.
**Approach (assumed at the header base):**
- New package `internal/task`. `type Service struct`, `func New(spaces Spaces) *Service`, where `type Spaces interface{ Get(id string) (*space.Space, error) }` (satisfied by `*space.Set`).
- `type Actor struct{ Kind ActorKind; Name string }`, kinds `ActorUser`, `ActorAI`, `ActorScheduler`, `ActorMCP`; `Actor.Validate` refuses a `Name` with a newline or colon; `Actor.Author()` is `"user"`, `"ai"`, `"scheduler"`, `"mcp"`, plus `" (<Name>)"` when set — the text later passed as a capcom Log author.
- `type Task` (ID, ParentID, Title, Notes = body without its Log section (see guard), Status, Category string, Priority, Labels, Deps, IsStanding, Created, Closed, Reason, ETag) and `type Summary` (the same without Notes and ETag). Converters from `store.Issue` / `store.IssueSummary`; slices copied.
- Reads, each taking `ctx, spaceID`: `Get(id) (Task, error)`, `Tree(includeClosed bool) ([]Node, error)` (`Node{Summary; Children []Node}`), `Ready() ([]Summary, error)`, `Search(text string) ([]Summary, error)` (Issues only).
- Errors: `ErrNotFound`, `ErrInvalid`, `ErrRefused`, `ErrUnknownSpace`, and `*ConflictError` (added in item 6). One function `mapStoreError` wraps `store.ErrNotFound`, `store.ErrInvalidID`/`ErrInvalidValue`, `store.ErrRefused` with `%w` on the task sentinel.

**Regression guard.** Task.Notes is the Issue body with capcom's Log section removed (the section opening at the first "## Log" line outside a fenced code block and running to the next level-one or level-two heading, as capcom's internal/issue/mutate.go defines it); the Log section is never exposed as notes. mapStoreError matches capcom's typed errors with errors.As as well as the sentinels (e.g. *store.FormatError and any refusal type the reports name map to ErrRefused, keeping capcom's message), so no store error escapes unmapped. Task.Notes is that remainder (capcom's SplitLog rest) trimmed of leading and trailing blank lines; this supersedes Note `task-model`'s row "notes | the Issue body (markdown)" (`.capcom/knowledge/product/task-model.md:17`). mapStoreError also maps `*store.AmbiguousError` (a prefix naming several ids) to ErrNotFound and `store.ErrFormatTooNew` / `store.ErrClosed` to ErrRefused, each keeping capcom's message. A failure of the Spaces getter is wrapped with `%w` on task.ErrUnknownSpace so `errors.Is(err, task.ErrUnknownSpace)` holds. Actor.Validate also refuses `"\r"` (capcom's author check, `internal/ops/values.go` CheckAuthor). `newService(t)` in `testutil_test.go` returns the space's `*store.Store` too, for tests that write with the store directly.
**Files:** internal/task/task.go, internal/task/actor.go, internal/task/read.go, internal/task/errors.go, internal/task/task_test.go, internal/task/testutil_test.go
**Read first:** capcom store/read.go — Issue; capcom store/errors.go — AmbiguousError, FormatError, RefusalError;
capcom internal/issue/mutate.go — SplitLog; capcom store/types.go — Issue, IssueSummary;
capcom internal/ops/values.go — CheckAuthor
**Tests:** `testutil_test.go` helper `newService(t)` opens a space under `t.TempDir()` via `space.OpenAll` and returns the service and the space's `*store.Store`. Get of `inbox`; Get unknown → `ErrNotFound`; Get `inb` with tasks `inbox` and `inbox-two` → `ErrNotFound`; Tree shows `inbox`; unknown space → `errors.Is(err, ErrUnknownSpace)`; `Actor.Author` and `Validate` tables (a `\r` in Name refused); Notes carry no leading or trailing blank lines; Get of a task whose body holds a Log section (appended with the store directly) returns Notes without it, while a `## Log` line inside a fenced code block stays in Notes; `mapStoreError` table: each store sentinel and typed error (`*store.FormatError`, `*store.AmbiguousError`, `store.ErrFormatTooNew`, `store.ErrClosed` included) maps onto a task sentinel, keeping capcom's message.
**Acceptance:**
- `go test -race -count=1 ./internal/task/`
- `go vet ./internal/task/`
**Commit:** `feat(task): add the task model, actors and reads`
Depends on item 3.

## 5. Task core: create with generated ids — ✅ DONE (2026-12-11)

NOTES (2026-12-11): "first three words" read as the first three words that still hold an a-z/0-9 character once reduced (a punctuation-only or non-ASCII-only word does not use up one of the three), matching Note task-model's "no usable word" wording.

NOTES (2026-12-11): the bare base is cut to 40 characters (each suffixed candidate to 40 minus the suffix length, per the regression guard), so no fixed 37 cut remains; candidates come from `idCandidate(base, attempt)` beside `generateID`. The title is stored trimmed; notes are written as given (no `## Log` check on create).

**What:**
**Goal:** `Service.Create` creates a task with an id generated per Note `task-model` ("Ids"), under `inbox` when no parent is given, and returns it.
**Approach (assumed at the header base):**
- `Create(ctx, spaceID string, actor Actor, spec NewTask) (Task, error)`; `NewTask{Parent, Title, Notes string; Priority *int; Labels []string}`. Title required (trimmed non-empty); `Parent == ""` → `"inbox"`.
- `generateID(title)`: first three words of the title, lowercased, each reduced to `[a-z0-9]`, empty words dropped, joined with `-`, cut to 37 characters without a trailing `-`; no usable word → base `task`. Candidates: base when it has words and `store.ValidID` accepts it, then `base-2`, `base-3`, …; base `task` always takes a suffix (`task-1`, `task-2`, …). Skip candidates `IDTaken` reports; on `store.ErrExists` from `Create`, try the next.
- `Create` writes no Log entry; the actor is validated only (the commit carries it later, D14).

**Regression guard.** Cut the base per candidate to `40 - len(suffix)` characters (trailing `-` trimmed) instead of a fixed 37, so `base-100` stays within capcom's 40-character id limit (`internal/tree/ids.go` `maxIDLength`).
**Files:** internal/task/create.go, internal/task/id.go, internal/task/create_test.go, internal/task/id_test.go
**Read first:** capcom store/read.go — ValidID, IDTaken; capcom store/write.go — Create; capcom store/types.go — NewIssue; capcom internal/tree/ids.go — ValidateID, brokenIDRule; capcom store/errors.go — ErrExists, ErrInvalidID
**Tests:** `generateID` table: `"Buy milk and eggs"` → `buy-milk-and`; punctuation and non-ASCII-only words; a 60-character word; `"!!!"` → `task`; a 37-character base with suffix 100 stays at most 40 characters and passes `store.ValidID`. Create twice with one title → `-2` suffix; Create with an explicit parent; created task's parent is `inbox` by default; empty title → `ErrInvalid`.
**Acceptance:**
- `go test -race -count=1 ./internal/task/`
**Commit:** `feat(task): create tasks with generated ids`
Depends on item 4.

## 6. Task core: update with per-field compare-and-set — ✅ DONE (2026-12-11)

NOTES (2026-12-11): notes are compared and written trimmed of leading and trailing blank lines on both sides (Seen and New), so a client's trailing newline is no spurious conflict and `Get().Notes == New` holds for a New without surrounding blank lines; the title's New is trimmed (blank → ErrInvalid) and its Seen compared exactly.

NOTES (2026-12-11): the status check runs once before the retry loop against the store's config and also refuses an undeclared status with ErrInvalid; field names are exported as `FieldTitle`, `FieldNotes`, `FieldStatus`, `FieldPriority`, `FieldLabels` for `ConflictError.Fields`. After the 5th store conflict a fresh Get supplies `ConflictError.Current`; that path has no test (not provokable without a fault seam).

**What:**
Recast at the regression check (2026-12-11).
**Goal:** `Service.Update` applies an edit only when every edited field still holds the value the caller saw, lands edits to different fields of one task concurrently, and reports a real conflict with the current task (D23).
**Approach (assumed at the header base):**
- `Update(ctx, spaceID, actor, id string, edit Edit) (Task, error)`. `Edit` holds optional pairs `Title, Notes, Status *Change[string]`, `Priority *Change[int]`, `Labels *Change[[]string]` with `type Change[T any] struct{ Seen, New T }`. An edit with no pair → `ErrInvalid`.
- Loop: `Get`; compare each `Seen` with the stored value (labels as sets); any mismatch → `*ConflictError{Fields []string; Current Task}` matching `ErrConflict` via `errors.Is`, nothing written. Else build `store.IssueUpdate{IfMatch: etag}`: labels as `AddLabels`/`RemoveLabels` diffs; notes as a `Replacement{Old: body, New: new}` when the body is non-empty, an `Append` when it is empty; status only to a status outside done/dropped (else `ErrInvalid`: complete, drop and reopen are item 7's). On `store.ErrConflict` retry from `Get`, at most 5 attempts; after the 5th store conflict return `*ConflictError{Fields: the edited fields, Current: the latest Get}`.
- A pair whose `New` equals the stored value writes nothing for that field; an edit that changes nothing returns the task unchanged.

**Regression guard.** A notes edit preserves the Log section byte for byte: compare Seen against Notes as item 4 defines it, and write the whole body as one Replacement{Old: full body, New: new notes + the unchanged Log section} (an Append when the body is empty), in the same etag-checked write; a test proves a Log entry added before a notes edit survives it. The join is `edit.AppendBlock`'s: the new notes with a final newline, then a blank line, then the Log section. Seen is compared against Notes trimmed of leading and trailing blank lines (item 4's rule), so `Get().Notes == New` after both the Append and the Replacement path. A new Notes holding a `## Log` line outside a fenced code block is refused with ErrInvalid (item 4's split rule). Package task declares `ErrConflict`, and `*ConflictError.Unwrap` returns it so `errors.Is(err, task.ErrConflict)` holds.
**Files:** internal/task/update.go, internal/task/errors.go, internal/task/update_test.go
**Read first:** capcom store/write.go — Update; capcom internal/ops/update.go — EditBody; capcom internal/edit/edit.go — ReplaceBody, AppendBlock;
capcom internal/issue/mutate.go — SplitLog; capcom store/types.go — IssueUpdate, Replacement; capcom store/errors.go — ErrConflict
**Tests:** each field updated; stale `Seen` → `*ConflictError` naming the field; `errors.Is(err, ErrConflict)` holds for it; two goroutines editing different fields both land (`-race`); notes set on an empty body and replaced on a non-empty one, `Get().Notes == New` after each; a Log entry added before a notes edit survives it byte for byte; a New without a trailing newline on a body with a Log keeps the Log section intact; a New holding a `## Log` line outside a fence → `ErrInvalid`; status `done` refused; labels diffed.
**Acceptance:**
- `go test -race -count=1 ./internal/task/`
**Commit:** `feat(task): update tasks with per-field compare-and-set`
Depends on item 5.

## 7. Task core: complete, drop, reopen and log — ✅ DONE (2026-12-11)

NOTES (2026-12-11): Complete looks up the first done status from `Store.Config` and passes it as `CloseOptions.Status`, the same path Drop takes for the dropped category, instead of passing `""`; the status chosen is identical. Complete and Drop return `(Task, []string, error)`. A Drop reason that is only whitespace counts as empty and records "Dropped"; Reopen takes no default reason, so a blank one fails with ErrInvalid (the store's refusal, mapped).

NOTES (2026-12-11): capcom's CloseIssue stores no author, so Complete and Drop validate the actor but record it nowhere; only Reopen and AddLogEntry write an authored Log entry.

**What:**
**Goal:** `Service` completes, drops and reopens a task and appends a Log entry, each recording the acting actor where capcom stores an author.
**Approach (assumed at the header base):**
- `Complete(ctx, spaceID, actor, id)`: `CloseIssue` with reason `"Completed"` and the first done status (`CloseOptions.Status ""`). `Drop(ctx, spaceID, actor, id, reason string)`: first status of the dropped category from `Store.Config`; empty reason → `"Dropped"`. `Reopen(ctx, spaceID, actor, id, reason)`: `ReopenOptions{Author: actor.Author()}`. `AddLogEntry(ctx, spaceID, actor, id, text)`: `AppendLog` with `LogOptions{Author: actor.Author()}`.
- Complete and Drop return the task and the ids the close made ready (`CloseResult.NewlyReady`). Errors through `mapStoreError`; closing `inbox` or another standing Issue → `ErrRefused`.
**Files:** internal/task/lifecycle.go, internal/task/lifecycle_test.go
**Read first:** capcom store/write.go — CloseIssue, Reopen, AppendLog; capcom store/types.go — CloseOptions, LogOptions, CloseResult; capcom internal/ops/values.go — CheckAuthor; capcom store/read.go — Config
**Tests:** complete then reopen (Log entry authored `user`); drop with and without reason; complete a closed task → `ErrRefused`; complete `inbox` → `ErrRefused`; log entry by `Actor{Kind: ActorMCP, Name: "laptop"}` is authored `mcp (laptop)`; NewlyReady after a dependency closes (create the dep with the store directly in the test).
**Acceptance:**
- `go test -race -count=1 ./internal/task/`
**Commit:** `feat(task): complete, drop, reopen and log tasks`
Depends on item 6.

## 8. Task core: move, remove and dependencies — ✅ DONE (2026-12-11)

NOTES (2026-12-11): Move returns `(Task, error)`, Remove returns `error`, AddDependency and RemoveDependency return `(Task, error)`; all validate the actor, which capcom records nowhere for these writes. Move and Remove resolve id first (so a prefix or alias of `inbox` is refused too) and hand the store the resolved id.

NOTES (2026-12-11): capcom's bare `*FileError` for a task with subtasks or a parent inside the task's own subtree cannot be matched by type (it is capcom-internal), so `mapRefusal` maps an unsentinelled Move/Remove failure onto ErrRefused, keeping capcom's message, only after a read confirms the cause (`hasChildren` via `Store.Tree`, `isInSubtree` walking parent ids); any other unsentinelled failure comes back unchanged.

NOTES (2026-12-11): `internal/task` now holds 10 non-test files with no `doc.go` file map (coding-standards package-map rule); pre-existing shape, not addressed here.

**What:**
**Goal:** `Service` moves a task under another parent or to the top, removes a task, and adds or removes one dependency per call.
**Approach (assumed at the header base):**
- `Move(ctx, spaceID, actor, id, parent string)`: `store.Move` with `Destination{Parent: parent, IsReparented: true}`; `""` is the top of the tree. The id never changes.
- `Remove(ctx, spaceID, actor, id)`: `store.Remove` without `IsDroppingDeps`; a `*store.DependentsError` maps to `ErrRefused` naming the dependents.
- `AddDependency` / `RemoveDependency(ctx, spaceID, actor, id, dep)`: `AddDep` / `RemoveDep`; a `*store.RefusalError` (self, cycle, missing) maps to `ErrRefused`.

**Regression guard.** Move and Remove of `inbox` are refused with `ErrRefused` before the store is called (capcom has no standing check there); the item yields to d20-personal-concepts-mapping (Inbox row: "one standing Issue with the id inbox, at the top").
Removing a task with subtasks and moving a task under its own descendant (a bare capcom `*FileError`, no sentinel) map to `ErrRefused`.
Instead of "(self, cycle, missing) maps to ErrRefused": self and cycle → `ErrRefused`; an unknown dep or an absent entry → `ErrNotFound` (capcom's `RefusalError.Unwrap` gives it).
**Files:** internal/task/structure.go, internal/task/structure_test.go
**Read first:** capcom@v0.19.0/store/write_links.go — Store.Move, Store.Remove, Store.AddDep, Store.RemoveDep; capcom@v0.19.0/store/errors.go — RefusalError.Unwrap, DependentsError; capcom@v0.19.0/internal/nodestore/remove.go — Kind.Remove; .capcom/knowledge/design-decisions/d20-personal-concepts-mapping.md — Inbox row
**Tests:** move out of `inbox` to the top and under another task; remove; remove refused while depended on; add and remove a dependency; a cycle refused; Move and Remove of `inbox` → `ErrRefused`; remove a task with a subtask → `ErrRefused`; add an unknown dep → `ErrNotFound`; remove an absent dep → `ErrNotFound`.
**Acceptance:**
- `go test -race -count=1 ./internal/task/`
**Closes:** task-core
**Commit:** `feat(task): move and remove tasks and edit dependencies`
Depends on item 7.

## 9. Time fields: parse and validate due, start and recur — ✅ DONE (2026-12-11)

NOTES (2026-12-11): every refusal wraps a new sentinel `timefield.ErrInvalid` (the plan names none) so item 10 can map it with errors.Is; a date-time without an offset gets its own message naming the missing offset.
NOTES (2026-12-11): ParseRule takes part names and FREQ values in upper case only (RFC 5545 matches them case-insensitively), refuses a part with an empty value or a trailing `;`, and refuses an `RRULE:` prefix in any case; Moment.Equal is IsDate plus time.Equal (a date is its UTC midnight), so a date never equals a date-time.
NOTES (2026-12-11): the 1 KiB limit is an unexported constant `maxValueBytes = 1024` mirroring capcom's internal `issue.MaxExtValueBytes`, which Go forbids importing.

**What:**
**Goal:** package `internal/timefield` parses and formats the `due`/`start` and `recur` values per the ratified time-field call, refusing everything else.
**Approach (assumed at the header base):**
- New leaf package `internal/timefield` (no capcom import). `type Moment struct` holding either a date or a date-time with offset; `ParseMoment(text) (Moment, error)` accepts `2006-01-02` and RFC 3339 with an explicit offset (`Z` included), refuses a date-time without offset; `Moment.String()` round-trips the input form; `IsDate()`.
- `type Rule struct` wrapping the RRULE text; `ParseRule(text)`: `;`-separated `NAME=VALUE` parts, names unique and from RFC 5545's RRULE part list (FREQ, UNTIL, COUNT, INTERVAL, BYSECOND, BYMINUTE, BYHOUR, BYDAY, BYMONTHDAY, BYYEARDAY, BYWEEKNO, BYMONTH, BYSETPOS, WKST), `FREQ` required with a valid value, `UNTIL` and `COUNT` not both; no `RRULE:` prefix; values otherwise unchecked. `Rule.String()` returns the text.
- Both refuse values over capcom's 1 KiB ext limit.

**Regression guard.** `Moment` keeps the accepted text and `String` returns it verbatim (a `time.Time` formatted back turns `+00:00` into `Z` and drops fractional seconds).
`Moment` and `Rule` have an `Equal` method (compare the kept text, or `IsDate` plus `time.Equal`); every comparison uses it, never `==` (two parses of one `+05:30` text are unequal under `==`).
**Files:** internal/timefield/timefield.go, internal/timefield/timefield_test.go
**Read first:** capcom@v0.19.0/internal/issue/issue.go — MaxExtValueBytes, MaxExtKeys; capcom@v0.19.0/internal/issue/validate.go — extEntryProblem, IsExtKey; capcom@v0.19.0/internal/issue/file.go — ext (writes values plain or quoted, unchanged); .capcom/knowledge/product/task-model.md — The fields (due/start/recur formats)
**Tests:** tables for valid and invalid moments and rules, including `FREQ=WEEKLY;BYDAY=MO`, missing FREQ, duplicate part, unknown part, `2026-12-24T10:00:00` (no offset); the round-trip table includes `2026-12-24T10:00:00+00:00` and `2026-12-24T10:00:00.5+01:00`; two Moments parsed from `2026-12-24T10:00:00+05:30` are `Equal`.
**Acceptance:**
- `go test -race -count=1 ./internal/timefield/`
- `go vet ./internal/timefield/`
**Commit:** `feat(timefield): parse and validate due, start and recur values`

## 10. Task core: time fields on tasks — ✅ DONE (2026-12-11)

NOTES (2026-12-11): a non-nil pointer to the zero `timefield.Moment` or `Rule` counts as no value, like nil: Create writes no key for it and an Edit whose New holds one unsets the key (documented on NewTask and Edit); the plan named only nil.
NOTES (2026-12-11): the `*store.FormatError` → `ErrRefused` mapping already exists in item 4's `sentinelOf` (internal/task/errors.go), so no error-mapping code changed; the format-7 test confirms Create returns ErrRefused that still unwraps to the *store.FormatError.
NOTES (2026-12-11): an edit whose New equals the stored value (by Equal) writes nothing, unless the key is listed in InvalidExt; the exported ConflictError field names gain `FieldDue`, `FieldStart`, `FieldRecur`.
NOTES (2026-12-11): timefields_test.go adds `newServiceAt`, a copy of testutil_test.go's `newService` that also returns the repository root (space.Space exposes no path), for the tests that read the Issue file and rewrite config.yaml.
NOTES (2026-12-11): Note `task-model` still calls the due/start/recur formats "proposed, to confirm in implement-time-fields"; left as is (not in this item's files).

**What:**
**Goal:** a task's due date, start date and recurrence are read from and written to capcom's `ext` map under the keys `due`, `start`, `recur`, set at create and edited through `Update`'s per-field check.
**Approach (assumed at the header base):**
- `Task` gains `Due, Start *timefield.Moment` and `Recur *timefield.Rule`, read from `store.Issue.Ext`; an unparsable stored value is kept out of the field and reported in `Task.InvalidExt []string` (key names), never an error. `Summary` carries no time fields (capcom's `IssueSummary` has no ext map); document that on the type.
- `NewTask` gains the same three optional fields, written as `NewIssue.Ext`.
- `Edit` gains `Due, Start *Change[*timefield.Moment]` and `Recur *Change[*timefield.Rule]`; nil `New` unsets the key (`UnsetExt`), else `SetExt`. Compared like the other fields in item 6's loop.
- A `*store.FormatError` maps to `ErrRefused` with capcom's message kept.

**Regression guard.** A key listed in `InvalidExt` counts as differing from nil, so an edit with a nil `New` issues `UnsetExt` for it (capcom accepts `UnsetExt` of any key) and a bad stored value can be cleared.
`*timefield.Moment` and `*timefield.Rule` `Seen`/`New` values are compared through timefield's `Equal` (nil-safe), never by pointer or struct equality.
**Files:** internal/task/task.go, internal/task/create.go, internal/task/update.go, internal/task/timefields_test.go
**Read first:** capcom@v0.19.0/store/types.go — Issue.Ext, NewIssue.Ext, IssueUpdate.SetExt/UnsetExt; capcom@v0.19.0/store/errors.go — FormatError; capcom@v0.19.0/store/write.go — Store.Create, Store.Update; capcom@v0.19.0/internal/config/config.go — FormatExt, FormatVersion
**Tests:** create with all three and read back; the file holds `ext:` with `due:` etc. (read the Issue file under the temp store); set, change and unset each through `Update`; stale `Seen` on `due` conflicts while a concurrent title edit lands; an invalid stored value (written with `store.Update` `SetExt` directly) shows in `InvalidExt`; clearing that invalid value through `Update` with a nil `New` removes the key; an edit whose `Seen` is a separately parsed equal `+05:30` Moment does not conflict; Create with ext after writing `format: 7` into the temp store's `config.yaml` → `ErrRefused`.
**Acceptance:**
- `go test -race -count=1 ./internal/task/ ./internal/timefield/`
**Closes:** implement-time-fields
**Commit:** `feat(task): carry due, start and recur in the ext map`
Depends on items 8 and 9.
