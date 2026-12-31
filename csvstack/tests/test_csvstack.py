import io
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import csvstack as cs


class Base(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)

    def write(self, name, content, mode="w", **kw):
        p = os.path.join(self.dir.name, name)
        with open(p, mode, **kw) as f:
            f.write(content)
        return p

    def run_cli(self, *argv):
        out, err = io.StringIO(), io.StringIO()
        code = cs.run(list(argv), out, err)
        return code, out.getvalue(), err.getvalue()


class TestStack(Base):
    def test_reordered_columns(self):
        a = self.write("a.csv", "id,name\n1,Ann\n")
        b = self.write("b.csv", "name,id\nBob,2\n")
        cols, rows, notes = cs.stack([a, b])
        self.assertEqual(cols, ["id", "name"])
        self.assertEqual(rows, [["1", "Ann"], ["2", "Bob"]])
        self.assertEqual(notes, [])

    def test_union_of_columns(self):
        a = self.write("a.csv", "id,name\n1,Ann\n")
        b = self.write("b.csv", "id,email\n2,b@example.com\n")
        cols, rows, notes = cs.stack([a, b])
        self.assertEqual(cols, ["id", "name", "email"])
        self.assertEqual(rows, [["1", "Ann", ""], ["2", "", "b@example.com"]])
        self.assertEqual(len(notes), 2)

    def test_ignore_case_and_whitespace(self):
        a = self.write("a.csv", "ID,Name\n1,Ann\n")
        b = self.write("b.csv", " id , name \n2,Bob\n")
        cols, rows, _ = cs.stack([a, b], loose=True)
        self.assertEqual(cols, ["ID", "Name"])
        self.assertEqual(len(rows), 2)
        cols2, _, _ = cs.stack([a, b], loose=False)
        self.assertEqual(len(cols2), 4)  # case differs, so not merged

    def test_source_column(self):
        a = self.write("a.csv", "x\n1\n")
        cols, rows, _ = cs.stack([a], source_col="src")
        self.assertEqual(cols, ["x", "src"])
        self.assertEqual(rows, [["1", "a.csv"]])

    def test_source_name_clash(self):
        a = self.write("a.csv", "source_file\n1\n")
        with self.assertRaises(cs.StackError):
            cs.stack([a], source_col="source_file")

    def test_header_only_file(self):
        a = self.write("a.csv", "x,y\n")
        b = self.write("b.csv", "x,y\n1,2\n")
        cols, rows, _ = cs.stack([a, b])
        self.assertEqual(rows, [["1", "2"]])

    def test_strict_column_mismatch(self):
        a = self.write("a.csv", "x,y\n1,2\n")
        b = self.write("b.csv", "x,z\n1,2\n")
        with self.assertRaises(cs.StackError):
            cs.stack([a, b], strict=True)

    def test_ragged_rows_padded_or_strict(self):
        a = self.write("a.csv", "x,y\n1\n1,2,3\n")
        cols, rows, notes = cs.stack([a])
        self.assertEqual(rows, [["1", ""], ["1", "2"]])
        self.assertEqual(len(notes), 2)
        with self.assertRaises(cs.StackError):
            cs.stack([a], strict=True)

    def test_blank_lines_skipped(self):
        a = self.write("a.csv", "x\n\n1\n\n2\n")
        _, rows, _ = cs.stack([a])
        self.assertEqual(rows, [["1"], ["2"]])

    def test_quoted_newline_and_comma(self):
        a = self.write("a.csv", 'x,y\n"a,b","line1\nline2"\n')
        _, rows, _ = cs.stack([a])
        self.assertEqual(rows, [["a,b", "line1\nline2"]])


class TestEncodingDelimiter(Base):
    def test_bom_stripped(self):
        a = self.write("a.csv", b"\xef\xbb\xbfid,n\n1,2\n", "wb")
        cols, _, _ = cs.stack([a])
        self.assertEqual(cols, ["id", "n"])

    def test_cp1252_fallback(self):
        a = self.write("a.csv", "n\ncaf\xe9\n".encode("cp1252"), "wb")
        _, rows, _ = cs.stack([a])
        self.assertEqual(rows, [["café"]])

    def test_semicolon_and_tab_mixed(self):
        a = self.write("a.csv", "id;n\n1;a\n")
        b = self.write("b.tsv", "n\tid\nb\t2\n")
        cols, rows, _ = cs.stack([a, b])
        self.assertEqual(rows, [["1", "a"], ["2", "b"]])

    def test_explicit_delimiter(self):
        a = self.write("a.csv", "a|b\n1|2\n")
        cols, _, _ = cs.stack([a], delimiter="|")
        self.assertEqual(cols, ["a", "b"])


class TestErrors(Base):
    def test_no_files(self):
        with self.assertRaises(cs.StackError):
            cs.stack([])

    def test_missing_file(self):
        with self.assertRaises(cs.StackError) as c:
            cs.stack([os.path.join(self.dir.name, "nope.csv")])
        self.assertIn("nope.csv", str(c.exception))

    def test_empty_file(self):
        a = self.write("a.csv", "  \n")
        with self.assertRaises(cs.StackError):
            cs.stack([a])

    def test_duplicate_header(self):
        a = self.write("a.csv", "x,x\n1,2\n")
        with self.assertRaises(cs.StackError):
            cs.stack([a])

    def test_empty_header_name(self):
        a = self.write("a.csv", "x,\n1,2\n")
        with self.assertRaises(cs.StackError):
            cs.stack([a])

    def test_binary_garbage(self):
        a = self.write("a.csv", b"\x81\x8d\x8f\x90\n1\n", "wb")
        with self.assertRaises(cs.StackError):
            cs.stack([a])


class TestCli(Base):
    def test_stdout_output_and_summary(self):
        a = self.write("a.csv", "x,y\n1,2\n")
        b = self.write("b.csv", "y,x\n4,3\n")
        code, out, err = self.run_cli(a, b)
        self.assertEqual(code, 0)
        self.assertEqual(out, "x,y\n1,2\n3,4\n")
        self.assertIn("2 files, 2 rows, 2 columns", err)

    def test_output_file(self):
        a = self.write("a.csv", "x\n1\n")
        o = os.path.join(self.dir.name, "o.csv")
        code, out, _ = self.run_cli(a, "-o", o)
        self.assertEqual((code, out), (0, ""))
        with open(o) as f:
            self.assertEqual(f.read(), "x\n1\n")

    def test_refuse_overwrite_input(self):
        a = self.write("a.csv", "x\n1\n")
        code, _, err = self.run_cli(a, "-o", a)
        self.assertEqual(code, 2)
        with open(a) as f:
            self.assertEqual(f.read(), "x\n1\n")

    def test_unwritable_output(self):
        a = self.write("a.csv", "x\n1\n")
        code, _, err = self.run_cli(a, "-o", os.path.join(self.dir.name, "no", "o.csv"))
        self.assertEqual(code, 2)

    def test_error_exit_code(self):
        code, out, err = self.run_cli("missing.csv")
        self.assertEqual(code, 2)
        self.assertEqual(out, "")
        self.assertIn("missing.csv", err)

    def test_warning_exit_code_for_ragged(self):
        a = self.write("a.csv", "x,y\n1\n")
        code, _, _ = self.run_cli(a)
        self.assertEqual(code, 1)

    def test_bad_delimiter_arg(self):
        a = self.write("a.csv", "x\n1\n")
        code, _, _ = self.run_cli(a, "-d", "ab")
        self.assertEqual(code, 2)

    def test_out_delimiter_and_quoting(self):
        a = self.write("a.csv", 'x,y\n"a;b",2\n')
        code, out, _ = self.run_cli(a, "--out-delimiter", ";")
        self.assertEqual(out, 'x;y\n"a;b";2\n')

    def test_no_args_is_error(self):
        code, _, err = self.run_cli()
        self.assertEqual(code, 2)


if __name__ == "__main__":
    unittest.main()
