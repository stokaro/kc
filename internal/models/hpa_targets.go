package models

import (
	"context"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"
)

// HPAsTargeting returns the HorizontalPodAutoscalers in namespace whose
// scaleTargetRef names the object of group kind gk called name, such as
// the Deployment the Scale dialog changes. It reads them as the HPA
// diagnosis does, through the per-type scope decision of related folders
// (ADR 0056): the shared cache when the user may list HPAs everywhere, a
// namespace cache when only there, and a Forbidden error without a request
// when not at all. It may wait on access reviews and the cache; call it
// off the UI goroutine.
func HPAsTargeting(ctx context.Context, deps Deps, gk schema.GroupKind, namespace, name string) ([]autoscalingv2.HorizontalPodAutoscaler, error) {
	unscoped, release := deps.unscoped()
	reader := newScopedReader(depsResolver(unscoped))
	reader.releases = append(reader.releases, release)
	defer reader.Close()
	ctrllog.FromContext(ctx).WithName("hpa").V(1).Info("list hpas for a scale target",
		"gvr", hpaGVR.String(), "namespace", namespace, "target", gk.String()+"/"+name)
	hpas, err := listTyped[autoscalingv2.HorizontalPodAutoscaler](ctx, reader, hpaGVR, namespace)
	if err != nil {
		return nil, err
	}
	var out []autoscalingv2.HorizontalPodAutoscaler
	for _, h := range hpas {
		ref := h.Spec.ScaleTargetRef
		gv, err := schema.ParseGroupVersion(ref.APIVersion)
		if err != nil || ref.Name != name || (schema.GroupKind{Group: gv.Group, Kind: ref.Kind}) != gk {
			continue
		}
		out = append(out, h)
	}
	return out, nil
}
