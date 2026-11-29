package dialog_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/dialog"
)

// The rule of mc's red dialogs: a letter alone does nothing, Meta and the
// hotkey answer, No has the focus, and the cancel keys answer No. The
// callback gets one answer, whatever follows.
func TestQuestionKeys(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		keys []tea.KeyPressMsg
		want string
	}{
		{name: "a letter alone", keys: []tea.KeyPressMsg{{Code: 'y', Text: "y"}}, want: "[]"},
		{name: "M-y", keys: []tea.KeyPressMsg{{Code: 'y', Mod: tea.ModAlt}}, want: "[true]"},
		{name: "M-n", keys: []tea.KeyPressMsg{{Code: 'n', Mod: tea.ModAlt}}, want: "[false]"},
		{name: "Enter on No", keys: []tea.KeyPressMsg{{Code: tea.KeyEnter}}, want: "[false]"},
		{name: "Left Enter", keys: []tea.KeyPressMsg{{Code: tea.KeyLeft}, {Code: tea.KeyEnter}}, want: "[true]"},
		{name: "C-c", keys: []tea.KeyPressMsg{{Code: 'c', Mod: tea.ModCtrl}}, want: "[false]"},
		{name: "F10", keys: []tea.KeyPressMsg{{Code: tea.KeyF10}}, want: "[false]"},
		{name: "once", keys: []tea.KeyPressMsg{{Code: 'y', Mod: tea.ModAlt}, {Code: 'n', Mod: tea.ModAlt}, {Code: tea.KeyEnter}}, want: "[true]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var answers []bool
			q := dialog.NewQuestion("Quit?", func(yes bool) tea.Cmd { answers = append(answers, yes); return nil })
			for _, k := range tc.keys {
				q.Update(k)
			}
			if got := fmt.Sprint(answers); got != tc.want {
				t.Fatalf("answers %s, want %s", got, tc.want)
			}
		})
	}
}

func TestQuestionEscAnswersNo(t *testing.T) {
	t.Parallel()
	var answers []bool
	q := dialog.NewQuestion("Quit?", func(yes bool) tea.Cmd { answers = append(answers, yes); return nil })
	if handled, _ := q.HandleModalEscape(tea.KeyPressMsg{Code: tea.KeyEscape}); !handled || fmt.Sprint(answers) != "[false]" {
		t.Fatalf("Esc: handled %t, answers %v", handled, answers)
	}
}

// The width follows the longest detail or list line, at least 40
// columns; notes wrap at 72.
func TestQuestionLayout(t *testing.T) {
	t.Parallel()
	q := dialog.NewQuestion("Quit?", nil)
	q.Details = [][2]string{{"Context", "dev"}, {"Pod", "web"}}
	q.Items = []string{"port forward 8080:80"}
	q.Notes = []string{strings.Repeat("word ", 30)}
	w, h := q.PreferredSize(0, 0)
	if w != 72 {
		t.Fatalf("width %d, want 72", w)
	}
	q.SetDimensions(w, h)
	rows := strings.Split(ansi.Strip(q.View().Content), "\n")
	if len(rows) != h {
		t.Fatalf("%d rows, want the preferred height %d", len(rows), h)
	}
	text := strings.Join(rows, "\n")
	for _, want := range []string{"Quit?", "Context:  dev", "Pod:      web", "  port forward 8080:80", "[ Yes ] [< No >]"} {
		if !strings.Contains(text, want) {
			t.Errorf("the question lacks %q:\n%s", want, text)
		}
	}
	if rules := q.RuleRows(); len(rules) != 1 || rules[0] != h-2 {
		t.Errorf("rule rows %v, want [%d]", rules, h-2)
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		line          string
		width, indent int
		want          []string
	}{
		{name: "fits", line: "short line", width: 30, want: []string{"short line"}},
		{name: "at spaces", line: "one two three four five six seven eight", width: 24, indent: 2,
			want: []string{"one two three four five", "  six seven eight"}},
		{name: "long word cut", line: strings.Repeat("x", 50), width: 22,
			want: []string{strings.Repeat("x", 22), strings.Repeat("x", 22), strings.Repeat("x", 6)}},
		{name: "too narrow", line: strings.Repeat("y ", 20), width: 25, indent: 10, want: []string{strings.Repeat("y ", 20)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := dialog.Wrap(tc.line, tc.width, tc.indent); strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("Wrap = %q, want %q", got, tc.want)
			}
		})
	}
}
