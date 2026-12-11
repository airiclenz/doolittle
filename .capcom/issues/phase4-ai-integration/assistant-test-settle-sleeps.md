---
title: Assistant queue tests order arrivals with settle sleeps
status: open
type: bug
priority: 3
plan: 2026-12-11 - 01 - ai-engine-plan
created: 2026-12-11T09:34:20Z
---

internal/assistant/assistant_test.go:20 defines `settleTime = 150 * time.Millisecond`, and the queue tests sleep on it to order arrivals or to wait for something that must not happen (internal/assistant/assistant_test.go:32, :63 in TestAssistant_RunsJobsInArrivalOrder, :146, :173). On a loaded CI machine a Run may not have joined the queue within 150ms, so the tests may flake. There is also no goroutine-count leak check after Close. Deferred out of the ai-engine plan run (2026-12-11, item 4).

## Why

A flaky concurrency test erodes trust in the -race suite that guards the single-worker queue.

## Acceptance

- The arrival-order tests synchronise on an observable queue state (for example a test hook or queue length) instead of fixed sleeps
- A test checks that Close leaves no assistant goroutines running
