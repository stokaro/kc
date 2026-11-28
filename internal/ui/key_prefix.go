package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/pkg/appconfig"
)

// escPrefixTimeoutMsg ends the Esc prefix armed as number seq when no key
// followed it within input.escTimeout.
type escPrefixTimeoutMsg struct{ seq uint64 }

// armEscPrefix starts the Esc prefix of the panels and the dashboard: the
// next key is read as its Meta form, a digit as the F-key, until the Esc
// timeout ends the prefix. Terminals whose Option or Alt key does not send
// Meta reach every M- key this way (ADR 0381).
func (a *App) armEscPrefix() tea.Cmd {
	a.escPressed = true
	a.escSeq++
	seq := a.escSeq
	timeout := defaultEscTimeout
	if a.cfg != nil && a.cfg.Input.EscTimeout.Duration > 0 {
		timeout = a.cfg.Input.EscTimeout.Duration
	}
	return tea.Tick(timeout, func(time.Time) tea.Msg { return escPrefixTimeoutMsg{seq: seq} })
}

// endEscPrefix ends the Esc prefix msg was armed for and reports whether
// it was still waiting. The timeout of an earlier prefix leaves a newer
// one alone.
func (a *App) endEscPrefix(msg escPrefixTimeoutMsg) bool {
	if !a.escPressed || msg.seq != a.escSeq {
		return false
	}
	a.escPressed = false
	return true
}

// altDigit returns the digit of M-<digit>: a Meta key with no other
// modifier. kc reads it as the F-key, as Esc <digit>: tmux before 3.5
// joins Esc and a key typed within its escape-time into one Meta key.
func altDigit(press tea.KeyPressMsg) (string, bool) {
	k := press.Key()
	if k.Mod != tea.ModAlt || k.Code < '0' || k.Code > '9' {
		return "", false
	}
	return string(k.Code), true
}

// digitFunctionKeyName returns the name of the F-key a digit stands for
// after Esc: "f1" to "f9", and "f10" for 0.
func digitFunctionKeyName(d string) (string, bool) {
	code, ok := functionKeyFromDigit(d)
	if !ok {
		return "", false
	}
	return tea.Key{Code: code}.String(), true
}

// prefixMarker is what the function key bar shows while a prefix waits
// for its key, as Emacs echoes one: "C-x-" after C-x and "Esc-" after
// Esc. A forgotten prefix would otherwise take the next key unseen.
func (a *App) prefixMarker() string {
	switch {
	case a.ctrlXPending:
		return "C-x-"
	case a.escPressed:
		return "Esc-"
	}
	return ""
}

// prefixMarkerStyle draws the pending prefix in front of the function
// keys, in the menu bar's hotkey yellow so it stands out from the slots.
var prefixMarkerStyle = lipgloss.NewStyle().Background(lipgloss.Black).Foreground(lipgloss.BrightYellow).Bold(true)

// prefixMarkerWidth is the number of columns the marker of prefix takes
// at the left of a width-column function key bar; 0 without a prefix.
func prefixMarkerWidth(prefix string, width int) int {
	if prefix == "" {
		return 0
	}
	return min(lipgloss.Width(prefix)+2, max(0, width))
}

// renderPrefixedFunctionKeys draws a function key bar with the marker of
// a pending prefix at its left and keys in the rest of the row.
func renderPrefixedFunctionKeys(prefix string, keys []functionKey, width int) string {
	mw := prefixMarkerWidth(prefix, width)
	if mw == 0 {
		return renderFunctionKeySlots(keys, width)
	}
	marker := prefixMarkerStyle.Render(truncateStringToWidth(" "+prefix+" ", mw))
	return marker + renderFunctionKeySlots(keys, width-mw)
}

// prefixedFunctionKeyAt returns the index of the slot under column x of a
// bar drawn by renderPrefixedFunctionKeys, or -1. The marker itself is no
// slot.
func prefixedFunctionKeyAt(prefix string, n, width, x int) int {
	mw := prefixMarkerWidth(prefix, width)
	return functionKeyAt(n, width-mw, x-mw)
}

// optionComposed maps the characters macOS types for Option and a letter
// on its US and similar layouts to that letter. The keys that start a
// dead-key accent (Option-e, i, n, u) type nothing on their own.
var optionComposed = map[rune]rune{
	'å': 'a', '∫': 'b', 'ç': 'c', '∂': 'd', 'ƒ': 'f', '©': 'g', '˙': 'h',
	'∆': 'j', '˚': 'k', '¬': 'l', 'µ': 'm', 'ø': 'o', 'π': 'p', 'œ': 'q',
	'®': 'r', 'ß': 's', '†': 't', '√': 'v', '∑': 'w', '≈': 'x', '¥': 'y',
	'Ω': 'z',
}

// optionMetaHintText is the one-time hint for a composed Option character.
const optionMetaHintText = `Option is not sent as Meta. Press Esc, then the letter, or turn on "Use Option as Meta" in your terminal.`

// optionHintTTL is how long the Option hint stays.
const optionHintTTL = 10 * time.Second

// optionMetaHint returns the hint, once per run, when press is the
// character macOS types for Option and a letter kc binds as M-<letter>,
// typed at the panels while the shell line is empty: the user most likely
// meant the M- key, and the character now starts a shell line. The
// character still goes to the shell; kc does not drop typed text.
func (a *App) optionMetaHint(press tea.KeyPressMsg) tea.Cmd {
	if a.optionHintShown || a.shellLineTyped() {
		return nil
	}
	k := press.Key()
	runes := []rune(k.Text)
	if k.Mod != 0 || len(runes) != 1 {
		return nil
	}
	letter, ok := optionComposed[runes[0]]
	if !ok {
		return nil
	}
	if _, bound := appconfig.BuiltinHotkey("M-" + string(letter)); !bound {
		return nil
	}
	a.optionHintShown = true
	return a.ShowInfo(optionMetaHintText, optionHintTTL)
}
