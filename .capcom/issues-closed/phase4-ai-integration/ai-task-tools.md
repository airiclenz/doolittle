---
title: Expose the operation layer to the AI engine as its only tools
status: done
type: task
priority: 2
labels: [ai]
deps: [embed-apogee-engine, task-core]
created: 2026-12-10T12:20:36Z
closed: 2026-12-11T09:35:17Z
reason: "Resolved by the ai-engine plan (2026-12-11 - 01 - ai-engine-plan, archived in e97029f), item 6: read and write task tools as apogee tools, per-kind tool catalogue via tasktools.Source, writes gated by the Approver"
---

Notes `d8-one-operation-layer` and `d11-task-tools-only`. The tool set is configurable, not hard-wired.

## Log

- 2026-12-10 Airic Lenz: From the apogee spike (2026-12-10): register task operations as apogee.Tool values in apogee.NewToolRegistry() and pass it as Config.Tools; apogee then adds no built-in tool. Tools that only read should implement ReadOnly() true so they run without approval; writes go through the Approver, which is where the hub turns a call into a proposal for the user (see Note building-blocks).
