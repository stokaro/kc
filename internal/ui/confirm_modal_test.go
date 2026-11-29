package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/internal/models"
	tuiapp "github.com/stokaro/kc/tui/app"
)

type fakeAction struct {
	*models.SimpleItem
	confirmed int
}

func (f *fakeAction) Confirmation() models.Confirmation {
	return models.Confirmation{Title: "Start?", Details: [][2]string{{"Context", "mba"}, {"Pod", "p"}}, Action: "Start"}
}

func (f *fakeAction) Confirm() error { f.confirmed++; return nil }

func answerOf(t *testing.T, cmd tea.Cmd) bool {
	t.Helper()
	if cmd == nil {
		t.Fatalf("no answer")
	}
	return cmd().(confirmResultMsg).ok
}

func TestConfirmModelDefaultsToCancel(t *testing.T) {
	m := NewConfirmModel((&fakeAction{}).Confirmation())
	m.SetDimensions(40, 8)
	view := ansi.Strip(viewString(m.View()))
	for _, want := range []string{"Start?", "Context:  mba", "Pod:      p", "[ Start ] [< Cancel >]"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if answerOf(t, cmd) {
		t.Fatalf("Enter on the default button must cancel")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !answerOf(t, cmd) {
		t.Fatalf("Tab then Enter must confirm")
	}
	if _, cmd := m.HandleModalEscape(tea.KeyPressMsg{Code: tea.KeyEscape}); answerOf(t, cmd) {
		t.Fatalf("Esc must cancel")
	}
}

func TestConfirmRunsActionOnlyWhenApproved(t *testing.T) {
	action := &fakeAction{SimpleItem: models.NewSimpleItem("a", []string{"a"}, nil, models.WhiteStyle())}
	app := withScreen(t, &App{ctx: t.Context(), leftPanel: NewPanel("l"), rightPanel: NewPanel("r")}, 100, 30)
	if !tuiapp.IsBackground(confirmResultMsg{}) {
		t.Fatalf("the dialog's answer must reach the app")
	}
	app.showConfirm(nil, action)
	if !app.screen.Modals().IsVisible() {
		t.Fatalf("no confirmation dialog")
	}
	app.handleConfirmResult(confirmResultMsg{ok: false})
	if action.confirmed != 0 || app.screen.Modals().IsVisible() {
		t.Fatalf("cancel must close without running the action")
	}
	app.showConfirm(nil, action)
	app.handleConfirmResult(confirmResultMsg{ok: true})
	if action.confirmed != 1 {
		t.Fatalf("confirmed %d times, want 1", action.confirmed)
	}
}

// podPicker picks a new pod name on each call of Confirmation, as the
// node shell does, and its follow up starts the pod picked last.
type podPicker struct {
	*models.SimpleItem
	picks int
	pod   string
}

type startPod string

func (p *podPicker) Confirmation() models.Confirmation {
	p.picks++
	p.pod = fmt.Sprintf("kc-node-shell-w-%d", p.picks)
	return models.Confirmation{Title: "Start a privileged node shell?", Details: [][2]string{{"Pod", p.pod}}, Action: "Start"}
}

func (p *podPicker) Confirm() error { return nil }

func (p *podPicker) FollowUp() any { return startPod(p.pod) }

// Start runs the action the dialog showed. On the node shell, kc asked the
// row for its confirmation again when Start was pressed, so the dialog
// named one pod and kc created another.
func TestConfirmStartsWhatTheDialogShowed(t *testing.T) {
	action := &podPicker{SimpleItem: models.NewSimpleItem("shell", []string{"shell"}, nil, models.WhiteStyle())}
	app := withScreen(t, &App{ctx: t.Context(), leftPanel: NewPanel("l"), rightPanel: NewPanel("r")}, 100, 30)
	app.showConfirm(nil, action)
	shown := ansi.Strip(viewString(app.View()))
	if !strings.Contains(shown, "kc-node-shell-w-1") {
		t.Fatalf("the dialog does not name pod kc-node-shell-w-1:\n%s", shown)
	}
	cmd := app.handleConfirmResult(confirmResultMsg{ok: true})
	if cmd == nil {
		t.Fatal("Start ran no follow up")
	}
	if got := cmd(); got != startPod("kc-node-shell-w-1") {
		t.Fatalf("Start started %v, the dialog named kc-node-shell-w-1", got)
	}
}
