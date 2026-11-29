package ui

import (
	"fmt"

	tuikeys "github.com/stokaro/kc/tui/keys"
	tuitoast "github.com/stokaro/kc/tui/toast"
)

type functionBarState struct {
	Width                int
	ToastActive          bool
	ToastText            string
	ToastInfo            bool
	ShowTerminal         bool
	ActivePanel          int
	PanelHasCommandFocus bool
	Capabilities         PanelCapabilities
	PanelMode            PanelViewMode
	PanelInteractive     bool
	TerminalHasInput     bool
	// Prefix is the marker of a prefix waiting for its key ("C-x-",
	// "Esc-"), drawn in front of the panel keys; "" for none.
	Prefix string
}

type functionBar struct {
	cache cachedView
	key   string
}

func newFunctionBar() *functionBar { return &functionBar{} }

func (f *functionBar) Render(state functionBarState) string {
	sig := f.signature(state)
	if view, _, ok := f.cache.get(); ok && f.key == sig {
		return view
	}

	if state.ToastActive {
		f.key = sig
		f.cache.set(tuitoast.Render(state.ToastText, state.ToastInfo, state.Width), nil)
		view, _, _ := f.cache.get()
		return view
	}

	if !state.ShowTerminal && !state.PanelHasCommandFocus {
		f.key = sig
		f.cache.set(panelFunctionBar(state, panelFunctionKeys(state)).Render(state.Width), nil)
		view, _, _ := f.cache.get()
		return view
	}

	f.key = sig
	f.cache.set(tuikeys.Bar{Slots: compactFunctionKeys(state)}.Render(state.Width), nil)
	view, _, _ := f.cache.get()
	return view
}

// compactFunctionKeys lists the keys shown while the terminal is fullscreen or
// a panel command has keyboard focus.
func compactFunctionKeys(state functionBarState) []tuikeys.Slot {
	if state.ShowTerminal {
		return []tuikeys.Slot{{Key: " C-o", Label: "Return to panels", Enabled: true}}
	}
	return []tuikeys.Slot{
		{Key: " Esc Esc", Label: "Drop focus", Enabled: true},
		{Key: "10", Label: "Quit", Enabled: true},
		{Key: " C-o", Label: "Fullscreen", Enabled: true},
	}
}

// functionKeyID identifies a slot of the panel function key bar so the click
// handler can map a slot back to its action.
type functionKeyID int

const (
	functionKeyHelp functionKeyID = iota
	functionKeyView
	functionKeyEdit
	functionKeyCopy
	functionKeyRenameMove
	functionKeyNamespace
	functionKeyDelete
	functionKeyCommands
	functionKeyPullDown
	functionKeyQuit
	functionKeyFocus
)

// functionKey is a slot of the panel function key bar and the action a
// click on it runs.
type functionKey struct {
	ID functionKeyID
	tuikeys.Slot
}

// fkey is a panel slot: its id, key and label, and whether it is enabled.
func fkey(id functionKeyID, key, label string, enabled bool) functionKey {
	return functionKey{ID: id, Key: key, Label: label, Enabled: enabled}
}

// panelFunctionBar is the function key bar of the panels: keys after the
// marker of a pending prefix. Rendering and click handling build it from
// the same state, so a click hits the slot drawn under it.
func panelFunctionBar(state functionBarState, keys []functionKey) tuikeys.Bar {
	slots := make([]tuikeys.Slot, len(keys))
	for i, k := range keys {
		slots[i] = k.Slot
	}
	return tuikeys.Bar{Slots: slots, Prefix: state.Prefix}
}

// panelFunctionKeys lists the keys shown in the panel function bar, in order.
// Like Midnight Commander, F-keys are shown by their number only, right-aligned
// in two columns (" 1" .. "10").
func panelFunctionKeys(state functionBarState) []functionKey {
	caps := state.Capabilities
	// F7 creates a namespace only in /namespaces; elsewhere its slot is
	// empty, as F6's is.
	namespace := ""
	if caps.OffersCreateNS {
		namespace = "Namespace"
	}
	keys := []functionKey{
		fkey(functionKeyHelp, " 1", "Help", caps.HasHelp),
		fkey(functionKeyCommands, " 2", "Menu", caps.HasContextMenu),
		fkey(functionKeyView, " 3", "View", caps.CanView),
		fkey(functionKeyEdit, " 4", "Edit", caps.CanEdit),
		fkey(functionKeyCopy, " 5", "Copy", caps.CanCopy),
		fkey(functionKeyRenameMove, " 6", "", false),
		fkey(functionKeyNamespace, " 7", namespace, caps.CanCreateNS),
		fkey(functionKeyDelete, " 8", "Delete", caps.CanDelete),
		fkey(functionKeyPullDown, " 9", "PullDn", true),
		fkey(functionKeyQuit, "10", "Quit", true),
	}
	if state.PanelMode == PanelModeLogs {
		// F2 opens the log options in Logs mode (Panel.modeAction); F3
		// shows the panel's log session full screen.
		keys[1] = fkey(functionKeyCommands, " 2", "Options", caps.HasOptions)
		keys[2] = fkey(functionKeyView, " 3", "Expand", caps.CanView)
	}
	if state.PanelMode == PanelModeCommand && state.PanelInteractive {
		keys = append(keys, fkey(functionKeyFocus, "Enter", "Focus", !state.TerminalHasInput))
	}
	return keys
}

func (f *functionBar) signature(state functionBarState) string {
	c := state.Capabilities
	return fmt.Sprintf("w=%d prefix=%s toast=%t tt=%s term=%t panel=%d cmd=%t mode=%d interactive=%t termInput=%t caps=%t-%t-%t-%t-%t-%t-%t-%t-%t",
		state.Width,
		state.Prefix,
		state.ToastActive,
		state.ToastText+fmt.Sprint(state.ToastInfo),
		state.ShowTerminal,
		state.ActivePanel,
		state.PanelHasCommandFocus,
		state.PanelMode,
		state.PanelInteractive,
		state.TerminalHasInput,
		c.CanView, c.CanCopy, c.CanEdit, c.CanDelete, c.CanCreateNS, c.OffersCreateNS, c.HasOptions, c.HasContextMenu, c.HasHelp)
}

func (f *functionBar) Invalidate() {
	f.key = ""
	f.cache.invalidate()
}
