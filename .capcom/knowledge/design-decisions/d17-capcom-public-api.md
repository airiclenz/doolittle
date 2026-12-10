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

Delivered 2026-12-10: all of that work is closed, at capcom commit `95f4bf2`, which no
tagged release holds yet. The package is `github.com/airiclenz/capcom/store`, marked
experimental until a v1, with every breaking change listed in capcom's CHANGELOG under
"Go API (breaking):". What it offers is in Note `building-blocks`. Pin a capcom version in
`go.mod` and read that CHANGELOG entry before raising it. The owner decided on 2026-12-10 to
pin a tagged release, not a commit: doolittle adds capcom to `go.mod` only once the release
after 0.18.0 is tagged.

Do not build a CLI wrapper, not even as a stop-gap.
