package ui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"

	kccluster "github.com/stokaro/kc/internal/cluster"
	models "github.com/stokaro/kc/internal/models"
	"github.com/stokaro/kc/tui/table"
)

var forbiddenConfigMaps = apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "",
	errors.New(`User "limited" cannot list resource "configmaps" in API group "" in the namespace "team-a"`))

func refusedURLError(host string) error {
	return &url.Error{Op: "Get", URL: "https://" + host + "/api", Err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}}
}

func TestListNoticeFor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		err         error
		wantProblem string
		wantHint    string
		wantPending bool
	}{
		{name: "nil", err: nil},
		{name: "refused", err: refusedURLError("127.0.0.1:6443"), wantProblem: "Cannot reach 127.0.0.1:6443: connection refused", wantHint: hintConnection},
		{name: "forbidden", err: forbiddenConfigMaps, wantProblem: "Not allowed to list configmaps in team-a (user limited)", wantHint: hintForbidden},
		{
			name:        "missing namespace",
			err:         apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, "shpo"),
			wantProblem: "Namespace shpo does not exist",
			wantHint:    hintNamespace,
		},
		{name: "discovery pending", err: fmt.Errorf("pods: %w", kccluster.ErrDiscoveryPending), wantProblem: "Reading the API discovery", wantPending: true},
		{name: "other", err: errors.New("boom"), wantProblem: "Boom", wantHint: hintRetry},
		// A first read that has not ended is said in the text color, with
		// no hint: nothing failed (#387).
		{name: "first read", err: &models.ListLoading{Resource: "pods"}, wantProblem: "Reading pods…", wantPending: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n := listNoticeFor(tt.err)
			if !strings.Contains(n.Problem, tt.wantProblem) || (tt.wantProblem == "") != (n.Problem == "") {
				t.Errorf("Problem = %q, want it to contain %q", n.Problem, tt.wantProblem)
			}
			if n.Hint != tt.wantHint {
				t.Errorf("Hint = %q, want %q", n.Hint, tt.wantHint)
			}
			if n.Pending != tt.wantPending {
				t.Errorf("Pending = %t, want %t", n.Pending, tt.wantPending)
			}
		})
	}
}

func TestStaleAlertWording(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 11, 28, 15, 4, 5, 0, time.Local)
	tests := []struct {
		name  string
		err   error
		alert []string
	}{
		{
			name: "unreachable", err: refusedURLError("10.0.0.1:6443"),
			alert: []string{"unreachable since 15:04:05, retrying", "unreachable since 15:04:05", "unreachable"},
		},
		{
			name: "credentials", err: apierrors.NewUnauthorized("token expired"),
			alert: []string{"credentials rejected since 15:04:05, retrying", "credentials rejected since 15:04:05", "credentials rejected"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := staleAlert(since, tt.err); !slices.Equal(got, tt.alert) {
				t.Errorf("staleAlert = %q, want %q", got, tt.alert)
			}
		})
	}
}

// optionsFolder records the view options the panel hands it.
type optionsFolder struct {
	orders   []string
	modes    []string
	grouping []bool
	spans    bool
	cols     []table.Column
}

func (f *optionsFolder) ApplyObjectOrder(order string)         { f.orders = append(f.orders, order) }
func (f *optionsFolder) ApplyColumnsMode(mode string)          { f.modes = append(f.modes, mode) }
func (f *optionsFolder) ApplyNamespaceGrouping(on bool)        { f.grouping = append(f.grouping, on) }
func (f *optionsFolder) NamespaceGrouping() (on, applies bool) { return true, f.spans }
func (f *optionsFolder) SortMark() (models.SortMark, bool) {
	return models.SortMark{}, false
}
func (f *optionsFolder) SortKeys() []string  { return []string{"name", "age"} }
func (f *optionsFolder) ObjectOrder() string { return "-age" }

func (f *optionsFolder) Columns() []table.Column { return f.cols }
func (f *optionsFolder) Path() []string          { return nil }
func (f *optionsFolder) ItemByID(context.Context, string) (models.Item, bool) {
	return nil, false
}
func (f *optionsFolder) Lines(_ context.Context, _, _ int) []table.Row       { return nil }
func (f *optionsFolder) Above(context.Context, string, int) []table.Row      { return nil }
func (f *optionsFolder) Below(context.Context, string, int) []table.Row      { return nil }
func (f *optionsFolder) Len(context.Context) int                             { return 0 }
func (f *optionsFolder) Find(context.Context, string) (int, table.Row, bool) { return -1, nil, false }

func optionsPanel(t *testing.T, f *optionsFolder) *Panel {
	t.Helper()
	ctx := t.Context()
	p := NewPanel("t")
	p.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	p.UseFolder(ctx, true)
	p.SetFolder(ctx, f, false)
	return p
}

// The panel's object order reaches the folder its list shows, when the
// folder is set and again when the order changes.
func TestPanelAppliesObjectOrderToFolder(t *testing.T) {
	ctx := t.Context()
	f := &optionsFolder{}
	p := optionsPanel(t, f)
	if !slices.Equal(f.orders, []string{models.NormalizeObjectOrder("name")}) {
		t.Fatalf("orders applied = %q, want the default", f.orders)
	}
	p.SetObjectOrder(ctx, "Creation")
	if len(f.orders) != 2 || f.orders[1] != models.NormalizeObjectOrder("creation") || p.ObjectOrder() != f.orders[1] {
		t.Fatalf("orders applied = %q, panel order %q", f.orders, p.ObjectOrder())
	}
	p.SetNamespaceGrouping(ctx, false)
	if !slices.Equal(f.grouping, []bool{true, true, false}) {
		t.Fatalf("grouping applied = %v", f.grouping)
	}
	if on, applies := p.NamespaceGrouping(); on || applies {
		t.Fatalf("NamespaceGrouping = %t %t, want off and not applying to one namespace", on, applies)
	}
	f.spans = true
	if _, applies := p.NamespaceGrouping(); !applies {
		t.Fatal("NamespaceGrouping does not apply to a list across namespaces")
	}
}

// C-w and the panel options change the panel's columns mode; the folder
// it lists must be told, or the list keeps the configured columns.
func TestColumnsModeReachesTheFolder(t *testing.T) {
	ctx := t.Context()
	f := &optionsFolder{}
	p := optionsPanel(t, f)
	p.Update(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	if p.ColumnsMode() != "wide" {
		t.Fatalf("C-w left the columns %q", p.ColumnsMode())
	}
	p.Update(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	p.SetColumnsMode(ctx, "WIDE")
	want := []string{"normal", "wide", "normal", "wide"}
	if !slices.Equal(f.modes, want) {
		t.Fatalf("modes applied = %q, want %q", f.modes, want)
	}
}

func TestSortStateReportsFolderSort(t *testing.T) {
	ctx := t.Context()
	p := optionsPanel(t, &optionsFolder{cols: []table.Column{{Title: " Name"}, {Title: "Age"}}})
	st, ok := p.SortState(ctx)
	if !ok {
		t.Fatal("SortState not ok for a sortable folder")
	}
	if got := fmt.Sprintf("%v %v %s", st.Keys, st.Titles, st.Applied); got != "[name age] [Name Age] -age" {
		t.Errorf("SortState = %s", got)
	}
	p.SetFolder(ctx, emptyListFolder{}, false)
	if _, ok := p.SortState(ctx); ok {
		t.Error("SortState ok for a folder that cannot sort")
	}
}

// emptyListFolder lists nothing and takes no options.
type emptyListFolder struct{}

func (emptyListFolder) Columns() []table.Column                              { return nil }
func (emptyListFolder) Path() []string                                       { return nil }
func (emptyListFolder) ItemByID(context.Context, string) (models.Item, bool) { return nil, false }
func (emptyListFolder) Lines(_ context.Context, _, _ int) []table.Row        { return nil }
func (emptyListFolder) Above(context.Context, string, int) []table.Row       { return nil }
func (emptyListFolder) Below(context.Context, string, int) []table.Row       { return nil }
func (emptyListFolder) Len(context.Context) int                              { return 0 }
func (emptyListFolder) Find(context.Context, string) (int, table.Row, bool) {
	return -1, nil, false
}
