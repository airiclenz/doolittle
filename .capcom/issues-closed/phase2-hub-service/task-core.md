---
title: "Task core: the operation layer backed by capcom, with tests"
status: done
type: task
priority: 2
labels: [hub]
deps: [define-task-model, q5-capcom-go-packages]
created: 2026-12-10T12:20:36Z
closed: 2026-12-11T08:26:16Z
reason: task-core plan (6d8cdc9) plus create-log-heading fix (2f32a72)
---

The single operation layer from the Note `d8-one-operation-layer`. Keep "who is
acting" explicit in every operation (Note `d7-tailnet-no-accounts`). Every operation
works without the AI (Note `d10-works-without-ai`).

## Log

- 2026-12-10 Eric Esins: Waits for capcom Issues public-write-api, explicit-log-author and concurrent-api-use (Note d17-capcom-public-api).
- 2026-12-10 Airic Lenz: Note task-model: the hub generates task ids (first three title words + numeric suffix; a suffix counts as one of capcom's 4 words) and writes a fixed close reason, since capcom requires one.
- 2026-12-10 Airic Lenz: capcom's store package is delivered (commit 95f4bf2, not yet tagged): public-write-api, explicit-log-author and concurrent-api-use are closed. Still to choose: pin a tagged release or that commit. See Notes d17-capcom-public-api and building-blocks.
- 2026-12-10 Airic Lenz: Owner decided 2026-12-10: wait for capcom's next tagged release (after 0.18.0) and pin it; do not pin commit 95f4bf2.
- 2026-12-10 Airic Lenz: Q13 decided (Note d23-concurrent-edits): the operation layer does per-field compare-and-set over the store's etag, re-reading on ConflictError.
- 2026-12-11 Airic Lenz: Unparked: capcom v0.19.0 is tagged and pinned (contains store.Init, 95f4bf2).
- 2026-12-11 Airic Lenz: Plan 2026-12-11 - 00 - task-core-plan (6d8cdc9) landed internal/task: reads, create with generated ids, per-field compare-and-set update, complete/drop/reopen/log, move/remove/dependencies, all with an explicit actor. Left open: Create does not refuse notes containing a '## Log' heading (only edits do), so that text would be hidden on read.
