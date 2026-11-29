package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/models"
	tuiapp "github.com/stokaro/kc/tui/app"
	tuikeys "github.com/stokaro/kc/tui/keys"
)

// handleKeyMsg walks a key press through tui's order of the screen
// (tuiapp.Route) with kc's steps. currentCmds are the commands Update
// queued before the key; the steps that ran them before still do.
func (a *App) handleKeyMsg(msg tea.KeyMsg, currentCmds []tea.Cmd) (tea.Model, tea.Cmd) {
	press, isPress := msg.(tea.KeyPressMsg)
	if !isPress {
		return a, nil
	}
	cmds := currentCmds
	route := tuiapp.Route{
		// The key after C-x completes or cancels the prefix, whatever it
		// is, and so does the key after Esc; the Keys step learns whether
		// this key follows an Esc prefix.
		Prefixes: &a.prefixes,
		// The full-screen terminal (C-o) takes every key but C-o, as mc's
		// subshell does: Tab, C-u, Meta keys and Esc reach the shell as
		// they arrived, and kc has no Esc prefix there (ADR 0376).
		Shell: func(press tea.KeyPressMsg) (tea.Cmd, bool) {
			if !a.showTerminal {
				return nil, false
			}
			return tea.Batch(append(cmds, a.fullScreenTerminalKey(press))...), true
		},
		// The open menu bar takes every key until it closes.
		Menu: func(press tea.KeyPressMsg) (tea.Cmd, bool) {
			if !a.menuBar.IsOpen() {
				return nil, false
			}
			return a.handleMenuBarKey(press), true
		},
		// Interactive command focus: route all keys to the active panel
		// widget first.
		Held: func(press tea.KeyPressMsg) (tea.Cmd, bool) {
			if !a.interactiveCommandActive() {
				return nil, false
			}
			return tea.Batch(append(cmds, a.updateActivePanel(press))...), true
		},
		Search: a.quickSearchKey,
		CtrlX:  a.handleCtrlXKey,
		Line: func(press tea.KeyPressMsg) (tea.Cmd, bool) {
			if cmd, ok := a.panelModeKey(press); ok {
				return cmd, true
			}
			// Typed text on the shell line takes every key but a short
			// list, so the shell's line editor gets Tab, C-u, C-w, C-r and
			// the Meta keys.
			if cmd, ok := a.shellLineKey(press); ok {
				return tea.Batch(append(cmds, cmd)...), true
			}
			return nil, false
		},
		Keys: a.panelKeys,
		Panel: func(press tea.KeyPressMsg) (tea.Cmd, bool) {
			if !a.shouldRouteToPanel(press.String()) {
				return nil, false
			}
			return tea.Batch(append(cmds, a.updateActivePanel(press))...), true
		},
		// The first key typed at the panels starts the shell line. A
		// character macOS types for Option and a letter says once that
		// Option does not send Meta here.
		Type: func(press tea.KeyPressMsg) tea.Cmd {
			cmds = append(cmds, a.optionMetaHint(press))
			if cmd := a.updateTerminal(press, "panel routed to terminal"); cmd != nil {
				cmds = append(cmds, cmd)
			}
			return tea.Batch(cmds...)
		},
	}
	return a, route.Key(press)
}

// updateActivePanel gives press to the active panel.
func (a *App) updateActivePanel(press tea.KeyPressMsg) tea.Cmd {
	if a.activePanel == 0 {
		model, cmd := a.leftPanel.Update(press)
		a.leftPanel = updatedModel(a.leftPanel, model)
		return cmd
	}
	model, cmd := a.rightPanel.Update(press)
	a.rightPanel = updatedModel(a.rightPanel, model)
	return cmd
}

// quickSearchKey gives press to quick search while it runs. A key it does
// not use ends it and is handled as usual.
func (a *App) quickSearchKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	p := a.activePanelRef()
	if p == nil || !p.QuickSearchActive() {
		return nil, false
	}
	if e, ok := p.HiddenTypeMatch(); ok && press.String() == "enter" {
		// The text names a type the list does not show: open it as
		// "other types" would.
		p.StopQuickSearch()
		a.invalidateView("quick search open hidden type")
		return a.openHiddenType(a.activePanel, e), true
	}
	handled := p.QuickSearchKey(press)
	a.invalidateView("quick search")
	if handled {
		// The search moved the cursor; report it before the next key
		// reads the selection, as a cursor key does.
		return p.quickSearchSelectionChanged(), true
	}
	return nil, false
}

// panelModeKey cycles the mode of the left (C-1) or right (C-2) panel,
// also while the shell line holds typed text.
func (a *App) panelModeKey(press tea.KeyPressMsg) (tea.Cmd, bool) {
	// Prefer modifier-aware matching to cover both KeyMsg and KeyPressMsg forms.
	if key := press.Key(); key.Mod.Contains(tea.ModCtrl) {
		switch key.Code {
		case '1':
			return a.cyclePanelModeIfVisible(0)
		case '2':
			return a.cyclePanelModeIfVisible(1)
		}
	}
	return nil, false
}

// panelKeys are kc's keys at the panels: the hotkeys of custom commands,
// the function keys as M- and Esc digits, the global shortcuts, the Esc
// and C-x prefixes and the M- keys with their Esc forms. esc reports that
// press follows an Esc prefix.
//
//nolint:gocognit,gocyclo,nestif // kc's key bindings at the panels, one branch per key; splitting it is a larger refactor than the lint baseline (#128)
func (a *App) panelKeys(press tea.KeyPressMsg, esc bool) (tea.Cmd, bool) {
	// Hotkeys of custom commands; they never shadow the keys below.
	if cmd, ok := a.handleCommandHotkey(press); ok {
		return cmd, true
	}
	// M-<digit> is the F-key, as Esc <digit> is: tmux before 3.5 joins a
	// fast Esc and digit into one Meta key. A custom command's hotkey
	// above may take it (ADR 0381).
	if d, ok := tuikeys.MetaDigit(press); ok {
		return a.functionKeyDigit(d), true
	}
	if cmd, ok := a.logsPanelViewerKey(press); ok {
		return cmd, true
	}
	// Handle global shortcuts first
	switch press.String() {
	case "alt+f1":
		return a.panelOptions(0), true
	case "alt+f2":
		return a.panelOptions(1), true
	case accessViewKey:
		return a.showAccessView(), true
	case overviewKey:
		if a.panelKeysFree() {
			return a.openOverview(), true
		}
	case "alt+w":
		if resizeCmds := a.cyclePanelWidth(a.activePanel); len(resizeCmds) > 0 {
			return tea.Batch(resizeCmds...), true
		}
		return nil, true
	case "ctrl+o":
		return a.toggleTerminal(), true

	case "f9":
		// F9 opens the pull-down menu bar, as in mc. The custom commands
		// menu is on F2 (mc's user menu).
		a.openMenuBar(-1)
		return nil, true

	case "ctrl+u":
		a.swapPanels()
		return nil, true

	case "alt+l":
		return a.toggleLocalPanel(), true
	case hotlistKey:
		return a.showHotlist(), true
	case "alt+y":
		return a.historyBack(), true
	case "alt+u":
		return a.historyForward(), true
	case "alt+H", "alt+shift+h", "alt+shift+H":
		return a.showHistoryList(), true

	case "ctrl+s", "alt+s":
		if a.startQuickSearch() {
			return nil, true
		}

	case rowFilterKey:
		if a.panelKeysFree() {
			return a.showRowFilterDialog(), true
		}

	case faultsOnlyKey:
		if a.panelKeysFree() {
			return a.toggleFaultsOnly(), true
		}

	case sortNextKey:
		if a.changeObjectSort(nextSortOrder) {
			return nil, true
		}

	case sortReverseKey:
		if a.changeObjectSort(reverseSortOrder) {
			return nil, true
		}

	case "tab":
		return a.switchPanels(), true

	case "f10":
		// F10 quits, after a question while sessions would stop; in the
		// full-screen terminal it went to the shell above.
		return a.requestQuit(), true
	}

	// Esc starts the Esc prefix: the next key is read as its Meta form,
	// a digit as the F-key (ADR 0381).
	keyStr := press.String()
	if keyStr == "esc" {
		return a.armEscPrefix(), true
	} else if esc {
		// Esc n is the fallback for M-n on a node list; elsewhere n goes on
		// to the shell line as before.
		if keyStr == "n" {
			if cmd, ok := a.openNodeActions(); ok {
				return cmd, true
			}
		}
		switch keyStr {
		case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
			return a.functionKeyDigit(keyStr), true
		case "f1", "f2":
			// Esc F1 and Esc F2 are the fallbacks for M-F1 and M-F2, which
			// GNOME, KDE and Xfce keep for themselves.
			return a.panelOptions(int(press.Key().Code - tea.KeyF1)), true
		case "i":
			// Esc i is the fallback for M-i (the overview).
			if a.panelKeysFree() {
				return a.openOverview(), true
			}
			return nil, true
		case "e":
			// Esc e is the fallback for M-e.
			return a.explainSelection(), true
		case "c":
			// Esc c is the meta-key fallback for M-c (macOS Option does not
			// send Alt by default).
			return a.copyPanelCommand(), true
		case "x":
			// Esc x is the fallback for M-x: shell in the selected container.
			return a.openContainerSession(models.ExecShell), true
		case "t":
			// Esc t is the fallback for M-t: attach to the selected container.
			return a.openContainerSession(models.ExecAttach), true
		case "p":
			// Esc p is the fallback for M-p (port forward).
			return a.portForwardForPanel(a.activePanelRef()), true
		case "s":
			// Esc s is the fallback for M-s, as in mc.
			a.startQuickSearch()
			return nil, true
		case "l":
			// Esc l is the fallback for M-l.
			return a.toggleLocalPanel(), true
		case "k":
			// Esc k is the fallback for M-k (access view).
			return a.showAccessView(), true
		case "j":
			// Esc j and Esc b are the fallbacks for M-j and M-b.
			return a.openRelated(models.RelatedOwners), true
		case "b":
			return a.openRelated(models.RelatedUsedBy), true
		case "d":
			// Esc d is the fallback for M-d (depends on).
			return a.openRelated(models.RelatedDependsOn), true
		case "f":
			// Esc f is the fallback for M-f.
			if a.panelKeysFree() {
				return a.showRowFilterDialog(), true
			}
			return nil, true
		case "y", "u", "H":
			// Esc y, Esc u and Esc H are the fallbacks for M-y, M-u and
			// M-H, as in mc.
			switch keyStr {
			case "y":
				return a.historyBack(), true
			case "u":
				return a.historyForward(), true
			}
			return a.showHistoryList(), true
		case "o":
			// Esc o and Esc r are the fallbacks for M-o and M-r.
			if a.changeObjectSort(nextSortOrder) {
				return nil, true
			}
		case "r":
			if a.changeObjectSort(reverseSortOrder) {
				return nil, true
			}
		case "w":
			if resizeCmds := a.cyclePanelWidth(a.activePanel); len(resizeCmds) > 0 {
				return tea.Batch(resizeCmds...), true
			}
			return nil, true
		default:
			// A custom command's M- hotkey, else the key as usual.
			if cmd, ok := a.commandHotkeyAfterEsc(press); ok {
				return cmd, true
			}
			// Continue with normal key handling
		}
	}

	if press.String() == copyCommandKey {
		return a.copyPanelCommand(), true
	}
	if press.String() == nodeActionKey {
		if cmd, ok := a.openNodeActions(); ok {
			return cmd, true
		}
	}
	if press.String() == explainKey {
		return a.explainSelection(), true
	}
	// C-x starts a two-key command, as in mc. With typed text on the shell
	// line, shellLineKey gave it to the shell above.
	if press.String() == ctrlXPrefixKey {
		a.prefixes.ArmCtrlX()
		return nil, true
	}
	if press.String() == portForwardKey {
		return a.portForwardForPanel(a.activePanelRef()), true
	}
	// C-r rereads the panel, as in mc. The shell gets it in the full-screen
	// terminal and while the shell line has typed text (history search).
	if press.String() == rereadKey {
		return a.rereadPanel(a.activePanel), true
	}
	switch press.String() {
	case ownersKey:
		return a.openRelated(models.RelatedOwners), true
	case usedByKey:
		return a.openRelated(models.RelatedUsedBy), true
	case dependsOnKey:
		return a.openRelated(models.RelatedDependsOn), true
	case containerShellKey:
		return a.openContainerSession(models.ExecShell), true
	case containerAttachKey:
		return a.openContainerSession(models.ExecAttach), true
	}
	return nil, false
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
	a.prefixes.DropEsc()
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
	a.prefixes.DropEsc()
	a.terminal.SetShowPanels(!a.showTerminal)
	a.invalidateView("ctrl+o toggle terminal")
	a.invalidateFunctionBar("terminal toggle")
	a.invalidateTerminalArea("terminal toggle")
	// Always keep terminal focused for typing
	a.terminal.Focus()
	var cmds []tea.Cmd
	if a.showTerminal {
		// C-o with no shell running starts one (Terminal.StartNow).
		cmds = append(cmds, a.terminal.StartNow())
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
		// F6 has no action; its slot in the function key bar is empty.
		return nil
	case "9":
		a.openMenuBar(-1)
		return nil
	}
	return a.functionKeyPanelAction(digit)
}

// functionKeyPanelAction runs F2 to F5, F7 and F8 on the active panel when
// its capabilities allow the action. Read-only mode lets F4, F7 and F8
// through where the panel has the action, so the panel says why it
// refuses.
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
		action, allowed = PanelActionCreateNamespace, caps.CanCreateNS || readOnly && caps.OffersCreateNS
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
