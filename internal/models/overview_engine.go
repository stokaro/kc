package models

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"
	crcache "sigs.k8s.io/controller-runtime/pkg/cache"
	crclient "sigs.k8s.io/controller-runtime/pkg/client"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	kccluster "github.com/stokaro/kc/internal/cluster"
	"github.com/stokaro/kc/internal/kubeerr"
	"github.com/stokaro/kc/pkg/appconfig"
)

const (
	// overviewInterval is the shortest time between two recomputes.
	overviewInterval = time.Second
	// overviewRefreshEvery recomputes without events, so windows (events in
	// the last hour) and ages move on.
	overviewRefreshEvery = 30 * time.Second
	// overviewSyncGrace is how long a kind may stay unsynced before its rows
	// say so for good and stop forcing recomputes.
	overviewSyncGrace = 30 * time.Second
	// overviewRetryAfter spaces attempts to acquire the cluster after a failure.
	overviewRetryAfter = 5 * time.Second
	// overviewComputeTimeout bounds one recompute.
	overviewComputeTimeout = 10 * time.Second
	// overviewSelectorKey names the overview's own pool entry: a cluster-wide
	// cache that the pool's TTL stops once the overview is left.
	overviewSelectorKey = "kc-overview"
)

// overviewConn is the overview's handle on a running cache.
type overviewConn interface {
	// Reader lists objects of gvr from the cache that serves it; nil when
	// no cache does (Unavailable then says why).
	Reader(gvr schema.GroupVersionResource) crclient.Reader
	// Watch calls onEvent on every change of an overview kind and returns a
	// function that removes the handlers.
	Watch(ctx context.Context, onEvent func()) (stop func())
	// Unavailable returns why gvr cannot be read now, or "". pending is true
	// while the reason may still go away by itself (the cache is syncing).
	Unavailable(gvr schema.GroupVersionResource) (reason string, pending bool)
	// OnlyNamespace returns the namespace gvr is read in when it cannot be
	// read in all namespaces, or "" when its cache covers them all.
	OnlyNamespace(gvr schema.GroupVersionResource) string
	// KeepAlive renews the cache's pool entry.
	KeepAlive(ctx context.Context)
	// Rediscover reads API discovery again now instead of at the next
	// periodic refresh, and retries or drops the kinds whose served state
	// changed (C-r).
	Rediscover()
}

// overviewEngine recomputes the overview in the background, at most once per
// interval and only after informer events, and serves the latest report.
// It runs while some folder read it within idleAfter, then stops and drops
// its informer handlers; the pool stops the cache one TTL later.
type overviewEngine struct {
	deps      Deps
	namespace string
	cfg       appconfig.OverviewConfig
	connect   func(ctx context.Context) (overviewConn, error)
	// measure reads the measured usage; it runs on every tick, which also
	// keeps the metrics pollers alive while the engine runs.
	measure   func() *overviewMeasured
	interval  time.Duration
	refresh   time.Duration
	idleAfter time.Duration
	keepEvery time.Duration
	now       func() time.Time
	// life follows the targets across recomputes (overview_lifecycle.go).
	// Only recompute uses it, one at a time.
	life *overviewLifecycle
	// computeBehindDialogs keeps recomputes going while a dialog is open
	// (deps.Activity paused). The Info panel sets it: it stays in view
	// beside a dialog, and a drain or a delete made there must show in it
	// at once. A recompute reads the cache only.
	computeBehindDialogs bool
	// owners follows controller chains through kinds outside
	// overviewKinds (ADR 0364); nil without a cluster.
	owners *ownerWatch

	dirty atomic.Bool
	// rediscover asks the running engine to have its connection read API
	// discovery again before the next recompute (C-r).
	rediscover atomic.Bool

	mu          sync.Mutex
	running     bool
	closed      bool
	stop        chan struct{}
	lastRead    time.Time
	lastFailure time.Time
	report      *overviewReport
	err         error
	computes    int // recomputes so far; tests read it
	listeners   map[int]func()
	nextID      int

	// Kubelet stats: read every statsEvery for the nodes of the last
	// recompute, in the background.
	statsFetch func() (statsFetcher, error)
	statsEvery time.Duration
	statsBusy  bool
	// statsDenied stops the stats rounds after one where every node said
	// forbidden: the identity may not use nodes/proxy, and asking each
	// node again every minute only adds 403s.
	statsDenied bool
	statsLast   time.Time
	statsRes    *statsResult
	lastNodes   []string
	lastMeasure *overviewMeasured
}

// newOverviewEngine returns an engine for deps' cluster in namespace.
func newOverviewEngine(deps Deps, namespace string) *overviewEngine {
	cfg := appconfig.DefaultOverview()
	if deps.AppConfig != nil {
		cfg = deps.AppConfig.Overview.Normalized()
	}
	ttl := watchDuration(deps)
	e := &overviewEngine{
		deps:      deps,
		namespace: namespace,
		cfg:       cfg,
		interval:  overviewInterval,
		refresh:   overviewRefreshEvery,
		idleAfter: ttl,
		keepEvery: ttl / 3,
		now:       time.Now,
		life:      newOverviewLifecycle(),
		listeners: make(map[int]func()),
		owners:    newOwnerWatch(deps, namespace),
	}
	e.connect = func(ctx context.Context) (overviewConn, error) { return acquireOverviewConn(ctx, deps, namespace) }
	e.measure = func() *overviewMeasured {
		return measuredUsage(deps, namespace, e, func() { e.dirty.Store(true) })
	}
	e.statsEvery = overviewStatsEvery
	var once sync.Once
	var fetch statsFetcher
	var fetchErr error
	e.statsFetch = func() (statsFetcher, error) {
		once.Do(func() {
			if deps.Cl == nil {
				return
			}
			fetch, fetchErr = newKubeletStatsFetcher(deps.Cl.GetConfig())
		})
		return fetch, fetchErr
	}
	return e
}

// snapshot returns the latest report (nil before the first recompute) and
// the error that keeps the engine from running. It counts as a read: the
// engine starts when it is not running.
func (e *overviewEngine) snapshot() (*overviewReport, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.now()
	e.lastRead = now
	if !e.running && !e.closed && (e.lastFailure.IsZero() || now.Sub(e.lastFailure) >= overviewRetryAfter) {
		e.running = true
		e.stop = make(chan struct{})
		e.dirty.Store(true)
		go e.run(e.stop)
	}
	return e.report, e.err
}

// reread asks for a recompute on the next tick, at most overviewInterval
// away, instead of after the next event or overviewRefreshEvery. The
// recompute reads the shared cache. It also has API discovery read again,
// so a kind installed or removed since (an add-on such as cert-manager)
// shows without waiting for the periodic discovery refresh.
func (e *overviewEngine) reread() {
	e.rediscover.Store(true)
	e.dirty.Store(true)
}

// want asks the engine to read the objects of gvr, the kind of a focused
// workload, when it is a custom kind with a scale subresource (ADR 0364).
func (e *overviewEngine) want(gvr schema.GroupVersionResource) {
	if e.owners.want(gvr) {
		e.dirty.Store(true)
	}
}

// subscribe calls fn after every recompute until the returned cancel.
func (e *overviewEngine) subscribe(fn func()) func() {
	e.mu.Lock()
	defer e.mu.Unlock()
	id := e.nextID
	e.nextID++
	e.listeners[id] = fn
	return func() {
		e.mu.Lock()
		delete(e.listeners, id)
		e.mu.Unlock()
	}
}

// close stops the engine for good.
func (e *overviewEngine) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	if e.running {
		close(e.stop)
	}
}

func (e *overviewEngine) isRunning() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

func (e *overviewEngine) computeCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.computes
}

func (e *overviewEngine) notify() {
	e.mu.Lock()
	fns := make([]func(), 0, len(e.listeners))
	for _, fn := range e.listeners {
		fns = append(fns, fn)
	}
	e.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (e *overviewEngine) run(stop <-chan struct{}) {
	ctx := e.deps.Ctx
	log := ctrllog.FromContext(ctx).WithName("overview").WithValues("context", e.deps.CtxName, "namespace", e.namespace)
	conn, err := e.connect(ctx)
	if err != nil {
		log.Error(err, "overview cluster unavailable")
		e.mu.Lock()
		e.running = false
		e.err = err
		e.lastFailure = e.now()
		e.mu.Unlock()
		e.notify()
		return
	}
	log.Info("overview started")
	stopWatch := conn.Watch(ctx, func() { e.dirty.Store(true) })
	stopOwners := func() {}
	if e.owners != nil {
		stopOwners = e.owners.start(conn, func() { e.dirty.Store(true) })
	}
	defer func() {
		stopOwners()
		stopWatch()
		log.Info("overview stopped")
	}()

	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()
	lastKeep := e.now()
	var lastCompute time.Time
	for {
		if e.rediscover.Swap(false) {
			conn.Rediscover()
		}
		e.refreshMeasured(ctx)
		if e.now().Sub(lastCompute) >= e.refresh {
			e.dirty.Store(true)
		}
		if (e.computeBehindDialogs || !e.deps.Activity.Paused()) && e.dirty.Swap(false) {
			pending := e.recompute(ctx, conn)
			lastCompute = e.now()
			if pending {
				e.dirty.Store(true)
			}
			e.notify()
		}
		select {
		case <-ctx.Done():
			e.markStopped()
			return
		case <-stop:
			e.markStopped()
			return
		case <-ticker.C:
		}
		e.mu.Lock()
		idle := e.now().Sub(e.lastRead) > e.idleAfter
		if idle || e.closed {
			e.running = false
			e.mu.Unlock()
			return
		}
		e.mu.Unlock()
		if e.keepEvery > 0 && e.now().Sub(lastKeep) >= e.keepEvery {
			conn.KeepAlive(ctx)
			lastKeep = e.now()
		}
	}
}

func (e *overviewEngine) markStopped() {
	e.mu.Lock()
	e.running = false
	e.mu.Unlock()
}

// recompute reads the cache and stores a new report. It reports whether a
// kind is still syncing, so the next tick computes again.
func (e *overviewEngine) recompute(ctx context.Context, conn overviewConn) bool {
	ctx, cancel := context.WithTimeout(ctx, overviewComputeTimeout)
	defer cancel()
	pending := false
	in := loadOverviewInputFrom(ctx, conn.Reader, e.namespace, func(gvr schema.GroupVersionResource) string {
		reason, p := conn.Unavailable(gvr)
		pending = pending || p
		return reason
	})
	for _, k := range overviewKinds {
		if ns := conn.OnlyNamespace(k.gvr); ns != "" && k.namespaced {
			in.onlyIn[k.gvr] = ns
		}
	}
	if e.owners != nil && e.owners.read(ctx, in) {
		pending = true
	}
	e.mu.Lock()
	m := e.measuredLocked()
	e.mu.Unlock()
	now := e.now()
	report := computeOverviewWith(in, e.cfg, now, m, e.life)
	if e.owners != nil {
		// The kinds the walks met but could not follow yet are resolved
		// and watched for the next recompute.
		if e.owners.learn(ctx, report.learnt.met) {
			pending = true
		}
		learnedWorkloads.recordChains(e.deps.ClusterKey, report.learnt.chains)
	}
	if e.life != nil {
		e.life.apply(report, now)
	}
	e.mu.Lock()
	e.lastNodes = nodeNames(in.nodes)
	e.report = report
	e.err = nil
	e.computes++
	e.mu.Unlock()
	return pending
}

// refreshMeasured reads the measured usage and starts a stats round when one
// is due. A new value marks the engine dirty through the pollers' notify.
func (e *overviewEngine) refreshMeasured(ctx context.Context) {
	var m *overviewMeasured
	if e.measure != nil {
		m = e.measure()
	}
	e.mu.Lock()
	e.lastMeasure = m
	due := !e.statsBusy && !e.statsDenied && e.statsFetch != nil && len(e.lastNodes) > 0 &&
		(e.statsLast.IsZero() || e.now().Sub(e.statsLast) >= e.statsEvery)
	// A dialog holds back later rounds only: without a first one the disk
	// says "loading" for as long as the dialog stays open.
	if due && e.deps.Activity.Paused() && e.statsRes != nil {
		due = false
	}
	var nodes []string
	if due {
		e.statsBusy = true
		e.statsLast = e.now()
		nodes = append(nodes, e.lastNodes...)
	}
	e.mu.Unlock()
	if due {
		go e.pollStats(ctx, nodes)
	}
}

// pollStats reads the kubelet stats of nodes and marks the engine dirty.
func (e *overviewEngine) pollStats(ctx context.Context, nodes []string) {
	fetch, err := e.statsFetch()
	var res statsResult
	if err != nil {
		res = statsResult{reason: "kubelet stats: " + err.Error()}
	} else {
		res = pollNodeStats(ctx, fetch, nodes, e.cfg.StatsMaxNodes)
	}
	e.mu.Lock()
	e.statsRes = &res
	e.statsDenied = res.denied
	e.statsBusy = false
	e.mu.Unlock()
	e.dirty.Store(true)
}

// measuredLocked joins the latest usage and stats into what one recompute
// uses. e.mu must be held.
func (e *overviewEngine) measuredLocked() *overviewMeasured {
	m := &overviewMeasured{nodesReason: "not measured", podsReason: "not measured", clusterPodsReason: "not measured"}
	if e.lastMeasure != nil {
		cp := *e.lastMeasure
		m = &cp
	}
	switch {
	case e.statsRes != nil:
		m.stats, m.statsErrors, m.statsReason = e.statsRes.stats, e.statsRes.errors, e.statsRes.reason
	case e.statsFetch == nil:
		m.statsReason = "not measured"
	default:
		m.statsReason = "loading"
	}
	return m
}

// overviewClusterKey is the pool key of the overview's own cache.
func overviewClusterKey(k kccluster.Key) kccluster.Key {
	k.Namespace = ""
	k.SelectorKey = overviewSelectorKey
	return k
}

// acquireOverviewConn leases the overview's caches from the pool: the
// cluster-wide one for the kinds the user may list and watch in all
// namespaces, one limited to namespace for the others (ADR 0182). Without
// a factory (tests, examples) it reads every kind from deps.Cl. The leases
// are given up when the engine stops watching (the stop function Watch
// returns); the pool then stops the caches one TTL later.
func acquireOverviewConn(ctx context.Context, deps Deps, namespace string) (overviewConn, error) {
	if deps.NamespaceFactory == nil {
		if deps.Cl == nil {
			return nil, errNoCluster
		}
		return newClusterOverviewConn(deps.Cl, noRelease, overviewKinds), nil
	}
	return acquireScopedOverviewConn(ctx, deps, namespace)
}

func newClusterOverviewConn(cl *kccluster.Cluster, release func(), kinds []overviewKind) *clusterOverviewConn {
	return &clusterOverviewConn{
		cl: cl, release: release, kinds: kinds,
		informers: make(map[schema.GroupVersionResource]crcache.Informer),
		failed:    make(map[schema.GroupVersionResource]string),
		since:     make(map[schema.GroupVersionResource]time.Time),
		regs:      make(map[schema.GroupVersionResource]func()),
		syncGrace: overviewSyncGrace,
	}
}

// clusterOverviewConn reads some overview kinds from a kc cluster's cache.
// After every discovery refresh of the cluster it starts the informers of
// the kinds that are served now and drops those that are not served any
// more (overview_served.go).
type clusterOverviewConn struct {
	cl      *kccluster.Cluster
	release func() // gives up the pool lease; called once by Watch's stop

	mu        sync.Mutex
	kinds     []overviewKind
	informers map[schema.GroupVersionResource]crcache.Informer
	failed    map[schema.GroupVersionResource]string
	// since is when each informer was got; its sync grace counts from there.
	since map[schema.GroupVersionResource]time.Time
	// regs remove the overview's handler from each informer.
	regs map[schema.GroupVersionResource]func()
	// onEvent is Watch's callback, nil outside Watch.
	onEvent func()
	// syncGrace is how long an informer may take to sync before
	// Unavailable says why it has not: overviewSyncGrace, shorter in
	// tests.
	syncGrace time.Duration
}

func (c *clusterOverviewConn) Reader(schema.GroupVersionResource) crclient.Reader {
	return c.cl.GetCache()
}

// OnlyNamespace returns the namespace a namespace-scoped cache is limited to.
func (c *clusterOverviewConn) OnlyNamespace(schema.GroupVersionResource) string {
	return c.cl.Namespace()
}

func (c *clusterOverviewConn) Watch(ctx context.Context, onEvent func()) func() {
	log := ctrllog.FromContext(ctx).WithName("overview")
	c.mu.Lock()
	c.onEvent = onEvent
	kinds := slices.Clone(c.kinds)
	c.mu.Unlock()
	for _, k := range kinds {
		if reason := c.startKind(ctx, k); reason != "" {
			log.Info("overview kind unavailable", "gvr", k.gvr.String(), "reason", reason)
		}
	}
	stopFollowing := c.followDiscovery(ctx)
	return func() {
		stopFollowing()
		c.stopKinds()
		c.giveUp()
	}
}

// giveUp gives the pool lease up, once.
func (c *clusterOverviewConn) giveUp() {
	c.mu.Lock()
	release := c.release
	c.release = nil
	c.mu.Unlock()
	if release != nil {
		release()
	}
}

func (c *clusterOverviewConn) Unavailable(gvr schema.GroupVersionResource) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if reason, ok := c.failed[gvr]; ok {
		return reason, false
	}
	inf, ok := c.informers[gvr]
	if !ok {
		return "not watched", false
	}
	if inf.HasSynced() {
		return "", false
	}
	if time.Since(c.since[gvr]) < c.syncGrace {
		return "loading", true
	}
	return unsyncedReason(kccluster.InformerError(inf), c.since[gvr]), false
}

// unsyncedReason says why an informer started at since has not synced
// after overviewSyncGrace, from err, the last error it reported. Only a
// refusal is about permissions. Without an error its first list is still
// waiting for an answer; a server that does not answer, or answers 503,
// is named with the time since when nothing could be read.
func unsyncedReason(err error, since time.Time) string {
	switch k := kubeerr.KindOf(err); {
	case err == nil, k == kubeerr.KindUnreachable:
		return "the API server has not answered since " + since.Local().Format(time.TimeOnly)
	default:
		// The credentials, the certificate, the refusal with the user
		// and the verb, or another failure, in kubeerr's words.
		return kubeerr.Cause(err)
	}
}

// KeepAlive does nothing: the lease taken in acquireOverviewConn keeps the
// pool entry alive until Watch's stop gives it up.
func (c *clusterOverviewConn) KeepAlive(context.Context) {}

// Rediscover refreshes the cluster's discovery. Its listeners run, and
// followDiscovery among them retries and drops kinds.
func (c *clusterOverviewConn) Rediscover() { c.cl.RefreshDiscovery() }
