# Next session: fix the two task-core gaps, then close task-core and implement-time-fields

Paste everything below the line as the first message of a new session in `/home/airic/repos/doolittle`.

---

Fix the two small bugs left by the task-core plan, each through `/execute-task`, then close the
two tickets they hold open.

## Where things stand (2026-12-11)

- The plan `docs/plans/archived/2026-12-11 - 00 - task-core-plan.md` is done and merged on `main`
  (closeout `6d8cdc9`). It delivered `internal/space`, `internal/task` and `internal/timefield`.
- Two gaps were found during that run and filed under `phase1-data-model`:
  - `create-log-heading`: `Service.Create` (`internal/task/create.go`) stores notes unchecked, so
    a `## Log` line outside a fenced code block becomes the Log section on read and the text
    after it vanishes from the notes. `Update` already refuses such notes
    (`internal/task/update.go`, around line 140): reuse that check, do not write a second one.
  - `moment-strict-rfc3339`: `ParseMoment` (`internal/timefield/timefield.go`) uses Go's lenient
    `time.Parse(time.RFC3339, …)`, so it accepts a comma fraction
    (`2026-12-24T10:00:00,5Z`) and an offset of `+24:00` and stores them verbatim.
- They are the only reasons `task-core` and `implement-time-fields` are still open (see the last
  Log line of each). Closing those two unblocks `rest-api`, `event-stream`, `ai-task-tools`,
  `mcp-server`, `implement-recurrence` and `reminder-scheduler`.

## Why /execute-task, not /implement-plan

Each gap is one function plus a test, in different packages, with its acceptance already written
in the issue. A plan file would add ceremony without adding safety. `/execute-task` gives each fix
a plan challenge and an independent verification, which is what a parser and a data-loss guard
need. Run it once per issue, in either order.

## Steps

1. Read the Notes `baseline` (all children) and `task-model`. Then, per issue:
   `capcom context <id>` and `capcom start <id>`. This claims the issue and takes the Tree lock.
2. Run `/execute-task` for `create-log-heading`. Its proof of done is the issue's `## Acceptance`:
   Create refuses with an error wrapping `ErrInvalid`, the same as Update, and a test in
   `internal/task` covers it. Also confirm that notes holding `## Log` inside a fenced code
   block are still accepted.
3. Run `/execute-task` for `moment-strict-rfc3339`. Its proof of done is the issue's acceptance:
   the comma fraction and an offset hour outside 00–23 are refused with `ErrInvalid`, and tests in
   `internal/timefield` cover both. Keep every form the existing tests accept (date only,
   `Z`, `+05:30`, `.5+01:00`, the `+00:00` round-trip): `String()` must still return the
   input verbatim. Also check minute offsets outside 00–59. Keep the fix inside `ParseMoment`:
   a strict-shape check before or after `time.Parse`, with no new dependency.
4. After each fix: `go build ./... && go vet ./... && go test -race -count=1 ./...` passes,
   `gofmt -l .` is empty. Make one commit per issue (Conventional Commits, `fix(task): …` /
   `fix(timefield): …`, no AI attribution or trailers). Then
   `capcom finish <id> --reason "<what changed, commit hash>"`.
5. Close the parents once both fixes have landed:
   - `capcom close task-core --reason "task-core plan (6d8cdc9) plus create-log-heading fix (<hash>)"`
   - `capcom close implement-time-fields --reason "task-core plan (6d8cdc9) plus moment-strict-rfc3339 fix (<hash>)"`
   Commit the `.capcom/` moves (`chore(issues): …`). Report which issues each close made ready.
6. Release the lock: `capcom lock release`.

## Don't

- Don't write personal task data into this repo's `.capcom` (Note `dev-vs-runtime-store`).
  Tests use `t.TempDir()`.
- Don't widen scope. If `newServiceAt` and `newService` in `internal/task` test helpers are
  duplicated, or `readTask` in `lifecycle.go` repeats `Get`, file an issue instead of fixing it
  here.
- Don't push. Don't change any version identifier.
