---
title: "Q4: do due date, start date and recurrence live in capcom's core or in this project?"
status: done
type: task
priority: 1
labels: [decision-needed, data-model, capcom]
deps: [verify-capcom-header-fields]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T12:34:22Z
reason: "Owner decided 2026-12-10: a generic extension key in capcom, fields owned by this project. Recorded in Note d18-time-fields-ext; capcom Issue extension-field filed."
---

capcom's issue header, as read in its README, has no time fields. The choice is between adding them to capcom's core model and an extension layer owned by this project.

## Why

Decides whether phase 1 work happens in the capcom repository or here.

## Acceptance

- The owner's decision is recorded as a Note below `design-decisions`.
