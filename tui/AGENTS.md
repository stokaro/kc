# The tui module

`tui/` is the nested Go module `github.com/stokaro/kc/tui`, the mc-style
framework that kc's interface moves into
([ADR 0431](../docs/adr/0431-tui-module.md)). Follow the root `AGENTS.md`;
this file adds what differs here. Paths are relative to the repository root.

## Boundary

- Import nothing from `github.com/stokaro/kc` outside
  `github.com/stokaro/kc/tui`, and nothing from `k8s.io` or `sigs.k8s.io`,
  directly or through a dependency. The committed `go.work` compiles such an
  import; `tui/boundary_test.go` and a depguard rule fail on it.
- Take configuration, paths and text from the calling program. Read the
  logger with `logr.FromContextOrDiscard(ctx)`: kc stores it with
  `ctrllog.IntoContext`, which writes the same context key, and
  controller-runtime is outside the boundary.
- Keep `tui/go.mod` lean for other programs. Lint and release tools stay in
  the root go.mod tool block.

## Changes

- Add a line under "Unreleased" in `tui/CHANGELOG.md` for each change to the
  exported API or to behavior a program can see. Before v1 a breaking change
  raises the minor version, and kc adapts in the same pull request.
- Give a new public package a package comment and a runnable example, and a
  row in the package table of `tui/README.md`. The README's quick start is
  `ExampleBigTable`; `tui/readme_test.go` keeps them the same.
  `tui/LICENSE` and `tui/NOTICE` are copies of the root files, and
  `make check-tui` fails when they differ.
- Code adapted from another project keeps that project's license text,
  copyright line included, next to the code (as
  `tui/overlay/LICENSE.bubbletea-overlay`), says so in its comments, and
  gets a paragraph in the root `NOTICE` and its copy.
- kc's go.mod requires a tagged tui version. Never add a `replace` for tui,
  and never require a version that is not tagged. Tags and bumps follow
  [docs/RELEASING.md](../docs/RELEASING.md).

## Commands from the repository root

- Tests in the workspace: `make test-unit PACKAGES='./tui/...'`.
- The module alone, as other programs get it: `make check-tui`.
- kc against the tui version its go.mod requires: `make check-drift`.
- `make lint`, `make build` and the test targets cover both modules.
