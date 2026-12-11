---
title: TestRunDebugLevel can time out waiting for /health
status: open
type: bug
priority: 3
labels: [test]
created: 2026-12-11T12:54:08Z
---

cmd/doolittle/main_test.go:152 TestRunDebugLevel failed once in a full `go test ./...` run on 2026-12-11 ("hub on 127.0.0.1:<port> did not answer /health within 5s") and passed on every rerun, with and without the change under test. Suspected causes, unconfirmed: a parallel test in the same package sends SIGTERM to its own process (os.Getpid()), which every hub started in that process can also receive; or freeAddress frees the port before the hub binds it, and something else takes it.

## Why

A flaky test in the default suite trains people to ignore red runs.

## Acceptance

- The cause is found and fixed, or the hubs no longer share process-wide signals with parallel tests
- `go test -count=50 ./cmd/doolittle/` passes
