---
title: Expose the operation layer to the AI engine as its only tools
status: open
type: task
priority: 2
labels: [ai]
deps: [embed-apogee-engine, task-core]
created: 2026-12-10T12:20:36Z
---

Notes `d8-one-operation-layer` and `d11-task-tools-only`. The tool set is configurable, not hard-wired.

## Log

- 2026-12-10 Airic Lenz: From the apogee spike (2026-12-10): register task operations as apogee.Tool values in apogee.NewToolRegistry() and pass it as Config.Tools; apogee then adds no built-in tool. Tools that only read should implement ReadOnly() true so they run without approval; writes go through the Approver, which is where the hub turns a call into a proposal for the user (see Note building-blocks).
