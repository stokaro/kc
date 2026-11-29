# kc Development Plan

New work is tracked in GitHub issues; this file keeps the milestones and the
items that have no issue yet.

## Milestone 2 — UI Navigation on the Model
- [x] Function bar: compute capability-aware enablement for view/edit/delete/create actions and gray out unavailable ones (`panelFunctionKeys`, covered by `function_bar_test.go`).

## Milestone 3 — Terminal Follows Navigation
One execution context for every subprocess (`internal/execctx`, ADR 0055).
- [x] Env-based sync (`KUBECONFIG`) for the PTY; the path stays the same across context switches.
- [x] Overlay and copy kubeconfig modes, chosen by `terminal.mode` (`execctx.ModeOverlay`, `execctx.ModeCopy`).
- [x] F4 and custom commands use the selected context and impersonation (#55).
- [x] Unit tests for building the context and each consumer's argv and environment (`execctx/*_test.go`, `ui/exec_context_test.go`).

## Backlog
- [x] mc-style pull-down menu bar on F9 — #48
- [x] Describe/Manifest panel modes: refresh when the object changes, describe off the UI thread — #47
- [x] Logs panel mode that follows the other panel's selection — #49
- [x] Top/metrics: usage columns in pod and node lists — #44
- [x] Top/metrics: sorting by consumption (`M-o` on the CPU, MEM and % usage columns) — #37
- [x] Cluster overview `/overview`: capacity (requests and limits), health, risks, activity, thresholds under `overview:` — #51
- [x] Overview follow-ups: measured usage from metrics.k8s.io, Info panel mode, kubelet stats for disk and volumes — #51
- [x] Overview: cert-manager Certificates not Ready or expiring, Info mode for one workload — #51
- [x] Info and the dashboard for CRD workloads (Argo Rollouts, OpenKruise, CloudNativePG) — #364
- [x] Overview: pick up cert-manager and other optional kinds installed or removed while kc runs — #365
- [x] A kubeconfig context per panel ("Context..." in the panel menu switches one panel, the Command menu both) — #362
- [x] Built-in workload actions: scale, rollout restart, rollback — #33
- [x] Extensible actions: built-in actions for workloads, CronJobs and nodes; custom commands with hotkeys, prompts, confirmation and `dangerous` — #46
- [x] Move the mc-style UI framework into the nested module `github.com/stokaro/kc/tui` (`docs/adr/0431-tui-module.md`); kc runs its screen through `tui/app.Screen` — #431, #461

Dropped as no longer useful:
- [x] Per-image shell probe cache for podfs: a missing shell now leads to the helper consent row (#21, #26), and the failed exec costs one request per session.
- [x] Selection sync options: Describe/Manifest already follow the other panel's selection; pinning a panel is covered by #49.
- [x] API group hierarchy under `/groups/...`: no demand; the root already lists types with their group.
- [x] Selection replay helper: only one replay site is left (`app_update.go`).
- [x] Favorites from the UI: favorites only order the type list when its order is Favorites (not the default), and without `resources.favorites` they follow discovery's `all` category. Visibility profiles and their editor (#319, #357) choose the types a list shows, and the hotlist (`C-\`, #41) and quick search (`C-s`) reach the rest.

## Definition of Done
- [ ] Non-trivial logic unit-tested per AGENTS.md.
- [ ] Docs updated as features land (`docs/` and the help topics in `internal/help/topics/`).
- [ ] UI stays responsive under list updates and watches.
