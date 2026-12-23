# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

`mise` is a Go CLI that tracks homemade beef stock, espagnole, demi-glace, chicken stock, mirepoix vegetables and herbs against minimums, and recommends which batch to make next. User-facing behavior is documented in `README.md`.

## Commands

```
go build -o mise ./cmd/mise          # build
go test ./...                        # all tests
go test ./inventory -run TestPlan    # one package / one test
go vet ./...
gofmt -l .                           # must print nothing
```

CI (`.github/workflows/test.yml`) runs `gofmt -l .` (fails on any output), `go vet ./...` and `go test -race -count=1 ./...`. Run the same before calling work done.

To try the CLI without touching real data, point it at a scratch database: `go run ./cmd/mise --db /tmp/x.db status` (or set `MISE_DB`). The default is `~/.local/share/mise/mise.db`.

## Architecture

Three layers, with strict separation so a future web front end can reuse `inventory.Service`:

- **`inventory/`** — the domain. No SQL, no CLI code.
  - `types.go`: `Item` (kinds: product, ingredient, herb — herbs are on-hand 1 = have, 0 = out), `Qty`, `BatchDef`, `Recipe`, `LogEntry`, and sentinel errors `ErrNotFound`, `ErrInvalid`, `ErrNothingToUndo`.
  - `store.go`: the `Store` interface. `Apply`, `SetTo` and `UndoLast` must be atomic.
  - `service.go`: `Service` wraps a `Store` and is the entry point for any front end. It resolves names, validates input, applies deltas through the change log, and returns `Result` with warnings (e.g. an item going below zero).
  - `describe.go`: `DescribeStep` and `Summary`, the plain-English make-next wording. Both front ends use it; the CLI adds color and columns, the web puts it in cards. Change wording here, not in a front end.
  - `plan.go`: `Plan(items, defs)` is a **pure** function producing the ordered "make next" `[]Step`. It carries amounts forward step to step so shared inputs aren't double-counted, orders products inputs-first (beef → espagnole → demi), and classifies each step (`StepReady`, `StepReadyBelowMin`, `StepShort`, `StepBlocked`, `StepNoBatchDef`). Most behavioral logic lives here; test it in `plan_test.go` without a database.
  - `shopping.go`: derives the shopping list from the plan's steps.
  - `names.go`: `ResolveName` / `DisplayName` — aliases like `demi-glace`, `beef stock`, `onions` map to canonical names.
- **`inventory/sqlite/`** — `Store` implementation on `modernc.org/sqlite` (pure Go, no cgo). WAL mode and immediate transactions so a CLI and a server can share the file. Every inventory change is written to a `log` table with its deltas; undo replays the latest non-undone entry's deltas in reverse and marks it `undone`. Settings (minimums, batch defs, recipes) are not logged and not undoable.
- **`logging/`** — `log/slog` setup for `mise serve` (`New`), the request ID carried in the context, and `WrapStore`, a `Store` wrapper that logs and times each database call. `inventory/` itself never logs. A new `Store` method must be added to the wrapper too.
- **`web/`** — `NewHandler(svc, logger)` (a `*slog.Logger`), the app behind `mise serve`. One page (`templates/page.html`, `static/style.css`, embedded with `go:embed`) plus POST actions that redirect back to `/` with a one-shot flash cookie. No JS, no login; `http.CrossOriginProtection` refuses cross-site POSTs. `/healthz` is the k8s probe. `log.go` holds the request middleware (request ID, panic recovery) and the inventory-change events; the events are listed in `README.md`. Tests in `web_test.go` and `log_test.go` drive the handler over a temp SQLite database.
- **`cmd/mise/`** — argument parsing and output only. `main.go` has the usage text and the `commands` map; `run(args, stdout, stderr, getenv)` returns the exit code (2 = usage error via `errUsage`). Output color goes through the `painter` in `color.go` (on only for a TTY; off with `--no-color`/`NO_COLOR`). `status.go` renders the status view and make-next checklist. `serve.go` runs `web` with graceful shutdown on SIGINT/SIGTERM; `runContext` lets tests cancel it.

### Schema migrations

Schema version is SQLite's `PRAGMA user_version`. `migrations` in `inventory/sqlite/schema.go` has one entry per version (entry *i* moves version *i* → *i+1*), each applied in its own immediate transaction that re-reads the version first.

- To change the schema, **append** an entry. Never edit an existing one.
- Add an upgrade test in `inventory/sqlite/migrate_test.go` (like `TestStore_MigratesV1`): hand-build the previous version with data, `Open` it, and check nothing was lost.

### Tests

CLI tests are end-to-end through `run()` using the helper in `cmd/mise/helpers_test.go`: `c := newCLI(t)` gives a temp database; `c.ok(args...)` runs and fails on non-zero exit; `c.run(args...)` returns stdout, stderr and code.

### Deployment

`mise serve` is deployed from the `Dockerfile` (multi-arch, `CGO_ENABLED=0`) to a home Kubernetes cluster of Raspberry Pis, so images must build for `linux/arm64`. SQLite constrains the pod: one replica, `Recreate`, a Ceph RBD (block) PVC at `/data`, never CephFS/NFS. There's no login by design, so don't expose it publicly. Pushing a `v*` tag makes `.github/workflows/image.yml` publish `ghcr.io/andy-trimble/mise` (amd64 + arm64); the cluster's manifests are in the sibling `homelab` repo under `mise/`.

## Workflow conventions

Features are designed and planned before implementation: a design doc in `docs/superpowers/specs/YYYY-MM-DD-<topic>-design.md` and an implementation plan in `docs/superpowers/plans/YYYY-MM-DD-<topic>.md`. Read the relevant spec when changing an existing feature (espagnole, herbs, status layout). When behavior changes, update `README.md` — it is the user documentation.
