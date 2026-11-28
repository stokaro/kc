package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/stokaro/kc/internal/models"
	kctesting "github.com/stokaro/kc/internal/testing"
)

// TestDiagnosisF3ShowsTheWholeFindingEnvtest: in the /diagnosis of a pod
// that cannot pull its image, F3 on the finding opens the viewer with the
// whole of it, wrapped: the kubelet's message and the event's, which the
// Evidence column and the status line cut. Enter on the next row opens the
// same text; F3 on the cited pod still shows its YAML.
func TestDiagnosisF3ShowsTheWholeFindingEnvtest(t *testing.T) {
	app, cl := setupAppWithCluster(t)
	ns := kctesting.UniqueName("diag-view")
	t.Cleanup(createNamespace(t, cl, ns))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	c := cl.GetClient()

	const image = "registry.example.com/batch/report:does-not-exist"
	pullMsg := `Back-off pulling image "` + image + `": rpc error: code = NotFound desc = failed to pull and unpack image: manifest unknown`
	eventMsg := `Failed to pull image "` + image + `": failed to resolve reference "` + image + `": not found`
	pod := &corev1.Pod{
		Namespace: ns, Name: "report-1",
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: image}}},
	}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatalf("create pod: %v", err)
	}
	pod.Status = corev1.PodStatus{Phase: corev1.PodPending, ContainerStatuses: []corev1.ContainerStatus{{
		Name: "app", Image: image,
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff", Message: pullMsg}},
	}}}
	if err := c.Status().Update(ctx, pod); err != nil {
		t.Fatalf("pod status: %v", err)
	}
	now := metav1.Now()
	if err := c.Create(ctx, &corev1.Event{
		Namespace: ns, Name: "report-1.pull",
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", APIVersion: "v1", Namespace: ns, Name: pod.Name, UID: pod.UID, FieldPath: "spec.containers{app}"},
		Type:           corev1.EventTypeWarning, Reason: "Failed", Message: eventMsg,
		FirstTimestamp: now, LastTimestamp: now, Count: 1,
	}); err != nil {
		t.Fatalf("create event: %v", err)
	}

	// The pod's /diagnosis, entered as Enter on its /diagnosis row does.
	deps := app.connDeps(app.ownConn(0), app.cfg)
	ctor, ok := models.ChildFor(schema.GroupVersionResource{Version: "v1", Resource: "pods"})
	if !ok {
		t.Fatal("pods have no child folder")
	}
	podFolder := ctor(deps, ns, pod.Name, []string{"pods", pod.Name})
	diagRow := waitRow(t, podFolder, ns+"/"+pod.Name+"/diagnosis")
	folder, err := diagRow.(models.Enterable).Enter()
	if err != nil {
		t.Fatalf("enter /diagnosis: %v", err)
	}
	if cl, ok := folder.(interface{ Close() }); ok {
		t.Cleanup(cl.Close)
	}
	finding := "finding/image/" + pod.Name + "/app"
	waitRow(t, folder, finding)

	_, _ = app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	app.activePanel = 0
	app.leftPanel.UseFolder(ctx, true)
	app.leftPanel.SetFolder(ctx, folder, true)
	app.leftPanel.RefreshFolder(ctx)
	app.installFolderNavHandlers()

	viewOn := func(id string, key tea.KeyPressMsg) (text string, wrapped bool) {
		t.Helper()
		app.leftPanel.SelectByRowID(ctx, id)
		if got := app.leftPanel.currentSelectionID(ctx); got != id {
			t.Fatalf("selection = %q, want %q", got, id)
		}
		_, _ = app.Update(key)
		if !app.modalManager.IsModalVisible() {
			t.Fatalf("%s on %q opened no viewer", key.String(), id)
		}
		view, ok := app.modalManager.GetActiveModal().content.(*TextViewer)
		if !ok {
			t.Fatalf("the viewer is %T, want *TextViewer", app.modalManager.GetActiveModal().content)
		}
		text, wrapped = strings.Join(view.inner.RawLines(), "\n"), view.inner.WrapMode()
		app.hideModal()
		return text, wrapped
	}
	f3 := tea.KeyPressMsg{Code: tea.KeyF3}
	for _, tc := range []struct {
		id  string
		key tea.KeyPressMsg
	}{{finding, f3}, {finding + "/next", tea.KeyPressMsg{Code: tea.KeyEnter}}} {
		text, wrapped := viewOn(tc.id, tc.key)
		if !wrapped {
			t.Errorf("the viewer of %q does not wrap the text", tc.id)
		}
		for _, want := range []string{
			"error: Container app of pod report-1 cannot pull its image: ImagePullBackOff",
			pullMsg,
			"- pods " + ns + "/report-1: ",
			eventMsg,
			"Next: Check the image name and tag (" + image + ")",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("the viewer of %q lacks %q:\n%s", tc.id, want, text)
			}
		}
	}
	podYAML, _ := viewOn(finding+"/v1/pods/"+ns+"/report-1", f3)
	if !strings.Contains(podYAML, "kind: Pod") || !strings.Contains(podYAML, "name: report-1") {
		t.Errorf("F3 on the cited pod does not show its YAML:\n%s", podYAML)
	}
}

// waitRow waits until folder lists row id and returns it.
func waitRow(t *testing.T, folder models.Folder, id string) models.Item {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		folder.Len(t.Context())
		if _, row, ok := folder.Find(t.Context(), id); ok {
			if item, ok := row.(models.Item); ok {
				return item
			}
		}
		if time.Now().After(deadline) {
			var ids []string
			for _, r := range folder.Lines(t.Context(), 0, folder.Len(t.Context())) {
				rid, _, _, _ := r.Columns()
				ids = append(ids, rid)
			}
			t.Fatalf("row %q never appeared; rows: %q", id, ids)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
