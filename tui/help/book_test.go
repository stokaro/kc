package help_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stokaro/kc/tui/help"
)

// testPages is a small book: an index, the page about the help and two
// topics that link each other.
func testPages() fstest.MapFS {
	return fstest.MapFS{
		"index.md": {Data: []byte("# Index\n\nThe pages of this book:\n\n" +
			"- [Panels](panels.md)\n- [Row filter](row-filter.md)\n- [Using the help](help.md)\n")},
		"help.md": {Data: []byte("# Using the help\n\nTab selects a link and Enter follows it. " +
			"F3 goes back, F2 opens the [index](index.md).\n")},
		"panels.md": {Data: []byte("# Panels\n\nTwo panels side by side, as Midnight Commander shows " +
			"them. A panel lists rows; the [row filter](row-filter.md) hides some of them. " +
			"A port forward runs until it is stopped.\n\n## Keys\n\n- `Tab`: the other panel\n" +
			"- `C-s`: quick search for a port forward or anything else\n")},
		"row-filter.md": {Data: []byte("# Row filter\n\nThe row filter keeps the rows whose name holds a " +
			"text. Back to the [panels](./panels.md); see also [the web](https://example.com/a.md).\n")},
		"notes.txt":       {Data: []byte("not a page")},
		"drafts/draft.md": {Data: []byte("# Draft\n\nNot at the root.\n")},
	}
}

func testBook(t *testing.T) *help.Book {
	t.Helper()
	b, err := help.NewBook(testPages())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestNewBook(t *testing.T) {
	t.Parallel()
	b := testBook(t)
	var ids []string
	for _, p := range b.Pages() {
		ids = append(ids, string(p.ID))
	}
	if got := strings.Join(ids, " "); got != "help index panels row-filter" {
		t.Fatalf("pages %q, want the .md files at the root, sorted", got)
	}
	p, ok := b.Lookup("row-filter")
	if !ok || p.Title != "Row filter" || !strings.HasPrefix(p.Markdown, "# Row filter\n") {
		t.Fatalf("Lookup(row-filter) = %+v, %v", p, ok)
	}
	if _, ok := b.Lookup("draft"); ok {
		t.Fatal("a page in a subdirectory was read")
	}
	if _, ok := b.Lookup(help.SearchID); ok {
		t.Fatal("the search page has no file")
	}
}

func TestNilBookHasNoPages(t *testing.T) {
	t.Parallel()
	var b *help.Book
	if _, ok := b.Lookup(help.Index); ok || b.Pages() != nil {
		t.Fatal("a nil book has pages")
	}
}

func TestPageWithoutHeadingHasNoTitle(t *testing.T) {
	t.Parallel()
	b, err := help.NewBook(fstest.MapFS{
		"a.md": {Data: []byte("\n\n# Late title\n\ntext\n")},
		"b.md": {Data: []byte("No heading\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := b.Lookup("a"); p.Title != "Late title" {
		t.Errorf("leading blank lines: title %q", p.Title)
	}
	if p, _ := b.Lookup("b"); p.Title != "" {
		t.Errorf("no heading: title %q", p.Title)
	}
}

// failingFS fails to read one file.
type failingFS struct {
	fstest.MapFS
	bad string
}

func (f failingFS) Open(name string) (fs.File, error) {
	if name == f.bad {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return f.MapFS.Open(name)
}

func (f failingFS) ReadFile(name string) ([]byte, error) {
	if name == f.bad {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return f.MapFS.ReadFile(name)
}

func TestNewBookKeepsTheReadablePages(t *testing.T) {
	t.Parallel()
	b, err := help.NewBook(failingFS{MapFS: testPages(), bad: "panels.md"})
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "panels.md") {
		t.Fatalf("error = %v, want one that names panels.md", err)
	}
	if _, ok := b.Lookup("panels"); ok {
		t.Fatal("the unreadable page is in the book")
	}
	if _, ok := b.Lookup("row-filter"); !ok {
		t.Fatal("a readable page is missing")
	}
}

func TestTargetOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		dest string
		want help.ID
		ok   bool
	}{
		{"row-filter.md", "row-filter", true},
		{"./row-filter.md", "row-filter", true},
		{"https://example.com/a.md", "", false},
		{"../README.md", "", false},
		{"row-filter.md#keys", "", false},
		{"row-filter", "", false},
		{".md", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.dest, func(t *testing.T) {
			t.Parallel()
			got, ok := help.TargetOf(tc.dest)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("TargetOf(%q) = %q, %v; want %q, %v", tc.dest, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestLinksAndReplaceLinks(t *testing.T) {
	t.Parallel()
	md := "See [the filter](row-filter.md), ![img](x.png) and [web](https://x.io)."
	links := help.Links(md)
	if len(links) != 1 || links[0] != (help.Link{Text: "the filter", Target: "row-filter"}) {
		t.Fatalf("Links = %+v", links)
	}
	got := help.ReplaceLinks(md, func(text, dest string) string { return "<" + text + "|" + dest + ">" })
	want := "See <the filter|row-filter.md>, ![img](x.png) and <web|https://x.io>."
	if got != want {
		t.Fatalf("ReplaceLinks = %q, want %q", got, want)
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	if err := testBook(t).Check(40); err != nil {
		t.Fatalf("a good book: %v", err)
	}
	pages := testPages()
	pages["broken.md"] = &fstest.MapFile{Data: []byte("No heading. A [lost link](missing.md) and [one](index.md).\n")}
	b, err := help.NewBook(pages)
	if err != nil {
		t.Fatal(err)
	}
	err = b.Check(help.MaxTextWidth)
	if err == nil {
		t.Fatal("Check found nothing in a broken page")
	}
	for _, want := range []string{
		`page broken: the first line is not a "# Title" heading`,
		`page broken: link "lost link" goes to missing page "missing"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "page index") || strings.Contains(err.Error(), "page panels") {
		t.Errorf("error %q names a good page", err)
	}
}
