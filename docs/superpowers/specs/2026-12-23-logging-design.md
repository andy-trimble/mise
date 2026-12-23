# Structured logging for `mise serve`: design

Date: 2026-12-23
Status: approved (user: "Looks great.")

## Intent

`mise serve` runs on the homelab, where ClickStack now collects its output into ClickHouse. The current log says only `POST /made 303 1.2ms`: not what changed, whether the input was rejected, or which request an error belongs to. The user asked for better logs using Go's standard `log/slog`, then for "a full logging suite". Log volume isn't a concern.

Everything below is the builder's call unless marked as the user's.

## Goals

- **Kitchen events:** every inventory change made through the web app is one searchable event.
- **Troubleshooting:** every error has a level, its cause and the request it came from.
- **Database timing:** every database call made for a request can be seen, with its duration.

## Non-goals

- Metrics, traces, or any new dependency.
- Changing what the CLI commands print.
- Capturing changes made with `kubectl exec … mise made`. That output goes to the caller's terminal, not the pod's log. Those changes are still in `mise log`.
- Dashboards or alerts in HyperDX.

## Approaches

1. **Web layer only.** Smallest, but a slow or failed request doesn't show which database call was responsible.
2. **Web layer plus a logging wrapper around `Store` (chosen by the user).** Adds database timings under the same request ID, and `inventory/` stays free of logging.
3. **OpenTelemetry straight to ClickStack.** Real traces, but new dependencies, an ingestion key, and a second path beside collectors that already work.

## Design

### Output

- JSON on stdout, or `slog`'s text format when stdout is a terminal. `MISE_LOG_FORMAT=json|text` overrides that.
- `MISE_LOG_LEVEL=debug|info|warn|error`, default `info`.
- An unrecognized value for either logs a warning and uses the default, so a typo can't stop the app.
- ClickStack's gateway already turns JSON fields into log attributes and `level` into the severity (checked in its live config on 2026-12-23), so the collectors don't change.

### Events

| Message | Level | Fields beyond `request_id` |
|---|---|---|
| `starting` | info | version, Go version, address, database path, schema version |
| `schema upgraded` | info | from, to |
| `shutting down`, `stopped` | info | |
| `serve failed` | error | error (including failure to open the database) |
| `request` | see below | method, path, status, bytes, duration_ms, client_ip, user_agent |
| `inventory changed` | info | action, entry_id, description, delta (item → amount), warnings |
| `below zero` | warn | item, on_hand |
| `no change` | info | action, description (e.g. "already have thyme") |
| `change rejected` | warn | action, reason, input (the form values, shortened) |
| `action failed`, `page failed`, `health check failed` | error | error |
| `panic` | error | error, stack |
| `db call` | debug; error if it failed | op, duration_ms, error |

- **Request level:** error for 5xx, warn for a refused cross-site post, debug for `HEAD` (the homepage checks the site that way) and `/static/`, otherwise info.
- **Health probes:** successful ones log nothing, including their database calls. Failures log.
- **Expected outcomes aren't errors:** in `db call`, "not found" and "nothing to undo" stay at debug, as does a request the browser cancelled.
- **Undo** logs the delta it actually applied, which is the original reversed, and the ID of the entry it undid.
- Cookies are never logged.

### Request IDs

The server makes a short random ID for each request, returns it in `X-Request-ID`, and carries it in the context so every line, database calls included, has it. The "Something went wrong" message shows the ID, so it can be pasted into HyperDX. `client_ip` is the address Traefik adds in `X-Forwarded-For`, else the connection's; it is for reading logs only, never for access decisions.

### Code

- **`logging/` (new):** builds the logger from the settings, adds the request ID from the context, and holds the `Store` wrapper. Standard library only.
- **`web/`:** `NewHandler` takes a `*slog.Logger`. The request wrapper logs, and recovers panics into a 500.
- **`cmd/mise/serve.go`:** builds the logger, wraps the store, and sends `http.Server`'s own errors through it. For `serve`, a failure to open the database or listen is logged as `serve failed` instead of printed as plain text. Usage errors still print to stderr.
- **`inventory/`:** `Result` gains the items now below zero as data; today they exist only inside warning sentences. No logging.
- **`inventory/sqlite/`:** reports the schema version before and after opening. No logging.
- **`Dockerfile` and `image.yml`:** pass the release tag in as the version, because the image is built without `.git`. Local builds say `dev`.

### Homelab

After a mise release, `mise/deployment.yaml` gets the new image tag and `MISE_LOG_LEVEL=debug`, and its README a line on finding mise's logs. Pushing there deploys, so that is a separate step the user approves.

## Done when

- Tests check the fields and level of each event, that a request and its database calls share an ID, that healthy probes are silent, and that a panic gives a 500 and a log line.
- `gofmt -l .`, `go vet ./...` and `go test -race -count=1 ./...` pass.
- `README.md` documents the settings and events, and `CLAUDE.md` describes the `logging/` package.
- After deployment, a change made in the web app can be found in HyperDX by `action`, and its `request_id` finds the request and its database calls.
