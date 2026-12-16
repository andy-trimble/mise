# Parsley and thyme (have/out herbs): design

Date: 2026-12-16
Status: approved

## Intent

The user also wants to track parsley and thyme. They are bought by the bunch, but in practice an herb is a yes/no: you either have some or you don't, and no batch uses a measurable amount. Every batch needs both herbs, always, including demi-glace (the user's decision). The point is that "make next" and the shopping list warn when a batch can't be made because an herb has run out.

## Goals

- Two new items, `parsley` and `thyme`, of a new kind, `herb`, in unit `bunch`. Each is either **have** or **out**.
- `mise have <herb>` and `mise out <herb>` record the change. Both are logged and undoable.
- Every batch needs both herbs, implicitly. They are never listed in a batch definition.
- Making a batch does not change whether you have an herb. The user marks an herb out when it's gone.
- Status shows a HERBS section. A batch while an herb is out is **short**, e.g. "short: need 2 more celery, thyme".
- `mise shopping` adds "1 bunch thyme" when any batch is on the make-next list and thyme is out.

## Non-goals

- Amounts of herbs, or herbs used up per batch.
- Choosing which batches use herbs: every batch uses both.
- A general "add an ingredient" command (option B, not chosen).

## Decisions

- **Storage** (Claude's call): an item row with `kind = 'herb'`, `unit = 'bunch'`, and `on_hand` 1 for have, 0 for out. The change log and undo then work with no new code.
- **Upgrade:** schema migration v3 adds both herbs as **out**, listed after celery. Nothing else changes.
- **Errors** (Claude's call):
  - `set`, `add` and `min` on an herb give ErrInvalid pointing to `mise have` / `mise out`.
  - Listing an herb in `batch set` gives ErrInvalid ("every batch uses parsley and thyme automatically").
- **Recording a batch while out** (Claude's call): `made` succeeds with a warning, "you're marked out of thyme — if you have some, run: mise have thyme". This is consistent with going below zero: the real world wins.
- **Repeating a state** (Claude's call): `have` when already have, or `out` when already out, prints "already …" and writes no log entry.

## Approaches

| Approach | Trade-off |
|---|---|
| **Herbs as items with on_hand 1/0 (chosen)** | Reuses the log, undo, migration and status plumbing. "Kind herb" keeps them out of amount arithmetic. |
| Separate herb table | Clean, but the log and undo would have to be rebuilt for two items. |
| Herbs as batch inputs with amounts | This was the first proposal. The user rejected it: herbs aren't measured. |

## Status sketch

```
VEGETABLES      ON HAND
onion           1
carrot          3
celery          0

HERBS
parsley         have
thyme           out

MAKE NEXT
1. Beef stock — short: need 2 more celery, thyme
```

## Left to the builder

- The exact wording of `have` / `out` output and log descriptions.
