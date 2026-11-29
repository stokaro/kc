package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	kccluster "github.com/stokaro/kc/internal/cluster"
	"github.com/stokaro/kc/internal/models"
	kctesting "github.com/stokaro/kc/internal/testing"
	"github.com/stokaro/kc/pkg/appconfig"
)

// closingFolder is an object list: a folder that stops its loads and
// watch when closed.
type closingFolder interface {
	models.Folder
	Close()
}

// Entering a list, drawing its panel and drawing the command line read what
// the folder holds, never the RESTMapper. The mapper of a cluster waits for
// the cluster's first discovery read, and a cluster built while the API
// server holds discovery requests has none yet: the namespace cache kc
// builds for a type entered during an outage is one. Before, the command
// line asked the mapper whether the type is namespaced, and the first read
// of a list started its watch, which asks the mapper, on the UI goroutine;
// both waited for the server.
func TestPanelAndCommandLineDrawWhileTheMapperBlocks(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !kctesting.IsDiscovery(r.URL.Path) {
			// Access reviews and lists fail at once; only discovery
			// stalls, so only the mapper waits.
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(release)
		srv.CloseClientConnections()
		srv.Close()
	})
	cl, err := kccluster.New(&rest.Config{Host: srv.URL, Insecure: true})
	if err != nil {
		t.Fatalf("cluster: %v", err)
	}
	t.Cleanup(cl.Stop)

	// The precondition: the mapper waits for the first discovery read.
	answered := make(chan struct{})
	go func() {
		_, _ = cl.RESTMapper().KindFor(configMapsGVR)
		close(answered)
	}()
	select {
	case <-answered:
		t.Fatal("the RESTMapper answered while discovery is held; the test needs one that blocks")
	case <-time.After(300 * time.Millisecond):
	}

	ctx := t.Context()
	deps := models.Deps{
		Cl: cl, Ctx: ctx, CtxName: "stalled",
		KubeConfig: clientcmdapi.Config{CurrentContext: "stalled", Contexts: map[string]*clientcmdapi.Context{"stalled": {Namespace: "shop"}}},
		AppConfig:  appconfig.Default(),
	}
	nodesGVR := schema.GroupVersionResource{Version: "v1", Resource: "nodes"}
	tests := []struct {
		name   string
		folder func() closingFolder
		want   string
		absent string
	}{
		{
			name: "namespaced type in a namespace",
			folder: func() closingFolder {
				return models.NewNamespacedObjectsFolder(deps, configMapsGVR, "shop", []string{"namespaces", "shop", "configmaps"}, nil)
			},
			want: "get configmaps -n shop",
		},
		{
			name: "namespaced type in all namespaces",
			folder: func() closingFolder {
				return models.NewNamespacedObjectsFolder(deps, configMapsGVR, models.AllNamespaces, []string{"configmaps"}, nil)
			},
			want: "get configmaps -A",
		},
		{
			name: "cluster-scoped type",
			folder: func() closingFolder {
				return models.NewClusterObjectsFolder(deps, nodesGVR, []string{"nodes"}, nil)
			},
			want:   "get nodes",
			absent: "-A",
		},
	}
	type drawn struct {
		folder      closingFolder
		panel, line string
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The goroutine does what the UI goroutine does on Enter and
			// in View, and does not touch t: it may outlive the test.
			done := make(chan drawn, 1)
			start := time.Now()
			go func() {
				folder := tt.folder()
				dctx, cancel := context.WithTimeout(ctx, panelContextTimeout)
				defer cancel()
				p := NewPanel("")
				p.UseFolder(dctx, true)
				p.SetFolder(dctx, folder, true)
				view := ansi.Strip(p.Render(dctx, 100, 20, true))
				a := withScreen(t, &App{ctx: ctx, leftPanel: p}, 120, 24)
				done <- drawn{folder: folder, panel: view, line: a.renderCommandLine()}
			}()
			var d drawn
			select {
			case d = <-done:
				t.Cleanup(d.folder.Close)
				t.Logf("entered and drew the list in %v with the mapper blocked", time.Since(start))
			case <-time.After(2 * time.Second):
				t.Fatal("entering or drawing the list waited for the RESTMapper")
			}
			if !strings.Contains(d.line, tt.want) || (tt.absent != "" && strings.Contains(d.line, tt.absent)) {
				t.Errorf("command line = %q, want %q without %q", d.line, tt.want, tt.absent)
			}
			if !strings.Contains(d.panel, "Reading") {
				t.Errorf("the panel does not say that it reads the list:\n%s", d.panel)
			}
		})
	}
}
