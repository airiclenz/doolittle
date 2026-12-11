---
title: "The two building blocks, capcom and apogee: README summary, with the parts verified against the code marked"
labels: [product, capcom, apogee, unverified]
---

Summarised from the project READMEs as read in autumn 2026. Bullets starting "Verified"
were checked against the code or by a test; the rest are still the README's word. Correct
this Note when a check finds a difference.

## capcom

- A command-line issue tracker, task manager and knowledge base, written in Go and shipped
  as a single binary for Linux, macOS and Windows.
- One markdown file per issue with a YAML header: status, priority, labels, dependencies,
  related links. Parent and child issues are expressed by directory nesting.
- Custom statuses map onto five categories: `todo`, `doing`, `waiting`, `done`, `dropped`.
- Notes are small knowledge entries stored alongside the issues.
- Data is plain files versioned in git. A local SQLite index is a rebuildable cache.
- Interfaces: a CLI with plain-text output, a versioned JSON envelope (`--json`) and
  `KEY=VALUE` output (`--kv`). No HTTP API and no MCP server were described.
- Verified 2026-12-10 against capcom 0.18.0 source (`internal/issue/issue.go`) and
  `docs/site/reference/file-format.md`: the Issue header keys are exactly `title`, `status`,
  `type`, `priority` (0 to 4), `labels`, `deps`, `related`, `plan`, `standing`, `aliases`,
  `created`, `closed` and `reason`. The only time fields are `created` and `closed`; there is
  no due date, start date or recurrence. Any other key is an error.
- Verified 2026-12-10 against capcom at commit `95f4bf2`, and again 2026-12-11 against the
  v0.19.0 tag (`internal/config/config.go`: `FormatVersion = 8`, `FormatExt = 8`): store format 8 adds the header key `ext`, a flat map of string keys to string
  values that capcom keeps, validates and writes back but never interprets (capcom ADR 0023).
  A key matches `[a-z0-9][a-z0-9_-]*`; at most 64 keys, a value at most 1 KiB; `2026-12-24`
  is kept as text, not a date. A new store is created at format 8 (tested); in an older
  store a write that would add `ext` fails until `capcom upgrade --format 8` (Note
  `d18-time-fields-ext`).
- Verified 2026-12-10 against capcom at commit `95f4bf2` (`store/doc.go`), and again
  2026-12-11 against the v0.19.0 tag (`store/doc.go`, `store/store.go`, `store/types.go`,
  `store/write.go`): the public package
  `github.com/airiclenz/capcom/store` opens (`Open`) or creates (`Init`) a store at the exact
  root of a git working tree, and reads and writes Issues and Notes through the same write
  path as the CLI (Note `d17-capcom-public-api`).
  - **Experimental:** the API may change in any release until a v1; breaking changes are
    listed in capcom's CHANGELOG under "Go API (breaking):". Pin a version.
  - **Writes files only, never commits:** committing is the caller's decision.
  - **Concurrency:** every method is safe from many goroutines; calls on one root run one at
    a time under a shared mutex and give up when their context ends. Nothing locks across
    processes, so a capcom CLI writing the same store can interleave.
  - **Optimistic writes:** every write but `Create` takes an optional if-match etag and fails
    with a `*ConflictError` when the file changed. `Apply` runs a batch all or none.
  - **Author:** only `AppendLog` and `Reopen` take an author for the Log entry they add; ""
    falls back to the git author. `Create`, `Update` and `CloseIssue` add no Log entry.
    Verified 2026-12-11 at v0.19.0 (`LogOptions.Author`, `ReopenOptions.Author`; `CloseOptions`
    has no author). A `LogOp` in `Apply` takes the same author.
  - **Outside changes:** every read first brings the index up to date with the files, so a
    pull or hand edit is seen; `Refresh` returns the Issues and Notes changed outside the
    handle.
  - **Speed:** capcom's Note `store-layout-scale` measures 10,000 Issues (9,000 closed) and
    300 Notes on a Raspberry Pi 5: reads 140 to 200 ms, create 255 ms, close about 290 ms,
    a cold index build 3.3 s.
- Ids are chosen by the author, never generated: a kebab slug of 1 to 4 words, at most 40
  characters, unique across the tree, closed Issues included.
- Verified 2026-12-10 with capcom 0.18.0 in a throwaway git repository holding no code
  (`verify-capcom-noncode-repo`): capcom works there with no limits found.
  - `capcom init` creates only `.capcom/config.yaml` and the empty `issues/` and
    `knowledge/` directories. No AGENTS.md, agent hook or code layout is needed: create,
    nested children, log, close, Notes, ready, check and prime all worked without them.
  - The SQLite index is kept in `.git/capcom/index.db`, so nothing needs a `.gitignore`.
  - `capcom init --merge-driver` writes `.gitattributes` for the issue files, but git only
    uses the driver once `merge.capcom-log.name` and `merge.capcom-log.driver` are set in the
    clone's git config, which is not versioned: every clone (each device) must set them.
    With them set, Log entries added on two branches merged cleanly. A real header conflict
    (both sides changing `priority`) still stops the merge with conflict markers, and
    `capcom check` reports the markers.
  - `capcom agents` creates AGENTS.md with a block for coding agents; a data repository
    does not need it. The hooks (`--claude-hooks` and the others) are only for agent CLIs.
  - The default `plans:` directories (`docs/plans`) need not exist.
- Verified 2026-12-10 with capcom 0.18.0: `capcom init` creates the store;
  `--claude-hooks`, `--codex-hooks`, `--apogee-hooks`, `--copilot-hooks` and
  `--merge-driver` add agent hooks and the issue-log merge driver; `capcom agents` writes
  the AGENTS.md block; `capcom know seed` adds the base Notes.

## apogee

- An open-source AI agent written in Go, built mainly for local models (llama.cpp, Ollama,
  LM Studio, vLLM) and also usable with OpenAI-compatible APIs.
- The core is an embeddable Go engine. The terminal UI, `apogee headless` and
  `apogee daemon` are front-ends on that same engine.
- Autonomy modes: Plan, Ask-Before, Allow-Edits, Auto.
- Supports MCP as a client, skills, sessions and parallel sub-agents.
- It does not serve an HTTP API of its own.
- Verified 2026-12-10 against the apogee source (`git describe`: v0.38.1-13-gfb98ab1bd),
  `apogee.go` and `internal/domain/config.go`. The README matches; what it does not say:
  - **Importable.** The root package `github.com/airiclenz/apogee` is a public facade of type
    aliases over `internal/`. v0.x carries no stability promise, so pin a version.
  - **Lifecycle.** `apogee.New(cfg)` (or `Resume(cfg, snap)`), then `Submit(UserInput)` and
    `Step(ctx)` / `Run(ctx)`; `Snapshot()` returns a serialisable `Session`; `Close()`.
    `SetMode` and `SwapTools` change a live Agent.
  - **Custom tools.** Implement `apogee.Tool` (`Name`, `Description`, `Schema` as JSON
    schema, `Execute(ctx, ToolCall) (ToolResult, error)`); optional `ReadOnly() bool`. Put
    them in `apogee.NewToolRegistry()` and set `Config.Tools`.
  - **No built-in tools.** An injected `Config.Tools` is used verbatim: the engine adds no
    shell, file or network tool and no model roster changes it. Built-in tools are only
    added when `Config.Tools` is nil and `Config.WorkspaceDir` is set; with neither, the
    Agent has no tools. `ask_user` and `present_document` appear only with an `Asker` or
    `Presenter`. The built-in tool constructors are internal, so an embedder gets either
    the whole default set (trimmed by `DisabledTools` / `EnabledTools`) or only its own.
  - **Autonomy and custom tools.** A write-capable custom tool is gated through
    `Config.Approver` in Ask-Before, Allow-Edits and Auto (Allow-Edits auto-approves only
    apogee's own workspace writes); a tool declaring `ReadOnly()` runs without asking from
    Ask-Before up, and is the only kind Plan mode runs. With no Approver a gated call is
    refused. Auto needs a non-nil `Config.Confiner`, else `New` fails with
    `ErrAutoUnavailable`; only Auto with `Unconfined: true` runs a custom write tool unasked.
    "The AI proposes, you decide" does not go through the Approver: the hub's task write
    tools declare `ReadOnly()` and record their changes into a proposal the user accepts in
    the hub, so no call of theirs asks it.
  - **Streaming.** `Config.Events` (required) is an `EventSink` with one method
    `Emit(Event)`; `TokenEvent.Text` carries the answer as it streams, beside
    `ReasoningEvent`, `ToolCallEvent`, `ToolResultEvent`, `ApprovalEvent` and more. The set
    is sealed and open-ended (new variants are minor releases). `apogee.NewEventLines`
    writes the same stream as versioned JSON lines.
  - **Upstream.** `Config.Endpoint`, `Model` and `APIKey` name an OpenAI-compatible server.
  - **One AI session at a time.** Stated by the owner on 2026-12-10, answering
    `verify-apogee-concurrent-sessions`: the owner's local model server serves one session at
    a time, so the hub gets no parallel AI work, whatever the engine allows. The hub runs one
    apogee session at a time and queues the rest: a client's request waits behind a
    scheduler run such as the daily plan, or the reverse. Whether the engine itself can run
    several Agents in one process was not tested, since this server could not use it.
  - **Limits for an embedder.** The scripted test model (`internal/stubllm`) is internal, so
    this project's tests need a fake OpenAI-compatible server of their own. `WithUndoJournal`
    takes an internal type, so an embedder can only use the in-memory undo journal.
