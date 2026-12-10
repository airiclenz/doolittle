---
title: "Hub skeleton: configuration, logging, network binding"
status: open
type: task
priority: 2
labels: [hub]
deps: [init-repository]
created: 2026-12-10T12:20:36Z
---

First version binds to the tailnet interface only (Note `d7-tailnet-no-accounts`), but
the binding must not depend on Tailscale specifically (Note `d3-remote-via-tailscale`).
