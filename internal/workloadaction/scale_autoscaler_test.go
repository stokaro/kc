package workloadaction_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"

	"github.com/stokaro/kc/internal/workloadaction"
)

// Issue #382: Scale accepted 2 -> 2. The current count is refused in the
// value dialog, so the confirmation does not open.
func TestScaleRefusesTheCurrentCount(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		replicas int32
		want     string
	}{
		{replicas: 2, want: "web already has 2 replicas"},
		{replicas: 1, want: "web already has 1 replica"},
		{replicas: 0, want: "web already has 0 replicas"},
	} {
		env, _, _ := newEnv(t, deployment(tc.replicas))
		prepared, err := workloadaction.PrepareScale(t.Context(), env, ref(workloadaction.DeploymentsGVR, "web"))
		if err != nil {
			t.Fatalf("prepare: %v", err)
		}
		asker := prepared.(workloadaction.Asker)
		for _, value := range []string{asker.Question().Initial, " " + asker.Question().Initial + " "} {
			_, err := asker.Answer(value)
			if err == nil || err.Error() != tc.want {
				t.Errorf("Answer(%q) with %d replicas: err = %v, want %q", value, tc.replicas, err, tc.want)
			}
		}
		if _, err := asker.Answer("5"); err != nil {
			t.Errorf("Answer(5) with %d replicas: %v", tc.replicas, err)
		}
	}
}

func hpa(name string, minR *int32, maxR int32) autoscalingv2.HorizontalPodAutoscaler {
	return autoscalingv2.HorizontalPodAutoscaler{
		Name: name, Namespace: ns,
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{APIVersion: "apps/v1", Kind: "Deployment", Name: "web"},
			MinReplicas:    minR, MaxReplicas: maxR,
		},
	}
}

// Issue #382: the HPA note appeared for a Deployment no HPA targets. The
// confirmation names the HPAs the check found, says nothing when it found
// none, and warns that one may exist when the check was denied or did not
// finish.
func TestScaleNotesTheAutoscalersThatTargetIt(t *testing.T) {
	t.Parallel()
	denied := apierrors.NewForbidden(schema.GroupResource{Group: "autoscaling", Resource: "horizontalpodautoscalers"}, "", errors.New("no"))
	cases := []struct {
		name     string
		check    func(ctx context.Context) ([]autoscalingv2.HorizontalPodAutoscaler, error)
		noReader bool
		want     string
	}{
		{
			name:  "none targets it",
			check: func(context.Context) ([]autoscalingv2.HorizontalPodAutoscaler, error) { return nil, nil },
		},
		{
			name: "one targets it",
			check: func(context.Context) ([]autoscalingv2.HorizontalPodAutoscaler, error) {
				return []autoscalingv2.HorizontalPodAutoscaler{hpa("web-hpa", ptr.To[int32](2), 10)}, nil
			},
			want: "HorizontalPodAutoscaler web-hpa targets web (min 2, max 10) and may change the count again.",
		},
		{
			name: "one without minReplicas",
			check: func(context.Context) ([]autoscalingv2.HorizontalPodAutoscaler, error) {
				return []autoscalingv2.HorizontalPodAutoscaler{hpa("web-hpa", nil, 4)}, nil
			},
			want: "targets web (min 1, max 4)",
		},
		{
			name: "two target it",
			check: func(context.Context) ([]autoscalingv2.HorizontalPodAutoscaler, error) {
				return []autoscalingv2.HorizontalPodAutoscaler{hpa("a", nil, 4), hpa("b", nil, 6)}, nil
			},
			want: "HorizontalPodAutoscalers a, b target web and may change the count again.",
		},
		{
			name:  "denied",
			check: func(context.Context) ([]autoscalingv2.HorizontalPodAutoscaler, error) { return nil, denied },
			want:  "kc may not list HorizontalPodAutoscalers in shop; one that targets web may change the count again.",
		},
		{
			name: "failed",
			check: func(context.Context) ([]autoscalingv2.HorizontalPodAutoscaler, error) {
				return nil, errors.New("no kind is registered")
			},
			want: "kc could not check for a HorizontalPodAutoscaler (no kind is registered); one that targets web may change the count again.",
		},
		{
			name: "did not finish",
			check: func(ctx context.Context) ([]autoscalingv2.HorizontalPodAutoscaler, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
			want: "kc could not check for a HorizontalPodAutoscaler (it did not finish in time)",
		},
		{name: "no reader", noReader: true, want: "kc could not check for a HorizontalPodAutoscaler (not available here)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env, _, _ := newEnv(t, deployment(2))
			var (
				mu    sync.Mutex
				asked []workloadaction.Ref
			)
			if !tc.noReader {
				env.Autoscalers = func(ctx context.Context, r workloadaction.Ref) ([]autoscalingv2.HorizontalPodAutoscaler, error) {
					mu.Lock()
					asked = append(asked, r)
					mu.Unlock()
					return tc.check(ctx)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
			defer cancel()
			start := time.Now()
			prepared, err := workloadaction.PrepareScale(ctx, env, ref(workloadaction.DeploymentsGVR, "web"))
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Fatalf("prepare waited %s for the HPA check", d)
			}
			mu.Lock()
			got := append([]workloadaction.Ref(nil), asked...)
			mu.Unlock()
			if !tc.noReader && (len(got) != 1 || got[0] != ref(workloadaction.DeploymentsGVR, "web")) {
				t.Fatalf("the check asked for %v, want the Deployment web once", got)
			}
			change, err := prepared.(workloadaction.Asker).Answer("3")
			if err != nil {
				t.Fatalf("answer: %v", err)
			}
			text := notes(change.Confirmation())
			if tc.want == "" {
				if strings.Contains(text, "HorizontalPodAutoscaler") {
					t.Fatalf("notes mention an HPA though none targets web:\n%s", text)
				}
				return
			}
			if !strings.Contains(text, tc.want) {
				t.Fatalf("notes lack %q:\n%s", tc.want, text)
			}
		})
	}
}
