package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/help"
	"github.com/stokaro/kc/internal/nodeaction"
	"github.com/stokaro/kc/internal/visibility"
	"github.com/stokaro/kc/pkg/appconfig"
)

// ctrlH is the key a terminal that sends ^H for Backspace delivers.
var ctrlH = tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl}

// Terminals send DEL or ^H for Backspace; Bubble Tea reports ^H as
// ctrl+h. Lists that edit a filter or a field took only "backspace".
func TestCtrlHIsBackspaceInLists(t *testing.T) {
	t.Parallel()
	t.Run("scope picker", func(t *testing.T) {
		t.Parallel()
		m := NewScopePickerModel([]scopeChoice{{Label: "default", Value: "default"}, {Label: "shop", Value: "shop"}}, "", nil, nil)
		m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
		m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		m.Update(ctrlH)
		if m.filter != "s" {
			t.Fatalf("filter after s, x, C-h = %q, want %q", m.filter, "s")
		}
	})
	t.Run("visibility editor", func(t *testing.T) {
		t.Parallel()
		m := newTestEditor(t, "app", visibility.Profile{}, appconfig.ResourcesVisibilityConfig{})
		m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
		m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
		m.Update(ctrlH)
		if m.filter != "p" {
			t.Fatalf("filter after p, q, C-h = %q, want %q", m.filter, "p")
		}
	})
	t.Run("drain options", func(t *testing.T) {
		t.Parallel()
		form := newDrainOptionsModel(nodeTarget{nodes: []string{"a"}}, nodeaction.DefaultDrainOptions())
		// OK -> Cancel -> grace period, which reads -1.
		pressNode(t, form, "down", "down")
		form.Update(ctrlH)
		form.Update(ctrlH)
		pressNode(t, form, "3", "0", "up", "up")
		msg, ok := pressNode(t, form, "enter").(nodeDrainOptionsMsg)
		if !ok || msg.opts.GracePeriodSeconds != 30 {
			t.Fatalf("grace after C-h C-h 3 0 = %+v (ok %v), want 30", msg.opts, ok)
		}
	})
	t.Run("help back", func(t *testing.T) {
		t.Parallel()
		a := helpTestApp(t, 120, 40)
		a.showHelp(help.Index)
		viewString(a.View())
		v := a.helpViewer
		helpPress(a, tea.KeyTab)
		target := v.links[v.focus].target
		helpPress(a, tea.KeyEnter)
		if v.Page() != target {
			t.Fatalf("Enter on a link to %q shows %q", target, v.Page())
		}
		a.Update(ctrlH)
		if v.Page() != help.Index {
			t.Fatalf("C-h (Back) shows %q, want the index", v.Page())
		}
	})
}
