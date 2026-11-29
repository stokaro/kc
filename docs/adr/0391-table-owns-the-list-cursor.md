# 0391. The table owns the cursor of a folder list

- Status: Accepted; decision 3 and the last consequence are amended by [0439](0439-cursor-row-survives-redraws.md) (the cursor's new place can be below the window, and a redraw keeps its row)
- Date: 2026-11-29
- Issue: #391

## Context

The list widget (`internal/ui/panelcontent/list`) draws a folder through
a `table.BigTable`. Both kept a cursor. The table keeps it by row ID:
when it gets a new list (`SetList`) it moves the cursor to the row's new
index. The widget kept a row index (`Widget.selected`, `Widget.scroll`),
copied from the table after a cursor key or a click.

A refresh (`FolderDirtyMsg`, `Widget.RefreshFolder`) gave the table the
new list and left the widget's index alone. After rows above the cursor
left the list, as after a delete with `F8` or by someone else, the index
pointed at another row or past the end:

- The status line under the list and the position on the border read
  `0/N items` and `0/N` when the cursor was on the last row, or named
  another row (`8/8` and the last row's name instead of `6/8`), until a
  cursor key.
- `Enter` opened the row at the old index, not the highlighted one, and
  quick search started from there.

The mouse wheel moved only the widget's index: the border and the status
line moved, the highlight and the row the panel acts on did not.

When the row under the cursor leaves, the table looks for the row that
takes its place by asking the new list for the rows next to the gone
one. The providers know nothing about a row they no longer have, so the
table kept the cursor's index. That is right for one deleted row. When
the marked rows are deleted with the cursor on one of them, rows above
it leave too, and the same index skips the rows that were below it.

## Decision

1. **The table owns the cursor of a folder list.** The widget reads the
   cursor's index (`BigTable.Cursor`) and the rows shown
   (`BigTable.Viewport`) from the table for the status line, the
   position and the `^`/`v` indicators on the border, `Enter`, quick
   search and the current item. Cursor keys, clicks, the wheel and
   `SelectByRowID` move the table's cursor; nothing copies it back.
   `Widget.selected` and `Widget.scroll` serve only a plain item list
   without a folder.
2. **The wheel moves the cursor as the arrow keys do**, through the
   table.
3. **A cursor whose row left goes to the next row shown below it that
   remains, else to the nearest one shown above it.** `SetList` keeps
   the rows the table showed before the change and looks there, since a
   provider changes its rows in place and the new list cannot tell the
   old order. When none of the shown rows remains, the cursor keeps its
   index within the new bounds, as before. For a single deleted row the
   result does not change: the row below takes its place, and after the
   last row the new last row.

## Alternatives considered

- **Copy the table's cursor into the widget after every list change.**
  It fixes the refresh, but keeps two copies, and every path that moves
  the cursor or changes the list must remember to copy; the wheel
  already did not.
- **Let the widget own the cursor and the table only draw.** The table
  already tracks the row ID, keeps the window and handles the keys.
  Moving that into the widget duplicates it.
- **Keep the index when the cursor's row left, as mc does after a
  reload.** After a delete of marked rows that skips the rows that were
  below the cursor; the issue asks for the row that took its place.
- **Remember the whole old order on each refresh.** It costs a copy of
  every row per refresh. The rows shown are what the user saw and are
  enough to find the row that took the cursor's place.

## Consequences

- The border's indicators and percentage count the rows the table
  shows. The widget's own estimate was one row short, so a list whose
  last row was on screen could show `v` and less than 100%.
- A cursor key no longer scans the whole list for the row the table
  already moved to.
- When a refresh removes every row the table showed, the cursor keeps
  its index.
- Not changed: the table binds its row ID to the row at the cursor's
  index whenever it redraws. A redraw for a resize or a focus change
  that falls between a provider changing its rows and the refresh
  message binds the cursor to the row that now has its index.
