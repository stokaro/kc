package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/help"
)

// The F1 help had no search (#386): a reader had to know which page holds
// a key or a setting. F7 types a text on the last row of the window, Enter
// lists the pages that hold it with links, and F3 comes back to the list.
func TestHelpSearchListsThePagesThatHoldTheText(t *testing.T) {
	t.Parallel()
	a := helpTestApp(t, 100, 30)
	a.showHelp(help.Index)

	helpPress(a, tea.KeyF7)
	helpType(a, "escTimeout")
	screen := helpScreen(a)
	if last := strings.Join(screen, "\n"); !strings.Contains(last, "Search: escTimeout") {
		t.Fatalf("the window does not show the search text:\n%s", last)
	}
	if a.helpViewer.Page() != help.Index {
		t.Fatalf("typing changed the page to %q", a.helpViewer.Page())
	}

	helpPress(a, tea.KeyEnter)
	if a.helpViewer.Page() != help.SearchID {
		t.Fatalf("Enter showed %q, want the search results", a.helpViewer.Page())
	}
	var targets []help.ID
	for _, l := range a.helpViewer.links {
		targets = append(targets, l.target)
	}
	if !slices.Contains(targets, help.TerminalSetup) || !slices.Contains(targets, help.Dashboard) {
		t.Fatalf("results link %v, want Terminal setup and Dashboard among them", targets)
	}

	// Enter follows the selected result; F3 returns to the results.
	helpPress(a, tea.KeyEnter)
	if a.helpViewer.Page() != targets[0] {
		t.Fatalf("Enter on the first result opened %q, want %q", a.helpViewer.Page(), targets[0])
	}
	helpPress(a, tea.KeyF3)
	if a.helpViewer.Page() != help.SearchID || !strings.Contains(a.helpViewer.md, "escTimeout") {
		t.Fatalf("F3 returned to %q:\n%s", a.helpViewer.Page(), a.helpViewer.md)
	}

	// F7 again offers the last text selected, as a prefilled input does:
	// typing replaces it.
	helpPress(a, tea.KeyF7)
	if !a.helpViewer.query.Selected() || a.helpViewer.query.Value() != "escTimeout" {
		t.Fatalf("F7 again: query %q, selected %v", a.helpViewer.query.Value(), a.helpViewer.query.Selected())
	}
	helpType(a, "zz")
	if got := a.helpViewer.query.Value(); got != "zz" {
		t.Fatalf("typing over the selected text gave %q, want zz", got)
	}
	if a.View().Cursor == nil {
		t.Fatal("the search line shows no cursor")
	}
}

// Esc while the search text is typed ends the search; the window stays.
// Letters that are keys of the window (q closes it) are search text.
func TestHelpSearchEscEndsTheSearchOnly(t *testing.T) {
	t.Parallel()
	a := helpTestApp(t, 100, 30)
	a.showHelp(help.Panels)
	helpType(a, "/")
	helpType(a, "quit")
	if a.helpViewer.query.Value() != "quit" || a.modalManager.TopName() != helpModalName {
		t.Fatalf("query %q, top %q: q must be text while searching", a.helpViewer.query.Value(), a.modalManager.TopName())
	}
	helpPress(a, tea.KeyEscape)
	if a.helpViewer.searching {
		t.Fatal("Esc did not end the search")
	}
	if a.modalManager.TopName() != helpModalName || a.helpViewer.Page() != help.Panels {
		t.Fatalf("Esc closed the help or changed the page: top %q, page %q", a.modalManager.TopName(), a.helpViewer.Page())
	}
	helpPress(a, tea.KeyEscape)
	if a.modalManager.IsModalVisible() {
		t.Fatal("Esc after the search did not close the help")
	}
}
