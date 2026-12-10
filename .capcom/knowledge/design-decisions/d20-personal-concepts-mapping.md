---
title: "D20: areas are standing top Issues, projects carry the label project, the inbox is a standing Issue, someday is a status"
labels: [decision, required, data-model]
---

Required, decided by the owner on 2026-12-10. Answers `q8-personal-concepts-mapping`.
It applies to each space (`d19-spaces-single-user`) and refines `task-model`.

| Concept | Stored as | Behaviour |
|---------|-----------|-----------|
| Area | a **standing** Issue at the top of the tree (`standing: true`) | Groups projects and tasks; never ready, never closed. A task is in at most one area. Retiring an area is `--no-standing`, then drop. |
| Project | a normal Issue with the reserved label **`project`**, usually directly under an area | Closing it completes the project; capcom keeps it unready while any task under it is open. An empty project is still a project; a task with subtasks but no label stays a task. |
| Inbox | one **standing** Issue with the id **`inbox`**, at the top | Capture (UI and `ai-natural-capture`) creates tasks under it; triage (`ai-inbox-triage`) moves them out with `Move`. A task is in the inbox exactly when its parent is `inbox`. |
| Someday | the status **`someday`**, category `waiting` | The task keeps its area and project and drops out of ready. |

The top level of the tree holds the areas, `inbox`, and any project or task that belongs to no
area. Top level is not the inbox.

The statuses of a new data repository's `config.yaml`, in this order:
`open: todo`, `active: doing`, `waiting: waiting`, `someday: waiting`, `done: done`,
`dropped: dropped`. `waiting` (waiting on someone else) replaces capcom's default `parked`.
Behaviour reads the category; the UI tells `waiting` and `someday` apart by the status name.

Rejected: areas as labels (no single place in the tree, typos create areas), projects as "any
Issue with children" (an empty project looks like a task), inbox as the top level (every task
would need an area), someday as a standing Issue (the task loses its area while there).
