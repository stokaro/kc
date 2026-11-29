# 0387. A lone Esc in viewers and the dashboard

- Status: Proposed
- Date: 2026-11-28
- Issue: #387 (the lone-Esc item; the other items are separate changes)
- Follows: [0381](0381-keys-for-default-terminals.md), the Esc prefix and its marker

## Context

A lone `Esc` closes the F3, logs and diff viewers only when the Esc
timeout passes (`input.escTimeout`, 1 second). In the dashboard it steps
back one level after the same wait. The usability pass found this slow
and gave no sign that kc was waiting.

The wait is there because `Esc` is a prefix. In a viewer, `Esc` and a
digit is the function key and `Esc` and a letter is the `M-` key: `M-a`,
`M-c`, and in the logs viewer `M-g`, `M-v`, `M-d`, `M-s`, `M-m`, `M-z`
and `M-A`. In Terminal.app, iTerm2, VS Code and other terminals with
default settings, Option does not send Meta, so the Esc forms are the
only way to type these keys. `F2`, `F4` and `F7` often need `fn` on a
Mac laptop, and `Esc 2`, `Esc 4` and `Esc 7` replace them.

0381 made the panels and the dashboard show `Esc-` in their key bar
while the prefix waits. Viewers did not.

## Decision

1. **The Esc timeout stays.** A lone `Esc` still closes a viewer, or
   steps back in the dashboard, when `input.escTimeout` passes.
2. **Viewers show the prefix.** While a lone `Esc` waits in a window
   that closes on the Esc timeout (the F3, logs and diff viewers, and
   the windows built the same way: a diagnostic report, the resource
   visibility editor and the diff of a row in a list compare), its key
   bar starts with `Esc-`, as the panels' bar does. Any key clears it.
   Clicks on the bar skip the marker. Dialogs whose `Esc` waits for a
   second `Esc` keep their bar as it is.
3. **`q` closes the dashboard at once**, from any level, as `F10` does.
   The dashboard had no `q` key, so nothing changes meaning.
4. **The quick ways to close are documented**: `q` and `Esc Esc` close
   a viewer at once, `q` and `F10` close the dashboard. The viewer,
   logs viewer, diff viewer, dashboard and terminal setup help pages,
   and `docs/keys.md`, say so. The generated Keys page lists only the
   panel keys and is unchanged.
5. **A stale Esc timeout leaves a newer Esc alone.** Each Esc of a
   viewer or dialog has a number, and its timeout carries it, as 0381
   did for the panels. After `Esc`, a key and `Esc` again, the first
   timeout used to close the viewer a moment after the second `Esc`,
   before a digit or a letter could follow it.

## Alternatives considered

- **Close at once on `Esc`.** This loses every `Esc` form in the
  viewers: `M-a` and `M-c`, the logs viewer's `M-` keys, and `Esc 2`,
  `Esc 4` and `Esc 7` for the function keys, in the terminals where
  they are the only way to type them.
- **A shorter shared `input.escTimeout`.** The panels' Esc prefix then
  needs faster typing too. A slow `Esc 7` in a viewer would close the
  viewer instead of searching, and the search text typed next would
  go to the panels.
- **A separate, shorter close delay for viewers.** The same slow-typing
  problem in viewers, and one more setting to explain.
- **Plain letters for the `M-` keys of viewers.** Many letters are taken
  already (`n` finds the next match, `q` closes, `j`, `k`, `h`, `l`, `g`
  and `b` move), and the free ones differ between the viewers.

## Consequences

- A lone `Esc` still takes a second. The marker shows that kc waits,
  and `q` or `Esc Esc` are there for those who want to close at once.
- The marker takes six cells at the left of a viewer's key bar while
  it shows. The ten slots share the rest of the line.
- `Esc q` in the dashboard first steps back, then `q` closes it. When
  that step already closed the dashboard, `q` goes to the panels, as
  any key after `Esc` did before (0381).
