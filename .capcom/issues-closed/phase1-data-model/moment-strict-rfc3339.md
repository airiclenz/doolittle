---
title: ParseMoment accepts text outside strict RFC 3339
status: done
type: bug
priority: 2
created: 2026-12-11T07:25:41Z
closed: 2026-12-11T08:26:16Z
reason: "ParseMoment checks the strict RFC 3339 shape after time.Parse: comma fraction, offset hour >=24, offset minute >=60 and one-digit hour refused with ErrInvalid; tests in internal/timefield (bf644f9)"
---

ParseMoment (internal/timefield/timefield.go:89) uses Go's lenient time.Parse(time.RFC3339, ...) (internal/timefield/timefield.go:98), so it accepts text outside strict RFC 3339 and stores it verbatim: a comma fraction ("2026-12-24T10:00:00,5Z") and an offset of +24:00.

## Why

The ext values due and start promise RFC 3339 (Note task-model); other readers of the data repository may refuse the stored text.

## Acceptance

- ParseMoment refuses a comma fraction and an offset hour outside 00-23 with an error wrapping ErrInvalid
- Tests in internal/timefield cover both refusals
