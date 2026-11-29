# 0378. Entering a list does not wait for access reviews

- Status: Proposed
- Date: 2026-11-29
- Issue: #378 (the access reviews that
  [0378](0378-loop-never-waits-on-discovery.md) lists under "What still
  runs on the UI goroutine")
- Amends: [0378](0378-loop-never-waits-on-discovery.md), the first item of
  "What still runs on the UI goroutine"

## Context

A list of a namespaced type in a namespace reads from the shared cache
when the user may list and watch the type in all namespaces, and from a
namespace cache when the user may do so only in that namespace
([0056](0056-namespace-scoped-access.md)). The constructor of the list,
`NewNamespacedObjectsFolder`, decided this with `resolveListScope`, which
sends SelfSubjectAccessReviews and waits for them, up to 10 s. The
constructor runs on the UI goroutine when the user enters the list, and
so does the constructor of an object's Events. Against a server that
accepts connections and does not answer the reviews, entering a list froze
kc for those 10 s, once per type and cluster.

The decision cannot simply move into the list's load: the folder's
`Deps` name the cluster whose cache it reads, its watch and row source are
built on that cluster, and other code reads `Deps` from the folder.
Swapping them after the reviews answer would need a lock around every
reader of `Deps` and a restart of a watch that may already run.

## Decision

1. **The constructor decides from the answers the cluster already has.**
   `ListWatchAccess` gains `KnownAllNamespaces` and `KnownInNamespace`,
   which read the kept answers and never send a request. `listScopeNow`
   uses them with the same rule as `resolveListScope`
   (`chooseListScope`). The list constructors call it, so entering a list
   reads memory only.

2. **A question nobody has answered yet counts as unknown.** That is the
   rule for a failed review already: in a namespace it picks the namespace
   cache, which serves every user who may read the namespace, admins
   included. The list shows "Reading…" and then its rows as for any load.

3. **The missing reviews run in the background.** When the decision
   needed an answer that was not there, `listScopeNow` starts the reviews
   on a goroutine. It ends when they answer, after `listScopeTimeout`
   (10 s), or when the context of the folder's `Deps` ends; a connection
   closed meanwhile leaves it running until one of those. Concurrent
   requests for the same question share one review (singleflight). The
   answers are kept on the cluster, as before, so the next list of the
   type decides from them.

4. **A list keeps the decision it was built with.** The answer of a
   background review changes no folder; it changes only what the next
   list decides. So there is no UI state for a late answer to overwrite,
   and nothing to reject after the selection, mode or connection changed:
   the answers belong to the cluster of the connection that asked, and a
   new connection has its own cluster and answers.

Code that already runs off the UI goroutine (counts of a namespace's
types, related objects, Helm releases, node actions, set compare) still
calls `resolveListScope` and waits for the reviews. Those calls also fill
the kept answers: the counts of a namespace's types usually answer before
the user enters one of them, and an admin's first review (may list and
watch everything) answers every type.

## Alternatives considered

- **Decide in the list's load and replace the folder's `Deps`.** Needs a
  lock on every reader of `Deps` and a restart of a running watch; see
  Context.
- **Load the list in a command and send the folder in a message.** Every
  path that enters a list (Enter, `cd`, `get`, links, startup intents,
  history) would wait for a message and handle a stale one. The list
  would also show nothing, not "Reading…", until the reviews answer.
- **Shorten the timeout.** A shorter freeze is still a freeze, and a slow
  but healthy server would get the namespace cache more often.
- **Ask the reviews when the connection starts.** Saves the first wait
  for admins only, and the questions per type and namespace are not known
  at that time.

## Consequences

- An admin who enters a list before any review answered reads it from a
  namespace cache. It shows the same rows; it costs one more informer
  until the list is closed and the pool's TTL ends. Later lists of the
  type use the shared cache.
- A user whose access is unknown because the reviews failed or are slow
  gets the namespace cache as before; only the wait is gone.
- Test: `TestEnteringANamespacedTypeDoesNotWaitForAccessReviews` holds
  every SelfSubjectAccessReview at a proxy in front of envtest. Entering a
  config map list and an object's Events must return within a second, the
  list must show its rows from a namespace cache, and after the reviews
  answer the next list must read the shared cache without taking another
  namespace cache. The panel-context tests check that a row comes from
  the panel's own cluster; they now ask the review before they enter a
  type, as the type list's counts do in use.
