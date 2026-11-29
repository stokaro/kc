package app_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/app"
	"github.com/stokaro/kc/tui/menubar"
)

func testMenus() []menubar.Menu {
	run := func() tea.Cmd { return nil }
	return []menubar.Menu{
		{Title: "&Left", Items: []menubar.Item{{Label: "&Listing", Run: run}}},
		{Title: "&File", Items: []menubar.Item{{Label: "&View", Shortcut: "F3", Run: run}}},
	}
}

func TestMenuClick(t *testing.T) {
	menus := testMenus()
	x := strings.Index(ansi.Strip(menubar.RenderTitles(menus, 40)), "File")
	if x < 0 {
		t.Fatal("no File title on the bar")
	}
	click := tea.MouseClickMsg{X: x, Button: tea.MouseLeft}
	if got := app.MenuClick(menus, click); got != 1 {
		t.Errorf("a click on File = %d, want 1", got)
	}
	if got := app.MenuClick(menus, tea.MouseClickMsg{X: x, Button: tea.MouseRight}); got != -1 {
		t.Errorf("a right click = %d, want -1", got)
	}
	if got := app.MenuClick(menus, tea.MouseReleaseMsg{X: x, Button: tea.MouseLeft}); got != -1 {
		t.Errorf("a release = %d, want -1", got)
	}
}

func TestOverlayMenu(t *testing.T) {
	screen := strings.Repeat(strings.Repeat(".", 40)+"\n", 9) + strings.Repeat(".", 40)
	var bar menubar.Bar
	if got := app.OverlayMenu(&bar, screen, 40, 10); got != screen {
		t.Errorf("a closed bar changed the screen")
	}
	bar.OpenAt(testMenus(), 40, 1)
	got := ansi.Strip(app.OverlayMenu(&bar, screen, 40, 10))
	lines := strings.Split(got, "\n")
	if !strings.Contains(lines[0], "Left") || !strings.Contains(lines[0], "File") {
		t.Errorf("the bar is not on the top row: %q", lines[0])
	}
	if !strings.Contains(got, "View") || !strings.Contains(got, "F3") {
		t.Errorf("the drop-down of File is not drawn:\n%s", got)
	}
}
