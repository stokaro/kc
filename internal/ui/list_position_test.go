package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/internal/hotlist"
	navui "github.com/stokaro/kc/internal/navigation"
	"github.com/stokaro/kc/tui/table"
)

// newPositionApp returns an App without a cluster whose left panel lists
// the pods p01 to p<n> in namespace shop.
func newPositionApp(t *testing.T, n int) (*App, *lateFolder) {
	t.Helper()
	ctx := t.Context()
	root := newLateFolder()
	for i := 1; i <= n; i++ {
		root.add(followObjectRow("shop", fmt.Sprintf("p%02d", i)))
	}
	app := NewApp()
	t.Cleanup(app.cancel)
	app.hotlistPath = filepath.Join(t.TempDir(), hotlist.FileName)
	model, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	app = model.(*App)
	app.leftNav = navui.NewNavigator(root)
	app.rightNav = navui.NewNavigator(newLateFolder())
	app.leftPanel.UseFolder(ctx, true)
	app.rightPanel.UseFolder(ctx, true)
	app.syncPanelWithNavigator(0)
	app.syncPanelWithNavigator(1)
	app.setActivePanel(0, "test")
	return app, root
}

// removeRows takes the named rows out of the folder and delivers the
// refresh the folder's watch asks for, as after F8 or a delete by someone
// else. No key is pressed.
func removeRows(t *testing.T, app *App, root *lateFolder, ids ...string) {
	t.Helper()
	root.mu.Lock()
	root.rows = slices.DeleteFunc(root.rows, func(r table.Row) bool {
		id, _, _, _ := r.Columns()
		return slices.Contains(ids, id)
	})
	root.mu.Unlock()
	root.Refresh()
	_, cmd := app.Update(FolderDirtyMsg{PanelIdx: 0})
	settle(t, app, cmd)
}

// listStatus returns the left panel's mini status, the line under the
// list, and its bottom border, which carries the cursor's position.
func listStatus(t *testing.T, app *App) (status, border string) {
	t.Helper()
	app.View()
	p := app.leftPanel
	frameWidth, frameHeight := p.FrameSize()
	if frameWidth <= 0 || frameHeight <= 0 {
		t.Fatalf("the left panel has no frame size (%dx%d)", frameWidth, frameHeight)
	}
	lines := strings.Split(ansi.Strip(p.Render(t.Context(), frameWidth, frameHeight, true)), "\n")
	if len(lines) < 2 {
		t.Fatalf("the left panel has %d lines", len(lines))
	}
	return lines[len(lines)-2], lines[len(lines)-1]
}

func checkPosition(t *testing.T, app *App, wantRow, wantPos string) {
	t.Helper()
	if row := app.leftPanel.currentSelectionID(t.Context()); row != wantRow {
		t.Errorf("the cursor is on %q, want %q", row, wantRow)
	}
	status, border := listStatus(t, app)
	if !strings.Contains(border, " "+wantPos+" •") {
		t.Errorf("the border reads %q, want the position %s", border, wantPos)
	}
	if !strings.Contains(status, wantRow) || strings.Contains(status, "items") {
		t.Errorf("the mini status reads %q, want the row %s", status, wantRow)
	}
}

// Rows that leave above the cursor move the cursor's position at once: the
// border and the mini status name the row the cursor stays on, not the
// row that now has its old index (#391).
func TestRemovedRowsAboveTheCursorUpdateThePosition(t *testing.T) {
	app, root := newPositionApp(t, 10)
	for range 7 {
		sendKey(t, app, tea.KeyPressMsg{Code: tea.KeyDown})
	}
	checkPosition(t, app, "p08", "8/10")

	removeRows(t, app, root, "p01", "p02")
	checkPosition(t, app, "p08", "6/8")
}

// Removing the last row while the cursor is on it puts the cursor on the
// new last row, and the status shows that row, not "0/N items" (#391).
func TestRemovingTheLastRowMovesTheCursorToTheNewLastRow(t *testing.T) {
	app, root := newPositionApp(t, 10)
	sendKey(t, app, tea.KeyPressMsg{Code: tea.KeyEnd})
	checkPosition(t, app, "p10", "10/10")

	removeRows(t, app, root, "p10")
	checkPosition(t, app, "p09", "9/9")
}
