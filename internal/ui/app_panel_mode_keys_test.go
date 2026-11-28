package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/pkg/appconfig"
)

func TestCtrlOneCyclesLeftPanelMode(t *testing.T) {
	app := NewApp()
	app.width = 80
	app.height = 24

	if app.leftPanel.Mode() != PanelModeList {
		t.Fatalf("expected left panel to start in list mode")
	}

	model, _ := app.Update(tea.KeyPressMsg{Code: '1', Text: "1", Mod: tea.ModCtrl})
	app = model.(*App)

	if got := app.leftPanel.Mode(); got != PanelModeDescribe {
		t.Fatalf("expected left panel mode to cycle to Describe, got %v", got)
	}
}

func TestCtrlTwoCyclesRightPanelMode(t *testing.T) {
	app := NewApp()
	app.width = 80
	app.height = 24

	if app.rightPanel.Mode() != PanelModeList {
		t.Fatalf("expected right panel to start in list mode")
	}

	model, _ := app.Update(tea.KeyPressMsg{Code: '2', Text: "2", Mod: tea.ModCtrl})
	app = model.(*App)

	if got := app.rightPanel.Mode(); got != PanelModeDescribe {
		t.Fatalf("expected right panel mode to cycle to Describe, got %v", got)
	}
}

func TestCtrlCycleSkipsHiddenPanel(t *testing.T) {
	app := NewApp()
	app.width = 80
	app.height = 24

	// Hide right panel
	_ = app.setPanelWidthPercent(1, 100)

	model, _ := app.Update(tea.KeyPressMsg{Code: '2', Text: "2", Mod: tea.ModCtrl})
	app = model.(*App)

	if got := app.rightPanel.Mode(); got != PanelModeList {
		t.Fatalf("expected right panel mode to remain List when hidden, got %v", got)
	}

	// Hide left panel
	_ = app.setPanelWidthPercent(0, 100)

	model, _ = app.Update(tea.KeyPressMsg{Code: '1', Text: "1", Mod: tea.ModCtrl})
	app = model.(*App)

	if got := app.leftPanel.Mode(); got != PanelModeList {
		t.Fatalf("expected left panel mode to remain List when hidden, got %v", got)
	}
}

// C-2 steps through the modes the panel offers: Command comes up only
// after a command ran in the panel, as in the panel options and the
// menus.
func TestCtrlTwoOffersCommandOnlyAfterACommand(t *testing.T) {
	app := NewApp()
	t.Cleanup(app.cancel)
	app.width, app.height = 80, 24
	ctrl2 := tea.KeyPressMsg{Code: '2', Text: "2", Mod: tea.ModCtrl}
	step := func() PanelViewMode {
		t.Helper()
		app.Update(ctrl2)
		return app.rightPanel.Mode()
	}

	for _, want := range []PanelViewMode{PanelModeDescribe, PanelModeManifest, PanelModeLogs, PanelModeInfo, PanelModeList} {
		if got := step(); got != want {
			t.Fatalf("without a command, C-2 went to %s, want %s", modeLabel(got), modeLabel(want))
		}
	}

	app.rightPanel.ShowCommandPlaceholder(t.Context(), appconfig.CommandConfig{Name: "top"}, "not started", "", 0, 0)
	if got := app.rightPanel.Mode(); got != PanelModeCommand {
		t.Fatalf("the command left the panel in %s", modeLabel(got))
	}
	for _, want := range []PanelViewMode{PanelModeList, PanelModeDescribe, PanelModeManifest, PanelModeLogs, PanelModeInfo, PanelModeCommand} {
		if got := step(); got != want {
			t.Fatalf("after a command, C-2 went to %s, want %s", modeLabel(got), modeLabel(want))
		}
	}
}
