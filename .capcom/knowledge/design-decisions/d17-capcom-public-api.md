---
title: "D17: the hub uses capcom through a public Go API that capcom will add; no CLI fallback"
labels: [decision, required]
---

Required, decided by the owner on 2026-12-10. Answers `q5-capcom-go-packages`.

capcom 0.18.0 has no importable Go package: all its code is under `internal/`, which Go
forbids other modules to import. The owner chose to add a public Go API to capcom rather than
have the hub run the capcom CLI with `--json`.

The work is filed in the capcom repository under its Issue `embed-as-datastore`:
`public-api-decision`, `public-read-api`, `explicit-log-author`, `public-write-api`,
`concurrent-api-use`, `report-external-changes` and `scale-benchmark`. capcom decides the
package path and the stability promise there (`public-api-decision`).

Until that API exists, doolittle code that needs capcom waits for it (`task-core`). Do not
build a CLI wrapper as a stop-gap.
