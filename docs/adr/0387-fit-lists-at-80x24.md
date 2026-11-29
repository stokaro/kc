# 0387. Lists fit a panel of an 80x24 terminal

- Status: Accepted; the last consequence (the Namespace column does not narrow) superseded by [0387-namespace-column-at-80x24](0387-namespace-column-at-80x24.md)
- Date: 2026-11-28
- Issue: #387 (the truncation item; the other items are separate changes)
- Amends: [0176](0176-overview-and-info-layout.md), decision 1 (the overview finding columns)

## Context

At 80x24 a panel is 38 cells wide. A usability pass found three lists
that lost the column that matters:

- A pod list showed the Status cut to `ImageP` and `Runnin`. The Name
  column had no `MinWidth`, so it kept its whole text and Status was
  cut at the right edge.
- In `/overview`, `/workloads unavailable` and `/workloads rolling out`
  both read `/workloads …`: 0176 gave the finding Name 12 cells.
- The root type list showed `helm.sh/releas` in Group and no Count:
  neither Name nor Group could narrow.

A Name column that simply narrows cuts the end, and generated names
differ only at the end: every pod of one ReplicaSet would read
`/web-6989b6…`.

## Decision

1. **An object's name is cut in the middle.** `table.Column` gets
   `CutMiddle`. A cell longer than its column keeps its start and its
   end with `…` between them, as mc cuts a long file name:
   `/web-69…6-lwzxt`. Only a column shown whole does this; a cell cut
   by horizontal panning still ends in `…`, so panning reads the same
   as before. A cell that is not ASCII is cut at the end.
2. **An object's name narrows down to two fifths of the panel.**
   `table.Column` gets `StopAtShare`: in scroll mode a column with a
   `MinWidth` that would narrow to it stops at two fifths of the panel
   instead. The Name column of every object list gets `MinWidth: 12`,
   `CutMiddle` and `StopAtShare`. At 80x24 it is 15 cells, and Ready
   and a Status up to 16 characters (`ImagePullBackOff`) fit beside it.
   In a wide panel a name shorter than two fifths stays whole, and the
   line pans to the columns after it, as before.
3. **Type list columns narrow.** Name `MinWidth: 12`, Group
   `MinWidth: 8`. At 80x24 both are cut at the end and Count is
   visible.
4. **Overview finding columns: Name 15, Value 8** (0176 had 12 and 10).
   Fifteen cells tell the workload findings apart
   (`/workloads una…`, `/workloads rol…`). The value starts with its
   number, which stays in view. State still never narrows.

## Alternatives considered

- **Cut names at the end.** Pods of one owner become identical.
- **Give the name a fixed `MinWidth` of 14 or 15.** At 80x24 this is
  the same, but in a wide panel the line still overflows (metrics
  columns) and the name would shrink to 14 cells while the line pans
  anyway, cutting names that fit before.
- **Drop columns (`Drop`/`Keep`) at 80x24.** Ready and Status are the
  columns the user looks at; Restarts and Age are already reachable by
  panning, and dropping hides that they exist.
- **Fit mode by default.** Fit squeezes every column, Status included.

## Consequences

- In a narrow panel the middle of a long object name is hidden. F3
  shows the whole object, and `Right` pans to the columns after the
  name.
- In a wide panel a name longer than two fifths of the panel is cut in
  the middle when the line does not fit, where it used to stay whole
  and push the other columns right.
- A list over all namespaces adds a Namespace column that does not
  narrow; at 80x24 its Status is still reached by panning.
