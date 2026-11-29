package cluster

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	toolscache "k8s.io/client-go/tools/cache"
)

// errorRecordingInformer is a shared informer that keeps the last error
// its reflector reported, so a reader can say why the informer has not
// synced: the server refused the list, rejected the credentials, or did
// not answer.
type errorRecordingInformer struct {
	toolscache.SharedIndexInformer

	mu   sync.Mutex
	last error
}

// newErrorRecordingInformer builds the informers of a cluster's cache. It is
// client-go's NewSharedIndexInformer, the default of controller-runtime,
// with a watch error handler that records the error. controller-runtime
// sets its own handler only when the cache options name one, and kc's do
// not.
func newErrorRecordingInformer(lw toolscache.ListerWatcher, obj runtime.Object, resync time.Duration, indexers toolscache.Indexers) toolscache.SharedIndexInformer {
	inf := &errorRecordingInformer{SharedIndexInformer: toolscache.NewSharedIndexInformer(lw, obj, resync, indexers)}
	// The informer has not started, so setting the handler cannot fail.
	_ = inf.SharedIndexInformer.SetWatchErrorHandlerWithContext(inf.watchError)
	return inf
}

// watchError logs err as client-go's default handler does and keeps it.
// A watch that ended normally or expired is no failure: the reflector
// lists again.
func (i *errorRecordingInformer) watchError(ctx context.Context, r *toolscache.Reflector, err error) {
	toolscache.DefaultWatchErrorHandler(ctx, r, err)
	if errors.Is(err, io.EOF) || apierrors.IsResourceExpired(err) || apierrors.IsGone(err) || ctx.Err() != nil {
		return
	}
	i.mu.Lock()
	i.last = err
	i.mu.Unlock()
}

func (i *errorRecordingInformer) lastError() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.last
}

// InformerError returns the last error the informer reported for a list
// or a watch, or nil when it reported none. The error stays after a later
// success, so it says why an informer has not synced, not whether a synced
// one is current. It reads memory only. An informer from a cache that kc's
// cluster did not build has no record: nil.
func InformerError(informer any) error {
	if i, ok := informer.(*errorRecordingInformer); ok {
		return i.lastError()
	}
	return nil
}
