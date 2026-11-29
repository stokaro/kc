// Package panel holds one panel of a two-panel program: the row source a
// program implements for its data, the contract of what a panel shows,
// and the Panel with its frame, modes and quick search.
//
// A panel browses a tree as mc browses directories. Each level is a
// Folder, a list of rows (Item) with columns; a row that is Enterable
// opens the next Folder, and the synthetic ".." row (Back, with the ID
// BackID) goes back. The rows are table rows, so a folder of any length
// serves only the rows on screen, and the panel keeps the cursor and
// the marks by row ID.
//
// The other row source interfaces are capabilities a folder or a row may
// have: an ExplicitFinder finds rows the folder hides, a FolderRereader
// reads again on C-r, a DirtyObservable reports changed rows, a Viewable
// row has content for the F3 viewer, a ProblemFolder says why it lists
// nothing, a StaleFolder keeps rows it could not read again, and a Sorted
// folder names the column it is sorted by.
//
// What a panel shows is a Widget: the list of a folder (package
// panel/list) or a view the program adds. A widget draws the inside of
// the frame and may provide more through optional interfaces: the frame
// info (FrameInfoProvider), the details line (FooterProvider), the
// selection (SelectionProvider), a refresh (Refresher, Rereader) and
// more. It asks the program for things through Deps.
//
// A Panel draws the frame around the active widget: the path in the top
// border, an alert and a mark at its right end, the position, the mode
// and the program's labels in the bottom border, and the details line.
// It keeps one widget per Mode, built from the factory the program
// registers, and passes keys and messages to the active one. Quick search
// (StartQuickSearch) moves the cursor of the list to the row whose name
// starts with the typed text. Hooks let the program add to the frame and
// to a mode switch without the panel knowing the program's data.
package panel
