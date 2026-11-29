package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/stokaro/kc/internal/models"
	navui "github.com/stokaro/kc/internal/navigation"
	tuimodal "github.com/stokaro/kc/tui/modal"
	uistyles "github.com/stokaro/kc/tui/styles"
)

// newScopedNavigator returns a navigator whose root is scoped to the panel's
// namespace, in the panel's own connection.
func (a *App) newScopedNavigator(idx int) *navui.Navigator {
	panel := a.panelByIndex(idx)
	cfg := a.ensurePanelConfig(panel)
	a.syncPanelConfig(panel)
	deps := a.connDeps(a.ownConn(idx), cfg)
	return navui.NewNavigator(models.NewRootFolder(deps, a.panelScope[idx]))
}

// showNavigatorRoot puts the panel on its navigator's current folder.
func (a *App) showNavigatorRoot(idx int) {
	nav := a.navigatorFor(idx)
	panel := a.panelByIndex(idx)
	if nav == nil || panel == nil {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	defer cancel()
	a.setPanelFolder(ctx, idx, nav.Current(), nav.HasBack())
	panel.SetCurrentPath(a.navigatorPath(nav))
	panel.UseFolder(ctx, true)
	a.applyResourceOptions(panel)
	panel.ResetSelectionTop(ctx)
	a.syncPanelScopeLabels()
}

func (a *App) navigatorFor(idx int) *navui.Navigator {
	if idx == 0 {
		return a.leftNav
	}
	return a.rightNav
}

// namespaceScopeLabel is how a namespace scope reads in the panel frame.
func namespaceScopeLabel(ns string) string {
	if ns == models.AllNamespaces {
		return "all namespaces"
	}
	return ns
}

// panelScopeLabel is what the panel frame shows as its scope.
type panelScopeLabel struct {
	Context   string
	Namespace string // models.AllNamespaces for all
	ReadOnly  bool   // draws readOnlyMarker before the context
}

// readOnlyMarker is drawn in the frame of a panel whose context is in
// read-only mode.
const readOnlyMarker = " RO "

// scopeHits are the frame columns of the context and namespace labels.
type scopeHits struct {
	ctxFrom, ctxTo       int
	nsFrom, nsTo         int
	filterFrom, filterTo int // the row filter label; a click clears it
}

// scopeStyles returns the styles of the context label, the ":" and the
// namespace label. A non-nil tint fills the context label, so a context with
// a configured color stands out, with black or white text for contrast.
func scopeStyles(tint color.Color) (ctx, sep, ns lipgloss.Style) {
	pal := uistyles.Current()
	ctx = lipgloss.NewStyle().Background(pal.Background).Foreground(pal.Context).Bold(true)
	if tint != nil {
		ctx = lipgloss.NewStyle().Background(tint).Foreground(uistyles.ContrastText(tint)).Bold(true)
	}
	sep = lipgloss.NewStyle().Background(pal.Background).Foreground(pal.Foreground)
	ns = lipgloss.NewStyle().Background(pal.Background).Foreground(pal.Namespace).Bold(true)
	return ctx, sep, ns
}

// scopeReadOnlyStyle draws the RO marker before the context label.
var scopeReadOnlyStyle = lipgloss.NewStyle().Background(lipgloss.Red).Foreground(lipgloss.BrightWhite).Bold(true)

// SetScope sets the context and namespace drawn in the frame.
func (p *Panel) SetScope(scope panelScopeLabel) {
	if p.scope == scope {
		return
	}
	p.scope = scope
	p.syncFrameColor()
	p.invalidateRenderCache()
}

// renderScopeLabel renders "─ ctx : ns " after the bottom-left corner, which
// is offset columns wide, in at most maxWidth columns. tint, when not nil,
// is the color configured for the context.
func renderScopeLabel(scope panelScopeLabel, dash string, offset, maxWidth int, tint color.Color) (string, scopeHits) {
	if scope.Context == "" || maxWidth < 8 {
		return "", scopeHits{}
	}
	ctx := " " + scope.Context + " "
	ns := " " + namespaceScopeLabel(scope.Namespace) + " "
	ro := ""
	if scope.ReadOnly {
		ro = readOnlyMarker
	}
	room := maxWidth - lipgloss.Width(dash) - lipgloss.Width(ro) - 1 // the ":" between them
	if lipgloss.Width(ctx)+lipgloss.Width(ns) > room {
		half := max(4, room/2)
		ctx = truncateStringToWidth(ctx, half)
		ns = truncateStringToWidth(ns, max(4, room-lipgloss.Width(ctx)))
	}
	var hits scopeHits
	hits.ctxFrom = offset + lipgloss.Width(dash) + lipgloss.Width(ro)
	hits.ctxTo = hits.ctxFrom + lipgloss.Width(ctx)
	hits.nsFrom = hits.ctxTo + 1
	hits.nsTo = hits.nsFrom + lipgloss.Width(ns)
	ctxStyle, sepStyle, nsStyle := scopeStyles(tint)
	out := dash
	if ro != "" {
		out += scopeReadOnlyStyle.Render(ro)
	}
	out += ctxStyle.Render(ctx) + sepStyle.Render(":") + nsStyle.Render(ns)
	return out, hits
}

// scopeHit reports which scope label is at frame column x: "context",
// "namespace", "filter", or "".
func (p *Panel) scopeHit(x int) string {
	h := p.scopeHits
	switch {
	case x >= h.ctxFrom && x < h.ctxTo:
		return "context"
	case x >= h.nsFrom && x < h.nsTo:
		return "namespace"
	case x >= h.filterFrom && x < h.filterTo:
		return "filter"
	}
	return ""
}

// namespacesLoadedMsg carries the namespace names for a panel's picker.
type namespacesLoadedMsg struct {
	panel int
	// conn is the connection the names were listed in; the picker does
	// not open when the panel switched its context meanwhile.
	conn  string
	names []string
	err   error
}

var namespacesGVR = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}

// loadNamespacesForPicker lists namespaces off the UI thread; the picker
// opens when they arrive. A user who may not list namespaces gets the
// picker at once, with typed entry.
func (a *App) loadNamespacesForPicker(idx int) tea.Cmd {
	conn := a.ownConn(idx)
	cl := conn.cluster()
	if cl == nil {
		return nil
	}
	parent, id := a.ctx, conn.connID()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, requestTimeout)
		defer cancel()
		if err := namespaceListAllowed(ctx, cl); err != nil {
			return namespacesLoadedMsg{panel: idx, conn: id, err: err}
		}
		list, err := cl.ListByGVR(ctx, namespacesGVR, "")
		if err != nil {
			return namespacesLoadedMsg{panel: idx, conn: id, err: err}
		}
		names := make([]string, 0, len(list.Items))
		for i := range list.Items {
			names = append(names, list.Items[i].GetName())
		}
		sort.Strings(names)
		return namespacesLoadedMsg{panel: idx, conn: id, names: names}
	}
}

// namespaceChoices puts "All namespaces" first, then the names.
func namespaceChoices(names []string, current string) []scopeChoice {
	choices := []scopeChoice{{Label: "All namespaces", Value: models.AllNamespaces, Note: "-A"}}
	for _, n := range names {
		c := scopeChoice{Label: n, Value: n}
		choices = append(choices, c)
	}
	for i := range choices {
		if choices[i].Value == current {
			choices[i].Note = strings.TrimSpace(choices[i].Note + " current")
		}
	}
	return choices
}

// showNamespacePicker opens the namespace picker for a panel. When the
// namespaces could not be listed, it offers the known ones and takes a
// typed name.
func (a *App) showNamespacePicker(msg namespacesLoadedMsg) tea.Cmd {
	idx := msg.panel
	if a.ownConn(idx).connID() != msg.conn {
		// The panel switched its context (or C-u moved it) while the
		// names were read: they name another cluster's namespaces.
		return nil
	}
	current := a.panelScope[idx]
	names := msg.names
	var toast tea.Cmd
	if msg.err != nil {
		names = fallbackNamespaceNames(connNamespace(a.ownConn(idx)), a.panelScope, a.namespaceScopes.recent)
		if !errors.Is(msg.err, errNamespaceListForbidden) {
			toast = a.ShowToast("Could not list namespaces: "+msg.err.Error(), 3*time.Second)
		}
	}
	picker := NewScopePickerModel(namespaceChoices(names, current), current, func(c scopeChoice) tea.Cmd {
		a.hideModal()
		return a.setPanelScope(idx, c.Value)
	}, func() tea.Cmd {
		a.hideModal()
		return nil
	})
	title := "Namespace"
	if msg.err != nil {
		picker.AllowTypedEntry()
		title = "Namespace (type a name)"
	}
	modal := NewModal(title, picker)
	modal.SetEsc(tuimodal.EscOnce)
	a.modalManager.Register("namespace_picker", modal)
	a.configureModalWindow(modal, idx, "", 40, min(len(names)+4, 20))
	a.showModal("namespace_picker")
	return toast
}

// setPanelScope changes one panel's namespace scope. A panel showing a
// namespaced resource list stays on that resource in the new scope, even
// when the root hides the type as empty there; anything deeper is specific
// to the old namespace, so the panel goes to its root. The returned command
// says so when the type cannot be opened in the new scope.
func (a *App) setPanelScope(idx int, ns string) tea.Cmd {
	if idx < 0 || idx > 1 {
		return nil
	}
	nav := a.navigatorFor(idx)
	var keep *schema.GroupVersionResource
	if nav != nil && a.navigatorDepth(nav) == 2 {
		if g, ok := nav.Current().(interface {
			GVR() schema.GroupVersionResource
			Namespace() string
		}); ok && g.Namespace() == a.panelScope[idx] {
			gvr := g.GVR()
			keep = &gvr
		}
	}
	a.panelScope[idx] = ns
	a.rememberPanelNamespace(ns)
	newNav := a.newScopedNavigator(idx)
	a.replaceNavigator(idx, newNav)
	var toast tea.Cmd
	if keep != nil {
		ctx, cancel := context.WithTimeout(a.ctx, requestTimeout)
		_, err := navui.GoTo(ctx, newNav, []navui.GoToStep{{SelectionID: resourceRowID(ns, *keep, true), Enter: true}})
		cancel()
		if err != nil {
			ctrllog.FromContext(a.ctx).WithName("scope").Info("resource list not kept", "gvr", keep.String(), "namespace", ns, "error", err.Error())
			toast = a.ShowToast(fmt.Sprintf("Cannot open %s in %s: %v", keep.Resource, namespaceScopeLabel(ns), keepTypeError(err)), 4*time.Second)
		}
	}
	a.cancelJump(idx)
	a.showNavigatorRoot(idx)
	a.syncPanelScopeLabels()
	if idx == a.activePanel {
		a.ensureTermContext()
	}
	a.recordHistory(idx)
	return toast
}

// keepTypeError words why a namespace change could not keep the open type.
func keepTypeError(err error) string {
	if _, ok := errors.AsType[*navui.ItemNotFoundError](err); ok {
		return "the cluster no longer serves this type"
	}
	return err.Error()
}

// syncPanelScopeLabels updates the scope drawn in both panel frames: the
// context and namespace of what each panel shows, so a Describe, Manifest,
// Logs or Info panel names the context of the panel it follows (or of its
// pin), with that context's color and read-only marker.
func (a *App) syncPanelScopeLabels() {
	for idx, panel := range []*Panel{a.leftPanel, a.rightPanel} {
		if panel == nil {
			continue
		}
		name := a.targetConn(idx).name()
		if panel.Mode() == PanelModeCommand {
			// A namespace command runs in the context of the panel that
			// named the namespace.
			if c := commandConnOf(panel); c != nil {
				name = c.name()
			}
		}
		panel.SetScope(panelScopeLabel{Context: name, Namespace: a.targetScope(idx), ReadOnly: a.readOnlyFor(name)})
	}
}

// handleScopeClick opens a picker when a click lands on a panel's scope
// label. It reports whether the click was on a label.
func (a *App) handleScopeClick(m tea.Mouse) (tea.Cmd, bool) {
	idx, hit := a.scopeHitAt(m)
	if hit == "context" || hit == "namespace" {
		if p := a.panelByIndex(idx); p != nil && followerMode(p.Mode()) {
			// The labels of a follower name the other panel's scope; a
			// click here must not change that panel.
			return nil, true
		}
	}
	switch hit {
	case "namespace":
		a.setActivePanel(idx, "scope click")
		return a.loadNamespacesForPicker(idx), true
	case "context":
		a.setActivePanel(idx, "scope click")
		return a.showContextPicker(idx), true
	case "filter":
		a.setActivePanel(idx, "filter click")
		a.clearRowFilter(idx)
		return nil, true
	}
	return nil, false
}

// scopeHitAt returns the panel and the scope label ("context",
// "namespace", "filter" or "") under the mouse.
func (a *App) scopeHitAt(m tea.Mouse) (int, string) {
	leftWidth, rightWidth := a.panelWidths()
	panelHeight := a.panelsHeight()
	if m.Y != a.menuBarRows()+panelHeight-1 {
		return 0, ""
	}
	idx, x := 0, m.X
	if leftWidth <= 0 || (rightWidth > 0 && m.X >= leftWidth) {
		idx, x = 1, m.X-max(0, leftWidth)
	}
	panel := a.panelByIndex(idx)
	if panel == nil {
		return idx, ""
	}
	return idx, panel.scopeHit(x)
}

// scopeLabelAt reports whether the mouse is on a scope label.
func (a *App) scopeLabelAt(m tea.Mouse) bool {
	_, hit := a.scopeHitAt(m)
	return hit != ""
}

// replaceNavigator installs nav for a panel and closes the old one, which
// stops the background work of its folders.
func (a *App) replaceNavigator(idx int, nav *navui.Navigator) {
	old := a.navigatorFor(idx)
	a.setNavigator(idx, nav)
	if old != nil && old != nav {
		old.Close()
	}
}

// setNavigator installs nav for a panel and leaves the old one open, for a
// caller that closes or keeps it.
func (a *App) setNavigator(idx int, nav *navui.Navigator) {
	if idx == 0 {
		a.leftNav = nav
	} else {
		a.rightNav = nav
	}
}

// syncActivity pauses background refreshes while a dialog or menu is open.
func (a *App) syncActivity() {
	if a.activity == nil || a.modalManager == nil {
		return
	}
	open := a.modalManager.IsVisible()
	if open == a.activity.Paused() {
		return
	}
	if open {
		a.activity.Pause()
	} else {
		a.activity.Resume()
	}
}
