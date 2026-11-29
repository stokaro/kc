// Package help holds the help pages that F1 shows: one short markdown page
// per feature, embedded in the binary. A page is topics/<id>.md; its first
// line is the "# Title" heading. Pages link to each other with relative
// links such as [Row filter](row-filter.md), which also work when the files
// are read on GitHub. The pages are a book of the tui help package, which
// also searches them and shows them in the help window.
//
// The pages are the source of truth for how a feature behaves; the README
// links to them. See docs/adr for the layout and the context mapping.
package help

import (
	"embed"
	"io/fs"
	"sync"

	tuihelp "github.com/stokaro/kc/tui/help"
)

//go:embed topics/*.md
var files embed.FS

// ID names a help page: the base name of its file without ".md".
type ID = tuihelp.ID

// Book returns kc's help pages. The pages are embedded, so reading them
// cannot fail at run time; TestEveryIDHasAPageAndEveryPageAnID fails when
// one is missing.
var Book = sync.OnceValue(func() *tuihelp.Book {
	topics, err := fs.Sub(files, "topics")
	if err != nil {
		return &tuihelp.Book{}
	}
	book, _ := tuihelp.NewBook(topics) // embedded pages; see above
	return book
})
