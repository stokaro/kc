package help

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// viewerPages is a book with an index that links every page, a page long
// enough to scroll, and a link that wraps.
func viewerPages(t *testing.T) *Book {
	t.Helper()
	long := "# Long page\n\n" + strings.Repeat("A line of text that fills the window and wraps around. ", 40) +
		"\n\nAt the end, a link back to the [index of this little book](index.md).\n"
	b, err := NewBook(fstest.MapFS{
		"index.md": {Data: []byte("# Index\n\n- [Panels and object lists](panels.md)\n- [Long page](long.md)\n" +
			"- [Using the help](help.md)\n- [Row filter](row-filter.md)\n")},
		"help.md":       {Data: []byte("# Using the help\n\nTab moves between links. Back to the [index](index.md).\n")},
		"panels.md":     {Data: []byte("# Panels and object lists\n\nTwo panels. The [row filter](row-filter.md) hides rows.\n")},
		"row-filter.md": {Data: []byte("# Row filter\n\nThe escTimeout setting is not here. Back to [panels](panels.md).\n")},
		"long.md":       {Data: []byte(long)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func press(v *Viewer, code rune) tea.Cmd {
	_, cmd := v.Update(tea.KeyPressMsg(tea.Key{Code: code}))
	return cmd
}

func typeText(v *Viewer, s string) {
	for _, r := range s {
		v.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
}

func plainView(v *Viewer) string { return ansi.Strip(v.View().Content) }

func TestViewerLinksPrevIndexHelpAndQuit(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), Index)
	v.SetDimensions(WindowWidth-2, 30)
	closed := false
	v.SetClose(func() tea.Cmd { closed = true; return nil })
	if v.Page() != Index || len(v.links) != 4 || v.focus != 0 {
		t.Fatalf("page %q, %d links, focus %d", v.Page(), len(v.links), v.focus)
	}
	press(v, tea.KeyTab)
	target := v.links[v.focus].target
	if target != "long" {
		t.Fatalf("Tab selected the link to %q, want the second link", target)
	}
	press(v, tea.KeyEnter)
	if v.Page() != target {
		t.Fatalf("Enter on a link to %q shows %q", target, v.Page())
	}
	press(v, tea.KeyF3)
	if v.Page() != Index || v.focus != 1 {
		t.Fatalf("F3 (Prev) shows %q with focus %d, want the index with the link it left by", v.Page(), v.focus)
	}
	press(v, tea.KeyF1)
	if v.Page() != Help {
		t.Fatalf("F1 shows %q, want the page about the help", v.Page())
	}
	press(v, tea.KeyF2)
	if v.Page() != Index {
		t.Fatalf("F2 shows %q, want the index", v.Page())
	}
	press(v, tea.KeyF10)
	if !closed {
		t.Fatal("F10 did not call the close function")
	}
}

func TestViewerBackKeepsTheScrollPosition(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), "long")
	v.SetDimensions(WindowWidth-2, 10)
	if len(v.lines) < 20 {
		t.Fatalf("the long page has %d lines", len(v.lines))
	}
	press(v, tea.KeyEnd)
	end := v.scroll
	if end == 0 {
		t.Fatal("End did not scroll")
	}
	press(v, tea.KeyTab) // the link at the end is on the screen
	press(v, tea.KeyEnter)
	if v.Page() != Index {
		t.Fatalf("the link shows %q", v.Page())
	}
	if !v.Back() || v.Page() != "long" || v.scroll != end {
		t.Fatalf("Back: page %q, scroll %d, want long at %d", v.Page(), v.scroll, end)
	}
	if v.Back() {
		t.Fatal("Back with no history reported true")
	}
}

func TestViewerMissingPageShowsTheIndex(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), "nosuch")
	v.SetDimensions(WindowWidth-2, 20)
	if v.Page() != Index || !strings.Contains(plainView(v), "Panels and object lists") {
		t.Fatalf("page %q, want the index", v.Page())
	}
	v.Open("panels")
	v.Reset("row-filter")
	if v.Back() {
		t.Fatal("Reset kept the history")
	}
}

func TestViewerTextWidth(t *testing.T) {
	t.Parallel()
	b := viewerPages(t)
	for _, tc := range []struct {
		width, want int
	}{
		{0, MaxTextWidth},
		{WindowWidth - 2, MaxTextWidth},
		{300, MaxTextWidth},
		{40, 38},
	} {
		v := NewViewer(b, "long")
		v.SetDimensions(tc.width, 20)
		if got := v.TextWidth(); got != tc.want {
			t.Errorf("width %d: text width %d, want %d", tc.width, got, tc.want)
		}
		for n, line := range v.lines {
			if w := ansi.StringWidth(line); w > tc.want {
				t.Fatalf("width %d: line %d is %d columns wide: %q", tc.width, n, w, ansi.Strip(line))
			}
		}
		if tc.width == 0 {
			continue
		}
		for n, line := range strings.Split(v.View().Content, "\n") {
			if w := ansi.StringWidth(line); w != tc.width {
				t.Fatalf("width %d: view row %d is %d columns", tc.width, n, w)
			}
		}
	}
}

func TestViewerLinkClick(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), Index)
	v.SetDimensions(MaxTextWidth+2*padX, 40)
	l := v.links[2]
	s := l.spans[0]
	v.Update(tea.MouseReleaseMsg(tea.Mouse{X: s.start + padX, Y: s.line - v.scroll, Button: tea.MouseLeft}))
	if v.Page() != l.target {
		t.Fatalf("a click on the link to %q shows %q", l.target, v.Page())
	}
}

func TestViewerLinksAreColored(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), Index)
	v.SetDimensions(MaxTextWidth+2*padX, 20)
	screen := v.View().Content
	on := func(style lipgloss.Style) string {
		seq, _, _ := strings.Cut(style.Render("X"), "X")
		return seq
	}
	if !strings.Contains(screen, linkSelStyle.Render("Panels and object lists")) {
		t.Fatalf("the selected link is not white on blue (%q)", on(linkSelStyle))
	}
	if !strings.Contains(screen, linkStyle.Render("Long page")) {
		t.Fatal("a link is not black on cyan")
	}
}

// A link that wraps has a span on each line, and Tab selects it once.
func TestViewerWrappedLink(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), "long")
	v.SetDimensions(22, 60)
	if len(v.links) != 1 {
		t.Fatalf("%d links, want 1", len(v.links))
	}
	if n := len(v.links[0].spans); n < 2 {
		t.Fatalf("the link has %d spans at 20 columns, want one per line", n)
	}
}

func TestViewerFooterHints(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), Index)
	v.SetDimensions(40, 10)
	enabled := func() map[string]bool {
		m := make(map[string]bool)
		for _, h := range v.FooterHints() {
			m[h.Key+" "+h.Label] = h.Enabled
		}
		return m
	}
	want := map[string]bool{"F1 Help": true, "F2 Index": false, "F3 Prev": false, "F7 Search": true, "F10 Quit": true}
	if got := enabled(); !maps.Equal(got, want) {
		t.Fatalf("on the index: %v, want %v", got, want)
	}
	press(v, tea.KeyF1)
	want = map[string]bool{"F1 Help": false, "F2 Index": true, "F3 Prev": true, "F7 Search": true, "F10 Quit": true}
	if got := enabled(); !maps.Equal(got, want) {
		t.Fatalf("on the help page: %v, want %v", got, want)
	}
	press(v, tea.KeyF7)
	if enabled()["F7 Search"] {
		t.Fatal("F7 is enabled while the search line is open")
	}
}

// F7 types a text on the last row of the window, Enter lists the pages
// that hold it with links, and F3 comes back to the list.
func TestViewerSearchListsThePagesThatHoldTheText(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), Index)
	v.SetDimensions(WindowWidth-2, 20)

	press(v, tea.KeyF7)
	typeText(v, "row filter")
	screen := strings.Split(plainView(v), "\n")
	if last := screen[len(screen)-1]; !strings.Contains(last, "Search: row filter") {
		t.Fatalf("the last row does not show the search text: %q", last)
	}
	if v.Page() != Index {
		t.Fatalf("typing changed the page to %q", v.Page())
	}

	press(v, tea.KeyEnter)
	if v.Page() != SearchID || v.searching {
		t.Fatalf("Enter showed %q (searching %v), want the search results", v.Page(), v.searching)
	}
	var targets []ID
	for _, l := range v.links {
		targets = append(targets, l.target)
	}
	if !slices.Equal(targets, []ID{"row-filter", "index", "panels"}) {
		t.Fatalf("results link %v", targets)
	}

	// Enter follows the selected result; F3 returns to the results.
	press(v, tea.KeyEnter)
	if v.Page() != "row-filter" {
		t.Fatalf("Enter on the first result opened %q", v.Page())
	}
	press(v, tea.KeyF3)
	if v.Page() != SearchID || !strings.Contains(v.md, "row filter") {
		t.Fatalf("F3 returned to %q:\n%s", v.Page(), v.md)
	}

	// F7 again offers the last text selected, as a prefilled input does:
	// typing replaces it.
	press(v, tea.KeyF7)
	if !v.query.Selected() || v.query.Value() != "row filter" {
		t.Fatalf("F7 again: query %q, selected %v", v.query.Value(), v.query.Selected())
	}
	typeText(v, "zz")
	if got := v.query.Value(); got != "zz" {
		t.Fatalf("typing over the selected text gave %q, want zz", got)
	}
	if v.View().Cursor == nil {
		t.Fatal("the search line shows no cursor")
	}
}

// Esc while the search text is typed ends the search, and HandleEscape
// reports that it took the key; without a search the window gets it.
// Letters that are keys of the viewer (q closes it) are search text.
func TestViewerSearchEscape(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), "panels")
	v.SetDimensions(WindowWidth-2, 20)
	closed := false
	v.SetClose(func() tea.Cmd { closed = true; return nil })
	typeText(v, "/quit")
	if v.query.Value() != "quit" || closed {
		t.Fatalf("query %q, closed %v: q must be text while searching", v.query.Value(), closed)
	}
	if handled, _ := v.HandleEscape(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape})); !handled || v.searching {
		t.Fatalf("Esc while searching: handled %v, still searching %v", handled, v.searching)
	}
	if v.Page() != "panels" {
		t.Fatalf("Esc changed the page to %q", v.Page())
	}
	if handled, _ := v.HandleEscape(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape})); handled {
		t.Fatal("Esc without a search must be left to the window")
	}
	// C-g also ends a search, and F10 closes the window from it.
	press(v, tea.KeyF7)
	v.Update(tea.KeyPressMsg(tea.Key{Code: 'g', Mod: tea.ModCtrl}))
	if v.searching {
		t.Fatal("C-g did not end the search")
	}
	press(v, tea.KeyF7)
	press(v, tea.KeyF10)
	if v.searching || !closed {
		t.Fatalf("F10 while searching: searching %v, closed %v", v.searching, closed)
	}
}

func TestViewerEmptySearchStaysOnThePage(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), "panels")
	v.SetDimensions(WindowWidth-2, 20)
	press(v, tea.KeyF7)
	typeText(v, "   ")
	press(v, tea.KeyEnter)
	if v.Page() != "panels" || v.Back() {
		t.Fatalf("an empty search showed %q or left history", v.Page())
	}
}

func TestViewerScrollKeys(t *testing.T) {
	t.Parallel()
	v := NewViewer(viewerPages(t), "long")
	v.SetDimensions(WindowWidth-2, 10)
	press(v, tea.KeyDown)
	if v.scroll != 1 {
		t.Fatalf("Down: scroll %d", v.scroll)
	}
	press(v, tea.KeyPgDown)
	if v.scroll != 1+9 {
		t.Fatalf("PgDn: scroll %d, want a page less one line further", v.scroll)
	}
	v.Update(tea.MouseWheelMsg(tea.Mouse{Button: tea.MouseWheelUp}))
	if v.scroll != 9 {
		t.Fatalf("wheel up: scroll %d", v.scroll)
	}
	press(v, tea.KeyHome)
	if v.scroll != 0 {
		t.Fatalf("Home: scroll %d", v.scroll)
	}
	press(v, tea.KeyUp)
	if v.scroll != 0 {
		t.Fatalf("Up at the top: scroll %d", v.scroll)
	}
	press(v, tea.KeyEnd)
	if want := len(v.lines) - 10; v.scroll != want {
		t.Fatalf("End: scroll %d, want %d", v.scroll, want)
	}
}
