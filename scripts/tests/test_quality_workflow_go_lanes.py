from pathlib import Path
import os
import re
import subprocess
import unittest


WORKFLOW = Path(__file__).resolve().parents[2] / ".github/workflows/quality.yml"


def job(text: str, name: str) -> str:
    start = re.search(rf"^  {re.escape(name)}:\n", text, re.MULTILINE)
    if start is None:
        raise AssertionError(f"missing job {name}")
    tail = text[start.end():]
    end = re.search(r"^  [A-Za-z][A-Za-z0-9_-]*:\n", tail, re.MULTILINE)
    return tail[:end.start()] if end else tail


class GoLaneContractTest(unittest.TestCase):
    def setUp(self):
        self.text = WORKFLOW.read_text()

    def test_complete_suites_keep_package_watchdogs_and_are_separate(self):
        normal = job(self.text, "go-tests")
        race = job(self.text, "go-race")
        coverage = job(self.text, "go-coverage")
        self.assertIn("go test -count=1 -timeout=30m ./...", normal)
        self.assertIn("go test -race -count=1 -timeout=30m ./...", race)
        self.assertIn('CGO_ENABLED: "1"', race)
        self.assertIn("make test-native-composition\n", normal)
        self.assertIn("make test-native-composition-race\n", race)
        self.assertIn("make test-mihomo-patch\n", normal)
        self.assertIn("make test-mihomo-patch-race\n", race)
        self.assertIn("scripts/assert_go_coverage.py", coverage)
        self.assertIn("make benchmark-routing", coverage)
        for lane in (normal, race, coverage):
            self.assertNotRegex(lane, r"(?:-run|-skip|-short)(?:=|\s)")
            self.assertNotIn("continue-on-error", lane)
            self.assertIn("go-version-file: go.mod", lane)
            self.assertIn("persist-credentials: false", lane)

    def test_required_check_rejects_any_missing_or_unsuccessful_lane(self):
        aggregate = job(self.text, "go")
        self.assertIn("name: Go tests, vet, and race detector", aggregate)
        self.assertIn("needs: [go-tests, go-race, go-coverage]", aggregate)
        self.assertIn("if: always()", aggregate)
        self.assertNotIn("continue-on-error", aggregate)
        script = aggregate.split("        run: |\n", 1)[1]
        script = "\n".join(line.strip() for line in script.splitlines() if line.strip())
        expected = {"TESTS_RESULT", "RACE_RESULT", "COVERAGE_RESULT"}
        self.assertEqual(set(re.findall(r'test "\$([A-Z_]+)" = success', script)), expected)
        base = {key: "success" for key in expected}
        for key in sorted(expected):
            for value in ("success", "failure", "cancelled", "skipped", ""):
                with self.subTest(lane=key, result=value):
                    env = dict(os.environ, **base)
                    env[key] = value
                    result = subprocess.run(["/bin/bash", "-eu", "-c", script], env=env,
                                            capture_output=True, check=False)
                    self.assertEqual(result.returncode == 0, value == "success")


if __name__ == "__main__":
    unittest.main()
