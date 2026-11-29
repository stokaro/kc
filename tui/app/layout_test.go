package app_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/app"
)

func TestLayoutHeights(t *testing.T) {
	cases := []struct {
		name         string
		l            app.Layout
		panels, draw int
	}{
		{"bare", app.Layout{Height: 24}, 23, 23},
		{"menu bar", app.Layout{Height: 24, MenuBar: true}, 22, 22},
		{"all rows", app.Layout{Height: 24, MenuBar: true, Extra: 2, Shell: 1}, 19, 19},
		{"tiny", app.Layout{Height: 4, MenuBar: true, Shell: 1}, 1, app.MinPanelRows},
		{"none left", app.Layout{Height: 2, Extra: 3}, 0, app.MinPanelRows},
	}
	for _, tc := range cases {
		if got := tc.l.PanelsHeight(); got != tc.panels {
			t.Errorf("%s: PanelsHeight = %d, want %d", tc.name, got, tc.panels)
		}
		if got := tc.l.DrawHeight(); got != tc.draw {
			t.Errorf("%s: DrawHeight = %d, want %d", tc.name, got, tc.draw)
		}
	}
}

// Render stacks the menu bar, the panels side by side, the extra rows, the
// shell line and the key bar; a panel given as "" is left out.
func TestLayoutRenderRows(t *testing.T) {
	l := app.Layout{Width: 4, Height: 7, MenuBar: true, Extra: 1, Shell: 1}
	view, cursor := l.Render(app.Frame{
		Menu:  "menu",
		Left:  "ab\ncd\nef",
		Right: "gh\nij\nkl",
		Extra: []string{"cmd"},
		Shell: "$ ",
		Keys:  "keys",
	})
	want := "menu\nabgh\ncdij\nefkl\ncmd \n$   \nkeys"
	if view != want {
		t.Errorf("view =\n%q\nwant\n%q", view, want)
	}
	if cursor != nil {
		t.Errorf("a frame without cursors returned %v", cursor)
	}

	l.MenuBar, l.Shell, l.Extra = false, 0, 0
	view, _ = l.Render(app.Frame{Menu: "menu", Right: "gh", Shell: "$", Keys: "keys"})
	if view != "gh  \nkeys" {
		t.Errorf("a hidden left panel, no menu bar and no shell line drew %q", view)
	}
}

// The panel's cursor moves inside the panel's border; the shell's cursor
// moves under the panels and the extra rows. The panel's cursor wins.
func TestLayoutRenderCursor(t *testing.T) {
	l := app.Layout{Width: 20, Height: 10, MenuBar: true, Extra: 2, Shell: 1}
	shell := tea.NewCursor(3, 0)
	_, c := l.Render(app.Frame{ShellCursor: shell})
	// One menu row, 5 panel rows and 2 extra rows lie above the shell line.
	if c == nil || c.X != 3 || c.Y != 8 {
		t.Fatalf("shell cursor = %v, want (3, 8)", c)
	}
	if shell.Y != 0 {
		t.Errorf("Render moved the caller's cursor")
	}

	panel := tea.NewCursor(2, 1)
	panel.Shape = tea.CursorBar
	_, c = l.Render(app.Frame{PanelCursor: panel, PanelX: 10, ShellCursor: shell})
	if c == nil || c.X != 13 || c.Y != 3 || c.Shape != tea.CursorBar {
		t.Fatalf("panel cursor = %+v, want (13, 3) with its shape", c)
	}
}

func TestLayoutRenderOver(t *testing.T) {
	l := app.Layout{Width: 5, Height: 3}
	view, _ := l.Render(app.Frame{Left: ".....\n.....", Keys: "-----", Over: "X"})
	if lines := strings.Split(view, "\n"); lines[1] != "..X.." {
		t.Errorf("Over is not in the middle:\n%s", view)
	}
}

// The full-screen shell keeps the bar on the last row and its cursor
// above it, whatever the size of its view.
func TestFullScreen(t *testing.T) {
	v := tea.NewView("a\nb")
	v.Cursor = tea.NewCursor(1, 7)
	view, c := app.FullScreen(v, "bar", 4)
	if view != "a  \nb  \n   \nbar" {
		t.Errorf("short view drew %q", view)
	}
	if c == nil || c.X != 1 || c.Y != 2 {
		t.Errorf("cursor = %v, want (1, 2)", c)
	}

	view, c = app.FullScreen(tea.NewView("1\n2\n3\n4"), "bar", 3)
	if view != "1  \n2  \nbar" {
		t.Errorf("long view drew %q", view)
	}
	if c != nil {
		t.Errorf("a view without a cursor returned %v", c)
	}
}

func TestNormalizePercents(t *testing.T) {
	cases := []struct {
		left, right                 int
		expectedLeft, expectedRight int
	}{
		{0, 0, 50, 50},
		{75, 0, 75, 25},
		{0, 80, 20, 80},
		{120, 10, 100, 0},
		{25, 90, 25, 75},
		{33, 0, 33, 67},
		{0, 100, 0, 100},
		{-5, -5, 50, 50},
	}
	for _, tc := range cases {
		l, r := app.NormalizePercents(tc.left, tc.right)
		if l != tc.expectedLeft || r != tc.expectedRight {
			t.Errorf("NormalizePercents(%d, %d) = (%d, %d), want (%d, %d)", tc.left, tc.right, l, r, tc.expectedLeft, tc.expectedRight)
		}
	}
}

func TestSplit(t *testing.T) {
	cases := []struct {
		total, leftPercent, rightPercent int
		left, right                      int
	}{
		{120, 50, 50, 60, 60},
		{120, 66, 34, 79, 41},
		{80, 100, 0, 80, 0},
		{80, 0, 100, 0, 80},
		{1, 50, 50, 0, 1},
		{2, 1, 99, 1, 1},
		{2, 99, 1, 1, 1},
		{0, 50, 50, 0, 0},
	}
	for _, tc := range cases {
		l, r := app.Split(tc.total, tc.leftPercent, tc.rightPercent)
		if l != tc.left || r != tc.right {
			t.Errorf("Split(%d, %d, %d) = (%d, %d), want (%d, %d)", tc.total, tc.leftPercent, tc.rightPercent, l, r, tc.left, tc.right)
		}
	}
}
