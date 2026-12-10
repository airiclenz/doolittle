---
title: "Before touching how tasks are stored: the personal task model, field by field onto capcom"
labels: [product, data-model, working-assumption]
---

Working assumption, drafted 2026-12-10 for Issue `define-task-model`; the owner may change any
row. Checked against capcom 0.18.0 (`docs/site/reference/file-format.md` and
`capcom <cmd> --help`). A task is one capcom Issue in the personal data repository
(`d14-personal-data-repo`), never in this repository (`dev-vs-runtime-store`).

## The fields

| Field | Stored as | Rules |
|-------|-----------|-------|
| id | the Issue id (file name) | See "Ids" below. Internal; the UI shows the title. |
| title | header `title` | Required. Editing it never changes the id. |
| notes | the Issue body (markdown) | Free text. capcom's `## Why` and `## Acceptance` sections are not used. |
| status | header `status` | Statuses come from the data repository's `config.yaml`; behaviour reads only the category (`todo`, `doing`, `waiting`, `done`, `dropped`). Start with capcom's default set. Inbox and someday are Q8's (`q8-personal-concepts-mapping`). |
| priority | header `priority` | 0 (most urgent) to 4, default 2. The words the UI shows for each level are the frontend's choice. |
| labels | header `labels` | Free tags. Q8 may reserve some, for example for areas. |
| due date | extension key, `due` | This project's field (`d18-time-fields-ext`). |
| start date | extension key, `start` | As due date. |
| recurrence | extension key, `recur` | As due date; its meaning is `implement-recurrence`'s. |
| parent | directory nesting | Moving a task under another is `capcom mv --parent`; its children move with it. |
| dependencies | header `deps` | A task is ready when every dependency is closed. |

The extension key's name and the values it allows are capcom's to decide (capcom Issue
`extension-field`); `due`, `start` and `recur` are this project's names inside it.
Proposed formats, to confirm in `implement-time-fields`: `due` and `start` as an ISO 8601
date (`2026-12-24`) or an RFC 3339 date-time with offset when a time of day matters;
`recur` as an RFC 5545 RRULE string (`FREQ=WEEKLY;BYDAY=MO`).

## capcom fields the model reads but does not edit

- `created`, `closed`: set by capcom. `closed` is the completion time.
- `reason`: capcom requires one on every close. Completing a task from the UI writes a fixed
  reason ("Completed"); a dropped task may carry the user's text.
- `aliases`: former ids, so old links from Notes or the AI still resolve.
- The Log: the task's history. Entries are attributed to the git author until capcom
  Issue `explicit-log-author` lands (`d7-tailnet-no-accounts` wants the actor explicit).
- The etag: available for conflict checks; how it is used is Q13's (`q13-concurrent-edits`).

Not used: `type` (always the default), `plan`, `related`, `standing`. Q8 may give
`standing` or `related` a meaning (for example a project that only groups tasks).

## Ids

capcom never generates an id; the caller chooses a kebab slug of 1 to 4 words, at most 40
characters, unique across the whole tree including closed Issues and aliases. A personal
task has no natural id, so the hub makes one: the first three words of the title, lowercased
and reduced to `a-z0-9`, cut to 37 characters, with a numeric suffix (`-2`, `-3` ...) when
taken. The suffix counts as a word (verified: `buy-milk-and-eggs-2` is refused as 5 words),
hence three words, not four. A title with no usable word gets `task-<n>`. Recurring tasks and years of closed
tasks make collisions common, so the suffix path is the normal case, not an edge case.
