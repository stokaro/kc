# 0387. Viewer keys from less, and whether the log view follows

- Status: Proposed
- Date: 2026-11-28
- Issue: #387 (the viewer items; the other items are separate changes)
- Follows: [0067](0067-compare-manifests.md) for the diff viewer's search keys

## Context

A usability pass found that the full-screen viewers missed keys that
users bring from `less`, mc's viewer and kc's own help viewer:

- `q` did not close the `F3` viewer, the logs viewer or the diff
  viewer, and `Space` did not page them. Both work in the help viewer.
- In the diff viewer `n` goes to the next change, as in mc's diff
  viewer, so the next search match needed `Shift-F7`. On a Mac laptop
  that is `fn`, `Shift` and `F7` together.
- After `PgUp` in the logs viewer nothing said that the view had
  stopped following. New lines only changed the line count in the
  status line.
- Terminals send `DEL` or `^H` for `Backspace`. Bubble Tea reports `^H`
  as `ctrl+h`, which the scope picker, the visibility editor, the node
  action dialogs and Back in the help did not take.

## Decision

1. **`q` closes the `F3`, logs and diff viewers**, the same way `F3`
   and `F10` do; the logs viewer stops its stream.
2. **`Space` pages down and `b` pages up** in the `F3` viewer (also
   paged files) and the logs viewer. The diff viewer keeps `Space` as
   mc's diff viewer has it: the next change, which also moves forward.
3. **In the diff viewer, `n` repeats a search that has matches.** While
   a search is applied and has matches, `n` and `N` go to the next and
   the previous match, as in the `F3` viewer and `less`, and the key bar
   reads `n Next match` and `Space Next change`. `Space`, `Enter`, `p`
   and `Backspace` still step through the changes. Without a search, or
   when it matches nothing, `n` is the next change again. `Shift-F7`
   still works.
4. **The logs viewer says whether it follows.** While the stream is
   live, the status line starts with `following`, or after a scroll up
   with `paused, 12 new lines (End follows)`, counting the lines shown
   below the view since it stopped following. A merged log keeps its
   coverage first. While a search is applied the alert part keeps the
   paused count. An ended or failed stream shows neither.
5. **`ctrl+h` is `Backspace`** in the scope picker (and so the hotlist,
   the history and the namespace and context pickers), the visibility
   editor's filter, the drain dialog's fields, Back in the help, and
   the previous change in the diff viewer.

## Alternatives considered

- **`Space` pages in the diff viewer too.** mc's diff viewer, which kc
  follows there, uses it for the next change, and it already moves
  forward through the diff.
- **A new key for the next match in the diff viewer** (for example
  `C-n`). One more key to learn, where `n` after a search already means
  the next match in every other viewer.
- **`Esc` ends the diff viewer's search so that `n` is the next change
  again.** `Esc` closes the viewer; giving it a second meaning there
  belongs to the Esc question the issue leaves open.
- **A marker in the top line instead of the status line.** The top line
  holds the title and the search summary; the status line already holds
  the stream state.

## Consequences

- `q`, `b` and `Space` are taken in the viewers; a later viewer key
  cannot use them.
- `n` in the diff viewer has two meanings, chosen by whether a search
  has matches; the key bar says which.
- The status line of a live log is ten characters longer while it
  follows.
