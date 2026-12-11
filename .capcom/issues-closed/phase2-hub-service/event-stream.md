---
title: Event stream so clients see changes made elsewhere
status: done
type: task
priority: 2
labels: [hub, api]
deps: [task-core, q13-concurrent-edits]
created: 2026-12-10T12:20:36Z
closed: 2026-12-11T13:46:42Z
reason: "Resolved by plan '2026-12-11 - 03 - event-stream-plan' (archived in 5d1aeaf): SSE at GET /events with broker, replay, resync, heartbeat, task and proposal events. Known gap: no tests yet for the empty-etag read-back-failure path or one event per Update across conflict retries (need a fault-injecting store)."
---

The hub pushes every committed change to connected clients, so a view open on one device
refreshes when the task changes on another device or through the AI. This is the push half
of D23 (Note `d23-concurrent-edits`): per-field compare-and-set catches what the stream misses,
so a missed event costs freshness, never data.

Shape (transport decided in Note `d24-event-stream-sse`):

- `GET /events`, Server-Sent Events: one-way, plain HTTP, built-in reconnect with
  `Last-Event-ID`. Writes stay on REST (`rest-api`).
- Named event types, so later issues add their own (`reminder-scheduler` delivers reminders here):
  - `task`: space, task id, kind (`created`, `updated`, `closed`, `reopened`, `logged`,
    `removed`), new etag, names of the changed fields, actor. A move is `updated` with field
    `parent`, a dependency edit `updated` with field `deps`; `removed` carries no etag.
  - `proposal`: space, proposal id, kind (`created`, `accepted`, `rejected`, `dropped` when the
    pending cap pushes it out). A stale change shows in the `accepted` event's outcomes.
  - `resync`: the hub cannot say what changed (events lost, buffer overrun, hub restarted,
    or a change made outside the hub); the client reloads what it shows.
- Every event has an id that increases for the hub's lifetime. The hub keeps a bounded buffer
  of recent events for replay.
- Same access rules as the other routes (D7: tailnet, no accounts).

## Why

Without it a second device, or the same device after a background AI run, shows stale tasks
until reloaded, and every edit from a stale view ends in a D23 conflict the user must resolve.

## Acceptance

- Every successful write through the task core (create, update, complete, drop, reopen, log
  entry, move, remove, dependency edits, area and project writes) and every proposal created,
  accepted, rejected or dropped sends exactly one event to every connected client, after the write is committed.
- A failed or conflicting write sends nothing.
- A `task` event carries enough to refresh a stale view without guessing: space, id, new etag,
  changed field names, actor.
- A writer never waits on a client: a stalled or slow client cannot delay a write; a client
  that falls behind its buffer gets `resync` and is disconnected.
- Reconnecting with `Last-Event-ID` replays the missed events while they are still buffered,
  otherwise sends `resync` first.
- An idle stream sends a heartbeat at least every 30 s, so proxies and the tailnet keep it open.
- Hub shutdown ends open streams at once; they do not hold shutdown to `shutdownTimeout`.
- Tests under `-race` cover: two subscribers both receive a write; a stalled subscriber does not
  block writes; replay after reconnect; `resync` after a buffer overrun; no event on a conflict;
  shutdown with an open stream.

## Log

- 2026-12-10 Airic Lenz: Q13 decided (Note d23-concurrent-edits): push every change after its commit; clients' edits are per-field compare-and-set, so the stream need not be perfect but should carry enough (id, etag, changed fields) to refresh stale views.
- 2026-12-11 Airic Lenz: Acceptance drafted. Open for the owner: SSE (proposed: push-only, writes go over REST, reconnect built in) or WebSocket (two-way, needs its own reconnect and replay).
- 2026-12-11 Airic Lenz: Owner chose SSE (Note d24-event-stream-sse).
- 2026-12-11 Airic Lenz: Owner, 2026-12-11: proposal events now (created/accepted/rejected/dropped); move and dependency edits are 'updated', Remove is 'removed'.
