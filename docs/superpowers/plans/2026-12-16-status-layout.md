# Status Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add color, a make-next checklist and a summary line to `mise status`.

**Architecture:** A small `painter` in `cmd/mise/color.go` wraps strings in ANSI codes when enabled. `run` decides whether color is on and stores it on `env`. `stepLine` is replaced by `stepView`, which returns the mark, state and detail for a step. `cmdStatus` lays out the summary, the tables and the checklist.

**Tech Stack:** Go standard library only.

**Spec:** `docs/superpowers/specs/2026-12-16-status-layout-design.md`

## Global Constraints

- Plain output (color off) never contains `\x1b`.
- Color is off when stdout isn't a terminal, when `NO_COLOR` is non-empty, when `TERM=dumb`, or with `--no-color`.
- Marks: ✓ green, ! yellow, ✗ red, ? plain. ▼ and `out` are red, `have` is green, "—" is dim, headers and the summary are bold.
- Only `status` output changes.

## Review Focus

1. **Piped output** (the tests, the README sample, `mise status | less`) has no escape codes. → Task 1, `TestCLI_StatusPlainWhenPiped`.
2. **`NO_COLOR` set to any non-empty value** turns color off, even when color would otherwise be on. → Task 1, `TestColorEnabled`.
3. **One batch** gives "1 batch to make" (singular). → Task 2, `TestSummaryLine`.
4. **A blocked step with no earlier step for its input** (espagnole with no batch recipe) reads "waiting on 2", because the "no batch recipe" step is numbered. → Task 2, `TestStepView`.
5. **A fresh database** puts the "Nothing to make" line first, with no MAKE NEXT section. → Task 2, `TestCLI_StatusFreshDB`.

---

### Task 1: Color infrastructure

**Files:** Create `cmd/mise/color.go`. Modify `cmd/mise/main.go`. Test `cmd/mise/color_test.go`.

**Interfaces:**
- Produces:
  - `type painter struct{ on bool }`, with methods `red`, `green`, `yellow`, `dim`, `bold`, each `(s string) string`.
  - `func colorEnabled(stdout io.Writer, noColorFlag bool, getenv func(string) string) bool`
  - `env.paint painter`

- [ ] **Step 1: Write tests.**
  - `TestPainter`: `painter{true}.red("x") == "\x1b[31mx\x1b[0m"`, and `painter{false}.red("x") == "x"`.
  - `TestColorEnabled`: a `bytes.Buffer` gives false. A TTY can't be faked in a test, so check the env and flag rules through a helper, `colorAllowed(noColorFlag, getenv)`: `NO_COLOR=1` gives false, `TERM=dumb` gives false, the flag gives false, and otherwise true.
  - `TestCLI_StatusPlainWhenPiped`: status output contains no `\x1b`.
  - `--no-color` is accepted before the command.
- [ ] **Step 2: Run** `go test ./cmd/mise/`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement.** `colorEnabled = colorAllowed(...) && isTerminal(stdout)`. Add the `--no-color` global flag and the help line.
- [ ] **Step 4: Run** `go test -count=1 ./...`. Expected: PASS.
- [ ] **Step 5: Commit** with `feat: optional color for status output`.

### Task 2: Checklist and summary

**Files:** Modify `cmd/mise/status.go`, `README.md`. Rewrite the status-line tests in `cmd/mise/status_test.go`, `espagnole_fix_test.go` and `herbs_test.go`.

**Interfaces:**
- Produces:
  - `type stepParts struct{ Mark, State, Detail string }`
  - `func stepView(steps []inventory.Step, i int, items []inventory.Item) stepParts`
  - `func summaryLine(st inventory.Status) string`

- [ ] **Step 1: Write tests.**
  - `TestStepView`, with one table case per state in the spec. Exact Mark/State/Detail values:
    - Ready ×2: `✓`, `ready`, `uses 4 onions, 4 carrots, 4 celery`.
    - Ready after two steps: state `ready after 1 and 2`.
    - ReadyBelowMin: `!`, `ready, but leaves beef stock below its minimum`, `uses 8 cups beef stock · leaves 2 cups (min 8)`.
    - Short with herbs: `✗`, `short`, `need 2 more celery, parsley, thyme`.
    - Blocked on an earlier step, plus thyme: `waiting on 1`, `also need thyme`.
    - Blocked with no earlier step: `waiting on beef stock`, `a batch uses 8 cups beef stock, you have 4 cups`.
    - Blocked on espagnole, whose earlier step is "no batch recipe": `waiting on 1`.
    - NoBatchDef: `?`, `no batch recipe`, `run: mise batch set chicken-stock --yield N --input ITEM=N ...`.
  - `TestSummaryLine`:
    - `4 batches to make · buy 1 onion, 3 celery, thyme`
    - `1 batch to make · nothing to buy`
    - with no steps, the "Nothing to make" line
  - `TestCLI_StatusFreshDB`: the first line is the "Nothing to make" line, and there's no `MAKE NEXT`.
  - `TestCLI_StatusSketch` and `TestCLI_StatusEspagnoleChain`: check the new heading lines, for example `1 ✓ Beef stock ×2      ready`.
- [ ] **Step 2: Run** the tests. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - The heading line is `fmt.Sprintf("%d %s %-18s %s", n, mark, name, state)`, with trailing spaces trimmed. Color wraps only the mark (and the state's own color, if any), after padding, so alignment holds.
  - The detail line is 4 spaces plus the detail.
  - Delete `stepLine`.
- [ ] **Step 4: Run** `go test -race -count=1 ./... && go vet ./... && gofmt -l .`. Expected: PASS.
- [ ] **Step 5: README.**
  - Regenerate the status sample from plain output, using the README setup.
  - Update the "Reading status" bullets to describe the marks and the summary line.
  - Mention `--no-color` and `NO_COLOR`.
- [ ] **Step 6: Commit** with `feat: make-next checklist and summary line`.
