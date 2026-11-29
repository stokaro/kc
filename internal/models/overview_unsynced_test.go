package models

import (
	"crypto/x509"
	"errors"
	"net"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	crcache "sigs.k8s.io/controller-runtime/pkg/cache"
)

// Info said "the cache did not sync (no list or watch permission?)" for
// every informer that had not synced after the grace, also when the server
// did not answer. Now it says what is known: no answer since when, the
// credentials or the certificate, and a permission problem only when the
// server refused the list.
func TestUnsyncedReason(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 11, 29, 14, 0, 43, 0, time.Local)
	const noAnswer = "the API server has not answered since 14:00:43"
	dial := func(err error) error {
		return &url.Error{Op: "Get", URL: "https://10.0.0.1:6443/api/v1/pods?limit=500", Err: err}
	}
	tests := []struct {
		name string
		err  error
		want string // exact, or a prefix when wantPrefix
		pre  bool
	}{
		{name: "the first list is not answered", err: nil, want: noAnswer},
		{name: "503", err: apierrors.NewServiceUnavailable("the server is shutting down"), want: noAnswer},
		{name: "connection refused", err: dial(&net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}), want: noAnswer},
		{name: "credentials", err: apierrors.NewUnauthorized("Unauthorized"), want: "the API server rejected the credentials (401 Unauthorized)"},
		{name: "certificate", err: dial(x509.UnknownAuthorityError{}), want: "the certificate of 10.0.0.1:6443", pre: true},
		{
			name: "refused list",
			err:  apierrors.NewForbidden(schema.GroupResource{Resource: "nodes"}, "", errors.New(`User "alice" cannot list resource "nodes" in API group "" at the cluster scope`)),
			want: "not allowed to list nodes cluster-wide (user alice)",
		},
		{name: "another failure", err: errors.New("conversion webhook failed"), want: "conversion webhook failed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := unsyncedReason(tc.err, since)
			if tc.pre && !strings.HasPrefix(got, tc.want) || !tc.pre && got != tc.want {
				t.Errorf("unsyncedReason = %q, want %q", got, tc.want)
			}
			if strings.Contains(got, "permission?") {
				t.Errorf("unsyncedReason guesses permissions: %q", got)
			}
		})
	}
}

// unsyncedInformer is an informer that never syncs; only HasSynced is
// called on it.
type unsyncedInformer struct{ crcache.Informer }

func (unsyncedInformer) HasSynced() bool { return false }

// An owner kind (a custom workload) whose informer has not synced says the
// same as the overview's own kinds.
func TestOwnerWatchSaysWhyAKindHasNotSynced(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 29, 14, 1, 30, 0, time.Local)
	started := now.Add(-overviewSyncGrace - time.Second)
	w := &ownerWatch{
		now: func() time.Time { return now },
		kinds: map[schema.GroupKind]*watchedOwner{
			{Group: "argoproj.io", Kind: "Rollout"}: {
				ownerKind: ownerKind{gk: schema.GroupKind{Group: "argoproj.io", Kind: "Rollout"}, gvr: ovRolloutsGVR, namespaced: true},
				inf:       unsyncedInformer{},
				at:        started,
			},
		},
	}
	in := &overviewInput{missing: make(map[schema.GroupVersionResource]string)}
	if pending := w.read(t.Context(), in); pending {
		t.Fatal("a kind past its grace is still pending")
	}
	want := "the API server has not answered since " + started.Format(time.TimeOnly)
	if got := in.missing[ovRolloutsGVR]; got != want {
		t.Errorf("rollouts: %q, want %q", got, want)
	}
}
