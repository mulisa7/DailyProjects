import io
import json
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import lockscan  # noqa: E402

REG = "https://registry.npmjs.org/"


def lock(packages, version=3):
    pk = {"": {"name": "app", "version": "1.0.0"}}
    pk.update(packages)
    return {"name": "app", "lockfileVersion": version, "packages": pk}


def run(argv):
    out, err = io.StringIO(), io.StringIO()
    code = lockscan.main(argv, out, err)
    return code, out.getvalue(), err.getvalue()


class TempProject(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = self.tmp.name

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, data, name="package-lock.json"):
        p = os.path.join(self.dir, name)
        with open(p, "w") as fh:
            fh.write(data if isinstance(data, str) else json.dumps(data))
        return p


class ScanTests(unittest.TestCase):
    def test_clean_lock(self):
        d = lock({"node_modules/a": {"version": "1.0.0", "resolved": REG + "a/-/a-1.0.0.tgz",
                                     "integrity": "sha512-x"}})
        self.assertEqual(lockscan.scan(d), [])

    def test_install_script_flagged(self):
        d = lock({"node_modules/a": {"version": "1.0.0", "hasInstallScript": True,
                                     "resolved": REG + "a.tgz", "integrity": "x"}})
        f = lockscan.scan(d)
        self.assertEqual([x["kind"] for x in f], ["install-script"])
        self.assertEqual(f[0]["package"], "a")

    def test_git_dependency(self):
        d = lock({"node_modules/g": {"version": "1.0.0",
                                     "resolved": "git+ssh://git@github.com/x/g.git#abc"}})
        self.assertEqual([x["kind"] for x in lockscan.scan(d)], ["git-dependency"])

    def test_http_and_foreign(self):
        d = lock({"node_modules/h": {"version": "1", "resolved": "http://registry.npmjs.org/h.tgz",
                                     "integrity": "x"},
                  "node_modules/f": {"version": "1", "resolved": "https://example.test/f.tgz",
                                     "integrity": "x"}})
        kinds = {x["package"]: x["kind"] for x in lockscan.scan(d)}
        self.assertEqual(kinds, {"h": "insecure-url", "f": "foreign-source"})

    def test_extra_registry_trusted(self):
        d = lock({"node_modules/f": {"version": "1", "resolved": "https://npm.corp.test/f.tgz",
                                     "integrity": "x"}})
        self.assertEqual(lockscan.scan(d, lockscan.DEFAULT_REGISTRIES + ("NPM.corp.test",)), [])

    def test_missing_integrity(self):
        d = lock({"node_modules/a": {"version": "1", "resolved": REG + "a.tgz"}})
        self.assertEqual([x["kind"] for x in lockscan.scan(d)], ["no-integrity"])

    def test_local_and_link_ignored(self):
        d = lock({"node_modules/l": {"resolved": "../l", "link": True},
                  "node_modules/m": {"version": "1", "resolved": "file:../m"}})
        self.assertEqual(lockscan.scan(d), [])

    def test_nested_name_and_scope(self):
        d = lock({"node_modules/a/node_modules/@s/b": {"version": "2.0.0", "hasInstallScript": True,
                                                        "resolved": REG + "b.tgz", "integrity": "x"}})
        self.assertEqual(lockscan.scan(d)[0]["package"], "@s/b")

    def test_alias_uses_name_field(self):
        d = lock({"node_modules/alias": {"name": "real", "version": "1", "hasInstallScript": True,
                                         "resolved": REG + "r.tgz", "integrity": "x"}})
        self.assertEqual(lockscan.scan(d)[0]["package"], "real")

    def test_prod_only_skips_dev(self):
        d = lock({"node_modules/a": {"version": "1", "dev": True, "hasInstallScript": True,
                                     "resolved": REG + "a.tgz", "integrity": "x"}})
        self.assertEqual(len(lockscan.scan(d)), 1)
        self.assertEqual(lockscan.scan(d, prod_only=True), [])

    def test_v1_nested(self):
        d = {"lockfileVersion": 1, "dependencies": {
            "a": {"version": "1", "resolved": REG + "a.tgz", "integrity": "x",
                  "dependencies": {"b": {"version": "1", "resolved": "git+https://h/b.git"}}}}}
        f = lockscan.scan(d)
        self.assertEqual(f[0]["kind"], "git-dependency")
        self.assertEqual(f[0]["location"], "node_modules/a/node_modules/b")

    def test_garbage_entries_skipped(self):
        d = lock({"node_modules/a": "oops", "node_modules/b": None})
        self.assertEqual(lockscan.scan(d), [])

    def test_allow_name_and_version(self):
        d = lock({"node_modules/a": {"version": "1.0.0", "hasInstallScript": True,
                                     "resolved": REG + "a.tgz", "integrity": "x"},
                  "node_modules/b": {"version": "2.0.0", "hasInstallScript": True,
                                     "resolved": REG + "b.tgz", "integrity": "x"}})
        kept, allowed = lockscan.apply_allow(lockscan.scan(d), {"a", "b@9.9.9"})
        self.assertEqual([k["package"] for k in kept], ["b"])
        self.assertEqual(len(allowed), 1)

    def test_allow_does_not_hide_git(self):
        d = lock({"node_modules/a": {"version": "1", "resolved": "git+https://h/a.git"}})
        kept, _ = lockscan.apply_allow(lockscan.scan(d), {"a"})
        self.assertEqual(len(kept), 1)

    def test_parse_allow_comments_blank(self):
        self.assertEqual(lockscan.parse_allow(["# c", "", " esbuild ", "x@1"]), {"esbuild", "x@1"})


class CliTests(TempProject):
    def test_clean_exit_0(self):
        p = self.write(lock({"node_modules/a": {"version": "1", "resolved": REG + "a.tgz",
                                                 "integrity": "x"}}))
        code, out, _ = run([p])
        self.assertEqual(code, 0)
        self.assertIn("No findings in 1 packages", out)

    def test_empty_packages(self):
        self.write(lock({}))
        code, out, _ = run([self.dir])
        self.assertEqual(code, 0)
        self.assertIn("0 packages", out)

    def test_finding_exit_1_and_directory_arg(self):
        self.write(lock({"node_modules/a": {"version": "1", "hasInstallScript": True,
                                             "resolved": REG + "a.tgz", "integrity": "x"}}))
        code, out, _ = run([self.dir])
        self.assertEqual(code, 1)
        self.assertIn("install-script", out)

    def test_reads_script_text_from_node_modules(self):
        self.write(lock({"node_modules/a": {"version": "1", "hasInstallScript": True,
                                             "resolved": REG + "a.tgz", "integrity": "x"}}))
        os.makedirs(os.path.join(self.dir, "node_modules", "a"))
        with open(os.path.join(self.dir, "node_modules", "a", "package.json"), "w") as fh:
            json.dump({"scripts": {"postinstall": "node build.js", "test": "x"}}, fh)
        _, out, _ = run([self.dir])
        self.assertIn("postinstall: node build.js", out)
        self.assertNotIn("test: x", out)

    def test_missing_file_exit_2(self):
        code, _, err = run([os.path.join(self.dir, "nope")])
        self.assertEqual(code, 2)
        self.assertIn("no package-lock.json", err)

    def test_invalid_json_exit_2(self):
        p = self.write("{not json")
        code, _, err = run([p])
        self.assertEqual(code, 2)
        self.assertIn("not valid JSON", err)

    def test_wrong_shape_exit_2(self):
        for body in ("[]", '{"name": "x"}'):
            p = self.write(body)
            code, _, err = run([p])
            self.assertEqual(code, 2, body)
            self.assertTrue(err)

    def test_empty_file_exit_2(self):
        p = self.write("")
        self.assertEqual(run([p])[0], 2)

    def test_bad_option_exit_2(self):
        self.assertEqual(run(["--nonsense"])[0], 2)

    def test_allow_file_and_missing_allow_file(self):
        p = self.write(lock({"node_modules/a": {"version": "1", "hasInstallScript": True,
                                                 "resolved": REG + "a.tgz", "integrity": "x"}}))
        af = os.path.join(self.dir, "allow.txt")
        with open(af, "w") as fh:
            fh.write("# trusted\na\n")
        code, out, _ = run([p, "--allow-file", af])
        self.assertEqual(code, 0)
        self.assertIn("hidden by the allow list", out)
        self.assertEqual(run([p, "--allow-file", af + ".missing"])[0], 2)

    def test_json_output(self):
        p = self.write(lock({"node_modules/a": {"version": "1", "resolved": "git+https://h/a.git"}}))
        code, out, _ = run([p, "--json"])
        data = json.loads(out)
        self.assertEqual(code, 1)
        self.assertEqual(data["findings"][0]["kind"], "git-dependency")

    def test_v1_note_on_stderr(self):
        p = self.write({"lockfileVersion": 1, "dependencies": {}})
        code, _, err = run([p])
        self.assertEqual(code, 0)
        self.assertIn("lockfileVersion 1", err)

    def test_unicode_package_name(self):
        p = self.write(lock({"node_modules/caf\u00e9": {"version": "1", "hasInstallScript": True,
                                                      "resolved": REG + "c.tgz", "integrity": "x"}}))
        code, out, _ = run([p])
        self.assertEqual(code, 1)
        self.assertIn("caf\u00e9", out)


if __name__ == "__main__":
    unittest.main()
