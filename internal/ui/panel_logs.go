package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	logswidget "github.com/stokaro/kc/internal/ui/panelcontent/logs"
)

// logsWidget returns the panel's Logs widget, nil before Logs mode was used.
func (p *Panel) logsWidget() *logswidget.Widget {
	w, _ := p.BuiltWidget(PanelModeLogs).(*logswidget.Widget)
	return w
}

// logsViewerOnlyKeys are keys of the full-screen logs viewer, with their
// names there. A Logs panel has none of them.
var logsViewerOnlyKeys = map[string]string{
	logsFilterKey:    "Filter",
	logsToggleRawKey: "Raw",
	logsFieldsKey:    "Fields",
	logsSourcesKey:   "Sources",
	logsSoloKey:      "Solo",
}

// logsPanelViewerKey answers a key of the logs viewer pressed at a Logs
// panel: it says that the key works in the viewer, which F3 opens on the
// panel's session. In other panels M-d is Requires and M-s quick search;
// a Logs panel gives them the viewer's meaning so that the same key does
// not do two things on the same log (ADR 0387).
func (a *App) logsPanelViewerKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	p := a.activePanelRef()
	if p == nil || p.Mode() != PanelModeLogs || !a.panelKeysFree() {
		return nil, false
	}
	key := press.String()
	name, ok := logsViewerOnlyKeys[key]
	if !ok {
		return nil, false
	}
	text := name + " (M-" + strings.TrimPrefix(key, "alt+") + ") is in the logs viewer: F3 shows this panel's log there"
	return a.ShowInfo(text, 3*time.Second), true
}
