# 0387. Undo in the hotlist instead of a confirmation

- Status: Proposed
- Date: 2026-11-28
- Issue: #387 (the hotlist items)

## Context

In the hotlist (`C-\`), `Del` or `F8` removes an entry and `F4` replaces
the place and settings of a saved view. Both write
`~/.kc/hotlist.yaml` at once, with no confirmation and no undo, so a
key pressed on the wrong row loses a saved view.

An empty hotlist showed `Filter:  (no match)`, which reads as a filter
problem and does not say how to add an entry.

## Decision

1. **`C-z` in the hotlist puts back the last change made by `Del` or
   `F4`.** The message after each says so: `Removed web pods; C-z puts
   it back`, `Updated web pods; C-z puts the old settings back`.
2. **One level.** The undo keeps the whole list from before the change.
   Any later change to the hotlist (`Ins`, `F2`, `F6`, another `Del` or
   `F4`, or the undo itself) ends it, since putting the old list back
   would also drop that change. It lasts for the session, also when the
   hotlist is closed and opened again.
3. **An empty hotlist says how to start**: `No entries yet. Ins adds
   the active panel's place, F2 saves it as a view.` A filter that
   matches nothing still says `(no match)`.

## Alternatives

- **Confirm, as mc does for Delete in its hotlist.** It costs a key on
  every removal, the common case is right, and the hotlist is a list
  people tidy several entries at a time. A red confirmation is used in
  kc for changes to the cluster; the hotlist is a local file.
- **Several levels of undo.** More state for a list that rarely
  changes twice by mistake.
- **A trash list in the file.** Changes the file format for a rare
  case.

## Consequences

- `C-z` means two things: faults only in a panel, undo in the hotlist.
  The hotlist is a dialog, so the panel never sees the key while it is
  open.
- The undo is lost when kc exits.
