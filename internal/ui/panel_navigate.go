package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	navui "github.com/stokaro/kc/internal/navigation"
)

// panelWalkMsg asks a waiting panel navigation to look again.
type panelWalkMsg struct {
	panel int
	gen   uint64
}

// panelNavigation is a running NavigatePanel call.
type panelNavigation struct {
	gen    uint64
	path   PanelPath
	walk   *pathWalk
	onDone func(error) tea.Cmd
	// undo is where the panel was when the walk started, for a walk that
	// puts the panel back when it fails; nil for one that leaves the
	// panel where it stopped.
	undo *panelUndo
	// unshown says that the navigator moved since the panel last showed
	// it; shown, that the panel has shown a folder of this walk.
	unshown, shown bool
}

// panelUndo is where a panel was when a walk started (ADR 0384).
type panelUndo struct {
	// nav is the navigator then, with a checkpoint. A walk that changes
	// the namespace scope replaces the navigator; this one stays open
	// until the walk ends.
	nav    *navui.Navigator
	scope  string
	cursor string     // row ID under the cursor
	prev   *PanelPath // the target of cd - then
}

// NavigatePanel moves panel idx (0 left, 1 right) to p. Elements that are
// not there yet (a type row whose emptiness is still unknown, an object the
// informer has not delivered) are waited for, up to 10 seconds each,
// with ticks; the update goroutine never blocks. The panel shows each
// folder the walk enters by the end of the update that entered it. On
// failure the panel stays where the walk stopped.
//
// onDone runs on the update goroutine when the walk ends: with nil after
// success, or with the error. A nil onDone shows errors as a toast. A
// newer NavigatePanel call on the same panel, or the user navigating that
// panel, ends the walk without calling onDone.
//
// The location the panel had before the call becomes the target of cd -.
// Where the walk ends is recorded in the panel history (C-x h, M-, M-.).
func (a *App) NavigatePanel(idx int, p PanelPath, onDone func(error) tea.Cmd) tea.Cmd {
	return a.startPanelNavigation(idx, p, false, onDone)
}

// navigatePanelOrStay is NavigatePanel for cd: when the walk fails, the
// panel goes back to where it was, with the cursor on the same row, and
// the target of cd - stays (ADR 0384). A walk that fails within the
// update that started it never shows: the panel keeps its folder as it
// was, marks included.
func (a *App) navigatePanelOrStay(idx int, p PanelPath, onDone func(error) tea.Cmd) tea.Cmd {
	return a.startPanelNavigation(idx, p, true, onDone)
}

func (a *App) startPanelNavigation(idx int, p PanelPath, undoOnFailure bool, onDone func(error) tea.Cmd) tea.Cmd {
	if onDone == nil {
		onDone = func(err error) tea.Cmd {
			if err != nil {
				a.notifyIntentErrorf("%v", err)
			}
			return nil
		}
	}
	if idx < 0 || idx > 1 || a.navigatorFor(idx) == nil || a.panelByIndex(idx) == nil {
		return onDone(errors.New("panel not ready"))
	}
	log := ctrllog.FromContext(a.ctx).WithName("navigatePanel")
	log.V(1).Info("navigate", "panel", idx, "path", p.String())

	// A newer walk ends the running one; where it got stays.
	a.endPanelNavigation(idx)
	prev := a.PanelLocation(idx)
	var undo *panelUndo
	if undoOnFailure {
		undo = a.panelUndoPoint(idx)
	}
	a.prevLocation[idx] = &prev

	moved := false
	if ns, ok := a.walkRootScope(idx, p); ok {
		var replaced *navui.Navigator
		replaced, moved = a.navigatorToRoot(idx, ns)
		if replaced != nil && undo == nil {
			replaced.Close()
		}
	}

	a.panelNavGen++
	nav := a.navigatorFor(idx)
	a.panelNavs[idx] = &panelNavigation{
		gen:  a.panelNavGen,
		path: p,
		walk: newPathWalk(nav, p.Elems, p.SelectLast, func(name string) (schema.GroupResource, error) {
			return a.resolveTypeName(idx, name)
		}, time.Now()),
		onDone:  onDone,
		undo:    undo,
		unshown: moved,
	}
	return a.continuePanelNavigation(idx, a.panelNavGen)
}

// walkRootScope reports whether a walk of panel idx to p starts at a
// root, and the namespace scope of that root.
func (a *App) walkRootScope(idx int, p PanelPath) (string, bool) {
	switch {
	case p.Rescope:
		return p.Namespace, true
	case p.Anchor == AnchorHome:
		return a.initialNamespace(), true
	case p.Anchor == AnchorRoot || (p.Anchor == AnchorCurrent && a.typeShortcut(idx, p)):
		return a.panelScope[idx], true
	}
	return "", false
}

// panelUndoPoint records where panel idx is, for a walk that puts it back
// when it fails, and takes a checkpoint of its navigator.
func (a *App) panelUndoPoint(idx int) *panelUndo {
	u := &panelUndo{
		nav:   a.navigatorFor(idx),
		scope: a.panelScope[idx],
		prev:  a.prevLocation[idx],
	}
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	u.cursor = a.panelByIndex(idx).currentSelectionID(ctx)
	cancel()
	u.nav.Checkpoint()
	return u
}

// endPanelNavigation ends the walk of panel idx, if one runs, and keeps
// where it got: it commits the checkpoint, and closes the navigator a
// scope change replaced.
func (a *App) endPanelNavigation(idx int) {
	pn := a.panelNavs[idx]
	a.panelNavs[idx] = nil
	if pn == nil || pn.undo == nil {
		return
	}
	if pn.undo.nav == pn.walk.nav {
		// Also when a swap or a context switch took the navigator away:
		// Close has ended the checkpoint of a replaced navigator.
		pn.undo.nav.Commit()
		return
	}
	// Only the walk still holds the navigator of the old scope.
	pn.undo.nav.Close()
}

// undoPanelNavigation puts panel idx back where the failed walk pn
// started. A panel that never showed the walk still shows its folder as
// it was; otherwise it shows that folder again, with the cursor on the
// row it was on.
func (a *App) undoPanelNavigation(idx int, pn *panelNavigation) {
	u := pn.undo
	if a.navigatorFor(idx) != u.nav {
		// The walk changed the scope: back to the old scope's navigator.
		a.panelScope[idx] = u.scope
		a.replaceNavigator(idx, u.nav)
	}
	u.nav.Rollback()
	a.prevLocation[idx] = u.prev
	if !pn.shown {
		return
	}
	a.syncPanelWithNavigator(idx)
	panel := a.panelByIndex(idx)
	a.applyResourceOptions(panel)
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	panel.SelectByRowID(ctx, u.cursor)
	cancel()
	a.syncPanelScopeLabels()
	a.ensureTermContext()
}

// showPanelWalk shows the folder the walk pn moved panel idx to, unless
// the panel shows it already.
func (a *App) showPanelWalk(idx int, pn *panelNavigation) {
	if !pn.unshown {
		return
	}
	pn.unshown = false
	pn.shown = true
	a.showWalkedFolder(idx)
	a.syncPanelScopeLabels()
}

// PanelLocation returns where panel idx is: its namespace scope and the
// rows entered from the root. NavigatePanel(idx, PanelLocation(idx), nil)
// comes back to it, as long as those rows still exist.
func (a *App) PanelLocation(idx int) PanelPath {
	p := PanelPath{Anchor: AnchorRoot, Rescope: true}
	if idx < 0 || idx > 1 {
		return p
	}
	p.Namespace = a.panelScope[idx]
	if nav := a.navigatorFor(idx); nav != nil {
		for _, id := range nav.Steps() {
			p.Elems = append(p.Elems, PathElem{ID: id})
		}
	}
	return p
}

// continuePanelNavigation advances the walk of panel idx if gen is still
// its current walk, and schedules the next attempt while it waits.
func (a *App) continuePanelNavigation(idx int, gen uint64) tea.Cmd {
	pn := a.panelNavs[idx]
	if pn == nil || pn.gen != gen {
		return nil
	}
	nav := a.navigatorFor(idx)
	if nav != pn.walk.nav {
		// The navigator was replaced (context or scope change, swap).
		a.endPanelNavigation(idx)
		return nil
	}
	before := nav.Current()
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	done, err := pn.walk.advance(ctx, time.Now())
	cancel()
	if nav.Current() != before {
		pn.unshown = true
	}
	switch {
	case errors.Is(err, errWalkMoved):
		a.endPanelNavigation(idx)
		return nil
	case err != nil:
		a.panelNavs[idx] = nil
		ctrllog.FromContext(a.ctx).WithName("navigatePanel").Info("navigation failed", "panel", idx, "path", pn.path.String(), "error", err.Error(), "undo", pn.undo != nil)
		if pn.undo != nil {
			// A failed cd leaves the panel where it was: it went nowhere.
			a.undoPanelNavigation(idx, pn)
			return pn.onDone(err)
		}
		// The panel stays where the walk stopped; that is a place it went.
		a.showPanelWalk(idx, pn)
		a.recordHistory(idx)
		return pn.onDone(err)
	case done:
		a.endPanelNavigation(idx)
		a.showPanelWalk(idx, pn)
		if id := pn.walk.selected; id != "" {
			ctxSel, cancelSel := context.WithTimeout(a.ctx, panelContextTimeout)
			a.panelByIndex(idx).SelectByRowID(ctxSel, id)
			cancelSel()
		}
		// A cd, an overview open or a startup intent lands in the panel
		// history like a move made with Enter.
		a.recordHistory(idx)
		return pn.onDone(nil)
	}
	// The walk waits: the panel shows how far it got.
	a.showPanelWalk(idx, pn)
	return tea.Tick(pathWaitInterval, func(time.Time) tea.Msg {
		return panelWalkMsg{panel: idx, gen: gen}
	})
}

// typeShortcut reports whether a relative path starts with a resource type
// while the panel is somewhere that does not list types; then the path is
// taken from the root.
func (a *App) typeShortcut(idx int, p PanelPath) bool {
	if len(p.Elems) == 0 {
		return false
	}
	first := p.Elems[0]
	if first.Name == "" || first.isParent() {
		return false
	}
	nav := a.navigatorFor(idx)
	if _, ok := nav.Current().(typeFolder); ok || !nav.HasBack() {
		return false
	}
	_, err := a.resolveTypeName(idx, first.Name)
	return err == nil
}

// resolveTypeName maps "po", "pods", "pod" or "deployments.apps" to the
// resource type with the RESTMapper of panel idx's cluster (which knows
// short names).
func (a *App) resolveTypeName(idx int, name string) (schema.GroupResource, error) {
	cl := a.ownConn(idx).cluster()
	if cl == nil {
		return schema.GroupResource{}, errors.New("cluster not ready")
	}
	gvr, err := cl.RESTMapper().ResourceFor(schema.ParseGroupResource(name).WithVersion(""))
	if err != nil {
		return schema.GroupResource{}, fmt.Errorf("unknown resource type %q", name)
	}
	return gvr.GroupResource(), nil
}

// navigatorToRoot puts the navigator of panel idx at the root of
// namespace scope ns and reports whether it moved; the panel shows it
// later (showPanelWalk). The navigator is replaced only when the scope
// changes, so folders of the same scope keep their informers. The
// replaced navigator is returned open, for the caller to close or keep.
func (a *App) navigatorToRoot(idx int, ns string) (replaced *navui.Navigator, moved bool) {
	if ns != a.panelScope[idx] {
		replaced = a.navigatorFor(idx)
		a.panelScope[idx] = ns
		a.setNavigator(idx, a.newScopedNavigator(idx))
		// Lookups in the new root see the rows the panel will show.
		a.applyResourceOptionsToNavigator(idx)
		return replaced, true
	}
	nav := a.navigatorFor(idx)
	if !nav.HasBack() {
		return nil, false
	}
	nav.BackTo(0)
	return nil, true
}

// applyResourceOptionsToNavigator gives the current folder of panel idx's
// navigator the panel's resource view options, without showing it.
func (a *App) applyResourceOptionsToNavigator(idx int) {
	show, order, favorites := a.panelResourceOptions(a.panelByIndex(idx))
	applyResourceOptionsToFolder(a.navigatorFor(idx).Current(), show, order, favorites)
}

// showWalkedFolder shows the navigator's current folder in the panel with
// the cursor at the top, like entering a folder by hand.
func (a *App) showWalkedFolder(idx int) {
	a.syncPanelWithNavigator(idx)
	panel := a.panelByIndex(idx)
	ctx, cancel := context.WithTimeout(a.ctx, panelContextTimeout)
	panel.ResetSelectionTop(ctx)
	cancel()
	a.applyResourceOptions(panel)
	a.ensureTermContext()
}
