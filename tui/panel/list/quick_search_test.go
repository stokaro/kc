package list

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/panel"
	table "github.com/stokaro/kc/tui/table"
)

func TestQuickSearch(t *testing.T) {
	ctx := t.Context()
	row := func(name string) table.Row {
		return newRow(name, []string{"/" + name}, &whiteStyle)
	}
	folder := &rowsFolder{rows: []table.Row{parentRow{}, row("configmaps"), row("Secrets"), row("serviceaccounts"), row("services")}}
	w := New(panel.Deps{}, Hooks{})
	w.UseFolder(true)
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 30, Height: 10})
	w.SetFolder(ctx, folder, true)

	steps := []struct {
		prefix string
		next   bool
		ok     bool
		want   string
	}{
		{prefix: "se", ok: true, want: "Secrets"}, // case-insensitive, first from the top
		{prefix: "se", next: true, ok: true, want: "serviceaccounts"},
		{prefix: "se", next: true, ok: true, want: "services"},
		{prefix: "se", next: true, ok: true, want: "Secrets"}, // wraps
		{prefix: "serv", ok: true, want: "serviceaccounts"},
		{prefix: "x", ok: false, want: "serviceaccounts"},  // no match keeps the selection
		{prefix: "..", ok: false, want: "serviceaccounts"}, // the back row is never found
	}
	for _, s := range steps {
		if got := w.QuickSearch(ctx, s.prefix, s.next); got != s.ok {
			t.Fatalf("QuickSearch(%q, %v) = %v, want %v", s.prefix, s.next, got, s.ok)
		}
		if got := w.CurrentItem(ctx).Name; got != s.want {
			t.Fatalf("after QuickSearch(%q, %v) selected %q, want %q", s.prefix, s.next, got, s.want)
		}
	}
}

// A click reports the row counted from the table header; the first data
// row sits right below it.
func TestClickSelectsRowUnderMouse(t *testing.T) {
	ctx := t.Context()
	var rows []table.Row
	for _, n := range []string{"a", "b", "c"} {
		rows = append(rows, newRow(n, []string{"/" + n}, &whiteStyle))
	}
	w := New(panel.Deps{}, Hooks{})
	w.UseFolder(true)
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 30, Height: 10})
	w.SetFolder(ctx, &rowsFolder{rows: rows}, false)
	for _, c := range []struct {
		row  int
		want string
	}{{2, "b"}, {1, "a"}, {3, "c"}} {
		row, want := c.row, c.want
		w.handleMouse(ctx, panel.MouseMsg{Intent: panel.MouseIntentClick, Row: row, Button: tea.MouseLeft})
		if got := w.CurrentItem(ctx).Name; got != want {
			t.Fatalf("click on row %d selected %q, want %q", row, got, want)
		}
	}
	w.handleMouse(ctx, panel.MouseMsg{Intent: panel.MouseIntentClick, Row: 0, Button: tea.MouseLeft})
	if got := w.CurrentItem(ctx).Name; got != "c" {
		t.Fatalf("a click on the header must not move the selection, got %q", got)
	}
}
