Sort the inbox. These are the open tasks in it, one per line as its id and title:

{{range .Tasks}}- {{.ID}}: {{.Title}}
{{end}}
For each of them:

1. Read the task with get_task.
2. Look at the projects and areas with list_projects. When one clearly fits the task, propose moving the task under it with move_task.
3. When the task states its priority, its due date or its start date, propose that with one update_task call. Leave out every field it does not state.

Leave a task you cannot place untouched: it stays in the inbox. Never create tasks. Do not ask questions. End with one sentence saying what you proposed.
