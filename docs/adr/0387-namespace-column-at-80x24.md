# 0387. The Namespace column makes room for Status at 80x24

- Status: Proposed
- Date: 2026-11-29
- Issue: #387 (follow-up to #426)
- Amends: [0387-fit-lists-at-80x24](0387-fit-lists-at-80x24.md), its last
  consequence (the Namespace column does not narrow)

## Context

At 80x24 a panel is 38 cells wide. 0387-fit-lists-at-80x24 lets an
object's Name narrow to two fifths of the panel, 15 cells, so that Ready
and a Status of up to 16 characters fit beside it. A list over all
namespaces adds a Namespace column after the name, and that column did
not narrow. On a kind cluster it is 18 cells for `local-path-storage`,
and the pod list read `Runn`, `Pend` and `Cras` in the Status column.

The name (15), Ready (5) and the column borders (3) leave 15 cells for
the namespace and the status together. A status of `Running` leaves the
namespace 8 cells.

In a panel of a 150-column terminal (73 cells) the line is name 29,
namespace 18, Ready 5 and Status 16: everything up to Status fits, and
the line pans only for Restarts, Age and the metrics columns. That
panel has to look as before.

A share of the panel, as the name has, cannot do both. At 38 cells the
namespace may have 8 cells, 21% of the panel; at 73 cells
`local-path-storage` needs 18 to stay whole, 25%. The line of a wide
panel always overflows because of the metrics columns, so a column with
a share-based floor reaches that floor there too.

## Decision

1. **The Namespace column narrows until Status is whole.**
   `table.Column` gets `Yield` and `Whole`. In scroll mode a `Yield`
   column with a `MinWidth` gives up width only while the last `Whole`
   column after it ends past the right edge: the widest first, down to
   its `MinWidth`, after the other rules have run (the name at its
   share). A `Yield` column does not narrow for the columns after the
   `Whole` one, and without a `Whole` column after it, it does not
   narrow at all. The Status column of a server table is `Whole`; the
   Namespace column of a list over all namespaces is `Yield`.
2. **Down to 6 cells, cut at the end.** At 80x24, 6 cells leave room for
   a status of up to nine characters (`Completed`, `OOMKilled`) beside a
   name of 15: 15 + 6 + 5 + 9 and three borders make 38. With `Running`
   the namespace gets 8 cells. Namespaces are named by people, and their
   start tells them apart: `kube-sy…`, `local-p…`. A middle cut, as the
   name has, reads `kube…tem` and `loca…age` at 8 cells.
3. **A list without a Status column keeps the column after the namespace
   whole**, for example the Ready column of Deployments.
4. **Wide panels do not change.** Where Status fits, the namespace keeps
   its width, also when the line pans to the columns after Status.

## Alternatives considered

- **A share of the panel (`StopAtShare` with another fraction).** No
  fraction serves 38 and 73 cells, see above; 1/5 cuts
  `local-path-storage` at 150 columns, 1/4 leaves `Running` cut by a
  cell at 80x24.
- **A plain `MinWidth`.** The namespace would narrow to it in every
  panel, as the metrics columns make every pod line overflow.
- **A shared share for name and namespace (three fifths).** At 73 cells
  it cuts `local-path-storage` beside a long kube-system pod name, and at
  38 cells `Completed` is cut by a cell.
- **Let the name narrow below two fifths.** At 12 cells the static pods
  of kube-system all read `/kube-…plane`.
- **Drop the Namespace column (`Drop`).** The list would no longer say
  where a pod is, and the issue asked for it to narrow.
- **Cut the namespace in the middle.** See decision 2.

## Consequences

- A 16-character status in view (`CrashLoopBackOff`,
  `ImagePullBackOff`) takes the namespace down to 6 cells, and the right
  edge still cuts it after 9 characters (`ImagePull`; before, 4 or none
  when `local-path-storage` was in view). Whole, it would leave the name
  and the namespace 14 cells together. `Right` pans to it.
- At 6 cells `kube-system`, `kube-public` and `kube-node-lease` all read
  `kube-…`. The status line names the namespace of the row under the
  cursor.
- The namespace width follows the statuses in view, as every column's
  width follows the rows in view.
- The table mode help (`panel-options`) describes the rule.
