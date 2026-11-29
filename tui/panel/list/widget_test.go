package list

import (
	"context"
	"fmt"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/panel"
	table "github.com/stokaro/kc/tui/table"
)

func TestFrameInfoEmptyList(t *testing.T) {
	w := New(panel.Deps{}, Hooks{})

	info := w.FrameInfo(t.Context(), panel.FrameInfoRequest{Width: 20})
	if info.TopIndicator != "─" || info.BottomIndicator != "─" {
		t.Fatalf("expected default indicators, got top=%q bottom=%q", info.TopIndicator, info.BottomIndicator)
	}
	if info.FooterStatus != "" {
		t.Fatalf("expected empty footer status, got %q", info.FooterStatus)
	}
	if info.SuppressFooter {
		t.Fatalf("expected footer not suppressed")
	}
}

func TestFrameInfoIndicatorsAndStatus(t *testing.T) {
	ctx := t.Context()
	w := New(panel.Deps{}, Hooks{})
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 16, Height: 6})

	items := make([]Item, 10)
	for i := range items {
		items[i] = Item{Name: fmt.Sprintf("item-%d", i+1)}
	}
	w.items = items

	w.selected = 0
	w.scroll = 0
	info := w.FrameInfo(ctx, panel.FrameInfoRequest{Width: 16})
	if info.TopIndicator != "─" {
		t.Fatalf("expected top indicator '─', got %q", info.TopIndicator)
	}
	if info.BottomIndicator != "v" {
		t.Fatalf("expected bottom indicator 'v', got %q", info.BottomIndicator)
	}
	if got := info.FooterStatus; got != "1/10 • 40%" {
		t.Fatalf("expected footer status '1/10 • 40%%', got %q", got)
	}

	w.selected = 6
	w.scroll = 5
	info = w.FrameInfo(ctx, panel.FrameInfoRequest{Width: 16})
	if info.TopIndicator != "^" {
		t.Fatalf("expected top indicator '^', got %q", info.TopIndicator)
	}
	if info.BottomIndicator != "v" {
		t.Fatalf("expected bottom indicator 'v', got %q", info.BottomIndicator)
	}
	if got := info.FooterStatus; got != "7/10 • 90%" {
		t.Fatalf("expected footer status '7/10 • 90%%', got %q", got)
	}
}

// Hooks.Configure sees every folder the list is given, and again on
// Reconfigure, which also reads the rows again.
func TestConfigureHook(t *testing.T) {
	ctx := t.Context()
	var configured []panel.Folder
	w := New(panel.Deps{}, Hooks{Configure: func(f panel.Folder) { configured = append(configured, f) }})
	first := namesFolder("a")
	w.Reconfigure(ctx)
	if len(configured) != 0 {
		t.Fatal("Configure ran without a folder")
	}
	w.UseFolder(true)
	w.SetFolder(ctx, first, false)
	if len(configured) != 1 || configured[0] != first {
		t.Fatalf("Configure saw %v, want the folder", configured)
	}
	first.rows = namesFolder("a", "b").rows
	w.Reconfigure(ctx)
	if len(configured) != 2 || !w.HasRows() || len(w.Items()) != 2 {
		t.Fatalf("Reconfigure: %d calls, %d items; want 2 and the new rows", len(configured), len(w.Items()))
	}
	if w.ShownFolder() != first {
		t.Fatal("ShownFolder is not the folder")
	}
	w.UseFolder(false)
	if w.ShownFolder() != nil {
		t.Fatal("ShownFolder outside folder mode")
	}
}

// Hooks.Enter takes Enter before the list opens the row; Hooks.Key gets
// the keys the list does not use.
func TestEnterAndKeyHooks(t *testing.T) {
	ctx := t.Context()
	var took []string
	opened := ""
	enter := func(row table.Row) (tea.Cmd, bool) {
		id, _, _, _ := row.Columns()
		took = append(took, id)
		if id != "mine" {
			return nil, false
		}
		return func() tea.Msg { return "mine" }, true
	}
	var keys []string
	key := func(_ context.Context, k tea.KeyMsg) (tea.Cmd, bool) {
		keys = append(keys, k.String())
		return nil, k.String() == "ctrl+w"
	}
	f := &rowsFolder{rows: []table.Row{
		parentRow{},
		newDirRow("mine", func() (panel.Folder, error) { return emptyFolder{}, nil }),
		newDirRow("dir", func() (panel.Folder, error) { return emptyFolder{}, nil }),
	}}
	w := New(panel.Deps{}, Hooks{Enter: enter, Key: key})
	w.UseFolder(true)
	_, _ = w.Update(ctx, tea.WindowSizeMsg{Width: 30, Height: 10})
	w.SetFolder(ctx, f, true)
	w.SetFolderNavHandler(func(_ bool, id string, _ panel.Folder) { opened = id })

	w.SelectByRowID(ctx, "mine")
	cmd := w.Enter(ctx)
	if cmd == nil || cmd() != "mine" || opened != "" {
		t.Fatalf("Enter on the hook's row: command %v, opened %q", cmd, opened)
	}
	w.SelectByRowID(ctx, "dir")
	_ = w.Enter(ctx)
	if opened != "dir" {
		t.Fatalf("Enter opened %q, want dir", opened)
	}
	w.SelectByRowID(ctx, panel.BackID)
	_ = w.Enter(ctx)
	if !slices.Equal(took, []string{"mine", "dir"}) {
		t.Fatalf("Enter hook saw %v, want mine and dir, never ..", took)
	}

	if _, handled := w.Update(ctx, tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}); !handled {
		t.Fatal("the key hook did not handle C-w")
	}
	if _, handled := w.Update(ctx, tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl}); handled {
		t.Fatal("a key nobody uses was handled")
	}
	if !slices.Equal(keys, []string{"ctrl+w", "ctrl+q"}) {
		t.Fatalf("key hook saw %v", keys)
	}
}
