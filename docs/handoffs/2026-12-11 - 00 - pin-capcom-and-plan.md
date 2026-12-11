# Next session: pin capcom v0.19.0, unpark the capcom-blocked issues, write the plan

Paste everything below the line as the first message of a new session in `/home/airic/repos/doolittle`.

---

Pin capcom at v0.19.0, unpark the issues that were waiting for it, then write the implementation
plan for the work they unblock. Do not implement the plan.

## Where things stand (2026-12-11)

- The hub skeleton is done and merged on `main`: `internal/config`, `internal/server`,
  `cmd/doolittle` (plan archived in `docs/plans/archived/`, issue `hub-skeleton` closed).
- capcom tag `v0.19.0` is on GitHub (tag object `670d671`, commit `7f34282`, also upstream HEAD).
  It contains commit `95f4bf2`, which added the public `store` package with `store.Init`
  (v0.19.0 is 14 commits ahead of it). The GitHub release page for v0.19.0 is still being
  finished. Do not wait for it: the Go module proxy only needs the tag.
- On 2026-12-10 the owner decided: wait for capcom's next tagged release after 0.18.0 and pin
  it, never the untagged commit. v0.19.0 is that release. See the Note `d17-capcom-public-api`.
- Three issues are `parked` only on that release:
  - `task-core` (unblocks `rest-api`, `event-stream`, `ai-task-tools`, `mcp-server`)
  - `implement-time-fields` (unblocks `implement-recurrence`, `reminder-scheduler`)
  - `data-repo-layout` (unblocks `data-repo-git`; first-run creation needs `store.Init`)

## Step 1: pin capcom

1. Read the Notes `baseline` (all children, especially `baseline-dependencies`),
   `d17-capcom-public-api`, `d6-embed-not-shell` and `building-blocks`. Run
   `capcom lock acquire --purpose "pin capcom v0.19.0"`.
2. `go get github.com/airiclenz/capcom@v0.19.0`. Check what it changed in `go.mod` and `go.sum`.
   - capcom requires `go.yaml.in/yaml/v3` itself. The repo pins v3.0.6. If minimum version
     selection raises it, say so and say why.
   - capcom's `go.mod` says `go 1.25.0`. If that raises this module's `go` line, report it.
   - No package imports capcom yet, so `go mod tidy` would remove the requirement. Do not run
     tidy in this step. The first plan item that imports capcom runs it. Write that down in the
     plan's NOTES.
3. Check the pin is real: `go build ./... && go vet ./... && go test -race -count=1 ./...` all
   pass. Also confirm in the module cache
   (`$(go env GOMODCACHE)/github.com/airiclenz/capcom@v0.19.0/store/`) that the API the
   parked issues rely on exists: `store.Init`, the write and log-author calls, and the generic
   extension field D18 uses. Record what you checked.
4. Update the Note `d17-capcom-public-api`: pinned to v0.19.0 on 2026-12-11, and which `store`
   API was verified at that tag. Change `building-blocks` only where you checked it against
   v0.19.0 source, and mark those lines as verified with the date.
5. Unpark the three issues. For each one, set its status back to `open` and add a log line:
   `capcom log <id> "Unparked: capcom v0.19.0 is tagged and pinned (contains store.Init, 95f4bf2)."`.
   Use capcom commands, and if you hand-edit a file, run `capcom check` afterwards.
6. Commit `go.mod`, `go.sum` and the `.capcom` changes together on `main`, with a plain message.
   Do not add any AI attribution trailer. Release the lock.

## Step 2: write the plan

Run `/implement-plan` in write mode. It writes the plan under `docs/plans/` and stops there.
Do not execute it in this session.

- Scope: `task-core` first, because it unblocks the most. Then `data-repo-layout`, which also
  needs `store.Init`. Then `implement-time-fields`, if it fits one plan. If it would make the plan
  too big for one ~200k-context run, leave it for a second plan and say so. Run
  `capcom context <id>` for each issue before you plan it, and read the Notes it names,
  especially `d8-one-operation-layer`, `d14-personal-data-repo`, `d18-time-fields-ext`,
  `d19-spaces-single-user`, `d20-personal-concepts-mapping` and `d23-concurrent-edits`.
- Base every API the plan names on the v0.19.0 source in the module cache, not on the Notes'
  summaries. Where they disagree, the source wins, and the plan says so.
- Hard rule (Note `dev-vs-runtime-store`): no item may write personal task data into this
  repository's `.capcom/`. Tests create stores in temporary directories.
- Follow the existing layout: packages under `internal/`, the product name only in
  `cmd/doolittle` and the config-directory constant (Note `product-name`).
- Each item says which capcom issue it closes, so the tickets step can close it.

## Loose ends from the last run

Do not fix these unasked. Mention them in the plan's NOTES or file them as issues:

- The archived hub-skeleton plan's header still says "Status: unexecuted".
- `internal/config`'s duplicate-listen check compares addresses without normalizing them, so
  `127.0.0.1:8080` and `[::ffff:127.0.0.1]:8080` both pass. Binding fails later, so the
  impact is minor.

## Done means

- `go.mod` requires `github.com/airiclenz/capcom v0.19.0`. Build, vet and race tests pass.
  The commit is on `main`.
- `task-core`, `implement-time-fields` and `data-repo-layout` are `open` with an unpark log
  line. `capcom check` reports no problems.
- A new plan file under `docs/plans/` has passed write mode's own regression check.
- Report: the pin commit, any dependency version changes, the plan path and its item count.
