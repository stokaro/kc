"""tui release checks use real Git repositories and a local remote, never Go or GitHub."""

from contextlib import redirect_stdout
import importlib.util
import io
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest import mock


SCRIPT = Path(__file__).resolve().parents[1] / "tui-release.py"
SPEC = importlib.util.spec_from_file_location("kc_tui_release", SCRIPT)
release = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = release
SPEC.loader.exec_module(release)

RELEASED = "# Changelog\n\n## Unreleased\n\n## v0.1.0\n\n- First.\n"


class VersionTest(unittest.TestCase):
    def test_only_plain_v0_versions_are_released(self):
        self.assertEqual(release.parse("v0.1.0"), (0, 1, 0))
        self.assertEqual(release.parse("v0.12.3"), (0, 12, 3))
        for version in ("v1.0.0", "0.1.0", "v0.01.0", "v0.1", "v0.1.0-rc.1", "v0.1.0+meta", "tui/v0.1.0"):
            with self.subTest(version=version), self.assertRaises(release.CheckError):
                release.parse(version)

    def test_latest_compares_numbers_and_skips_other_names(self):
        self.assertEqual(
            release.latest(["v0.9.0", "v0.10.0", "v0.2.5", "v0.11.0-rc.1", "junk"]), "v0.10.0",
        )
        self.assertIsNone(release.latest([]))

    def test_incompatible_changes_need_a_new_minor_version(self):
        report = "# github.com/stokaro/kc/tui/keys\n## incompatible changes\nBar: removed\n"
        self.assertTrue(release.incompatible_patch("v0.2.0", "v0.2.1", report))
        self.assertFalse(release.incompatible_patch("v0.2.0", "v0.3.0", report))
        self.assertFalse(release.incompatible_patch("v0.2.0", "v0.2.1", "## compatible changes\n"))
        self.assertFalse(release.incompatible_patch(None, "v0.1.0", report))


class ProxyTest(unittest.TestCase):
    def test_gorelease_asks_git_for_tui_and_keeps_other_entries(self):
        self.assertEqual(release.without_proxy(""), release.MODULE)
        self.assertEqual(
            release.without_proxy("example.com/private,*.corp"),
            "example.com/private,*.corp," + release.MODULE,
        )
        self.assertEqual(release.without_proxy(release.MODULE), release.MODULE)


class ChangelogTest(unittest.TestCase):
    def test_section_ends_at_the_next_heading(self):
        text = ("# Title\n\n## Unreleased\n\n## v0.2.0 (2026-12-01)\n\n### Added\n\n- B.\n\n"
                "## v0.1.0\n\n- A.\n")
        self.assertEqual(release.section(text, "v0.2.0"), "### Added\n\n- B.")
        self.assertEqual(release.section(text, "v0.1.0"), "- A.")
        self.assertEqual(release.section(text, "Unreleased"), "")
        self.assertEqual(release.section(text, "v0.3.0"), "")

    def test_a_longer_version_heading_is_not_a_match(self):
        self.assertEqual(release.section("## v0.1.01\n- B.\n## v0.1.0\n- A.\n", "v0.1.0"), "- A.")


class CheckTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix="kc-tui-release-")
        self.addCleanup(temporary.cleanup)
        base = Path(temporary.name)
        remote = base / "remote.git"
        subprocess.run(["git", "init", "-q", "--bare", str(remote)], check=True)
        self.root = base / "work"
        self.root.mkdir()
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "Release Test")
        self.git("config", "user.email", "release@example.invalid")
        self.git("config", "commit.gpgsign", "false")
        self.git("config", "tag.gpgsign", "false")
        self.git("config", "core.hooksPath", str(self.root / "absent-hooks"))
        self.git("remote", "add", "origin", str(remote))
        self.publish(RELEASED, "Initial")

    def git(self, *args):
        result = subprocess.run(
            ["git", *args], cwd=self.root, capture_output=True, text=True, check=True,
        )
        return result.stdout.strip()

    def commit(self, changelog, message):
        path = self.root / "tui/CHANGELOG.md"
        path.parent.mkdir(exist_ok=True)
        path.write_text(changelog, encoding="utf-8")
        self.git("add", "tui/CHANGELOG.md")
        self.git("commit", "-qm", message)

    def publish(self, changelog, message):
        self.commit(changelog, message)
        self.git("push", "-q", "origin", "main")
        self.git("fetch", "-q", "origin")

    def tag(self, name, annotated=True, ref="HEAD"):
        args = ["tag", "-a", name, "-m", name, ref] if annotated else ["tag", name, ref]
        self.git(*args)
        self.git("push", "-q", "origin", f"refs/tags/{name}")

    def check(self, version):
        with redirect_stdout(io.StringIO()) as output:
            release.check(self.root, version, "origin/main", "origin")
        return output.getvalue()

    def test_first_version_passes(self):
        self.assertIn("first tui version", self.check("v0.1.0"))

    def test_next_version_passes_after_a_tag_in_its_history(self):
        self.tag("tui/v0.1.0")
        self.publish(RELEASED.replace("## v0.1.0", "## v0.1.1\n\n- Fix.\n\n## v0.1.0"), "Release notes")
        self.assertIn("previous tui/v0.1.0", self.check("v0.1.1"))

    def test_annotated_and_lightweight_tags_name_their_commit(self):
        head = self.git("rev-parse", "HEAD")
        self.tag("tui/v0.1.0")
        self.tag("tui/v0.1.1", annotated=False)
        self.tag("v1.0.0")
        self.assertEqual(release.remote_tags(self.root, "origin"), {"v0.1.0": head, "v0.1.1": head})

    def test_an_existing_tag_is_refused(self):
        self.tag("tui/v0.1.0")
        with self.assertRaisesRegex(release.CheckError, "already exists"):
            self.check("v0.1.0")

    def test_the_version_must_be_above_the_latest_tag(self):
        self.tag("tui/v0.3.0")
        for version in ("v0.2.9", "v0.1.0"):
            with self.subTest(version=version), self.assertRaisesRegex(release.CheckError, "not above"):
                self.check(version)

    def test_the_commit_must_be_on_main(self):
        self.commit(RELEASED + "\n", "Not pushed")
        with self.assertRaisesRegex(release.CheckError, "not on origin/main"):
            self.check("v0.1.0")

    def test_the_previous_tag_must_be_in_the_history(self):
        self.git("switch", "-q", "-c", "side")
        self.commit(RELEASED + "\n", "Side branch")
        self.tag("tui/v0.1.0")
        self.git("switch", "-q", "main")
        self.publish(RELEASED.replace("v0.1.0", "v0.2.0"), "Main moves on")
        with self.assertRaisesRegex(release.CheckError, "not an ancestor"):
            self.check("v0.2.0")

    def test_the_changelog_needs_notes_and_an_empty_unreleased(self):
        self.publish("# Changelog\n\n## Unreleased\n\n- Pending.\n\n## v0.1.0\n\n- First.\n", "Unreleased")
        with self.assertRaisesRegex(release.CheckError, "Unreleased"):
            self.check("v0.1.0")
        with self.assertRaisesRegex(release.CheckError, "no notes"):
            self.check("v0.2.0")


class CITest(unittest.TestCase):
    def ci(self, runs, ignore=()):
        with mock.patch.object(release, "capture", return_value=runs) as capture, \
                redirect_stdout(io.StringIO()):
            release.ci(Path("."), "abc123", "stokaro/kc", list(ignore))
        self.assertIn("repos/stokaro/kc/commits/abc123/check-runs", capture.call_args.args[0])

    def test_finished_runs_that_passed_are_enough(self):
        self.ci("build\tcompleted\tsuccess\nCodeQL\tcompleted\tskipped\nlint\tcompleted\tneutral\n")

    def test_missing_pending_or_failed_runs_are_refused(self):
        for runs in ("", "build\tin_progress\t\n", "build\tcompleted\tfailure\n",
                     "build\tcompleted\tsuccess\nlint\tcompleted\tcancelled\n"):
            with self.subTest(runs=runs), self.assertRaises(release.CheckError):
                self.ci(runs)

    def test_the_running_tag_job_is_left_out(self):
        self.ci("tag tui\tin_progress\t\nbuild\tcompleted\tsuccess\n", ignore=["tag tui"])
        with self.assertRaises(release.CheckError):
            self.ci("tag tui\tin_progress\t\n", ignore=["tag tui"])


if __name__ == "__main__":
    unittest.main()
