package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stokaro/kc/internal/models"
	"github.com/stokaro/kc/tui/dialog"
)

// confirmResultMsg reports the answer of a red confirmation dialog.
type confirmResultMsg struct{ ok bool }

// ConfirmModel is the content of a red dialog that confirms a change to
// the cluster: what, where (context, namespace, object), and what stays
// behind. Cancel has the focus, so Enter alone never changes anything.
type ConfirmModel = dialog.Confirm

// NewConfirmModel returns the red dialog for c. It answers with a
// confirmResultMsg; the dialogs that answer on their own path wrap it.
func NewConfirmModel(c models.Confirmation) *ConfirmModel {
	return dialog.NewConfirm(dialog.Confirmation{
		Title:   c.Title,
		Details: c.Details,
		Notes:   c.Notes,
		Command: c.Command,
		Action:  c.Action,
		Danger:  true,
	}, answer)
}

func answer(ok bool) tea.Cmd { return func() tea.Msg { return confirmResultMsg{ok: ok} } }

// pendingConfirmation is the change a red dialog waits to run: either a
// row action, run in place, or a cluster action, run in the background.
type pendingConfirmation struct {
	row      models.ConfirmedAction
	cluster  models.ClusterAction
	panelIdx int // the panel the cluster action came from
	// kubeContext is the context the action changes, for the read-only
	// check when the dialog is answered.
	kubeContext string
	// conn is the connection of the row the action came from; a follow
	// up (the node shell) runs there.
	conn *panelConn
}

// showConfirm opens a red dialog for action, a row of conn, and remembers
// it until the user answers.
func (a *App) showConfirm(conn *panelConn, action models.ConfirmedAction) tea.Cmd {
	return a.showConfirmation(action.Confirmation(), &pendingConfirmation{row: action, kubeContext: conn.name(), conn: conn})
}

// showClusterActionConfirm opens a red dialog for a cluster action in
// kubeContext that came from panel panelIdx.
func (a *App) showClusterActionConfirm(action models.ClusterAction, panelIdx int, kubeContext string) tea.Cmd {
	return a.showConfirmation(action.Confirmation(), &pendingConfirmation{cluster: action, panelIdx: panelIdx, kubeContext: kubeContext, conn: a.ownConn(panelIdx)})
}

// confirmationContext is the Context row of c, "" when it has none.
func confirmationContext(c models.Confirmation) string {
	for _, d := range c.Details {
		if d[0] == "Context" {
			return d[1]
		}
	}
	return ""
}

// showConfirmation opens the red dialog. The context the action changes
// is the confirmation's own Context row, which the row's folder fills in;
// without one, the pending action's. The dialog always names it: with two
// panels in two contexts, it is the last guard against acting in the
// wrong one.
func (a *App) showConfirmation(c models.Confirmation, pending *pendingConfirmation) tea.Cmd {
	if kc := confirmationContext(c); kc != "" {
		pending.kubeContext = kc
	} else if pending.kubeContext != "" {
		c.Details = append([][2]string{{"Context", pending.kubeContext}}, c.Details...)
	}
	model := NewConfirmModel(c)
	// A confirmed action changes the cluster unless it says it is local.
	if !c.Local && a.policyFor(pending.kubeContext).ReadOnly {
		return a.readOnlyRefusal(pending.kubeContext, confirmationName(c))
	}
	modal := NewModal("Confirm", model)
	modal.SetDanger(true)
	a.pendingConfirm = pending
	a.screen.Modals().Register("confirm_action", modal)
	a.configureModalWindowFunc(modal, a.activeIndex(), "", a.contentWindow(model.Size()))
	a.screen.Modals().Show("confirm_action")
	a.invalidateView("confirm action")
	return nil
}

// handleConfirmResult closes the dialog and runs the action when approved.
func (a *App) handleConfirmResult(msg confirmResultMsg) tea.Cmd {
	pending := a.pendingConfirm
	a.pendingConfirm = nil
	a.hideModalName("confirm_action")
	if !msg.ok || pending == nil {
		return nil
	}
	if !pending.local() && a.policyFor(pending.kubeContext).ReadOnly {
		// The context became read-only while the dialog was open.
		return a.readOnlyRefusal(pending.kubeContext, pending.name())
	}
	if pending.cluster != nil {
		return a.runClusterAction(pending.cluster, pending.panelIdx)
	}
	if pending.row == nil {
		return nil
	}
	if err := pending.row.Confirm(); err != nil {
		return a.ShowToast("Failed: "+err.Error(), 5*time.Second)
	}
	if f, ok := pending.row.(models.ConfirmFollowUp); ok {
		next := f.FollowUp()
		if req, ok := next.(models.NodeShellRequest); ok {
			// The node shell runs in the cluster of the row that asked.
			return a.startNodeShell(pending.conn, req)
		}
		return func() tea.Msg { return next }
	}
	return nil
}

// confirmedActionName names a confirmed action in messages: its dialog
// title without the question mark ("Start a debug helper").
func confirmedActionName(action models.ConfirmedAction) string {
	return confirmationName(action.Confirmation())
}

// confirmationName names the action a confirmation asks for, for the
// read-only refusal.
func confirmationName(c models.Confirmation) string {
	if name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(c.Title), "?")); name != "" {
		return name
	}
	return "This action"
}

// name names the pending action, for the read-only refusal.
// local reports whether the pending action changes only kc's own state.
func (p *pendingConfirmation) local() bool {
	return p.row != nil && p.row.Confirmation().Local
}

func (p *pendingConfirmation) name() string {
	switch {
	case p.row != nil:
		return confirmedActionName(p.row)
	case p.cluster != nil:
		return confirmationName(p.cluster.Confirmation())
	}
	return "This action"
}
