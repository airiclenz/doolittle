---
title: Verify the apogee engine's public Go API
status: done
type: task
priority: 1
labels: [verify, apogee]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T17:44:31Z
reason: Public API checked against apogee v0.38.1-13 source; findings in Note building-blocks. README holds; an injected Config.Tools is used verbatim (no built-ins), custom write tools are gated via the Approver in every mode but Auto+Unconfined, Auto needs a Confiner, stubllm is internal.
---

Check against the apogee source: tool registration, disabling built-in tools,
autonomy modes and streaming output. The brief's description comes from the README.

## Acceptance

- The Note `building-blocks` describes the public engine API as found, with differences from the README named.
