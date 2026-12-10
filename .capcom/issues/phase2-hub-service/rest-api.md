---
title: REST API for all task operations
status: open
type: task
priority: 2
labels: [hub, api]
deps: [task-core, hub-skeleton]
created: 2026-12-10T12:20:36Z
---

## Log

- 2026-12-10 Airic Lenz: Q13 decided (Note d23-concurrent-edits): edit requests carry only changed fields as (seen value, new value) pairs; 409 with the current task when a field changed meanwhile.
