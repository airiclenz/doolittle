---
title: "Hub skeleton: configuration, logging, network binding"
status: done
type: task
priority: 2
labels: [hub]
deps: [init-repository]
created: 2026-12-10T12:20:36Z
closed: 2026-12-11T05:35:15Z
reason: "Resolved by plan 2026-12-10 - 00 - hub-skeleton-plan (archived at 8eba72f): hub binary loads YAML config, logs via slog, binds only explicit IP host:port addresses (no Tailscale dependency), serves /health, shuts down cleanly."
---

First version binds to the tailnet interface only (Note `d7-tailnet-no-accounts`), but
the binding must not depend on Tailscale specifically (Note `d3-remote-via-tailscale`).
