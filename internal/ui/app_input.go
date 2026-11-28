package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/models"
)

//nolint:funlen,gocognit,gocyclo,nestif // the app-wide key dispatch, one branch per key binding; splitting it is a larger refactor than the lint baseline (#128)
func (a *App) handleKeyMsg(msg tea.KeyMsg, currentCmds []tea.Cmd) (tea.Model, tea.Cmd) {
	cmds := currentCmds
	press, isPress := msg.(tea.KeyPressMsg)
	if !isPress {
		return a, nil
	}
	// The key after C-x completes or cancels the prefix, whatever it is,
	// and so does the key after Esc; esc says whether this key follows an
	// Esc prefix.
	ctrlX := a.ctrlXPending
	a.ctrlXPending = false
	esc := a.escPressed
	a.escPressed = false
	// The full-screen terminal (C-o) takes every key but C-o, as mc's
	// subshell does: Tab, C-u, Meta keys and Esc reach the shell as they
	// arrived, and kc has no Esc prefix there (ADR 0376).
	if a.showTerminal {
		return a, tea.Batch(append(cmds, a.fullScreenTerminalKey(press))...)
	}
	// The open menu bar takes every key until it closes.
	if a.menuBar.IsOpen() {
		return a, a.handleMenuBarKey(press)
	}
	// Interactive command focus: route all keys to the active panel widget first.
	if a.interactiveCommandActive() {
		if a.activePanel == 0 {
			model, cmd := a.leftPanel.Update(msg)
			a.leftPanel = updatedModel(a.leftPanel, model)
			cmds = append(cmds, cmd)
		} else {
			model, cmd := a.rightPanel.Update(msg)
			a.rightPanel = updatedModel(a.rightPanel, model)
			cmds = append(cmds, cmd)
		}
		return a, tea.Batch(cmds...)
	}
	// Quick search takes every key while it runs; a key it does not use ends
	// it and is handled as usual.
	if p := a.activePanelRef(); p != nil && p.QuickSearchActive() {
		if e, ok := p.HiddenTypeMatch(); ok && press.String() == "enter" {
			// The text names a type the list does not show: open it as
			// "other types" would.
			p.StopQuickSearch()
			a.invalidateView("quick search open hidden type")
			return a, a.openHiddenType(a.activePanel, e)
		}
		handled := p.QuickSearchKey(press)
		a.invalidateView("quick search")
		if handled {
			// The search moved the cursor; report it before the next key
			// reads the selection, as a cursor key does.
			return a, p.quickSearchSelectionChanged()
		}
	}
	if ctrlX {
		return a, a.handleCtrlXKey(press)
	}
	// Prefer modifier-aware matching to cover both KeyMsg and KeyPressMsg forms.
	if key := press.Key(); key.Mod.Contains(tea.ModCtrl) {
		switch key.Code {
		case '1':
			if cmd, ok := a.cyclePanelModeIfVisible(0); ok {
				return a, cmd
			}
		case '2':
			if cmd, ok := a.cyclePanelModeIfVisible(1); ok {
				return a, cmd
			}
		}
	}
	// Typed text on the shell line takes every key but a short list, so
	// the shell's line editor gets Tab, C-u, C-w, C-r and the Meta keys.
	if cmd, ok := a.shellLineKey(press); ok {
		return a, tea.Batch(append(cmds, cmd)...)
	}
	// Hotkeys of custom commands; they never shadow the keys below.
	if cmd, ok := a.handleCommandHotkey(press); ok {
		return a, cmd
	}
	// M-<digit> is the F-key, as Esc <digit> is: tmux before 3.5 joins a
	// fast Esc and digit into one Meta key. A custom command's hotkey
	// above may take it (ADR 0381).
	if d, ok := altDigit(press); ok {
		return a, a.functionKeyDigit(d)
	}
	// Handle global shortcuts first
	switch press.String() {
	case "alt+f1":
		return a, a.panelOptions(0)
	case "alt+f2":
		return a, a.panelOptions(1)
	case accessViewKey:
		return a, a.showAccessView()
	case overviewKey:
		if a.panelKeysFree() {
			return a, a.openOverview()
		}
	case "alt+w":
		if resizeCmds := a.cyclePanelWidth(a.activePanel); len(resizeCmds) > 0 {
			return a, tea.Batch(resizeCmds...)
		}
		return a, nil
	case "ctrl+o":
		return a, a.toggleTerminal()

	case "f9":
		// F9 opens the pull-down menu bar, as in mc. The custom commands
		// menu is on F2 (mc's user menu).
		a.openMenuBar(-1)
		return a, nil

	case "ctrl+u":
		a.swapPanels()
		return a, nil

	case "alt+l":
		return a, a.toggleLocalPanel()
	case hotlistKey:
		return a, a.showHotlist()
	case "alt+y":
		return a, a.historyBack()
	case "alt+u":
		return a, a.historyForward()
	case "alt+H", "alt+shift+h", "alt+shift+H":
		return a, a.showHistoryList()

	case "ctrl+s", "alt+s":
		if a.startQuickSearch() {
			return a, nil
		}

	case rowFilterKey:
		if a.panelKeysFree() {
			return a, a.showRowFilterDialog()
		}

	case faultsOnlyKey:
		if a.panelKeysFree() {
			return a, a.toggleFaultsOnly()
		}

	case sortNextKey:
		if a.changeObjectSort(nextSortOrder) {
			return a, nil
		}

	case sortReverseKey:
		if a.changeObjectSort(reverseSortOrder) {
			return a, nil
		}

	case "tab":
		leftWidth, rightWidth := a.panelWidths()
		if leftWidth <= 0 && rightWidth <= 0 {
			return a, nil
		}
		if leftWidth <= 0 {
			a.setActivePanel(1, "tab switch right-only")
			return a, nil
		}
		if rightWidth <= 0 {
			a.setActivePanel(0, "tab switch left-only")
			return a, nil
		}
		// Switch between panels when both are visible
		a.setActivePanel((a.activePanel+1)%2, "tab key toggle")
		return a, nil

	case "f10":
		// F10 quits, after a question while sessions would stop; in the
		// full-screen terminal it went to the shell above.
		return a, a.requestQuit()
	}

	// Esc starts the Esc prefix: the next key is read as its Meta form,
	// a digit as the F-key (ADR 0381).
	keyStr := msg.String()
	if keyStr == "esc" {
		return a, a.armEscPrefix()
	} else if esc {
		// Esc n is the fallback for M-n on a node list; elsewhere n goes on
		// to the shell line as before.
		if keyStr == "n" {
			if cmd, ok := a.openNodeActions(); ok {
				return a, cmd
			}
		}
		switch keyStr {
		case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
			return a, a.functionKeyDigit(keyStr)
		case "f1", "f2":
			// Esc F1 and Esc F2 are the fallbacks for M-F1 and M-F2, which
			// GNOME, KDE and Xfce keep for themselves.
			return a, a.panelOptions(int(press.Key().Code - tea.KeyF1))
		case "i":
			// Esc i is the fallback for M-i (the overview).
			if a.panelKeysFree() {
				return a, a.openOverview()
			}
			return a, nil
		case "e":
			// Esc e is the fallback for M-e.
			return a, a.explainSelection()
		case "c":
			// Esc c is the meta-key fallback for M-c (macOS Option does not
			// send Alt by default).
			return a, a.copyPanelCommand()
		case "x":
			// Esc x is the fallback for M-x: shell in the selected container.
			return a, a.openContainerSession(models.ExecShell)
		case "t":
			// Esc t is the fallback for M-t: attach to the selected container.
			return a, a.openContainerSession(models.ExecAttach)
		case "p":
			// Esc p is the fallback for M-p (port forward).
			return a, a.portForwardForPanel(a.activePanelRef())
		case "s":
			// Esc s is the fallback for M-s, as in mc.
			a.startQuickSearch()
			return a, nil
		case "l":
			// Esc l is the fallback for M-l.
			return a, a.toggleLocalPanel()
		case "k":
			// Esc k is the fallback for M-k (access view).
			return a, a.showAccessView()
		case "j":
			// Esc j and Esc b are the fallbacks for M-j and M-b.
			return a, a.openRelated(models.RelatedOwners)
		case "b":
			return a, a.openRelated(models.RelatedUsedBy)
		case "d":
			// Esc d is the fallback for M-d (depends on).
			return a, a.openRelated(models.RelatedDependsOn)
		case "f":
			// Esc f is the fallback for M-f.
			if a.panelKeysFree() {
				return a, a.showRowFilterDialog()
			}
			return a, nil
		case "y", "u", "H":
			// Esc y, Esc u and Esc H are the fallbacks for M-y, M-u and
			// M-H, as in mc.
			switch keyStr {
			case "y":
				return a, a.historyBack()
			case "u":
				return a, a.historyForward()
			}
			return a, a.showHistoryList()
		case "o":
			// Esc o and Esc r are the fallbacks for M-o and M-r.
			if a.changeObjectSort(nextSortOrder) {
				return a, nil
			}
		case "r":
			if a.changeObjectSort(reverseSortOrder) {
				return a, nil
			}
		case "w":
			if resizeCmds := a.cyclePanelWidth(a.activePanel); len(resizeCmds) > 0 {
				return a, tea.Batch(resizeCmds...)
			}
			return a, nil
		default:
			// A custom command's M- hotkey, else the key as usual.
			if cmd, ok := a.commandHotkeyAfterEsc(press); ok {
				return a, cmd
			}
			// Continue with normal key handling
		}
	}

	if msg.String() == copyCommandKey {
		return a, a.copyPanelCommand()
	}
	if msg.String() == nodeActionKey {
		if cmd, ok := a.openNodeActions(); ok {
			return a, cmd
		}
	}
	if msg.String() == explainKey {
		return a, a.explainSelection()
	}
	// C-x starts a two-key command, as in mc. With typed text on the shell
	// line, shellLineKey gave it to the shell above.
	if msg.String() == ctrlXPrefixKey {
		a.ctrlXPending = true
		return a, nil
	}
	if msg.String() == portForwardKey {
		return a, a.portForwardForPanel(a.activePanelRef())
	}
	// C-r rereads the panel, as in mc. The shell gets it in the full-screen
	// terminal and while the shell line has typed text (history search).
	if msg.String() == rereadKey {
		return a, a.rereadPanel(a.activePanel)
	}
	switch msg.String() {
	case ownersKey:
		return a, a.openRelated(models.RelatedOwners)
	case usedByKey:
		return a, a.openRelated(models.RelatedUsedBy)
	case dependsOnKey:
		return a, a.openRelated(models.RelatedDependsOn)
	case containerShellKey:
		return a, a.openContainerSession(models.ExecShell)
	case containerAttachKey:
		return a, a.openContainerSession(models.ExecAttach)
	}
	if a.shouldRouteToPanel(msg.String()) {
		if a.activePanel == 0 {
			model, cmd := a.leftPanel.Update(msg)
			a.leftPanel = updatedModel(a.leftPanel, model)
			cmds = append(cmds, cmd)
		} else {
			model, cmd := a.rightPanel.Update(msg)
			a.rightPanel = updatedModel(a.rightPanel, model)
			cmds = append(cmds, cmd)
		}
	} else {
		// The first key typed at the panels starts the shell line. A
		// character macOS types for Option and a letter says once that
		// Option does not send Meta here.
		cmds = append(cmds, a.optionMetaHint(press))
		if cmd := a.updateTerminal(msg, "panel routed to terminal"); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	return a, tea.Batch(cmds...)
}

// fullScreenTerminalKey handles a key while the terminal is full screen:
// C-o returns to the panels and every other key goes to the shell
// unchanged. Esc goes at once; the shell and the programs in it apply
// their own Esc timeouts (ADR 0376).
func (a *App) fullScreenTerminalKey(press tea.KeyPressMsg) tea.Cmd {
	if press.String() == "ctrl+o" {
		return a.toggleTerminal()
	}
	return a.updateTerminal(press, "terminal key")
}

// shellLineTyped reports whether the shell line under the panels holds
// typed text, so the shell's line editor has the keyboard.
func (a *App) shellLineTyped() bool {
	return a.terminal != nil && a.terminal.HasInput()
}

// shellLineKey gives press to the shell while the shell line holds typed
// text, and reports whether it did. kc keeps only the keys
// shellLineKeepsKey names. Esc goes to the shell at once, so kc's Esc
// prefix works only on an empty line. Enter and C-c reach the shell and
// give the keys back to the panels; Enter on a plain cd line moves the
// active panel instead (ADR 0040).
func (a *App) shellLineKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	if !a.shellLineTyped() || shellLineKeepsKey(press) {
		return nil, false
	}
	// An Esc prefix armed on the empty line before a paste ends here.
	a.escPressed = false
	switch press.String() {
	case "enter":
		if cmd, ok := a.interceptShellCd(); ok {
			return cmd, true
		}
		fallthrough
	case "ctrl+c":
		cmd := a.updateTerminal(press, "shell line ended")
		a.terminal.ClearTyped()
		return cmd, true
	}
	return a.updateTerminal(press, "shell line key"), true
}

// shellLineKeepsKey reports whether kc keeps a key while the shell line
// holds typed text: the function keys, C-o, and Up, Down, PgUp and PgDn,
// which move the panel cursor as in mc. The shell gets every other key
// (ADR 0376).
func shellLineKeepsKey(press tea.KeyPressMsg) bool {
	if k := press.Key(); k.Code >= tea.KeyF1 && k.Code <= tea.KeyF63 {
		return true
	}
	switch press.String() {
	case "ctrl+o", "up", "down", "pgup", "pgdown":
		return true
	}
	return false
}

// toggleTerminal switches between the panels and the fullscreen terminal
// (C-o, mc's "Switch panels on/off").
func (a *App) toggleTerminal() tea.Cmd {
	a.showTerminal = !a.showTerminal
	// An Esc prefix armed at the panels does not carry over.
	a.escPressed = false
	a.terminal.SetShowPanels(!a.showTerminal)
	a.invalidateView("ctrl+o toggle terminal")
	a.invalidateFunctionBar("terminal toggle")
	a.invalidateTerminalArea("terminal toggle")
	// Always keep terminal focused for typing
	a.terminal.Focus()
	var cmds []tea.Cmd
	if a.showTerminal {
		// C-o with no shell running starts one (shell_restart.go).
		cmds = append(cmds, a.terminal.StartShellNow())
	}
	cmds = append(cmds, a.resizePanelsForCurrentLayout()...)
	return tea.Batch(cmds...)
}

// shouldRouteToPanel reports whether a key typed at the panels, with an
// empty shell line, goes to the active panel. Other keys go to the shell
// line and start typing there.
func (a *App) shouldRouteToPanel(key string) bool {
	switch key {
	case "up", "down", "left", "right", "home", "end", "pgup", "pgdown",
		"enter", "tab", "ctrl+o",
		// Marks: Insert and C-t mark a row, C-a every row; +, - and * are
		// select group, unselect group and invert marks, as in mc.
		"ctrl+t", "insert", "ctrl+a", "+", "-", "*",
		"ctrl+w", "ctrl+s",
		"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f11", "f12":
		return true
	}
	return false
}

func (a *App) interactiveCommandActive() bool {
	if a.showTerminal {
		return false
	}
	if p := a.activePanelRef(); p != nil && p.HasCommandFocus() {
		return true
	}
	return false
}

// functionKeyDigit runs the F-key that digit stands for after Esc, or as
// M-<digit>: 1 to 9 are F1 to F9 and 0 is F10, with the checks of the
// function key bar.
func (a *App) functionKeyDigit(digit string) tea.Cmd {
	switch digit {
	case "0":
		return a.requestQuit()
	case "1":
		panel := a.activePanelRef()
		if a.capabilitiesForPanel(panel).HasHelp {
			return a.showPanelHelp(panel)
		}
		return nil
	case "6":
		return a.renameMoveItem()
	case "9":
		a.openMenuBar(-1)
		return nil
	}
	return a.functionKeyPanelAction(digit)
}

// functionKeyPanelAction runs F2 to F5, F7 and F8 on the active panel when
// its capabilities allow the action. Read-only mode lets F4, F7 and F8
// through, so the panel says why it refuses.
func (a *App) functionKeyPanelAction(digit string) tea.Cmd {
	panel := a.activePanelRef()
	if panel == nil {
		return nil
	}
	caps := a.capabilitiesForPanel(panel)
	readOnly := panel.environment().ReadOnly
	var action PanelAction
	allowed := false
	switch digit {
	case "2":
		action, allowed = PanelActionMenu, true
	case "3":
		action, allowed = PanelActionView, caps.CanView
	case "4":
		action, allowed = PanelActionEdit, caps.CanEdit || readOnly
	case "5":
		action, allowed = PanelActionCopy, caps.CanCopy
	case "7":
		action, allowed = PanelActionCreateNamespace, caps.CanCreateNS || readOnly
	case "8":
		action, allowed = PanelActionDelete, caps.CanDelete || readOnly
	}
	if !allowed {
		return nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	return panel.invokeActionIfAllowed(ctx, action)
}

// panelOptions opens the options of panel idx (M-F1, M-F2, Esc F1, Esc
// F2) while it has room on screen.
func (a *App) panelOptions(idx int) tea.Cmd {
	if !a.panelVisible(idx) {
		return nil
	}
	return a.showViewOptionsModalForPanel(a.panelByIndex(idx))
}
