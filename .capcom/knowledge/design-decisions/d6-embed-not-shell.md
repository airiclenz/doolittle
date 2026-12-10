---
title: "D6: embed capcom and apogee as Go packages; do not shell out"
labels: [decision, required]
---

Decided by the owner on 2026-12-10, for both building blocks.

For apogee: import the engine's public package `github.com/airiclenz/apogee` and drive it in
process; do not run the `apogee` binary. `spike-apogee-embed` showed this works: an embedded
engine with a host-supplied tool set ran against the local model (log on
`q6-apogee-embedding`; API details in `building-blocks`). apogee is v0.x with no stability
promise, so pin its version.

For capcom: see `d17-capcom-public-api`. capcom gains a public Go API, and the CLI with
`--json` is not used as a fallback.
