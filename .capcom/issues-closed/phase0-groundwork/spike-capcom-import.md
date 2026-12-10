---
title: "Spike: import capcom's Go packages and read and write an issue"
status: done
type: task
priority: 1
labels: [spike, capcom]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T12:34:22Z
reason: "Answered without a spike: every capcom package is under internal/ and cannot be imported (Note building-blocks). Superseded by capcom's public API work (Note d17-capcom-public-api)."
---

Write a small Go program outside this module's production code that imports capcom's
packages and reads and writes an issue in a throwaway store (never this repo's
`.capcom/`: Note `dev-vs-runtime-store`). Answers `q5-capcom-go-packages` and decides
between embedding and the CLI fallback (Note `d6-embed-not-shell`).

## Acceptance

- A note in `q5-capcom-go-packages` says whether the packages are importable and how stable their API looks.
