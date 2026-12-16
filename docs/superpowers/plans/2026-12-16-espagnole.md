# Espagnole Product Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Track espagnole as its own product so that "make next" plans beef stock → espagnole → demi-glace one cooking day at a time.

**Architecture:**
- A schema migration (version 2) adds `espagnole` and reorders how items are listed.
- The planner and CLI already handle any chain of products. They need only:
  - name aliases,
  - "after steps 1 and 2" wording,
  - one planner gap fixed: an input product with no batch recipe never told the user to set one.

  That gap is now likely to come up, because a user will set up demi-glace before espagnole.

**Tech Stack:** Go 1.27, modernc.org/sqlite, stdlib testing (unchanged).

**Spec:** `docs/superpowers/specs/2026-12-16-espagnole-design.md` (amends `docs/superpowers/specs/2026-12-16-mise-design.md`)

## Global Constraints

- New item: `espagnole`, kind `product`, unit `cups`, starting at 0 with no minimum.
- Display and tie-break order: beef-stock, espagnole, demi, chicken-stock, onion, carrot, celery.
- `espagnole`, `espagnole sauce` and `espagnole-sauce` all resolve to `espagnole`. The display name is `espagnole`.
- Existing databases keep all their data. The migration never touches batch definitions, recipes or the log.
- A step that depends on several earlier steps reads "ready after steps 1 and 2", with step numbers ascending. A single one reads "ready after step 1".

## Review Focus

1. **A version-1 database with data in it** keeps its amounts, minimums, batch definitions, recipes and log after the upgrade, and gains espagnole. → Task 1, `TestStore_MigratesV1`.
2. **Demi-glace set up with espagnole as an input before espagnole has a batch recipe.** Status says "make espagnole first", and it also includes an espagnole "batch recipe not set" step so the user knows what to do. → Task 2, `TestPlan_InputWithoutBatchDefGetsStep`.
3. **An old-style demi-glace definition (beef stock only, no espagnole)** still plans as before, and espagnole is never recommended. → Task 2, `TestPlan_EspagnoleNotNeededWithoutDemand`.
4. **Chicken stock is not drawn into the beef chain.** It is recommended only for its own minimum, and only shares vegetables with the chain. → Task 2, `TestPlan_EspagnoleChain` (asserts chicken is absent while at its minimum).
5. **Typing `espagnole sauce`** works in `made`, `set`, `min` and `batch set`. → Task 1, `TestResolveName` (CLI commands all resolve names through it).

---

### Task 1: Migration and names

**Files:**
- Modify: `inventory/sqlite/schema.go` (append `migrations[1]`)
- Modify: `inventory/names.go` (aliases, display name)
- Test: `inventory/sqlite/sqlite_test.go`, `inventory/names_test.go`

**Interfaces:**
- Produces: the `espagnole` item, and `ResolveName("espagnole sauce") == "espagnole"`. No signature changes.

- [ ] **Step 1: Write failing tests.**
  - `TestStore_SeedsItems`: update the expected list to 7 items, in order: beef-stock (product, cups), espagnole (product, cups), demi (product, tbsp), chicken-stock (product, cups), onion, carrot, celery.
  - `TestStore_MigratesV1`:
    1. Build a version-1 file by hand: `sql.Open` it, `Exec(migrations[0])`, then `PRAGMA user_version = 1`.
    2. Write to it with raw SQL:
       - set beef-stock `on_hand = 6, minimum = 8`
       - insert a demi batch def with one input (beef-stock 8)
       - insert a recipe
       - insert a log row
    3. `Open` it.
    4. Expect: `Items` is the 7-item order above, beef is still 6 with a minimum of 8, espagnole is 0 with no minimum, and the demi def, recipe and log entry are unchanged.
  - `TestResolveName`: add the cases `"Espagnole"`, `"espagnole sauce"` and `"espagnole-sauce"` → `espagnole`.
  - `TestDisplayName`: add `espagnole` → `"espagnole"`.

- [ ] **Step 2: Run** `go test ./inventory/... 2>&1 | tail`. Expected: FAIL. The seed list has 6 items, and the aliases are missing.

- [ ] **Step 3: Implement.**
  - `migrations[1]` inserts `('espagnole','product','cups', ...)`.
  - It then sets `seq` to beef-stock 1, espagnole 2, demi 3, chicken-stock 4, onion 5, carrot 6, celery 7.
  - It uses `UPDATE` statements; nothing else changes.
  - Add the aliases to `names.go`.

- [ ] **Step 4: Run** `go test ./... 2>&1 | tail`. Expected: PASS. Fix any older CLI test that depended on the old row order. Those tests check substrings, so none should break.

- [ ] **Step 5: Commit** with `git commit -m "feat: add espagnole product (schema v2)"`.

---

### Task 2: Planning the chain, wording, README

**Files:**
- Modify: `inventory/plan.go` (step 2, demand propagation)
- Modify: `cmd/mise/status.go` (`stepLine` "after step(s)")
- Modify: `README.md`
- Test: `inventory/plan_test.go`, `cmd/mise/status_test.go`

**Interfaces:**
- Consumes: the Task 1 item and order.
- Produces: no new signatures.

- [ ] **Step 1: Write failing tests.**

  Add a fixture helper `chainFixture()`:
  - Items, in the new order: beef-stock, espagnole, demi, chicken-stock, onion, carrot, celery.
  - Defs:
    - beef `{16; onion 2, carrot 2, celery 2}`
    - chicken, same as beef
    - espagnole `{12; beef-stock 8, onion 1, carrot 1, celery 1}`
    - demi `{32; espagnole 8, beef-stock 8}`

  Tests:
  - `TestPlan_EspagnoleChain`:
    - State: beef 6/min 8, espagnole 0/no min, demi 3/min 4, chicken 8/min 8, veg 9/9/9.
    - Beef demand is 8 + 8 + 8 = 24 against 6 on hand, which is 2 batches.
    - Expect, in order: beef-stock ×2 Ready, espagnole ×1 Ready with `After ["beef-stock"]`, demi ×1 Ready with After containing both.
    - Expect no chicken step.
  - `TestPlan_EspagnoleNotNeededWithoutDemand`: same state, but demi is at its minimum (5/min 4). Expect only beef ×1, and no espagnole step.
  - `TestPlan_InputWithoutBatchDefGetsStep`:
    - `chainFixture` with the espagnole def deleted. Beef 30/min 8, demi 3/min 4, chicken 8/min 8.
    - Expect an espagnole `StepNoBatchDef` step ordered before demi.
    - Expect demi `StepBlocked` with `Missing [{espagnole 8}]`.
  - `TestStatusLines`: add the case "after two steps". `steps = [beef Ready, espagnole Ready, demi Ready After ["espagnole","beef-stock"]]`, and `stepLine(steps, 2, items)` gives `Demi-glace — ready after steps 1 and 2 (uses 8 cups espagnole, 8 cups beef stock)`.
  - `TestCLI_StatusEspagnoleChain`:
    - Set up the chain through the CLI with the values from `TestPlan_EspagnoleChain`.
    - The status output contains these lines, in this order:
      - `1. Beef stock ×2 — ready to make`
      - `2. Espagnole — ready after step 1`
      - `3. Demi-glace — ready after steps 1 and 2`
    - The PRODUCT table lists `espagnole       0 cups    —` between beef stock and demi-glace.

- [ ] **Step 2: Run** `go test ./... 2>&1 | grep -E "^(---|FAIL|ok)"`.

  Expected:
  - FAIL: `InputWithoutBatchDefGetsStep` (no NoBatchDef step), the "after two steps" `stepLine` case (`step 2 and 1`), and the CLI chain test.
  - The other two plan tests may already pass. If so, they confirm existing behavior; note this when you report.

- [ ] **Step 3: Implement.**
  - `plan.go` step 2: when an input product has no def, and `min + demand > onHand`, set `noDef[input] = true`. It then gets a NoBatchDef step, ordered before its consumer by the existing topological order.
  - `stepLine`: collect the step numbers, sort them ascending, then write `"step N"` for one or `"steps " + join(nums, ", ", last " and ")` for more than one.

- [ ] **Step 4: Run** `go test -count=1 ./... && go vet ./...`. Expected: PASS.

- [ ] **Step 5: Update the README.**
  - In setup step 1, add `mise batch set espagnole --yield 12 --input beef=8 --input onion=1 --input carrot=1 --input celery=1`, and change demi to `--input espagnole=8 --input beef=8`.
  - Say that espagnole needs no minimum: it's suggested when demi-glace needs it.
  - Add a note for existing users: re-run `mise batch set demi ...` with the new inputs.
  - Update the sample status block. Regenerate it from real output using the README's own setup numbers.

- [ ] **Step 6: Commit** with `git commit -m "feat: plan the beef → espagnole → demi chain"`.
