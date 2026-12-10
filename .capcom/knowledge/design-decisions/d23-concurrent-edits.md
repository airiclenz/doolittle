---
title: "D23: concurrent edits are checked per field: each change carries the value it replaces"
labels: [decision, required, data-model, api]
---

Required, decided by the owner on 2026-12-10. Answers `q13-concurrent-edits`.

The hub is the only writer of its data repositories (`d14-personal-data-repo`), so a conflict
comes from two clients, or a client and the AI, editing one task from stale views.

- **Per-field compare-and-set.** An edit sends only the fields it changes, each as a pair
  (the value the client saw, the new value). The hub applies a field when its stored value still
  equals the value the client saw. The store's etag covers the whole file: the hub reads the
  task, checks the fields, writes with that etag as if-match, and on a `*ConflictError` reads
  and checks again. So edits to different fields of one task both land.
- **A real conflict** (the same field changed meanwhile) applies nothing of that edit and
  answers 409 with the current task; the UI shows it and the user chooses. The notes (the
  Issue body) count as one field. Labels and deps count as one field each.
- **AI proposals** (`d9-ai-proposes`) carry the values the AI saw, in the same form. On accept,
  the parts that do not overlap a later edit apply; an overlapping part is marked stale, shown
  with the current value, and the user may ask the AI to redo it. A proposal is never applied
  over the user's edit.
- The event stream (`event-stream`) pushes every change after its commit, so stale views are
  rare; this check is for the cases it misses (a tab that was offline, an old proposal).

Rejected: a whole-task etag check (editing the title on one device rejects a priority change on
another) and last writer wins (a stale tab silently overwrites a newer edit).
