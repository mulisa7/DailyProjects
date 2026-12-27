import io
import os
import tempfile
import unittest

import cmdfill as c


def run(argv):
    out, err = io.StringIO(), io.StringIO()
    code = c.main(argv, out, err)
    return code, out.getvalue(), err.getvalue()


class ParseTests(unittest.TestCase):
    def test_basic_and_comments(self):
        t, e = c.parse_templates("# hi\n\na = echo {x}\nb=ls\n")
        self.assertEqual(t, {"a": "echo {x}", "b": "ls"})
        self.assertEqual(e, [])

    def test_empty_input(self):
        self.assertEqual(c.parse_templates(""), ({}, []))
        self.assertEqual(c.parse_templates("\n  \n# only comment\n"), ({}, []))

    def test_continuation(self):
        t, _ = c.parse_templates("a = echo \\\n   {x} \\\n  done\n")
        self.assertEqual(t["a"], "echo {x} done")

    def test_errors_have_line_numbers(self):
        _, e = c.parse_templates("ok = ls\nnoequals\n1bad = x\nempty =\nok = again\nbr = echo {oops\n")
        self.assertEqual(len(e), 5)
        self.assertTrue(e[0].startswith("line 2"))
        self.assertTrue(e[1].startswith("line 3"))
        self.assertTrue(e[2].startswith("line 4"))
        self.assertIn("duplicate", e[3])
        self.assertIn("brace", e[4])

    def test_equals_in_command_kept(self):
        t, _ = c.parse_templates("a = env FOO=1 cmd\n")
        self.assertEqual(t["a"], "env FOO=1 cmd")

    def test_literal_braces_allowed(self):
        t, e = c.parse_templates("a = awk '{{print $1}}' {f}\n")
        self.assertEqual(e, [])
        self.assertEqual(c.fill(t["a"], {"f": "x"}), "awk '{print $1}' x")


class FillTests(unittest.TestCase):
    def test_quotes_values(self):
        self.assertEqual(c.fill("ls {d}", {"d": "my dir; rm -rf /"}), "ls 'my dir; rm -rf /'")

    def test_empty_value_quoted(self):
        self.assertEqual(c.fill("echo {x}", {"x": ""}), "echo ''")

    def test_raw_not_quoted(self):
        self.assertEqual(c.fill("ls {flags!raw} {d}", {"flags": "-la", "d": "a b"}), "ls -la 'a b'")

    def test_default_used_and_overridden(self):
        self.assertEqual(c.fill("ssh {u=root}@{h}", {"h": "x"}), "ssh root@x")
        self.assertEqual(c.fill("ssh {u=root}@{h}", {"h": "x", "u": "me"}), "ssh me@x")

    def test_repeated_variable(self):
        self.assertEqual(c.fill("cp {f} {f}.bak", {"f": "a b"}), "cp 'a b' 'a b'.bak")

    def test_default_on_second_use_applies(self):
        self.assertEqual(c.fill("a {x} {x=7}", {}), "a 7 7")

    def test_missing(self):
        with self.assertRaises(c.CmdfillError) as cm:
            c.fill("a {x} {y} {z=1}", {})
        self.assertIn("x, y", str(cm.exception))

    def test_unknown(self):
        with self.assertRaises(c.CmdfillError) as cm:
            c.fill("a {x}", {"x": "1", "q": "2"})
        self.assertIn("q", str(cm.exception))

    def test_unknown_when_no_vars(self):
        with self.assertRaises(c.CmdfillError) as cm:
            c.fill("ls", {"q": "2"})
        self.assertIn("takes none", str(cm.exception))

    def test_value_containing_braces_not_reprocessed(self):
        self.assertEqual(c.fill("echo {x}", {"x": "{y}"}), "echo '{y}'")

    def test_value_with_doubled_braces_kept(self):
        self.assertEqual(c.fill("echo {x}", {"x": "{{a}}"}), "echo '{{a}}'")

    def test_value_with_control_chars_kept(self):
        self.assertEqual(c.fill("echo {x}", {"x": "\x00L"}), "echo '\x00L'")


class AssignTests(unittest.TestCase):
    def test_ok(self):
        self.assertEqual(c.parse_assignments(["a=1", "b=x=y", "c="]), {"a": "1", "b": "x=y", "c": ""})

    def test_bad(self):
        for bad in (["novalue"], ["1x=2"], ["a=1", "a=2"], ["=x"]):
            with self.assertRaises(c.CmdfillError):
                c.parse_assignments(bad)


class CliTests(unittest.TestCase):
    def setUp(self):
        self.d = tempfile.TemporaryDirectory()
        self.path = os.path.join(self.d.name, "t.txt")
        with open(self.path, "w") as f:
            f.write("greet = echo hello {who=world}\nbackup = tar czf {out} {src}\n")

    def tearDown(self):
        self.d.cleanup()

    def test_list(self):
        code, out, _ = run(["-f", self.path, "list"])
        self.assertEqual(code, 0)
        self.assertIn("greet", out)
        self.assertIn("who=world", out)
        self.assertIn("out src", out)

    def test_list_empty_file(self):
        open(self.path, "w").close()
        code, out, _ = run(["-f", self.path, "list"])
        self.assertEqual((code, out.strip()), (0, "no templates defined"))

    def test_show(self):
        code, out, _ = run(["-f", self.path, "show", "backup"])
        self.assertEqual(code, 0)
        self.assertIn("tar czf {out} {src}", out)

    def test_fill(self):
        code, out, _ = run(["-f", self.path, "fill", "backup", "out=a b.tgz", "src=/tmp"])
        self.assertEqual(code, 0)
        self.assertEqual(out.strip(), "tar czf 'a b.tgz' /tmp")

    def test_run_executes_and_returns_exit_code(self):
        with open(self.path, "w") as f:
            f.write("fail = sh -c 'exit 3'\nok = true\n")
        self.assertEqual(run(["-f", self.path, "run", "fail"])[0], 3)
        self.assertEqual(run(["-f", self.path, "run", "ok"])[0], 0)

    def test_run_injection_is_inert(self):
        marker = os.path.join(self.d.name, "pwned")
        with open(self.path, "w") as f:
            f.write("say = echo {x}\n")
        run(["-f", self.path, "run", "say", f"x=hi; touch {marker}"])
        self.assertFalse(os.path.exists(marker))

    def test_dry_run_does_not_execute(self):
        marker = os.path.join(self.d.name, "m")
        with open(self.path, "w") as f:
            f.write("mk = touch {f}\n")
        code, out, _ = run(["-f", self.path, "run", "-n", "mk", f"f={marker}"])
        self.assertEqual(code, 0)
        self.assertFalse(os.path.exists(marker))
        self.assertIn("touch", out)

    def test_missing_file(self):
        code, _, err = run(["-f", os.path.join(self.d.name, "nope"), "list"])
        self.assertEqual(code, 2)
        self.assertIn("not found", err)

    def test_unknown_template_hint(self):
        code, _, err = run(["-f", self.path, "show", "gree"])
        self.assertEqual(code, 2)
        self.assertIn("no template named", err)
        code, _, err = run(["-f", self.path, "show", "greeting"])
        self.assertIn("similar: greet", err)

    def test_missing_variable_exit_2(self):
        code, _, err = run(["-f", self.path, "fill", "backup", "out=x"])
        self.assertEqual(code, 2)
        self.assertIn("src", err)

    def test_bad_file_reports_all_errors(self):
        with open(self.path, "w") as f:
            f.write("junk\nalso junk\n")
        code, _, err = run(["-f", self.path, "list"])
        self.assertEqual(code, 2)
        self.assertIn("line 1", err)
        self.assertIn("line 2", err)

    def test_env_var_file(self):
        os.environ[c.ENV_FILE] = self.path
        try:
            code, out, _ = run(["fill", "greet"])
        finally:
            del os.environ[c.ENV_FILE]
        self.assertEqual((code, out.strip()), (0, "echo hello world"))

    def test_non_utf8_file(self):
        with open(self.path, "wb") as f:
            f.write(b"a = echo \xff\xfe\n")
        code, _, err = run(["-f", self.path, "list"])
        self.assertEqual(code, 2)
        self.assertIn("cannot read", err)


if __name__ == "__main__":
    unittest.main()
