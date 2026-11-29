package panel

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// searchList is a list widget over names that quick search can search.
type searchList struct {
	names  []string
	cursor int
	footer string
}

func (l *searchList) Init(context.Context) tea.Cmd                    { return nil }
func (l *searchList) Update(context.Context, tea.Msg) (tea.Cmd, bool) { return nil, false }
func (l *searchList) View(context.Context, Frame) tea.View {
	return tea.NewView(strings.Join(l.names, "\n"))
}
func (l *searchList) SetFocus(context.Context, bool) {}
func (l *searchList) Teardown(context.Context)       {}
func (l *searchList) Footer(context.Context, int) string {
	return l.footer
}

func (l *searchList) QuickSearch(_ context.Context, prefix string, next bool) bool {
	n := len(l.names)
	start := l.cursor
	if next {
		start++
	}
	for k := range n {
		i := (start + k) % n
		if strings.HasPrefix(l.names[i], strings.ToLower(prefix)) {
			l.cursor = i
			return true
		}
	}
	return false
}

func (l *searchList) HasRows() bool { return len(l.names) > 0 }

func (l *searchList) current() string { return l.names[l.cursor] }

func press(s string) tea.KeyPressMsg { return tea.KeyPressMsg{Code: []rune(s)[0], Text: s} }

func TestQuickSearchKeys(t *testing.T) {
	ctx := t.Context()
	list := &searchList{names: []string{"api", "web-1", "web-2", "worker"}}
	p := newListPanel(list)
	if !p.StartQuickSearch(ctx) {
		t.Fatal("quick search did not start")
	}
	steps := []struct {
		key  tea.KeyPressMsg
		text string
		at   string
	}{
		{press("w"), "w", "web-1"},
		{press("e"), "we", "web-1"},
		{press("x"), "we", "web-1"}, // matches no row: ignored, as in mc
		{tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}, "we", "web-2"},
		{tea.KeyPressMsg{Code: tea.KeyBackspace}, "w", "web-2"},
		{press("o"), "wo", "worker"},
	}
	for _, step := range steps {
		if !p.QuickSearchKey(ctx, step.key) {
			t.Fatalf("%q was not handled", step.key.String())
		}
		if p.QuickSearchText() != step.text || list.current() != step.at {
			t.Fatalf("after %q: text %q at %q, want %q at %q", step.key.String(), p.QuickSearchText(), list.current(), step.text, step.at)
		}
	}
	if !p.QuickSearchKey(ctx, tea.KeyPressMsg{Code: tea.KeyEscape}) || p.QuickSearchActive() {
		t.Fatal("Esc must end the search and be consumed")
	}
	p.StartQuickSearch(ctx)
	if p.QuickSearchKey(ctx, tea.KeyPressMsg{Code: tea.KeyEnter}) || p.QuickSearchActive() {
		t.Fatal("Enter must end the search and pass on")
	}
}

// Quick search works on the list only.
func TestQuickSearchOnlyInListMode(t *testing.T) {
	ctx := t.Context()
	p := newListPanel(&searchList{names: []string{"api"}})
	p.RegisterMode(1, "Describe", func() Widget { return &footerStub{} })
	p.SetMode(ctx, 1)
	if p.StartQuickSearch(ctx) {
		t.Fatal("quick search started outside the list")
	}
	p.SetMode(ctx, ModeList)
	if !p.StartQuickSearch(ctx) {
		t.Fatal("quick search did not start in the list")
	}
	// A mouse message ends it.
	p.Update(ctx, tea.MouseClickMsg{})
	if p.QuickSearchActive() {
		t.Fatal("a mouse message did not end quick search")
	}
}

// Text typed into a list without rows waits for them.
func TestQuickSearchWaitsForRows(t *testing.T) {
	ctx := t.Context()
	list := &searchList{}
	p := newListPanel(list)
	p.StartQuickSearch(ctx)
	p.QuickSearchKey(ctx, press("w"))
	if p.QuickSearchText() != "w" {
		t.Fatalf("text %q, want w kept for the rows to come", p.QuickSearchText())
	}
	if p.ApplyPendingQuickSearch(ctx) {
		t.Fatal("the search ran without rows")
	}
	list.names = []string{"api", "web"}
	if !p.ApplyPendingQuickSearch(ctx) || list.current() != "web" {
		t.Fatalf("the search did not run on the rows: at %q", list.current())
	}
	if p.ApplyPendingQuickSearch(ctx) {
		t.Fatal("the search ran twice")
	}
}

// SearchMiss finds what the rows do not show: the frame and the details
// line say so, and C-s asks for the next match.
func TestQuickSearchMiss(t *testing.T) {
	ctx := t.Context()
	list := &searchList{names: []string{"api"}, footer: "api details"}
	hidden := []string{"leases", "limits"}
	pick := 0
	p := New(Hooks{SearchMiss: func(text string, next bool) (SearchNote, bool) {
		if !strings.HasPrefix(text, "l") {
			return SearchNote{}, false
		}
		if next {
			pick = (pick + 1) % len(hidden)
		}
		return SearchNote{Why: "hidden", Footer: "Enter opens " + hidden[pick], Value: hidden[pick]}, true
	}})
	p.RegisterMode(ModeList, "List", func() Widget { return list })
	p.StartQuickSearch(ctx)
	p.QuickSearchKey(ctx, press("l"))
	note, ok := p.SearchNote()
	if !ok || note.Value != "leases" || p.QuickSearchText() != "l" {
		t.Fatalf("note %+v %t, text %q; want leases for l", note, ok, p.QuickSearchText())
	}
	lines := strings.Split(ansi.Strip(p.Render(ctx, 50, 8, true)), "\n")
	if footer := lines[len(lines)-2]; !strings.Contains(footer, "Enter opens leases") {
		t.Errorf("details line %q, want the note's", footer)
	}
	if bottom := lines[len(lines)-1]; !strings.Contains(bottom, "Search: l_ hidden") {
		t.Errorf("bottom border %q, want the search with the reason", bottom)
	}
	p.QuickSearchKey(ctx, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if note, _ := p.SearchNote(); note.Value != "limits" {
		t.Fatalf("C-s gave %v, want limits", note.Value)
	}
	p.QuickSearchKey(ctx, tea.KeyPressMsg{Code: tea.KeyBackspace})
	p.QuickSearchKey(ctx, press("a"))
	if _, ok := p.SearchNote(); ok {
		t.Fatal("a matching row did not end the note")
	}
}
