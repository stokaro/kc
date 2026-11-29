package models

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	kccluster "github.com/stokaro/kc/internal/cluster"
	kctesting "github.com/stokaro/kc/internal/testing"
	"github.com/stokaro/kc/internal/testing/kcenvtest"
)

// listRequest matches every request but discovery: the lists and watches of
// the informers.
func listRequest(r *http.Request) bool { return !kctesting.IsDiscovery(r.URL.Path) }

// When the API server stopped answering before the overview's caches
// synced, Info said "the cache did not sync (no list or watch permission?)"
// for every kind. It now says that the server has not answered since the
// cache started, and names a permission problem only for a refused list.
func TestInfoSaysWhyACacheHasNotSynced(t *testing.T) {
	kcenvtest.Require(t, testCfg)
	t.Parallel()
	nodes := overviewKinds[0]
	pods := overviewKinds[1]
	if nodes.gvr != ovNodesGVR || pods.gvr != ovPodsGVR {
		t.Fatalf("overviewKinds starts with %s and %s, want nodes and pods", nodes.gvr, pods.gvr)
	}
	user := kctesting.UniqueName("no-rbac")
	tests := []struct {
		name   string
		cfg    func(proxy *kctesting.StallProxy) *rest.Config
		outage func(proxy *kctesting.StallProxy) // after discovery, before the informers start
		want   func(since time.Time) string
	}{
		{
			name:   "lists refused with 503",
			cfg:    (*kctesting.StallProxy).Config,
			outage: func(p *kctesting.StallProxy) { p.Refuse(listRequest) },
			want: func(since time.Time) string {
				return "the API server has not answered since " + since.Local().Format(time.TimeOnly)
			},
		},
		{
			name:   "lists held",
			cfg:    (*kctesting.StallProxy).Config,
			outage: func(p *kctesting.StallProxy) { p.Stall(listRequest) },
			want: func(since time.Time) string {
				return "the API server has not answered since " + since.Local().Format(time.TimeOnly)
			},
		},
		{
			name: "lists refused by RBAC",
			cfg: func(*kctesting.StallProxy) *rest.Config {
				c := rest.CopyConfig(testCfg)
				c.Impersonate.UserName = user
				return c
			},
			outage: func(*kctesting.StallProxy) {},
			want: func(time.Time) string {
				return "not allowed to list nodes cluster-wide (user " + user + ")"
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			proxy := kctesting.NewStallProxy(t, testCfg)
			cl, err := kccluster.New(tc.cfg(proxy))
			if err != nil {
				t.Fatalf("cluster: %v", err)
			}
			t.Cleanup(cl.Stop)
			kctesting.RunInBackground(t, "cluster", cl.Start)
			if _, err := cl.GetResourceInfos(); err != nil {
				t.Fatalf("discovery: %v", err)
			}
			tc.outage(proxy)

			c := newClusterOverviewConn(cl, noRelease, []overviewKind{nodes, pods})
			c.syncGrace = 500 * time.Millisecond
			stop := c.Watch(ctx, func() {})
			t.Cleanup(stop)
			c.mu.Lock()
			since := c.since[nodes.gvr]
			c.mu.Unlock()
			if since.IsZero() {
				reason, _ := c.Unavailable(nodes.gvr)
				t.Fatalf("the nodes informer did not start: %q", reason)
			}

			// After the grace; a refused list reaches the informer's
			// handler within a moment.
			want := tc.want(since)
			var reason string
			for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				reason, _ = c.Unavailable(nodes.gvr)
				if reason == want || time.Now().After(deadline) {
					break
				}
			}
			if reason != want {
				t.Fatalf("nodes: Info says %q, want %q", reason, want)
			}
			if strings.Contains(reason, "permission?") {
				t.Errorf("Info guesses permissions: %q", reason)
			}

			// After the outage the caches sync and Info reads them.
			if tc.name == "lists refused by RBAC" {
				return
			}
			proxy.Resume()
			kctesting.Eventually(t, 30*time.Second, 50*time.Millisecond, func() bool {
				r, pending := c.Unavailable(pods.gvr)
				return r == "" && !pending
			}, "the pods cache did not sync after the outage ended")
		})
	}
}
