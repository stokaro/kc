// Package viewer shows text in a panel or a window, like Midnight
// Commander's F3 viewer: scrolling, syntax highlighting, line wrap, a
// search dialog and selection with the mouse.
//
// Widget holds its text in memory. SetContent sets the text and its
// Metadata; the language, the MIME type or the file name picks the chroma
// lexer, and SetTheme picks the chroma style (AvailableThemes lists the
// ones offered). UpdateContent and SetLines replace the text and keep the
// position and the search. For a log that grows, SetPlainMode turns the
// highlighting off, so that AppendLines and DropFirstLines stay cheap.
// Content of BinaryMIME is shown as a BinaryPreview, so raw bytes never
// reach the terminal.
//
// PagedWidget shows a file too large to hold in memory, as plain text. It
// reads the file through a pagedfile.Source, one block at a time, in
// commands that run off the update loop. Start returns the first reads;
// the program passes every PagedMsg to the widget's Update, also while a
// dialog covers the viewer, and calls Close when the viewer goes away.
//
// Both widgets take key and mouse messages in Update, which reports
// whether it used the message, and draw into a Frame with View. The keys
// follow mc and less: the arrows, PgUp and PgDn (also b and Space), Home
// and End move; F7 or "/" opens the search dialog, and n and N go to the
// next and the previous match; F3, F10 or q close. F2, F4 and closing run
// the callbacks given to SetCallbacks. A mouse selection in a Widget ends
// in a CopyRequestMsg for the program to put on the clipboard.
package viewer
