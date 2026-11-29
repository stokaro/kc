#!/usr/bin/env python3
"""Lists tui files kc builds with that changed after the tui tag kc requires (stdlib only).

A kc release reads tui at the version in kc's go.mod, while the
repository's own builds and tests read tui/ through go.work. A tui fix that
adds no API keeps kc building with the old version, so `make check-drift`
stays quiet and a kc release would ship without the fix. This compares the
files of the tui packages kc imports with the tag kc requires. The "kc
against its required tui" job runs it with --github and warns; see
docs/RELEASING.md.
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shlex
import subprocess
import sys

MODULE = "github.com/stokaro/kc/tui"
PREFIX = "tui/"
# The fields of `go list -json` that name files a build reads. Ignored Go
# files are those of other systems, which a release builds too.
FILE_FIELDS = ("GoFiles", "CgoFiles", "IgnoredGoFiles", "EmbedFiles", "SFiles", "CFiles", "HFiles")


class CheckError(RuntimeError):
    """A step failed; the message says what to fix."""


def capture(args: list[str], root: Path, env: dict | None = None) -> str:
    try:
        result = subprocess.run(args, cwd=root, env=env, capture_output=True, text=True, check=False)
    except OSError as error:
        raise CheckError(f"{args[0]}: {error}") from error
    if result.returncode:
        detail = (result.stderr or result.stdout).strip()
        raise CheckError(f"{shlex.join(args)} exited {result.returncode}:\n{detail}")
    return result.stdout


def required_version(root: Path) -> str:
    """The tui version kc's go.mod requires, read without the workspace."""
    env = dict(os.environ, GOWORK="off")
    return capture(["go", "list", "-m", "-f", "{{.Version}}", MODULE], root, env=env).strip()


def packages(stream: str) -> list[dict]:
    """The objects of a `go list -json` stream, which concatenates them."""
    decoder = json.JSONDecoder()
    out, i = [], 0
    while True:
        while i < len(stream) and stream[i].isspace():
            i += 1
        if i == len(stream):
            return out
        obj, i = decoder.raw_decode(stream, i)
        out.append(obj)


def built_files(pkgs: list[dict], root: Path) -> set[str]:
    """The repository paths of the tui files in pkgs, and tui/go.mod, whose
    requirements reach kc's build."""
    files = {PREFIX + "go.mod"}
    for pkg in pkgs:
        if (pkg.get("Module") or {}).get("Path") != MODULE:
            continue
        rel = Path(pkg["Dir"]).resolve().relative_to(root.resolve())
        for field in FILE_FIELDS:
            for name in pkg.get(field) or ():
                files.add((rel / name).as_posix())
    return files


def kc_tui_packages(root: Path) -> list[dict]:
    """The tui packages kc's packages import, read through the workspace,
    so their directories are those under tui/."""
    env = dict(os.environ)
    env.pop("GOWORK", None)
    return packages(capture(["go", "list", "-deps", "-json", "./..."], root, env=env))


def changed_files(root: Path, tag: str) -> list[str]:
    capture(["git", "rev-parse", "--verify", "--quiet", tag + "^{commit}"], root)
    out = capture(["git", "diff", "--name-only", tag, "HEAD", "--", PREFIX], root)
    return [line for line in out.splitlines() if line]


def unreleased(changed: list[str], built: set[str]) -> list[str]:
    return sorted(path for path in changed if path in built)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--github", action="store_true", help="print a GitHub Actions warning")
    args = parser.parse_args(argv)
    root = Path(capture(["git", "rev-parse", "--show-toplevel"], Path.cwd()).strip())
    try:
        version = required_version(root)
        tag = PREFIX + version
        try:
            changed = changed_files(root, tag)
        except CheckError as error:
            raise CheckError(f"kc requires tui {version}, but tag {tag} is not here (fetch the tags): {error}") from error
        files = unreleased(changed, built_files(kc_tui_packages(root), root))
    except CheckError as error:
        print(f"tui-unreleased: {error}", file=sys.stderr)
        return 2
    if not files:
        print(f"tui-unreleased: the tui files kc builds with are those of {tag}")
        return 0
    listing = ", ".join(files)
    if args.github:
        print(
            f"::warning title=tui changed after {tag}::kc builds with tui files that changed after "
            f"{tag}, the tui version kc requires: {listing}. A kc release would not have these "
            "changes; tag tui and bump kc's requirement first (docs/RELEASING.md).",
        )
    else:
        print(f"tui-unreleased: changed after {tag}:")
        for path in files:
            print("  " + path)
    return 1


if __name__ == "__main__":
    sys.exit(main())
