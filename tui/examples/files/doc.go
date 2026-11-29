// Command files is a two-panel file browser in the style of Midnight
// Commander, built only from the packages of this module. It shows how
// they fit together: app.Screen holds two panels, each a panel.Panel with
// the list widget of panel/list over a directory of the local file system
// (a panel.Folder of table rows); the dialogs of package dialog open in
// windows of package modal; the F3 viewer is package viewer; and C-o shows
// the embedded shell of package shell.
//
// Usage:
//
//	files [directory]
//
// Both panels start in the directory, or in the working directory. The
// keys are mc's: Enter opens a directory, and Enter on ".." goes up; Tab
// moves to the other panel; F3 views a file; F7 makes a directory; F8
// deletes the file or directory under the cursor after a question; C-r
// reads both directories again; F9 opens the menu bar; C-o shows the
// shell and hides it again; F10 quits.
//
// The shell starts in the working directory and does not follow the
// panels. It needs a Unix system.
package main
