---
title: Implement the time fields where Q4 decides
status: done
type: task
priority: 2
labels: [data-model, maybe-capcom]
deps: [q4-time-fields-location, define-task-model]
created: 2026-12-10T12:20:36Z
closed: 2026-12-11T08:26:16Z
reason: task-core plan (6d8cdc9) plus moment-strict-rfc3339 fix (bf644f9)
---

Due date, start date and recurrence. If Q4 puts them in capcom's core, this work
belongs in the capcom repository: confirm with the owner before filing it there.

## Log

- 2026-12-10 Eric Esins: Q4 decided (Note d18-time-fields-ext): the fields go in capcom's extension key. Waits for capcom Issue extension-field.
- 2026-12-10 Airic Lenz: Note task-model proposes the formats: due/start as ISO 8601 date or RFC 3339 date-time, recur as an RFC 5545 RRULE; names due, start, recur inside the extension key. Confirm here.
- 2026-12-10 Airic Lenz: capcom extension-field is delivered: header key ext, string values only, store format 8 (commit 95f4bf2, not yet tagged). See Notes d18-time-fields-ext and task-model.
- 2026-12-10 Airic Lenz: Owner decided 2026-12-10: wait for capcom's next tagged release (after 0.18.0) and pin it; do not pin commit 95f4bf2.
- 2026-12-11 Airic Lenz: Unparked: capcom v0.19.0 is tagged and pinned (contains store.Init, 95f4bf2).
- 2026-12-11 Airic Lenz: Plan 2026-12-11 - 00 - task-core-plan (6d8cdc9) landed internal/timefield and due/start/recur in the ext map on create, read and update. Left open: ParseMoment uses Go's lenient time.RFC3339 parse and stores text outside strict RFC 3339 verbatim (a comma fraction, an offset of +24:00).
