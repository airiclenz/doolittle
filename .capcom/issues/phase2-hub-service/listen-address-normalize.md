---
title: Duplicate-listen check misses IPv4-mapped addresses
status: open
type: bug
priority: 3
created: 2026-12-11T08:31:03Z
---

internal/config validate (internal/config/config.go, the `seen` map over `config.Listen`) keys duplicates by the netip.AddrPort that parseListenAddress returns, which is not unmapped. So `127.0.0.1:8080` and `[::ffff:127.0.0.1]:8080` both pass the check, although they name the same socket. Found during the hub-skeleton run (2026-12-10) and recorded in the archived task-core plan's notes.

## Why

The config loads without error and the hub then fails at bind time with a less clear message; impact is minor.

## Acceptance

- Two listen entries that differ only by IPv4-mapped form are refused at config load as a duplicate address
- A test in internal/config covers it
