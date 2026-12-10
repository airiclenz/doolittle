---
title: Degrade gracefully when the model server is unavailable
status: open
type: task
priority: 2
labels: [ai]
deps: [embed-apogee-engine]
created: 2026-12-10T12:20:36Z
---

Note `d10-works-without-ai`.

## Acceptance

- With the model server stopped or slow, every task operation still works and AI features report that they are unavailable.
