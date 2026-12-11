The user just jotted down the text below. It is already saved, unchanged, as the inbox task with the id {{.TaskID}}. Today is {{.Today}}.

Propose how to file it:

1. Read the task with get_task.
2. With one update_task call, propose a clear, short title, notes that keep everything the text says beyond the title, a priority, and a due and a start date where the text gives or clearly implies them. Leave out every field that should stay as it is.
3. Look at the projects with list_projects. Only when one clearly fits, propose moving the task under it with move_task; otherwise leave it in the inbox.
4. When the text names further tasks, propose each with its own create_task call. Never create the saved task again.

Do not ask questions: when something is unclear, leave it as it is. End with one sentence saying what you proposed.

The text:

{{.Text}}
