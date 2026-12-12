---
title: Embed the apogee engine in the hub and connect it to the model server
status: done
type: task
priority: 2
labels: [ai, apogee]
deps: [q6-apogee-embedding, q11-assistant-model-latency, hub-skeleton]
created: 2026-12-10T12:20:36Z
closed: 2026-12-12T12:39:05Z
reason: Engine embedded by the ai-engine plan; latency probe run 2026-12-12 (capture 4.8s, plan 20-38s); effort defaults kept by the owner
---

## Log

- 2026-12-10 Airic Lenz: Findings from verify-apogee-engine-api and spike-apogee-embed (2026-12-10), for whoever builds this: (1) apogee sends no system prompt unless Config.SystemPrompt is set, so the hub must write its own (apogee.DefaultSystemPrompt() is the coding-agent prompt, not suitable). (2) Set Inspector: true and read WireEvent request payloads to assert in a test that the tool menu is exactly the hub's tools. (3) A write-capable custom tool reaches Config.Approver with reason 'write' in Ask-Before and Allow-Edits; Auto needs a Confiner. (4) apogee's scripted test model (internal/stubllm) is internal: the hub's tests need their own fake OpenAI-compatible server. (5) apogee go.mod needs go 1.26.11 (toolchain auto-switches); doolittle's go.mod says 1.26, so requiring apogee will raise it. (6) Endpoint is the server base URL without /v1. API details in Note building-blocks.
- 2026-12-10 Airic Lenz: The owner's model server serves one session at a time (Note building-blocks): the hub must run one apogee session at a time and queue AI requests, interactive and scheduled alike.
- 2026-12-10 Airic Lenz: Q11 decided (Note d21-assistant-model-latency): endpoint and model from config, local Qwen4-35B-A3B default; reasoning effort per job type (low capture, high triage/plan). Measure capture and planning latency here with apogee's real prompt and tools, with the model server free (no usable numbers yet).
- 2026-12-12 Airic Lenz: Latency probe run by the owner's go-ahead on 2026-12-12, model server free, model local/Qwen4-35B-A3B-UD-IQ4_XS. Run 1: plan (high) first output 5.1s, first answer 5.5s, total 37.8s (capture line lost). Run 2: capture (low) first output 0.24s, first answer 3.4s, total 4.8s; plan (high) first output 0.23s, first answer 13.7s, total 19.7s. Plan totals vary 20-40s (cold server and reasoning length). Owner kept the effort defaults low capture, high triage, high plan. Triage latency not measured by the probe.
