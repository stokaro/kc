package list

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stokaro/kc/tui/panel"
	table "github.com/stokaro/kc/tui/table"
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

func staleTestRows() []table.Row {
	return []table.Row{
		parentRow{},
		newRow("web-1", []string{"web-1", "Running"}, &notReadyStyle),
	}
}

func TestStaleFolderMarksTheFrame(t *testing.T) {
	since := time.Date(2026, 11, 28, 15, 4, 5, 0, time.Local)
	errDown := errors.New("connection refused")
	byHook := func(at time.Time, err error) []string {
		return []string{err.Error() + " since " + at.Format(time.TimeOnly), err.Error()}
	}
	tests := []struct {
		name  string
		since time.Time
		hook  func(time.Time, error) []string
		alert []string
	}{
		{name: "default", since: since, alert: []string{"stale since 15:04:05", "stale"}},
		{name: "hook", since: since, hook: byHook, alert: []string{"connection refused since 15:04:05", "connection refused"}},
		{name: "current", since: time.Time{}, hook: byHook},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := &staleRowsFolder{rows: staleTestRows(), since: tt.since, err: errDown}
			w := folderWidget(t, f, Hooks{StaleAlert: tt.hook}, 40, 10)
			info := w.FrameInfo(t.Context(), panel.FrameInfoRequest{Width: 40})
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
	rows := newDisplayList(src, nil).Lines(ctx, 0, 2)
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
	_, _, styles, _ = newDisplayList(src, nil).Lines(ctx, 0, 2)[1].Columns()
	if len(styles) == 0 || styles[0] == &staleStyle || !sameColor(styles[0].GetForeground(), notReadyStyle.GetForeground()) {
		t.Errorf("current row style = %v, want its own color", styles)
	}
}
