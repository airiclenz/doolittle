---
title: Define the personal data repository layout and its creation on first run
status: done
type: task
priority: 2
labels: [data-repo]
deps: [verify-capcom-noncode-repo, q15-multi-user]
created: 2026-12-10T12:20:36Z
closed: 2026-12-11T07:26:42Z
reason: "Resolved by plan 2026-12-11 - 00 - task-core-plan (items 2-3, archived in 6d8cdc9): the hub opens or creates each configured space on start, a capcom data repository with the D20 statuses and the standing inbox Issue."
---

The dedicated repository from the Note `d14-personal-data-repo`. Its layout depends on whether several users are possible (Q15).

## Acceptance

- On first run the hub creates a valid, empty data repository in the defined layout.

## Log

- 2026-12-10 Airic Lenz: From verify-capcom-noncode-repo (2026-12-10): capcom init --merge-driver writes .gitattributes, but each clone must also set merge.capcom-log.name and merge.capcom-log.driver in its own git config (not versioned), so first-run creation and every device's clone must do it. Two devices changing the same header field still conflict; only Log entries merge automatically. The index lives in .git/capcom/index.db; no .gitignore needed; no AGENTS.md needed.
- 2026-12-10 Airic Lenz: Q15 decided (Note d19-spaces-single-user): the layout is one space = one capcom git repository; the hub config lists spaces and the first run creates the single one. Every operation names a space and an actor.
- 2026-12-10 Airic Lenz: Q8 decided (Note d20-personal-concepts-mapping): first run also writes the status set open, active, waiting, someday, done, dropped into config.yaml and creates the standing Issue inbox.
- 2026-12-10 Airic Lenz: Parked until capcom's next tagged release after 0.18.0: first-run creation needs store.Init, which is only in untagged commit 95f4bf2 (Note d17-capcom-public-api). Owner decision 2026-12-10.
- 2026-12-11 Airic Lenz: Unparked: capcom v0.19.0 is tagged and pinned (contains store.Init, 95f4bf2).
