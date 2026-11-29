package models

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"
	crcache "sigs.k8s.io/controller-runtime/pkg/cache"

	kccluster "github.com/stokaro/kc/internal/cluster"
	kctesting "github.com/stokaro/kc/internal/testing"
	"github.com/stokaro/kc/internal/testing/kcenvtest"
	"github.com/stokaro/kc/pkg/appconfig"
)

// isAccessReview matches a SelfSubjectAccessReview request.
func isAccessReview(r *http.Request) bool {
	return strings.HasSuffix(r.URL.Path, "/selfsubjectaccessreviews")
}

// Entering a namespaced type in a namespace decides which cache serves the
// list. The decision needs access reviews, and they ran on the UI
// goroutine: against a server that held them, entering waited up to 10 s.
// Now entering decides from the answers the cluster has, picks the
// namespace cache while it has none, and asks in the background; the list
// shows meanwhile, and the next list of the type uses the answers.
func TestEnteringANamespacedTypeDoesNotWaitForAccessReviews(t *testing.T) {
	kcenvtest.Require(t, testCfg)
	t.Parallel()
	ctx := t.Context()
	admin, err := kccluster.New(testCfg)
	if err != nil {
		t.Fatalf("cluster: %v", err)
	}
	t.Cleanup(admin.Stop)
	ns := kctesting.UniqueName("held-reviews")
	createNamespace(t, admin, ns)
	createConfigMap(t, admin, ns, "settings")

	proxy := kctesting.NewStallProxy(t, testCfg)
	proxy.Stall(isAccessReview)
	cl, err := kccluster.New(proxy.Config())
	if err != nil {
		t.Fatalf("cluster: %v", err)
	}
	t.Cleanup(cl.Stop)
	kctesting.RunInBackground(t, "cluster", cl.Start)
	if _, err := cl.GetResourceInfos(); err != nil {
		t.Fatalf("discovery: %v", err)
	}

	// The namespace caches the folders take, built like the pool's, and
	// stopped when the test ends.
	var (
		mu     sync.Mutex
		scoped []string
		stops  []func()
	)
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, stop := range stops {
			stop()
		}
	})
	deps := Deps{
		Cl: cl, Ctx: ctx, CtxName: "envtest", AppConfig: appconfig.Default(),
		NamespaceFactory: func(_ context.Context, key kccluster.Key, _ map[schema.GroupVersionResource]crcache.ByObject) (*kccluster.Cluster, func(), error) {
			nc, err := kccluster.New(proxy.Config(), kccluster.WithNamespaceScope(key.Namespace))
			if err != nil {
				return nil, nil, err
			}
			runCtx, cancel := context.WithCancel(ctx)
			done := make(chan struct{})
			go func() {
				defer close(done)
				_ = nc.Start(runCtx)
			}()
			stop := sync.OnceFunc(func() {
				cancel()
				nc.Stop()
				<-done
			})
			mu.Lock()
			scoped = append(scoped, key.Namespace)
			stops = append(stops, stop)
			mu.Unlock()
			return nc, func() {}, nil
		},
	}
	namespaceCaches := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(scoped)
	}

	// enter builds a folder as Enter does on the UI goroutine and fails
	// when that takes a second. The goroutine does not touch t.
	enter := func(what string, build func() closingFolder) closingFolder {
		t.Helper()
		built := make(chan closingFolder, 1)
		start := time.Now()
		go func() { built <- build() }()
		select {
		case f := <-built:
			t.Cleanup(f.Close)
			t.Logf("entered %s in %v", what, time.Since(start))
			return f
		case <-time.After(time.Second):
			t.Fatalf("entering %s waited for the held access reviews (%d requests held)", what, proxy.Held())
			return nil
		}
	}

	configMaps := enter("the config map list", func() closingFolder {
		return NewNamespacedObjectsFolder(deps, configMapsGVR, ns, []string{"namespaces", ns, "configmaps"}, nil)
	}).(*NamespacedObjectsFolder)
	enter("the Events of a config map", func() closingFolder {
		return NewObjectEventsFolder(deps, configMapsGVR, ns, "settings", []string{"namespaces", ns, "configmaps", "settings", "events"})
	})
	// Without answers the lists read from a namespace cache, which serves
	// every user who may read the namespace, and the reviews are asked in
	// the background.
	if got := configMaps.Deps.Cl.Namespace(); got != ns {
		t.Errorf("the config map list reads a cache limited to %q, want %q while no review answered", got, ns)
	}
	kctesting.Eventually(t, 10*time.Second, 20*time.Millisecond, func() bool { return proxy.Held() > 0 },
		"no access review was sent after entering the lists")
	waitObjectNames(t, configMaps, "settings")

	// The reviews answer: the next list of a type decides from them, and
	// envtest's admin may list everything, so it reads the shared cache.
	proxy.Resume()
	kctesting.Eventually(t, 10*time.Second, 20*time.Millisecond, func() bool {
		allowed, known := cl.KnownListWatchAllNamespaces(configMapsGVR)
		return known && allowed
	}, "the cluster kept no answer from the reviews asked in the background")
	before := len(namespaceCaches())
	pods := enter("the pod list", func() closingFolder {
		return NewNamespacedObjectsFolder(deps, podGVR, ns, []string{"namespaces", ns, "pods"}, nil)
	}).(*NamespacedObjectsFolder)
	if pods.Deps.Cl != cl {
		t.Errorf("the pod list reads a cache limited to %q; want the shared cache once the reviews allowed it", pods.Deps.Cl.Namespace())
	}
	if got := namespaceCaches(); len(got) != before {
		t.Errorf("entering after the answers took namespace caches %v, want none more than %d", got, before)
	}
}
