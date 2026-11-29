# 0380. Info says why a cache has not synced

- Status: Proposed
- Date: 2026-11-29
- Issue: #380 (Info and the dashboard during an outage; the lists, the
  frame, the message log and port forwards have their own 0380 records)

## Context

The overview engine behind Info and the dashboard gives each informer 30
s to sync (`overviewSyncGrace`). After that, a kind whose informer had
not synced read "the cache did not sync (no list or watch permission?)",
and the rows that need it showed that reason. The text dates from before
ADR [0182](0182-overview-with-namespace-access.md): then, a user without
cluster-wide access was the usual cause. Since 0182 the overview asks
access reviews first and does not start informers that would be refused,
so the guess is left for the other causes, and it is wrong for them.

Against envtest behind a proxy (`kctesting.StallProxy`), the guess shows
when discovery answers and the lists do not: the server answers lists
with 503, or holds them. On a kind cluster it shows when etcd stops: the
API server keeps answering discovery and access reviews from memory, and
its lists wait for etcd. Info opened then read "nodes: the cache did not
sync (no list or watch permission?)". An outage that starts between the
discovery read and the first sync, or an owner kind (a custom workload)
met during one, gets the same text. When every request fails, the
informer cannot start, and Info already says "cannot reach …" from the
start error.

The informer knows why its list failed: client-go passes every list and
watch error to the informer's watch error handler. kc did not keep it.

## Decision

1. **The informers of a kc cluster keep their last error.** `cluster.New`
   gives controller-runtime's cache a `NewInformer` that builds client-go's
   shared informer, the default, with a watch error handler that logs as
   the default handler does and keeps the error. A watch that ended
   normally or expired is no failure. `cluster.InformerError(informer)`
   returns the kept error; it reads memory only. An informer of another
   cache returns nil.

2. **Info says what is known.** After the grace, a kind whose informer has
   not synced reads:
   - "the API server has not answered since 14:00:43" when the informer
     reported no error (its first list is still waiting) or an error
     kubeerr counts as unreachable (a refused connection, a timeout, a
     dropped connection, 503). The time is when the informer started, in
     local time: nothing of the kind could be read since then.
   - kubeerr's text for any other error, as the rest of kc shows it:
     "the API server rejected the credentials (401 Unauthorized)", "the
     certificate of … is not trusted …", "not allowed to list nodes
     cluster-wide (user alice)" for a refused list, or the error itself.

   The owner kinds read the same text. A permission problem is named only
   when the server refused the list, with the verb and the user from its
   answer.

## Alternatives considered

- **Use the reflector's type to find the kind.** One handler for the whole
  cache gets the reflector, whose type is "*v1.PartialObjectMetadata" for
  every metadata informer. Keeping the error on the informer avoids
  mapping it back.
- **Ask the server why.** A request from Info when a cache has not synced
  would wait for the same server, and an access review answers what the
  overview already asked before starting the informer.
- **Keep the guess and add the outage.** The guess is right only for a
  refused list, and then the server's answer says exactly what was
  refused.
- **Reset the time on each failure.** "Since" would then move with every
  retry and stop saying when reading stopped.

## Consequences

- During an outage, Info and the dashboard say the server has not
  answered, and since when, instead of suggesting a permission problem.
- The kept error stays after a later success. It is only read while the
  informer has not synced, and an informer stays synced once it is.
- Screenshots with etcd stopped on a kind cluster, before and after:
  `docs/screenshots/380-info-etcd-down-before.png` and
  `docs/screenshots/380-info-etcd-down.png`.
- Tests: `TestInfoSaysWhyACacheHasNotSynced` (envtest behind the stall
  proxy: lists refused with 503, lists held, and a user without RBAC),
  `TestUnsyncedReason`, `TestOwnerWatchSaysWhyAKindHasNotSynced` and
  `TestInformerErrorKeepsTheLastListError`.
