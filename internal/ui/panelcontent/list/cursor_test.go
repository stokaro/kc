package list

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	models "github.com/stokaro/kc/internal/models"
	modeltesting "github.com/stokaro/kc/internal/models/testing"
	table "github.com/stokaro/kc/internal/table"
	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
)

// The wheel moves the cursor of a folder list as the arrow keys do: the
// row the panel acts on, the status line and the frame's position move
// together (#391).
func TestWheelMovesTheFolderCursor(t *testing.T) {
	ctx := t.Context()
	w := marksWidget(t, "ux-a", "ux-b", "ux-c")
	for _, step := range []struct {
		deltaY  int
		wantRow string
		wantPos string
	}{
		{1, "ux-b", "2/3 • 100%"},
		{1, "ux-c", "3/3 • 100%"},
		{1, "ux-c", "3/3 • 100%"},
		{-1, "ux-b", "2/3 • 100%"},
	} {
		_, _ = w.Update(ctx, panelcontent.MouseMsg{Intent: panelcontent.MouseIntentWheel, DeltaY: step.deltaY})
		if got := w.CurrentSelectionID(ctx); got != step.wantRow {
			t.Fatalf("wheel %+d: the cursor is on %q, want %q", step.deltaY, got, step.wantRow)
		}
		if got := w.CurrentItem(ctx); got == nil || got.Name != step.wantRow {
			t.Fatalf("wheel %+d: the current item is %+v, want %q", step.deltaY, got, step.wantRow)
		}
		if got := w.FrameInfo(ctx, panelcontent.FrameInfoRequest{Width: 40}).FooterStatus; got != step.wantPos {
			t.Fatalf("wheel %+d: FooterStatus = %q, want %q", step.deltaY, got, step.wantPos)
		}
	}
}

// The border counts the rows the table shows: a list whose rows all fit
// on screen shows no "v" and 100%.
func TestFrameInfoCountsTheRowsTheTableShows(t *testing.T) {
	ctx := t.Context()
	w := New(panelcontent.WidgetDeps{})
	w.UseFolder(true)
	// Six lines: the column header and five rows.
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 40, Height: 6})
	w.SetFolder(ctx, configMapsFolder("a", "b", "c", "d", "e"), false)
	info := w.FrameInfo(ctx, panelcontent.FrameInfoRequest{Width: 40})
	if info.FooterStatus != "1/5 • 100%" || info.BottomIndicator != "─" {
		t.Fatalf("FooterStatus = %q, BottomIndicator = %q; want \"1/5 • 100%%\" and no more rows below", info.FooterStatus, info.BottomIndicator)
	}
}

// Enter opens the row under the cursor after rows above it left the list,
// not the row that now has the cursor's old index (#391).
func TestEnterAfterRowsAboveTheCursorLeft(t *testing.T) {
	ctx := t.Context()
	var rows []table.Row
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		rows = append(rows, modeltesting.NewEnterableItem(n, []string{n}, nil, func() (models.Folder, error) {
			return &rowsFolder{}, nil
		}, models.WhiteStyle()))
	}
	folder := &rowsFolder{rows: rows}
	w := New(panelcontent.WidgetDeps{})
	w.UseFolder(true)
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 30, Height: 10})
	w.SetFolder(ctx, folder, false)
	var entered string
	w.SetFolderNavHandler(func(_ bool, id string, _ models.Folder) { entered = id })

	w.SelectByRowID(ctx, "d")
	folder.rows = slices.Delete(folder.rows, 0, 2)
	w.RefreshFolder(ctx)
	_ = w.Enter(ctx)
	if entered != "d" {
		t.Fatalf("Enter opened %q, want d, the row under the cursor", entered)
	}
}
