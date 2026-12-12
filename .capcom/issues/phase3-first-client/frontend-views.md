---
title: "Frontend views: inbox, today, upcoming, project, single task"
status: open
type: task
priority: 2
labels: [frontend]
deps: [frontend-setup, rest-api, map-personal-concepts]
created: 2026-12-10T12:20:36Z
---

## Log

- 2026-12-11 Airic Lenz: rest-api plan (2026-12-11) exposes only the existing reads: task.Summary (tree, ready, search) carries no due/start and the task core has no list-by-date query. Today/upcoming views need one or the other; owner decided this belongs to frontend-views, not rest-api.
