# 0384. M-w comes back from full width, F7 in read-only panels, C-2 and Command, a failed cd stays

- Status: Proposed
- Date: 2026-11-28
- Issue: #384
- Supersedes: in [0040](0040-cd-from-shell-line.md), the panel staying where a failed cd stopped

## Context

Four panel quirks:

- `M-w` widens the active panel through 66%, 75% and 100% and then
  stays at 100%. The other panel is gone, `Tab` does nothing, and
  nothing on screen says how to get it back. Only the panel options
  (`M-F1`, `M-F2`) could, and they open only for a visible panel.
- In a Describe, Manifest or Logs panel the function key bar draws `7`
  disabled, but `F7` reaches the panel's viewer, which opens its search
  dialog. The keys typed next go to the shell line under the panels
  (letters, `Backspace`, `Esc` with an empty line), so the dialog cannot
  be filled or closed with the keys it lists.
- `C-1` and `C-2` step through every mode, so a panel that never ran a
  command goes into an empty Command mode. The panel options and the
  `F9` menus list Command only after a command ran in the panel.
- A `cd` that fails moves the panel anyway. `cd /port-forwards` from a
  list goes to the root and stops there with `unknown resource type
  "port-forwards"`; `cd -n other nope` also changes the namespace scope.
  0040 chose this on purpose: the partial location is valid and often
  useful (`cd pods/typo` ends on pods). A shell's `cd` does not move when
  it fails, and users expect the same of kc's. Marks and the cursor row
  are lost, and the scope change must be undone by hand.

The issue left open whether `F7` in these panels should search or do
nothing, and where the full-width hint goes.

## Decision

1. **`M-w` goes back to 50% after 100%.** The cycle is the next wider of
   25, 33, 50, 66, 75 and 100%, and after 100% both panels at 50%.
   `Esc w` and Options > Panel width do the same.
2. **`Tab` with one panel at full width shows both panels.** Both go to
   50% and the panel that was hidden becomes active, as `Tab` makes the
   other panel active with both shown.
3. **A panel at full width says how to show both.** Its top border ends
   with `M-w or Tab: both panels`, in the style of the type mark
   (`outside Work`). When that does not fit, it says `M-w: both
   panels`; when neither fits, nothing. The path keeps its room first,
   as with the other border marks. The view sets the flag at render
   time from the panel widths, so every way to reach 100% (`M-w`, the
   panel options, the saved layout, `C-u`) shows it.
4. **`F7` does nothing in Describe, Manifest, Logs and Info panels.**
   The panel drops the key before its viewer sees it, so the key does
   what the function key bar says. `M-7` and `Esc 7` in read-only mode,
   which reach the panel so a list can say why it refuses, do nothing
   there too. Search stays in the viewers that own the keyboard: `F3` on
   the row in the list, or `F3` in a Logs panel, opens one.
5. **`C-1` and `C-2` step through the modes the panel offers.** They use
   the same list as the panel options and the menus, so Command comes
   after Info only once a command ran in the panel. A panel in a mode it
   does not offer steps to the first one, List.
6. **A failed `cd` leaves the panel where it was.**
   - Before the walk, kc takes a checkpoint of the panel's navigator: its
     folder stack, with the cursor row of each folder, and folders that
     the walk pops stay open until the walk ends. The panel's cursor
     row, its namespace scope and the target of `cd -` are kept with it.
   - When the walk fails, the navigator rolls back: folders the walk
     opened are closed, the old stack comes back, and the scope and the
     `cd -` target are put back. No history entry is recorded.
   - The walk now shows a folder at the end of the update that entered
     it, not inside the step. A `cd` that fails in that same update (an
     unknown type, a bad scope) never changes what the panel shows: the
     panel keeps its folder, cursor, marks, filter and scroll.
   - A walk that waited showed the folders it entered, as 0040 wants.
     When it fails, the panel lists its old folder again, with the
     cursor on the row it was on. The marks of that folder are lost.
   - A `cd` that changes the scope (`cd -n`, `cd -A`, or `cd ~` from
     another namespace) builds a new navigator. The old one stays open while the walk runs, so a
     rollback reinstalls it with its informers; when the walk succeeds or
     ends otherwise, the old one is closed.
   - A newer `cd`, the user moving the panel, a swap or a context switch
     ends the walk as before; its checkpoint is committed and the
     folders it popped are closed.
   - Other walks keep 0040's rule and stay where they stopped: `kc get
     pods/typo` at start, and opening `/overview`. There the partial
     location is the point of the call.

## Alternatives considered

- **`F7` opens the viewer's search in the panel.** The key routing sends
  letters, digits, `Backspace` and `Esc` to the shell line while it is
  empty or holds text, so the dialog would need its own route through
  `App.handleKeyMsg` that takes keys from the shell line while it is
  open. That is a second modal path in the panels, and `n`, `N` and
  `Shift-F7` (next match) would need the same. The viewer that `F3`
  opens already searches with every key; the read-only panel modes are
  for watching the object while the list moves.
- **Draw `7` enabled as Search in these modes.** It would promise what
  the shell line takes away (above).
- **`M-w` steps down again (100, 75, 66, 50).** Three presses back
  instead of one, and the narrow widths would need `M-w` to turn around
  at 25%. The panel options set any width directly.
- **Keep `M-w` at 100% and only add the hint.** The issue asks for a way
  back by key. `Tab` alone covers it, but a user who pressed `M-w` three
  times tries `M-w` again first.
- **Put the hint in the function key bar or the shell line.** The bar
  shows the keys of the panel and its slots are full; the shell line
  belongs to the shell. The border is where kc marks the panel's state
  (type mark, alert).
- **Restore a failed cd by walking `PanelLocation` again.** It reopens
  folders and waits for informers again, may fail itself, and loses the
  cursor. A checkpoint is exact and costs a copy of the frame slice.
- **Show nothing until the walk ends.** A walk that waits 10 seconds per
  element would show no progress, which 0040 wants.

## Consequences

- A slow failed `cd` loses the marks of the folder it started in. Keeping
  them would mean keeping the panel's list model across the walk; the
  panel shows the folders the walk enters, so it would hold two lists.
- `navigation.Navigator` has `Checkpoint`, `Commit` and `Rollback`. While
  a checkpoint is open, `Back` keeps the folders below it open; `Close`
  commits first, so folders are closed once.
- A scope-changing `cd` keeps the old scope's informers for up to 10
  seconds per element while it waits.
- In read-only mode, `M-4` and `M-8` in a Describe, Manifest, Logs or
  Info panel still show the read-only refusal; that is outside this
  record.
