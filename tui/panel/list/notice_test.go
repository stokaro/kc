package list

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/panel"
	table "github.com/stokaro/kc/tui/table"
)

// problemRowsFolder serves fixed rows and says why it lists no others.
type problemRowsFolder struct {
	rowsFolder
	problem error
}

func (f *problemRowsFolder) ListProblem() error { return f.problem }

var errForbidden = errors.New("forbidden")

const forbiddenHint = "C-r reads again"

// forbiddenNotice is a Notice hook that words errForbidden.
func forbiddenNotice(err error) Notice {
	if errors.Is(err, errForbidden) {
		return Notice{Problem: "Not allowed to list configmaps in team-a (user limited)", Hint: forbiddenHint}
	}
	return Notice{Problem: "Other: " + err.Error()}
}

// renderLines draws w at width x height and returns its lines without
// styles.
func renderLines(ctx context.Context, w *Widget, width, height int) []string {
	v := w.View(ctx, panel.Frame{Size: panel.Size{Width: width, Height: height}})
	return strings.Split(ansi.Strip(v.Content), "\n")
}

func backRow() table.Row {
	return newRow("..", []string{"/.."}, &whiteStyle)
}

func folderWidget(t *testing.T, f panel.Folder, hooks Hooks, width, height int) *Widget {
	t.Helper()
	w := New(panel.Deps{}, hooks)
	w.UseFolder(true)
	_, _ = w.Update(t.Context(), tea.WindowSizeMsg{Width: width, Height: height})
	w.SetFolder(t.Context(), f, false)
	return w
}

func TestFolderNoticeIsDrawnBelowTheRows(t *testing.T) {
	const width, height = 39, 10
	ctx := t.Context()
	w := folderWidget(t, &problemRowsFolder{rows: []table.Row{backRow()}, problem: errForbidden}, Hooks{Notice: forbiddenNotice}, width, height)
	lines := renderLines(ctx, w, width, height)
	if len(lines) != height {
		t.Fatalf("view has %d lines, want %d:\n%s", len(lines), height, strings.Join(lines, "\n"))
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != width {
			t.Errorf("line %d is %d cells wide, want %d: %q", i, got, width, l)
		}
	}
	if !strings.Contains(lines[1], "/..") {
		t.Errorf("line 1 = %q, want the back row above the notice", lines[1])
	}
	// The notice starts on the line after the last row and wraps at the
	// panel's width instead of being cut.
	var text []string
	for _, l := range lines[2:] {
		text = append(text, strings.TrimSpace(l))
	}
	joined := strings.Join(strings.Fields(strings.Join(text, " ")), " ")
	want := "Not allowed to list configmaps in team-a (user limited) " + forbiddenHint
	if !strings.HasPrefix(joined, want) {
		t.Errorf("notice reads %q, want it to start with %q:\n%s", joined, want, strings.Join(lines, "\n"))
	}
	if !strings.HasPrefix(strings.TrimSpace(lines[2]), "Not allowed") {
		t.Errorf("line 2 = %q, want the notice right below the rows", lines[2])
	}
}

// Without a Notice hook the list says the error's text.
func TestFolderNoticeWithoutHook(t *testing.T) {
	ctx := t.Context()
	w := folderWidget(t, &problemRowsFolder{rows: []table.Row{backRow()}, problem: errors.New("cannot list")}, Hooks{}, 39, 10)
	if lines := renderLines(ctx, w, 39, 10); strings.TrimSpace(lines[2]) != "cannot list" {
		t.Errorf("line 2 = %q, want the error's text", lines[2])
	}
}

// Rows that fill the panel leave no line for a notice; the rows are drawn
// as they are.
func TestFolderNoticeYieldsToRows(t *testing.T) {
	const width, height = 39, 6
	ctx := t.Context()
	var rows []table.Row
	for i := range height {
		rows = append(rows, newRow(fmt.Sprint(i), []string{fmt.Sprintf("/row-%d", i)}, &whiteStyle))
	}
	w := folderWidget(t, &problemRowsFolder{rows: rows, problem: errForbidden}, Hooks{Notice: forbiddenNotice}, width, height)
	lines := renderLines(ctx, w, width, height)
	view := strings.Join(lines, "\n")
	if strings.Contains(view, "Not allowed") {
		t.Errorf("a notice was drawn over rows:\n%s", view)
	}
	if !strings.Contains(lines[height-1], "/row-") {
		t.Errorf("last line = %q, want a row", lines[height-1])
	}
}

func TestFolderWithoutProblemDrawsNoNotice(t *testing.T) {
	ctx := t.Context()
	w := folderWidget(t, &problemRowsFolder{rows: []table.Row{backRow()}}, Hooks{Notice: forbiddenNotice}, 39, 10)
	view := strings.Join(renderLines(ctx, w, 39, 10), "\n")
	if strings.Contains(view, forbiddenHint) || strings.Contains(view, "Other") {
		t.Errorf("a list without a problem shows a notice:\n%s", view)
	}
}

// Without a folder, as before kc has a connection, the list says why
// instead of "No items".
func TestNoticeReplacesNoItems(t *testing.T) {
	const width, height = 30, 8
	ctx := t.Context()
	w := New(panel.Deps{}, Hooks{})
	w.SetNotice(Notice{Problem: "Cannot reach 127.0.0.1:6443: connection refused", Hint: "C-r retries"})
	lines := renderLines(ctx, w, width, height)
	view := strings.Join(lines, "\n")
	if strings.Contains(view, "No items") {
		t.Errorf("the list says No items over its notice:\n%s", view)
	}
	if got := strings.TrimSpace(lines[0]); got != "Cannot reach 127.0.0.1:6443:" {
		t.Errorf("line 0 = %q, want the notice wrapped at the width", got)
	}
	if !strings.Contains(view, "connection refused") {
		t.Errorf("the notice lost its cause:\n%s", view)
	}

	w.SetNotice(Notice{})
	if view := strings.Join(renderLines(ctx, w, width, height), "\n"); !strings.Contains(view, "No items") {
		t.Errorf("a cleared notice does not bring back No items:\n%s", view)
	}
}
