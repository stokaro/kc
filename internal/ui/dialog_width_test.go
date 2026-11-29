package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/stokaro/kc/internal/models"
	"github.com/stokaro/kc/internal/workloadaction"
	"github.com/stokaro/kc/tui/dialog"
)

// windowText is the text inside the frame of the open dialog, one string
// per content row, read from the whole rendered screen.
func windowText(t *testing.T, a *App) []string {
	t.Helper()
	screen := strings.Split(dialogScreen(t, a), "\n")
	m := a.screen.Modals().Active()
	if m == nil {
		t.Fatal("no windowed dialog open")
	}
	if _, windowed := m.WindowPosition(); !windowed {
		t.Fatal("no windowed dialog open")
	}
	w := m.Drawn()
	var rows []string
	for y := w.Y + 1; y < w.Y+w.Height-1 && y < len(screen); y++ {
		rows = append(rows, ansi.Cut(screen[y], w.X+1, w.X+w.Width-1))
	}
	return rows
}

// words joins rows into one line of words, so text that wraps reads as it
// would on one line.
func words(rows []string) string { return strings.Join(strings.Fields(strings.Join(rows, " ")), " ") }

// scaleChangeFor prepares a real Scale of the Deployment web in shop with
// replicas, as the row's Enter does. Its kubectl command names the context
// kind-dev.
func scaleChangeFor(t *testing.T, replicas int32, hpas ...autoscalingv2.HorizontalPodAutoscaler) workloadaction.Change {
	t.Helper()
	return scaleChangeWith(t, "kubectl --context kind-dev", replicas, hpas...)
}

// scaleChangeWith is scaleChangeFor with a kubectl command that starts
// with kubectl.
func scaleChangeWith(t *testing.T, kubectl string, replicas int32, hpas ...autoscalingv2.HorizontalPodAutoscaler) workloadaction.Change {
	t.Helper()
	dep := &appsv1.Deployment{
		Name: "web", Namespace: "shop",
		Spec: appsv1.DeploymentSpec{
			Replicas: new(replicas),
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}},
		},
	}
	env := workloadaction.Env{
		Client:  fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(dep).Build(),
		Context: "kind-dev",
		Kubectl: func(args ...string) string { return kubectl + " " + strings.Join(args, " ") },
		Autoscalers: func(context.Context, workloadaction.Ref) ([]autoscalingv2.HorizontalPodAutoscaler, error) {
			return hpas, nil
		},
	}
	change, err := workloadaction.PrepareScale(t.Context(), env, workloadaction.Ref{GVR: workloadaction.DeploymentsGVR, Namespace: "shop", Name: "web"})
	if err != nil {
		t.Fatalf("prepare scale: %v", err)
	}
	return change
}

// Issue #382: at 80x24 the Scale confirmation sat in the 40-column panel
// and lost the end of its notes and of the kubectl command; typing 3 into
// the prefilled 2 asked for 23.
func TestScaleConfirmationShowsTheWholeCommandAt80x24(t *testing.T) {
	t.Parallel()
	for _, panel := range []int{0, 1} {
		t.Run(fmt.Sprintf("panel %d", panel), func(t *testing.T) {
			t.Parallel()
			a := newTransferApp(t)
			a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			a.screen.SetFocus(panel)
			deliver(t, a, []tea.Msg{workloadStepMsg{change: scaleChangeFor(t, 2), ask: true, kubeContext: "kind-dev"}})
			input := words(windowText(t, a))
			if !strings.Contains(input, "Replicas for web: 2") {
				t.Fatalf("the value dialog does not offer the current count:\n%s", input)
			}
			if content := viewString(a.screen.Modals().Active().Content().(interface{ View() tea.View }).View()); !strings.Contains(content, dialog.Normal().Mark.Render("2")) {
				t.Fatalf("the prefilled count is not drawn selected: %q", content)
			}

			deliver(t, a, pressDialog(t, a, keyText("3"), keyEnter))
			if top := a.screen.Modals().TopName(); top != workloadConfirmModal {
				t.Fatalf("dialog on top = %q, want the Scale confirmation", top)
			}
			rows := windowText(t, a)
			text := words(rows)
			for _, want := range []string{
				"Replicas: 2 -> 3",
				"kubectl --context kind-dev scale deployments.apps/web --replicas=3 -n shop",
				"[ Scale ] [< Cancel >]",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("the confirmation does not show %q:\n%s", want, strings.Join(rows, "\n"))
				}
			}
			if strings.Contains(text, "HorizontalPodAutoscaler") {
				t.Errorf("an HPA note though no HPA targets web:\n%s", strings.Join(rows, "\n"))
			}
			if m := a.screen.Modals().Active(); m.Drawn().Width <= a.screenWidth()/2-2 {
				t.Errorf("the confirmation is %d columns wide, no wider than its panel", m.Drawn().Width)
			}
		})
	}
	// A command that fits the screen is not wrapped: the dialog grows to
	// its width.
	t.Run("one line", func(t *testing.T) {
		t.Parallel()
		a := newTransferApp(t)
		a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		deliver(t, a, []tea.Msg{workloadStepMsg{change: scaleChangeWith(t, "kubectl", 2), ask: true, kubeContext: "kind-dev"}})
		deliver(t, a, pressDialog(t, a, keyText("3"), keyEnter))
		rows := windowText(t, a)
		const cmd = "kubectl scale deployments.apps/web --replicas=3 -n shop"
		for _, r := range rows {
			if strings.Contains(r, cmd) {
				return
			}
		}
		t.Fatalf("no row shows %q whole:\n%s", cmd, strings.Join(rows, "\n"))
	})
}

// Issue #382: Enter on the unchanged count opened a 2 -> 2 confirmation.
// The value dialog now says so and stays open.
func TestScaleToTheCurrentCountDoesNotConfirm(t *testing.T) {
	t.Parallel()
	a := newTransferApp(t)
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	deliver(t, a, []tea.Msg{workloadStepMsg{change: scaleChangeFor(t, 2), ask: true, kubeContext: "kind-dev"}})
	deliver(t, a, pressDialog(t, a, keyEnter))
	if top := a.screen.Modals().TopName(); top != workloadInputModal {
		t.Fatalf("dialog on top = %q, want the value dialog to stay", top)
	}
	if text := words(windowText(t, a)); !strings.Contains(text, "web already has 2 replicas") {
		t.Fatalf("the value dialog does not say the count is unchanged:\n%s", text)
	}
}

// The HPA note names the HPA that targets the workload.
func TestScaleConfirmationNamesTheHPA(t *testing.T) {
	t.Parallel()
	a := newTransferApp(t)
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	h := autoscalingv2.HorizontalPodAutoscaler{Name: "web-hpa", Namespace: "shop", Spec: autoscalingv2.HorizontalPodAutoscalerSpec{MinReplicas: new(int32(2)), MaxReplicas: 10}}
	deliver(t, a, []tea.Msg{workloadStepMsg{change: scaleChangeFor(t, 2, h), ask: true, kubeContext: "kind-dev"}})
	deliver(t, a, pressDialog(t, a, keyText("5"), keyEnter))
	if text := words(windowText(t, a)); !strings.Contains(text, "HorizontalPodAutoscaler web-hpa targets web (min 2, max 10) and may change the count again.") {
		t.Fatalf("the confirmation does not name the HPA:\n%s", text)
	}
}

// Issue #382: at 120x36 the port forward dialog cut its command to
// "kubectl port-forward -n shop pod" and its hint to "... the containe".
// Both wrap now, and the window follows the command as the ports change.
func TestPortForwardDialogWrapsItsHintAndCommand(t *testing.T) {
	t.Parallel()
	plan := &models.PortForwardPlan{
		Target:  models.PortForwardTarget{Namespace: "shop", Kind: "pod", Name: "web-5d8f7c9b6-abcde"},
		Address: "127.0.0.1",
	}
	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()
			a := newTransferApp(t)
			a.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			a.showPortForwardDialog(plan)
			text := words(windowText(t, a))
			for _, want := range []string{
				"No container ports are declared; any port the container listens on works.",
				plan.Command(""),
				"[< Forward >] [ Cancel ]",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("the dialog does not show %q:\n%s", want, strings.Join(windowText(t, a), "\n"))
				}
			}
			// A long value makes the command wrap to more lines; the window
			// grows with it and keeps its buttons.
			value := strings.Repeat("1", 40) + ":80"
			for _, r := range value {
				a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
			rows := windowText(t, a)
			text = words(rows)
			for _, want := range []string{plan.Command(value), "[< Forward >] [ Cancel ]"} {
				if !strings.Contains(text, want) {
					t.Errorf("after typing, the dialog does not show %q:\n%s", want, strings.Join(rows, "\n"))
				}
			}
		})
	}
}

// Issue #382: at 120x36 the filter dialog's hint ended at "-l app=web,
// -n a".
func TestFilterDialogWrapsItsHint(t *testing.T) {
	t.Parallel()
	for _, panel := range []int{0, 1} {
		t.Run(fmt.Sprintf("panel %d", panel), func(t *testing.T) {
			t.Parallel()
			a := newTransferApp(t)
			a.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
			model := NewRowFilterModel(panel, "app=web")
			modal := NewModal("Filter", model)
			a.screen.Modals().Register(rowFilterModal, modal)
			a.configureModalWindow(modal, panel, "", 50, 7)
			a.showModal(rowFilterModal)
			rows := windowText(t, a)
			if text := words(rows); !strings.Contains(text, rowFilterHint) || !strings.Contains(text, "[< OK >] [ Cancel ]") {
				t.Fatalf("the filter dialog does not show its whole hint and buttons:\n%s", strings.Join(rows, "\n"))
			}
		})
	}
}
