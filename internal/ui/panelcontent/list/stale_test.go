package list

import (
	"errors"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	models "github.com/stokaro/kc/internal/models"
	table "github.com/stokaro/kc/internal/table"
	panelcontent "github.com/stokaro/kc/internal/ui/panelcontent"
)

// staleRowsFolder serves fixed rows and says since when they are stale.
type staleRowsFolder struct {
	rowsFolder
	since time.Time
	err   error
}

func (f *staleRowsFolder) Stale() (time.Time, error) {
	if f.since.IsZero() {
		return time.Time{}, nil
	}
	return f.since, f.err
}

func refused() error {
	return &url.Error{Op: "Get", URL: "https://10.0.0.1:6443/api/v1/pods", Err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}}
}

func staleTestRows() []table.Row {
	return []table.Row{
		models.BackItem{},
		models.NewSimpleItem("web-1", []string{"web-1", "Running"}, nil, models.NotReadyStyle()),
	}
}

func TestStaleFolderMarksTheFrame(t *testing.T) {
	since := time.Date(2026, 11, 28, 15, 4, 5, 0, time.Local)
	tests := []struct {
		name  string
		since time.Time
		err   error
		alert []string
	}{
		{
			name: "unreachable", since: since, err: refused(),
			alert: []string{"unreachable since 15:04:05, retrying", "unreachable since 15:04:05", "unreachable"},
		},
		{
			name: "credentials", since: since, err: apierrors.NewUnauthorized("token expired"),
			alert: []string{"credentials rejected since 15:04:05, retrying", "credentials rejected since 15:04:05", "credentials rejected"},
		},
		{name: "current", since: time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := folderWidget(t, &staleRowsFolder{rows: staleTestRows(), since: tt.since, err: tt.err}, 40, 10)
			info := w.FrameInfo(t.Context(), panelcontent.FrameInfoRequest{Width: 40})
			if !slices.Equal(info.Alert, tt.alert) {
				t.Errorf("Alert = %q, want %q", info.Alert, tt.alert)
			}
		})
	}
}

// Stale rows keep their cells and lose their status colors; the back row
// is left alone.
func TestStaleRowsKeepTheirCells(t *testing.T) {
	ctx := t.Context()
	src := &staleRowsFolder{rows: staleTestRows(), since: time.Now(), err: errors.New("connection refused")}
	rows := newDisplayList(src).Lines(ctx, 0, 2)
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if _, ok := rows[0].(staleRow); ok {
		t.Error("the back row is drawn stale")
	}
	_, cells, styles, _ := rows[1].Columns()
	if len(cells) != 2 || strings.TrimSpace(cells[0]) != "web-1" || cells[1] != "Running" {
		t.Errorf("stale cells = %q, want the row's values", cells)
	}
	for i, st := range styles {
		if st != &staleStyle {
			t.Errorf("cell %d style = %v, want the stale style", i, st)
		}
	}

	// The control: the same rows, current, keep their own colors.
	src.since = time.Time{}
	_, _, styles, _ = newDisplayList(src).Lines(ctx, 0, 2)[1].Columns()
	if len(styles) == 0 || styles[0] == &staleStyle || !sameColor(styles[0].GetForeground(), models.NotReadyStyle().GetForeground()) {
		t.Errorf("current row style = %v, want its own color", styles)
	}
}
