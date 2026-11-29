package ui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/models"
	"github.com/stokaro/kc/internal/ui/panelcontent"
	tuipanel "github.com/stokaro/kc/tui/panel"
)

// Quick search (C-s, M-s) is tui's: typing jumps to the first row whose
// name starts with the text. kc adds the types a type list does not show:
// when no row matches, the text may name one of them (findHiddenType).

// hiddenTypeMatch is a type quick search found among the types a type list
// does not show, and why it has no row. The panel keeps it as the Value of
// its search note.
type hiddenTypeMatch struct {
	entry models.TypeEntry
	why   string
}

// StartQuickSearch enters quick search; it works on object lists only.
func (p *Panel) StartQuickSearch() bool {
	return p.Panel.StartQuickSearch(context.Background())
}

// QuickSearchKey handles a key during quick search; see
// tuipanel.Panel.QuickSearchKey.
func (p *Panel) QuickSearchKey(key tea.KeyPressMsg) bool {
	if !p.QuickSearchActive() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), panelContextTimeout)
	defer cancel()
	return p.Panel.QuickSearchKey(ctx, key)
}

// HiddenTypeMatch returns the type quick search found among the types the
// panel's type list does not show, if any: Enter opens it.
func (p *Panel) HiddenTypeMatch() (models.TypeEntry, bool) {
	m, ok := p.hiddenMatch()
	return m.entry, ok
}

// hiddenMatch is the hidden type the search note holds, if any.
func (p *Panel) hiddenMatch() (hiddenTypeMatch, bool) {
	note, ok := p.SearchNote()
	if !ok {
		return hiddenTypeMatch{}, false
	}
	m, ok := note.Value.(hiddenTypeMatch)
	return m, ok
}

// findHiddenType looks for a type of the panel's type list whose name
// starts with text and that has no row: the profile leaves it out, or it
// is empty or not accessible. With next it looks after the current match.
// It returns the note for the match, or false when none matches and the
// search keeps the current one.
func (p *Panel) findHiddenType(text string, next bool) (tuipanel.SearchNote, bool) {
	src, ok := p.Folder().(models.TypeCatalogSource)
	if !ok || text == "" {
		return tuipanel.SearchNote{}, false
	}
	catalog := src.TypeCatalog()
	q := strings.ToLower(text)
	var matches []hiddenTypeMatch
	for _, e := range catalog.Entries {
		why := e.Hidden
		if !e.Decision.Included {
			why = "outside " + catalog.Profile.Title()
		}
		if why != "" && strings.HasPrefix(strings.ToLower(e.GVR.Resource), q) {
			matches = append(matches, hiddenTypeMatch{entry: e, why: why})
		}
	}
	if len(matches) == 0 {
		return tuipanel.SearchNote{}, false
	}
	pick := 0
	if current, ok := p.hiddenMatch(); next && ok {
		for i, m := range matches {
			if m.entry.ID == current.entry.ID {
				pick = (i + 1) % len(matches)
			}
		}
	}
	m := matches[pick]
	return tuipanel.SearchNote{Why: m.why, Footer: m.note(), Value: m}, true
}

// note is the footer line of a hidden match: what Enter does, the type
// and why it has no row. Enter comes first, so a narrow panel keeps it.
func (m hiddenTypeMatch) note() string {
	return "Enter opens " + m.entry.GVR.Resource + " (" + m.entry.GVR.GroupVersion().String() + "), " + m.why
}

// quickSearchSelectionChanged records the row the search moved the cursor
// to as the panel's selection. The App tells the other panel after the
// key, as for any other cursor move (App.reportMovedSelections), so the
// returned command is nil; it stays a command for the key handler that
// returns it.
func (p *Panel) quickSearchSelectionChanged() tea.Cmd {
	ctx, cancel := context.WithTimeout(context.Background(), panelContextTimeout)
	defer cancel()
	p.widgetSelectionChanged(ctx, panelcontent.Selection{})
	return nil
}

// startQuickSearch starts quick search in the active panel, unless the
// terminal or a command has the keyboard.
func (a *App) startQuickSearch() bool {
	if a.screen.ShellFull() || a.interactiveCommandActive() || (a.screen.Shell() != nil && a.screen.Shell().HasInput()) {
		return false
	}
	p := a.activePanelRef()
	if p == nil || !p.StartQuickSearch() {
		return false
	}
	a.invalidateView("quick search start")
	return true
}
