"""The check of tui changes after kc's required tag, on real Git repositories, never Go."""

import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[1] / "tui-unreleased.py"
SPEC = importlib.util.spec_from_file_location("kc_tui_unreleased", SCRIPT)
unreleased = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = unreleased
SPEC.loader.exec_module(unreleased)


def git(root, *args):
    subprocess.run(["git", *args], cwd=root, check=True, capture_output=True)


def write(root, path, text):
    file = Path(root) / path
    file.parent.mkdir(parents=True, exist_ok=True)
    file.write_text(text)


class PackagesTest(unittest.TestCase):
    def test_a_go_list_stream_is_split_into_its_objects(self):
        stream = json.dumps({"ImportPath": "a"}, indent="\t") + "\n" + json.dumps({"ImportPath": "b"}) + "\n"
        self.assertEqual([p["ImportPath"] for p in unreleased.packages(stream)], ["a", "b"])
        self.assertEqual(unreleased.packages(""), [])

    def test_built_files_are_the_tui_files_a_build_reads(self):
        root = Path("/repo")
        pkgs = [
            {
                "Dir": "/repo/tui/app", "Module": {"Path": unreleased.MODULE},
                "GoFiles": ["screen.go"], "IgnoredGoFiles": ["screen_windows.go"],
                "TestGoFiles": ["screen_test.go"],
            },
            {"Dir": "/repo/tui/skin", "Module": {"Path": unreleased.MODULE}, "GoFiles": ["skin.go"], "EmbedFiles": ["skins/mc.yaml"]},
            {"Dir": "/repo/internal/ui", "Module": {"Path": "github.com/stokaro/kc"}, "GoFiles": ["app.go"]},
            {"Dir": "/usr/lib/go/src/fmt", "GoFiles": ["print.go"]},
        ]
        self.assertEqual(
            unreleased.built_files(pkgs, root),
            {"tui/go.mod", "tui/app/screen.go", "tui/app/screen_windows.go", "tui/skin/skin.go", "tui/skin/skins/mc.yaml"},
        )


class ChangedTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.root = Path(self.dir.name)
        git(self.root, "init", "-q", "-b", "main")
        git(self.root, "config", "user.email", "test@example.com")
        git(self.root, "config", "user.name", "Test")
        write(self.root, "tui/app/screen.go", "package app\n")
        write(self.root, "tui/app/screen_test.go", "package app\n")
        write(self.root, "internal/ui/app.go", "package ui\n")
        git(self.root, "add", ".")
        git(self.root, "commit", "-q", "-m", "first")
        git(self.root, "tag", "tui/v0.1.0")

    def tearDown(self):
        self.dir.cleanup()

    def test_only_built_tui_files_changed_after_the_tag_count(self):
        built = {"tui/go.mod", "tui/app/screen.go"}
        self.assertEqual(unreleased.unreleased(unreleased.changed_files(self.root, "tui/v0.1.0"), built), [])
        write(self.root, "tui/app/screen_test.go", "package app\n\n// more\n")
        write(self.root, "tui/CHANGELOG.md", "# Changelog\n")
        write(self.root, "internal/ui/app.go", "package ui\n\n// more\n")
        git(self.root, "add", ".")
        git(self.root, "commit", "-q", "-m", "tests and docs")
        self.assertEqual(unreleased.unreleased(unreleased.changed_files(self.root, "tui/v0.1.0"), built), [])
        write(self.root, "tui/app/screen.go", "package app\n\n// fixed\n")
        git(self.root, "commit", "-q", "-am", "fix")
        self.assertEqual(
            unreleased.unreleased(unreleased.changed_files(self.root, "tui/v0.1.0"), built), ["tui/app/screen.go"],
        )

    def test_a_missing_tag_is_an_error(self):
        with self.assertRaises(unreleased.CheckError):
            unreleased.changed_files(self.root, "tui/v0.9.0")


if __name__ == "__main__":
    unittest.main()
