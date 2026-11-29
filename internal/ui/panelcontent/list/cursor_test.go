package list

import (
	"fmt"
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

// When the cursor's row and every row shown below it leave, the cursor
// goes to the first row after them, below the window, not up to "..",
// where Enter would leave the folder.
func TestRemovingTheRowsBelowTheCursorKeepsItOffTheBackRow(t *testing.T) {
	ctx := t.Context()
	rows := []table.Row{models.BackItem{}}
	for i := 1; i <= 20; i++ {
		rows = append(rows, configMapsFolder(fmt.Sprintf("p%02d", i)).rows...)
	}
	folder := &rowsFolder{rows: rows}
	w := New(panelcontent.WidgetDeps{})
	w.UseFolder(true)
	// Six lines: the column header, "..", p01 to p04.
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 40, Height: 6})
	w.SetFolder(ctx, folder, true)
	w.SelectByRowID(ctx, "p01")

	folder.rows = slices.Delete(folder.rows, 1, 5)
	w.RefreshFolder(ctx)
	if got := w.CurrentSelectionID(ctx); got != "p05" {
		t.Fatalf("the cursor is on %q, want p05", got)
	}
}

// A refresh that brings new rows and a new header at once, as a sort by
// another column does (the sort mark moves), keeps the cursor on its row.
func TestReorderWithNewHeaderKeepsTheCursorRow(t *testing.T) {
	ctx := t.Context()
	var rows []table.Row
	for i := 1; i <= 10; i++ {
		rows = append(rows, configMapsFolder(fmt.Sprintf("p%02d", i)).rows...)
	}
	f := &growingFolder{rows: rows, cols: []table.Column{{Title: " Name↑"}}}
	w := New(panelcontent.WidgetDeps{})
	w.UseFolder(true)
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 40, Height: 14})
	w.SetFolder(ctx, f, false)
	w.SelectByRowID(ctx, "p03")

	slices.Reverse(f.rows)
	f.cols = []table.Column{{Title: " Name↓"}}
	w.RefreshFolder(ctx)
	if got := w.CurrentSelectionID(ctx); got != "p03" {
		t.Fatalf("the cursor is on %q, want p03", got)
	}
	if got := w.FrameInfo(ctx, panelcontent.FrameInfoRequest{Width: 40}).FooterStatus; got != "8/10 • 100%" {
		t.Fatalf("FooterStatus = %q, want 8/10", got)
	}
}

// A refresh that brings a new header and takes the cursor's row and a row
// above it away puts the cursor on the row after it: the table still has
// the rows it showed when it gets the new list.
func TestRemovalWithNewHeaderMovesToTheNextRow(t *testing.T) {
	ctx := t.Context()
	var rows []table.Row
	for i := 1; i <= 10; i++ {
		rows = append(rows, configMapsFolder(fmt.Sprintf("p%02d", i)).rows...)
	}
	f := &growingFolder{rows: rows, cols: []table.Column{{Title: " Name"}}}
	w := New(panelcontent.WidgetDeps{})
	w.UseFolder(true)
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 40, Height: 14})
	w.SetFolder(ctx, f, false)
	w.SelectByRowID(ctx, "p05")

	f.rows = slices.DeleteFunc(f.rows, func(r table.Row) bool {
		id, _, _, _ := r.Columns()
		return id == "p01" || id == "p05"
	})
	f.cols = []table.Column{{Title: " Name"}, {Title: "CPU"}}
	w.RefreshFolder(ctx)
	if got := w.CurrentSelectionID(ctx); got != "p06" {
		t.Fatalf("the cursor is on %q, want p06", got)
	}
}

// A panel shorter than the table's least height shows fewer rows than the
// table has room for; the border counts the rows on screen.
func TestFrameInfoInAShortPanel(t *testing.T) {
	ctx := t.Context()
	w := New(panelcontent.WidgetDeps{})
	w.UseFolder(true)
	// Four lines: the column header and three rows.
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 40, Height: 4})
	w.SetFolder(ctx, configMapsFolder("a", "b", "c", "d", "e"), false)
	info := w.FrameInfo(ctx, panelcontent.FrameInfoRequest{Width: 40})
	if info.FooterStatus != "1/5 • 60%" || info.BottomIndicator != "v" {
		t.Fatalf("FooterStatus = %q, BottomIndicator = %q; want \"1/5 • 60%%\" and more rows below", info.FooterStatus, info.BottomIndicator)
	}
}

// After the wheel, the current item is the row under the cursor even when
// the folder changed its rows since the last frame.
func TestWheelReadsTheFolderRows(t *testing.T) {
	ctx := t.Context()
	f := configMapsFolder("ux-a", "ux-b", "ux-c", "ux-d")
	w := New(panelcontent.WidgetDeps{})
	w.UseFolder(true)
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 40, Height: 10})
	w.SetFolder(ctx, f, false)

	f.rows = f.rows[1:]
	_, _ = w.Update(ctx, panelcontent.MouseMsg{Intent: panelcontent.MouseIntentWheel, DeltaY: 1})
	id := w.CurrentSelectionID(ctx)
	if got := w.CurrentItem(ctx); got == nil || got.Name != id {
		t.Fatalf("the current item is %+v, want the row under the cursor, %s", got, id)
	}
}
