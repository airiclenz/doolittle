---
title: "Q11: which model runs the assistant, and what latency is acceptable for capture and planning?"
status: done
type: task
priority: 2
labels: [decision-needed, ai]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T22:48:50Z
reason: "Decided 2026-12-10: configurable model with local default, capture never waits, planning precomputed, effort per job; see Note d21-assistant-model-latency"
---

## Why

Shapes how much the AI does inline versus in the background.

## Acceptance

- The owner's decision is recorded as a Note below `design-decisions`.

## Log

- 2026-12-10 Airic Lenz: Data point 2026-12-10: the apogee spike ran a capture-style prompt (add one task, refuse file access) correctly on local/Qwen4-35B-A3B-UD-IQ4_XS (35B MoE, 3B active, thinking on by default). Latency was not measured.
