import io
import json
import os
import stat
import tempfile
import unittest

import sshcfglint as s


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.home = self.tmp.name
        self.ssh = os.path.join(self.home, ".ssh")
        os.makedirs(self.ssh)

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, name, text, mode=0o600):
        p = os.path.join(self.ssh, name)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "w") as fh:
            fh.write(text)
        os.chmod(p, mode)
        return p

    def lint(self, text, check_mode=False):
        p = self.write("config", text)
        return s.lint_text(p, text, self.home, self.ssh, check_mode)

    def codes(self, text):
        return [f.code for f in self.lint(text)]


class ParsingTests(Base):
    def test_clean_config(self):
        self.assertEqual(self.codes("Host a\n  HostName a.example.com\n  User bob\n"), [])

    def test_equals_syntax_and_comments(self):
        self.assertEqual(self.codes("# c\n\nHost=a\n  HostName = a.example.com\n"), [])

    def test_missing_argument(self):
        self.assertEqual(self.codes("Host a\n  User\n"), ["E001"])

    def test_unbalanced_quote(self):
        f = self.lint('Host a\n  RemoteCommand "echo\n')
        self.assertEqual([x.code for x in f], ["E001"])
        self.assertEqual(f[0].line, 2)

    def test_quoted_value_ok(self):
        self.assertEqual(self.codes('Host a\n  RemoteCommand "echo hi"\n'), [])

    def test_unknown_keyword(self):
        self.assertEqual(self.codes("Host a\n  HostNmae x\n"), ["W010"])

    def test_keywords_case_insensitive(self):
        self.assertEqual(self.codes("host a\n  hostname x\n  USER y\n"), [])

    def test_ignore_unknown(self):
        self.assertEqual(self.codes("IgnoreUnknown UseKeychain\nHost a\n  UseKeychain yes\n"), [])

    def test_empty_via_main(self):
        p = self.write("config", "  \n")
        err = io.StringIO()
        self.assertEqual(s.main([p, "--home", self.home], stderr=err), 0)
        self.assertIn("empty", err.getvalue())


class DuplicateTests(Base):
    def test_duplicate_host(self):
        self.assertIn("W020", self.codes("Host a\n  User x\nHost a\n  Port 1\n"))

    def test_duplicate_option_in_block(self):
        f = self.lint("Host a\n  User x\n  User y\n")
        self.assertEqual([(x.code, x.line) for x in f], [("W021", 3)])

    def test_cumulative_options_not_flagged(self):
        self.assertEqual(self.codes("Host a\n  LocalForward 1 h:1\n  LocalForward 2 h:2\n"), [])

    def test_shadowed_by_wildcard_first(self):
        text = "Host *\n  User root\nHost prod\n  User deploy\n"
        f = self.lint(text)
        self.assertEqual([(x.code, x.line) for x in f], [("W022", 4)])

    def test_shadowed_by_global_section(self):
        f = self.lint("User root\nHost prod\n  User deploy\n")
        self.assertEqual([x.code for x in f], ["W022"])

    def test_same_value_not_flagged(self):
        self.assertEqual(self.codes("Host *\n  User a\nHost prod\n  User a\n"), [])

    def test_wildcard_last_is_fine(self):
        self.assertEqual(self.codes("Host prod\n  User deploy\nHost *\n  User root\n"), [])

    def test_negated_pattern_excludes(self):
        text = "Host * !prod\n  User root\nHost prod\n  User deploy\n"
        self.assertEqual(self.codes(text), [])

    def test_match_blocks_ignored_for_shadowing(self):
        text = "Match all\n  User root\nHost prod\n  User deploy\n"
        self.assertEqual(self.codes(text), [])


class OptionTests(Base):
    def test_strict_host_key_off(self):
        self.assertEqual(self.codes("Host a\n  StrictHostKeyChecking no\n"), ["W040"])

    def test_known_hosts_devnull(self):
        self.assertEqual(self.codes("Host a\n  UserKnownHostsFile /dev/null\n"), ["W041"])

    def test_forward_agent_info(self):
        self.assertEqual(self.codes("Host a\n  ForwardAgent yes\n"), ["I070"])

    def test_identity_missing(self):
        f = self.lint("Host a\n  IdentityFile ~/.ssh/nope\n")
        self.assertEqual([x.code for x in f], ["W030"])

    def test_identity_exists_ok(self):
        self.write("id_ok", "k", 0o600)
        self.assertEqual(self.codes("Host a\n  IdentityFile ~/.ssh/id_ok\n"), [])

    def test_identity_open_permissions(self):
        self.write("id_open", "k", 0o644)
        self.assertEqual(self.codes("Host a\n  IdentityFile ~/.ssh/id_open\n"), ["W032"])

    def test_identity_pub(self):
        self.write("id.pub", "k", 0o644)
        self.assertEqual(self.codes("Host a\n  IdentityFile ~/.ssh/id.pub\n"), ["W031"])

    def test_identity_tokens_and_none_skipped(self):
        self.assertEqual(self.codes("Host a\n  IdentityFile ~/.ssh/%r_key\n  IdentityFile none\n"), [])

    def test_identity_relative_skipped(self):
        self.assertEqual(self.codes("Host a\n  IdentityFile keys/x\n"), [])


class ProxyTests(Base):
    def test_cycle(self):
        text = "Host a\n  ProxyJump b\nHost b\n  ProxyJump a\n"
        f = self.lint(text)
        self.assertEqual([x.code for x in f], ["E050"])

    def test_self_loop(self):
        self.assertEqual(self.codes("Host a\n  ProxyJump me@a:2222\n"), ["E050"])

    def test_chain_without_cycle(self):
        text = "Host a\n  ProxyJump b\nHost b\n  ProxyJump c\nHost c\n  HostName c.example.com\n"
        self.assertEqual(self.codes(text), [])

    def test_none_and_unknown_hops(self):
        self.assertEqual(self.codes("Host a\n  ProxyJump bastion.example.com,none\n"), [])


class IncludeTests(Base):
    def test_include_relative_to_base(self):
        self.write("conf.d/x.conf", "Host inc\n  Bogus 1\n")
        f = self.lint("Include conf.d/*.conf\n")
        self.assertEqual([x.code for x in f], ["W010"])
        self.assertTrue(f[0].file.endswith("x.conf"))

    def test_include_no_match(self):
        self.assertEqual(self.codes("Include nothing/*.conf\n"), ["W060"])

    def test_include_cycle(self):
        self.write("a.conf", "Include b.conf\n")
        self.write("b.conf", "Include a.conf\n")
        self.assertIn("E061", self.codes("Include a.conf\n"))

    def test_include_self(self):
        self.assertIn("E061", self.codes("Include config\n"))

    def test_included_blocks_participate_in_shadowing(self):
        self.write("g.conf", "Host *\n  User root\n")
        self.assertEqual(self.codes("Include g.conf\nHost prod\n  User deploy\n"), ["W022"])


class FileModeAndCliTests(Base):
    def test_group_writable_config(self):
        p = self.write("config", "Host a\n", 0o664)
        f = s.lint_text(p, "Host a\n", self.home, self.ssh, True)
        self.assertEqual([x.code for x in f], ["E070"])

    def run_main(self, argv, stdin=""):
        out, err = io.StringIO(), io.StringIO()
        code = s.main(argv, stdin=io.StringIO(stdin), stdout=out, stderr=err)
        return code, out.getvalue(), err.getvalue()

    def test_missing_file(self):
        code, _, err = self.run_main([os.path.join(self.home, "nope"), "--home", self.home])
        self.assertEqual(code, 2)
        self.assertIn("cannot read", err)

    def test_directory_arg(self):
        code, _, err = self.run_main([self.ssh, "--home", self.home])
        self.assertEqual(code, 2)

    def test_bad_flag(self):
        code, _, _ = self.run_main(["--nope"])
        self.assertEqual(code, 2)

    def test_default_path_and_clean(self):
        self.write("config", "Host a\n  User x\n")
        code, out, _ = self.run_main(["--home", self.home])
        self.assertEqual((code, out.strip()), (0, "no problems found"))

    def test_stdin(self):
        code, out, _ = self.run_main(["-", "--home", self.home], "Host a\n  Bad 1\n")
        self.assertEqual(code, 0)
        self.assertIn("<stdin>:2: warning W010", out)

    def test_exit_codes_and_strict(self):
        p = self.write("config", "Host a\n  Bad 1\n")
        self.assertEqual(self.run_main([p, "--home", self.home])[0], 0)
        self.assertEqual(self.run_main([p, "--home", self.home, "--strict"])[0], 1)
        p2 = self.write("config", "Host a\n  User\n")
        self.assertEqual(self.run_main([p2, "--home", self.home])[0], 1)

    def test_json_output_and_min_severity(self):
        p = self.write("config", "Host a\n  ForwardAgent yes\n  Bad 1\n")
        _, out, _ = self.run_main([p, "--home", self.home, "--json"])
        self.assertEqual({d["code"] for d in json.loads(out)}, {"I070", "W010"})
        _, out, _ = self.run_main([p, "--home", self.home, "--json", "--min-severity", "warning"])
        self.assertEqual([d["code"] for d in json.loads(out)], ["W010"])

    def test_binary_garbage_does_not_crash(self):
        p = os.path.join(self.ssh, "config")
        with open(p, "wb") as fh:
            fh.write(b"\xff\xfe\x00Host \x80\n")
        os.chmod(p, 0o600)
        code, _, _ = self.run_main([p, "--home", self.home])
        self.assertIn(code, (0, 1))


if __name__ == "__main__":
    unittest.main()
