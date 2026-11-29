package models

import (
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/stokaro/kc/internal/table"
)

// renderNarrow draws rows under cols as a panel of an 80x24 terminal does:
// 38 cells wide, with column borders.
func renderNarrow(t *testing.T, cols []table.Column, rows ...[]string) string {
	t.Helper()
	list := make([]table.Row, len(rows))
	for i, cells := range rows {
		list[i] = table.SimpleRow{ID: strconv.Itoa(i), Cells: cells}
	}
	bt := table.NewBigTable(cols, table.NewSliceList(list), 38, len(rows)+2)
	bt.BorderVertical(t.Context(), true)
	bt.Refresh(t.Context())
	return ansi.Strip(bt.View().Content)
}

// At 80x24 a pod's Status was cut to "ImageP" and "Runnin" (#387). The
// Name column now gives up width first, cut in the middle, so the status
// is whole and two pods of one ReplicaSet still differ.
func TestNarrowPodListKeepsTheStatus(t *testing.T) {
	t.Parallel()
	var cols []table.Column
	for _, name := range []string{"Name", "Ready", "Status", "Restarts", "Age"} {
		cols = append(cols, serverTableColumn(metav1.TableColumnDefinition{Name: name}))
	}
	view := renderNarrow(t, cols,
		[]string{"/checkout-c576d7dff-rc5r9", "0/1", "ImagePullBackOff", "0", "109m"},
		[]string{"/web-6989b69646-lwzxt", "1/1", "Running", "0", "109m"},
		[]string{"/web-6989b69646-qtjvj", "1/1", "Running", "0", "109m"},
	)
	for _, want := range []string{"│ImagePullBackOff", "-lwzxt│1/1  │Running", "-qtjvj│1/1  │Running"} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
}

// In a wide panel the Name column keeps its text and the line pans, as
// before: it gives way only down to two fifths of the panel.
func TestWidePodListKeepsTheNames(t *testing.T) {
	t.Parallel()
	var cols []table.Column
	for _, name := range []string{"Name", "Ready", "Status", "Restarts", "Age", "CPU", "MEM", "%CPU/R", "%MEM/L"} {
		cols = append(cols, serverTableColumn(metav1.TableColumnDefinition{Name: name}))
	}
	list := table.NewSliceList([]table.Row{
		table.SimpleRow{ID: "a", Cells: []string{"/catalog-69856bb98f-nrznt", "1/1", "Running", "1", "121m", "1m", "0Mi", "10", "2"}},
		table.SimpleRow{ID: "b", Cells: []string{"/checkout-c576d7dff-rc5r9", "0/1", "ImagePullBackOff", "0", "121m", "n/a", "n/a", "n/a", "n/a"}},
	})
	bt := table.NewBigTable(cols, list, 73, 4)
	bt.BorderVertical(t.Context(), true)
	bt.Refresh(t.Context())
	view := ansi.Strip(bt.View().Content)
	for _, want := range []string{"/catalog-69856bb98f-nrznt│", "/checkout-c576d7dff-rc5r9│"} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
}

// At 80x24 the Count column of a type list was past the right edge and the
// Group column was cut (#387). Both now fit beside a shortened name.
func TestNarrowTypeListShowsTheCount(t *testing.T) {
	t.Parallel()
	view := renderNarrow(t, resourceTypeColumns(),
		[]string{"/horizontalpodautoscalers", "autoscaling/v2", "1"},
		[]string{"/networkpolicies", "networking.k8s.io/v1", "2"},
		[]string{"/helm", "helm.sh/release.v1", ""},
	)
	lines := strings.Split(view, "\n")
	if !strings.HasSuffix(strings.TrimRight(lines[0], " "), "Count") {
		t.Errorf("the header does not end with Count:\n%s", view)
	}
	for _, want := range []string{"│autoscaling/v2  │1", "│2"} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
}

// At 80x24 two overview rows both read "/workloads …" (#387). The name now
// keeps enough to tell them apart, and every state stays whole.
func TestNarrowOverviewTellsFindingsApart(t *testing.T) {
	t.Parallel()
	view := renderNarrow(t, overviewFindingColumns(),
		[]string{"  Health · namespace shop", "4 failed, 1 warning", "8 ok, 4 n/a"},
		[]string{"/workloads unavailable", "1", "failed"},
		[]string{"/workloads rolling out", "1", "failed"},
		[]string{"/nodes cpu", "pods 0% (23/25 measured) req 8% lim 3% of alloc", "ok"},
	)
	for _, want := range []string{"/workloads una…", "/workloads rol…", "│8 ok, 4 n/a", "│failed"} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
}
