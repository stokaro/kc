package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/menubar"
	"github.com/stokaro/kc/tui/modal"
	"github.com/stokaro/kc/tui/overlay"
)

// OverlayMenu draws the open menu bar over the top row of screen, width x
// height cells, and its drop-down with a shadow under the selected title.
// Over a visible menu bar row it covers the idle titles; without one it
// covers the top row of the panels while it is open, as mc does with its
// menu bar hidden. A drop-down anchored under a cell of the screen's own
// top row (menubar.Bar.OpenAnchored) leaves that row as it is. A closed
// bar leaves screen as it is.
func OverlayMenu(bar *menubar.Bar, screen string, width, height int) string {
	if !bar.IsOpen() {
		return screen
	}
	bar.SetWidth(width)
	bar.SetHeight(height)
	if !bar.Anchored() {
		screen = overlay.Composite(bar.RenderBar(width), screen, overlay.Left, overlay.Top, 0, 0)
	}
	if !bar.Dropped() {
		return screen
	}
	x, y, w, h := bar.DropdownBounds()
	base := screen
	screen = overlay.Composite(bar.RenderDropdown(), screen, overlay.Left, overlay.Top, x, y)
	return modal.CastShadow(screen, base, x, y, w, h)
}

// MenuClick returns the menu whose title a left button press on the idle
// menu bar row hit, or -1 for any other event or a press between titles.
// The screen consumes every event on that row, as mc does; the release of
// the click goes to the menu bar the press opened, which ignores it.
func MenuClick(titles []menubar.Menu, msg tea.MouseMsg) int {
	m := msg.Mouse()
	if _, press := msg.(tea.MouseClickMsg); !press || m.Button != tea.MouseLeft {
		return -1
	}
	return menubar.TitleIndex(titles, m.X)
}
