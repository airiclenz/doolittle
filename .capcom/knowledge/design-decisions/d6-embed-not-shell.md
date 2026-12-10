---
title: "D6: embed capcom and apogee as Go packages; do not shell out"
labels: [decision, working-assumption]
---

Working assumption. Import the apogee engine and capcom packages directly. Calling the
capcom CLI with `--json` is the fallback if its packages are not importable.
Open: `q5-capcom-go-packages` (answered by `spike-capcom-import`) and
`q6-apogee-embedding` (answered by `spike-apogee-embed`).
