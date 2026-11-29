# 0387. The dashboard lists four workloads at 80x24

- Status: Proposed
- Date: 2026-11-29
- Issue: #387 (follow-up to #426)
- Follows: [0321](0321-dashboard-native-look.md), decision 4 (the
  problem line), and [0385](0385-readable-diagnosis-and-dashboard-list.md),
  decisions 6 and 7 (unwell rows first, `+N more`)

## Context

On an 80x24 terminal the dashboard gets 23 rows: the menu bar and a body
of 22. From 80 to 119 columns the charts sit side by side, and under them
the Events and the target list. The list got a quarter of the body but
at least 5 rows, the Events at least 6, the charts the rest: 11 rows
each. A list frame of 5 rows holds the header and two lines.

A row that is not well takes two lines, the second naming the problem
(0321), and those rows come first (0385). So the dashboard of a namespace
with a failing workload listed that one workload and nothing else, and a
workload's dashboard listed `..` and one pod. The `+N more` note is in
the bottom border and costs no line (0385); it was not the cause.

## Decision

1. **Below 30 rows the list gets four rows first.** From 80 to 119
   columns the list frame has at least 7 rows (the header and four
   lines) while the charts keep 9: their frame, a legend of three lines
   (a chart is 40 columns wide at 80), three plot rows and the time axis.
   At 80x24 the charts get 9 rows, the Events 6 and the list 7, where
   they had 11, 6 and 5. A shorter screen takes the rows back from the
   list first, down to the 5 rows it had. From 30 rows a quarter of the
   body is 7 rows or more, so the layout there is as before; from 120
   columns the list is on the left at full height, as before.
2. **A list that is cut names each problem after the name.** When the
   rows with their problem lines do not fit the frame, every row takes
   one line, and a row that is not well writes its problem in the name
   column after the name: `checkout  ⚠ ImagePullBackOff`. The name gives
   up its middle before the `⚠` would be lost, and the problem is cut at
   the end where the column ends. A list with room for every row keeps
   the problem on a line of its own, which has the whole width for it.
   The pods listed under a workload keep their two lines: they show only
   when the list has room.

At 80x24, the dashboard of a namespace with two failing and four healthy
workloads lists four of them: the two failing ones first, with their
problems, and `+2 more` in the border.

## Alternatives considered

- **More rows for the list, two lines per failing row.** Four lines show
  two failing workloads. Six lines for three or four rows leave the
  charts 7 rows, one plot row under a legend of three lines.
- **Always write the problem after the name.** A list with room would
  cut texts such as `CrashLoopBackOff · 1 container OOMKilled · 7
  restarts` for nothing, and wide screens would change.
- **Size the list to its rows.** The charts would change size whenever a
  workload comes, goes or becomes unwell, and with images every change
  sends both pictures again.
- **Page the widgets, or leave out the Events, at 80x24.** All four
  widgets on one screen at 80x24 is what 0252 set out to keep.
- **Put the list beside the Events.** At 40 columns the list drops its
  CPU columns and shortens names, and the Events list has no room left
  for its messages.
- **A shorter legend.** It wraps rather than end in `…` (0321); changing
  that is a decision of its own.

## Consequences

- At 80x24 a chart has three plot rows instead of five.
- In a cut list a long problem is cut. A taller screen shows it whole on
  its own line, and `Enter` on the workload lists its pods with theirs.
- The help page of the dashboard describes both rules.
