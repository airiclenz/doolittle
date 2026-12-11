---
title: "D19: single-user first version, built on spaces: each space is one capcom data repository"
labels: [decision, required, scope, data-repo]
---

Required, decided by the owner on 2026-12-10. Answers `q15-multi-user`.

The first version serves one person and has no accounts or permissions (`d7-tailnet-no-accounts`).
The hub is still built so that shared lists or a household can come later without changing the
data layout:

- **A space is one capcom data repository** (`d14-personal-data-repo`): its own git repository
  with its own tasks and its own Notes (`d15-notes-as-memory`). Git shares a whole repository or
  nothing, so the repository is the sharing boundary. Never share part of a space.
- **The hub's configuration lists the spaces** it serves: at least one, each with an id and an
  absolute path, and several allowed (owner, 2026-12-11, replacing "exactly one"). Each is
  created on first run (`data-repo-layout`).
- **Every operation names a space and an actor** (`d8-one-operation-layer`). With one space and
  one person both are fixed, but they go through the operation layer, the REST API, the AI tools
  and MCP, so a second space or a second person changes no signature.

Not planned: other people, shared lists, a household. If they are wanted, they become extra space
repositories plus a person behind each device's credential, filed as their own issue. The model
server runs one AI session at a time (`building-blocks`), so several people would queue for the
assistant.

Rejected: strictly one store with no space concept (sharing would mean a layout migration later),
and multi-user with accounts and shared lists in the first version (scope the owner did not ask
for).
