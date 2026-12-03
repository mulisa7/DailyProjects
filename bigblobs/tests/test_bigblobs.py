import json
import os
import subprocess
import sys
import tempfile
import unittest
from io import StringIO
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import bigblobs  # noqa: E402


def git(repo, *args):
    env = dict(os.environ, GIT_AUTHOR_NAME="Sam Test", GIT_AUTHOR_EMAIL="sam@example.com",
               GIT_COMMITTER_NAME="Sam Test", GIT_COMMITTER_EMAIL="sam@example.com",
               GIT_AUTHOR_DATE="2024-03-05T10:00:00", GIT_COMMITTER_DATE="2024-03-05T10:00:00")
    subprocess.run(["git", "-C", repo] + list(args), check=True, capture_output=True, env=env)


def write(repo, name, size, seed=b"a"):
    path = os.path.join(repo, name)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    # incompressible-ish but deterministic content, unique per seed
    with open(path, "wb") as f:
        f.write((seed * 64 + b"\n") * (size // 65 + 1))


class RepoCase(unittest.TestCase):
    def setUp(self):
        # the machine running the tests may keep temp dirs inside another repo
        ceiling = mock.patch.dict(os.environ, {"GIT_CEILING_DIRECTORIES": os.path.dirname(tempfile.gettempdir())})
        ceiling.start()
        self.addCleanup(ceiling.stop)
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = self.tmp.name
        git(self.repo, "init", "-q")
        git(self.repo, "config", "commit.gpgsign", "false")

    def tearDown(self):
        self.tmp.cleanup()

    def commit(self, msg):
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-q", "-m", msg)


class ParseSizeTests(unittest.TestCase):
    def test_units(self):
        self.assertEqual(bigblobs.parse_size("500k"), 512000)
        self.assertEqual(bigblobs.parse_size("2M"), 2 * 1024 * 1024)
        self.assertEqual(bigblobs.parse_size("1.5g"), int(1.5 * 1024 ** 3))
        self.assertEqual(bigblobs.parse_size("123"), 123)
        self.assertEqual(bigblobs.parse_size(" 10 KB "), 10240)

    def test_bad(self):
        for bad in ("", "abc", "12x", "-5", "1..2M"):
            with self.assertRaises(bigblobs.BigBlobsError):
                bigblobs.parse_size(bad)

    def test_human(self):
        self.assertEqual(bigblobs.human(0), "0 B")
        self.assertEqual(bigblobs.human(1536), "1.5 KB")
        self.assertEqual(bigblobs.human(5 * 1024 ** 2), "5.0 MB")


class AnalyseTests(RepoCase):
    def test_orders_by_size_and_reports_origin(self):
        write(self.repo, "small.txt", 1000, b"s")
        write(self.repo, "data/big.bin", 50000, b"b")
        self.commit("add data files")
        rows = bigblobs.analyse(self.repo)
        self.assertEqual([r["path"] for r in rows], ["data/big.bin", "small.txt"])
        self.assertTrue(rows[0]["in_head"])
        self.assertEqual(rows[0]["introduced"]["author"], "Sam Test")
        self.assertEqual(rows[0]["introduced"]["date"], "2024-03-05")
        self.assertEqual(rows[0]["introduced"]["subject"], "add data files")

    def test_deleted_file_is_history_only(self):
        write(self.repo, "old.zip", 40000, b"z")
        self.commit("add zip")
        os.remove(os.path.join(self.repo, "old.zip"))
        write(self.repo, "keep.txt", 500, b"k")
        self.commit("remove zip")
        rows = bigblobs.analyse(self.repo, history_only=True)
        self.assertEqual([r["path"] for r in rows], ["old.zip"])
        self.assertFalse(rows[0]["in_head"])
        both = bigblobs.analyse(self.repo)
        self.assertEqual(len(both), 2)

    def test_min_size_and_top(self):
        for i in range(4):
            write(self.repo, "f%d.bin" % i, 10000 * (i + 1), bytes([97 + i]))
        self.commit("files")
        self.assertEqual(len(bigblobs.analyse(self.repo, top=2)), 2)
        rows = bigblobs.analyse(self.repo, top=0, min_size=25000)
        self.assertEqual({r["path"] for r in rows}, {"f2.bin", "f3.bin"})
        self.assertEqual(bigblobs.analyse(self.repo, min_size=10 ** 9), [])

    def test_by_path_sums_versions(self):
        write(self.repo, "model.bin", 20000, b"1")
        self.commit("v1")
        write(self.repo, "model.bin", 30000, b"2")
        self.commit("v2")
        rows = bigblobs.analyse(self.repo, by_path=True)
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["versions"], 2)
        self.assertGreater(rows[0]["size"], 50000)
        self.assertTrue(rows[0]["in_head"])

    def test_blob_on_other_branch_is_found(self):
        write(self.repo, "a.txt", 100, b"a")
        self.commit("base")
        git(self.repo, "checkout", "-q", "-b", "feature")
        write(self.repo, "video.mp4", 60000, b"v")
        self.commit("add video")
        git(self.repo, "checkout", "-q", "-")
        rows = bigblobs.analyse(self.repo)
        self.assertEqual(rows[0]["path"], "video.mp4")
        self.assertFalse(rows[0]["in_head"])

    def test_same_content_two_names(self):
        write(self.repo, "one.bin", 20000, b"q")
        write(self.repo, "two.bin", 20000, b"q")
        self.commit("dupes")
        rows = bigblobs.analyse(self.repo)
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["other_paths"], ["two.bin"])

    def test_empty_repo(self):
        self.assertEqual(bigblobs.analyse(self.repo), [])

    def test_filename_with_spaces(self):
        write(self.repo, "my videos/clip one.mov", 30000, b"m")
        self.commit("spaces")
        rows = bigblobs.analyse(self.repo)
        self.assertEqual(rows[0]["path"], "my videos/clip one.mov")
        self.assertTrue(rows[0]["in_head"])

    def test_not_a_repo(self):
        os.environ["GIT_CEILING_DIRECTORIES"] = os.path.dirname(tempfile.gettempdir())
        with tempfile.TemporaryDirectory() as d:
            with self.assertRaises(bigblobs.BigBlobsError):
                bigblobs.analyse(d)

    def test_missing_path(self):
        with self.assertRaises(bigblobs.BigBlobsError):
            bigblobs.analyse(os.path.join(self.repo, "nope"))


class CliTests(RepoCase):
    def run_cli(self, *argv):
        out, err = StringIO(), StringIO()
        with mock.patch("sys.stdout", out), mock.patch("sys.stderr", err):
            code = bigblobs.main(list(argv))
        return code, out.getvalue(), err.getvalue()

    def test_table_output(self):
        write(self.repo, "big.bin", 30000, b"x")
        self.commit("big")
        code, out, _ = self.run_cli(self.repo)
        self.assertEqual(code, 0)
        self.assertIn("big.bin", out)
        self.assertIn("in HEAD", out)
        self.assertIn("by Sam Test", out)

    def test_json_output(self):
        write(self.repo, "big.bin", 30000, b"x")
        self.commit("big")
        code, out, _ = self.run_cli(self.repo, "--json")
        data = json.loads(out)
        self.assertEqual(data[0]["path"], "big.bin")
        self.assertEqual(code, 0)

    def test_fail_over(self):
        write(self.repo, "big.bin", 30000, b"x")
        self.commit("big")
        self.assertEqual(self.run_cli(self.repo, "--fail-over", "10k")[0], 1)
        self.assertEqual(self.run_cli(self.repo, "--fail-over", "1M")[0], 0)

    def test_fail_over_ignores_head_when_history_only(self):
        write(self.repo, "big.bin", 30000, b"x")
        self.commit("big")
        self.assertEqual(self.run_cli(self.repo, "--fail-over", "10k", "--history-only")[0], 0)

    def test_empty_repo_message(self):
        code, out, _ = self.run_cli(self.repo)
        self.assertEqual(code, 0)
        self.assertIn("No blobs matched", out)

    def test_bad_args_exit_2(self):
        code, _, err = self.run_cli(self.repo, "--min-size", "lots")
        self.assertEqual(code, 2)
        self.assertIn("bad size", err)
        self.assertEqual(self.run_cli(self.repo, "--top", "-1")[0], 2)

    def test_not_a_repo_exit_2(self):
        with tempfile.TemporaryDirectory() as d:
            code, _, err = self.run_cli(d)
        self.assertEqual(code, 2)
        self.assertIn("not a git repository", err)


if __name__ == "__main__":
    unittest.main()
