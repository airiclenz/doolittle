---
title: Archived plans still say unexecuted in their header
status: open
type: task
priority: 4
created: 2026-12-11T08:31:03Z
---

Both archived plans still have `**Status:** unexecuted` in their header (line 7), although both were executed and their issues are closed: `docs/plans/archived/2026-12-10 - 00 - hub-skeleton-plan.md` and `docs/plans/archived/2026-12-11 - 00 - task-core-plan.md`. Each closeout archives the plan without updating that line, so the next plan will repeat it unless the closeout step changes.

## Why

A reader of the archive is told the plan never ran.

## Acceptance

- Both archived plans' headers state they were executed, with the closeout commit
- The cause is found: whether /implement-plan's closeout is meant to update the Status line, and if so why it did not

## Log

- 2026-12-11 Airic Lenz: event-stream plan header set to executed (closeout 6ac57e8); the other archived plans still say unexecuted
