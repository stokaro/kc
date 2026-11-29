package cluster

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	toolscache "k8s.io/client-go/tools/cache"
)

// The informers of a cluster's cache keep the last error of their list or
// watch, which is how Info tells a refused list from a server that does
// not answer.
func TestInformerErrorKeepsTheLastListError(t *testing.T) {
	t.Parallel()
	refused := apierrors.NewForbidden(schema.GroupResource{Resource: "pods"}, "", errors.New("no"))
	var lists atomic.Int32
	lw := &toolscache.ListWatch{
		ListWithContextFunc: func(context.Context, metav1.ListOptions) (runtime.Object, error) {
			lists.Add(1)
			return nil, refused
		},
		WatchFuncWithContext: func(context.Context, metav1.ListOptions) (watch.Interface, error) {
			return watch.NewEmptyWatch(), nil
		},
	}
	inf := newErrorRecordingInformer(lw, &corev1.Pod{}, 0, toolscache.Indexers{})
	if err := InformerError(inf); err != nil {
		t.Fatalf("before the first list: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		inf.RunWithContext(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	deadline := time.Now().Add(10 * time.Second)
	for InformerError(inf) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("no error kept after %d lists", lists.Load())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := InformerError(inf); !apierrors.IsForbidden(err) {
		t.Errorf("InformerError = %v, want the refusal", err)
	}
	if inf.HasSynced() {
		t.Error("an informer whose list is refused synced")
	}
	// An informer kc's cluster did not build has no record.
	if err := InformerError(toolscache.NewSharedIndexInformer(lw, &corev1.Pod{}, 0, toolscache.Indexers{})); err != nil {
		t.Errorf("a plain informer: %v", err)
	}
}
