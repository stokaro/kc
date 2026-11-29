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
	if view, cursor, ok := a.mainViewCache.get(); ok {
		v := viewWithCursor(view, cursor)
		v.AltScreen = true
		v.MouseMode = tea.MouseModeCellMotion
		return v
	}
	// In fullscreen terminal mode, only show terminal
	if a.showTerminal {
		terminalView, terminalCursor := a.renderTerminalView()
		a.mainViewCache.set(terminalView, terminalCursor)
		v := viewWithCursor(terminalView, terminalCursor)
		v.AltScreen = true
		v.MouseMode = tea.MouseModeCellMotion
		return v
	}

	// In normal mode, show main view
	mainView, mainCursor := a.renderMainView()

	// Overlay modal if visible
	//nolint:nestif // draws the command menu arrow over the modal; the cases depend on each other
	if a.modalManager.IsVisible() {
		modalView := a.modalManager.View()
		modalCursor := modalView.Cursor
		modalContent := viewString(modalView)

		// If command menu is active, draw an external arrow toward the target panel namespace.
		if a.activeCommandSelector != nil && a.modalManager.Active() != nil {
			if win, ok := a.modalManager.Active().WindowPosition(); ok {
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
					if dx < a.width && dx >= 0 {
						modalContent = overlay.Composite(arrowView, modalContent, overlay.Top, overlay.Left, dx, dy)
					}
				}
			}
		}

		a.mainViewCache.set(modalContent, modalCursor)
		v := viewWithCursor(modalContent, modalCursor)
		v.AltScreen = true
		v.MouseMode = tea.MouseModeCellMotion
		return v
	}

	if a.menuBar.IsOpen() {
		// The menu bar owns the keyboard; no cursor blinks under it.
		mainView, mainCursor = a.overlayMenuBar(mainView), nil
	}
	a.mainViewCache.set(mainView, mainCursor)
	v := viewWithCursor(mainView, mainCursor)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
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
	case a.showTerminal:
		view, _ := a.renderTerminalView()
		return view
	}
	view, _ := a.renderMainView()
	if a.menuBar.IsOpen() {
		view = a.overlayMenuBar(view)
	}
	return view
}

// renderMainView renders the main two-panel view in tui's layout: the
// visible menu bar, the panels, the configuration error bar and the
// command line, the shell line, and the function key bar with the busy
// marker over the middle.
func (a *App) renderMainView() (string, *tea.Cursor) {
	layout := a.layout()
	panelHeight := layout.DrawHeight()
	leftPanelWidth, rightPanelWidth := a.panelWidthsFor(a.width)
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
		frame.Left = renderPanel(a.leftPanel, leftPanelWidth, a.activePanel == 0)
	}
	if rightPanelWidth > 0 {
		frame.Right = renderPanel(a.rightPanel, rightPanelWidth, a.activePanel == 1)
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
	return layout.Render(frame)
}

// renderTerminalArea renders the inline shell area in the main view
func (a *App) renderTerminalArea() (string, *tea.Cursor) {
	if view, cursor, ok := a.terminalAreaCache.get(); ok {
		if a.interactiveCommandActive() {
			return view, nil
		}
		return view, cursor
	}
	terminalView := a.terminal.View()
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
	tv := a.terminal.View()
	if a.interactiveCommandActive() {
		tv.Cursor = nil
	}
	return tuiapp.FullScreen(tv, a.renderToggleMessage(), a.height)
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
		Width:        a.width,
		ToastActive:  a.toast.Visible() && !a.toastOnCommandLine(),
		ToastText:    a.toast.Text(),
		ToastInfo:    a.toast.Info(),
		ShowTerminal: a.showTerminal,
		ActivePanel:  a.activePanel,
		Prefix:       a.prefixes.Marker(),
	}
	if panel := a.activePanelRef(); panel != nil {
		state.PanelHasCommandFocus = panel.HasCommandFocus()
		state.PanelInteractive = panel.HasInteractiveCommand()
		state.Capabilities = a.capabilitiesForPanel(panel)
		state.PanelMode = panel.Mode()
	}
	if a.terminal != nil {
		state.TerminalHasInput = a.terminal.HasInput()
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
	if !a.showTerminal {
		if p := a.activePanelRef(); p != nil && p.HasCommandFocus() {
			return nil
		}
	}
	if a.showTerminal {
		if (tuikeys.Bar{Slots: compactFunctionKeys(functionBarState{ShowTerminal: true})}).At(a.width, x) < 0 {
			return nil
		}
		a.showTerminal = false
		a.terminal.SetShowPanels(true)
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
		if a.terminal == nil || a.terminal.HasInput() {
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
	return tuikeys.Bar{Slots: compactFunctionKeys(functionBarState{ShowTerminal: true})}.Render(a.width)
}
