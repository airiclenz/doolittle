---
title: "D18: due date, start date and recurrence live in capcom's generic extension field, owned by this project"
labels: [decision, required, data-model]
---

Required, decided by the owner on 2026-12-10. Answers `q4-time-fields-location`.

capcom rejects any Issue header key it does not know. Instead of first-class time fields in
capcom, capcom gets one generic extension key, `ext`: a map it stores, validates
as YAML and writes back, but never interprets. This project owns the meaning of the fields
in it: due date, start date, recurrence, and later others.

Delivered by capcom Issue `extension-field` (capcom ADR 0023, store format 8, commit
`95f4bf2`): a flat map of string keys to string values, keys matching
`[a-z0-9][a-z0-9_-]*`, at most 64 keys and 1 KiB a value. capcom keeps a value as text, so
this project parses and validates its own values. A data repository must be at format 8;
a store created by this capcom version is. The limits are in Note `building-blocks`.

Rejected: first-class `due`, `start` and `recur` keys in capcom (capcom would own calendar and
recurrence logic no coding agent needs), and keeping the fields in the issue body (a person or
an agent can break them while editing).
