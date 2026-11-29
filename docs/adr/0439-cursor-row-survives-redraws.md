# 0439. A redraw keeps the cursor's row, and its new place can be below the window

- Status: Proposed
- Date: 2026-11-29
- Issue: #391 (review of #433)
- Amends: decision 3 and the last consequence of
  [0391](0391-table-owns-the-list-cursor.md)

## Context

ADR 0391 put a cursor whose row left on the first row shown below it
that remains, else on the nearest one shown above it. When the cursor
was on the last row shown and more rows followed below the window, the
usual place after Down or PgDn, a delete moved the cursor up. Before
0391 it went down to the row that took its place. With the cursor on
the first row under `..` and the rest of the window deleted, it went up
to `..`, where Enter leaves the folder.

0391 also kept a known limit: every redraw bound the cursor to the row
at its index. More redraws do this than 0391 named:

- The redraw for new columns in the refresh itself. A sort by another
  column moves the sort mark, so the header and the order change in one
  refresh, and the cursor stayed on the row at its old index.
- The redraw after the unmark that follows F8 on marked rows. The unmark
  reads the folder, which can load its new rows before the refresh
  message arrives.

## Decision

1. **When no row shown below the cursor's row remains, the cursor goes
   to the row after the nearest row shown above it that remains.** The
   rows between them left, so that row came after them; it can be below
   the window. When the nearest row above is the new last row, the
   cursor goes there.
2. **Only a move of the cursor decides its row:** a key, `Select` or
   `SetList`. A redraw (a resize, a focus change, new columns, the
   unmark) keeps the row the cursor was on, and the next `SetList` puts
   the cursor back on it. Until then the highlight can stand on the row
   that now has the cursor's index, as before.
3. **A refresh gives the table the new list before the new columns**, so
   the table still has the rows it showed when it looks for the cursor's
   place.
4. **In a panel shorter than the table's least height** (five rows under
   the header) the border counts the rows that fit, not the five.

## Alternatives considered

- **Keep the nearest row above and keep more rows below the window in
  the snapshot.** More reads per refresh for what the order of the new
  list already tells.
- **Let a redraw put the cursor back on its row by ID.** For a row that
  left, only `SetList` knows the new place, since it has the rows the
  table showed; and every redraw would look the row up.

## Consequences

- One deleted row puts the cursor on the row after it, wherever the row
  was in the window, as before 0391; after the last row of the list, on
  the new last row.
- A sort, new usage columns or the unmark after a delete no longer move
  the cursor to another object.
- Code that moves the cursor must do it through a key, `Select` or
  `SetList`; setting the index and redrawing no longer changes the row
  the table keeps.
