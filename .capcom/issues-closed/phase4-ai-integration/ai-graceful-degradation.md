---
title: Degrade gracefully when the model server is unavailable
status: done
type: task
priority: 2
labels: [ai]
deps: [embed-apogee-engine]
created: 2026-12-10T12:20:36Z
closed: 2026-12-11T09:35:17Z
reason: "Resolved by the ai-engine plan (2026-12-11 - 01 - ai-engine-plan, archived in e97029f), items 7-8: AI status and ErrUnavailable fail-fast, task operations proven to work while the model server hangs, hub starts and serves with the server down"
---

Note `d10-works-without-ai`.

## Acceptance

- With the model server stopped or slow, every task operation still works and AI features report that they are unavailable.
