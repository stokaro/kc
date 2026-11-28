package models

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	table "github.com/stokaro/kc/internal/table"
	"github.com/stokaro/kc/pkg/appconfig"
)

// builtinObjectRows are rows models itself adds inside objects, next to
// the rows registered with RegisterObjectRows.
func builtinObjectRows(gvr schema.GroupVersionResource) (ObjectRowsFunc, bool) {
	diagnosis := hasDiagnosis(gvr)
	if !diagnosis && !hasTimeline(gvr) {
		return nil, false
	}
	return func(deps Deps, namespace, name string, path []string) []table.Row {
		var rows []table.Row
		// A configured cluster-scoped type has no diagnosis: its pods and
		// events would need cluster-wide reads.
		if diagnosis && namespace != "" {
			rows = append(rows, diagnosisRow(deps, gvr, namespace, name, path))
		}
		if gvr == relDeploymentsGVR && namespace != "" {
			rows = append(rows, rolloutRow(deps, namespace, name, path))
		}
		if hasObjectEvents(gvr, namespace) {
			rows = append(rows, eventsRow(deps, gvr, namespace, name, path))
		}
		if hasTimeline(gvr) {
			rows = append(rows, timelineRow(deps, gvr, namespace, name, path))
		}
		return rows
	}, true
}

// hasDiagnosis reports whether namespaced objects of gvr have a
// /diagnosis row.
func hasDiagnosis(gvr schema.GroupVersionResource) bool {
	return gvr == serviceGVR || gvr == hpaGVR || gvr == pvcGVR || hasWorkloadDiagnosis(gvr) || hasGitOpsDiagnosis(gvr) || hasRouteDiagnosis(gvr)
}

// diagnosisRow is the /diagnosis row inside an object at path.
func diagnosisRow(deps Deps, gvr schema.GroupVersionResource, namespace, name string, path []string) table.Row {
	p := append(slices.Clone(path), DiagnosisSegment)
	item := NewChildResourceItem(namespace+"/"+name+"/"+DiagnosisSegment, []string{"/" + DiagnosisSegment}, p, func() (Folder, error) {
		return newDiagnosisFolder(deps, gvr, namespace, name, path)
	})
	item.RowItem.details = "Explain the conditions, failing containers, events and claims of this object"
	switch {
	case gvr == serviceGVR:
		item.RowItem.details = "Check the selector, pods, EndpointSlices and target ports of this Service"
	case gvr == hpaGVR:
		item.RowItem.details = "Explain the replica bounds, conditions, metrics and behavior of this autoscaler"
	case hasGitOpsDiagnosis(gvr):
		item.RowItem.details = "Check the source, revisions, conditions and dependencies of this GitOps object"
	case gvr == pvcGVR:
		item.RowItem.details = "Explain provisioning, binding, attachment and mount events of this claim"
	case hasRouteDiagnosis(gvr):
		item.RowItem.details = "Check the class or parents, rules, backend Services and TLS references of this route"
	}
	return item
}

// rolloutRow is the /rollout row inside a Deployment at path.
func rolloutRow(deps Deps, namespace, name string, path []string) table.Row {
	p := append(slices.Clone(path), RolloutSegment)
	item := NewChildResourceItem(namespace+"/"+name+"/"+RolloutSegment, []string{"/" + RolloutSegment}, p, func() (Folder, error) {
		return newLazyRelatedFolder(deps, RelatedRollout, relDeploymentsGVR, namespace, name, path)
	})
	item.RowItem.details = "Show the revisions, their pods, template changes and rollout progress"
	return item
}

// newDiagnosisFolder builds the folder at path/diagnosis. Enter calls it on
// the UI thread, so it acquires nothing and reads nothing: the unscoped
// cluster and the scope decisions are taken on first use, in the background
// populate and watch start.
func newDiagnosisFolder(deps Deps, gvr schema.GroupVersionResource, namespace, name string, path []string) (Folder, error) {
	return newLazyRelatedFolder(deps, RelatedDiagnosis, gvr, namespace, name, path)
}

// newLazyRelatedFolder builds a diagnosis or rollout folder without reads.
func newLazyRelatedFolder(deps Deps, kind RelatedKind, gvr schema.GroupVersionResource, namespace, name string, path []string) (Folder, error) {
	var (
		once     sync.Once
		unscoped Deps
		release  = noRelease
	)
	acquire := func() Deps {
		once.Do(func() { unscoped, release = deps.unscoped() })
		return unscoped
	}
	resolve := func(gvr schema.GroupVersionResource, ns string) (relatedScope, func()) {
		return depsResolver(acquire())(gvr, ns)
	}
	releaseLazy := func() {
		once.Do(func() {}) // nothing acquired after Close
		release()
	}
	return newRelatedFolder(deps.Ctx, deps, newScopedReader(resolve), releaseLazy, kind, gvr, namespace, name, path)
}

// diagnosisWatches returns what a diagnosis of gvr reads, so changes to
// any of it refresh the folder.
func diagnosisWatches(gvr schema.GroupVersionResource, namespace string, self relatedWatch) ([]relatedWatch, bool) {
	in := func(g schema.GroupVersionResource) relatedWatch {
		return relatedWatch{gvr: g, namespace: namespace}
	}
	switch {
	case hasGitOpsDiagnosis(gvr):
		return gitopsDiagnosisWatches(gvr, namespace, self), true
	case hasRouteDiagnosis(gvr):
		return routeDiagnosisWatches(gvr, namespace, self), true
	case gvr == serviceGVR:
		return []relatedWatch{self, in(podGVR), in(endpointSlicesGVR)}, true
	case gvr == hpaGVR:
		// The target is read once per refresh; the HPA's status follows
		// the target's scale, so watching the HPA is enough.
		return []relatedWatch{self, in(ovEventsGVR)}, true
	case gvr == podGVR:
		return []relatedWatch{self, in(ovEventsGVR), in(pvcGVR)}, true
	case gvr == pvcGVR:
		// Classes, volumes and attachments are read on each refresh, not
		// watched: the claim's status and events follow their changes.
		return []relatedWatch{self, in(podGVR), in(ovEventsGVR)}, true
	case gvr == relDeploymentsGVR:
		return []relatedWatch{self, in(relReplicaSetsGVR), in(podGVR), in(ovEventsGVR), in(pvcGVR)}, true
	case slices.Contains(workloadDiagnosisGVRs, gvr):
		return []relatedWatch{self, in(podGVR), in(ovEventsGVR), in(pvcGVR)}, true
	case hasWorkloadDiagnosis(gvr):
		// A custom resource: also the controllers it may own pods through.
		ws := []relatedWatch{self, in(podGVR), in(ovEventsGVR), in(pvcGVR)}
		for _, g := range chainGVRs {
			ws = append(ws, in(g))
		}
		return ws, true
	}
	return nil, false
}

var (
	diagWarningStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#E5C07B"))
	diagErrorStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FF5C5C"))
)

func diagStyle(s diagSeverity) *lipgloss.Style {
	switch s {
	case diagError:
		return &diagErrorStyle
	case diagWarning, diagIncomplete:
		return &diagWarningStyle
	default:
		return WhiteStyle()
	}
}

// serviceDiagnosisNote says what the Service check does not prove.
const serviceDiagnosisNote = "Configuration only: a consistent Service does not prove DNS, the network (CNI, NetworkPolicy, firewalls) or the application work."

// diagnosisRows reads what the diagnosis of the folder's object needs and
// renders it: summary rows, each finding with the sources it cites, then
// the backends of a Service.
func (f *RelatedObjectsFolder) diagnosisRows(ctx context.Context) ([]table.Row, error) {
	if hasGitOpsDiagnosis(f.gvr) {
		return f.gitopsDiagnosisRows(ctx)
	}
	if hasRouteDiagnosis(f.gvr) {
		return f.routeDiagnosisRows(ctx)
	}
	switch f.gvr {
	case hpaGVR:
		return f.hpaDiagnosisRows(ctx)
	case pvcGVR:
		return f.claimDiagnosisRows(ctx)
	case serviceGVR:
	default:
		return f.workloadDiagnosisRows(ctx)
	}
	log := ctrllog.FromContext(ctx).WithName("diagnosis")
	obj, err := f.reader.GetByGVR(ctx, serviceGVR, f.namespace, f.name)
	if err != nil {
		return nil, err
	}
	in := serviceInput{Service: &corev1.Service{}}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, in.Service); err != nil {
		return nil, fmt.Errorf("decode service: %w", err)
	}
	if in.Service.Spec.Type != corev1.ServiceTypeExternalName {
		in.Pods, in.PodsErr = listTyped[corev1.Pod](ctx, f.reader, podGVR, f.namespace)
		in.Slices, in.SlicesErr = listTyped[discoveryv1.EndpointSlice](ctx, f.reader, endpointSlicesGVR, f.namespace)
	}
	d := diagnoseService(in)
	log.V(1).Info("service diagnosis", "namespace", f.namespace, "name", f.name, "findings", len(d.Findings), "backends", len(d.Backends))
	return renderDiagnosis(f.Deps, f.rowDeps, f.Path(), d), nil
}

// workloadDiagnosisRows reads the workload, its pods (and the ReplicaSets
// of a Deployment), the events and the claims of its namespace from the
// cache and renders the diagnosis.
func (f *RelatedObjectsFolder) workloadDiagnosisRows(ctx context.Context) ([]table.Row, error) {
	log := ctrllog.FromContext(ctx).WithName("diagnosis")
	obj, err := f.reader.GetByGVR(ctx, f.gvr, f.namespace, f.name)
	if err != nil {
		return nil, err
	}
	in := workloadInput{GVR: f.gvr, Object: obj, Now: time.Now(), Grace: appconfig.DefaultOverview().StartupGrace.Duration}
	if f.Deps.AppConfig != nil {
		in.Grace = f.Deps.AppConfig.Overview.Normalized().StartupGrace.Duration
	}
	if f.gvr != podGVR {
		in.Pods, in.PodsErr = listTyped[corev1.Pod](ctx, f.reader, podGVR, f.namespace)
	}
	if f.gvr == relDeploymentsGVR {
		in.ReplicaSets, in.ReplicaSetsErr = listTyped[appsv1.ReplicaSet](ctx, f.reader, relReplicaSetsGVR, f.namespace)
	}
	if !slices.Contains(workloadDiagnosisGVRs, f.gvr) {
		chain := readChain(ctx, f.reader, f.namespace)
		in.Chain = &chain
	}
	in.Events, in.EventsErr = listTyped[corev1.Event](ctx, f.reader, ovEventsGVR, f.namespace)
	in.Claims, in.ClaimsErr = listTyped[corev1.PersistentVolumeClaim](ctx, f.reader, pvcGVR, f.namespace)
	if f.gvr == podGVR {
		in.Scheduling = f.readScheduling(ctx, obj, in)
		in.Storage = f.podStorage(ctx, obj, in)
	}
	d, err := diagnoseWorkload(in)
	if err != nil {
		return nil, err
	}
	log.V(1).Info("workload diagnosis", "gvr", f.gvr.String(), "namespace", f.namespace, "name", f.name, "findings", len(d.Findings))
	return renderDiagnosis(f.Deps, f.rowDeps, f.Path(), d), nil
}

// hpaDiagnosisRows reads the HPA, its scale target and the events of its
// namespace from the cache and renders the explanation.
func (f *RelatedObjectsFolder) hpaDiagnosisRows(ctx context.Context) ([]table.Row, error) {
	log := ctrllog.FromContext(ctx).WithName("diagnosis")
	obj, err := f.reader.GetByGVR(ctx, hpaGVR, f.namespace, f.name)
	if err != nil {
		return nil, err
	}
	in := hpaInput{HPA: &autoscalingv2.HorizontalPodAutoscaler{}, Now: time.Now()}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, in.HPA); err != nil {
		return nil, fmt.Errorf("decode horizontalpodautoscaler: %w", err)
	}
	if gvr, ok := scaleTargetGVR(f.Deps, in.HPA.Spec.ScaleTargetRef); ok {
		in.TargetGVR = gvr
		in.Target, in.TargetErr = f.reader.GetByGVR(ctx, gvr, f.namespace, in.HPA.Spec.ScaleTargetRef.Name)
	}
	in.Events, in.EventsErr = listTyped[corev1.Event](ctx, f.reader, ovEventsGVR, f.namespace)
	d := diagnoseHPA(in)
	log.V(1).Info("hpa diagnosis", "namespace", f.namespace, "name", f.name, "target", in.TargetGVR.String(), "findings", len(d.Findings))
	return renderDiagnosis(f.Deps, f.rowDeps, f.Path(), d), nil
}

// scaleTargetGVR maps an HPA's scaleTargetRef to a resource through the
// RESTMapper; false when the kind is not served.
func scaleTargetGVR(deps Deps, ref autoscalingv2.CrossVersionObjectReference) (schema.GroupVersionResource, bool) {
	if deps.Cl == nil || deps.Cl.RESTMapper() == nil {
		return schema.GroupVersionResource{}, false
	}
	gv, err := schema.ParseGroupVersion(ref.APIVersion)
	if err != nil {
		return schema.GroupVersionResource{}, false
	}
	mapping, err := deps.Cl.RESTMapper().RESTMapping(schema.GroupKind{Group: gv.Group, Kind: ref.Kind}, gv.Version)
	if err != nil {
		return schema.GroupVersionResource{}, false
	}
	return mapping.Resource, true
}

// readScheduling reads what kc's node checks of an unschedulable pod need,
// through the same scoped reads as the rest of the diagnosis: the nodes,
// the pods of every namespace when the pod requests resources, and the
// volumes of its bound claims. Nothing is read for another pod. These
// reads do not refresh the folder; C-r reads them again.
func (f *RelatedObjectsFolder) readScheduling(ctx context.Context, obj *unstructured.Unstructured, in workloadInput) *schedulingInput {
	var pod corev1.Pod
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &pod); err != nil || !needsSchedulingExplanation(&pod) {
		return nil
	}
	log := ctrllog.FromContext(ctx).WithName("diagnosis")
	s := &schedulingInput{Pod: &pod, Now: in.Now, Claims: in.Claims, ClaimsErr: in.ClaimsErr}
	s.Nodes, s.NodesErr = listTyped[corev1.Node](ctx, f.reader, relNodesGVR, "")
	if s.NodesErr != nil {
		return s
	}
	if requests, _ := podRequestsAndLimits(&pod); len(requests) == 0 {
		s.AssignedSkipped = true
	} else {
		s.Assigned, s.AssignedErr = listTyped[corev1.Pod](ctx, f.reader, podGVR, "")
	}
	if in.ClaimsErr == nil {
		for _, name := range boundClaimVolumes(&pod, in.Claims) {
			pv, err := readVolume(ctx, f.reader, name)
			if err != nil {
				if s.VolumeErrs == nil {
					s.VolumeErrs = make(map[string]error)
				}
				s.VolumeErrs[name] = err
				continue
			}
			if s.Volumes == nil {
				s.Volumes = make(map[string]*corev1.PersistentVolume)
			}
			s.Volumes[name] = pv
		}
	}
	log.V(1).Info("scheduling inputs", "namespace", pod.Namespace, "pod", pod.Name, "nodes", len(s.Nodes), "assigned", len(s.Assigned), "volumes", len(s.Volumes))
	return s
}

// readVolume reads one PersistentVolume through r.
func readVolume(ctx context.Context, r RelatedReader, name string) (*corev1.PersistentVolume, error) {
	u, err := r.GetByGVR(ctx, pvGVR, "", name)
	if err != nil {
		return nil, err
	}
	var v corev1.PersistentVolume
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &v); err != nil {
		return nil, fmt.Errorf("decode persistentvolume %s: %w", name, err)
	}
	return &v, nil
}

func listTyped[T any](ctx context.Context, r RelatedReader, gvr schema.GroupVersionResource, namespace string) ([]T, error) {
	list, err := r.ListByGVR(ctx, gvr, namespace)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(list.Items))
	for i := range list.Items {
		var v T
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(list.Items[i].Object, &v); err != nil {
			return nil, fmt.Errorf("decode %s %s: %w", gvr.Resource, list.Items[i].GetName(), err)
		}
		out = append(out, v)
	}
	return out, nil
}

func renderDiagnosis(deps Deps, depsFor func(RelatedRef) Deps, path []string, d diagReport) []table.Row {
	var rows []table.Row
	summary := strings.Join(d.Summary, "\n") + "\n"
	for _, s := range d.Summary {
		label, value, ok := strings.Cut(s, ": ")
		if !ok {
			label, value = "service", s
		}
		row := NewRowItem("summary/"+label, []string{label, "", "", value}, append(slices.Clone(path), label), WhiteStyle())
		row.details = s
		rows = append(rows, diagText(row, "Summary", summary))
	}
	for _, fd := range d.Findings {
		rows = append(rows, findingRows(deps, depsFor, path, fd)...)
	}
	for _, r := range relatedRowsPrefixed(deps, depsFor, path, "backend/", diagRefs(d.Backends)) {
		if item, ok := r.(*RowItem); ok {
			// A backend that cannot be opened shows why.
			r = diagText(item, "Backend", item.details+"\n")
		}
		rows = append(rows, r)
	}
	if d.Note != "" {
		note := NewRowItem("note", []string{"note", "", "", d.Note}, append(slices.Clone(path), "note"), DimStyle())
		note.details = d.Note
		rows = append(rows, diagText(note, "Note", d.Note+"\n"))
	}
	return rows
}

// diagTextRow is a row of a diagnosis that is text, not an object: a
// summary line, a finding with its maybe and next rows and the objects it
// cites that cannot be opened, the note. F3 and Enter show its full
// text, which the Evidence column and the status line may cut.
type diagTextRow struct {
	*RowItem
	title, body string
}

func diagText(row *RowItem, title, body string) *diagTextRow {
	return &diagTextRow{RowItem: row, title: title, body: body}
}

// ViewContent returns the text the row stands for.
//
//revive:disable-next-line:function-result-limit the Viewable interface fixes these six results; internal/ui calls it
func (r *diagTextRow) ViewContent() (title, body, lang, mime, filename string, err error) {
	return r.title, r.body, "", "text/plain", "diagnosis.txt", nil
}

// WrapView reports that the text is prose: the viewer wraps it.
func (r *diagTextRow) WrapView() bool { return true }

// findingText is the whole of a finding as F3 shows it: the title with
// its time, the detail, every cited object with its evidence, the logs,
// the possible explanation and the next step.
func findingText(fd diagFinding) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", fd.Severity, fd.Title)
	if !fd.Observed.IsZero() {
		fmt.Fprintf(&b, "Observed: %s\n", fd.Observed.UTC().Format(time.RFC3339))
	}
	if fd.Detail != "" {
		b.WriteString("\n" + fd.Detail + "\n")
	}
	if len(fd.Links) > 0 {
		b.WriteString("\nEvidence:\n")
		for _, l := range fd.Links {
			obj := l.Name
			if l.Namespace != "" {
				obj = l.Namespace + "/" + l.Name
			}
			if !l.GVR.Empty() {
				obj = kubectlResource(l.GVR) + " " + obj
			}
			var why []string
			for _, s := range []string{l.Evidence, l.Problem} {
				if s != "" {
					why = append(why, s)
				}
			}
			if len(why) > 0 {
				obj += ": " + strings.Join(why, ": ")
			}
			b.WriteString("- " + obj + "\n")
		}
	}
	if len(fd.Logs) > 0 {
		b.WriteString("\nLogs:\n")
		for _, l := range fd.Logs {
			what := "current instance"
			if l.Spec.Previous {
				what = "previous instance"
			}
			fmt.Fprintf(&b, "- %s: pod %s, container %s, %s\n", l.Label, l.Spec.Pod, l.Spec.Container, what)
		}
	}
	if fd.Hint != "" {
		b.WriteString("\nMaybe: " + fd.Hint + "\n")
	}
	if fd.Next != "" {
		b.WriteString("\nNext: " + fd.Next + "\n")
	}
	return b.String()
}

// findingRows renders one finding: the observed fact with its time, the
// sources it cites, the logs it offers, then the possible explanation and
// the next step, each on a row of its own.
func findingRows(deps Deps, depsFor func(RelatedRef) Deps, path []string, fd diagFinding) []table.Row {
	id := "finding/" + fd.Code
	title := fd.Title
	if !fd.Observed.IsZero() {
		title += " (observed " + fd.Observed.UTC().Format(time.RFC3339) + ")"
	}
	row := NewRowItem(id, []string{fd.Severity.String(), "", "", title}, append(slices.Clone(path), fd.Code), diagStyle(fd.Severity))
	row.details = strings.TrimSuffix(fd.Title+". "+fd.Detail, " ")
	text := findingText(fd)
	rows := []table.Row{diagText(row, fd.Title, text)}
	for _, r := range relatedRowsPrefixed(deps, depsFor, path, id+"/", diagRefs(fd.Links)) {
		if item, ok := r.(*RowItem); ok {
			// A cited object that cannot be opened: F3 shows the finding.
			r = diagText(item, fd.Title, text)
		}
		rows = append(rows, r)
	}
	for _, l := range fd.Logs {
		rows = append(rows, diagLogRow(deps, depsFor, path, id, l))
	}
	for _, extra := range []struct{ label, text string }{{"maybe", fd.Hint}, {"next", fd.Next}} {
		if extra.text == "" {
			continue
		}
		r := NewRowItem(id+"/"+extra.label, []string{extra.label, "", "", extra.text}, append(slices.Clone(path), extra.label), DimStyle())
		r.details = extra.text
		rows = append(rows, diagText(r, fd.Title, text))
	}
	return rows
}

// diagLogRow is a log row for the exact pod and container of a finding.
func diagLogRow(deps Deps, depsFor func(RelatedRef) Deps, path []string, findingID string, l diagLog) table.Row {
	logDeps := deps
	if depsFor != nil {
		logDeps = depsFor(RelatedRef{GVR: podGVR, Namespace: l.Spec.Namespace, Name: l.Spec.Pod})
	}
	id := findingID + "/logs/" + l.Spec.Container
	what := "current instance"
	if l.Spec.Previous {
		id += "/previous"
		what = "previous instance"
	}
	cells := []string{l.Label, "log", l.Spec.Namespace, fmt.Sprintf("pod %s, container %s, %s", l.Spec.Pod, l.Spec.Container, what)}
	item := NewContainerLogItem(logDeps, id, cells, append(slices.Clone(path), l.Label), l.Spec)
	item.RowItem.details = fmt.Sprintf("Logs of container %s of pod %s (%s)", l.Spec.Container, l.Spec.Pod, what)
	return item
}

func diagRefs(links []diagLink) []RelatedRef {
	refs := make([]RelatedRef, 0, len(links))
	for _, l := range links {
		refs = append(refs, RelatedRef{GVR: l.GVR, Namespace: l.Namespace, Name: l.Name, Relation: l.Evidence, Problem: l.Problem})
	}
	return refs
}
