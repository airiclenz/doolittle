---
title: Define the personal task model
status: done
type: task
priority: 2
labels: [data-model]
deps: [verify-capcom-header-fields]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T17:55:40Z
reason: Field mapping recorded as Note task-model (working assumption).
---

Fields: title, notes, status, priority, labels, due date, start date, recurrence, parent, dependencies.

## Acceptance

- The model is recorded as a Note, mapping each field to capcom's issue format or to this project's extension.

## Log

- 2026-12-10 Eric Esins: Due date, start date and recurrence map to capcom's extension key (Note d18-time-fields-ext); the other fields are capcom header keys (Note building-blocks).
