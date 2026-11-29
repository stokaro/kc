package shell

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func typeKeys(l *shellLine, s string) {
	for _, r := range s {
		l.key(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func TestShellLine(t *testing.T) {
	t.Parallel()
	backspace := tea.KeyPressMsg{Code: tea.KeyBackspace}
	tests := []struct {
		name   string
		run    func(l *shellLine)
		want   string
		wantOK bool
	}{
		{name: "fresh line", run: func(*shellLine) {}, want: "", wantOK: true},
		{name: "typed", run: func(l *shellLine) { typeKeys(l, "cd pods") }, want: "cd pods", wantOK: true},
		{name: "shifted letters", run: func(l *shellLine) {
			l.key(tea.KeyPressMsg{Code: 'a', Text: "A", Mod: tea.ModShift})
		}, want: "A", wantOK: true},
		{name: "backspace", run: func(l *shellLine) { typeKeys(l, "cd podx"); l.key(backspace); typeKeys(l, "s") }, want: "cd pods", wantOK: true},
		{name: "backspace on empty", run: func(l *shellLine) { l.key(backspace); typeKeys(l, "cd") }, want: "cd", wantOK: true},
		{name: "C-u clears", run: func(l *shellLine) {
			typeKeys(l, "rm -rf")
			l.key(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
			typeKeys(l, "cd -")
		}, want: "cd -", wantOK: true},
		{name: "single-line paste", run: func(l *shellLine) { typeKeys(l, "cd "); l.paste("deploy/web") }, want: "cd deploy/web", wantOK: true},
		{name: "multi-line paste", run: func(l *shellLine) { l.paste("cd a\ncd b") }},
		{name: "tab completion", run: func(l *shellLine) { typeKeys(l, "cd po"); l.key(tea.KeyPressMsg{Code: tea.KeyTab}) }},
		{name: "cursor move", run: func(l *shellLine) { typeKeys(l, "cd po"); l.key(tea.KeyPressMsg{Code: tea.KeyLeft}) }},
		{name: "alt key", run: func(l *shellLine) {
			typeKeys(l, "cd po")
			l.key(tea.KeyPressMsg{Code: 'b', Text: "b", Mod: tea.ModAlt})
		}},
		{name: "enter starts a fresh line", run: func(l *shellLine) {
			l.key(tea.KeyPressMsg{Code: tea.KeyTab})
			l.key(tea.KeyPressMsg{Code: tea.KeyEnter})
			typeKeys(l, "cd x")
		}, want: "cd x", wantOK: true},
		{name: "keys that add no text keep an empty line", run: func(l *shellLine) {
			for _, r := range "abdefgkl" {
				l.key(tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl})
			}
			typeKeys(l, "cd")
		}, want: "cd", wantOK: true},
		{name: "C-e after text", run: func(l *shellLine) {
			typeKeys(l, "cd")
			l.key(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
		}},
		{name: "Delete on an empty line", run: func(l *shellLine) { l.key(tea.KeyPressMsg{Code: tea.KeyDelete}) }},
		{name: "C-Right on an empty line", run: func(l *shellLine) {
			l.key(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModCtrl})
		}},
		{name: "C-y on an empty line", run: func(l *shellLine) { l.key(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl}) }},
		{name: "C-c starts a fresh line", run: func(l *shellLine) {
			l.invalidate()
			l.key(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		}, want: "", wantOK: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var l shellLine
			tc.run(&l)
			got, ok := l.current()
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("current() = %q, %v; want %q, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
