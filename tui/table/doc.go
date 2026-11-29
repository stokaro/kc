// Package table shows a long list as a table that reads only the rows on
// screen, for the panels of a two-panel program.
//
// A program describes its data as a List of Rows. A Row has a stable ID,
// plain text cells and an optional style for each cell. A List hands out a
// window of rows by position or next to an ID, so a list of tens of
// thousands of rows costs only the rows the table shows. SliceList and
// LinkedList are ready to use; a program can implement List over its own
// data, such as a cache that changes in the background.
//
// BigTable is the widget. NewBigTable takes the Columns, the List and the
// size of the content area; SetSize changes the size. The program sends
// the key messages of the focused table to UpdateWithContext: Up and Down
// (or k and j), PgUp, PgDn, Home and End move the cursor, Left and Right
// (or h and l) pan a line wider than the table, and Insert or C-t toggles
// the mark of the row under the cursor and moves down. View draws the
// header line and the rows, with no frame around them, so the program
// draws its own.
//
// The cursor and the marks follow row IDs, not positions. After SetList
// with rows added or removed, the cursor stays on its row, or moves to the
// next row that remains when its row is gone. Marks stay on the rows that
// remain.
//
// In ModeScroll, the default, a column is as wide as its title or its
// widest cell on screen, and the line pans when it is wider than the
// table. The Column fields MinWidth, Fill, Keep, CutMiddle, StopAtShare,
// Yield, Whole and Drop say which columns narrow or go first when the
// table is too narrow. ModeFit fits every column into the width instead.
//
// Methods that read rows take a context.Context and pass it to the List.
// A BigTable is not safe for concurrent use; the program owns it on its
// Bubble Tea update loop.
package table
