package help_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stokaro/kc/internal/help"
	"github.com/stokaro/kc/pkg/appconfig"
)

// declaredIDs returns the values of the ID constants in ids.go.
func declaredIDs(t *testing.T) []help.ID {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "ids.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var ids []help.ID
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			for _, v := range vs.Values {
				lit, ok := v.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					t.Fatalf("constant %s is not a string literal", vs.Names[0].Name)
				}
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, help.ID(s))
			}
		}
	}
	return ids
}

func TestEveryIDHasAPageAndEveryPageAnID(t *testing.T) {
	t.Parallel()
	ids := declaredIDs(t)
	for _, id := range ids {
		if _, ok := help.Lookup(id); !ok {
			t.Errorf("no page topics/%s.md for constant %q", id, id)
		}
	}
	for _, topic := range help.Topics() {
		if !slices.Contains(ids, topic.ID) {
			t.Errorf("page %s.md has no constant in ids.go", topic.ID)
		}
	}
	files, err := filepath.Glob(filepath.Join("topics", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if filepath.Ext(f) != ".md" {
			t.Errorf("%s: topics holds only .md pages", f)
		}
	}
}

func TestPagesAreWellFormed(t *testing.T) {
	t.Parallel()
	for _, topic := range help.Topics() {
		t.Run(string(topic.ID), func(t *testing.T) {
			t.Parallel()
			if topic.Title == "" {
				t.Fatal(`the first line is not a "# Title" heading`)
			}
			if strings.Count(topic.Markdown, "\n# ") > 0 {
				t.Error("a page has one top-level heading")
			}
			if len(strings.TrimSpace(strings.TrimPrefix(topic.Markdown, "# "+topic.Title))) < 40 {
				t.Error("the page has no text")
			}
			for _, link := range help.Links(topic.Markdown) {
				if _, ok := help.Lookup(link.Target); !ok {
					t.Errorf("link %q goes to missing page %q", link.Text, link.Target)
				}
			}
			fenced := false
			for n, line := range strings.Split(topic.Markdown, "\n") {
				if strings.HasPrefix(line, "```") {
					fenced = !fenced
					continue
				}
				if fenced && len([]rune(line)) > 70 {
					t.Errorf("line %d: a code line wider than 70 columns does not fit the window", n+1)
				}
				if !fenced && strings.HasPrefix(strings.TrimSpace(line), "|") {
					t.Errorf("line %d: tables do not fit the help window; use a list", n+1)
				}
			}
		})
	}
}

func TestIndexLinksEveryPage(t *testing.T) {
	t.Parallel()
	index, ok := help.Lookup(help.Index)
	if !ok {
		t.Fatal("no index page")
	}
	linked := make(map[help.ID]bool)
	for _, l := range help.Links(index.Markdown) {
		linked[l.Target] = true
	}
	for _, topic := range help.Topics() {
		if topic.ID != help.Index && !linked[topic.ID] {
			t.Errorf("the index does not link %s", topic.ID)
		}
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

// topics/keys.md is what KeysPage generates from kc's key tables; a key
// added to a table needs the page written again.
func TestKeysPageIsGenerated(t *testing.T) {
	t.Parallel()
	page, ok := help.Lookup(help.Keys)
	if !ok {
		t.Fatal("no Keys page")
	}
	if page.Markdown != help.KeysPage() {
		t.Fatal("topics/keys.md is not what KeysPage generates; run go generate ./internal/help")
	}
}

// The Keys page lists every key kc binds itself, with its Esc form, and
// the function keys with theirs (#386). The keys come from the table that
// keeps custom hotkeys off kc's keys, so a new key is listed or fails here.
func TestKeysPageListsEveryBuiltinKey(t *testing.T) {
	t.Parallel()
	page, ok := help.Lookup(help.Keys)
	if !ok {
		t.Fatal("no Keys page")
	}
	lines := strings.Split(page.Markdown, "\n")
	listed := func(keys ...string) bool {
		for _, line := range lines {
			if !strings.HasPrefix(line, "- ") {
				continue
			}
			all := true
			for _, k := range keys {
				all = all && strings.Contains(line, "`"+k+"`")
			}
			if all {
				return true
			}
		}
		return false
	}
	n := 0
	for key, what := range appconfig.BuiltinHotkeys() {
		n++
		forms := []string{key}
		if letter, ok := strings.CutPrefix(key, "M-"); ok {
			forms = append(forms, "Esc "+letter)
		}
		if !listed(forms...) {
			t.Errorf("the Keys page has no entry for %s (%s)", strings.Join(forms, ", "), what)
		}
	}
	if n < 30 {
		t.Fatalf("BuiltinHotkeys yielded %d keys", n)
	}
	for i := 1; i <= 10; i++ {
		d := strconv.Itoa(i % 10)
		if !listed("F"+strconv.Itoa(i), "Esc "+d, "M-"+d) {
			t.Errorf("the Keys page has no entry for F%d with Esc %s and M-%s", i, d, d)
		}
	}
	if !listed("M-F1", "M-F2", "Esc F1", "Esc F2") {
		t.Error("the Keys page has no entry for the panel options keys")
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	matches := help.Search("port forward")
	if len(matches) < 3 {
		t.Fatalf("Search(port forward) found %d pages", len(matches))
	}
	if first := matches[0].Topic.ID; first != help.PortForward {
		t.Errorf("first match %q, want the page whose title holds the text", first)
	}
	titles := true // the pages whose title holds the text come first
	for i, m := range matches {
		if !strings.Contains(strings.ToLower(m.Line), "port forward") {
			t.Errorf("match %d (%s) quotes %q, which does not hold the text", i, m.Topic.ID, m.Line)
		}
		if strings.ContainsAny(m.Line, "`[]") || len([]rune(m.Line)) > 66 {
			t.Errorf("match %d (%s) quotes %q: markup, or longer than the excerpt", i, m.Topic.ID, m.Line)
		}
		inTitle := strings.Contains(strings.ToLower(m.Topic.Title), "port forward")
		switch {
		case inTitle && !titles:
			t.Errorf("match %d (%s) has the text in its title but ranks below one without", i, m.Topic.ID)
		case !inTitle && !titles && m.Count > matches[i-1].Count:
			t.Errorf("match %d (%s, %d) ranks below one with fewer matches", i, m.Topic.ID, m.Count)
		}
		titles = titles && inTitle
	}
	// A link counts by its text, not its target: "row-filter.md" is in
	// many pages, "row-filter" in the text of none.
	if got := help.Search("row-filter.md"); len(got) != 0 {
		t.Errorf("Search(row-filter.md) found %d pages; link targets must not count", len(got))
	}
	if got := help.Search("  "); got != nil {
		t.Errorf("an empty search found %d pages", len(got))
	}
}

func TestSearchPage(t *testing.T) {
	t.Parallel()
	md := help.SearchPage("Copy path")
	if !strings.HasPrefix(md, "# Search: `Copy path`\n") {
		t.Fatalf("page starts %q", strings.SplitN(md, "\n", 2)[0])
	}
	links := help.Links(md)
	if len(links) == 0 {
		t.Fatalf("no links:\n%s", md)
	}
	for _, l := range links {
		if _, ok := help.Lookup(l.Target); !ok {
			t.Errorf("link %q goes to missing page %q", l.Text, l.Target)
		}
	}
	none := help.SearchPage("no page holds `this`")
	if !strings.Contains(none, "No page holds") || strings.Count(none, "`")%2 != 0 {
		t.Fatalf("page for no match:\n%s", none)
	}
	if links := help.Links(none); len(links) != 1 || links[0].Target != help.Index {
		t.Fatalf("page for no match links %+v, want the index", links)
	}
}
