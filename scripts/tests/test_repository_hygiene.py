from pathlib import Path
import unittest

from scripts.check_repository_hygiene import check


REPOSITORY = Path(__file__).resolve().parents[2]


class RepositoryHygieneTest(unittest.TestCase):
    def test_current_repository_is_distributable_preview_source(self) -> None:
        self.assertEqual([], check(REPOSITORY))


if __name__ == "__main__":
    unittest.main()
