package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/pkg/appconfig"
	tuikeys "github.com/stokaro/kc/tui/keys"
)

// armEscPrefix starts the Esc prefix of the panels and the dashboard (see
// tuikeys.Esc) with the configured Esc timeout. Terminals whose Option or
// Alt key does not send Meta reach every M- key this way (ADR 0381).
func (a *App) armEscPrefix() tea.Cmd {
	timeout := defaultEscTimeout
	if a.cfg != nil && a.cfg.Input.EscTimeout.Duration > 0 {
		timeout = a.cfg.Input.EscTimeout.Duration
	}
	return a.screen.Prefixes().ArmEsc(timeout)
}

// escPending reports whether the Esc prefix waits for its key.
func (a *App) escPending() bool {
	return a.screen.Prefixes().Pending() == tuikeys.Esc
}

// digitFunctionKeyName returns the name of the F-key a digit stands for
// after Esc: "f1" to "f9", and "f10" for 0.
func digitFunctionKeyName(d string) (string, bool) {
	code, ok := tuikeys.DigitFunctionKey(d)
	if !ok {
		return "", false
	}
	return tea.Key{Code: code}.String(), true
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
