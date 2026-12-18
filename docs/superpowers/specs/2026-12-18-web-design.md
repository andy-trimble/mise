# Web frontend — design

Date: 2026-12-18
Status: approved (user: "Looks good."). Deploy target: a home k3s-style cluster of 4 Raspberry Pis, home network only.

## Intent

A small, good-looking web app for the daily side of `mise`, used from a phone in the kitchen. It is started with `mise serve`, and the end goal is to run it in a Kubernetes pod. It uses `inventory.Service` directly. The README has said since the start that the service was kept out of the CLI for this.

## Goals

1. **`mise serve`**, a new subcommand of the existing binary.
   - `--addr` sets the listen address, else `$MISE_ADDR`, else `127.0.0.1:8080`.
   - The database comes from `--db` / `$MISE_DB` as for every other command.
   - There is no login. Anyone who can reach the address can use the app. For phone use, run `mise serve --addr :8080` on the home network.
   - Logs go to stdout, one line per request.
   - On SIGINT or SIGTERM it stops taking new requests, finishes the ones in flight (up to 10 s), closes the database and exits 0.
2. **One page, `/`**, mobile-first, in this order:
   - **Summary:** the same facts as the CLI summary line, e.g. "3 batches to make · buy 1 onion, thyme", or "Nothing to make".
   - **Make next:** one card per step, numbered, with a state badge (ready, ready but leaves something below its minimum, short, waiting on step N, no batch recipe) and the same details as the CLI checklist. Ready steps get a **Made it** button. An optional yield field covers "got more or less than usual".
   - **Pantry:** products, vegetables and herbs with their amounts. Items below their minimum are marked. Each amount can be edited in place (`set`). Herbs are a have/out toggle.
   - **Cooked:** a button for each recipe.
   - **Shopping:** the `mise shopping` list. "Not counted" steps are listed the same way as in the CLI.
   - **Footer:** the last change from the log, with an **Undo** button that names what it will undo ("Undo: made beef stock").
3. **Actions** are plain HTML forms that POST, then redirect back to `/` (post/redirect/get). The result appears in a dismissable banner at the top: what changed, plus any warning such as "beef stock is now -2 cups". Errors appear the same way. Nothing needs JavaScript.
4. **Cross-site posts are refused.** Every POST checks that `Origin`, when the browser sends one, matches the host. This isn't a login. It stops a web page on some other site from making a browser on your network press Undo or Made it in the background. It costs a few lines and doesn't get in your way.
5. **Kubernetes readiness.**
   - `GET /healthz` returns 200 when the database answers a trivial query and 503 when it doesn't, so it can serve as both the liveness and the readiness probe.
   - A `Dockerfile`: a multi-stage, multi-arch build. The Go stage runs on the build machine (`--platform=$BUILDPLATFORM`) and cross-compiles with `CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH`, so `docker buildx build --platform linux/arm64` for the Pis needs no emulation. The final stage is `gcr.io/distroless/static`, running as non-root. `MISE_DB=/data/mise.db` and `MISE_ADDR=:8080` are set.
6. **Looks.**
   - A warm, quiet palette: cream and charcoal, with one accent (a brown like a reduced sauce). Light and dark follow `prefers-color-scheme`.
   - A system font stack. Numbers use tabular figures so amounts line up.
   - Generous touch targets (at least 44 px). The layout is one column, max 40 rem wide, centered on bigger screens.
   - It uses the same marks as the CLI (✓ ! ✗ ?) with the same color meanings: green for ready/have, amber for warning, red for short/out/below minimum.
   - One CSS file of roughly 200 lines, embedded in the binary with `go:embed`. No framework, no build step, no web fonts.

## Non-goals

- Setup in the browser (minimums, batch definitions, recipes). These stay in the CLI for now.
- Kubernetes manifests (Deployment, PVC, Service, Ingress). They come in a follow-up once the image works. The constraints they must respect are below.
- Login, accounts or tokens of any kind. Access is controlled by where the app listens: the home network, or whatever the cluster exposes. Login can be added later in `web/` as a wrapper around the handler, without changing the routes.
- TLS in the app itself. In a pod, the Ingress terminates TLS. On home Wi-Fi it's plain HTTP.
- JSON API, live updates, or offline support.
- New Go dependencies. Everything uses the standard library: `net/http`, `html/template` and `embed`.

## Constraints for the later Kubernetes deployment

- **One replica only,** with `strategy: Recreate`. SQLite allows a single writer, and WAL mode needs the file on a local filesystem. Use a `ReadWriteOnce` PVC mounted at `/data`, backed by **Ceph RBD** (block storage; the cluster has Ceph). RBD gives the pod its own disk with a normal filesystem, so WAL works, and the volume follows the pod to another Pi. Not CephFS, NFS or any other shared filesystem, because WAL's shared memory doesn't work across nodes.
- **Images are `linux/arm64`** for the Pis.
- **There's no login,** so the Service should stay inside the cluster or home network. Don't expose it on a public Ingress until login is added.
- **Probes:** `/healthz` for both liveness and readiness.
- **The CLI and the pod must not share the file over the network.** To use the CLI against the pod's data, `kubectl exec` into the pod. Copying the database out and back is unsafe while the server runs, for the same WAL reasons the README gives for `cp`.

## Design

### Packages

| Path | What's there |
|---|---|
| `web/` | `NewHandler(svc *inventory.Service) http.Handler`, with routes, templates and embedded static files. It contains no SQL and no flag parsing, and it's tested with `httptest` against a temp database. |
| `web/templates/` | `page.html`. |
| `web/static/` | `style.css`, plus an SVG favicon (a small pot). |
| `inventory/describe.go` | Step and summary wording, moved from `cmd/mise/status.go`. |
| `cmd/mise/serve.go` | Flag and env handling, `http.Server`, signal handling and graceful shutdown. |
| `Dockerfile` | The container image. |

`web` builds its own view model (`pageData`) from `Service.Status`, `inventory.Shopping`, `Service.Recipes` and `Service.Log(1)`. It reuses `inventory.FormatQty`, `DisplayName` and `ResolveName`.

**Shared step wording (changed during planning).** The make-next wording (`stepView`, `summaryLine` and their helpers in `cmd/mise/status.go`) is about 150 lines of subtle phrasing that has already needed fixes. It moves to `inventory/describe.go` as `DescribeStep(steps, i, items) StepText{Mark, State, Detail}` and `Summary(st Status) string`. These are plain English, with no color and no layout. The CLI keeps the color and the column layout, and the web page uses the same text in a card. CLI output does not change, and the existing tests move with the code.

### Routes

| Method & path | Does |
|---|---|
| `GET /` | The page. |
| `POST /made` | `product`, optional `yield` → `Service.Made` |
| `POST /cooked` | `recipe` → `Service.Cooked` |
| `POST /set` | `item`, `amount` → `Service.Set` |
| `POST /herb` | `herb`, `have=1\|0` → `Service.Have` / `Service.Out` |
| `POST /undo` | `Service.Undo` |
| `GET /healthz` | 200 or 503. |
| `GET /static/…` | Embedded files with a long cache lifetime. Asset URLs carry a content hash so a new image is never served stale CSS. |

The flash message after a POST travels in a short-lived cookie that is read once and then cleared. This keeps the URL clean and reloads harmless.

### Errors

- `ErrInvalid` and `ErrNotFound` from the service become a banner with the message, after the redirect back to `/`.
- A bad form value (for example a non-number amount) is reported the same way and never reaches the service.
- Any other error logs the details and shows "Something went wrong — check the server log", with a 500 status for non-redirect requests.

## Testing

- `web/` tests run the real handler over a temp SQLite database, in the same style as the CLI tests:
  - The page renders the summary, steps, pantry and shopping list.
  - Each action changes the inventory and shows its banner.
  - Undo undoes the last change.
  - A cross-origin POST is rejected.
  - `/healthz` returns 200, and 503 after the store is closed.
- In `cmd/mise`:
  - Flag and env precedence works.
  - A test starts the server on `127.0.0.1:0`, makes one request, and sends a cancel to check shutdown.
- CI is unchanged: gofmt, vet and `go test -race`. A `docker build` check can be added along with the manifests.

## Docs

- README: a "Web app" section covering `mise serve`, phone use on the LAN (with a note that there is no login), and the Docker image, plus a row for `web/` in the Development table.
- `CLAUDE.md`: a line about the `web` package.
- `mise help` lists `serve`.
