# mise

A command-line tool for keeping homemade beef stock, chicken stock and
demi-glace on hand. It tracks how much of each you have against a minimum,
counts the onions, carrots and celery your batches use, and tells you which
batch to make next and whether you have the vegetables for it.

## Install

```
go build -o mise ./cmd/mise
mv mise /usr/local/bin/      # or anywhere on your PATH
```

Data lives in `~/.local/share/mise/mise.db`. Override it with `--db PATH`
(before the command) or the `MISE_DB` environment variable. `mise help`
lists every command.

## One-time setup

Use your own numbers. These are examples.

**1. Tell it what a batch makes and uses.**

```
mise batch set beef    --yield 16 --input onion=2 --input carrot=2 --input celery=2
mise batch set chicken --yield 16 --input onion=2 --input carrot=2 --input celery=2
mise batch set demi    --yield 32 --input beef=8 --input onion=1 --input carrot=1 --input celery=1
```

- Stock is counted in cups, demi-glace in tablespoons, and vegetables as a count.
- The demi batch covers the espagnole step, so it uses up beef stock and vegetables.
- To check a batch, run `mise batch show beef`.

**2. Set your minimums.**

```
mise min beef 8
mise min chicken 8
mise min demi 4
```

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
mise set onion 3
mise set carrot 4
mise set celery 4
```

## Day to day

| When you… | Run |
|---|---|
| want to know what to make | `mise status` |
| finish a batch | `mise made beef` |
| get more or less than usual | `mise made beef --yield 12` |
| cook a recipe | `mise cooked risotto` |
| buy vegetables | `mise add onion 3` |
| use some outside a recipe | `mise add carrot -2` |
| count the freezer and it's off | `mise set chicken 10` |
| made a mistake | `mise undo` |
| want to see history | `mise log` (or `mise log -n 5`) |

`made` with `--yield` only changes how much the batch made. It still takes
off the usual vegetables, because the yield only varies with how much water
went in.

## Reading `status`

```
PRODUCT         ON HAND   MIN
beef stock      6 cups    8      ▼ below minimum
chicken stock   14 cups   8
demi-glace      3 tbsp    4      ▼ below minimum

VEGETABLES      ON HAND
onion           3
carrot          4
celery          4

MAKE NEXT
1. Beef stock — ready to make (uses 2 onions, 2 carrots, 2 celery)
2. Demi-glace — ready after step 1 (uses 8 cups beef stock, 1 onion, 1 carrot, 1 celery)
```

- **The list is in order.** Beef stock comes before demi-glace, and each step counts the vegetables the earlier steps use. If both batches say "ready," you have enough for both.
- **"short: need 1 more carrot"** means it's time to shop.
- **"make beef stock first"** means demi-glace is waiting on beef stock. Anything after "Also short:" is what you'd also need to buy.
- **"ready, but leaves beef stock at 2 cups, below the minimum of 8"** means you can make it now, but you'll be low on beef stock afterward.
- **"×2"** means it takes two batches to cover your minimum plus what the demi-glace needs.
- **"batch recipe not set"** means you need to run `mise batch set` for that product.

## Good to know

- **Names:** `beef`, `chicken` and `demi` all work, as do longer forms like `beef stock` and `demi-glace`. Vegetables accept `onions` and `carrots` too.
- **Fractions** work: `mise add onion 0.5`.
- **Going below zero** is allowed, because the real world wins. You'll get a warning to fix the count with `mise set`.
- **Undo** steps back through amount changes (`made`, `cooked`, `set`, `add`) one at a time. It doesn't undo settings like minimums, batches or recipes, but those commands print what they changed, so just run them again.
- **Vegetable minimums:** `mise min onion 4` works too. Onions get flagged when low, but they never appear in "make next".

## Development

```
go test ./...
go vet ./...
```

| Path | What's there |
|---|---|
| `inventory/` | Types, the "make next" planner (`plan.go`) and `Service`, the entry point for any front end. No SQL and no CLI code. |
| `inventory/sqlite/` | The SQLite store (pure Go, no cgo), schema migrations, and the change log with undo. |
| `cmd/mise/` | The command-line interface: argument parsing and output only. |
| `docs/superpowers/` | The design doc and implementation plan. |

The bookkeeping is kept out of the CLI so a web app can use
`inventory.Service` later. The database uses WAL mode and immediate
transactions, so a CLI and a server can share the file safely.
