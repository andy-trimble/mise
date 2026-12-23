# mise

[![test](https://github.com/andy-trimble/mise/actions/workflows/test.yml/badge.svg)](https://github.com/andy-trimble/mise/actions/workflows/test.yml)

A command-line tool for keeping homemade beef stock, chicken stock and
demi-glace on hand, including the espagnole made on the way to demi-glace.
It tracks how much of each you have against a minimum, counts the onions,
carrots and celery your batches use, keeps track of whether you have parsley
and thyme, and tells you which batch to make next and whether you have what
it needs.

## Install

```
go install github.com/andy-trimble/mise/cmd/mise@latest
```

That puts `mise` in `$(go env GOPATH)/bin`. Or build from a checkout:

```
go build -o mise ./cmd/mise
mv mise ~/.local/bin/      # or anywhere on your PATH
```

Data lives in `~/.local/share/mise/mise.db`. Override it with `--db PATH`
(before the command) or the `MISE_DB` environment variable. `mise help`
lists every command.

## One-time setup

Use your own numbers. These are examples.

**1. Tell it what a batch makes and uses.**

```
mise batch set beef      --yield 16 --input onion=2 --input carrot=2 --input celery=2
mise batch set chicken   --yield 16 --input onion=2 --input carrot=2 --input celery=2
mise batch set espagnole --yield 12 --input beef=8 --input onion=1 --input carrot=1 --input celery=1
mise batch set demi      --yield 32 --input espagnole=8 --input beef=8
```

- Stock and espagnole are counted in cups, demi-glace in tablespoons, and vegetables as a count.
- The chain is beef stock → espagnole → demi-glace, each made on its own day. Each batch lists only what that day's cooking uses: espagnole uses beef stock and vegetables, demi-glace uses espagnole and beef stock.
- Chicken stock is separate. It only shares the vegetables.
- To check one batch, run `mise batch show beef`. `mise batch list` shows them all.

**2. Set your minimums.**

```
mise min beef 8
mise min chicken 8
mise min demi 4
```

Espagnole doesn't need a minimum. It's suggested whenever demi-glace needs
it. You can still set one with `mise min espagnole N`.

**3. Add your recipes.**

```
mise recipe add "french onion" --stock beef
mise recipe add risotto --stock chicken
```

- Each recipe defaults to 2 cups of stock and 1 tbsp of demi-glace. Change them with `--cups` and `--demi`.
- Use quotes for names with spaces.
- `mise recipe list` shows your recipes and `mise recipe remove <name>` deletes one.

**4. Count what you have now.**

```
mise set beef 6
mise set chicken 14
mise set demi 3
mise set onion 6
mise set carrot 6
mise set celery 6
mise have parsley
mise have thyme
```

## Day to day

| When you… | Run |
|---|---|
| want to know what to make | `mise status` |
| are going to the store | `mise shopping` |
| finish a batch | `mise made beef` (or `espagnole`, `demi`, `chicken`) |
| get more or less than usual | `mise made beef --yield 12` |
| cook a recipe | `mise cooked risotto` |
| buy vegetables | `mise add onion 3` |
| use some outside a recipe | `mise add carrot -2` |
| buy a bunch of an herb | `mise have thyme` |
| use up an herb | `mise out thyme` |
| count the freezer and it's off | `mise set chicken 10` |
| made a mistake | `mise undo` |
| want to see history | `mise log` (or `mise log -n 5`) |

`made` with `--yield` only changes how much the batch made. It still takes
off the usual vegetables, because the yield only varies with how much water
went in.

## Reading `status`

```
4 batches to make · nothing to buy

PRODUCT         ON HAND   MIN
beef stock      6 cups    8      ▼ below minimum
espagnole       0 cups    —
demi-glace      3 tbsp    4      ▼ below minimum
chicken stock   14 cups   8

VEGETABLES      ON HAND
onion           6
carrot          6
celery          6

HERBS
parsley         have
thyme           have

MAKE NEXT
1 ✓ Beef stock ×2      ready
    uses 4 onions, 4 carrots, 4 celery
2 ✓ Espagnole          ready after 1
    uses 8 cups beef stock, 1 onion, 1 carrot, 1 celery
3 ✓ Demi-glace         ready after 1 and 2
    uses 8 cups espagnole, 8 cups beef stock
```

- **The first line is the short answer:** how many batches to make and what to buy for them (the same list as `mise shopping`). If a product has no batch recipe yet, it says so there too, since its needs can't be counted.
- **The list is in order.** Beef stock comes before espagnole, which comes before demi-glace. Each step counts what the earlier steps make and use, so if every step says "ready," you have enough for all of them. "Ready after 1 and 2" names the steps it depends on.
- **The mark before each step:**
  - **✓ ready**: you can make it now (or after the steps it names).
  - **! ready, but leaves beef stock below its minimum**: you can make it, but you'll be low on beef stock afterward. The detail line says how low.
  - **✗ short**: time to shop. The line below says what's missing, e.g. "need 1 more carrot" or "need thyme". Each step's shortfall assumes the earlier steps aren't made yet, so these lines don't add up to a shopping list; the first line and `mise shopping` do.
  - **✗ waiting on 1**: the step needs what an earlier step makes. "Also need …" below it is what you'd also have to buy.
  - **? no batch recipe**: run `mise batch set` for that product.
- **"×2"** means it takes two batches to cover your minimum plus what later steps need. Above, beef stock covers its own minimum, the espagnole and the demi-glace.
- **"—" in the MIN column** means no minimum is set. That's expected for espagnole. If a stock or demi-glace shows "—", status adds a reminder to set one.
- **Color:** in a terminal, ▼ / ✗ / out are red, ✓ / have are green and ! is yellow. It turns off when you pipe the output, set `NO_COLOR`, or pass `--no-color` (e.g. `mise --no-color status`).

## Herbs

Parsley and thyme are tracked as **have** or **out**, not amounts:

- `mise have thyme` when you buy a bunch, `mise out thyme` when it's gone. Both go in the log, and `undo` works on them.
- **Every batch needs both herbs**, including demi-glace. You don't list them in `batch set`, and trying to is an error.
- **While an herb is out,** every step on the make-next list lists it as missing, e.g. "need 2 more celery, thyme", or "also need thyme" under a step that's waiting on an earlier one.
- **Making a batch doesn't use up an herb.** You decide when a bunch is finished. `made` still works while you're marked out of one, but it warns you.

## Shopping

`mise shopping` totals the vegetables for every step on the make-next list,
subtracts what you have, and tells you what to buy:

```
To make everything on the make-next list, buy:
  1 onion (0.5 needed)
  3 celery
```

- **Whole vegetables:** amounts round up, and the exact amount is shown in brackets.
- **Herbs:** if any batch is on the list and you're out of an herb, it adds "1 bunch thyme".
- **Vegetable minimums:** if you've set one, the list also brings you back up to it.
- **Missing batch recipes:** a step with no batch recipe can't be counted. It's listed as "Not counted" instead.

## Good to know

- **Names:** `beef`, `chicken`, `espagnole` and `demi` all work, as do longer forms like `beef stock`, `espagnole sauce` and `demi-glace`. Vegetables accept `onions` and `carrots` too.
- **Fractions** work: `mise add onion 0.5`.
- **Going below zero** is allowed, because the real world wins. You'll get a warning to fix the count with `mise set`.
- **Undo** steps back through inventory changes (`made`, `cooked`, `set`, `add`, `have`, `out`) one at a time. It doesn't undo settings like minimums, batches or recipes, but those commands print what they changed, so just run them again.
- **Vegetable minimums:** `mise min onion 4` works too. Onions get flagged when low, but they never appear in "make next".

## Web app

`mise serve` runs a one-page web app for the day-to-day side: the summary,
the make-next list with a **Made a batch** button on each ready step, the
shopping list, what's on hand (tap an amount to correct it), parsley and
thyme, a button for each recipe, and **Undo**. It uses the same database as
the CLI, so you can switch between them freely. Setup (minimums, batches,
recipes) stays in the CLI.

```
mise serve                    # http://127.0.0.1:8080, this computer only
mise serve --addr :8080       # reachable from your phone on the home network
```

The address can also come from `MISE_ADDR`. Stop it with Ctrl-C; it lets
any request in progress finish first.

On an iPhone, **Share → Add to Home Screen** gives it the mise pot icon and
the name "mise".

**There is no login.** Anyone who can reach the address can use it, so keep
it on your home network. It does refuse button presses sent from other
websites.

### Logs

`mise serve` logs to standard output: readable text in a terminal, and one JSON
object per line anywhere else, such as a pod.

| Setting | Values | Default |
|---|---|---|
| `MISE_LOG_LEVEL` | `debug`, `info`, `warn`, `error` | `info` |
| `MISE_LOG_FORMAT` | `json`, `text` | `text` in a terminal, otherwise `json` |

A value it doesn't recognize is logged as a warning and ignored.

| Message | Level | What it tells you |
|---|---|---|
| `inventory changed` | info | What was done (`action`), its number in the change log (`entry_id`) and how each amount changed (`delta`) |
| `below zero` | warn | An item the change left below zero |
| `no change` | info | Nothing needed changing, such as "already have thyme" |
| `change rejected` | warn | Why, and what was typed |
| `request` | info | Status, size and duration. Failures are errors, refused cross-site posts are warnings, and `HEAD` checks and `/static/` files are debug. |
| `page failed`, `action failed`, `health check failed`, `panic` | error | The cause |
| `db call` | debug | Each database call and how long it took. Failures are errors. |
| `starting`, `schema upgraded`, `shutting down`, `stopped`, `serve failed` | info or error | The server's own life, including its version |

Every line about one request has the same `request_id`. The page shows it when
something goes wrong, and it's in the `X-Request-ID` response header, so
searching for it finds the cause. Successful health checks aren't logged.

Changes made with the CLI, including through `kubectl exec`, aren't in this
log. `mise log` lists every change, wherever it came from.

### Running it on Kubernetes

The `Dockerfile` builds a small image (distroless, runs as a non-root user)
that runs `mise serve` on port 8080 with its database at `/data/mise.db`. It
cross-compiles, so building for Raspberry Pis needs no emulation:

```
docker buildx build --platform linux/arm64 -t mise .
```

Released images are published to `ghcr.io/andy-trimble/mise` (amd64 and
arm64) by the `image` GitHub Actions workflow whenever a version tag is pushed:

```
git tag v0.2.0 && git push origin v0.2.0   # -> :0.2.0, :0.2 and :latest
```

The home cluster's manifests live in the `homelab` repo (`mise/`); to upgrade,
change the image tag there and apply.

The database is SQLite, which sets a few rules for the pod:

- **One replica,** with `strategy: Recreate`, so two pods never write at once.
- **Block storage for `/data`:** a `ReadWriteOnce` PVC on Ceph RBD (or another
  block or node-local storage class). Not CephFS or NFS: SQLite's WAL mode
  needs a local filesystem.
- **`securityContext.fsGroup: 65532`,** so the non-root user can write to the
  volume.
- **`/healthz`** for the liveness and readiness probes. It returns 200 when the
  database answers.
- **Using the CLI against the pod's data:** run it inside the pod,
  e.g. `kubectl exec deploy/mise -- /mise status`. Don't copy the database out
  and back while the server is running.

## Upgrading from before herbs were tracked

Opening an existing database adds parsley and thyme, both marked **out**,
because `mise` can't know what's in your fridge. Every step on the make-next
list will list them as missing until you run `mise have parsley` and
`mise have thyme`. Nothing else changes.

## Upgrading from before espagnole was tracked

The first time you run any `mise` command with the new version, it upgrades
your database automatically:

- It adds espagnole at 0 cups with no minimum.
- It lists the beef chain together: beef stock, espagnole, demi-glace, then chicken stock.
- It leaves everything else as it was: amounts, minimums, batches, recipes and history. `undo` still works on changes made before the upgrade.

There's no way back to the old format. If you want a safety copy, make it
before running the new version:

```
sqlite3 ~/.local/share/mise/mise.db ".backup $HOME/mise-backup.db"
```

To put that copy back:

```
sqlite3 ~/.local/share/mise/mise.db ".restore $HOME/mise-backup.db"
```

Use these instead of `cp`. The database uses SQLite's WAL mode, so recent
changes can live in a `mise.db-wal` file next to it. A plain copy of
`mise.db` can miss them, and copying a file back over it can corrupt it.

The upgrade can't change your demi-glace batch, because it doesn't know your
recipe. Your old demi-glace batch still lists the espagnole's ingredients,
so set it again with the new, shorter list, and add an espagnole batch:

```
mise batch set espagnole --yield 12 --input beef=8 --input onion=1 --input carrot=1 --input celery=1
mise batch set demi --yield 32 --input espagnole=8 --input beef=8
```

## Development

```
go test ./...
go vet ./...
```

GitHub Actions runs `gofmt`, `go vet` and `go test -race` on Linux for
every push to `main` and every pull request
(`.github/workflows/test.yml`).

| Path | What's there |
|---|---|
| `inventory/` | Types, the "make next" planner (`plan.go`), its wording (`describe.go`, shared by the CLI and web) and `Service`, the entry point for any front end. No SQL and no CLI code. |
| `inventory/sqlite/` | The SQLite store (pure Go, no cgo), schema migrations, and the change log with undo. |
| `web/` | The web app behind `mise serve`: handlers, the page template and CSS, all embedded in the binary. Standard library only. |
| `logging/` | Structured logs for `mise serve`: the `log/slog` setup, request IDs, and a wrapper that times database calls. |
| `cmd/mise/` | The command-line interface: argument parsing and output only, plus `serve`, which runs `web`. |
| `docs/superpowers/specs/` | Design docs: the original tool, and each change since. |
| `docs/superpowers/plans/` | The implementation plan for each. |

The bookkeeping is kept out of the CLI so a web app can use
`inventory.Service` later. The database uses WAL mode and immediate
transactions, so a CLI and a server can share the file safely.

### Changing the database schema

The schema version lives in SQLite's `PRAGMA user_version`. The `migrations`
list in `inventory/sqlite/schema.go` holds one entry per version: entry *i*
moves a database from version *i* to *i+1*.

- **Opening a database** applies any missing entries in order. Each one runs in its own immediate transaction, which re-reads the version first, so two programs opening an old file at once can't both apply it.
- **To change the schema,** append a new entry. Never edit an existing one, because databases already past it won't run it again.
- **Test the upgrade from real data.** Add a test like `TestStore_MigratesV1` in `inventory/sqlite/migrate_test.go`: build the previous version by hand, fill it with data, open it with `Open`, and check nothing was lost.
