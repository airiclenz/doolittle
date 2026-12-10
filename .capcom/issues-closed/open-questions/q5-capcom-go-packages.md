---
title: "Q5: does capcom expose importable Go packages with a stable enough API?"
status: done
type: task
priority: 1
labels: [decision-needed, capcom]
deps: [spike-capcom-import]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T12:34:22Z
reason: "Owner decided 2026-12-10: capcom gains a public Go API, no CLI fallback. Recorded in Notes d17-capcom-public-api and d6-embed-not-shell; capcom Issues filed under embed-as-datastore."
---

Answered by `spike-capcom-import`.

## Why

Decides between embedding capcom and its CLI fallback (Note `d6-embed-not-shell`).

## Acceptance

- The Note `d6-embed-not-shell` states which way the hub talks to capcom.

## Log

- 2026-12-10 Eric Esins: Not importable: all capcom packages are under internal/. Stability question moves to capcom Issue public-api-decision.
