---
title: Set up the Go module and the README
status: open
type: task
priority: 1
created: 2026-12-10T12:20:36Z
---

The repository has a LICENSE (MIT, from the GitHub repository) but no Go module and
no README. The module path and binary name use doolittle provisionally: the name is
not final (Note `product-name`).

## Acceptance

- A Go module exists, with a module path chosen so that a rename stays cheap.
- A README, derived from the Notes `product` and `target-architecture`, says what the project is and its status.

## Log

- 2026-12-10 Eric Esins: README.md drafted (design-stage, human facing). Go module still missing.
