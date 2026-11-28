# 0385. Readable diagnosis evidence, a wrapping status line, unwell workloads first

- Status: Proposed
- Date: 2026-11-28
- Issue: #385
- Follows: [0321](0321-dashboard-native-look.md) for the dashboard list, [0267](0267-rank-and-group-diagnosis-findings.md) for the findings

## Context

At common terminal widths the reason for a problem was cut away:

- In `/diagnosis` of a pod the Evidence column had 16 cells at 120
  columns and 9 at 80, where the Resource and Namespace columns kept
  their width. The help promised that the evidence is cut first, down
  to 16 columns, and the table then panned at 80 columns.
- The status line under the list, which is there to show the full text
  of the row under the cursor, was cut at the panel width.
- `F3` and `Enter` did nothing on a finding, `maybe` or `next` row, so
  there was no way to read a finding whole. Event messages were also
  cut to 160 bytes in the model.
- The dashboard listed workloads by memory used. At 80x24 its list has
  room for two lines, so a crash-looping workload that uses little
  memory was not listed, and nothing said that rows were missing.

The issue left open how the wrapping status line keeps the list from
jumping while the cursor moves.

## Decision

1. **Columns can give way to a free-text column.** `table.Column` gets
   `Drop` and `Keep`. In scroll mode, while a `Fill` column with a
   `Keep` would get fewer cells than `Keep` (or than its text needs, when
   that is less), the shown column with the lowest `Drop` is left out,
   title and all; panning skips it. Only then do the existing rules
   narrow the Fill column and the names. Fit mode still shows every
   column.
2. **`/diagnosis` and `/rollout` keep 40 columns of evidence.** Their
   Namespace column drops first, then Resource; Name stays. Their rows
   are mostly about the object's own namespace, and the status line and
   `F3` still name the namespace. With the long names of a real pod,
   the evidence gets about 22 columns instead of 9 at half of an
   80-column terminal, and about 34 instead of 16 at half of 120. The
   related folders (Relation), `/timeline`, explain and the
   NetworkPolicy result keep their columns: their rows cross namespaces,
   or their columns are the content.
3. **`F3` and `Enter` show the text of every text row of a diagnosis.**
   A finding, its `maybe` and `next` rows and a cited object that cannot
   be opened show the whole finding: severity and title, when it was
   observed, the detail, every cited object with its full evidence, the
   logs it offers, `maybe` and `next`. A summary row shows the summary,
   the note the note, a Service backend that cannot be opened its text.
   Cited objects keep `F3` for their YAML and log rows for their logs.
   The viewer opens this text wrapped whatever `viewer.mode` says
   (`models.WrappedViewable`): it is prose, read without panning. It is
   the text of the read the row came from; `C-r` in the viewer shows the
   same text, and the folder itself refreshes as before. The viewer shows
   `text/plain` as plain text: chroma also gives that type to its Nu
   shell lexer and picked it, which colored words such as `to`, `last`
   and `code =` as keywords, and the text as one token made the wrapped
   lines bold. This also changes the overview's and the explain folders'
   texts, which are `text/plain` too.
4. **Evidence is not cut in the model.** Event messages are cited
   whole. The table and the status line cut to their width; `F3` shows
   all of it.
5. **The status line wraps, up to three lines, and only grows.** A text
   wider than the panel wraps at spaces (not at hyphens, so an object
   name stays on one line; a word wider than the panel is broken). The
   status line takes the lines the longest text seen in this folder
   needed and keeps them, blank when the text under the cursor is
   shorter, until the panel shows another folder or its width changes.
   So the list moves at most twice per folder (one line to two, two to
   three), never back and forth with the cursor. At most three lines,
   and at most a fifth of the rows the list and the status line share,
   so a short panel keeps one line. A text longer than that ends in `…`;
   `F3` reads it whole where the row offers it. At 80x24 a panel lists
   15 rows with a one-line status line and 13 with three.
6. **The dashboard lists the rows that are not well first.** The list
   orders rows by `UsageRow.HealthRank`: a row with a problem
   (CrashLoopBackOff, Pending, not ready), then one whose only trouble is
   an OOM kill, then the others; each group keeps the engine's memory
   order. The pods under the list follow the same order. The engine
   keeps sorting by memory, which the per-row chart series rely on, but
   when it cuts the rows at 200 it keeps the unwell ones first.
7. **A cut list says so.** When the frame is too short for every row,
   its bottom border starts with `+N more`, for example
   `+3 more · 4 workloads · 6 pods · 4 ready`. The border costs no list
   line, which at 80x24 is the failing row's `⚠` line.

## Alternatives considered

- **Reserve a fixed two or three line status line in every panel.**
  Every list would lose rows, also where no text is long.
- **Size the status line to the longest text of the folder.** The panel
  would read the details of every row on every frame; a folder can hold
  thousands of rows and the table reads them windowed. A cache would
  need the folder's data generation, which folders do not expose.
- **Size it to the row under the cursor.** The list would grow and
  shrink as the cursor moves, which is the jumping the issue asks to
  avoid.
- **Draw the status line over the last list rows.** It would hide rows
  the cursor can be on.
- **`F3` on `maybe` and `next` shows only that line.** The line alone
  lacks the finding it belongs to; the whole finding answers more.
- **Drop columns in fit mode too.** Fit mode's contract is every column;
  scroll mode is the default.
- **Sort the engine's rows by health.** The charts draw a series for the
  rows that use the most memory; that order has to stay.
- **`+N more` as the last list line.** At 80x24 it would push out the
  failing row's `⚠` line.

## Consequences

- In a folder where one row has a long text, the list keeps up to two
  rows less after the cursor passed that row, until the folder changes.
- While quick search names a hidden type, its one-line note replaces
  the status line, which can shrink then.
- The dashboard selection is still an index into the list: a row that
  becomes unwell moves up, as a row whose memory changed did before.
- The help pages of the panels, `/diagnosis` and the dashboard describe
  the new rules.
