---
title: Verify the fields of capcom's issue header, and whether any time fields exist
status: done
type: task
priority: 1
labels: [verify, capcom]
created: 2026-12-10T12:20:36Z
closed: 2026-12-10T12:34:22Z
reason: Header keys checked against capcom 0.18.0 source and the file-format reference; listed in the Note building-blocks. No due, start or recurrence fields exist.
---

The brief read capcom's issue header from the README and found no time fields
(due date, start date, recurrence). Check it against the capcom source. The answer
feeds `q4-time-fields-location`.

## Acceptance

- The exact header fields are listed in the Note `building-blocks`, with any time-related field named.
