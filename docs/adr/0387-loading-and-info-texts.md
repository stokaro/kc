# 0387. Say that kc reads, and say a reason once

- Status: Proposed
- Date: 2026-11-28
- Issue: #387 (the loading and Info items; the other items are separate changes)

## Context

A usability pass found places where kc showed nothing, or a reason that
was not one, while it read:

- After a context switch the Count cells of the root stayed empty for
  15 to 35 seconds. Only a type selected by name showed `…`.
- A list of 2000 pods showed only `/..` for 5 to 7 seconds, with no
  count and no sign that kc was reading.
- Info said `pods cannot be read: pods: loading` and `metrics
  unavailable: loading` while its caches synced, and `nodes and pods
  cannot be read` on a cluster with no nodes.
- Without the capacity of every node, Info put the same reason under
  each of the four bars and again under "Top pods".
- A pod under 1 MiB showed `0Mi`.
- The history of the cluster bars restarted on a namespace switch,
  although those bars sum every namespace.

## Decision

1. **Every counted type shows `…` until its count is known**, `denied`
   when it may not be listed and `n/a` when the count failed. A type kc
   does not count (lists across all namespaces) keeps an empty cell.
2. **A list says `Reading pods…` until its first load ends**, where a
   problem would be, in the text color. It is a `models.ListLoading`
   from `ListProblem`, so it uses the notice that already tells why a
   list is empty. Later reloads keep the rows and say nothing.
3. **Info says `reading pods…`, `reading metrics…` and `reading nodes
   and pods…`** for a reason that only says a cache has not synced, and
   `the cluster has no nodes` when nodes were read and there are none.
   Other reasons stay as they were.
4. **A reason for missing bars is shown once**, in place of the bars
   (`InfoSummary.BarsNote`). "Top pods" says `pods cannot be read; see
   above` when it is the same reason.
5. **Memory under 1 MiB is written in KiB** (`300Ki`) in the MEM columns
   and in Info. `512Ki` and `5Mi` both sort as quantities.
6. **The history of the cluster and node bars is kept per connection**
   (`Target.Cluster`), not per namespace. A workload's history keeps its
   own key.

## Alternatives

- **`<1Mi` instead of KiB.** Shorter, but the MEM column sorts by
  quantity and `<1Mi` does not parse as one.
- **A spinner in the panel border while a list loads.** The border is
  already full in a narrow panel; the notice line is where an empty list
  explains itself.
- **Keep the per-bar notes and shorten them.** Four lines of the same
  text still read as four problems.

## Consequences

- A count that never finishes (an API that hangs) shows `…` until its
  peek fails and the cell turns `n/a`.
- `ListProblem` also returns a value that is not a failure; its one user
  draws it as pending.
