package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/overlay"
)

// MinPanelRows is the height Layout.Render draws the panels at, at least,
// when the other rows leave less: a frame still shows on a tiny screen.
const MinPanelRows = 3

// Layout is the arrangement of the screen from top to bottom: the menu bar
// row, the panels, the rows the program adds under them (kc puts its
// command line there), the shell line and the function key bar. A toast
// takes the row of the function key bar and no row of its own.
type Layout struct {
	// Width and Height are the size of the screen.
	Width, Height int
	// MenuBar keeps the top row for the menu bar.
	MenuBar bool
	// Extra is the number of rows between the panels and the shell line.
	Extra int
	// Shell is the height of the shell line, 0 without one.
	Shell int
}

// MenuRows is the number of rows above the panels: 1 with the menu bar,
// else 0.
func (l Layout) MenuRows() int {
	if l.MenuBar {
		return 1
	}
	return 0
}

// PanelsHeight is the height the panels get: the rows the menu bar, the
// extra rows, the shell line and the function key bar leave, 0 at least.
// The program sizes its panels to it.
func (l Layout) PanelsHeight() int {
	return max(l.Height-l.MenuRows()-l.Extra-l.Shell-1, 0)
}

// DrawHeight is the height Render draws the panels at: PanelsHeight, but
// at least MinPanelRows.
func (l Layout) DrawHeight() int {
	return max(l.PanelsHeight(), MinPanelRows)
}

// Frame is the content of one frame of the screen, for Layout.Render.
type Frame struct {
	// Menu is the menu bar row, drawn when Layout.MenuBar is set.
	Menu string
	// Left and Right are the panels, drawn DrawHeight rows high. A panel
	// given as "" is left out, as a hidden panel is.
	Left, Right string
	// Extra are the rows under the panels, Layout.Extra of them.
	Extra []string
	// Shell is the shell line, drawn when Layout.Shell is more than 0.
	Shell string
	// Keys is the function key bar, or a toast in its place.
	Keys string
	// Over is drawn over the middle of the frame, such as a busy marker;
	// "" draws nothing.
	Over string
	// PanelCursor is the cursor of a panel's widget, relative to the
	// panel's content, and PanelX the first column of that panel.
	PanelCursor *tea.Cursor
	PanelX      int
	// ShellCursor is the cursor of the shell line, relative to it. The
	// panel's cursor wins when both are set.
	ShellCursor *tea.Cursor
}

// Render draws f in the layout: the parts joined top to bottom, the
// panels side by side, and Over in the middle. It returns the cursor moved
// to its place on the screen, nil when f has none.
func (l Layout) Render(f Frame) (string, *tea.Cursor) {
	var panels string
	switch {
	case f.Left == "":
		panels = f.Right
	case f.Right == "":
		panels = f.Left
	default:
		panels = lipgloss.JoinHorizontal(lipgloss.Top, f.Left, f.Right)
	}
	parts := make([]string, 0, 4+len(f.Extra))
	if l.MenuBar {
		parts = append(parts, f.Menu)
	}
	parts = append(parts, panels)
	parts = append(parts, f.Extra...)
	if l.Shell > 0 {
		parts = append(parts, f.Shell)
	}
	parts = append(parts, f.Keys)
	view := lipgloss.JoinVertical(lipgloss.Left, parts...)
	if f.Over != "" {
		view = overlay.Composite(f.Over, view, overlay.Center, overlay.Center, 0, 0)
	}
	switch {
	case f.PanelCursor != nil:
		// The content of a panel starts inside its border.
		return view, moveCursor(f.PanelCursor, f.PanelX+1, l.MenuRows()+1)
	case f.ShellCursor != nil:
		return view, moveCursor(f.ShellCursor, 0, l.MenuRows()+l.DrawHeight()+l.Extra)
	}
	return view, nil
}

// moveCursor returns a copy of c moved by dx columns and dy rows.
func moveCursor(c *tea.Cursor, dx, dy int) *tea.Cursor {
	moved := tea.NewCursor(c.X+dx, c.Y+dy)
	moved.Blink = c.Blink
	moved.Color = c.Color
	moved.Shape = c.Shape
	return moved
}

// FullScreen draws the shell over the whole screen, height rows: its view
// cut or padded to all rows but the last, and bar on the last row. The
// cursor stays above the bar.
func FullScreen(view tea.View, bar string, height int) (string, *tea.Cursor) {
	lines := strings.Split(view.Content, "\n")
	rows := max(height-1, 1)
	if len(lines) > rows {
		lines = lines[:rows]
	} else if len(lines) < rows {
		// Padding keeps the bar on the last row.
		lines = append(lines, make([]string, rows-len(lines))...)
	}
	content := lipgloss.JoinVertical(lipgloss.Left, strings.Join(lines, "\n"), bar)
	c := view.Cursor
	if c == nil {
		return content, nil
	}
	y := min(max(c.Y, 0), rows-1)
	return content, moveCursor(c, 0, y-c.Y)
}

// Split divides total columns between the left and the right panel by
// their shares in percent, after NormalizePercents. A panel at 100% takes
// every column and hides the other; otherwise the left panel gets its
// share, rounded, and the right one the rest, and a panel with a share
// keeps at least one column.
func Split(total, leftPercent, rightPercent int) (left, right int) {
	if total <= 0 {
		return 0, 0
	}
	leftPercent, rightPercent = NormalizePercents(leftPercent, rightPercent)
	if leftPercent >= 100 {
		return total, 0
	}
	if rightPercent >= 100 {
		return 0, total
	}
	if leftPercent > 0 {
		left = (total*leftPercent + 50) / 100
		if left <= 0 {
			left = 1
		}
		if left >= total {
			left = total - 1
		}
	}
	// left is now in [0, total-1], so the right panel keeps at least one
	// column.
	return left, total - left
}

// NormalizePercents makes the shares of the two panels add up to 100,
// each in 0..100: two zeros are an even split, and the left share decides
// unless it is 0. A share of 100 hides the other panel.
func NormalizePercents(left, right int) (leftPercent, rightPercent int) {
	left = clampPercent(left)
	right = clampPercent(right)
	switch {
	case left == 0 && right == 0:
		left, right = 50, 50
	case left == 0:
		left = clampPercent(100 - right)
	default:
		if left >= 100 {
			left, right = 100, 0
		} else {
			right = clampPercent(100 - left)
		}
	}
	if right >= 100 {
		left = 0
		right = 100
	}
	return left, right
}

func clampPercent(v int) int {
	return min(max(v, 0), 100)
}
