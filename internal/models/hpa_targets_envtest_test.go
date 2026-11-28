package models

import (
	"context"
	"slices"
	"testing"
	"time"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"

	kccluster "github.com/stokaro/kc/internal/cluster"
	kctesting "github.com/stokaro/kc/internal/testing"
	"github.com/stokaro/kc/internal/testing/kcenvtest"
	"github.com/stokaro/kc/pkg/appconfig"
)

var deploymentGK = schema.GroupKind{Group: "apps", Kind: "Deployment"}

// createHPAs adds three HPAs to namespace: one for the Deployment web, one
// for another Deployment and one for a StatefulSet also called web.
func createHPAs(t *testing.T, cl *kccluster.Cluster, namespace string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for name, target := range map[string]autoscalingv2.CrossVersionObjectReference{
		"web":     {APIVersion: "apps/v1", Kind: "Deployment", Name: "web"},
		"api":     {APIVersion: "apps/v1", Kind: "Deployment", Name: "api"},
		"web-sts": {APIVersion: "apps/v1", Kind: "StatefulSet", Name: "web"},
	} {
		h := &autoscalingv2.HorizontalPodAutoscaler{
			Name: name, Namespace: namespace,
			Spec: autoscalingv2.HorizontalPodAutoscalerSpec{ScaleTargetRef: target, MinReplicas: ptr.To[int32](2), MaxReplicas: 10},
		}
		if err := cl.GetClient().Create(ctx, h); err != nil {
			t.Fatalf("create hpa %s/%s: %v", namespace, name, err)
		}
	}
}

func hpaNames(hpas []autoscalingv2.HorizontalPodAutoscaler) []string {
	var out []string
	for _, h := range hpas {
		out = append(out, h.Name)
	}
	slices.Sort(out)
	return out
}

// The Scale dialog notes an HPA only when one targets the workload (#382):
// the lookup matches the group, kind and name of scaleTargetRef.
func TestHPAsTargetingMatchesTheScaleTarget(t *testing.T) {
	kcenvtest.Require(t, testCfg)
	admin, err := kccluster.New(testCfg)
	if err != nil {
		t.Fatalf("admin cluster: %v", err)
	}
	kctesting.RunInBackground(t, "admin", admin.Start)
	t.Cleanup(admin.Stop)
	ns := kctesting.UniqueName("hpa-targets")
	createNamespace(t, admin, ns)
	createHPAs(t, admin, ns)
	deps := Deps{Cl: admin, Ctx: t.Context(), CtxName: "envtest", AppConfig: appconfig.Default()}

	for _, tc := range []struct {
		gk   schema.GroupKind
		name string
		want []string
	}{
		{gk: deploymentGK, name: "web", want: []string{"web"}},
		{gk: schema.GroupKind{Group: "apps", Kind: "StatefulSet"}, name: "web", want: []string{"web-sts"}},
		{gk: deploymentGK, name: "shop", want: nil},
	} {
		var got []string
		kctesting.Eventually(t, 10*time.Second, 100*time.Millisecond, func() bool {
			hpas, err := HPAsTargeting(t.Context(), deps, tc.gk, ns, tc.name)
			if err != nil {
				t.Logf("lookup %s %s: %v", tc.gk, tc.name, err)
				return false
			}
			got = hpaNames(hpas)
			return slices.Equal(got, tc.want)
		}, "HPAs targeting "+tc.gk.String()+"/"+tc.name)
	}
}

// A user who may list HPAs only in the namespace reads them through a
// namespace cache, which the lookup gives back; one who may not list them
// gets a Forbidden error without any cache.
func TestHPAsTargetingFollowsRBAC(t *testing.T) {
	kcenvtest.Require(t, testCfg)
	t.Run("namespace only", func(t *testing.T) {
		ns, user := kctesting.UniqueName("hpa-ns"), kctesting.UniqueName("hpa-ns-user")
		e := newNamespaceUserEnv(t, user, ns)
		grantHPAsInNamespace(t, e.admin, ns, user)
		createHPAs(t, e.admin, ns)
		var got []string
		kctesting.Eventually(t, 10*time.Second, 100*time.Millisecond, func() bool {
			hpas, err := HPAsTargeting(t.Context(), e.deps, deploymentGK, ns, "web")
			if err != nil {
				t.Logf("lookup: %v", err)
				return false
			}
			got = hpaNames(hpas)
			return slices.Equal(got, []string{"web"})
		}, "the HPA of web through the namespace cache")
		if holds := e.openHolds(); len(holds) != 0 {
			t.Fatalf("the lookup kept namespace caches: %v", holds)
		}
	})
	t.Run("denied", func(t *testing.T) {
		ns, user := kctesting.UniqueName("hpa-denied"), kctesting.UniqueName("hpa-denied-user")
		e := newNamespaceUserEnv(t, user, ns)
		createHPAs(t, e.admin, ns)
		_, err := HPAsTargeting(t.Context(), e.deps, deploymentGK, ns, "web")
		if !apierrors.IsForbidden(err) {
			t.Fatalf("lookup without HPA access: err = %v, want Forbidden", err)
		}
		if holds := e.openHolds(); len(holds) != 0 {
			t.Fatalf("a denied lookup acquired caches: %v", holds)
		}
	})
}

func grantHPAsInNamespace(t *testing.T, cl *kccluster.Cluster, namespace, user string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	role := &rbacv1.Role{
		Name: "hpa-reader", Namespace: namespace,
		Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{"autoscaling"}, Resources: []string{"horizontalpodautoscalers"}, Verbs: []string{"get", "list", "watch"}},
		},
	}
	if err := cl.GetClient().Create(ctx, role); err != nil {
		t.Fatalf("create role in %s: %v", namespace, err)
	}
	binding := &rbacv1.RoleBinding{
		Name: "hpa-reader", Namespace: namespace,
		RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: role.Name},
		Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, Name: user}},
	}
	if err := cl.GetClient().Create(ctx, binding); err != nil {
		t.Fatalf("create rolebinding in %s: %v", namespace, err)
	}
	kctesting.WaitForAccess(t, cl.GetClient(), user, namespace, "autoscaling", "horizontalpodautoscalers", "list", "watch")
}
