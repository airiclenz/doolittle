---
title: "D6: embed capcom and apogee as Go packages; do not shell out"
labels: [decision, working-assumption]
---

Working assumption for apogee. Import the apogee engine directly; this stays open
until `spike-apogee-embed` answers `q6-apogee-embedding`.

For capcom this is now decided: see `d17-capcom-public-api`. capcom gains a public Go API, and
the CLI with `--json` is not used as a fallback.
