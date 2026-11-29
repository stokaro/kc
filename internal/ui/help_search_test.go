package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/help"
	tuihelp "github.com/stokaro/kc/tui/help"
)

// helpText is the screen's text with each run of blanks as one space:
// the rendered page sets code spans off with a blank on each side.
func helpText(a *App) string {
	return strings.Join(strings.Fields(strings.Join(helpScreen(a), "\n")), " ")
}

// The F1 help had no search (#386): a reader had to know which page holds
// a key or a setting. F7 types a text on the last row of the window, Enter
// lists the pages that hold it with links, and F3 comes back to the list.
// The viewer's search keys are tested in tui/help; this test runs them
// through kc's help dialog on kc's pages.
func TestHelpSearchListsThePagesThatHoldTheText(t *testing.T) {
	t.Parallel()
	a := helpTestApp(t, 100, 30)
	a.showHelp(help.Index)

	helpPress(a, tea.KeyF7)
	helpType(a, "escTimeout")
	screen := helpText(a)
	if !strings.Contains(screen, "Search: escTimeout") {
		t.Fatalf("the window does not show the search text:\n%s", screen)
	}
	if a.helpViewer.Page() != help.Index {
		t.Fatalf("typing changed the page to %q", a.helpViewer.Page())
	}

	helpPress(a, tea.KeyEnter)
	if a.helpViewer.Page() != tuihelp.SearchID {
		t.Fatalf("Enter showed %q, want the search results", a.helpViewer.Page())
	}
	screen = helpText(a)
	for _, want := range []string{"Search: escTimeout", "Terminal setup", "Dashboard"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the results do not show %q:\n%s", want, screen)
		}
	}

	// Enter follows the selected result; F3 returns to the results.
	helpPress(a, tea.KeyEnter)
	first := a.helpViewer.Page()
	if first == tuihelp.SearchID {
		t.Fatal("Enter on the first result stayed on the results")
	}
	if matches := help.Book().Search("escTimeout"); len(matches) == 0 || matches[0].Page.ID != first {
		t.Fatalf("Enter on the first result opened %q, want the best match", first)
	}
	helpPress(a, tea.KeyF3)
	if a.helpViewer.Page() != tuihelp.SearchID || !strings.Contains(helpText(a), "Search: escTimeout") {
		t.Fatalf("F3 returned to %q", a.helpViewer.Page())
	}

	// F7 again offers the last text selected: typing replaces it.
	helpPress(a, tea.KeyF7)
	helpType(a, "zz")
	if screen := helpText(a); !strings.Contains(screen, "Search: zz") || strings.Contains(screen, "Search: escTimeoutzz") {
		t.Fatalf("typing over the offered text:\n%s", screen)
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
	if !strings.Contains(helpText(a), "Search: quit") || a.screen.Modals().TopName() != helpModalName {
		t.Fatalf("top %q: q must be text while searching", a.screen.Modals().TopName())
	}
	helpPress(a, tea.KeyEscape)
	if strings.Contains(helpText(a), "Search: quit") {
		t.Fatal("Esc did not end the search")
	}
	if a.screen.Modals().TopName() != helpModalName || a.helpViewer.Page() != help.Panels {
		t.Fatalf("Esc closed the help or changed the page: top %q, page %q", a.screen.Modals().TopName(), a.helpViewer.Page())
	}
	helpPress(a, tea.KeyEscape)
	if a.screen.Modals().IsVisible() {
		t.Fatal("Esc after the search did not close the help")
	}
}
