package app_test

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/tui/app"
	"github.com/stokaro/kc/tui/keys"
)

// trace records the steps a key press reached.
type trace struct {
	steps []string
	// takes names the step that takes the key.
	takes string
	// esc is what the Keys step was told.
	esc bool
}

func (tr *trace) step(name string) func(tea.KeyPressMsg) (tea.Cmd, bool) {
	return func(tea.KeyPressMsg) (tea.Cmd, bool) {
		tr.steps = append(tr.steps, name)
		return nil, tr.takes == name
	}
}

func (tr *trace) route(prefixes *keys.Prefixes) app.Route {
	return app.Route{
		Prefixes: prefixes,
		Shell:    tr.step("shell"),
		Menu:     tr.step("menu"),
		Held:     tr.step("held"),
		Search:   tr.step("search"),
		CtrlX: func(tea.KeyPressMsg) tea.Cmd {
			tr.steps = append(tr.steps, "ctrlx")
			return nil
		},
		Line: tr.step("line"),
		Keys: func(_ tea.KeyPressMsg, esc bool) (tea.Cmd, bool) {
			tr.steps = append(tr.steps, "keys")
			tr.esc = esc
			return nil, tr.takes == "keys"
		},
		Panel: tr.step("panel"),
		Type: func(tea.KeyPressMsg) tea.Cmd {
			tr.steps = append(tr.steps, "type")
			return nil
		},
	}
}

// A key walks the steps in mc's order, and the first step that takes it
// ends the walk.
func TestRouteOrder(t *testing.T) {
	all := []string{"shell", "menu", "held", "search", "line", "keys", "panel", "type"}
	for i, takes := range all {
		tr := &trace{takes: takes}
		tr.route(nil).Key(tea.KeyPressMsg{Code: 'a', Text: "a"})
		if want := all[:i+1]; !slices.Equal(tr.steps, want) {
			t.Errorf("step %s takes the key: walked %v, want %v", takes, tr.steps, want)
		}
	}
}

// The key after C-x goes to the CtrlX step and no further, after the steps
// that take every key; the key after Esc reaches the program's keys with
// esc set. Either prefix ends with that key.
func TestRoutePrefixes(t *testing.T) {
	var prefixes keys.Prefixes
	prefixes.ArmCtrlX()
	tr := &trace{}
	tr.route(&prefixes).Key(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if want := []string{"shell", "menu", "held", "search", "ctrlx"}; !slices.Equal(tr.steps, want) {
		t.Errorf("after C-x walked %v, want %v", tr.steps, want)
	}
	if prefixes.Pending() != keys.NoPrefix {
		t.Errorf("C-x still waits after its key")
	}

	prefixes.ArmEsc(time.Second)
	tr = &trace{takes: "keys"}
	tr.route(&prefixes).Key(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !tr.esc {
		t.Errorf("the key after Esc reached Keys without esc")
	}
	if prefixes.Pending() != keys.NoPrefix {
		t.Errorf("Esc still waits after its key")
	}

	tr = &trace{takes: "keys"}
	tr.route(&prefixes).Key(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if tr.esc {
		t.Errorf("a key with no prefix reached Keys with esc")
	}
}

// Steps left out are skipped, and a key nobody takes returns no command.
func TestRouteOptionalSteps(t *testing.T) {
	var got []string
	r := app.Route{
		Panel: func(tea.KeyPressMsg) (tea.Cmd, bool) {
			got = append(got, "panel")
			return nil, false
		},
	}
	if cmd := r.Key(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Errorf("a key nobody took returned a command")
	}
	if !slices.Equal(got, []string{"panel"}) {
		t.Errorf("walked %v, want [panel]", got)
	}
	// A C-x prefix without a CtrlX step still ends with its key.
	var prefixes keys.Prefixes
	prefixes.ArmCtrlX()
	got = nil
	r.Prefixes = &prefixes
	r.Key(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if len(got) != 0 {
		t.Errorf("the key after C-x walked on to %v", got)
	}
}
