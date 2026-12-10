---
title: "Q7: which machine hosts the hub and the data repository?"
status: done
type: task
priority: 2
labels: [decision-needed, deployment]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T22:49:23Z
reason: "Decided 2026-12-10: small always-on Linux box separate from the model server, systemd unit in v1; see Note d22-hub-host-machine"
---

## Why

Affects deployment, service management and backup.

## Acceptance

- The owner's decision is recorded as a Note below `design-decisions`.
