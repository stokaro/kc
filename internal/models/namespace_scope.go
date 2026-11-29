package models

import (
	"context"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"
)

// listScope says which informer cache may serve a list of one resource type
// in one namespace scope. See docs/adr/0056-namespace-scoped-access.md.
type listScope int

const (
	// scopeShared uses the shared cache of the context: the user may list
	// and watch the type in all namespaces.
	scopeShared listScope = iota
	// scopeNamespace uses a cache limited to the namespace: the user may not
	// list the type cluster-wide, so a shared informer would never sync.
	scopeNamespace
	// scopeDenied means no informer can serve it: the user may not list and
	// watch the type where the folder looks.
	scopeDenied
)

func (s listScope) String() string {
	switch s {
	case scopeShared:
		return "shared"
	case scopeNamespace:
		return "namespace"
	default:
		return "denied"
	}
}

// access is the answer to one "may the user list and watch this?" review.
type access int

const (
	// accessUnknown: the review failed or was not asked. It is no denial.
	accessUnknown access = iota
	accessAllowed
	accessDenied
)

func accessOf(allowed bool, err error) access {
	switch {
	case err != nil:
		return accessUnknown
	case allowed:
		return accessAllowed
	default:
		return accessDenied
	}
}

// chooseListScope decides the cache for a list in namespace (AllNamespaces
// for all, and for cluster-scoped types). all answers "may the user list
// and watch the type in all namespaces?", inNamespace the same question for
// namespace; inNamespace is only asked when all is not allowed.
//
// An unknown answer is no denial. In a namespace the namespace cache works
// for every user who may read there, so it is the safe choice; without a
// namespace the shared cache is the only choice and the API server decides.
func chooseListScope(namespace string, all, inNamespace access) listScope {
	switch {
	case all == accessAllowed:
		return scopeShared
	case namespace == AllNamespaces && all == accessDenied:
		return scopeDenied
	case namespace == AllNamespaces:
		return scopeShared
	case inNamespace == accessDenied:
		return scopeDenied
	default:
		return scopeNamespace
	}
}

// listScopeTimeout bounds the access reviews behind one decision.
const listScopeTimeout = 10 * time.Second

// resolveListScope returns the Deps whose cluster may list and watch gvr in
// namespace, the decision, and a release for a namespace cache it acquired.
// release is never nil. The answers come from SelfSubjectAccessReviews,
// cached per cluster, so only the first call for a type does network work.
// It waits for those reviews: the UI goroutine calls listScopeNow instead.
func (d Deps) resolveListScope(gvr schema.GroupVersionResource, namespace string) (Deps, listScope, func()) {
	if d.Cl == nil {
		return d, scopeShared, noRelease
	}
	all, inNamespace := d.reviewListAccess(gvr, namespace)
	return d.withListScope(gvr, namespace, chooseListScope(namespace, all, inNamespace))
}

// listScopeNow decides like resolveListScope, from the answers the cluster
// already keeps, and never waits for the API server, so the UI goroutine
// calls it when a list is entered. A question no review has answered yet
// counts as unknown, as a failed review does: in a namespace that picks
// the namespace cache, which serves every user who may read there. The
// missing reviews run in the background, so the next list of the type
// decides from their answers. The list built from this decision keeps it
// (ADR 0378-access-reviews-off-the-loop).
func (d Deps) listScopeNow(gvr schema.GroupVersionResource, namespace string) (Deps, listScope, func()) {
	if d.Cl == nil {
		return d, scopeShared, noRelease
	}
	all, inNamespace, complete := d.knownListAccess(gvr, namespace)
	if !complete {
		// The goroutine ends with the reviews, within listScopeTimeout or
		// when d.Ctx ends; the cluster keeps what they answer. Entries
		// while it runs share its requests (singleflight in the cluster).
		go d.reviewListAccess(gvr, namespace)
	}
	return d.withListScope(gvr, namespace, chooseListScope(namespace, all, inNamespace))
}

// reviewListAccess asks the access reviews behind a scope decision: may
// the user list and watch gvr in all namespaces, and when not, in
// namespace. It sends requests, bounded by listScopeTimeout; a failed
// review is unknown, not a denial.
func (d Deps) reviewListAccess(gvr schema.GroupVersionResource, namespace string) (all, inNamespace access) {
	ctx, cancel := context.WithTimeout(d.Ctx, listScopeTimeout)
	defer cancel()
	log := ctrllog.FromContext(d.Ctx).WithValues("gvr", gvr.String(), "namespace", namespace)
	ok, err := d.Cl.CanListWatchAllNamespaces(ctx, gvr)
	if err != nil {
		log.Info("access review failed; treating as unknown", "error", err.Error())
	}
	all, inNamespace = accessOf(ok, err), accessUnknown
	if all != accessAllowed && namespace != AllNamespaces {
		ok, err := d.Cl.CanListWatchInNamespace(ctx, gvr, namespace)
		if err != nil {
			log.Info("access review failed; treating as unknown", "error", err.Error())
		}
		inNamespace = accessOf(ok, err)
	}
	return all, inNamespace
}

// knownListAccess is reviewListAccess from the answers the cluster keeps.
// complete is false when the decision needs an answer no review has given.
func (d Deps) knownListAccess(gvr schema.GroupVersionResource, namespace string) (all, inNamespace access, complete bool) {
	all, inNamespace, complete = accessUnknown, accessUnknown, true
	if ok, known := d.Cl.KnownListWatchAllNamespaces(gvr); known {
		all = accessOf(ok, nil)
	} else {
		complete = false
	}
	if all != accessAllowed && namespace != AllNamespaces {
		if ok, known := d.Cl.KnownListWatchInNamespace(gvr, namespace); known {
			inNamespace = accessOf(ok, nil)
		} else {
			complete = false
		}
	}
	return all, inNamespace, complete
}

// withListScope returns the Deps for scope: a namespace cache from the pool
// for scopeNamespace, d otherwise; and the release of that cache.
func (d Deps) withListScope(gvr schema.GroupVersionResource, namespace string, scope listScope) (Deps, listScope, func()) {
	if scope != scopeShared {
		ctrllog.FromContext(d.Ctx).V(1).Info("list scope decided", "gvr", gvr.String(), "namespace", namespace, "scope", scope.String())
	}
	if scope != scopeNamespace {
		return d, scope, noRelease
	}
	// The pool's lease keeps the namespace cluster running until release.
	scoped, release := d.ForNamespace(namespace)
	return scoped, scope, release
}
