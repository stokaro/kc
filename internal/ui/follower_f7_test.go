package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	navui "github.com/stokaro/kc/internal/navigation"
)

// F7 does nothing in Describe, Manifest, Logs and Info, as the function
// key bar says by drawing it disabled. The viewer of the first three used
// to open its search, which the keys typed at the panels never reached.
func TestF7DoesNothingInReadOnlyModes(t *testing.T) {
	for _, mode := range []PanelViewMode{PanelModeDescribe, PanelModeManifest, PanelModeLogs, PanelModeInfo} {
		t.Run(modeLabel(mode), func(t *testing.T) {
			ctx := t.Context()
			root := newLateFolder()
			root.add(followObjectRow("shop", "web-0"))
			app := NewApp()
			t.Cleanup(app.cancel)
			app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			app.leftNav = navui.NewNavigator(root)
			app.rightNav = navui.NewNavigator(newLateFolder())
			app.leftPanel.UseFolder(ctx, true)
			app.syncPanelWithNavigator(0)
			app.leftPanel.SelectByRowID(ctx, "web-0")
			app.setPanelMode(ctx, app.rightPanel, mode, "test")
			// The follower takes the pod under the left cursor.
			app.Update(followNoopMsg{})
			app.setActivePanel(1, "test")
			if keys := panelFunctionKeys(app.functionBarState()); keys[6].Key != " 7" || keys[6].Enabled {
				t.Fatalf("function key bar slot 7 = %+v, want 7 disabled", keys[6])
			}

			app.Update(tea.KeyPressMsg{Code: tea.KeyF7})
			text := ansi.Strip(app.rightPanel.Render(ctx, 50, 20, true))
			if strings.Contains(text, "─ Search ─") {
				t.Fatalf("F7 opened the viewer's search:\n%s", text)
			}
			if app.modalManager.IsModalVisible() {
				t.Fatal("F7 opened a dialog")
			}

			// M-7, like Esc 7, is F7. In read-only mode it reaches the
			// panel so that a list can say why it refuses; here there is
			// nothing to refuse.
			app.readOnlyOverride = ReadOnlyForced
			_, cmd := app.Update(tea.KeyPressMsg{Code: '7', Mod: tea.ModAlt})
			if toast := findToast(cmd); toast != nil || app.modalManager.IsModalVisible() {
				t.Fatalf("read-only M-7: toast %+v, dialog %v; want neither", toast, app.modalManager.IsModalVisible())
			}
		})
	}
}
