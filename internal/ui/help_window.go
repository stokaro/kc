package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/help"
	tuihelp "github.com/stokaro/kc/tui/help"
)

// helpWindow is tui's help viewer as the content of kc's help dialog. It
// hands the dialog the viewer's key bar and lets the viewer end a search
// before Esc closes the dialog.
type helpWindow struct{ *tuihelp.Viewer }

// newHelpWindow returns a help window on kc's pages, showing page.
func newHelpWindow(page help.ID) helpWindow {
	return helpWindow{tuihelp.NewViewer(help.Book(), page)}
}

// Update keeps the window, not the bare viewer, as the dialog's content.
func (w helpWindow) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := w.Viewer.Update(msg)
	return w, cmd
}

// FooterHints is the viewer's key bar.
func (w helpWindow) FooterHints() []FooterHint {
	hints := w.Viewer.FooterHints()
	out := make([]FooterHint, len(hints))
	for i, h := range hints {
		out[i] = FooterHint(h)
	}
	return out
}

// HandleModalEscape ends a search instead of closing the window.
func (w helpWindow) HandleModalEscape(key tea.KeyMsg) (bool, tea.Cmd) {
	return w.HandleEscape(key)
}
