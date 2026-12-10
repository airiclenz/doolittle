---
title: "Q6: can the apogee engine be embedded with a custom tool set and no shell or file tools?"
status: done
type: task
priority: 1
labels: [decision-needed, apogee]
deps: [spike-apogee-embed]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T17:50:02Z
reason: Answered yes by spike-apogee-embed; owner confirmed D6 and D11 on 2026-12-10 (Notes d6-embed-not-shell, d11-task-tools-only).
---

Answered by `spike-apogee-embed`.

## Why

Required for D8 and D11 (Notes `d8-one-operation-layer`, `d11-task-tools-only`).

## Acceptance

- The Notes `d6-embed-not-shell` and `d11-task-tools-only` reflect the answer.

## Log

- 2026-12-10 Airic Lenz: Spike result 2026-12-10: yes. A Go program embedding apogee (local checkout, v0.38.1-13) with Config.Tools set to a registry holding one custom tool (add_task) and WorkspaceDir also set ran against local/Qwen4-35B-A3B-UD-IQ4_XS on apollo-II. The request on the wire (Inspector WireEvent) offered exactly one tool, add_task; ContextCost listed only that tool menu (73 tokens; no system prompt, since Config.SystemPrompt was empty). In Ask-Before the call went to the Approver with reason 'write', was allowed, and the task was recorded. Asked to list files and read go.mod, the model answered it has no file or shell access. Supports D6 (embed as a Go package) and D11 (task tools only, set by the host's registry).
