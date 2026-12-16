# mise — stock & demi-glace tracker: design

Date: 2026-12-16
Status: awaiting approval

## Intent

The user makes beef stock, chicken stock, and demi-glace at home and wants to
**always have all three on hand**. The question this tool answers is:

> "Is it time to make another batch — of what — and do I have the
> vegetables to do it?"

It does that by tracking how much of each product is on hand against a
per-product **minimum level**, recording what gets used when cooking, and
tracking the onions, carrots, and celery (mirepoix) that batches consume.

## Goals

- Track on-hand amounts of three **products**: beef stock, chicken stock,
  demi-glace.
- Track on-hand counts of three **ingredients**: onions, carrots, celery.
- Each product has a user-set **minimum**. Falling below it means "make a
  batch."
- Model the production chain, including what each batch consumes:
  - Stock batch: consumes mirepoix vegetables; produces cups of stock.
  - Demi-glace batch: goes stock → espagnole → demi in one session.
    Espagnole is never stored; it is only a step. A demi batch therefore
    consumes beef stock (and the espagnole's mirepoix) and produces
    tablespoons of demi.
- Recipes: a small set of dishes, each using stock and demi. The typical
  recipe uses **2 cups of stock and 1 tablespoon of demi**, but amounts are
  per-recipe and editable. "I cooked X" is one command that deducts them.
- A status view that says what to make next and whether it's feasible:
  - Product below minimum → recommend a batch.
  - Batch needs vegetables you don't have → say exactly what's short
    ("need 2 more carrots").
  - Demi batch would pull beef stock below *its* minimum (or there isn't
    enough beef stock at all) → recommend making beef stock first.
- A history log of every change, with undo of the most recent change.
- Built so the same Go core can later back a simple web app.

## Non-goals

- General pantry / full ingredient inventory (bones, wine, tomato paste,
  aromatics, etc. are not tracked).
- Meal planning or forecasting from a schedule (we chose minimum levels, not
  planned meals).
- Multi-user, sync, phone access, or a web UI — not now. (The web app is a
  later, separate project.)
- Shopping lists, expiry dates, freezer container tracking.
- Unit conversion (cups ↔ quarts etc.).

## Anti-goals

- Any upkeep burden beyond: record a batch, record a cooked recipe,
  occasionally correct a count. If keeping it accurate feels like a chore,
  it has failed.
- Hard-coded yields or recipes. All quantities are the user's to set.
- Command-line code tangled into the bookkeeping logic (would block the web
  app).

## Constraints / decisions made with the user

- **Language:** Go.
- **Interface:** command-line tool, for now.
- **Storage:** SQLite, single file, via a pure-Go driver (no cgo) —
  `modernc.org/sqlite`.
- **Strategy:** minimum levels (not planned meals).
- **Espagnole:** not tracked as inventory; it's internal to a demi batch.
- **Units:** stock in cups, demi in tablespoons, vegetables as counts.
  Fractional amounts allowed (e.g., 1.5 cups, 0.5 onion).

## Approaches considered

| | Approach | Trade-off |
|---|---|---|
| A | JSON data file | Simplest, hand-editable; poor for history; unsafe once a web server and CLI share it. |
| **B** | **SQLite (chosen)** | Single file, no install, safe for CLI + future web server, natural home for a change log. Slightly more setup code; not hand-editable. |
| C | Local server first, CLI as client | Most web-ready, but overkill; requires a running server to check the freezer. |

All three keep the domain logic in a Go package independent of the CLI.
The user chose **B** because the web app is a real possibility and B won't need
to be replaced when it arrives.

## Design

### Structure

```
cmd/mise/          CLI: argument parsing, output formatting only
inventory/         domain logic + Store interface (no CLI, no SQL)
inventory/sqlite/  SQLite implementation of Store, schema migrations
```

The CLI calls the `inventory` package; a future web server would call the
same package. *(Builder's call: exact package names, CLI library — stdlib
`flag` or cobra are both fine.)*

### Data model

- **Item**: name, kind (`product` | `ingredient`), unit, on-hand amount,
  minimum (products only; ingredients may optionally have one).
  Seeded items: `beef-stock` (cups), `chicken-stock` (cups), `demi` (tbsp),
  `onion`, `carrot`, `celery` (count).
- **Batch definition** (one per product): yield amount, plus a list of
  inputs (item + amount). E.g. demi: yields N tbsp; inputs: beef-stock X
  cups, onion, carrot, celery counts.
- **Recipe**: name + list of (product + amount). Default for a new recipe:
  2 cups of a chosen stock + 1 tbsp demi.
- **Log entry**: timestamp, kind (`batch`, `cook`, `adjust`), description,
  and the list of per-item deltas applied. Undo applies the inverse deltas
  of the most recent un-undone entry and marks it undone.

On-hand amounts are stored on the item and updated in the same transaction
as the log entry is written. *(Claude's call: simpler and faster than
deriving amounts by replaying the log; the log still gives history + undo.)*

### Commands

```
mise status                         what's on hand, what to make next
mise made <product> [--yield N]     record a batch (adds yield, deducts inputs)
mise cooked <recipe>                record cooking a recipe (deducts its uses)
mise set <item> <amount>            correct a count (e.g. after counting the freezer)
mise add <item> <amount>            add to a count (e.g. bought 3 onions)
mise recipe add <name> --stock <beef|chicken> [--cups 2] [--demi 1]
mise recipe list | remove <name>
mise batch show <product>           show a batch definition
mise batch set <product> --yield N --input onion=2 --input carrot=3 ...
mise min <product> <amount>         set a minimum
mise log [-n 20]                    recent changes
mise undo                           reverse the most recent change
```

`--yield` on `made` overrides the batch's usual yield for that one batch.
The inputs deducted stay the same as the batch definition: yield varies only
with how much water went in, not with how much mirepoix was used. (Decided
by the user.) There is no scaling flag.

Database location: `~/.local/share/mise/mise.db` by default; overridable via
`--db` flag or `MISE_DB` env var. Created and seeded on first run.

### Status output (sketch)

```
$ mise status
PRODUCT         ON HAND   MIN
beef stock      6 cups    8      ▼ below minimum
chicken stock   14 cups   8
demi            3 tbsp    4      ▼ below minimum

VEGETABLES      ON HAND
onion           3
carrot          2
celery          4

MAKE NEXT
1. Beef stock — ready to make (uses 2 onion, 2 carrot, 2 celery)
2. Demi-glace — make beef stock first: a batch uses 8 cups beef stock,
   you have 6.
```

Ordering of recommendations: anything that is a prerequisite (beef stock
for demi) comes before the thing that needs it; otherwise products furthest
below minimum (as a fraction of minimum) come first. *(Claude's call.)*

**Recommendations are planned as one sequence, not checked one by one.**
Status walks the recommended batches in order, carrying vegetable and stock
amounts forward: after "make beef stock," the demi check sees the beef stock
that batch would add and the vegetables it would use. If more than one beef
batch is needed to cover demi plus beef's own minimum, status says so ("make
beef stock ×2") and checks vegetables for both. The first step that can't be
made (short on vegetables) is reported with exactly what's missing, and
later steps that depend on it are reported as blocked. *(Claude's call: with
shared mirepoix, checking each batch alone would say "ready" for batches
you can't make together.)*

### Behavior details

- **Going negative:** if a `cooked` or `made` would take an item below zero,
  it still records it but warns, since the real world wins and the count
  was probably off. The status view shows the negative value so it gets
  corrected with `set`. *(Claude's call.)*
- **Unset batch definitions:** status says "batch recipe not set — run
  `mise batch set ...`" instead of guessing.
- **Demi and beef minimum:** a demi batch is "ready" only if beef stock
  after the batch would remain ≥ beef's minimum. If it's enough to make demi
  but would breach the minimum, status says so and still lets the user decide
  (e.g. "ready, but leaves beef stock at 4 cups, below the minimum of 8").
- Vegetables have no minimum by default; they matter only as batch inputs.
- **What undo covers:** only inventory changes (`made`, `cooked`, `set`,
  `add`) are logged and undoable. Settings commands (`min`, `batch set`,
  `recipe add/remove`) are not logged. They print what they changed, so a
  mistake is fixed by running the command again. Each `undo` reverses the
  most recent not-yet-undone entry and prints exactly what it reversed.
  Running it again steps further back. An undo cannot itself be undone.
  *(Claude's call: settings change rarely, and keeping the log to amounts
  keeps it simple.)*

### Testing

Domain logic (status recommendations, batch/cook deltas, undo, negative
handling) is unit-tested against an in-memory SQLite store. CLI gets a few
end-to-end smoke tests on a temp DB file.

## Left to the builder

- Go module path, package naming, CLI library choice.
- Exact table schema and migration approach.
- Exact output formatting (keep it close to the sketch).
- Item name aliases (e.g. accepting `beef` for `beef-stock`).
