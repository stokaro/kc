package dialog_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/tui/dialog"
)

// A confirmation narrower than its notes or its command cut them at the
// edge. Long lines wrap at spaces, and the dialog asks for the height the
// wrapped lines take, so the buttons stay in view. At 30 columns a detail
// value beside a long label has too little room and continues two columns
// in.
func TestConfirmWrapsLongLines(t *testing.T) {
	cmd := "kubectl --context kind-dev scale deployments.apps/web-frontend --replicas=3 -n shop"
	note := "HorizontalPodAutoscaler web-frontend targets web-frontend (min 2, max 10) and may change the count again."
	for _, limit := range []int{40, 30} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			m := dialog.NewConfirm(dialog.Confirmation{
				Title:   "Scale Deployment?",
				Details: [][2]string{{"Context", "kind-dev"}, {"Deployment", "web-frontend with a name longer than the dialog"}},
				Notes:   []string{note},
				Command: cmd,
				Action:  "Scale",
				Danger:  true,
			}, nil)
			w, h := m.PreferredSize(limit, 30)
			if w != limit {
				t.Fatalf("width = %d, want the limit %d", w, limit)
			}
			m.SetDimensions(w, h)
			rows := strings.Split(ansi.Strip(m.View().Content), "\n")
			if len(rows) != h {
				t.Fatalf("%d rows drawn, want the preferred height %d:\n%s", len(rows), h, strings.Join(rows, "\n"))
			}
			for _, r := range rows {
				if ansi.StringWidth(r) > w {
					t.Fatalf("row %q is wider than %d", r, w)
				}
			}
			// At 30 columns the word deployments.apps/web-frontend is longer
			// than a line and is cut into pieces, so compare without spaces.
			squash := func(s string) string { return strings.Join(strings.Fields(s), "") }
			text := strings.Join(strings.Fields(strings.Join(rows, " ")), " ")
			for _, want := range []string{cmd, note, "Deployment: web-frontend with a name longer than the dialog", "[ Scale ] [< Cancel >]"} {
				if !strings.Contains(squash(text), squash(want)) {
					t.Errorf("the dialog does not show %q:\n%s", want, strings.Join(rows, "\n"))
				}
			}
			// Where every word fits, lines break only at spaces.
			if limit == 40 && !strings.Contains(text, cmd) {
				t.Errorf("the command is not broken at spaces only:\n%s", strings.Join(rows, "\n"))
			}
		})
	}
}

func TestConfirmAnswers(t *testing.T) {
	t.Parallel()
	var answers []bool
	m := dialog.NewConfirm(dialog.Confirmation{
		Title:   "Start?",
		Details: [][2]string{{"Context", "dev"}, {"Pod", "p"}},
		Action:  "Start",
	}, func(ok bool) tea.Cmd { answers = append(answers, ok); return nil })
	m.SetDimensions(40, 8)
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"Start?", "Context:  dev", "Pod:      p", "[ Start ] [< Cancel >]"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
	// Enter on Cancel, which has the focus; Tab and Enter on the action;
	// a single Esc; a click on the action button.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.Focus() != 0 {
		t.Fatalf("focus on button %d after Tab, want 0", m.Focus())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if handled, _ := m.HandleModalEscape(tea.KeyPressMsg{Code: tea.KeyEscape}); !handled {
		t.Fatal("Esc not handled")
	}
	rows := strings.Split(ansi.Strip(m.View().Content), "\n")
	last := rows[len(rows)-1]
	m.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: strings.Index(last, "[ Start ]") + 2, Y: len(rows) - 1})
	if got := fmt.Sprint(answers); got != "[false true false true]" {
		t.Fatalf("answers %s, want [false true false true]", got)
	}
}

// The dialog is gray unless it confirms a change that cannot be undone.
func TestConfirmSkin(t *testing.T) {
	t.Parallel()
	for _, danger := range []bool{false, true} {
		m := dialog.NewConfirm(dialog.Confirmation{Title: "Go?", Danger: danger}, nil)
		m.SetDimensions(30, 4)
		want := dialog.Normal().Normal.Width(30).Bold(true).Render(" Go?")
		if danger {
			want = dialog.Danger().Normal.Width(30).Bold(true).Render(" Go?")
		}
		if first, _, _ := strings.Cut(m.View().Content, "\n"); first != want {
			t.Errorf("danger %t: first row %q, want %q", danger, first, want)
		}
	}
}
