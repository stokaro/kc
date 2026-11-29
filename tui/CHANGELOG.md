# Changelog of github.com/stokaro/kc/tui

Versions are tags of the form `tui/vX.Y.Z`, cut independently of kc's
releases. Before v1, a change that breaks callers raises the minor version
and is listed first, under "Breaking", with what a caller has to change;
additions and fixes raise the patch version. The policy and the release
steps are in the repository's `docs/RELEASING.md`.

Add a line under "Unreleased" with each change to the exported API or to
behavior a program can see. A release moves these lines under the new
version's heading.

## Unreleased

### Added

- The module, its package comment and a test that keeps kc, Kubernetes and
  controller-runtime out of its dependencies. It has no API yet.
