---
title: Test task events on read-back failure and Update retries
status: open
type: task
priority: 3
labels: [test]
created: 2026-12-11T13:46:21Z
---

Two paths of the task events added for `event-stream` ship without a test, because neither can be triggered without a store that injects faults:

- Read-back failure after a committed write: the writer still publishes, with an empty etag so a client refetches (internal/task/update.go:316, internal/task/concepts.go:146, internal/task/concepts.go:228, internal/task/lifecycle.go:87, internal/task/lifecycle.go:118, internal/task/lifecycle.go:150, internal/task/structure.go:44, internal/task/structure.go:157; the etag contract is documented at internal/task/events.go:54).
- One event per Update across conflict retries: `updateOnce` publishes only after its one committed write, and a store.ErrConflict attempt publishes nothing (internal/task/update.go:124, internal/task/update.go:290).

## Why

An untested path can break silently: a lost or duplicated event costs clients freshness or a spurious refetch.

## Acceptance

- A test makes the read-back after a committed write fail and sees one event published with an empty etag
- A test makes Update lose its compare-and-set at least once before it lands and sees exactly one EventUpdated published
