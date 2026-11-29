package ui

import (
	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
	tuipanel "github.com/stokaro/kc/tui/panel"
)

// PanelViewMode identifies the active widget/view embedded inside a panel.
// tui's panel keeps the mode registry; these are kc's modes.
type PanelViewMode = tuipanel.Mode

const (
	PanelModeList PanelViewMode = iota
	PanelModeDescribe
	PanelModeManifest
	PanelModeCommand
	// PanelModeLogs streams the log of the other panel's selection.
	PanelModeLogs
	// PanelModeInfo shows bars for the load of the other panel's scope, like
	// mc's Info panel.
	PanelModeInfo
)

// PanelWidget abstracts panel content implementations.
type PanelWidget = panelcontent.Widget

// PanelWidgetFactory constructs a widget bound to the provided panel shell.
type PanelWidgetFactory func(*Panel) panelcontent.Widget

var panelModeOrder = []PanelViewMode{PanelModeList, PanelModeDescribe, PanelModeManifest, PanelModeLogs, PanelModeInfo, PanelModeCommand}

// PanelMouseType identifies mouse intents routed to widgets.
type PanelMouseType = panelcontent.MouseIntent

const (
	PanelMouseClick PanelMouseType = panelcontent.MouseIntentClick
	PanelMouseWheel PanelMouseType = panelcontent.MouseIntentWheel
)

// PanelMouseMsg conveys mouse events with panel-relative context.
type PanelMouseMsg = panelcontent.MouseMsg

// NextPanelMode returns the mode after current in modes, a list in the
// order of PanelModeOrder, wrapping to the first. C-1 and C-2 step
// through the modes a panel offers (Panel.AvailableModes), so Command
// comes up only once a command ran in the panel (ADR 0384).
func NextPanelMode(current PanelViewMode, modes []PanelViewMode) PanelViewMode {
	for i, mode := range modes {
		if mode == current {
			return modes[(i+1)%len(modes)]
		}
	}
	if len(modes) == 0 {
		return PanelModeList
	}
	return modes[0]
}

// PanelModeOrder returns the canonical ordering of panel modes.
func PanelModeOrder() []PanelViewMode {
	return append([]PanelViewMode(nil), panelModeOrder...)
}

// modeLabel is the name of a mode in the panel border, the panel options
// and the menu bar.
func modeLabel(mode PanelViewMode) string {
	switch mode {
	case PanelModeList:
		return "List"
	case PanelModeDescribe:
		return "Describe"
	case PanelModeManifest:
		return "Manifest"
	case PanelModeLogs:
		return "Logs"
	case PanelModeInfo:
		return "Info"
	case PanelModeCommand:
		return "Command"
	default:
		return "Unknown"
	}
}
