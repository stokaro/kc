package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/internal/models"
)

// statusRow is a folder row with details for the status line.
type statusRow struct {
	*models.RowItem
	details string
}

func (r statusRow) Details() string { return r.details }

func statusFolder(details map[string]string, n int) *stubFolder {
	items := make([]models.Item, 0, n)
	for i := range n {
		id := fmt.Sprintf("row-%02d", i)
		d := details[id]
		if d == "" {
			d = "short " + id
		}
		items = append(items, statusRow{RowItem: models.NewRowItem(id, []string{id}, []string{id}, nil), details: d})
	}
	return newStubFolder(items)
}

// panelScreen renders the app and returns the lines of the left panel.
func panelScreen(t *testing.T, a *App) []string {
	t.Helper()
	a.invalidateView("test")
	lines := strings.Split(ansi.Strip(viewString(a.View())), "\n")
	if len(lines) != a.screenHeight() {
		t.Fatalf("screen has %d lines, want %d", len(lines), a.screenHeight())
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > a.screenWidth() {
			t.Fatalf("line %d is %d cells wide, want at most %d: %q", i, w, a.screenWidth(), l)
		}
		r := []rune(l)
		out[i] = string(r[:min(len(r), a.screenWidth()/2)])
	}
	return out
}

// listedRows counts the folder rows the left panel shows.
func listedRows(lines []string) int {
	n := 0
	for _, l := range lines {
		if strings.Contains(l, "│ row-") {
			n++
		}
	}
	return n
}

// moveTo presses Down or Up in the active panel until row id is under
// the cursor.
func moveTo(t *testing.T, a *App, id string) {
	t.Helper()
	for range 100 {
		cur := a.leftPanel.currentSelectionID(t.Context())
		switch {
		case cur == id:
			return
		case cur < id:
			a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		default:
			a.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		}
	}
	t.Fatalf("cursor never reached %q", id)
}

// The status line shows the whole text of the row under the cursor: a
// text wider than the panel wraps to up to three lines instead of being
// cut. The height grows once and stays while the cursor moves in the
// folder, so the list does not jump; a new folder starts at one line.
func TestStatusLineWrapsAndKeepsItsHeight(t *testing.T) {
	ctx := t.Context()
	a := NewApp()
	setScreenSize(a, 80, 24)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a = model.(*App)
	long := "Container app of pod report-6c9f7d-x2x4q cannot pull its image: ImagePullBackOff, back-off 5m0s"
	tooLong := strings.Repeat("word ", 40) + "END"
	folder := statusFolder(map[string]string{"row-03": long, "row-05": tooLong}, 40)
	a.leftPanel.UseFolder(ctx, true)
	a.leftPanel.SetFolder(ctx, folder, false)
	a.leftPanel.Init()
	a.leftPanel.RefreshFolder(ctx)
	a.screen.SetFocus(0)

	a.leftPanel.SelectByRowID(ctx, "row-00")
	short := panelScreen(t, a)
	if !strings.Contains(strings.Join(short, "\n"), "short row-00") {
		t.Fatalf("status line misses the short text:\n%s", strings.Join(short, "\n"))
	}
	rowsShort := listedRows(short)

	moveTo(t, a, "row-03")
	wrapped := panelScreen(t, a)
	joined := strings.Join(wrapped, " ")
	for word := range strings.FieldsSeq(long) {
		if !strings.Contains(joined, word) {
			t.Errorf("wrapped status line misses %q:\n%s", word, strings.Join(wrapped, "\n"))
		}
	}
	if got := listedRows(wrapped); got != rowsShort-2 {
		t.Errorf("with a three-line status line the panel lists %d rows, want %d:\n%s", got, rowsShort-2, strings.Join(wrapped, "\n"))
	}
	rowsWrapped := listedRows(wrapped)

	// A text longer than three lines ends in "…" on the third.
	moveTo(t, a, "row-05")
	cut := panelScreen(t, a)
	if !strings.Contains(strings.Join(cut, "\n"), "…") || listedRows(cut) != rowsWrapped {
		t.Errorf("an overlong text is not cut on the third line:\n%s", strings.Join(cut, "\n"))
	}

	// Back on a short text, the status line keeps its three lines.
	moveTo(t, a, "row-01")
	back := panelScreen(t, a)
	if got := listedRows(back); got != rowsWrapped {
		t.Errorf("moving to a short text changed the list from %d to %d rows:\n%s", rowsWrapped, got, strings.Join(back, "\n"))
	}

	// Another folder starts with one line again.
	a.leftPanel.SetFolder(ctx, statusFolder(nil, 40), false)
	a.leftPanel.RefreshFolder(ctx)
	a.leftPanel.SelectByRowID(ctx, "row-01")
	if got := listedRows(panelScreen(t, a)); got != rowsShort {
		t.Errorf("a new folder lists %d rows, want %d", got, rowsShort)
	}
}
