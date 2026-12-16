# Prettier status: color, checklist and summary line — design

Date: 2026-12-16
Status: approved (user: "Love it. Build it and open a PR.")

## Intent

`mise status` is the screen the user reads most, and its make-next list is a run of long sentences. The goal is to make it readable at a glance. There are three changes: color, a checklist layout for make-next, and a one-line summary at the top. The user picked these three from a longer list of ideas.

## Goals

1. **Color.**
   - **Markers:** red for ▼ below minimum, herb `out`, and ✗. Green for ✓ and herb `have`. Yellow for `!`.
   - **Other text:** "—" is dimmed. Section headers and the summary are bold.
   - **When it's on:** only when stdout is a terminal. It's off when stdout is piped, when `NO_COLOR` is set (any value), when `TERM=dumb`, or with a new global `--no-color` flag.
2. **Make-next as a checklist.** Each step gets one heading line, `N mark Name[ ×k]  state`, then one indented detail line, with detail parts joined by " · ".

   | State | Mark | State text | Detail |
   |---|---|---|---|
   | Ready | ✓ | `ready`, `ready after 1`, `ready after 1 and 2` | `uses …` |
   | ReadyBelowMin | ! | `ready, but leaves beef stock below its minimum` | `uses … · leaves 2 cups (min 8)` |
   | Short | ✗ | `short` | `need 1 more onion, thyme` |
   | Blocked | ✗ | `waiting on 1` (step numbers), or `waiting on beef stock` when there's no earlier step for it | for inputs with no earlier step: `a batch uses 8 cups beef stock, you have 4 cups`; then `also need …` for vegetables and herbs |
   | NoBatchDef | ? | `no batch recipe` | `run: mise batch set <product> --yield N --input ITEM=N ...` |

3. **Summary line** at the very top:
   - `N batches to make · buy 1 onion, 3 celery, thyme`, or `… · nothing to buy`.
   - "batches" counts ×k, so beef stock ×2 counts as 2, and it is singular for 1.
   - The buy list comes from `inventory.Shopping`, the same calculation as `mise shopping`. Herbs appear by name.
   - With no steps, the line is `Nothing to make — everything is at or above its minimum.`, and there's no MAKE NEXT section.

## Non-goals

- Changing `shopping`, `log` or any other command's output.
- Level bars, a compact pantry line, `--json`, or wrapping to the terminal width.
- New dependencies. The color codes are written by hand.

## Decisions (Claude's calls)

- **Step numbers** are joined the same way as "ready after": "waiting on 1 and 2". The mockup showed "1, 2"; this keeps one style.
- **A blocked step** shows "a batch uses … you have …" only for inputs that no earlier step makes. Inputs that an earlier step makes are covered by "waiting on N". The mockup was inconsistent between steps 2 and 3, so I picked one rule.
- **The no-batch-recipe hint** uses `--input ITEM=N` instead of `onion=N`. This fixes a minor issue deferred in an earlier review, because espagnole's main input isn't a vegetable.
- **Color detection** treats stdout as a terminal when it is an `*os.File` whose mode has `ModeCharDevice`. That uses the standard library only.

## Approaches

| Approach | Trade-off |
|---|---|
| **Hand-written ANSI codes (chosen)** | About 50 lines, no dependencies, enough for color plus a fixed layout. |
| Charm lipgloss | Richer layout and width handling, but several new dependencies for features this design doesn't use. |
