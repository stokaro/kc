package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/stokaro/kc/internal/models"
)

// Issue #382: a confirmation narrower than its notes or its command cut
// them at the edge. Long lines wrap at spaces now, and the dialog asks for
// the height the wrapped lines take, so the buttons stay in view. At 30
// columns a detail value beside a long label has too little room and
// continues two columns in.
func TestConfirmModelWrapsLongLines(t *testing.T) {
	cmd := "kubectl --context kind-dev scale deployments.apps/web-frontend --replicas=3 -n shop"
	note := "HorizontalPodAutoscaler web-frontend targets web-frontend (min 2, max 10) and may change the count again."
	for _, limit := range []int{40, 30} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			m := NewConfirmModel(models.Confirmation{
				Title:   "Scale Deployment?",
				Details: [][2]string{{"Context", "kind-dev"}, {"Deployment", "web-frontend with a name longer than the dialog"}},
				Notes:   []string{note},
				Command: cmd,
				Action:  "Scale",
			})
			w, h := m.PreferredSize(limit, 30)
			if w != limit {
				t.Fatalf("width = %d, want the limit %d", w, limit)
			}
			m.SetDimensions(w, h)
			rows := strings.Split(ansi.Strip(viewString(m.View())), "\n")
			if len(rows) != h {
				t.Fatalf("%d rows drawn, want the preferred height %d:\n%s", len(rows), h, strings.Join(rows, "\n"))
			}
			for _, r := range rows {
				if ansi.StringWidth(r) > w {
					t.Fatalf("row %q is wider than %d", r, w)
				}
			}
			// At 30 columns the word deployments.apps/web-frontend is longer
			// than a line and is cut into pieces, so compare without spaces.
			squash := func(s string) string { return strings.Join(strings.Fields(s), "") }
			text := strings.Join(strings.Fields(strings.Join(rows, " ")), " ")
			for _, want := range []string{cmd, note, "Deployment: web-frontend with a name longer than the dialog", "[ Scale ] [< Cancel >]"} {
				if !strings.Contains(squash(text), squash(want)) {
					t.Errorf("the dialog does not show %q:\n%s", want, strings.Join(rows, "\n"))
				}
			}
			// Where every word fits, lines break only at spaces.
			if limit == 40 && !strings.Contains(text, cmd) {
				t.Errorf("the command is not broken at spaces only:\n%s", strings.Join(rows, "\n"))
			}
		})
	}
}
