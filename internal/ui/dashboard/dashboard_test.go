package dashboard_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	"github.com/stokaro/kc/internal/investigation"
	"github.com/stokaro/kc/internal/models"
	"github.com/stokaro/kc/internal/promhistory"
	"github.com/stokaro/kc/internal/ui/dashboard"
)

var (
	t0        = time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	deployGVR = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	web       = dashboard.Target{Kind: dashboard.KindWorkload, Namespace: "shop", Name: "web", Workload: deployGVR}
)

// fakes are the sources of a test dashboard: a clock, the engine's
// answer, and recorded Prometheus reads.
type fakes struct {
	mu       sync.Mutex
	now      time.Time
	amounts  models.UsageAmounts
	focuses  []models.UsageFocus
	reads    []promhistory.Scope
	ranges   []promhistory.Range
	canceled int
	usage    func(promhistory.Scope, promhistory.Range) (promhistory.Usage, error)
	history  dashboard.HistoryFunc
	win      investigation.Window
}

func (f *fakes) sources(prom bool) dashboard.Sources {
	src := dashboard.Sources{
		Context:   "kind-test",
		Scope:     "shop",
		Now:       func() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.now },
		Loc:       time.UTC,
		Tick:      func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil },
		Window:    func() investigation.Window { f.mu.Lock(); defer f.mu.Unlock(); return f.win },
		SetWindow: func(w investigation.Window) { f.mu.Lock(); defer f.mu.Unlock(); f.win = w },
		Amounts: func(focus models.UsageFocus, _ int) models.UsageAmounts {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.focuses = append(f.focuses, focus)
			return f.amounts
		},
	}
	if f.history != nil {
		src.History = func(w models.InfoWorkload) (promhistory.Target, error) {
			f.mu.Lock()
			h := f.history
			f.mu.Unlock()
			return h(w)
		}
	}
	if prom {
		src.Backend = "monitoring/prometheus"
		src.Usage = func(s promhistory.Scope, r promhistory.Range) (func() (promhistory.Usage, error), func()) {
			f.mu.Lock()
			f.reads, f.ranges = append(f.reads, s), append(f.ranges, r)
			read := f.usage
			f.mu.Unlock()
			return func() (promhistory.Usage, error) {
					if read == nil {
						return steadyUsage(s, r, 1), nil
					}
					return read(s, r)
				}, func() {
					f.mu.Lock()
					f.canceled++
					f.mu.Unlock()
				}
		}
	}
	return src
}

func (f *fakes) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
	if !f.amounts.ReadAt.IsZero() {
		f.amounts.ReadAt = f.now
		f.amounts.At = f.now
	}
}

// steadyUsage is a full-coverage usage of v cores and v GiB at every
// step of r.
func steadyUsage(s promhistory.Scope, r promhistory.Range, v float64) promhistory.Usage {
	u := promhistory.Usage{Scope: s, Asked: r, Range: r, RateWindow: max(5*time.Minute, r.Step), PeakResolution: max(15*time.Second, r.Step/10)}
	for at := r.Start; !at.After(r.End); at = at.Add(r.Step) {
		u.CPU = append(u.CPU, promhistory.Point{At: at, Value: v})
		u.Memory = append(u.Memory, promhistory.Point{At: at, Value: v * (1 << 30)})
		u.MemoryPeak = append(u.MemoryPeak, promhistory.Point{At: at, Value: v * (1 << 30)})
		u.Measured = append(u.Measured, promhistory.Point{At: at, Value: 2})
		u.Expected = append(u.Expected, promhistory.Point{At: at, Value: 2})
	}
	return u
}

func measured() models.UsageAmounts {
	return models.UsageAmounts{
		At: t0, ReadAt: t0, Found: true, UID: "dep-uid", Created: t0.Add(-48 * time.Hour),
		CPU:      models.ResourceAmount{Used: 0.4, UsedKnown: true, Requests: 1, Limits: 2},
		Memory:   models.ResourceAmount{Used: 300 << 20, UsedKnown: true, Requests: 512 << 20, Limits: 1 << 30},
		Measured: 2, Running: 2, Pods: 2,
		Top: []models.UsageConsumer{
			{Namespace: "shop", Name: "web-1", CPU: 0.3, Memory: 200 << 20},
			{Namespace: "shop", Name: "web-2", CPU: 0.1, Memory: 100 << 20},
		},
		Rows: []models.UsageRow{
			podRow("web-1", 0.3, 200<<20, ""),
			podRow("web-2", 0.1, 100<<20, "CrashLoopBackOff"),
		},
	}
}

// podRow is a row of a pod of the Deployment web, using half its
// requests and a quarter of its limits per unit of usage.
func podRow(name string, cpu, mem float64, problem string) models.UsageRow {
	owner := &models.InfoWorkload{GVR: deployGVR, Namespace: "shop", Name: "web"}
	r := models.UsageRow{
		Owner: owner, Namespace: "shop", Name: name, Pods: 1, Ready: 1, Measured: 1, Problem: problem,
		CPU:    models.ResourceAmount{Used: cpu, UsedKnown: true, Requests: 0.5, Limits: 1},
		Memory: models.ResourceAmount{Used: mem, UsedKnown: true, Requests: 256 << 20, Limits: 512 << 20},
	}
	if problem != "" {
		r.Ready, r.Restarts = 0, 7
	}
	return r
}

// run feeds cmd's messages back into m until nothing is left.
func run(t *testing.T, m *dashboard.Model, cmd tea.Cmd) dashboard.Action {
	t.Helper()
	var last dashboard.Action
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case nil:
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			next, act := m.Update(msg)
			if act != (dashboard.Action{}) {
				last = act
			}
			queue = append(queue, next)
		}
	}
	return last
}

func open(t *testing.T, f *fakes, prom bool, target dashboard.Target, w, h int) *dashboard.Model {
	t.Helper()
	m := dashboard.New(f.sources(prom), target)
	cmd, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	run(t, m, cmd)
	run(t, m, m.Start())
	return m
}

func key(t *testing.T, m *dashboard.Model, k string) dashboard.Action {
	t.Helper()
	var msg tea.KeyPressMsg
	switch k {
	case "tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "left":
		msg = tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		msg = tea.KeyPressMsg{Code: tea.KeyRight}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "space":
		msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	default:
		msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
	}
	cmd, act := m.Update(msg)
	if a := run(t, m, cmd); a != (dashboard.Action{}) {
		return a
	}
	return act
}

// screen renders m and checks its size.
func screen(t *testing.T, m *dashboard.Model, w, h int) []string {
	t.Helper()
	lines := strings.Split(m.View(), "\n")
	if len(lines) != h {
		t.Fatalf("%d lines, want %d", len(lines), h)
	}
	for i, l := range lines {
		if lw := lipgloss.Width(l); lw != w {
			t.Fatalf("line %d is %d cells wide, want %d: %q", i, lw, w, ansi.Strip(l))
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}
	return out
}

func contains(lines []string, s string) bool {
	return strings.Contains(strings.Join(lines, "\n"), s)
}

func requireText(t *testing.T, lines []string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !contains(lines, s) {
			t.Errorf("screen lacks %q:\n%s", s, strings.Join(lines, "\n"))
		}
	}
}

func ticks(t *testing.T, f *fakes, m *dashboard.Model, n int, every time.Duration) {
	t.Helper()
	for range n {
		f.advance(every)
		cmd, _ := m.Update(dashboard.TickMsgForTest(m))
		run(t, m, cmd)
	}
}

// TestMetricsAPIOnly: without Prometheus the charts plot the session
// samples and say where they come from; a context without a backend is
// named, never drawn as zero. The legend says in words what each line is.
func TestMetricsAPIOnly(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, false, web, 150, 42)
	ticks(t, f, m, 4, 15*time.Second)
	lines := screen(t, m, 150, 42)
	requireText(t, lines, "kind-test › namespace shop › Deployment web", "LIVE · last 15 minutes",
		"Metrics API, 5 samples · 2 of 2 pods measured · no Prometheus (C-x m)",
		"Now:  █ usage 0.4  ┄ request 1 (40% used)  ┄ limit 2",
		"Pods of Deployment web", "web-1", ".. up to namespace shop")
	if f.focuses[0].Workload == nil || f.focuses[0].Workload.Name != "web" || f.focuses[0].Workload.GVR != deployGVR {
		t.Errorf("focus = %+v, want the Deployment with its GVR", f.focuses[0])
	}
}

// TestSessionChartFitsItsData: while the session is shorter than the
// range, a live chart starts at its first sample and its title says so.
func TestSessionChartFitsItsData(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, false, web, 120, 30)
	ticks(t, f, m, 8, 15*time.Second)
	lines := screen(t, m, 120, 30)
	requireText(t, lines, "CPU, cores · 2m of 15m collected so far", "└10:00:00")
	if contains(lines, "no data") {
		t.Errorf("a fitted chart shows no data:\n%s", strings.Join(lines, "\n"))
	}
}

// TestTargetListShowsUsageAgainstRequestsAndHealth: each row has its
// usage, the share of its request, and what is not well.
func TestTargetListShowsUsageAgainstRequestsAndHealth(t *testing.T) {
	t.Parallel()
	a := measured()
	a.Rows[0].Memory.Used = 480 << 20 // near the 512Mi limit
	f := &fakes{now: t0, amounts: a}
	m := open(t, f, false, web, 150, 42)
	lines := screen(t, m, 150, 42)
	requireText(t, lines, "Name", "Ready", "CPU", "of req", "Memory", "Restarts",
		"web-1", "60%", "480Mi", "188%", "web-2", "⚠ CrashLoopBackOff · 7 restarts", "2 pods · 1 ready")
}

// TestNoMeasurementIsNotZero: a pod set without PodMetrics says so and
// draws no line at all.
func TestNoMeasurementIsNotZero(t *testing.T) {
	t.Parallel()
	a := measured()
	a.CPU.Used, a.CPU.UsedKnown, a.Memory.Used, a.Memory.UsedKnown, a.Top, a.Rows = 0, false, 0, false, nil, nil
	a.Note = "metrics unavailable: metrics.k8s.io is not served"
	f := &fakes{now: t0, amounts: a}
	m := open(t, f, false, web, 120, 30)
	ticks(t, f, m, 3, 15*time.Second)
	lines := screen(t, m, 120, 30)
	requireText(t, lines, "usage metrics unavailable: metrics.k8s.io is not served", "no samples yet", "no data")
	for _, l := range lines[1:20] {
		if strings.ContainsAny(l, "⡀⣀⣿▁█") && !strings.Contains(l, "usage") {
			t.Fatalf("a line is drawn without measurements: %q", l)
		}
	}
}

func TestLayoutsAtEverySize(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 30}, {150, 42}, {240, 60}, {100, 17}, {60, 30}, {40, 10}} {
		f := &fakes{now: t0, amounts: measured()}
		m := open(t, f, true, web, size[0], size[1])
		lines := screen(t, m, size[0], size[1])
		requireText(t, lines[:1], "Dashboard", "LIVE")
		titles := []string{"CPU, cores", "Memory", "Events", "Pods of Deployment web"}
		shown := 0
		for _, title := range titles {
			if contains(lines, title) {
				shown++
			}
		}
		paged := shown < len(titles)
		wantPaged := size[1] < 24 || size[0] < 60
		if paged != wantPaged {
			t.Errorf("%v: paged %v, want %v:\n%s", size, paged, wantPaged, strings.Join(lines, "\n"))
		}
		if size[0] >= 120 && !strings.Contains(lines[1], "Pods of") {
			t.Errorf("%v: the target list is not on the left: %q", size, lines[1])
		}
		// Every widget is reachable with Tab, and its title shows focused.
		seen := make(map[string]bool)
		for range 4 {
			for _, title := range titles {
				if contains(screen(t, m, size[0], size[1]), title) {
					seen[title] = true
				}
			}
			key(t, m, "tab")
		}
		if len(seen) != 4 {
			t.Errorf("%v: Tab reached %v", size, seen)
		}
	}
}

func TestPrometheusSourceCoverageAndIdentity(t *testing.T) {
	t.Parallel()
	a := measured()
	a.Created = t0.Add(-20 * time.Minute)
	f := &fakes{now: t0, amounts: a}
	f.usage = func(s promhistory.Scope, r promhistory.Range) (promhistory.Usage, error) {
		u := steadyUsage(s, r, 1)
		u.Clipped, u.Range.Start = true, s.Since.Truncate(r.Step).Add(r.Step)
		u.Measured[len(u.Measured)-1].Value = 1
		return u, nil
	}
	m := open(t, f, true, web, 150, 42)
	if len(f.reads) != 1 {
		t.Fatalf("%d reads, want 1", len(f.reads))
	}
	s := f.reads[0]
	if s.Kind != promhistory.ScopeWorkload || s.Workload.Kind != "Deployment" || s.UID != "dep-uid" || !s.Since.Equal(a.Created) {
		t.Errorf("scope = %+v, want the Deployment with its UID and creation", s)
	}
	if r := f.ranges[0]; r.End.After(t0) || t0.Sub(r.Start) < time.Hour || r.Steps() > 2*150 {
		t.Errorf("range %v..%v step %v: want the last hour at the chart's resolution", r.Start, r.End, r.Step)
	}
	lines := screen(t, m, 150, 42)
	requireText(t, lines, "LIVE · last 1 hour", "5m avg", "partial 1/", "created 09:4")
}

func TestPrometheusFailureFallsBackToTheSession(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	f.usage = func(promhistory.Scope, promhistory.Range) (promhistory.Usage, error) {
		return promhistory.Usage{}, errors.New("prometheus monitoring/prometheus: 403 (needs get on services/proxy)\ndetails")
	}
	m := open(t, f, true, web, 240, 42)
	ticks(t, f, m, 2, 10*time.Second)
	lines := screen(t, m, 240, 42)
	requireText(t, lines, "3 samples", "Metrics API: Prometheus failed: 403", "LIVE · last 15 minutes")
	// A failed read is retried after a pause, not every tick.
	if len(f.reads) != 1 {
		t.Errorf("%d reads within 30s of a failure, want 1", len(f.reads))
	}
	ticks(t, f, m, 1, 30*time.Second)
	if len(f.reads) != 2 {
		t.Errorf("%d reads after 60s, want a retry", len(f.reads))
	}
}

// TestCustomWorkloadHistory: a custom workload is named as kubectl names
// it; while kc does not know how its pods are owned the charts plot the
// session and say why, then Prometheus reads it through the owner series.
func TestCustomWorkloadHistory(t *testing.T) {
	t.Parallel()
	rollouts := schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}
	target := dashboard.Target{Kind: dashboard.KindWorkload, Namespace: "shop", Name: "web", Workload: rollouts}
	f := &fakes{now: t0, amounts: measured()}
	f.history = func(models.InfoWorkload) (promhistory.Target, error) {
		return promhistory.Target{}, errors.New("no pod of rollouts.argoproj.io seen yet")
	}
	m := open(t, f, true, target, 240, 42)
	ticks(t, f, m, 2, 10*time.Second)
	lines := screen(t, m, 240, 42)
	requireText(t, lines, "namespace shop › rollouts.argoproj.io web", "Metrics API: no Prometheus history: no pod of rollouts.argoproj.io seen yet")
	if len(f.reads) != 0 {
		t.Fatalf("%d reads of a kind Prometheus cannot read", len(f.reads))
	}

	f.mu.Lock()
	f.history = func(w models.InfoWorkload) (promhistory.Target, error) {
		return promhistory.Target{Kind: "Rollout", Custom: true, Via: "ReplicaSet", Namespace: w.Namespace, Name: w.Name}, nil
	}
	f.mu.Unlock()
	ticks(t, f, m, 1, 10*time.Second)
	if len(f.reads) != 1 {
		t.Fatalf("%d reads once the chain is known, want 1", len(f.reads))
	}
	if s := f.reads[0]; s.Kind != promhistory.ScopeWorkload || s.Workload != (promhistory.Target{Kind: "Rollout", Custom: true, Via: "ReplicaSet", Namespace: "shop", Name: "web"}) || s.UID != "dep-uid" {
		t.Errorf("scope = %+v, want the Rollout through its ReplicaSets", s)
	}
	if lines := screen(t, m, 240, 42); contains(lines, "no Prometheus history") {
		t.Errorf("the source still says there is no history:\n%s", strings.Join(lines, "\n"))
	}
}

func TestLiveRefreshAndPausedReads(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, true, web, 80, 24)
	// Braille reads a step of half a cell, under a minute at this width:
	// a reread waits for minRefresh or a step, the longer.
	key(t, m, "b")
	ticks(t, f, m, 5, time.Second)
	if len(f.reads) != 1 {
		t.Fatalf("%d reads in 5s, want 1", len(f.reads))
	}
	ticks(t, f, m, 1, time.Minute)
	if len(f.reads) != 2 {
		t.Fatalf("%d reads after a minute, want a reread", len(f.reads))
	}
	key(t, m, "space")
	ticks(t, f, m, 3, time.Minute)
	if len(f.reads) != 2 {
		t.Errorf("a paused view reread: %d reads", len(f.reads))
	}
	// Zooming a paused view reads the new range once, ending at the pause.
	key(t, m, "+")
	if len(f.reads) != 3 || f.ranges[2].End.After(t0.Add(65*time.Second)) || f.ranges[2].End.Sub(f.ranges[2].Start) > 16*time.Minute {
		t.Errorf("zoom: reads %d, last range %v..%v", len(f.reads), f.ranges[len(f.ranges)-1].Start, f.ranges[len(f.ranges)-1].End)
	}
	requireText(t, screen(t, m, 80, 24), "PAUSED at 10:01:05 · 15m")
}

// TestPauseCursorAndEsc: the cursor pauses and shows values; Enter on a
// chart expands it; Esc collapses, then removes the cursor, then closes.
func TestPauseCursorAndEsc(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, true, web, 120, 30)
	key(t, m, "left")
	lines := screen(t, m, 120, 30)
	requireText(t, lines, "PAUSED at 10:00:00", "█ usage 1 (highest)", "usage 1Gi (highest)")
	// Paused, the legend keeps the values of the pause.
	f.amounts.CPU.Used = 9
	ticks(t, f, m, 2, 15*time.Second)
	if contains(screen(t, m, 120, 30), "usage 9") {
		t.Error("a paused dashboard shows new values")
	}
	key(t, m, "tab")
	key(t, m, "enter")
	lines = screen(t, m, 120, 30)
	if contains(lines, "Memory") || !contains(lines, "CPU, cores") {
		t.Errorf("Enter did not expand the CPU chart:\n%s", strings.Join(lines, "\n"))
	}
	if act := key(t, m, "esc"); act.Close {
		t.Fatal("first Esc closed the dashboard")
	}
	if !contains(screen(t, m, 120, 30), "Memory") {
		t.Error("first Esc did not collapse the chart")
	}
	if act := key(t, m, "esc"); act.Close {
		t.Fatal("second Esc closed the dashboard")
	}
	lines = screen(t, m, 120, 30)
	if contains(lines, "(highest)") || !contains(lines, "PAUSED") {
		t.Error("second Esc must remove the cursor and stay paused")
	}
	if act := key(t, m, "esc"); !act.Close {
		t.Error("third Esc must close")
	}
}

// TestDrilldownUpAndOpen: Enter on a row opens its dashboard, Backspace
// goes back up, and up again past the target the dashboard opened for.
func TestDrilldownUpAndOpen(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, true, web, 150, 42)
	key(t, m, "tab")
	if act := key(t, m, "o"); act.Open == nil || act.Open.GVR != deployGVR || act.Open.Name != "web" || act.Open.UID != types.UID("dep-uid") {
		t.Errorf("o on the workload = %+v", act.Open)
	}
	key(t, m, "shift+tab")
	// The crash-looping web-2 is listed first; Down selects web-1.
	key(t, m, "down")
	if act := key(t, m, "o"); act.Open == nil || act.Open.GVR.Resource != "pods" || act.Open.Name != "web-1" {
		t.Errorf("o on a pod row = %+v", act.Open)
	}
	reads := len(f.reads)
	key(t, m, "enter")
	requireText(t, screen(t, m, 150, 42), "namespace shop › Deployment web › pod web-1", ".. up to Deployment shop/web")
	last := f.focuses[len(f.focuses)-1]
	if last.Pod != "web-1" || last.PodNamespace != "shop" {
		t.Errorf("drilldown focus = %+v", last)
	}
	if len(f.reads) != reads+1 || f.reads[len(f.reads)-1].Kind != promhistory.ScopePod {
		t.Errorf("drilldown reads = %+v", f.reads[reads:])
	}
	if _, act := m.Key("backspace"); act.Close {
		t.Fatal("Backspace in a drilldown closed the dashboard")
	}
	lines := screen(t, m, 150, 42)
	requireText(t, lines, "Pods of Deployment web")
	if contains(lines[:1], "pod web-1") {
		t.Error("Backspace did not leave the pod")
	}
	// Up from the target the dashboard opened for: the namespace scope.
	// A terminal that sends ^H for Backspace goes up too.
	m.Key("ctrl+h")
	requireText(t, screen(t, m, 150, 42), "Workloads in shop")
	if last := f.focuses[len(f.focuses)-1]; last != (models.UsageFocus{}) {
		t.Errorf("up from the workload read %+v, want the scope", last)
	}
	if _, act := m.Key("f10"); !act.Close {
		t.Error("F10 must close")
	}
}

// TestMenusAndFunctionKeys: the F-key bar follows the state and the Range
// menu sets the range.
func TestMenusAndFunctionKeys(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, false, web, 150, 42)
	keys := m.FunctionKeys()
	if len(keys) != 10 || keys[0].Label != "Help" || keys[2].Label != "Pause" || keys[9].Label != "Close" {
		t.Fatalf("F-keys = %+v", keys)
	}
	m.Key("f3")
	if keys := m.FunctionKeys(); keys[2].Label != "Live" {
		t.Errorf("F3 paused, yet F3 says %q", keys[2].Label)
	}
	var ran []string
	menus := m.Menus(func(k string) tea.Cmd { ran = append(ran, k); return nil })
	if menus[dashboard.RangeMenu].Title != "&Range" {
		t.Fatalf("menu %d is %q, want Range", dashboard.RangeMenu, menus[dashboard.RangeMenu].Title)
	}
	for _, it := range menus[dashboard.RangeMenu].Items {
		if it.Text() == "Last 1 hour" {
			it.Run()
		}
	}
	if len(ran) != 1 {
		t.Fatalf("ran %v", ran)
	}
	m.Key(ran[0])
	requireText(t, screen(t, m, 150, 42)[:1], "· 1h")
}

// TestWaitsForTheIdentity: a workload's history starts at its creation,
// so no read starts while the engine is loading; a late result of a read
// that was replaced is dropped; Stop cancels a read in flight.
func TestWaitsForTheIdentity(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: models.UsageAmounts{Loading: true}}
	release := make(chan struct{})
	f.usage = func(s promhistory.Scope, r promhistory.Range) (promhistory.Usage, error) {
		<-release
		return steadyUsage(s, r, 1), nil
	}
	m := dashboard.New(f.sources(true), web)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	start := m.Start()
	if len(f.reads) != 0 {
		t.Fatalf("read before the identity was known: %+v", f.reads)
	}
	_ = start
	f.amounts = measured()
	cmd, _ := m.Update(dashboard.TickMsgForTest(m))
	if len(f.reads) != 1 || f.reads[0].UID != "dep-uid" {
		t.Fatalf("reads = %+v, want one with the UID", f.reads)
	}
	m.Stop()
	if f.canceled != 1 {
		t.Errorf("Stop canceled %d reads, want 1", f.canceled)
	}
	close(release)
	run(t, m, cmd)
	if contains(screen(t, m, 80, 24), "5m avg") {
		t.Error("a result that arrived after Stop was shown")
	}
}

func TestResume(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, false, web, 150, 42)
	ticks(t, f, m, 2, 15*time.Second)
	key(t, m, "enter")
	m.Stop()
	// Same context: the drilldown and the session history come back.
	m = m.Resume(f.sources(false), web)
	run(t, m, m.Start())
	requireText(t, screen(t, m, 150, 42), "› pod web-2")
	key(t, m, "esc")
	requireText(t, screen(t, m, 150, 42), "3 samples")
	// Another context starts at the target again.
	m.Stop()
	other := f.sources(false)
	other.Context, other.Scope = "kind-other", models.AllNamespaces
	m = m.Resume(other, dashboard.Target{Kind: dashboard.KindScope, Namespace: models.AllNamespaces})
	run(t, m, m.Start())
	lines := screen(t, m, 150, 42)
	requireText(t, lines, "kind-other › all namespaces")
	if contains(lines, "pod web-2") {
		t.Error("a dashboard of another context kept the drilldown")
	}
}

func TestStaleTickIsDropped(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, false, web, 80, 24)
	old := dashboard.TickMsgForTest(m)
	m.Stop()
	n := len(f.focuses)
	cmd, _ := m.Update(old)
	if cmd != nil || len(f.focuses) != n {
		t.Error("a tick of a closed dashboard still read the engine")
	}
	if !dashboard.IsMsg(old) || dashboard.IsMsg(tea.KeyPressMsg{}) {
		t.Error("IsMsg does not tell dashboard messages apart")
	}
}

func TestMouse(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, true, web, 150, 42)
	screen(t, m, 150, 42)
	// The CPU chart's plot ends at the right border, three rows down.
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 140, Y: 5})
	lines := screen(t, m, 150, 42)
	requireText(t, lines, "PAUSED", "(highest)")
	// The wheel zooms.
	cmd, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: 140, Y: 5})
	run(t, m, cmd)
	requireText(t, screen(t, m, 150, 42), "15m")
	// Clicking a row selects it; clicking it again opens its dashboard.
	var row int
	for i, l := range screen(t, m, 150, 42) {
		if strings.Contains(l, "web-2") {
			row = i
		}
	}
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 5, Y: row})
	cmd, _ = m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 5, Y: row})
	run(t, m, cmd)
	requireText(t, screen(t, m, 150, 42), "› pod web-2")
}

// TestWheelScrollsLists: over the target list and the Events list the
// wheel focuses the list and moves its selection instead of zooming.
func TestWheelScrollsLists(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, true, web, 150, 42)
	key(t, m, "tab")
	var podRow, eventsRow int
	for i, l := range screen(t, m, 150, 42) {
		switch {
		case podRow == 0 && strings.Contains(l, "web-1"):
			podRow = i
		case eventsRow == 0 && strings.Contains(l, "Events in the last"):
			eventsRow = i
		}
	}
	if podRow == 0 || eventsRow == 0 {
		t.Fatalf("rows not found: pod %d, events %d", podRow, eventsRow)
	}
	cmd, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 5, Y: podRow})
	run(t, m, cmd)
	if act := key(t, m, "o"); act.Open == nil || act.Open.Name != "web-1" {
		t.Errorf("o after the wheel over the pods = %+v, want web-1", act.Open)
	}
	if m.EventsFocused() {
		t.Error("the Events list has the focus after the wheel over the pods")
	}
	cmd, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 140, Y: eventsRow + 2})
	run(t, m, cmd)
	if !m.EventsFocused() {
		t.Error("the wheel over the Events list did not focus it")
	}
}

func TestBlocksToggle(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, true, web, 120, 30)
	// Text starts in blocks: a solid area that reads the same in every
	// font.
	if s := strings.Join(screen(t, m, 120, 30), ""); !strings.Contains(s, "█") || containsBraille(s) || m.FunctionKeys()[5].Label != "Braille" {
		t.Fatal("blocks mode draws braille, or no solid area")
	}
	key(t, m, "b")
	if s := strings.Join(screen(t, m, 120, 30), ""); !containsBraille(s) || m.FunctionKeys()[5].Label != "Blocks" {
		t.Error("braille mode draws no braille edge")
	}
}

func containsBraille(s string) bool {
	for _, r := range s {
		if r > 0x2800 && r <= 0x28ff {
			return true
		}
	}
	return false
}

// TestChartsShareTheCellGrid: the CPU and memory charts have labels of
// different widths, yet their plots end at the same column and are as
// wide, so one cursor cell is one time in both.
func TestChartsShareTheCellGrid(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: measured()}
	m := open(t, f, true, web, 150, 42)
	var axes []int
	for _, l := range screen(t, m, 150, 42) {
		if i := strings.IndexRune(l, '└'); i >= 0 && strings.Contains(l, "10:00") {
			axes = append(axes, len([]rune(l[:i])))
		}
	}
	if len(axes) != 2 || axes[0] != axes[1] {
		t.Fatalf("time axes start at columns %v, want two at the same column", axes)
	}
}

// TestLaneUnderSideBySideCharts: with the charts side by side, the Events
// lane is on the time axis of the left chart, so a mark of 09:58 is under
// the end of the CPU chart, not under the memory chart.
func TestLaneUnderSideBySideCharts(t *testing.T) {
	t.Parallel()
	f := &fakes{now: t0, amounts: withEvents()}
	m := open(t, f, true, web, 100, 30)
	lines := screen(t, m, 100, 30)
	if !strings.HasPrefix(lines[1], "┌─ CPU") {
		t.Fatalf("want the CPU chart on the left: %q", lines[1])
	}
	cpuEnd := strings.Index(lines[1], "┐┌")
	if cpuEnd < 0 {
		t.Fatalf("no two charts side by side: %q", lines[1])
	}
	cpuEnd = len([]rune(lines[1][:cpuEnd]))
	marks, _ := lane(t, lines)
	before, _, ok := strings.CutLast(marks, "▲")
	if !ok {
		t.Fatalf("lane %q has no warning", marks)
	}
	if col := len([]rune(before)); col > cpuEnd || col < cpuEnd-5 {
		t.Errorf("the 09:58 warning is at column %d, want just left of the CPU chart's end at %d:\n%s", col, cpuEnd, strings.Join(lines, "\n"))
	}
}

// TestShortListShowsThePodsOfTheSelection: a namespace with few
// workloads uses the rest of the list for the pods of the selected one.
// TestUnwellWorkloadsComeFirst: the workloads that are not well are
// listed first, whatever memory they use, so in a box too short for all
// rows the crash-looping one shows and the box says how many rows it cut.
func TestUnwellWorkloadsComeFirst(t *testing.T) {
	t.Parallel()
	jobGVR := schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"}
	workload := func(gvr schema.GroupVersionResource, name string, ready int, mem float64, problem string, oom int) models.UsageRow {
		return models.UsageRow{
			Workload: &models.InfoWorkload{GVR: gvr, Namespace: "batch", Name: name}, Namespace: "batch", Name: name,
			Pods: 2, Ready: ready, Measured: 2, Problem: problem, OOMKilled: oom,
			CPU:    models.ResourceAmount{Used: 0.1, UsedKnown: true, Requests: 1},
			Memory: models.ResourceAmount{Used: mem, UsedKnown: true, Requests: 512 << 20},
		}
	}
	a := measured()
	// The engine's order: memory used, most first.
	a.Rows = []models.UsageRow{
		workload(deployGVR, "worker", 2, 300<<20, "", 0),
		workload(jobGVR, "bigjob", 2, 200<<20, "", 0),
		workload(deployGVR, "cache", 2, 100<<20, "", 1),
		workload(deployGVR, "report", 0, 10<<20, "CrashLoopBackOff", 0),
		workload(deployGVR, "idle", 2, 5<<20, "", 0),
	}
	scope := dashboard.Target{Kind: dashboard.KindScope, Namespace: "batch"}
	f := &fakes{now: t0, amounts: a}

	// At 80x24 the box has four rows: the failing workload is the first,
	// and the healthy one that uses the least memory is cut.
	m := open(t, f, false, scope, 80, 23)
	lines := screen(t, m, 80, 23)
	requireText(t, lines, "Workloads in batch", "Deployment report  ⚠ CrashLoop", "+1 more · 5 workloads")
	if contains(lines, "idle") {
		t.Errorf("a healthy workload is listed before the failing one:\n%s", strings.Join(lines, "\n"))
	}
	if act := key(t, m, "o"); act.Open == nil || act.Open.Name != "report" {
		t.Errorf("o on the first row = %+v, want the failing workload", act.Open)
	}

	// With room for all: failing, then an OOM kill, then the rest in the
	// engine's order, and no marker.
	m = open(t, f, false, scope, 120, 36)
	lines = screen(t, m, 120, 36)
	order := []string{"Deployment report", "Deployment cache", "Deployment worker", "Job bigjob"}
	at := make([]int, len(order))
	for i, name := range order {
		at[i] = -1
		for j, l := range lines {
			if strings.Contains(l, name) {
				at[i] = j
				break
			}
		}
		if at[i] < 0 || (i > 0 && at[i] <= at[i-1]) {
			t.Fatalf("rows are not in the order %q:\n%s", order, strings.Join(lines, "\n"))
		}
	}
	if contains(lines, "more ·") {
		t.Errorf("a list that fits says it cut rows:\n%s", strings.Join(lines, "\n"))
	}
}

func TestShortListShowsThePodsOfTheSelection(t *testing.T) {
	t.Parallel()
	a := measured()
	wl := &models.InfoWorkload{GVR: deployGVR, Namespace: "shop", Name: "web"}
	a.Rows = []models.UsageRow{{Workload: wl, Namespace: "shop", Name: "web", Pods: 2, Ready: 1, Measured: 2}}
	a.PodRows = []models.UsageRow{podRow("web-1", 0.3, 200<<20, ""), podRow("web-2", 0.1, 100<<20, "CrashLoopBackOff")}
	f := &fakes{now: t0, amounts: a}
	m := open(t, f, false, dashboard.Target{Kind: dashboard.KindScope, Namespace: "shop"}, 150, 42)
	lines := screen(t, m, 150, 42)
	requireText(t, lines, "Workloads in shop", "Pods of Deployment web (Enter to open)", "web-1", "⚠ CrashLoopBackOff · 7 restarts")
	// The pods are shown, not selectable: Down stays on the workload.
	key(t, m, "down")
	key(t, m, "enter")
	requireText(t, screen(t, m, 150, 42), "Pods of Deployment web", "› Deployment web")
}

// TestNamesTakeTheirWidthFirst: the list widens and drops columns
// before it cuts a name; a name too long for any width keeps its end,
// which tells the pods of a workload apart.
func TestNamesTakeTheirWidthFirst(t *testing.T) {
	t.Parallel()
	a := measured()
	a.Rows = []models.UsageRow{podRow("loadgen-6989b69646-8hg2m", 0.3, 200<<20, "")}
	f := &fakes{now: t0, amounts: a}
	m := open(t, f, false, web, 150, 42)
	requireText(t, screen(t, m, 150, 42), "loadgen-6989b69646-8hg2m", "Restarts")
	m = open(t, f, false, web, 100, 30)
	requireText(t, screen(t, m, 100, 30), "loadgen-6989b69646-8hg2m")

	a.Rows = []models.UsageRow{podRow("a-pod-with-a-name-far-longer-than-any-list-could-show-8hg2m", 0.3, 200<<20, "")}
	f = &fakes{now: t0, amounts: a}
	m = open(t, f, false, web, 150, 42)
	requireText(t, screen(t, m, 150, 42), "…", "-8hg2m ")
}

// TestCursorSaysNoneForNothing: a cursor cell where nothing ran says so,
// and one without a sample says that; neither is "the highest" of
// anything.
func TestCursorSaysNoneForNothing(t *testing.T) {
	t.Parallel()
	a := measured()
	a.CPU.Used = 0
	f := &fakes{now: t0, amounts: a}
	m := open(t, f, false, web, 150, 42)
	ticks(t, f, m, 4, 15*time.Second)
	screen(t, m, 150, 42)
	key(t, m, "left")
	lines := screen(t, m, 150, 42)
	requireText(t, lines, "█ usage none  ")
	if contains(lines, "usage 0 (highest)") {
		t.Error("a cell where nothing ran is called the highest")
	}
	// Move left past the samples into cells without one.
	for range 200 {
		key(t, m, "left")
		if contains(screen(t, m, 150, 42), "usage no sample") {
			return
		}
	}
	t.Errorf("no cell without a sample says so:\n%s", strings.Join(screen(t, m, 150, 42), "\n"))
}

// TestDrilldownKeepsTheHistory: the reads of a namespace also record its
// workloads and pods, so their dashboards start with the minutes already
// collected instead of an empty session.
func TestDrilldownKeepsTheHistory(t *testing.T) {
	t.Parallel()
	a := measured()
	wl := &models.InfoWorkload{GVR: deployGVR, Namespace: "shop", Name: "web"}
	a.Rows = []models.UsageRow{{
		Workload: wl, Namespace: "shop", Name: "web", Pods: 2, Ready: 2, Measured: 2,
		CPU:    models.ResourceAmount{Used: 0.4, UsedKnown: true, Requests: 1},
		Memory: models.ResourceAmount{Used: 300 << 20, UsedKnown: true, Requests: 512 << 20},
	}}
	a.PodRows = []models.UsageRow{podRow("web-1", 0.3, 200<<20, ""), podRow("web-2", 0.1, 100<<20, "")}
	f := &fakes{now: t0, amounts: a}
	m := open(t, f, false, dashboard.Target{Kind: dashboard.KindScope, Namespace: "shop"}, 150, 42)
	ticks(t, f, m, 8, 15*time.Second)
	requireText(t, screen(t, m, 150, 42), "Metrics API, 9 samples")
	key(t, m, "enter") // the Deployment
	requireText(t, screen(t, m, 150, 42), "› Deployment web", "Metrics API, 9 samples", "2m of 15m collected so far")
	// The fake reads the same amounts for every target: list the pods.
	f.mu.Lock()
	f.amounts.Rows = f.amounts.PodRows
	f.mu.Unlock()
	ticks(t, f, m, 1, 15*time.Second)
	key(t, m, "enter") // its first pod, selected on entry
	requireText(t, screen(t, m, 150, 42), "› pod web-1", "Metrics API, 10 samples")
}

// TestShortListShowsTheContainers: the room under a short list shows the
// containers of the selected workload's pods, with why one last stopped.
func TestShortListShowsTheContainers(t *testing.T) {
	t.Parallel()
	a := measured()
	wl := &models.InfoWorkload{GVR: deployGVR, Namespace: "shop", Name: "web"}
	a.Rows = []models.UsageRow{{
		Workload: wl, Namespace: "shop", Name: "web", Pods: 1, Ready: 1, Measured: 1,
		CPU:    models.ResourceAmount{Used: 0.4, UsedKnown: true, Requests: 1},
		Memory: models.ResourceAmount{Used: 300 << 20, UsedKnown: true, Requests: 512 << 20},
	}}
	p := podRow("web-1", 0.3, 200<<20, "")
	p.Owner = wl
	p.Containers = []models.UsageContainer{
		{Name: "app", Ready: true, Restarts: 2, State: "running", Since: t0.Add(-time.Hour),
			LastReason: "OOMKilled", LastExit: 137, LastAt: t0.Add(-time.Hour)},
		{Name: "sidecar", State: "waiting", Reason: "CrashLoopBackOff", Restarts: 5},
	}
	a.PodRows = []models.UsageRow{p}
	f := &fakes{now: t0, amounts: a}
	m := open(t, f, false, dashboard.Target{Kind: dashboard.KindScope, Namespace: "shop"}, 150, 42)
	requireText(t, screen(t, m, 150, 42), "Containers of pod web-1",
		"  app  ready  2 restarts  running since 09:00:00",
		"    last stopped 09:00:00: OOMKilled, exit 137",
		"  sidecar  not ready  5 restarts  ", "    waiting: CrashLoopBackOff")
}

// TestShortScreenListsFourWorkloads: on an 80x24 terminal (the App gives
// the dashboard 23 rows and draws the F-key bar under them) the list
// used to show one workload: a box of two lines, the failing workload's
// row and its problem line. The list now gets four rows before the charts
// get more than three plot rows, and when the rows do not all fit, a row
// that is not well names its problem after its name. A list with room
// for every row keeps the problem on a line of its own.
func TestShortScreenListsFourWorkloads(t *testing.T) {
	t.Parallel()
	workload := func(name string, ready int, mem float64, problem string) models.UsageRow {
		return models.UsageRow{
			Workload: &models.InfoWorkload{GVR: deployGVR, Namespace: "shop", Name: name}, Namespace: "shop", Name: name,
			Pods: 1, Ready: ready, Measured: 1, Problem: problem,
			CPU:    models.ResourceAmount{Used: 0.01, UsedKnown: true, Requests: 0.1},
			Memory: models.ResourceAmount{Used: mem, UsedKnown: true, Requests: 64 << 20},
		}
	}
	a := measured()
	a.Rows = []models.UsageRow{
		workload("catalog", 1, 40<<20, ""),
		workload("web", 1, 30<<20, ""),
		workload("api", 1, 20<<20, ""),
		workload("loadgen", 1, 10<<20, ""),
		workload("checkout", 0, 0, "ImagePullBackOff"),
		workload("payments", 0, 0, "Pending"),
	}
	scope := dashboard.Target{Kind: dashboard.KindScope, Namespace: "shop"}
	f := &fakes{now: t0, amounts: a}
	m := open(t, f, false, scope, 80, 23)
	lines := screen(t, m, 80, 23)
	rows := 0
	for _, l := range lines {
		for _, r := range a.Rows {
			if strings.HasPrefix(l, "│"+r.Name+" ") {
				rows++
			}
		}
	}
	if rows < 4 {
		t.Errorf("the list shows %d workloads at 80x24, want 4:\n%s", rows, strings.Join(lines, "\n"))
	}
	requireText(t, lines, "│checkout  ⚠ ImagePullBackOff", "│payments  ⚠ Pending", "+2 more · 6 workloads")
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimLeft(l, "│"), "  ⚠") {
			t.Errorf("a problem has a line of its own in a list that is cut: %q", l)
		}
	}
	// Every widget shows, and the charts keep nine rows: their frame, a
	// legend of three lines, three plot rows and the time axis.
	for _, label := range []string{"CPU, cores", "Memory", "Events", "Workloads in shop"} {
		requireText(t, lines, label)
	}
	top, bottom := -1, -1
	for i, l := range lines {
		switch {
		case top < 0 && strings.HasPrefix(l, "┌─ CPU"):
			top = i
		case top >= 0 && bottom < 0 && strings.HasPrefix(l, "└"):
			bottom = i
		}
	}
	if top < 0 || bottom-top+1 < 9 {
		t.Errorf("the CPU chart is %d rows high at 80x24, want 9:\n%s", bottom-top+1, strings.Join(lines, "\n"))
	}

	// With room for every row the problem keeps its own line.
	m = open(t, f, false, scope, 150, 42)
	requireText(t, screen(t, m, 150, 42), "│checkout ", "│  ⚠ ImagePullBackOff", "│  ⚠ Pending")
}
