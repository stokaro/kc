package panel

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// quickSearchStyle is the search text in the panel frame (mc draws it
// black on cyan).
var quickSearchStyle = lipgloss.NewStyle().Background(lipgloss.Cyan).Foreground(lipgloss.Black)

// Searcher is a widget whose rows quick search finds: the list widget of
// ModeList.
type Searcher interface {
	// QuickSearch moves the cursor to the first row whose name starts
	// with prefix, ignoring case, from the cursor on (after it, when
	// next), wrapping around. It reports whether a row matched.
	QuickSearch(ctx context.Context, prefix string, next bool) bool
	// HasRows reports whether the widget shows a row other than "..".
	HasRows() bool
}

// SearchNote is what quick search found outside the rows through
// Hooks.SearchMiss: the reason drawn after the text in the frame, the
// line that replaces the details below the list, and the program's own
// value. kc finds resource types its type list leaves out and keeps the
// type in Value.
type SearchNote struct {
	Why    string
	Footer string
	Value  any
}

// quickSearch is mc's quick search (C-s, M-s): typing jumps to the
// first row whose name starts with the text.
type quickSearch struct {
	active bool
	text   string
	// pending is set while text was typed into a list that had no rows
	// yet: the search runs again when the rows arrive.
	pending bool
	// note is what Hooks.SearchMiss found when no row matches the text.
	note *SearchNote
}

// QuickSearchActive reports whether the panel is in quick search.
func (p *Panel) QuickSearchActive() bool { return p.search.active }

// QuickSearchText returns the text typed into quick search.
func (p *Panel) QuickSearchText() string { return p.search.text }

// SearchNote returns what quick search found outside the rows, if
// anything.
func (p *Panel) SearchNote() (SearchNote, bool) {
	if !p.search.active || p.search.note == nil {
		return SearchNote{}, false
	}
	return *p.search.note, true
}

// searcher returns the list widget when it can be searched.
func (p *Panel) searcher(ctx context.Context) Searcher {
	s, _ := p.Widget(ctx, ModeList).(Searcher)
	return s
}

// StartQuickSearch enters quick search; it works in ModeList only, on a
// widget that is a Searcher.
func (p *Panel) StartQuickSearch(ctx context.Context) bool {
	if p.mode != ModeList || p.searcher(ctx) == nil {
		return false
	}
	p.search = quickSearch{active: true}
	p.InvalidateRenderCache()
	return true
}

// StopQuickSearch leaves quick search.
func (p *Panel) StopQuickSearch() {
	if !p.search.active {
		return
	}
	p.search = quickSearch{}
	p.InvalidateRenderCache()
}

// QuickSearchKey handles a key during quick search. C-s or M-s jumps to
// the next match, Backspace shortens the text, a printable key extends it
// when some row still matches, and Esc ends the search. Any other key ends
// the search and is not handled, so it does its usual job (Enter enters
// the found row).
func (p *Panel) QuickSearchKey(ctx context.Context, key tea.KeyPressMsg) bool {
	if !p.search.active {
		return false
	}
	s := p.searcher(ctx)
	if s == nil {
		p.StopQuickSearch()
		return false
	}
	defer p.InvalidateRenderCache()
	switch key.String() {
	case "ctrl+s", "alt+s":
		if p.search.note != nil {
			p.searchMiss(p.search.text, true)
			return true
		}
		s.QuickSearch(ctx, p.search.text, true)
		return true
	case "esc":
		p.StopQuickSearch()
		return true
	case "backspace", "ctrl+h":
		if r := []rune(p.search.text); len(r) > 0 {
			p.search.text = string(r[:len(r)-1])
			p.search.note = nil
			if !s.QuickSearch(ctx, p.search.text, false) && p.search.text != "" {
				p.searchMiss(p.search.text, false)
			}
		}
		return true
	}
	if k := key.Key(); k.Text != "" && k.Mod&^tea.ModShift == 0 {
		text := p.search.text + k.Text
		switch {
		case s.QuickSearch(ctx, text, false):
			p.search.text, p.search.pending, p.search.note = text, false, nil
		case p.searchMiss(text, false):
			// No row matches, but something the list does not show does.
			p.search.text, p.search.pending = text, false
		case !s.HasRows():
			// A live list may still be loading: keep the text and search
			// when its rows arrive (see ApplyPendingQuickSearch).
			p.search.text, p.search.pending = text, true
		}
		// mc ignores a character that matches no row of a loaded list.
		return true
	}
	p.StopQuickSearch()
	return false
}

// searchMiss asks Hooks.SearchMiss about text and keeps the note it
// returns. It reports whether there was one.
func (p *Panel) searchMiss(text string, next bool) bool {
	if p.hooks.SearchMiss == nil {
		return false
	}
	note, ok := p.hooks.SearchMiss(text, next)
	if !ok {
		return false
	}
	p.search.note = &note
	return true
}

// ApplyPendingQuickSearch runs the search for text typed before the list
// had rows, once it has them. It reports whether the cursor moved. A
// program calls it after the list read new rows.
func (p *Panel) ApplyPendingQuickSearch(ctx context.Context) bool {
	if !p.search.active || !p.search.pending || p.search.text == "" {
		return false
	}
	s := p.searcher(ctx)
	if s == nil || !s.HasRows() {
		return false
	}
	p.search.pending = false
	p.InvalidateRenderCache()
	return s.QuickSearch(ctx, p.search.text, false)
}

// renderQuickSearch is the frame label shown instead of the program's
// labels while searching. A note draws the label in the mark's colors
// with the reason after the text.
func renderQuickSearch(text string, note *SearchNote, dash string, maxWidth int) string {
	if note != nil {
		label := truncateToWidth(" Search: "+text+"_ "+note.Why+" ", max(0, maxWidth-lipgloss.Width(dash)))
		return dash + noteStyle().Render(label)
	}
	label := truncateToWidth(" Search: "+text+"_ ", max(0, maxWidth-lipgloss.Width(dash)))
	return dash + quickSearchStyle.Render(label)
}
