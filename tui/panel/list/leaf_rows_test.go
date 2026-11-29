package list

import (
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/stokaro/kc/tui/panel"
	table "github.com/stokaro/kc/tui/table"
)

func TestDecorateRowMarksLeaves(t *testing.T) {
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5C5C"))
	leaf := newRow("key", []string{"ca.crt", "x"}, &whiteStyle)
	status := newRow("bad", []string{"pod-1"}, &red)
	dir := newDirRow("configmaps", func() (panel.Folder, error) { return nil, nil })
	link := newRow("link", []string{"@web"}, &whiteStyle)
	isLink := func(r table.Row) bool { return r == table.Row(link) }

	_, cells, styles, _ := decorateRow(leaf, isLink).Columns()
	if cells[0] != " ca.crt" || cells[1] != "x" {
		t.Fatalf("leaf cells = %q, want indented name", cells)
	}
	if styles[0] != &leafStyle || styles[1] != &leafStyle {
		t.Fatalf("leaf cells should use the leaf style")
	}
	if _, orig, _, _ := leaf.Columns(); orig[0] != "ca.crt" {
		t.Fatalf("decoration must not modify the source row, got %q", orig[0])
	}

	_, _, styles, _ = decorateRow(status, isLink).Columns()
	if styles[0] != &red {
		t.Fatalf("status colors must be kept on leaves")
	}

	if _, cells, _, _ := decorateRow(dir, isLink).Columns(); cells[0] != "/configmaps" {
		t.Fatalf("enterable rows must stay unchanged, got %q", cells[0])
	}
	if _, cells, _, _ := decorateRow(parentRow{}, isLink).Columns(); cells[0] != "/.." {
		t.Fatalf("back row must stay unchanged, got %q", cells[0])
	}
	if _, cells, _, _ := decorateRow(link, isLink).Columns(); cells[0] != "@web" {
		t.Fatalf("a link must stay unchanged, got %q", cells[0])
	}
	if _, cells, _, _ := decorateRow(link, nil).Columns(); cells[0] != " @web" {
		t.Fatalf("without the Link hook a link is a leaf, got %q", cells[0])
	}
}

var _ table.Row = leafRow{}

func TestDisplayListDoesNotModifyFolderRows(t *testing.T) {
	leaf := newRow("key", []string{"ca.crt"}, &whiteStyle)
	src := table.NewSliceList([]table.Row{leaf})
	dl := newDisplayList(src, nil)
	if _, ok := dl.Lines(t.Context(), 0, 1)[0].(leafRow); !ok {
		t.Fatalf("display list should decorate leaves")
	}
	if _, ok := src.Lines(t.Context(), 0, 1)[0].(*fileRow); !ok {
		t.Fatalf("source rows must keep their type after decoration")
	}
}
