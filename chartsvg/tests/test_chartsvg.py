import io
import os
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import chartsvg as cs

CSV = "month,sales,costs\nJan,10,4\nFeb,25,8\nMar,18,9\n"


def cli(args, stdin=""):
    out, err = io.StringIO(), io.StringIO()
    code = cs.run(args, io.StringIO(stdin), out, err)
    return code, out.getvalue(), err.getvalue()


class Ticks(unittest.TestCase):
    def test_round_numbers(self):
        t, step = cs.nice_ticks(0, 97)
        self.assertEqual(t[0], 0)
        self.assertGreaterEqual(t[-1], 97)
        self.assertEqual(step, 20)

    def test_covers_range_with_negatives(self):
        t, _ = cs.nice_ticks(-3.2, 7.9)
        self.assertLessEqual(t[0], -3.2)
        self.assertGreaterEqual(t[-1], 7.9)

    def test_flat_data(self):
        t, _ = cs.nice_ticks(5, 5)
        self.assertLess(t[0], 5)
        self.assertGreater(t[-1], 5)

    def test_zero_only(self):
        t, _ = cs.nice_ticks(0, 0)
        self.assertTrue(len(t) >= 2)

    def test_small_fractions(self):
        t, step = cs.nice_ticks(0.001, 0.009)
        self.assertEqual(step, 0.002)
        self.assertEqual(cs.fmt_num(t[1], step), "0.002")

    def test_swapped_args(self):
        self.assertEqual(cs.nice_ticks(10, 0), cs.nice_ticks(0, 10))


class Parse(unittest.TestCase):
    def test_basic(self):
        labels, series = cs.parse_table(CSV)
        self.assertEqual(labels, ["Jan", "Feb", "Mar"])
        self.assertEqual(series[0], ("sales", [10, 25, 18]))
        self.assertEqual(len(series), 2)

    def test_thousands_separator_and_blank(self):
        _, s = cs.parse_table('m,v\na,"1,200"\nb,\nc,3\n')
        self.assertEqual(s[0][1], [1200, None, 3])

    def test_empty(self):
        with self.assertRaises(cs.ChartError):
            cs.parse_table("  \n")

    def test_header_only(self):
        with self.assertRaises(cs.ChartError):
            cs.parse_table("a,b\n")

    def test_single_column(self):
        with self.assertRaises(cs.ChartError):
            cs.parse_table("a\n1\n2\n")

    def test_bad_number_names_row(self):
        with self.assertRaises(cs.ChartError) as c:
            cs.parse_table("m,v\na,1\nb,oops\n")
        self.assertIn("row 3", str(c.exception))
        self.assertIn("oops", str(c.exception))

    def test_nan_rejected(self):
        with self.assertRaises(cs.ChartError):
            cs.parse_table("m,v\na,nan\n")

    def test_text_column_skipped(self):
        _, s = cs.parse_table("m,note,v\na,,1\nb,,2\n")
        self.assertEqual([n for n, _ in s], ["v"])

    def test_unknown_column(self):
        with self.assertRaises(cs.ChartError) as c:
            cs.parse_table(CSV, columns=["nope"])
        self.assertIn("sales", str(c.exception))

    def test_short_rows(self):
        _, s = cs.parse_table("m,a,b\nx,1\ny,2,3\n")
        self.assertEqual(s[1][1], [None, 3])

    def test_selected_column(self):
        _, s = cs.parse_table(CSV, columns=["costs"])
        self.assertEqual([n for n, _ in s], ["costs"])


class Render(unittest.TestCase):
    def parse(self, svg):
        return ET.fromstring(svg)

    def test_line_is_valid_xml(self):
        l, s = cs.parse_table(CSV)
        root = self.parse(cs.render_svg(l, s, "line", "Sales"))
        self.assertTrue(root.tag.endswith("svg"))
        self.assertEqual(len(root.findall(".//{*}polyline")), 2)

    def test_bar_count(self):
        l, s = cs.parse_table(CSV)
        root = self.parse(cs.render_svg(l, s, "bar"))
        bars = [r for r in root.findall(".//{*}rect") if r.find("{*}title") is not None]
        self.assertEqual(len(bars), 6)

    def test_escaping(self):
        l, s = cs.parse_table('m,v\n"<a&b>",1\nc,2\n')
        svg = cs.render_svg(l, s, "line", 'T "<x>" & y')
        root = self.parse(svg)
        self.assertIn("<a&b>", "".join(root.itertext()))

    def test_gap_breaks_line(self):
        svg = cs.render_svg(list("abcde"), [("v", [1, 2, None, 4, 5])], "line")
        self.assertEqual(svg.count("<polyline"), 2)

    def test_single_point(self):
        root = self.parse(cs.render_svg(["a"], [("v", [3])], "line"))
        self.assertEqual(len(root.findall(".//{*}circle")), 1)

    def test_negative_bars_go_below_zero(self):
        svg = cs.render_svg(["a", "b"], [("v", [-5, 5])], "bar")
        self.assertIn("-5", svg)
        self.parse(svg)

    def test_all_none(self):
        with self.assertRaises(cs.ChartError):
            cs.render_svg(["a"], [("v", [None])])

    def test_bad_kind_and_size(self):
        with self.assertRaises(cs.ChartError):
            cs.render_svg(["a"], [("v", [1])], "pie")
        with self.assertRaises(cs.ChartError):
            cs.render_svg(["a"], [("v", [1])], width=10)

    def test_many_labels_thinned(self):
        labels = [str(i) for i in range(200)]
        svg = cs.render_svg(labels, [("v", list(range(200)))], "line")
        self.assertLess(svg.count('text-anchor="middle"'), 40)


class Cli(unittest.TestCase):
    def test_stdin_to_stdout(self):
        code, out, err = cli(["-"], CSV)
        self.assertEqual(code, 0)
        self.assertTrue(out.startswith("<svg"))
        self.assertEqual(err, "")

    def test_file_in_out_with_bom(self):
        with tempfile.TemporaryDirectory() as d:
            src, dst = os.path.join(d, "a.csv"), os.path.join(d, "a.svg")
            with open(src, "w", encoding="utf-8-sig") as f:
                f.write(CSV)
            code, out, _ = cli([src, "-o", dst, "-k", "bar"])
            self.assertEqual(code, 0)
            self.assertEqual(out, "")
            ET.parse(dst)

    def test_missing_file(self):
        code, _, err = cli(["/no/such/file.csv"])
        self.assertEqual(code, 1)
        self.assertIn("chartsvg:", err)

    def test_empty_stdin(self):
        code, _, err = cli(["-"], "")
        self.assertEqual(code, 1)
        self.assertIn("empty", err)

    def test_bad_value_exit_1(self):
        code, _, err = cli(["-"], "a,b\nx,y\nz,2\n")
        self.assertEqual(code, 1)

    def test_usage_error_exit_2(self):
        code, _, _ = cli(["--kind", "pie"])
        self.assertEqual(code, 2)

    def test_multichar_delimiter(self):
        code, _, err = cli(["-d", "ab", "-"], CSV)
        self.assertEqual(code, 2)

    def test_semicolon(self):
        code, out, _ = cli(["-d", ";", "-"], "m;v\na;1\nb;2\n")
        self.assertEqual(code, 0)

    def test_invalid_utf8_file(self):
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "x.csv")
            with open(p, "wb") as f:
                f.write(b"a,b\n\xff\xfe,1\n")
            code, _, err = cli([p])
            self.assertEqual(code, 1)
            self.assertIn("UTF-8", err)

    def test_unwritable_output(self):
        code, _, err = cli(["-o", "/no/such/dir/x.svg", "-"], CSV)
        self.assertEqual(code, 1)


if __name__ == "__main__":
    unittest.main()
