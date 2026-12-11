---
title: Create accepts notes holding a Log heading
status: done
type: bug
priority: 2
created: 2026-12-11T07:25:41Z
closed: 2026-12-11T08:23:59Z
reason: Create now shares Update's Log-heading check (validateNotes) and refuses with ErrInvalid before writing; tests in internal/task/create_test.go (2f32a72)
---

Service.Create (internal/task/create.go:54) passes spec.Notes to the store as the body unchecked (internal/task/create.go:80), so notes holding a `## Log` line outside a fenced code block (internal/task/task.go:238) are stored, and on read splitLog treats that line as the Log section: the text after it is hidden from the task's notes. Update already refuses such notes (internal/task/update.go:140).

## Why

Text the user wrote disappears from the notes on the next read, with no error at create time.

## Acceptance

- Create refuses notes holding a "## Log" line outside a fenced code block with an error wrapping ErrInvalid, as Update does
- A test in internal/task covers the refusal
