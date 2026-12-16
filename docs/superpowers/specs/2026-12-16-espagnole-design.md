# Espagnole as a tracked product: design

Date: 2026-12-16
Status: approved
Amends: `2026-12-16-mise-design.md`, which treated espagnole as an untracked step inside a demi-glace batch.

## Intent

Espagnole is made on a different day from the demi-glace it goes into, so it sits in the fridge in between. The user wants it tracked as its own item so that "make next" can plan the chain one cooking day at a time, beef stock → espagnole → demi-glace. Each step needs only that day's ingredients. Folding espagnole's ingredients into the demi-glace batch made this hard to plan.

Chicken stock is not part of this chain. It is separate, and connects to beef only through the shared mirepoix vegetables, which the planner already counts across steps.

## Goals

- A fourth product, `espagnole`, measured in cups, with its own batch definition (yield and inputs).
- `mise made espagnole` records a batch. `mise made demi` uses espagnole up according to demi's batch definition.
- No minimum by default. The planner recommends espagnole only when demi-glace needs it. The user may still set one with `mise min espagnole N`.
- Status recommends the chain in order, with shared vegetables counted across steps. This is the existing planner behavior, which handles any chain of products.
- Names `espagnole`, `espagnole sauce` and `espagnole-sauce` all resolve to `espagnole`.

## Non-goals

- A general "add any product" command.
- Tracking spoilage or how long espagnole has been in the fridge.
- Rewriting a user's existing demi-glace batch definition.

## Decisions

- **Display order** (Claude's call, so the beef chain reads together): beef stock, espagnole, demi-glace, chicken stock, onion, carrot, celery. This is also the planner's tie-break order.
- **Existing databases:** a schema migration (version 2) adds espagnole at 0 with no minimum and renumbers the display order. Data is otherwise untouched.
- **Existing demi-glace definition:** left as is. The user re-runs `mise batch set demi ...` with the smaller input list (espagnole plus any extra beef stock). The README says so.
- **"after step" wording:** when a step depends on more than one earlier step, it reads "ready after steps 1 and 2", with step numbers in ascending order.

## Approaches

| Approach | Trade-off |
|---|---|
| **Add espagnole as a seeded product (chosen)** | Small change. The planner, store and CLI already handle any product, so it only needs a migration, a name alias, wording and docs. |
| General "add product" command | More flexible, but more than the user needs. YAGNI. |
| Keep espagnole inside the demi-glace batch | Doesn't solve it: it can't show espagnole on hand between cooking days. |

## Status sketch

```
MAKE NEXT
1. Beef stock — ready to make (uses 2 onions, 2 carrots, 2 celery)
2. Espagnole — ready after step 1 (uses 8 cups beef stock, 1 onion, 1 carrot, 1 celery)
3. Demi-glace — ready after steps 1 and 2 (uses 8 cups espagnole, 8 cups beef stock)
```

## Left to the builder

- How the migration renumbers display order.
- The README wording for the new setup.
