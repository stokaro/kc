package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kccluster "github.com/stokaro/kc/internal/cluster"
	"github.com/stokaro/kc/internal/kubeerr"
	models "github.com/stokaro/kc/internal/models"
	listwidget "github.com/stokaro/kc/tui/panel/list"
	"github.com/stokaro/kc/tui/table"
)

// What kc adds to tui's list widget (ADR 0431): Enter on its request rows,
// the notices about Kubernetes errors, and the view options its folders
// take.

// listOptions are a panel's view options for the folders its list shows:
// the object order, the columns, the grouping by namespace and the
// resource view toggles.
type listOptions struct {
	objOrder        string
	columnsMode     string
	groupNamespaces bool
	resShowNonEmpty bool
	resOrder        string
}

// defaultListOptions are the options of a new panel.
func defaultListOptions() listOptions {
	return listOptions{
		objOrder:        "name",
		columnsMode:     "normal",
		groupNamespaces: true,
		resOrder:        "favorites",
	}
}

// apply hands the options to a folder that takes them.
func (o *listOptions) apply(f models.Folder) {
	if configurable, ok := f.(models.ObjectOrderConfigurable); ok {
		configurable.ApplyObjectOrder(o.objOrder)
	}
	if c, ok := f.(models.ColumnsModeConfigurable); ok {
		c.ApplyColumnsMode(o.columnsMode)
	}
	if g, ok := f.(models.NamespaceGroupingConfigurable); ok {
		g.ApplyNamespaceGrouping(o.groupNamespaces)
	}
}

// setColumnsMode keeps "wide" and makes anything else "normal".
func (o *listOptions) setColumnsMode(mode string) {
	if strings.EqualFold(mode, "wide") {
		o.columnsMode = "wide"
	} else {
		o.columnsMode = "normal"
	}
}

// setResourceView keeps the resource view toggles; an unknown order is
// "favorites".
func (o *listOptions) setResourceView(showNonEmpty bool, order string) {
	o.resShowNonEmpty = showNonEmpty
	switch order {
	case "alpha", "group", "favorites":
		o.resOrder = order
	default:
		o.resOrder = "favorites"
	}
}

// listHooks are the hooks of the panel's list widget.
func (p *Panel) listHooks() listwidget.Hooks {
	return listwidget.Hooks{
		Enter:      listEnter,
		Link:       isObjectLink,
		Name:       objectRowName,
		Key:        p.listKey,
		Configure:  func(f models.Folder) { p.listOpts.apply(f) },
		Notice:     listNoticeFor,
		StaleAlert: staleAlert,
	}
}

// listKey is C-w in the list: it switches between the normal and the wide
// columns.
func (p *Panel) listKey(ctx context.Context, key tea.KeyMsg) (tea.Cmd, bool) {
	if key.String() != "ctrl+w" {
		return nil, false
	}
	if p.listOpts.columnsMode == "wide" {
		p.listOpts.setColumnsMode("normal")
	} else {
		p.listOpts.setColumnsMode("wide")
	}
	if lw := p.listWidget(ctx); lw != nil {
		lw.Reconfigure(ctx)
	}
	return nil, true
}

// listEnter answers Enter on the rows that ask the App for something: a
// confirmed change, a message, a shell, a linked object.
func listEnter(row table.Row) (tea.Cmd, bool) {
	if action, ok := row.(models.ConfirmedAction); ok {
		return func() tea.Msg { return models.ConfirmRequest{Action: action} }, true
	}
	if mr, ok := row.(models.MessageRow); ok {
		msg := mr.EnterMessage()
		return func() tea.Msg { return msg }, true
	}
	if launcher, ok := row.(models.ExecLauncher); ok {
		if item, ok := row.(models.Item); ok {
			mode := launcher.ExecMode()
			return func() tea.Msg { return models.ExecRequest{Item: item, Mode: mode} }, true
		}
	}
	if link, ok := row.(models.ObjectLink); ok {
		return func() tea.Msg { return models.OpenObjectRequest{Link: link} }, true
	}
	return nil, false
}

// isObjectLink reports a link to a live object, which carries its own "@"
// marker.
func isObjectLink(row table.Row) bool {
	_, ok := row.(models.ObjectLink)
	return ok
}

// objectRowName is the object's name, which Select group matches, for an
// object row.
func objectRowName(row table.Row) (string, bool) {
	if obj, ok := row.(models.ObjectItem); ok {
		return obj.Name(), true
	}
	return "", false
}

// SortState describes the sort of an object list.
type SortState struct {
	// Keys are the order keys of the columns, Titles their titles.
	Keys   []string
	Titles []string
	// Applied is the order the rows are sorted by.
	Applied string
}

// folderSortState returns the sort of f. ok is false when f cannot sort by
// column.
func folderSortState(f models.Folder) (SortState, bool) {
	sortable, ok := f.(models.ObjectSortable)
	if !ok {
		return SortState{}, false
	}
	st := SortState{Keys: sortable.SortKeys(), Applied: sortable.ObjectOrder()}
	cols := f.Columns()
	st.Titles = make([]string, len(st.Keys))
	for i, k := range st.Keys {
		st.Titles[i] = k
		// A load between the two reads can change the columns.
		if len(cols) == len(st.Keys) {
			st.Titles[i] = strings.TrimSpace(cols[i].Title)
		}
	}
	return st, true
}

// folderNamespace is the namespace f lists, when it says.
func folderNamespace(f models.Folder) string {
	if ns, ok := f.(interface{ Namespace() string }); ok {
		return ns.Namespace()
	}
	return ""
}

// Hints of the notices, by what helps.
const (
	hintConnection = "C-r retries · Context... (Left/Right menu) picks another"
	hintForbidden  = "C-r reads again"
	hintNamespace  = "Namespace... (Left/Right menu) picks another"
	hintRetry      = "C-r retries"
)

// listNoticeFor is the notice for err, the reason a folder lists nothing.
func listNoticeFor(err error) listwidget.Notice {
	if err == nil {
		return listwidget.Notice{}
	}
	if loading, ok := errors.AsType[*models.ListLoading](err); ok {
		return listwidget.Notice{Problem: upperFirst(loading.Error()) + "…", Pending: true}
	}
	kind := kubeerr.KindOf(err)
	if kind == kubeerr.KindOther && errors.Is(err, kccluster.ErrDiscoveryPending) {
		return listwidget.Notice{Problem: "Reading the API discovery…", Pending: true}
	}
	n := listwidget.Notice{Problem: kubeerr.Describe(err)}
	switch {
	case kind.Connection():
		n.Hint = hintConnection
	case kind == kubeerr.KindForbidden:
		n.Hint = hintForbidden
	case kind == kubeerr.KindNamespaceMissing:
		n.Hint = hintNamespace
	default:
		n.Hint = hintRetry
	}
	return n
}

// upperFirst returns s with its first letter in upper case.
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// staleAlert is the frame's alert for rows left from before since:
// "unreachable since 15:04:05, retrying", or what the server said about
// the credentials or its certificate; then the shorter forms a narrow
// panel draws, without ", retrying" and without the time. The time is
// local, as the clock the user reads.
func staleAlert(since time.Time, err error) []string {
	what := "unreachable"
	switch kubeerr.KindOf(err) {
	case kubeerr.KindCredentials:
		what = "credentials rejected"
	case kubeerr.KindCertificate:
		what = "certificate not trusted"
	}
	at := what + " since " + since.Local().Format(time.TimeOnly)
	return []string{at + ", retrying", at, what}
}
