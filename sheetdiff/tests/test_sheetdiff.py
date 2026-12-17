import io
import json
import os
import sys
import tempfile
import unittest
import zipfile

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import sheetdiff as sd  # noqa: E402


def make_xlsx(path, sheets, inline=False):
    """sheets: list of (name, rows). Strings go to shared strings unless inline."""
    shared = []

    def cell(ref, v):
        if isinstance(v, bool):
            return '<c r="%s" t="b"><v>%d</v></c>' % (ref, v)
        if isinstance(v, (int, float)):
            return '<c r="%s"><v>%s</v></c>' % (ref, v)
        if v is None:
            return ""
        if inline:
            return '<c r="%s" t="inlineStr"><is><t>%s</t></is></c>' % (ref, v)
        shared.append(v)
        return '<c r="%s" t="s"><v>%d</v></c>' % (ref, len(shared) - 1)

    def col(i):
        return "ABCDEFGHIJ"[i]

    ns = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"'
    with zipfile.ZipFile(path, "w") as z:
        wb = "".join('<sheet name="%s" sheetId="%d" r:id="rId%d" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"/>' % (n, i + 1, i + 1)
                     for i, (n, _) in enumerate(sheets))
        z.writestr("xl/workbook.xml", '<workbook %s><sheets>%s</sheets></workbook>' % (ns, wb))
        rel = "".join('<Relationship Id="rId%d" Target="worksheets/sheet%d.xml"/>' % (i + 1, i + 1)
                      for i in range(len(sheets)))
        z.writestr("xl/_rels/workbook.xml.rels",
                   '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">%s</Relationships>' % rel)
        for i, (_, rows) in enumerate(sheets):
            body = ""
            for r, row in enumerate(rows, start=1):
                body += '<row r="%d">%s</row>' % (r, "".join(
                    cell("%s%d" % (col(c), r), v) for c, v in enumerate(row)))
            z.writestr("xl/worksheets/sheet%d.xml" % (i + 1),
                       '<worksheet %s><sheetData>%s</sheetData></worksheet>' % (ns, body))
        if shared:
            z.writestr("xl/sharedStrings.xml", '<sst %s>%s</sst>' % (
                ns, "".join("<si><t>%s</t></si>" % s for s in shared)))


class Base(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)

    def write(self, name, text, mode="w", enc="utf-8"):
        p = os.path.join(self.dir.name, name)
        if mode == "wb":
            with open(p, "wb") as f:
                f.write(text)
        else:
            with open(p, "w", encoding=enc, newline="") as f:
                f.write(text)
        return p

    def run_cli(self, *argv):
        out, err = io.StringIO(), io.StringIO()
        code = sd.main(list(argv), out, err)
        return code, out.getvalue(), err.getvalue()


class CompareTests(Base):
    A = [["id", "name", "qty"], ["1", "bolt", "10"], ["2", "nut", "5"], ["3", "gear", "7"]]
    B = [["id", "name", "qty"], ["1", "bolt", "12"], ["3", "gear", "7"], ["4", "cog", "1"]]

    def test_added_removed_changed(self):
        r = sd.compare(self.A, self.B, ["id"])
        self.assertEqual([x["key"] for x in r["removed"]], [["2"]])
        self.assertEqual([x["key"] for x in r["added"]], [["4"]])
        self.assertEqual(r["changed"][0]["cells"], [{"column": "qty", "old": "10", "new": "12"}])
        self.assertEqual(r["unchanged"], 1)

    def test_identical(self):
        r = sd.compare(self.A, self.A, ["id"])
        self.assertFalse(sd.has_differences(r))

    def test_row_order_irrelevant(self):
        r = sd.compare(self.A, [self.A[0]] + self.A[:0:-1], ["id"])
        self.assertFalse(sd.has_differences(r))

    def test_numbers_compare_numerically(self):
        a = [["id", "v"], ["1", "5"], ["2", "1,000"]]
        b = [["id", "v"], ["1", "5.0"], ["2", "1000"]]
        self.assertFalse(sd.has_differences(sd.compare(a, b, ["id"])))

    def test_whitespace_trimmed_case_optional(self):
        a = [["id", "v"], ["1", " Hello "]]
        b = [["id", "v"], ["1", "hello"]]
        self.assertTrue(sd.has_differences(sd.compare(a, b, ["id"])))
        self.assertFalse(sd.has_differences(sd.compare(a, b, ["id"], {"trim": True, "ignore_case": True})))

    def test_collapse_space(self):
        a = [["id", "v"], ["1", "a   b"]]
        b = [["id", "v"], ["1", "a b"]]
        self.assertTrue(sd.has_differences(sd.compare(a, b, ["id"])))
        self.assertFalse(sd.has_differences(sd.compare(a, b, ["id"], {"collapse_space": True})))

    def test_composite_key(self):
        a = [["a", "b", "v"], ["1", "x", "1"], ["1", "y", "2"]]
        b = [["a", "b", "v"], ["1", "x", "1"], ["1", "y", "3"]]
        r = sd.compare(a, b, ["a", "b"])
        self.assertEqual(r["changed"][0]["key"], ["1", "y"])

    def test_key_by_number_and_case_insensitive_name(self):
        r1 = sd.compare(self.A, self.B, ["1"])
        r2 = sd.compare(self.A, self.B, ["ID"])
        self.assertEqual(r1["added"], r2["added"])

    def test_missing_key_column(self):
        with self.assertRaises(sd.SheetError) as cm:
            sd.compare(self.A, self.B, ["nope"])
        self.assertIn("nope", str(cm.exception))

    def test_column_differences(self):
        b = [["id", "name", "price"], ["1", "bolt", "3"]]
        r = sd.compare(self.A, b, ["id"])
        self.assertEqual(r["columns_only_in_first"], ["qty"])
        self.assertEqual(r["columns_only_in_second"], ["price"])
        self.assertTrue(sd.has_differences(r))

    def test_ignore_columns(self):
        r = sd.compare(self.A, self.B, ["id"], ignore=["QTY"])
        self.assertEqual(r["changed"], [])

    def test_duplicate_and_empty_keys(self):
        a = [["id", "v"], ["1", "a"], ["1", "b"], ["", "c"]]
        r = sd.compare(a, [["id", "v"], ["1", "a"]], ["id"])
        self.assertEqual(len(r["notes"]), 2)
        self.assertFalse(r["changed"])

    def test_short_rows_padded(self):
        a = [["id", "v"], ["1"]]
        b = [["id", "v"], ["1", ""]]
        self.assertFalse(sd.has_differences(sd.compare(a, b, ["id"])))

    def test_empty_inputs(self):
        with self.assertRaises(sd.SheetError):
            sd.compare([], self.B, ["id"])
        with self.assertRaises(sd.SheetError):
            sd.compare(self.A, [], ["id"])

    def test_header_only_files(self):
        r = sd.compare([["id", "v"]], [["id", "v"], ["1", "a"]], ["id"])
        self.assertEqual(len(r["added"]), 1)


class ReadingTests(Base):
    def test_csv_semicolon_sniffed(self):
        p = self.write("a.csv", "id;name\n1;Zoë\n")
        self.assertEqual(sd.read_table(p), [["id", "name"], ["1", "Zoë"]])

    def test_csv_bom_and_cp1252(self):
        p = self.write("a.csv", "id,name\n1,caf\xe9\n".encode("cp1252"), "wb")
        self.assertEqual(sd.read_table(p)[1][1], "café")
        p2 = self.write("b.csv", "﻿id,name\n1,x\n")
        self.assertEqual(sd.read_table(p2)[0][0], "id")

    def test_csv_quoted_newline_and_blank_lines(self):
        p = self.write("a.csv", 'id,note\n1,"a\nb"\n\n,\n')
        self.assertEqual(sd.read_table(p), [["id", "note"], ["1", "a\nb"]])

    def test_tsv(self):
        p = self.write("a.tsv", "id\tname\n1\tx,y\n")
        self.assertEqual(sd.read_table(p)[1], ["1", "x,y"])

    def test_missing_file(self):
        with self.assertRaises(sd.SheetError):
            sd.read_table(os.path.join(self.dir.name, "none.csv"))

    def test_binary_rejected(self):
        p = self.write("a.csv", b"\x00\x01\x02abc", "wb")
        with self.assertRaises(sd.SheetError):
            sd.read_table(p)

    def test_xls_rejected(self):
        p = self.write("a.xls", "x")
        with self.assertRaises(sd.SheetError) as cm:
            sd.read_table(p)
        self.assertIn(".xlsx", str(cm.exception))

    def test_xlsx_shared_and_numbers(self):
        p = os.path.join(self.dir.name, "a.xlsx")
        make_xlsx(p, [("Data", [["id", "name", "ok"], [1, "bolt", True], [2, "nut", False]])])
        self.assertEqual(sd.read_table(p), [["id", "name", "ok"], ["1", "bolt", "TRUE"], ["2", "nut", "FALSE"]])

    def test_xlsx_inline_strings_and_gaps(self):
        p = os.path.join(self.dir.name, "a.xlsx")
        make_xlsx(p, [("S", [["id", None, "x"], [1, None, "z"]])], inline=True)
        self.assertEqual(sd.read_table(p), [["id", "", "x"], ["1", "", "z"]])

    def test_xlsx_sheet_selection(self):
        p = os.path.join(self.dir.name, "a.xlsx")
        make_xlsx(p, [("One", [["id"], ["1"]]), ("Two", [["id"], ["2"]])])
        self.assertEqual(sd.read_table(p, "Two")[1], ["2"])
        self.assertEqual(sd.read_table(p, "2")[1], ["2"])
        with self.assertRaises(sd.SheetError) as cm:
            sd.read_table(p, "Three")
        self.assertIn("One, Two", str(cm.exception))

    def test_xlsx_corrupt(self):
        p = self.write("a.xlsx", b"not a zip", "wb")
        with self.assertRaises(sd.SheetError):
            sd.read_table(p)

    def test_zip_that_is_not_xlsx(self):
        p = os.path.join(self.dir.name, "a.xlsx")
        with zipfile.ZipFile(p, "w") as z:
            z.writestr("hello.txt", "hi")
        with self.assertRaises(sd.SheetError):
            sd.read_table(p)


class CliTests(Base):
    def files(self):
        a = self.write("a.csv", "id,name,qty\n1,bolt,10\n2,nut,5\n")
        b = self.write("b.csv", "id,name,qty\n1,bolt,12\n3,cog,1\n")
        return a, b

    def test_differences_exit_1(self):
        a, b = self.files()
        code, out, _ = self.run_cli(a, b, "-k", "id")
        self.assertEqual(code, 1)
        self.assertIn("removed  2", out)
        self.assertIn("added    3", out)
        self.assertIn("qty: '10' -> '12'", out)
        self.assertIn("1 removed, 1 added, 1 changed, 0 unchanged", out)

    def test_identical_exit_0(self):
        a, _ = self.files()
        code, out, _ = self.run_cli(a, a, "-k", "id")
        self.assertEqual(code, 0)
        self.assertIn("0 removed", out)

    def test_csv_against_xlsx(self):
        a, _ = self.files()
        x = os.path.join(self.dir.name, "b.xlsx")
        make_xlsx(x, [("S", [["id", "name", "qty"], [1, "bolt", 10], [2, "nut", 5]])])
        code, _, _ = self.run_cli(a, x, "-k", "id")
        self.assertEqual(code, 0)

    def test_json_output(self):
        a, b = self.files()
        code, out, _ = self.run_cli(a, b, "-k", "id", "--json")
        data = json.loads(out)
        self.assertEqual(code, 1)
        self.assertEqual(data["added"][0]["key"], ["3"])

    def test_bad_key_exit_2(self):
        a, b = self.files()
        code, _, err = self.run_cli(a, b, "-k", "zzz")
        self.assertEqual(code, 2)
        self.assertIn("zzz", err)

    def test_missing_file_exit_2(self):
        a, _ = self.files()
        code, _, err = self.run_cli(a, "nope.csv", "-k", "id")
        self.assertEqual(code, 2)
        self.assertIn("cannot read", err)

    def test_empty_file_exit_2(self):
        a, _ = self.files()
        e = self.write("e.csv", "")
        code, _, err = self.run_cli(a, e, "-k", "id")
        self.assertEqual(code, 2)
        self.assertIn("no data", err)

    def test_usage_errors(self):
        a, b = self.files()
        self.assertEqual(self.run_cli(a, b)[0], 2)
        self.assertEqual(self.run_cli(a, b, "-k", " , ")[0], 2)
        self.assertEqual(self.run_cli(a, b, "-k", "id", "--limit", "0")[0], 2)

    def test_limit(self):
        rows = "id,v\n" + "".join("%d,x\n" % i for i in range(10))
        a = self.write("a.csv", "id,v\n")
        b = self.write("b.csv", rows)
        code, out, _ = self.run_cli(a, b, "-k", "id", "--limit", "3")
        self.assertIn("showing first 3 of 10", out)
        self.assertIn("10 added", out)

    def test_forced_delimiter(self):
        a = self.write("a.csv", "id|v\n1|a,b\n")
        code, out, _ = self.run_cli(a, a, "-k", "id", "--delimiter", "|")
        self.assertEqual(code, 0)


if __name__ == "__main__":
    unittest.main()
