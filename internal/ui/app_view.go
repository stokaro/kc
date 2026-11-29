package ui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	tuiapp "github.com/stokaro/kc/tui/app"
	tuikeys "github.com/stokaro/kc/tui/keys"
	"github.com/stokaro/kc/tui/overlay"
	uistyles "github.com/stokaro/kc/tui/styles"
)

func viewWithCursor(content string, cursor *tea.Cursor) tea.View {
	view := tea.NewView(content)
	view.Cursor = cursor
	return view
}

func viewString(view tea.View) string {
	return view.Content
}

// View renders the application
func (a *App) View() tea.View {
	if a.startup != nil {
		return a.renderStartup()
	}
	if a.nodeShell != nil {
		return a.renderNodeShell()
	}
	if a.dashboardOpen() {
		return a.renderDashboard()
	}
	view, cursor, ok := a.mainViewCache.get()
	if !ok {
		view, cursor = a.screenView()
		a.mainViewCache.set(view, cursor)
	}
	v := viewWithCursor(view, cursor)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// screenView draws the screen (tuiapp.Screen.View): the full-screen
// terminal, the top dialog with the command menu's arrow over it, or the
// panels (mainFrame) with the open menu bar over them. kc's view cache
// decides when to draw, so the screen draws afresh.
func (a *App) screenView() (string, *tea.Cursor) {
	a.screen.Invalidate()
	v := a.screen.View()
	if a.screen.ShellFull() {
		if a.interactiveCommandActive() {
			// A panel command holds the keys; no cursor blinks in the
			// shell.
			return v.Content, nil
		}
		return v.Content, v.Cursor
	}
	content := v.Content
	if a.screen.Modals().IsVisible() {
		content = a.commandMenuArrow(content)
	}
	return content, v.Cursor
}

// commandMenuArrow draws, while the command menu is open, an arrow from its
// window toward the panel whose namespace the selected command takes.
//
//nolint:nestif // the cases depend on each other
func (a *App) commandMenuArrow(modalContent string) string {
	// If command menu is active, draw an external arrow toward the target panel namespace.
	if a.activeCommandSelector != nil && a.screen.Modals().Active() != nil {
		if win, ok := a.screen.Modals().Active().WindowPosition(); ok {
			winX, winY, winW := win.X, win.Y, win.Width
			if a.activeCommandSelector.SelectedIsNamespaced() {
				row := a.activeCommandSelector.SelectedRow()
				leftArrow := "\u25c0"  // ◀
				rightArrow := "\u25b6" // ▶
				arrowHead := rightArrow
				arrowText := fmt.Sprintf("\u2500\u2500\u2500\u2500\u2500\u2500\u2500(ns: %s)\u2500\u2500\u2500\u2500\u2500\u2500\u2500%s", a.activeCommandSelector.TargetNamespace(), arrowHead)
				arrowView := lipgloss.NewStyle().
					Background(lipgloss.Blue).
					Foreground(lipgloss.Color(uistyles.ColorOrange)).
					Bold(true).
					Render(arrowText)
				// Position: to the right of the window, aligned with the selected row.
				dx := winX + winW
				if a.activeCommandSelector.TargetLeft() {
					arrowHead = leftArrow
					arrowText = fmt.Sprintf("%s\u2500\u2500\u2500\u2500\u2500\u2500\u2500(ns: %s)\u2500\u2500\u2500\u2500\u2500\u2500\u2500", arrowHead, a.activeCommandSelector.TargetNamespace())
					arrowView = lipgloss.NewStyle().
						Background(lipgloss.Blue).
						Foreground(lipgloss.Color(uistyles.ColorOrange)).
						Bold(true).
						Render(arrowText)
					dx = winX - lipgloss.Width(arrowText) - 1
				}
				dy := winY + 1 + row
				if dx < a.screenWidth() && dx >= 0 {
					modalContent = overlay.Composite(arrowView, modalContent, overlay.Top, overlay.Left, dx, dy)
				}
			}
		}
	}
	return modalContent
}

// screenWithoutDialogs renders what View shows when no dialog is open.
func (a *App) screenWithoutDialogs() string {
	switch {
	case a.startup != nil:
		return viewString(a.renderStartup())
	case a.nodeShell != nil:
		return viewString(a.renderNodeShell())
	case a.dashboardOpen():
		return a.dashboardScreen()
	case a.screen.ShellFull():
		view, _ := a.renderTerminalView()
		return view
	}
	view, _ := a.renderMainView()
	if a.screen.Menu().IsOpen() {
		view = a.overlayMenuBar(view)
	}
	return view
}

// renderMainView renders the main two-panel view in tui's layout
// (mainFrame).
func (a *App) renderMainView() (string, *tea.Cursor) {
	layout := a.layout()
	return layout.Render(a.mainFrame(layout))
}

// mainFrame is kc's frame at the panels in layout (tuiapp.Options.Frame):
// the visible menu bar, the panels, the configuration error bar and the
// command line, the shell line, and the function key bar with the busy
// marker over the middle.
func (a *App) mainFrame(layout tuiapp.Layout) tuiapp.Frame {
	panelHeight := layout.DrawHeight()
	leftPanelWidth, rightPanelWidth := a.panelWidths()
	// A panel alone on screen says how to bring the other back.
	a.showFullWidth(leftPanelWidth, rightPanelWidth)

	var frame tuiapp.Frame
	renderPanel := func(panel *Panel, width int, focused bool) string {
		if width <= 0 {
			return ""
		}
		if cached, ok := panel.CachedFrame(width, panelHeight, focused); ok {
			return cached
		}
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		defer cancel()
		view := panel.Render(ctx, width, panelHeight, focused)
		if panel == a.activePanelRef() && panel.HasCommandFocus() {
			frame.PanelX = 0
			if panel == a.rightPanel && leftPanelWidth > 0 {
				frame.PanelX = leftPanelWidth
			}
			if cur := panel.widgetCursor(ctx); cur != nil {
				frame.PanelCursor = cur
			}
		}
		return view
	}

	if leftPanelWidth > 0 {
		frame.Left = renderPanel(a.leftPanel, leftPanelWidth, a.activeIndex() == 0)
	}
	if rightPanelWidth > 0 {
		frame.Right = renderPanel(a.rightPanel, rightPanelWidth, a.activeIndex() == 1)
	}
	if layout.Shell > 0 {
		frame.Shell, frame.ShellCursor = a.renderTerminalArea()
	}
	frame.Keys = a.renderFunctionKeys()
	if layout.MenuBar {
		frame.Menu = a.renderIdleMenuBar()
	}
	frame.Extra = a.renderConfigError()
	if a.commandLineHeight() > 0 {
		frame.Extra = append(frame.Extra, a.renderCommandLine())
	}
	frame.Over = a.busy.View()
	return frame
}

// renderTerminalArea renders the inline shell area in the main view
func (a *App) renderTerminalArea() (string, *tea.Cursor) {
	if view, cursor, ok := a.terminalAreaCache.get(); ok {
		if a.interactiveCommandActive() {
			return view, nil
		}
		return view, cursor
	}
	terminalView := a.screen.Shell().View()
	terminalContent := viewString(terminalView)
	cur := terminalView.Cursor
	if a.interactiveCommandActive() {
		cur = nil
	}
	a.terminalAreaCache.set(terminalContent, cur)
	view, cursor, _ := a.terminalAreaCache.get()
	return view, cursor
}

// renderTerminalView renders the full-screen terminal view, with the key
// bar on the last row.
func (a *App) renderTerminalView() (string, *tea.Cursor) {
	tv := a.screen.Shell().View()
	if a.interactiveCommandActive() {
		tv.Cursor = nil
	}
	return tuiapp.FullScreen(tv, a.renderToggleMessage(), a.screenHeight())
}

// renderFunctionKeys renders the function key bar
func (a *App) renderFunctionKeys() string {
	if a.functionBar == nil {
		return ""
	}
	return a.functionBar.Render(a.functionBarState())
}

// functionBarState captures what the function bar shows. Rendering and click
// handling share it so the slots they compute always match.
func (a *App) functionBarState() functionBarState {
	state := functionBarState{
		Width:        a.screenWidth(),
		ToastActive:  a.toast.Visible() && !a.toastOnCommandLine(),
		ToastText:    a.toast.Text(),
		ToastInfo:    a.toast.Info(),
		ShowTerminal: a.screen.ShellFull(),
		ActivePanel:  a.activeIndex(),
		Prefix:       a.screen.Prefixes().Marker(),
	}
	if panel := a.activePanelRef(); panel != nil {
		state.PanelHasCommandFocus = panel.HasCommandFocus()
		state.PanelInteractive = panel.HasInteractiveCommand()
		state.Capabilities = a.capabilitiesForPanel(panel)
		state.PanelMode = panel.Mode()
	}
	if a.screen.Shell() != nil {
		state.TerminalHasInput = a.screen.Shell().HasInput()
	}
	return state
}

// handleFunctionKeyClick maps an x coordinate on the function key bar to a key action.
//
//nolint:gocyclo // one short case per function key
func (a *App) handleFunctionKeyClick(x int) tea.Cmd {
	if a.toast.Visible() && !a.toastOnCommandLine() {
		return nil
	}
	if !a.screen.ShellFull() {
		if p := a.activePanelRef(); p != nil && p.HasCommandFocus() {
			return nil
		}
	}
	if a.screen.ShellFull() {
		if (tuikeys.Bar{Slots: compactFunctionKeys(functionBarState{ShowTerminal: true})}).At(a.screenWidth(), x) < 0 {
			return nil
		}
		a.screen.SetShellFull(false)
		a.invalidateView("function bar return to panels")
		a.invalidateFunctionBar("terminal exit")
		a.invalidateTerminalArea("terminal exit")
		return nil
	}

	state := a.functionBarState()
	keys := panelFunctionKeys(state)
	i := panelFunctionBar(state, keys).At(state.Width, x)
	if i < 0 {
		return nil
	}
	if !keys[i].Enabled && (!a.activePanelRef().environment().ReadOnly || !mutatingFunctionKey(keys[i].ID)) {
		// A grayed key does nothing, except that read-only mode explains
		// why its write keys are grayed.
		return nil
	}
	panel := a.activePanelRef()
	if panel == nil {
		return nil
	}
	invoke := func(action PanelAction) tea.Cmd {
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		defer cancel()
		return panel.invokeActionIfAllowed(ctx, action)
	}
	switch keys[i].ID {
	case functionKeyHelp:
		return invoke(PanelActionHelp)
	case functionKeyView:
		return invoke(PanelActionView)
	case functionKeyEdit:
		return invoke(PanelActionEdit)
	case functionKeyCopy:
		return invoke(PanelActionCopy)
	case functionKeyNamespace:
		return invoke(PanelActionCreateNamespace)
	case functionKeyDelete:
		return invoke(PanelActionDelete)
	case functionKeyCommands:
		return invoke(PanelActionMenu)
	case functionKeyPullDown:
		a.openMenuBar(-1)
		return nil
	case functionKeyQuit:
		return a.requestQuit()
	case functionKeyFocus:
		if a.screen.Shell() == nil || a.screen.Shell().HasInput() {
			return nil
		}
		ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
		defer cancel()
		return panel.FocusCommand(ctx)
	}
	return nil
}

// renderToggleMessage renders the key bar shown under the fullscreen terminal.
func (a *App) renderToggleMessage() string {
	return tuikeys.Bar{Slots: compactFunctionKeys(functionBarState{ShowTerminal: true})}.Render(a.screenWidth())
}
