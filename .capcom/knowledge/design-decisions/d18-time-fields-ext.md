---
title: "D18: due date, start date and recurrence live in capcom's generic extension field, owned by this project"
labels: [decision, required, data-model]
---

Required, decided by the owner on 2026-12-10. Answers `q4-time-fields-location`.

capcom rejects any Issue header key it does not know. Instead of first-class time fields in
capcom, capcom gets one generic extension key (working name `ext`): a map it stores, validates
as YAML and writes back, but never interprets. This project owns the meaning of the fields
in it: due date, start date, recurrence, and later others.

The capcom work is its Issue `extension-field` (under `embed-as-datastore`); capcom decides the
key name and the allowed values there. `implement-time-fields` waits for it.

Rejected: first-class `due`, `start` and `recur` keys in capcom (capcom would own calendar and
recurrence logic no coding agent needs), and keeping the fields in the issue body (a person or
an agent can break them while editing).
