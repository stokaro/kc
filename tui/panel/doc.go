// Package panel holds what a panel shows: the row source a program
// implements for its data.
//
// A panel browses a tree as mc browses directories. Each level is a
// Folder, a list of rows (Item) with columns; a row that is Enterable
// opens the next Folder, and the synthetic ".." row (Back, with the ID
// BackID) goes back. The rows are table rows, so a folder of any length
// serves only the rows on screen, and the panel keeps the cursor and
// the marks by row ID.
//
// The other interfaces are capabilities a folder or a row may have: an
// ExplicitFinder finds rows the folder hides, a FolderRereader reads
// again on C-r, a DirtyObservable reports changed rows, and a Viewable
// row has content for the F3 viewer.
//
// The panel itself, its frame, modes and quick search, moves into this
// package from kc later; see the module's README.
package panel
