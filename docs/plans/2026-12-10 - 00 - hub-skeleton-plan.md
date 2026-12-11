# Hub skeleton: configuration, logging, network binding — plan

**Goal:** a runnable hub binary that loads a YAML config, logs through `log/slog`, binds only to
explicitly configured addresses, serves a health endpoint and shuts down cleanly on a signal.
No capcom, no apogee, no task data yet.
**Date:** 2026-12-10
**Status:** unexecuted
**sized for:** ~200k-context host
**base:** 33bc30c
**Closes:** hub-skeleton

**Sources:**
- `.capcom/issues/phase2-hub-service/hub-skeleton.md`
- Notes `d3-remote-via-tailscale`, `d7-tailnet-no-accounts`, `d5-single-go-binary`, `d22-hub-host-machine`, `product-name`, `baseline-dependencies` (`capcom know show <id>`)

**Ratified design calls** (owner, 2026-12-10):
- **Scope:** this plan covers `hub-skeleton` only; `data-repo-layout` waits for capcom's next tagged release, `map-personal-concepts` and `evaluate-tauri-mobile` are not in it.
- **Config format:** YAML, decoded with `go.yaml.in/yaml/v3` (the module capcom already uses), unknown keys rejected.
- **Binding:** the config lists `host:port` addresses; at least one is required, there is no default; the host must be an IP literal and never an unspecified address (`0.0.0.0`, `::`, empty host). Nothing names Tailscale.

**Standing requirements:**
- skills: coding-standards
- Keep the product name out of Go package names, API paths and config keys (Note `product-name`); it appears only in `cmd/doolittle` and the one constant naming the config directory.
- Never write into this repository's `.capcom/` from code or tests (Note `dev-vs-runtime-store`).
- Stdlib only apart from `go.yaml.in/yaml/v3`; pin it at the version capcom's `go.mod` requires at its latest tag, with `go.sum` committed.

**Out of scope:**
- Spaces, capcom store, model endpoint config (later issues extend the config struct).
- systemd unit and release builds (`hub-system-service`); REST task endpoints (`rest-api`).
- Authentication, TLS (`q12-mcp-protection`, `q14-tailnet-https`).

**Regression check (2026-12-10, 33bc30c):**
- 1: guard folded (IPv4-mapped unspecified host rejected; single YAML document required).
- 3: recast (listen addresses logged by item 2 only; README.md status and Roadmap lines reworded); guards folded (build to /dev/null; `-config` default resolved lazily).
- 3 (re-check): guards folded (bind-failure, SIGTERM and debug-level log tests; README rule replaces the two-site list, covering README.md:109 too).

## 1. Config package: load and validate the hub configuration — ✅ DONE (2026-12-11)

NOTES (2026-12-11): exported constant `DefaultLogLevel` ("info") beyond the plan's listed exports, so callers and tests share the default instead of repeating the literal.
NOTES (2026-12-11): unspecified-host check strips the IPv6 zone before unmapping (`addr.WithZone("").Unmap().IsUnspecified()`), so a zoned `[::%lo]:8080` is rejected too; TestLoad gains a case for it (verifier FIX).

**What:**
**Goal:** package `internal/config` loads a YAML file into a `Config` value, rejects unknown keys, and validates listen addresses and log level as the ratified binding call says; invalid input yields an error naming the offending key and value.
**Approach (assumed at the header base):**
- New package `internal/config` (no package exists yet). Exported: `type Config struct { Listen []string; Log Log }`, `type Log struct { Level string }`, `func Load(path string) (Config, error)`, `func DefaultPath() (string, error)`.
- YAML keys: `listen` (list of strings), `log.level` (`debug|info|warn|error`, default `info` when absent). Decode with `yaml.Decoder.KnownFields(true)`; an empty file is an error ("listen is required").
- Validation in one unexported `validate` func: each listen entry via `net.SplitHostPort`; host parsed with `net/netip.ParseAddr`; reject `IsUnspecified()`, reject empty host, reject port 0 or out of range; reject duplicates.
- `DefaultPath` = `os.UserConfigDir()` + `/doolittle/hub.yaml`; the directory name is one unexported constant.
- Add `go.yaml.in/yaml/v3` to `go.mod`/`go.sum` (`go get`), version read from capcom's `go.mod` at its latest tag.

**Regression guard.** Reject unspecified hosts with `addr.Unmap().IsUnspecified()`, so the IPv4-mapped form `[::ffff:0.0.0.0]:8080` (which `net.Listen` binds as `[::]`) is rejected too. After the first `Decode`, call `Decode` again and require `io.EOF`; otherwise return the error "config must be a single YAML document", so a typo'd key in a second document cannot load silently.
**Files:** `internal/config/config.go`, `internal/config/config_test.go`, `go.mod`, `go.sum`
**Read first:** `go.mod` — module github.com/airiclenz/doolittle, go 1.26 (no require block yet); `~/repos/capcom/go.mod@v0.18.0` — go.yaml.in/yaml/v3 v3.0.6;
`~/repos/capcom/cmd/agenteval/thresholds.go` — decoder.KnownFields(true); `.capcom/knowledge/product-name.md` — rule: keep a rename cheap
**Tests:** table-driven `TestLoad` over temp files: valid IPv4, valid IPv6 (`[fd7a:115c:a1e0::1]:8080`), loopback, missing `listen`, empty list, `0.0.0.0:8080`, `[::]:8080`, `:8080`, hostname (`localhost:8080`), port `0`, duplicate, unknown key, bad level, absent level → `info`, IPv4-mapped unspecified (`[::ffff:0.0.0.0]:8080`) rejected, two YAML documents (second carries an unknown key) rejected. `TestDefaultPath` ends with `doolittle/hub.yaml`.
**Acceptance:** `go build ./... && go vet ./internal/config/ && go test ./internal/config/`
**Commit:** `feat(config): load and validate the hub configuration`

## 2. Server package: listeners, health endpoint, graceful shutdown — ✅ DONE (2026-12-11)

NOTES (2026-12-11): added TestRunNoAddresses (Run rejects an empty address list) beyond the four planned tests; http.Server.ErrorLog routed through the slog logger at warn level so net/http's own errors do not bypass slog.

**What:**
**Goal:** package `internal/server` binds every configured address or none, serves `GET /health` returning `200` with JSON `{"status":"ok"}`, logs each request at debug level and each bound address at info level, and on context cancellation stops accepting, drains in-flight requests within a timeout and returns.
**Approach (assumed at the header base):**
- New package `internal/server`. Exported: `func Run(ctx context.Context, listen []string, log *slog.Logger) error`. It takes plain values, not `config.Config`, so it does not import `internal/config`.
- Open a `net.Listener` per address first; if any fails, close those already opened and return an error naming the address (all or none).
- One `http.Server` with an `http.ServeMux`; route `GET /health`; other methods on it get `405`; set `ReadHeaderTimeout`. Serve on every listener in its own goroutine; the first serve error other than `http.ErrServerClosed` cancels the rest.
- On `ctx.Done()`: `Shutdown` with a 10-second timeout context; return nil on a clean stop.
- Request logging as a small middleware wrapping the mux (method, path, status, duration).
**Files:** `internal/server/server.go`, `internal/server/server_test.go`
**Read first:** `go.mod` — go 1.26 (method-pattern ServeMux "GET /health" gives automatic 405); `.capcom/knowledge/design-decisions/d7-tailnet-no-accounts.md` — do not assume the network is the only gate;
`.capcom/knowledge/design-decisions/d3-remote-via-tailscale.md` — no Tailscale dependency
**Tests:** `TestRunServesHealth` (listen on `127.0.0.1:0`-style free port picked by the test, GET `/health`, assert status and body); `TestRunHealthWrongMethod` (`POST` → 405); `TestRunAllOrNone` (second address already taken → error, first port released afterwards); `TestRunShutdown` (cancel ctx → `Run` returns nil promptly). Use `slog.New(slog.NewTextHandler(io.Discard, nil))`.
**Acceptance:** `go vet ./internal/server/ && go test -race ./internal/server/`
**Commit:** `feat(server): bind configured addresses and serve a health endpoint`

## 3. Hub command: wire config, logger and server — ✅ DONE (2026-12-11)

NOTES (2026-12-11): beyond the plan, `-h` exits 0 (as flag.ExitOnError does) and a positional argument is a usage error (exit 2), so `doolittle hub.yaml` cannot silently fall back to the default path; TestRunBadFlag covers unknown flag, missing flag value and positional argument.
NOTES (2026-12-11): the log level is mapped with slog.Level.UnmarshalText rather than a second allow-list, so config.validLogLevels stays the one list; TestRunSigterm is deliberately not parallel because it signals the whole test process.

**What:**
Recast at the regression check (2026-12-10).
Depends on item 1. Depends on item 2.
**Goal:** `go run ./cmd/doolittle -config <file>` starts the hub with the file's settings, logs as text to stderr at the configured level, stops cleanly on SIGINT or SIGTERM with exit code 0, and exits non-zero with a one-line error on a missing or invalid config or a bind failure.
**Approach (assumed at the header base):**
- New `cmd/doolittle/main.go`: `main` calls `run(ctx, args []string, stderr io.Writer) int` so it is testable.
- Flag `-config` (default `""`; `config.DefaultPath()` is called only when it is empty); `flag.NewFlagSet` with `ContinueOnError`.
- `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`.
- Logger: `slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: ...})` mapped from `Config.Log.Level`; log the config path at start (item 2's server logs each bound address).
- Errors print as `doolittle: <error>` on stderr; exit 1 for runtime/config errors, 2 for flag errors.

**Regression guard.** The command logs the config path at start but not the listen addresses; item 2's server logs each bound address at info level, so each address is logged once. Item 3 also owns README.md: reword every line that says nothing is built or the project is design-only (find them with `grep -n -i 'design stage\|nothing is built\|no code' README.md`; at the base: the status note, the Roadmap line and the Contributing line) to say a hub skeleton exists but no task features yet, without install instructions.
Default `-config` to `""` and call `config.DefaultPath()` only when it is empty, so a given path works with `HOME` and `XDG_CONFIG_HOME` unset. Build with `-o /dev/null` in Acceptance, so no `doolittle` binary is left in the repo root (there is no `.gitignore`).
The Goal's signal, bind-failure and log-level promises each get a test: a held port (`net.Listen`) → 1 with one stderr line naming the address; `syscall.Kill(os.Getpid(), syscall.SIGTERM)` after `/health` returns 200 → 0; `log.level: debug` → a request log line in stderr, read after `run` returns.
**Files:** `cmd/doolittle/main.go`, `cmd/doolittle/main_test.go`, `README.md`
**Read first:** `README.md` — Status note, Roadmap, Contributing; `.capcom/issues/phase2-hub-service/hub-skeleton.md` — the issue this closes;
`.capcom/knowledge/product-name.md` — name only in cmd/doolittle; `.capcom/knowledge/design-decisions/d22-hub-host-machine.md` — systemd unit later (hub-system-service);
plan item 1 — config.Load, config.DefaultPath, Config.Log.Level; plan item 2 — server.Run(ctx, listen, log)
**Tests:** `TestRunMissingConfig` (non-existent path → 1, message names the path); `TestRunInvalidConfig` (`listen: ["0.0.0.0:1"]` → 1); `TestRunBadFlag` (→ 2); `TestRunConfigWithoutHome` (`-config` given, `HOME` and `XDG_CONFIG_HOME` set empty via `t.Setenv` → loads the given file, no `UserConfigDir` error); `TestRunStartsAndStops` (valid config on a free loopback port, poll `/health` until 200, cancel ctx, expect 0); `TestRunBindFailure` (the test holds the port with `net.Listen` → 1, exactly one stderr line naming the address); `TestRunSigterm` (after `/health` 200, `syscall.Kill(os.Getpid(), syscall.SIGTERM)` → 0); `TestRunDebugLevel` (`log.level: debug`, GET `/health`, cancel → stderr holds a request log line, read after `run` returns).
**Acceptance:** `go build -o /dev/null ./cmd/doolittle && go vet ./cmd/doolittle/ && go test -race ./cmd/doolittle/`
**Commit:** `feat(hub): add the hub command with config, logging and shutdown`
