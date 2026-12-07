import os
import sys
import tempfile
import unittest
from fractions import Fraction

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
import recipescale as r


class Format(unittest.TestCase):
    def test_values(self):
        self.assertEqual(r.format_number(Fraction(3, 2)), "1 1/2")
        self.assertEqual(r.format_number(Fraction(1, 3)), "1/3")
        self.assertEqual(r.format_number(Fraction(4)), "4")
        self.assertEqual(r.format_number(Fraction(33, 100)), "1/3")
        self.assertEqual(r.format_number(Fraction(199, 100)), "2")
        self.assertEqual(r.format_number(Fraction(7, 100)), "0.07")

    def test_parse(self):
        self.assertEqual(r.parse_number("1 1/2"), Fraction(3, 2))
        self.assertEqual(r.parse_number("0.25"), Fraction(1, 4))
        with self.assertRaises(r.RecipeError):
            r.parse_number("1/0")


class Scale(unittest.TestCase):
    def s(self, line, f, **kw):
        return r.scale_line(line, Fraction(f), **kw)

    def test_double(self):
        self.assertEqual(self.s("1 1/2 cups flour", 2), "3 cups flour")

    def test_third(self):
        self.assertEqual(self.s("1 cup milk", Fraction(1, 3)), "1/3 cup milk")

    def test_unicode(self):
        self.assertEqual(self.s("½ tsp salt", 3), "1 1/2 tsp salt")
        self.assertEqual(self.s("1½ cups rice", 2), "3 cups rice")

    def test_range(self):
        self.assertEqual(self.s("2-3 cloves garlic", 2), "4-6 cloves garlic")
        self.assertEqual(self.s("1 to 2 onions", 2), "2-4 onions")

    def test_range_mixed_uses_to(self):
        self.assertEqual(self.s("2-3 tbsp sugar", Fraction(5, 2)), "5 to 7 1/2 tbsp sugar")

    def test_bullets_kept(self):
        self.assertEqual(self.s("- 2 eggs", 2), "- 4 eggs")

    def test_no_scale_lines(self):
        self.assertEqual(self.s("2 pinches salt, to taste", 4), "2 pinches salt, to taste")

    def test_text_lines_untouched(self):
        self.assertEqual(self.s("Ingredients", 2), "Ingredients")
        self.assertEqual(self.s("", 2), "")
        self.assertEqual(self.s("350g butter", 2), "350g butter")

    def test_normalise(self):
        self.assertEqual(self.s("1 tsp vanilla", 3, normalise=True), "1 tbsp vanilla")
        self.assertEqual(self.s("2 tbsp oil", 2, normalise=True), "1/4 cup oil")
        self.assertEqual(self.s("1 cup sugar", 2, normalise=True), "2 cups sugar")

    def test_metric(self):
        self.assertEqual(self.s("1 cup milk", 1, metric=True), "235 ml milk")
        self.assertEqual(self.s("1 tsp salt", 1, metric=True), "5 ml salt")
        self.assertEqual(self.s("5 cups water", 1, metric=True), "1.18 l water")
        self.assertEqual(self.s("1 egg", 1, metric=True), "1 egg")


class Recipe(unittest.TestCase):
    def test_empty(self):
        with self.assertRaises(r.RecipeError):
            r.scale_recipe("  \n\n", Fraction(2))

    def test_multiline(self):
        out = r.scale_recipe("Pancakes\n1 cup flour\n2 eggs\n", Fraction(2))
        self.assertEqual(out, "Pancakes\n2 cups flour\n4 eggs")


class Cli(unittest.TestCase):
    def run_cli(self, argv):
        return r.main(argv)

    def test_factor_conflict(self):
        self.assertEqual(self.run_cli(["--factor", "2", "--to", "4"]), 2)

    def test_missing(self):
        self.assertEqual(self.run_cli([]), 2)

    def test_zero_factor(self):
        self.assertEqual(self.run_cli(["--factor", "0"]), 2)

    def test_bad_factor(self):
        self.assertEqual(self.run_cli(["--factor", "abc"]), 2)

    def test_missing_file(self):
        self.assertEqual(self.run_cli(["--factor", "2", "/no/such/file"]), 2)

    def test_servings(self):
        with tempfile.NamedTemporaryFile("w", suffix=".txt", delete=False) as f:
            f.write("1 cup rice\n")
        try:
            self.assertEqual(self.run_cli(["--from", "4", "--to", "6", f.name]), 0)
        finally:
            os.unlink(f.name)

    def test_negative_servings(self):
        with self.assertRaises(SystemExit):
            self.run_cli(["--from", "-1", "--to", "2"])

    def test_binary_file(self):
        with tempfile.NamedTemporaryFile("wb", delete=False) as f:
            f.write(b"\xff\xfe\x00\xff")
        try:
            self.assertEqual(self.run_cli(["--factor", "2", f.name]), 2)
        finally:
            os.unlink(f.name)


if __name__ == "__main__":
    unittest.main()
