---
title: "D14: personal tasks live in their own git repository in capcom's format"
labels: [decision, working-assumption]
---

Working assumption. Tasks live in a dedicated git repository in capcom's format, never in
this one (`dev-vs-runtime-store`). The hub commits after each change, which gives history
and undo. Each such repository is one space (`d19-spaces-single-user`), and the hub configuration
lists at least one.


## Commits and backup

Decided by the owner on 2026-12-10, answering `q9-data-repo-commits` (required):

- **One commit per operation**, made right after the write. An accepted AI proposal applied as
  one batch (the store's `Apply`) is one commit. The message names the operation and the actor
  (user, AI, scheduler, MCP client). The store's `Create`, `Update` and `CloseIssue` record no
  author (`task-model`), so the commit is where the actor is kept. Undo reverts one commit.
- **Backup remote: optional and push-only.** The hub's configuration may name a git remote per
  space. The hub pushes in the background after commits, debounced and retried; a failed push
  never blocks or fails a write and shows in the hub's status. The hub never pulls: it is the
  only writer of its data repositories. With no remote, backing up is the host machine's job.

Rejected: batched or debounced commits (operations of different actors share a commit, undo is
coarser); a required remote (an extra setup step for every install).
