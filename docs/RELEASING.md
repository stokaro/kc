# Releasing kc

This document is for maintainers. kc uses [GoReleaser](https://goreleaser.com) to build archives for Linux and macOS (amd64 and arm64), publish GitHub Releases to [`stokaro/kc`](https://github.com/stokaro/kc/releases), and update the Homebrew cask in the tap [`stokaro/homebrew-kc`](https://github.com/stokaro/homebrew-kc). Users install it with `brew install --cask stokaro/kc/kc`. The decisions behind this setup are in [`docs/adr/0119-release-pipeline.md`](adr/0119-release-pipeline.md).

The configuration is `.goreleaser.yaml`; the workflow is `.github/workflows/release.yml`. The nested module `github.com/stokaro/kc/tui` has its own versions and workflow; see [The tui module](#the-tui-module).

## One-time setup

These steps need admin rights on the `stokaro` organization and are not automated.

1. Make GitHub Actions run in `stokaro/kc`. Runs that stay queued forever usually mean the organization has no Actions minutes or no payment method (Organization settings, Billing and plans), or that Actions are disabled (Repository settings, Actions, General). Nothing below works until a workflow run starts.
2. The public repository `stokaro/homebrew-kc` exists with a `main` branch and a README; GoReleaser writes `Casks/kc.rb` into it.
3. Share the organization variable `PUBLISH_APP_ID` and the organization secret `PUBLISH_APP_KEY` with `stokaro/kc` (Organization settings, Secrets and variables, Actions, each entry's repository access). They belong to the `ptah-publish` GitHub App, which is installed on all `stokaro` repositories with "Contents: read and write"; ptah writes its own tap with it. The release job mints a token for `stokaro/homebrew-kc` only. Without the app, a repository secret `HOMEBREW_TAP_GITHUB_TOKEN` (a fine-grained token with "Contents: read and write" on `stokaro/homebrew-kc`) works as a fallback. The release job stops at its first steps when neither is set, before anything is published.
4. Optional: add the Apple signing and notarization secrets (see below). Without them the macOS binaries are not notarized, and the cask removes the quarantine attribute so they still start.

No other secret is needed. The GitHub Release is created with the workflow's own `GITHUB_TOKEN`, and the checksum file is signed with cosign through the workflow's OIDC identity, so there is no signing key to store.

## Secrets

| Secret | Required | Purpose |
| --- | --- | --- |
| `PUBLISH_APP_ID` (organization variable) and `PUBLISH_APP_KEY` (organization secret) | yes, or the fallback below | The `ptah-publish` GitHub App; the release job mints a token for `stokaro/homebrew-kc` that pushes `Casks/kc.rb`. |
| `HOMEBREW_TAP_GITHUB_TOKEN` | only without the app | Fallback personal access token for the tap. |
| `MACOS_SIGN_P12` | no | Base64 of the exported Developer ID Application `.p12` certificate. |
| `MACOS_SIGN_PASSWORD` | no | Password used when exporting the `.p12` file. |
| `MACOS_NOTARY_KEY` | no | Base64 of the App Store Connect API key (`.p8`). |
| `MACOS_NOTARY_KEY_ID` | no | Key ID of the App Store Connect API key. |
| `MACOS_NOTARY_ISSUER_ID` | no | Issuer ID (UUID) of that API key. |

Notarization runs only when both `MACOS_SIGN_P12` and `MACOS_NOTARY_KEY` are set and not empty.

The secrets `RELEASE_GITHUB_TOKEN`, `RELEASE_GPG_PRIVATE_KEY` and `RELEASE_GPG_PASSPHRASE` from the upstream setup are no longer used and can be deleted.

## Versions

The first release of this fork is `v1.0.0` (November 2026); the repository has no older tags. Tags follow semantic versioning: a new feature raises the minor version, a fix the patch version. GoReleaser takes the version from the tag and writes it into the binary, and `kc --version` prints it. A tag with a suffix such as `v1.1.0-rc.1` is published as a prerelease.

## Cutting a release

1. Make sure `main` is green and builds with kc's `go.mod` alone: `make release-check` passes, and the "kc against its required tui" job of the module checks shows no warning. Otherwise cut a tui version and merge the bump of kc's requirement first (see [The tui module](#the-tui-module)). A pull request that touched the release files has run the `goreleaser check and snapshot` job of the release workflow.
2. Tag the commit on `main` and push the tag:

   ```bash
   git switch main && git pull
   git tag -a v1.1.0 -m "kc v1.1.0"
   git push origin v1.1.0
   ```

   kc tags are `vX.Y.Z`. A tui version is never a `v*` tag.

3. The tag starts the `release` job of `.github/workflows/release.yml`. It mints the tap token from the GitHub App (or takes the fallback secret) and stops when there is none, runs `make release-check`, builds and archives the binaries with `GOWORK=off`, writes `kc_checksums.txt` and signs it with cosign (`kc_checksums.txt.sigstore.json`), notarizes the macOS binaries when the Apple secrets exist, publishes the GitHub Release, and pushes the cask to the tap.
4. Check the result on a machine without a kubeconfig:

   ```bash
   brew install --cask stokaro/kc/kc
   kc --version
   ```

   The first line must show the tag without the `v`, for example `kc Version: 1.1.0`.

5. GoReleaser writes the release notes as the list of commits since the previous tag. Write a short summary of what changed for users in `docs/changelogs/<tag>.md` (through a pull request, before or after the tag) and put it above that list:

   ```bash
   gh release view v1.1.0 --repo stokaro/kc --json body -q .body > generated.md
   tail -n +2 docs/changelogs/v1.1.0.md | cat - generated.md > notes.md   # without the "# v1.1.0" title
   gh release edit v1.1.0 --repo stokaro/kc --notes-file notes.md
   ```

   Editing the notes does not change the archives or the cask.

If the job fails after the GitHub Release was created, fix the cause and re-run the failed job. To start over, delete the GitHub Release and the tag, then push the tag again.

## Checking the configuration without publishing

The release workflow runs on every pull request that changes `.goreleaser.yaml`, the workflow itself, `cmd/kc`, `go.mod`, `go.sum`, `Makefile`, `LICENSE` or `README.md`. It runs `make release-check` (with `GOWORK=off`: `go mod tidy -diff`, the build and the unit tests of kc alone), `goreleaser check` (which also fails on deprecated settings), builds a snapshot of all four archives without signing or publishing, runs the extracted linux/amd64 binary with `--version` and `version --client` with an empty home directory and no kubeconfig, and checks that the generated cask points to `stokaro/kc`. After each build GoReleaser runs `make check-buildinfo` on the binary, which fails when `go version -m` shows a dependency without a version (built in the workspace) or a replaced one.

To do the same locally:

```bash
make release-check
goreleaser check
GOWORK=off goreleaser release --snapshot --clean --skip=publish,sign
mkdir -p /tmp/kc-smoke/home
tar -xzf dist/kc_*_darwin_arm64.tar.gz -C /tmp/kc-smoke kc   # pick your platform
env -i HOME=/tmp/kc-smoke/home KUBECONFIG=/tmp/kc-smoke/home/missing PATH=/usr/bin:/bin /tmp/kc-smoke/kc --version
cat dist/homebrew/Casks/kc.rb
```

A snapshot never touches GitHub or the tap. Its version is `0.0.0-SNAPSHOT-<commit>`. Without `goreleaser` installed, use `go run github.com/goreleaser/goreleaser/v2@latest` instead.

## The tui module

The repository holds a second Go module, `github.com/stokaro/kc/tui`, in `tui/` ([ADR 0431](adr/0431-tui-module.md)). It has its own versions, its own changelog (`tui/CHANGELOG.md`) and its own GitHub Releases, named "tui vX.Y.Z" and never marked as the latest release.

Its versions are tags of the form `tui/vX.Y.Z`, cut when tui is ready and not tied to kc releases. Never give tui a `v*` tag: that starts a kc release. The `v*` filter of the release workflow does not match `tui/v*`, and the release job names the kc tags GoReleaser compares (`GORELEASER_CURRENT_TAG`, `GORELEASER_PREVIOUS_TAG`), so a tui tag never becomes a kc version or the base of kc's release notes.

### How kc depends on tui

The committed `go.work` (`use . ./tui`) makes local builds and the CI jobs use tui from the same commit as kc. kc's `go.mod` requires a tagged tui version, as it would require an outside module, and never has a `replace`. A kc release builds with `GOWORK=off`, so it uses that tagged version, as `go install github.com/stokaro/kc/cmd/kc@<tag>` does.

A change to both modules lands in one pull request. Until the next tui tag, kc's `go.mod` may name a tui version without that change. The "kc against its required tui" job then warns, `go install github.com/stokaro/kc/cmd/kc@main` may fail, and `GOWORK=off go mod tidy` fails while kc imports a tui package that the required tag lacks. Tag tui soon after such a change, and at the latest before the next kc release.

A tui fix that adds no API leaves kc building with the old tag, so the build alone does not show it. The same job compares the files of the tui packages kc imports with the required tag (`make check-tui-released`, `scripts/tui-unreleased.py`) and warns when one changed; tests, docs and packages kc does not import do not count. A kc release built then would not have the fix.

- Never require a tui version that is not tagged: `go mod download` in the CI jobs would fail.
- Run `go get` and `go mod tidy` for kc with `GOWORK=off`. Do not run `go work sync`.
- Commit `go.work.sum` when the go command writes one.
- The "tui alone" job (`make check-tui`) checks tui with `GOWORK=off`, with only its own `go.mod` and minimum versions, as other programs get it. It must pass on every pull request.

### Cutting a tui version

1. Each change on `main` added a line under "Unreleased" in `tui/CHANGELOG.md`. Pick the version by the policy below, and move those lines under `## vX.Y.Z` in a pull request, leaving "Unreleased" empty.
2. When it is merged and CI on `main` has passed, start the "Tag tui" workflow (`.github/workflows/tui-release.yml`) on `main`, from the Actions tab or with:

   ```bash
   gh workflow run tui-release.yml --repo stokaro/kc --ref main -f version=v0.2.0
   ```

   Before it creates anything, the workflow checks that:

   - the version has the form `v0.MINOR.PATCH`, is above the latest `tui/v*` tag, and that tag's commit is an ancestor of this one;
   - the commit is on `main` and every CI check run on it passed;
   - `tui/CHANGELOG.md` has notes under `## vX.Y.Z` and none under "Unreleased";
   - `make check-tui` passes, the import boundary test included;
   - `gorelease` (pinned in the go.mod tool block) finds no incompatible API change when the version only raises the patch number.

   It then pushes the annotated tag `tui/vX.Y.Z`, creates the GitHub Release "tui vX.Y.Z" with the changelog section as notes, and asks proxy.golang.org for the version.
3. Bump kc's requirement in a pull request. Renovate opens it without waiting for its weekly schedule; by hand:

   ```bash
   GOWORK=off go get github.com/stokaro/kc/tui@v0.2.0
   GOWORK=off go mod tidy
   make release-check
   ```

   Wait until `GOWORK=off GOPROXY=https://proxy.golang.org go list -m github.com/stokaro/kc/tui@v0.2.0` prints the version. Before that, `go get` fails because the checksum database does not know the version, and `go mod tidy` falls back to a pseudo-version of `main`. A request that reached the proxy before the tag existed, even a listing of versions, makes it answer "unknown revision" for up to 30 minutes; the workflow's API check therefore lists tui's versions from Git (`GONOPROXY`). Do not work around this with `GONOSUMDB`, `GOPRIVATE` or `GOFLAGS=-insecure`: the bump must record the hashes the checksum database serves.

The module proxy and the checksum database keep a version the first time anyone fetches it. A wrong tui version cannot be fixed: release the next one, and never move or reuse a tui tag.

Without the workflow, run the same checks by hand on the `main` commit, then tag it:

```bash
git fetch origin && git switch --detach origin/main
make tui-release-check VERSION=v0.2.0
git tag -a tui/v0.2.0 -m "tui v0.2.0"
git push origin tui/v0.2.0
python3 scripts/tui-release.py notes v0.2.0 > notes.md
gh release create tui/v0.2.0 --repo stokaro/kc --verify-tag --latest=false --title "tui v0.2.0" --notes-file notes.md
```

### Compatibility before tui/v1

- There is no promise beyond the version number. A change that breaks callers raises the minor version (v0.4.x to v0.5.0); additions and fixes raise the patch version. `tui/CHANGELOG.md` lists breaking changes first, under "Breaking", with what a caller has to change.
- kc is the reference consumer: a breaking change lands in the same pull request as kc's adaptation.
- A deprecation period is welcome but not required.
- tui's `go` directive and minimum dependency versions are never above kc's.
- v1 comes when the migration of ADR 0431 and the example program are done, every public package has documentation and runnable examples, and two minor versions in a row needed no breaking change. The "Tag tui" workflow refuses v1 until a decision changes that. After v1 a breaking change needs a new major module path (`github.com/stokaro/kc/tui/v2`, tags `tui/v2.x.y`).

## Apple signing and notarization

macOS binaries can be signed with a Developer ID Application certificate and notarized through App Store Connect so Gatekeeper trusts them.

1. In the Apple Developer portal, create a **Developer ID Application** certificate. Import it into Keychain, export it as a password-protected `.p12`, and base64-encode it (`base64 -i Certificates.p12 | tr -d '\n' > macos_sign_p12.txt`). Store the content in `MACOS_SIGN_P12` and the export password in `MACOS_SIGN_PASSWORD`.
2. In App Store Connect, create an **API key** with notarization access. Note the issuer ID and key ID, and base64-encode the `.p8` file the same way. Store the values in `MACOS_NOTARY_KEY`, `MACOS_NOTARY_KEY_ID` and `MACOS_NOTARY_ISSUER_ID`.
3. Notarization waits up to 20 minutes, the most GoReleaser allows. After installing, check a binary with `spctl -a -vv "$(command -v kc)"`.

## Publishing manually

If CI is down, run the release from a clean checkout of the tag with cosign installed:

```bash
GITHUB_TOKEN=<token with contents:write on stokaro/kc> \
HOMEBREW_TAP_GITHUB_TOKEN=<tap token> \
  goreleaser release --clean
```

Outside GitHub Actions, cosign asks for an interactive Sigstore login to sign the checksum file. The certificate then names that account instead of the workflow, so the `cosign verify-blob` command in [Installing kc](install.md) does not accept it. Prefer re-running the workflow.

Keep this document up to date whenever the release process changes.
