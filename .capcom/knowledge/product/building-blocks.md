---
title: The two building blocks, capcom and apogee, as their READMEs describe them (not yet verified)
labels: [product, capcom, apogee, unverified]
---

Summarised from the project READMEs as read in autumn 2026. Not yet checked against the
code: the `verify-*` and `spike-*` issues do that. Correct this Note when a check finds a
difference.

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
  no due date, start date or recurrence. Any other key is an error, so this project cannot
  add its own keys until capcom has an extension key (Note `d18-time-fields-ext`).
- Verified 2026-12-10: every capcom package is under `internal/`, so no other Go module can
  import it (Note `d17-capcom-public-api`). A Log entry is attributed to the git author
  (`GIT_AUTHOR_NAME`, `git config user.name`, `USER`), not to a caller-chosen actor.
- Ids are chosen by the author, never generated: a kebab slug of 1 to 4 words, at most 40
  characters, unique across the tree, closed Issues included.
- A quick test on 2026-12-10 in a throwaway git repository with no code: `capcom init`
  created only `.capcom/config.yaml`, and `capcom create` and `capcom check` worked with no
  AGENTS.md. Not yet the full check of `verify-capcom-noncode-repo`.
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
