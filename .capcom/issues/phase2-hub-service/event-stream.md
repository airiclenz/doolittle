---
title: Event stream so clients see changes made elsewhere
status: open
type: task
priority: 2
labels: [hub, api]
deps: [task-core, q13-concurrent-edits]
created: 2026-12-10T12:20:36Z
---

## Log

- 2026-12-10 Airic Lenz: Q13 decided (Note d23-concurrent-edits): push every change after its commit; clients' edits are per-field compare-and-set, so the stream need not be perfect but should carry enough (id, etag, changed fields) to refresh stale views.
