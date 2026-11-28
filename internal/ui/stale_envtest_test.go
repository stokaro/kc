package ui

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	corev1 "k8s.io/api/core/v1"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	kccluster "github.com/stokaro/kc/internal/cluster"
	"github.com/stokaro/kc/internal/models"
	kctesting "github.com/stokaro/kc/internal/testing"
	"github.com/stokaro/kc/internal/testing/kcenvtest"
	"github.com/stokaro/kc/pkg/appconfig"
)

// When the API server stops answering, a list keeps the rows of its last
// load, cells and all, draws them stale and names the outage in the frame;
// once the server answers again the mark goes. Before, the next load fell
// back to the informer, whose rows carry none of the server's columns, so
// the cells went blank and nothing said why.
func TestUnreachableServerKeepsTheCellsAndMarksTheFrame(t *testing.T) {
	kcenvtest.Require(t, testCfg)
	proxy := kctesting.NewStallProxy(t, testCfg)
	cl, err := kccluster.New(proxy.Config())
	if err != nil {
		t.Fatalf("cluster: %v", err)
	}
	t.Cleanup(cl.Stop)
	ctx := t.Context()
	kctesting.RunInBackground(t, "cluster", cl.Start)
	admin, err := kccluster.New(testCfg)
	if err != nil {
		t.Fatalf("admin cluster: %v", err)
	}
	kctesting.RunInBackground(t, "admin", admin.Start)
	t.Cleanup(admin.Stop)
	ns := kctesting.UniqueName("outage")
	adminCreate(t, admin, &corev1.Namespace{Name: ns})
	// Three keys: the server's DATA column says 3, which the informer's
	// rows cannot.
	adminCreate(t, admin, &corev1.ConfigMap{Namespace: ns, Name: "settings", Data: map[string]string{"a": "1", "b": "2", "c": "3"}})

	deps := models.Deps{
		Cl: cl, Ctx: ctx, CtxName: "envtest",
		KubeConfig: clientcmdapi.Config{CurrentContext: "envtest", Contexts: map[string]*clientcmdapi.Context{"envtest": {Namespace: ns}}},
		AppConfig:  appconfig.Default(),
	}
	folder := models.NewNamespacedObjectsFolder(deps, configMapsGVR, ns, []string{"namespaces", ns, "configmaps"}, nil)
	t.Cleanup(folder.Close)
	p := NewPanel("")
	p.UseFolder(ctx, true)
	p.SetFolder(ctx, folder, true)
	// frame draws the panel as the app does after a load: the folder's
	// FolderDirtyMsg refreshes the panel, then the screen is drawn.
	frame := func() string {
		folder.Len(ctx)
		p.RefreshFolder(ctx)
		return ansi.Strip(p.Render(ctx, 100, 12, true))
	}
	settingsRow := func(view string) string {
		for line := range strings.SplitSeq(view, "\n") {
			if strings.Contains(line, "settings") {
				return line
			}
		}
		return ""
	}
	// cells are the Name and Data cells of a row: the server's columns.
	// Age is counted by kc from the object's creation, so it moves.
	cells := func(row string) []string {
		c := strings.Fields(strings.ReplaceAll(row, "│", " "))
		return c[:min(len(c), 2)]
	}
	var view string
	kctesting.Eventually(t, 20*time.Second, 50*time.Millisecond, func() bool {
		view = frame()
		c := cells(settingsRow(view))
		return len(c) >= 2 && c[1] == "3"
	}, "the config map list never showed settings with DATA 3")
	before := cells(settingsRow(view))
	if strings.Contains(view, "unreachable") {
		t.Fatalf("the frame is marked before the outage:\n%s", view)
	}

	// The outage: the server answers every request with 503. Before the
	// fix the next load fell back to the informer: the list never went
	// stale and the Data cell went blank, which the failure shows.
	proxy.Refuse(func(*http.Request) bool { return true })
	var since time.Time
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		view = frame()
		if since, _ = folder.Stale(); !since.IsZero() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the list never marked its rows stale after the server stopped answering; the row reads %q, before %q:\n%s", cells(settingsRow(view)), before, view)
		}
	}
	view = frame()
	want := "unreachable since " + since.Local().Format(time.TimeOnly) + ", retrying"
	if top, _, _ := strings.Cut(view, "\n"); !strings.Contains(top, want) {
		t.Errorf("the top border does not say %q:\n%s", want, view)
	}
	if got := cells(settingsRow(view)); strings.Join(got, " ") != strings.Join(before, " ") {
		t.Errorf("the row reads %q during the outage, want the cells of the last load %q:\n%s", got, before, view)
	}

	// The server answers again: the mark goes with the next load.
	proxy.Resume()
	kctesting.Eventually(t, 20*time.Second, 50*time.Millisecond, func() bool {
		folder.Len(ctx)
		since, _ = folder.Stale()
		return since.IsZero()
	}, "the list still says the server is unreachable after it answers again")
	view = frame()
	if strings.Contains(view, "unreachable") {
		t.Errorf("the frame is still marked after the server answers:\n%s", view)
	}
	if c := cells(settingsRow(view)); len(c) < 2 || c[1] != "3" {
		t.Errorf("the row reads %q after the outage, want DATA 3:\n%s", c, view)
	}
}
