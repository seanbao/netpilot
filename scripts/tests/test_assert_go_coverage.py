from pathlib import Path
import tempfile
import unittest

from scripts.assert_go_coverage import (
    CoverageGateError,
    parse_cover_profile,
    parse_requirement,
)


class GoCoverageProfileTest(unittest.TestCase):
    def write_profile(self, content: str) -> Path:
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        path = Path(directory.name) / "coverage.out"
        path.write_text(content, encoding="utf-8")
        return path

    def test_counts_statements_instead_of_source_regions(self) -> None:
        result = parse_cover_profile(
            "./example",
            self.write_profile(
                "mode: atomic\n"
                "example/a.go:1.1,2.1 3 1\n"
                "example/a.go:4.1,5.1 1 0\n"
            ),
        )

        self.assertEqual(result.covered_statements, 3)
        self.assertEqual(result.total_statements, 4)
        self.assertEqual(result.percentage, 75.0)

    def test_rejects_missing_mode(self) -> None:
        with self.assertRaisesRegex(CoverageGateError, "invalid Go cover profile"):
            parse_cover_profile("./example", self.write_profile("example.go:1.1 1 1\n"))

    def test_rejects_empty_statement_set(self) -> None:
        with self.assertRaisesRegex(CoverageGateError, "no coverable statements"):
            parse_cover_profile("./example", self.write_profile("mode: atomic\n"))

    def test_parses_package_threshold(self) -> None:
        self.assertEqual(parse_requirement("./internal/example=82.5"), ("./internal/example", 82.5))

    def test_rejects_out_of_range_threshold(self) -> None:
        with self.assertRaisesRegex(Exception, "between 0 and 100"):
            parse_requirement("./internal/example=101")


if __name__ == "__main__":
    unittest.main()
