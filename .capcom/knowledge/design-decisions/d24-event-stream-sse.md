---
title: "D24: the event stream is Server-Sent Events; writes stay on REST"
labels: [decision, required, api]
---

Required, decided by the owner on 2026-12-11, for `event-stream`.

- The hub pushes changes over Server-Sent Events at `GET /events`. The stream only pushes:
  every write goes over the REST API (`rest-api`).
- Reconnect uses the SSE `Last-Event-ID` header: event ids increase for the hub's lifetime, and
  the hub replays from a bounded buffer or sends `resync` when it cannot.
- Why: push is all clients need, it is plain HTTP served by the Go standard library, and
  browsers reconnect and resume by themselves.
- Cost: a non-browser client (a mobile app) implements reconnect and `Last-Event-ID` itself.

Rejected: WebSocket. Two-way traffic is not needed, a second write channel would duplicate
REST, and reconnect and replay would have to be built by hand, plus a dependency.
