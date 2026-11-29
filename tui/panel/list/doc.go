// Package list is the list widget of a panel: it draws a panel.Folder
// through a table.BigTable that reads only the rows on screen.
//
// The widget keeps the cursor and the marks by row ID, so both stay on
// their rows when the folder's rows or columns change. It draws rows
// that cannot be entered like files in mc, one space in and dimmer than
// folders, marks the sorted column of a panel.Sorted folder, greys the
// rows of a panel.StaleFolder and alerts in the frame, and says why a
// panel.ProblemFolder lists nothing (Notice). It reports the row under
// the cursor through panel.Deps.SelectionChanged and opens a row on
// Enter through the folder handler (Widget.SetFolderNavHandler).
//
// Insert and C-t mark a row, C-a marks all, "*" inverts the marks, and
// "+" and "-" ask the program for a pattern (panel.MarkGroupRequest) that
// Widget.MarkGroup applies. F1 to F4, F7 and F8 ask the program for a
// panel.Action through panel.Deps.InvokeAction, Enter on a row that is
// not a folder for panel.ActionView. QuickSearch serves the panel's quick
// search.
//
// Hooks let the program take Enter on its own rows, draw its links,
// name rows for the group marks, handle more keys, configure a folder
// before it is shown, and word notices and stale alerts.
package list
