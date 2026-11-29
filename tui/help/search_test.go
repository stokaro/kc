package help_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stokaro/kc/tui/help"
)

func TestSearch(t *testing.T) {
	t.Parallel()
	b := testBook(t)
	matches := b.Search("PORT forward")
	if len(matches) != 1 || matches[0].Page.ID != "panels" || matches[0].Count != 2 {
		t.Fatalf("Search(PORT forward) = %+v, want panels with 2 matches", matches)
	}
	if line := matches[0].Line; !strings.Contains(strings.ToLower(line), "port forward") || strings.ContainsAny(line, "`[]") {
		t.Fatalf("the match quotes %q: it must hold the text, without markup", line)
	}

	// The pages whose title holds the text come first, then the most
	// matches, then by title.
	matches = b.Search("row filter")
	var got []string
	for _, m := range matches {
		got = append(got, string(m.Page.ID))
	}
	if strings.Join(got, " ") != "row-filter index panels" {
		t.Fatalf("Search(row filter) ranks %v, want row-filter (title) first", got)
	}

	// A link counts by its text, not its target.
	if got := b.Search("row-filter.md"); len(got) != 0 {
		t.Errorf("Search(row-filter.md) found %d pages; link targets must not count", len(got))
	}
	if got := b.Search("  "); got != nil {
		t.Errorf("an empty search found %d pages", len(got))
	}
}

// A long line is quoted around the match, cut at spaces, with an ellipsis
// where it was cut.
func TestSearchQuotesAnExcerpt(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("filler words go here ", 10) + "the needle sits in the middle " + strings.Repeat("and more words follow ", 10)
	b, err := help.NewBook(fstest.MapFS{"long.md": {Data: []byte("# Long\n\n" + long + "\n")}})
	if err != nil {
		t.Fatal(err)
	}
	m := b.Search("needle")
	if len(m) != 1 {
		t.Fatalf("Search(needle) = %+v", m)
	}
	line := m[0].Line
	if !strings.HasPrefix(line, "…") || !strings.HasSuffix(line, "…") || !strings.Contains(line, "the needle sits") {
		t.Fatalf("excerpt %q", line)
	}
	if n := len([]rune(line)); n > 66 {
		t.Fatalf("excerpt of %d runes: %q", n, line)
	}
	inner := strings.Trim(line, "…")
	if strings.HasPrefix(inner, " ") || strings.HasSuffix(inner, " ") {
		t.Fatalf("excerpt %q is not cut at spaces", line)
	}
}

func TestSearchPage(t *testing.T) {
	t.Parallel()
	b := testBook(t)
	md := b.SearchPage("  row   filter ")
	if !strings.HasPrefix(md, "# Search: `row filter`\n") {
		t.Fatalf("page starts %q", strings.SplitN(md, "\n", 2)[0])
	}
	if !strings.Contains(md, "3 pages hold `row filter`, the best match first.") {
		t.Fatalf("page:\n%s", md)
	}
	links := help.Links(md)
	if len(links) != 3 || links[0].Target != "row-filter" {
		t.Fatalf("links %+v, want the three pages, row-filter first", links)
	}
	if one := b.SearchPage("Midnight"); !strings.Contains(one, "One page holds `Midnight`.") || !strings.Contains(one, "1 match") {
		t.Fatalf("page for one match:\n%s", one)
	}
	none := b.SearchPage("no page holds `this`")
	if !strings.Contains(none, "No page holds") || strings.Count(none, "`")%2 != 0 {
		t.Fatalf("page for no match:\n%s", none)
	}
	if links := help.Links(none); len(links) != 1 || links[0].Target != help.Index {
		t.Fatalf("page for no match links %+v, want the index", links)
	}
}
