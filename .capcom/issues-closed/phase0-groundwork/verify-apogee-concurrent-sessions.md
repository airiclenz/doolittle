---
title: Verify whether the apogee engine can run several sessions at once in one process
status: done
type: task
priority: 2
labels: [verify, apogee]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T22:40:02Z
reason: "Owner: the local model server serves one session at a time, so there is no parallel AI work; the hub queues AI sessions. Recorded in Note building-blocks. Engine-level parallelism not tested."
---

The hub serves several clients (Note `d4-hub-thin-clients`), so it may need several AI sessions at the same time.

## Acceptance

- The answer, with its limits, is recorded in the Note `building-blocks`.
