package models

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	schema "k8s.io/apimachinery/pkg/runtime/schema"

	table "github.com/stokaro/kc/internal/table"
)

// refusedErr is the error of a request to a server that refuses
// connections.
func refusedErr() error {
	return &url.Error{Op: "Get", URL: "https://10.0.0.1:6443/api/v1/pods", Err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}}
}

func TestStaleOfALiveFolder(t *testing.T) {
	forbidden := apierrors.NewForbidden(schema.GroupResource{Resource: "pods"}, "", errors.New("denied"))
	tests := []struct {
		name      string
		loads     []error // the result of each load; nil lists one row
		wantStale bool
	}{
		{name: "rows that are current", loads: []error{nil}},
		{name: "rows kept after an unreachable server", loads: []error{nil, refusedErr()}, wantStale: true},
		{name: "a server that answers again clears it", loads: []error{nil, refusedErr(), nil}},
		{name: "no rows to keep is a list problem, not stale", loads: []error{refusedErr()}},
		{name: "a refusal is no outage", loads: []error{nil, forbidden}},
		{name: "another failure is no outage", loads: []error{nil, errors.New("conversion failed")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var load atomic.Int32
			f, src := problemFolder(t, func(context.Context) ([]table.Row, error) {
				err := tt.loads[min(int(load.Add(1))-1, len(tt.loads)-1)]
				if err != nil {
					return nil, err
				}
				return oneRow("web-1"), nil
			})
			ctx := t.Context()
			for range tt.loads {
				src.MarkDirty()
				f.Len(ctx)
			}
			if n := int(load.Load()); n != len(tt.loads) {
				t.Fatalf("loads = %d, want %d", n, len(tt.loads))
			}
			since, err := f.Stale()
			if stale := !since.IsZero(); stale != tt.wantStale {
				t.Fatalf("Stale() = %v, %v; want stale %t", since, err, tt.wantStale)
			}
			if tt.wantStale && err == nil {
				t.Error("a stale folder does not say why")
			}
			if got := f.Len(ctx); tt.wantStale && got != 1 {
				t.Errorf("Len = %d, want the kept row", got)
			}
		})
	}
}

// A list that hangs until its timeout began to fail when it was sent, not
// when the timeout ended: the frame dates the outage by the first failing
// load's start.
func TestStaleSinceTheFailingLoadBegan(t *testing.T) {
	var load atomic.Int32
	var returned time.Time
	f, src := problemFolder(t, func(context.Context) ([]table.Row, error) {
		if load.Add(1) == 1 {
			return oneRow("web-1"), nil
		}
		time.Sleep(20 * time.Millisecond) // the request that gets no answer
		returned = time.Now()
		return nil, refusedErr()
	})
	ctx := t.Context()
	f.Len(ctx)
	sent := time.Now()
	src.MarkDirty()
	f.Len(ctx)
	since, _ := f.Stale()
	if since.Before(sent) || !since.Before(returned) {
		t.Fatalf("stale since %v, want the start of the failing load: after %v, before it returned at %v", since, sent, returned)
	}
}
