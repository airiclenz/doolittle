---
title: "Q18: how do remote and mobile clients reach the data and the AI?"
status: parked
type: task
priority: 1
labels: [decision-needed, deployment, security]
created: 2026-12-10T12:20:36Z
---

Tailscale is the working thesis (Note `d3-remote-via-tailscale`). Alternatives to evaluate:

- (a) another private network, such as plain WireGuard or a self-hosted mesh;
- (b) a tunnel to a public HTTPS endpoint, with authentication in the hub;
- (c) no remote access to the data at all: each device keeps a full copy and syncs
  it, for example through a git remote, and only AI requests go to the server.

Decide together with `q2-mobile-offline`.

## Why

Option (c) is a different architecture from D4 and would answer Q2 at the same time. Options (a) and (b) keep D4 and only change deployment and D7.

## Acceptance

- The owner's decision is recorded in the Note `d3-remote-via-tailscale`, and D4 and D7 are updated.
