---
title: "D21: the model is configurable with a local default; capture never waits for the AI; planning runs in the background"
labels: [decision, required, ai]
---

Required, decided by the owner on 2026-12-10. Answers `q11-assistant-model-latency`.

- **Model.** The hub's configuration names any OpenAI-compatible endpoint and model (apogee's
  `Config.Endpoint`, `Model`, `APIKey`). The default and the test target is the owner's local
  model, `local/Qwen4-35B-A3B-UD-IQ4_XS` on 2026-12-10 (35B MoE, 3B active, reasoning efforts
  `low`, `high`, `xhigh`, default `high`). A cloud endpoint works when configured but is never
  the default: personal tasks leave the machine only by the user's explicit choice.
- **Capture never waits for the AI.** Capture saves the raw text to the inbox at once
  (`d10-works-without-ai`, `d20-personal-concepts-mapping`); target under 300 ms. The AI's
  proposal (title, project, dates, priority) follows as a proposal to accept or reject
  (`d9-ai-proposes`), within about a minute and with no hard limit. The model server runs one
  session at a time (`building-blocks`), so a capture can queue behind a planning run.
- **Planning runs in the background.** The scheduler runs the daily plan before the day
  starts, at a configurable time, so it is ready when opened. An on-demand replan streams its
  answer and may take minutes.
- **Reasoning effort per job, configurable.** Defaults: `low` for capture parsing, `high` for
  triage and planning.

Latency is not measured yet: a probe on 2026-12-10 ran while the server was busy, and its
timings are not usable. `embed-apogee-engine` measures capture and planning with apogee's real
prompt and tools, and tunes the effort defaults.

Rejected: local-only endpoints (bars people without a GPU machine), capture waiting for the AI
with a timeout (slow whenever the server is busy), plans only on demand (a wait every morning).
