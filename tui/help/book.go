package help

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

// ID names a page: the base name of its file without ".md".
type ID string

// Pages the viewer opens by name.
const (
	// Index is the book's table of contents; F2 opens it, and the viewer
	// falls back to it for a page the book lacks.
	Index ID = "index"
	// Help is the page about the help itself; F1 in the viewer opens it.
	Help ID = "help"
	// SearchID names the page SearchPage builds. Book.Lookup does not find
	// it unless the book has a file of that name.
	SearchID ID = "search"
)

// Page is one help page.
type Page struct {
	ID       ID
	Title    string // the text of the first "# " heading
	Markdown string // the whole page, heading included
}

// Link is a link from one page to another.
type Link struct {
	Text   string
	Target ID
}

// Book is a set of help pages. It does not change after NewBook, so its
// methods are safe for concurrent use.
type Book struct {
	pages map[ID]Page
}

// NewBook reads every file at the root of fsys whose name ends in ".md"
// as a page; other files and directories are left out. A page's first
// line is its "# Title" heading. On a read error it returns the pages it
// could read along with an error that names each file it could not.
func NewBook(fsys fs.FS) (*Book, error) {
	b := &Book{pages: make(map[ID]Page)}
	names, err := fs.Glob(fsys, "*.md")
	if err != nil {
		return b, fmt.Errorf("help pages: %w", err)
	}
	var errs []error
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			errs = append(errs, fmt.Errorf("help page %s: %w", name, err))
			continue
		}
		id := ID(strings.TrimSuffix(name, ".md"))
		md := string(data)
		b.pages[id] = Page{ID: id, Title: title(md), Markdown: md}
	}
	return b, errors.Join(errs...)
}

func title(md string) string {
	first, _, _ := strings.Cut(strings.TrimLeft(md, "\n"), "\n")
	if t, ok := strings.CutPrefix(first, "# "); ok {
		return strings.TrimSpace(t)
	}
	return ""
}

// Lookup returns the page id names. A nil book has no pages.
func (b *Book) Lookup(id ID) (Page, bool) {
	if b == nil {
		return Page{}, false
	}
	p, ok := b.pages[id]
	return p, ok
}

// Pages returns every page, sorted by ID.
func (b *Book) Pages() []Page {
	if b == nil {
		return nil
	}
	out := make([]Page, 0, len(b.pages))
	for _, p := range b.pages {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Page) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return out
}

// linkPattern matches an inline markdown link. Images ("![...]") are not
// links; callers skip them by the preceding "!".
var linkPattern = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\s]+)\)`)

// TargetOf returns the page a link destination names: "row-filter.md" and
// "./row-filter.md" name row-filter. Other destinations (URLs, anchors,
// files elsewhere) name no page.
func TargetOf(dest string) (ID, bool) {
	dest = strings.TrimPrefix(dest, "./")
	name, ok := strings.CutSuffix(dest, ".md")
	if !ok || name == "" || strings.ContainsAny(name, "/:#?") {
		return "", false
	}
	return ID(name), true
}

// Links returns the links to other pages in md, in order. Links inside
// code are included; pages keep links out of code.
func Links(md string) []Link {
	var out []Link
	for _, m := range linkPattern.FindAllStringSubmatchIndex(md, -1) {
		if m[0] > 0 && md[m[0]-1] == '!' {
			continue
		}
		if id, ok := TargetOf(md[m[4]:m[5]]); ok {
			out = append(out, Link{Text: md[m[2]:m[3]], Target: id})
		}
	}
	return out
}

// ReplaceLinks rewrites every inline link of md with what repl returns for
// its text and destination. Images stay as they are.
func ReplaceLinks(md string, repl func(text, dest string) string) string {
	var b strings.Builder
	last := 0
	for _, m := range linkPattern.FindAllStringSubmatchIndex(md, -1) {
		if m[0] > 0 && md[m[0]-1] == '!' {
			continue
		}
		b.WriteString(md[last:m[0]])
		b.WriteString(repl(md[m[2]:m[3]], md[m[4]:m[5]]))
		last = m[1]
	}
	b.WriteString(md[last:])
	return b.String()
}
