---
title: Verify that a capcom store can live in a repository that is not a code project
status: done
type: task
priority: 1
labels: [verify, capcom]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T17:51:39Z
reason: capcom 0.18.0 works in a code-free git repository with no limits found; details, including the per-clone merge-driver config, in Note building-blocks.
---

The personal data repository (Note `d14-personal-data-repo`) holds only tasks and Notes, no code. Check that capcom works there (init, hooks it does not need, AGENTS.md handling).

## Acceptance

- The result is recorded in the Note `building-blocks`, with any limits named.

## Log

- 2026-12-10 Eric Esins: Quick throwaway test passed: init created only .capcom/config.yaml; create and check worked with no AGENTS.md. Still to check: hooks, capcom agents, prime and the merge driver in such a repo.
