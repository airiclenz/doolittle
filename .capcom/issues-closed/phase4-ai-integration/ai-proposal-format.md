---
title: "Proposal format: structured changes the user accepts or rejects"
status: done
type: task
priority: 2
labels: [ai]
deps: [ai-task-tools]
created: 2026-12-10T12:20:36Z
closed: 2026-12-11T12:46:45Z
reason: "resolved by plan \"2026-12-11 - 02 - ai-proposals-plan\" (archived 391fa3f), items 3-6: proposal format, store, accept with stale check, AI writes become proposals"
---

Note `d9-ai-proposes`. The UI shows each proposal and applies it only after the user accepts.

## Log

- 2026-12-10 Airic Lenz: Q13 decided (Note d23-concurrent-edits): a proposal carries the values the AI saw per field; on accept, overlapping parts are marked stale, never applied over a user edit.
