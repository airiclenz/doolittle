---
title: "Before touching how tasks are stored: the personal task model, field by field onto capcom"
labels: [product, data-model, working-assumption]
---

Working assumption, drafted 2026-12-10 for Issue `define-task-model`; the owner may change any
row. Checked against capcom 0.18.0 (`docs/site/reference/file-format.md` and
`capcom <cmd> --help`) and, for `ext` and the `store` package, capcom commit `95f4bf2`. A task is one capcom Issue in the personal data repository
(`d14-personal-data-repo`), never in this repository (`dev-vs-runtime-store`).

## The fields

| Field | Stored as | Rules |
|-------|-----------|-------|
| id | the Issue id (file name) | See "Ids" below. Internal; the UI shows the title. |
| title | header `title` | Required. Editing it never changes the id. |
| notes | the Issue body (markdown) without its `## Log` section, trimmed of leading and trailing blank lines | Free text. capcom's `## Why` and `## Acceptance` sections are not used. The Log section (from the first `## Log` line outside a fenced code block to the next level-one or level-two heading) is never shown or edited as notes. |
| status | header `status` | Statuses come from the data repository's `config.yaml`; behaviour reads only the category (`todo`, `doing`, `waiting`, `done`, `dropped`). The set and the meaning of inbox and someday are `d20-personal-concepts-mapping`'s. |
| priority | header `priority` | 0 (most urgent) to 4, default 2. The words the UI shows for each level are the frontend's choice. |
| labels | header `labels` | Free tags. `project` is reserved (`d20-personal-concepts-mapping`). |
| due date | `ext.due` | This project's field (`d18-time-fields-ext`). |
| start date | `ext.start` | As due date. |
| recurrence | `ext.recur` | As due date; its meaning is `implement-recurrence`'s. |
| parent | directory nesting | Moving a task under another is the store's `Move` (`capcom mv --parent`); its children move with it. |
| dependencies | header `deps` | A task is ready when every dependency is closed. |

capcom's `ext` map holds strings only and never reads them (limits in Note
`building-blocks`), so the hub parses and validates these values itself. `due`, `start` and
`recur` are this project's key names; tested in a throwaway store, capcom writes
`ext: {due: 2026-12-24, recur: FREQ=WEEKLY;BYDAY=MO}` back unchanged.
Proposed formats, to confirm in `implement-time-fields`: `due` and `start` as an ISO 8601
date (`2026-12-24`) or an RFC 3339 date-time with offset when a time of day matters;
`recur` as an RFC 5545 RRULE string (`FREQ=WEEKLY;BYDAY=MO`).

## capcom fields the model reads but does not edit

- `created`, `closed`: set by capcom. `closed` is the completion time.
- `reason`: capcom requires one on every close (the store refuses a blank one). Completing a task from the UI writes a fixed
  reason ("Completed"); a dropped task may carry the user's text.
- `aliases`: former ids, so old links from Notes or the AI still resolve.
- The Log: the task's history. The store's `AppendLog` and `Reopen` take the author of the
  entry, so the hub names the actor (`d7-tailnet-no-accounts`). `Create`, `Update` and
  `CloseIssue` write no Log entry and take no author: who made those changes is recorded only
  in the hub's git commit, or in a Log entry the hub adds itself.
- The etag: every store write but `Create` takes it as if-match and fails with a
  `*ConflictError` when the task changed meanwhile; the hub uses it under a per-field check
  (`d23-concurrent-edits`).

`standing` marks an area or the `inbox` (`d20-personal-concepts-mapping`). Not used:
`type` (always the default), `plan`, `related`.

## Ids

capcom never generates an id; the caller chooses a kebab slug of 1 to 4 words, at most 40
characters, unique across the whole tree including closed Issues and aliases. A personal
task has no natural id, so the hub makes one: the first three words of the title, lowercased
and reduced to `a-z0-9`, cut to 37 characters, with a numeric suffix (`-2`, `-3` ...) when
taken. The suffix counts as a word (verified: `buy-milk-and-eggs-2` is refused as 5 words),
hence three words, not four. A title with no usable word gets `task-<n>`. Recurring tasks and years of closed
tasks make collisions common, so the suffix path is the normal case, not an edge case.
