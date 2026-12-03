import io
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import boilersync  # noqa: E402


def write(base, rel, text, binary=False):
    path = os.path.join(base, *rel.split("/"))
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as fh:
        fh.write(text if binary else text.encode())


def read(base, rel):
    with open(os.path.join(base, *rel.split("/")), "rb") as fh:
        return fh.read()


def cli(*argv):
    out, err = io.StringIO(), io.StringIO()
    code = boilersync.run(list(argv), out, err)
    return code, out.getvalue(), err.getvalue()


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.canon = os.path.join(self.tmp.name, "canon")
        self.t1 = os.path.join(self.tmp.name, "t1")
        for d in (self.canon, self.t1):
            os.makedirs(d)
        write(self.canon, ".editorconfig", "root = true\n")
        write(self.canon, ".github/ci.yml", "name: ci\n")


class TestCheck(Base):
    def test_in_sync(self):
        write(self.t1, ".editorconfig", "root = true\n")
        write(self.t1, ".github/ci.yml", "name: ci\n")
        code, out, _ = cli("check", self.canon, self.t1)
        self.assertEqual(code, 0)
        self.assertIn("2/2 in sync", out)

    def test_missing_and_modified(self):
        write(self.t1, ".editorconfig", "root = false\n")
        code, out, _ = cli("check", self.canon, self.t1)
        self.assertEqual(code, 1)
        self.assertIn("modified .editorconfig", out)
        self.assertIn("missing  .github/ci.yml", out)

    def test_crlf_ignored_by_default(self):
        write(self.t1, ".editorconfig", "root = true\r\n")
        write(self.t1, ".github/ci.yml", "name: ci\r\n")
        self.assertEqual(cli("check", self.canon, self.t1)[0], 0)

    def test_strict_eol(self):
        write(self.t1, ".editorconfig", "root = true\r\n")
        write(self.t1, ".github/ci.yml", "name: ci\n")
        self.assertEqual(cli("check", "--strict-eol", self.canon, self.t1)[0], 1)

    def test_json_output(self):
        import json
        code, out, _ = cli("check", "--json", self.canon, self.t1)
        data = json.loads(out)
        self.assertEqual(code, 1)
        self.assertEqual({e["status"] for e in data[self.t1]}, {"missing"})

    def test_multiple_targets(self):
        t2 = os.path.join(self.tmp.name, "t2")
        os.makedirs(t2)
        for rel, text in ((".editorconfig", "root = true\n"), (".github/ci.yml", "name: ci\n")):
            write(self.t1, rel, text)
        code, out, _ = cli("check", self.canon, self.t1, t2)
        self.assertEqual(code, 1)
        self.assertIn("0/2 in sync", out)
        self.assertIn("2/2 in sync", out)


class TestErrors(Base):
    def test_missing_canonical(self):
        code, _, err = cli("check", os.path.join(self.tmp.name, "nope"), self.t1)
        self.assertEqual(code, 2)
        self.assertIn("canonical directory not found", err)

    def test_missing_target(self):
        code, _, err = cli("check", self.canon, os.path.join(self.tmp.name, "nope"))
        self.assertEqual(code, 2)
        self.assertIn("target directory not found", err)

    def test_empty_canonical(self):
        empty = os.path.join(self.tmp.name, "empty")
        os.makedirs(empty)
        code, _, err = cli("check", empty, self.t1)
        self.assertEqual(code, 2)
        self.assertIn("no managed files", err)

    def test_target_same_as_canonical(self):
        code, _, err = cli("check", self.canon, self.canon)
        self.assertEqual(code, 2)
        self.assertIn("same directory", err)

    def test_unknown_command(self):
        with self.assertRaises(SystemExit) as cm:
            cli("frobnicate", self.canon, self.t1)
        self.assertEqual(cm.exception.code, 2)

    def test_include_matching_nothing(self):
        code, _, err = cli("check", "--include", "*.zzz", self.canon, self.t1)
        self.assertEqual(code, 2)


class TestFilters(Base):
    def test_ignore_file(self):
        write(self.canon, ".boilersyncignore", "# comment\n*.yml\n")
        code, out, _ = cli("check", self.canon, self.t1)
        self.assertIn("0/1 in sync", out)
        self.assertNotIn("ci.yml", out)
        self.assertNotIn(".boilersyncignore", out)

    def test_include_and_exclude(self):
        code, out, _ = cli("check", "--include", "*.yml", self.canon, self.t1)
        self.assertIn("0/1", out)
        code, out, _ = cli("check", "--exclude", ".github/*", self.canon, self.t1)
        self.assertIn("0/1", out)
        self.assertNotIn("ci.yml", out)

    def test_skips_git_dir(self):
        write(self.canon, ".git/config", "x")
        self.assertEqual(boilersync.list_canonical(self.canon),
                         [".editorconfig", ".github/ci.yml"])


class TestDiff(Base):
    def test_diff_shows_change(self):
        write(self.t1, ".editorconfig", "root = false\n")
        write(self.t1, ".github/ci.yml", "name: ci\n")
        code, out, _ = cli("diff", self.canon, self.t1)
        self.assertEqual(code, 1)
        self.assertIn("-root = false", out)
        self.assertIn("+root = true", out)

    def test_diff_missing_file_all_added(self):
        write(self.t1, ".editorconfig", "root = true\n")
        _, out, _ = cli("diff", self.canon, self.t1)
        self.assertIn("+name: ci", out)

    def test_diff_binary(self):
        write(self.canon, "logo.png", b"\x89PNG\x00\x01", binary=True)
        write(self.t1, "logo.png", b"\x89PNG\x00\x02", binary=True)
        _, out, _ = cli("diff", "--include", "logo.png", self.canon, self.t1)
        self.assertIn("Binary files differ", out)


class TestApply(Base):
    def test_apply_creates_and_overwrites(self):
        write(self.t1, ".editorconfig", "root = false\n")
        code, out, _ = cli("apply", self.canon, self.t1)
        self.assertEqual(code, 0)
        self.assertEqual(read(self.t1, ".editorconfig"), b"root = true\n")
        self.assertEqual(read(self.t1, ".github/ci.yml"), b"name: ci\n")
        self.assertEqual(cli("check", self.canon, self.t1)[0], 0)
        self.assertIn("overwritten .editorconfig", out)

    def test_dry_run_changes_nothing(self):
        code, out, _ = cli("apply", "--dry-run", self.canon, self.t1)
        self.assertIn("would create", out)
        self.assertFalse(os.path.exists(os.path.join(self.t1, ".editorconfig")))

    def test_backup(self):
        write(self.t1, ".editorconfig", "mine\n")
        cli("apply", "--backup", self.canon, self.t1)
        self.assertEqual(read(self.t1, ".editorconfig.bak"), b"mine\n")

    def test_only_missing_keeps_local(self):
        write(self.t1, ".editorconfig", "mine\n")
        cli("apply", "--only-missing", self.canon, self.t1)
        self.assertEqual(read(self.t1, ".editorconfig"), b"mine\n")
        self.assertTrue(os.path.exists(os.path.join(self.t1, ".github", "ci.yml")))

    def test_already_in_sync(self):
        write(self.t1, ".editorconfig", "root = true\n")
        write(self.t1, ".github/ci.yml", "name: ci\n")
        _, out, _ = cli("apply", self.canon, self.t1)
        self.assertIn("already in sync", out)

    def test_empty_file_synced(self):
        write(self.canon, "empty.txt", "")
        cli("apply", "--include", "empty.txt", self.canon, self.t1)
        self.assertEqual(read(self.t1, "empty.txt"), b"")


if __name__ == "__main__":
    unittest.main()
