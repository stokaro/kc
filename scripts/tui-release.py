#!/usr/bin/env python3
"""Checks before a tui/vX.Y.Z tag is cut, and its release notes (stdlib only).

The module proxy and the checksum database keep a version the first time
anyone fetches it: a wrong tag cannot be fixed, only followed by the next
version. The "Tag tui" workflow runs these checks before it creates the tag,
and `make tui-release-check VERSION=v0.X.Y` runs them by hand. See
docs/RELEASING.md and docs/adr/0431-tui-module.md.
"""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import re
import shlex
import subprocess
import sys

PREFIX = "tui/"
MODULE = "github.com/stokaro/kc/tui"
CHANGELOG = Path("tui/CHANGELOG.md")
# Before v1 every version is v0.MINOR.PATCH, without a prerelease suffix.
RELEASE = re.compile(r"v0\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
TAGGED = re.compile(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
PASSED = {"success", "neutral", "skipped"}


class CheckError(RuntimeError):
    """A check failed; the message says what to fix."""


def capture(args: list[str], root: Path, env: dict | None = None) -> str:
    try:
        result = subprocess.run(
            args, cwd=root, env=env, capture_output=True, text=True, check=False,
        )
    except OSError as error:
        raise CheckError(f"{args[0]}: {error}") from error
    if result.returncode:
        detail = (result.stderr or result.stdout).strip()
        raise CheckError(f"{shlex.join(args)} exited {result.returncode}:\n{detail}")
    return result.stdout


def parse(version: str) -> tuple[int, int, int]:
    match = RELEASE.fullmatch(version)
    if not match:
        raise CheckError(
            f"{version!r} is not of the form v0.MINOR.PATCH; tui/v1 needs its own "
            "decision first (docs/adr/0431-tui-module.md)",
        )
    return 0, int(match[1]), int(match[2])


def parse_tagged(version: str) -> tuple[int, int, int]:
    match = TAGGED.fullmatch(version)
    if not match:
        raise CheckError(f"not a plain version: {version!r}")
    return int(match[1]), int(match[2]), int(match[3])


def remote_tags(root: Path, remote: str) -> dict[str, str]:
    """Maps each tui version tagged on the remote to the commit it names."""
    out = capture(["git", "ls-remote", "--tags", remote, f"refs/tags/{PREFIX}v*"], root)
    tags: dict[str, str] = {}
    for line in out.splitlines():
        sha, _, ref = line.partition("\t")
        name = ref.removeprefix("refs/tags/" + PREFIX)
        if name.endswith("^{}"):
            tags[name[:-3]] = sha  # the commit an annotated tag points to
        else:
            tags.setdefault(name, sha)
    return tags


def latest(versions) -> str | None:
    """The highest plain vX.Y.Z of versions; other tag names are ignored."""
    plain = [v for v in versions if TAGGED.fullmatch(v)]
    return max(plain, key=parse_tagged) if plain else None


def ancestor(root: Path, commit: str, of: str) -> bool:
    result = subprocess.run(
        ["git", "merge-base", "--is-ancestor", commit, of],
        cwd=root, capture_output=True, text=True, check=False,
    )
    if result.returncode > 1:
        raise CheckError(f"git merge-base {commit} {of}: {result.stderr.strip()}")
    return result.returncode == 0


def section(text: str, heading: str) -> str:
    """The body under '## heading' up to the next '## ' heading, stripped."""
    body: list[str] = []
    inside = False
    for line in text.splitlines():
        if line.startswith("## "):
            if inside:
                break
            title = line[3:].strip()
            inside = title == heading or title.startswith(heading + " ")
            continue
        if inside:
            body.append(line)
    return "\n".join(body).strip()


def check(root: Path, version: str, main_ref: str, remote: str) -> None:
    new = parse(version)
    tags = remote_tags(root, remote)
    if version in tags:
        raise CheckError(f"{PREFIX}{version} already exists on {remote}")
    previous = latest(tags)
    if previous and parse_tagged(previous) >= new:
        raise CheckError(f"{PREFIX}{version} is not above the latest tag {PREFIX}{previous}")
    if not ancestor(root, "HEAD", main_ref):
        raise CheckError(f"HEAD is not on {main_ref}; tag a commit of main (git fetch first)")
    if previous and not ancestor(root, tags[previous], "HEAD"):
        raise CheckError(f"{PREFIX}{previous} is not an ancestor of HEAD")
    text = (root / CHANGELOG).read_text(encoding="utf-8")
    if not section(text, version):
        raise CheckError(f"{CHANGELOG} has no notes under '## {version}'")
    if section(text, "Unreleased"):
        raise CheckError(
            f"{CHANGELOG} still lists changes under '## Unreleased'; "
            f"move them under '## {version}' first",
        )
    print(f"{PREFIX}{version}: version, order, commit and changelog are fine"
          + (f" (previous {PREFIX}{previous})" if previous else " (first tui version)"))


def ci(root: Path, sha: str, repo: str, ignore: list[str]) -> None:
    """Every check run on the commit finished, and none failed."""
    out = capture([
        "gh", "api", "--paginate", f"repos/{repo}/commits/{sha}/check-runs",
        "--jq", '.check_runs[] | [.name, .status, (.conclusion // "")] | @tsv',
    ], root)
    runs = [line.split("\t") for line in out.splitlines() if line.strip()]
    runs = [run for run in runs if run[0] not in ignore]
    if not runs:
        raise CheckError(f"no CI runs found for {sha}; wait for CI on main")
    failed = [f"{name}: {conclusion or status}" for name, status, conclusion in runs
              if status != "completed" or conclusion not in PASSED]
    if failed:
        raise CheckError(f"CI has not passed for {sha}:\n  " + "\n  ".join(failed))
    print(f"CI passed for {sha}: {len(runs)} check runs")


def incompatible_patch(previous: str | None, version: str, report: str) -> bool:
    """Whether a patch version over previous carries incompatible changes."""
    if not previous:
        return False
    return parse_tagged(previous)[:2] == parse(version)[:2] and "## incompatible changes" in report


def without_proxy(noproxy: str) -> str:
    """GONOPROXY with the tui module added to the effective value."""
    names = [name for name in noproxy.split(",") if name]
    if MODULE not in names:
        names.append(MODULE)
    return ",".join(names)


def api(root: Path, version: str, remote: str) -> None:
    """gorelease's report against the previous tag; refuses a patch with breaks."""
    parse(version)
    previous = latest(remote_tags(root, remote))
    off = dict(os.environ, GOWORK="off")
    # gorelease lists tui's versions. Asked through proxy.golang.org moments
    # before the tag exists, the proxy keeps that view of the repository for
    # up to 30 minutes and answers "unknown revision" for the new version, as
    # it did for tui/v0.1.0 and v0.2.0. Ask Git directly; the checksum
    # database still verifies the base version.
    off["GONOPROXY"] = without_proxy(capture(["go", "env", "GONOPROXY"], root, env=off).strip())
    tool = capture(["go", "tool", "-n", "gorelease"], root, env=off).strip()
    args = [tool, f"-base={previous or 'none'}", f"-version={version}"]
    print("$ (cd tui && GOWORK=off " + shlex.join(["gorelease", *args[1:]]) + ")", flush=True)
    result = subprocess.run(
        args, cwd=root / "tui", env=off, capture_output=True, text=True, check=False,
    )
    report = result.stdout + result.stderr
    print(report, flush=True)
    if result.returncode:
        raise CheckError(f"gorelease refused {version}")
    if incompatible_patch(previous, version, report):
        raise CheckError(
            f"incompatible changes since {PREFIX}{previous} need a new minor version, not {version}",
        )


def notes(root: Path, version: str) -> None:
    body = section((root / CHANGELOG).read_text(encoding="utf-8"), version)
    if not body:
        raise CheckError(f"{CHANGELOG} has no notes under '## {version}'")
    print(body)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    for name, text in (("check", "version, tag order, commit on main and changelog"),
                       ("api", "gorelease report against the previous tag"),
                       ("notes", "print the changelog section of the version")):
        command = commands.add_parser(name, help=text)
        command.add_argument("version", help="for example v0.1.0, without the tui/ prefix")
        if name != "notes":
            command.add_argument("--remote", default="origin")
        if name == "check":
            command.add_argument("--main-ref", default="origin/main")
    runs = commands.add_parser("ci", help="every CI check run on the commit passed")
    runs.add_argument("sha")
    runs.add_argument("--repo", default=os.environ.get("GITHUB_REPOSITORY", "stokaro/kc"))
    runs.add_argument("--ignore", action="append", default=[],
                      help="a check run name to leave out, such as the running job")
    args = parser.parse_args(argv)
    try:
        root = Path(capture(["git", "rev-parse", "--show-toplevel"], Path.cwd()).strip())
        if args.command == "check":
            check(root, args.version, args.main_ref, args.remote)
        elif args.command == "ci":
            ci(root, args.sha, args.repo, args.ignore)
        elif args.command == "api":
            api(root, args.version, args.remote)
        else:
            notes(root, args.version)
    except CheckError as error:
        print(f"tui-release: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
