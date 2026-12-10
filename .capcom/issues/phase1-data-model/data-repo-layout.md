---
title: Define the personal data repository layout and its creation on first run
status: open
type: task
priority: 2
labels: [data-repo]
deps: [verify-capcom-noncode-repo, q15-multi-user]
created: 2026-12-10T12:20:36Z
---

The dedicated repository from the Note `d14-personal-data-repo`. Its layout depends on whether several users are possible (Q15).

## Acceptance

- On first run the hub creates a valid, empty data repository in the defined layout.

## Log

- 2026-12-10 Airic Lenz: From verify-capcom-noncode-repo (2026-12-10): capcom init --merge-driver writes .gitattributes, but each clone must also set merge.capcom-log.name and merge.capcom-log.driver in its own git config (not versioned), so first-run creation and every device's clone must do it. Two devices changing the same header field still conflict; only Log entries merge automatically. The index lives in .git/capcom/index.db; no .gitignore needed; no AGENTS.md needed.
