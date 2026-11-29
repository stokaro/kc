// Package nav moves a panel through folders: the stack of folders it has
// entered, a walk along row IDs, and the history of places it has been.
//
// A Navigator holds the panel.Folder values from the root to the folder
// the panel shows, and the row each one was left through. Its Steps, the
// row IDs entered from the root, describe the place; GoTo walks a fresh
// navigator along them again, which is how a program returns to a place
// after a restart or from a bookmark. A Checkpoint lets a walk that fails
// halfway put the stack back as it was.
//
// A History is the list of places a panel has visited, with Back and
// Forward as in mc's directory history. It is generic over the program's
// location type, which says with Equal when two locations are the same
// place, so a location can carry more than the steps, such as the
// connection it belongs to.
package nav
