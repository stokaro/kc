// Package help shows a book of Markdown pages in a window, as the F1
// help of Midnight Commander does.
//
// A Book is read from an fs.FS: every file "<id>.md" at its root is a
// page, and its first line is the "# Title" heading. Pages link to each
// other with relative links such as [Row filter](row-filter.md), which
// also work when the files are read on a forge. The page index.md (Index)
// is the table of contents, and help.md (Help) explains the help itself.
// A program usually embeds its pages:
//
//	//go:embed pages/*.md
//	var files embed.FS
//
//	sub, _ := fs.Sub(files, "pages")
//	book, err := help.NewBook(sub)
//
// Book.Search finds the pages that hold a text, the pages whose title
// holds it first, and Book.SearchPage turns the result into a page with
// a link to each match. Book.Check reports broken links; a program runs
// it in a test of its pages.
//
// A Viewer is a tea.Model that shows the book. Its text wraps at
// MaxTextWidth or the width it gets, whichever is less, so a window of
// WindowWidth columns is wide enough. Tab and Shift-Tab select links in
// mc's colors (black on cyan, the selected one white on blue), Enter or
// a click follows one, F3 returns to the page before, F2 opens the index,
// F1 the page about the help, F7 types a text to search for on the last
// row, and F10 calls the function set with SetClose. The program draws
// the viewer inside a frame, passes it the keys and mouse events of the
// window, draws FooterHints as the key bar, and lets HandleEscape end a
// search before Esc closes the window.
package help
