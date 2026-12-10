---
title: "Q13: how are concurrent edits from two clients handled?"
status: done
type: task
priority: 2
labels: [decision-needed, data-model]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T22:50:27Z
reason: "Decided 2026-12-10: per-field compare-and-set, 409 on a real conflict, stale AI proposal parts marked; see Note d23-concurrent-edits"
---

## Why

Even a single user has several devices.

## Acceptance

- The owner's decision is recorded as a Note below `design-decisions`.
