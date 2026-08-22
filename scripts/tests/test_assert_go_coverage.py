from contextlib import redirect_stderr, redirect_stdout
from io import StringIO
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from scripts.assert_go_coverage import (
    DEFAULT_REQUIREMENTS,
    CoverageGateError,
    CoverageResult,
    main,
    parse_cover_profile,
    parse_requirement,
    run_coverage,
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


class GoCoverageMakefileTest(unittest.TestCase):
    def setUp(self) -> None:
        self.makefile = (Path(__file__).resolve().parents[2] / "Makefile").read_text(
            encoding="utf-8"
        )

    def target(self, name: str) -> str:
        return self.makefile.split(f"{name}:\n", 1)[1].split("\n\n", 1)[0]

    def test_complete_host_composition_targets_preserve_all_cases(self) -> None:
        for name, race in (
            ("test-native-composition", False),
            ("test-native-composition-race", True),
        ):
            with self.subTest(target=name):
                recipe = self.target(name)
                self.assertIn("$(ENV) &&", recipe)
                self.assertIn("-tags=netpilot_native_composition", recipe)
                self.assertIn("-count=1 -timeout=30m ./mobile/netpilot", recipe)
                self.assertNotRegex(recipe, r"(?:-run|-skip|-short)(?:=|\s)")
                self.assertEqual("CGO_ENABLED=1" in recipe, race)
                self.assertEqual("go test -race" in recipe, race)

    def test_regular_and_isolated_gates_include_real_composition(self) -> None:
        self.assertIn("$(MAKE) test-native-composition", self.target("test-go"))
        self.assertIn("$(MAKE) test-native-composition-race", self.target("test-race"))
        isolated = self.makefile.split("verify-local-inner:\n", 1)[1].split(
            "\nbuild:\n", 1
        )[0]
        self.assertIn("$(MAKE) test-native-composition\n", isolated)
        self.assertIn("$(MAKE) test-native-composition-race\n", isolated)
        self.assertIn("go test -timeout=30m ./...", isolated)
        self.assertIn("CGO_ENABLED=1 go test -race -count=1 -timeout=30m ./...", isolated)

    def test_hosted_gate_runs_complete_composition_normal_and_race(self) -> None:
        workflow = (
            Path(__file__).resolve().parents[2] / ".github/workflows/quality.yml"
        ).read_text(encoding="utf-8")
        self.assertIn("run: make test-native-composition\n", workflow)
        self.assertIn("run: make test-native-composition-race\n", workflow)


class GoCoverageRunnerTest(unittest.TestCase):
    def run_with_profile(self, package: str) -> list[str]:
        repository = Path("/repository-under-test")

        def fake_run(
            command: list[str], **kwargs: object
        ) -> subprocess.CompletedProcess:
            self.assertEqual(
                set(kwargs), {"cwd", "env", "check", "capture_output", "text"}
            )
            self.assertEqual(kwargs["cwd"], repository)
            self.assertIs(kwargs["check"], False)
            self.assertIs(kwargs["capture_output"], True)
            self.assertIs(kwargs["text"], True)
            self.assertEqual(kwargs["env"]["GOFLAGS"], "")
            self.assertEqual(kwargs["env"]["GOENV"], "off")
            profile_arguments = [
                argument for argument in command if argument.startswith("-coverprofile=")
            ]
            self.assertEqual(len(profile_arguments), 1)
            profile = Path(profile_arguments[0].removeprefix("-coverprofile="))
            # This is a temporary profile created only by the mock. No Go
            # executable, native fixture, SDK or device is called by this test.
            profile.write_text(
                "mode: atomic\nexample/a.go:1.1,2.1 95 1\nexample/a.go:4.1,5.1 5 0\n",
                encoding="utf-8",
            )
            return subprocess.CompletedProcess(command, 0, "mocked package output", "")

        with patch("scripts.assert_go_coverage.subprocess.run", side_effect=fake_run) as mocked:
            result = run_coverage(package, repository)
        mocked.assert_called_once()
        self.assertEqual(result, CoverageResult(package, 95, 100))
        command = mocked.call_args.args[0]
        self.assertEqual(command[:4], ["go", "test", "-count=1", "-covermode=atomic"])
        self.assertEqual(command[-1], package)
        self.assertFalse(
            any(argument.startswith(("-run", "-skip", "-short")) for argument in command)
        )
        return command

    def test_mobile_netpilot_uses_fixed_host_composition_tag(self) -> None:
        command = self.run_with_profile("./mobile/netpilot")
        self.assertEqual(command[4], "-tags=netpilot_native_composition")
        self.assertEqual(len(command), 7)

    def test_all_other_default_packages_remain_untagged(self) -> None:
        for package in DEFAULT_REQUIREMENTS:
            if package == "./mobile/netpilot":
                continue
            with self.subTest(package=package):
                command = self.run_with_profile(package)
                self.assertEqual(len(command), 6)
                self.assertFalse(any(argument.startswith("-tags") for argument in command))

    def test_unlisted_package_does_not_inherit_composition_tag(self) -> None:
        for package in ("./mobile/mihomo", "./mobile/netpilot/subpackage", "./..."):
            with self.subTest(package=package):
                command = self.run_with_profile(package)
                self.assertFalse(any(argument.startswith("-tags") for argument in command))

    def test_standalone_gate_clears_case_selection_and_persisted_go_environment(self) -> None:
        with patch.dict(
            os.environ,
            {
                "GOFLAGS": "-run=Nonexistent -skip=Actual -tags=foreign",
                "GOENV": "/persisted-go-env-under-test",
            },
        ):
            self.run_with_profile("./mobile/netpilot")
            self.run_with_profile("./internal/appservice")

    def test_failed_go_command_is_not_parsed_or_reported_as_coverage(self) -> None:
        failed = subprocess.CompletedProcess(
            [], 1, "FAIL original test\n", "native fixture rejected\n"
        )
        with patch(
            "scripts.assert_go_coverage.subprocess.run", return_value=failed
        ) as mocked:
            with patch("scripts.assert_go_coverage.parse_cover_profile") as parse:
                with self.assertRaisesRegex(
                    CoverageGateError,
                    "exit code 1:\\nFAIL original test\\nnative fixture rejected",
                ):
                    run_coverage("./mobile/netpilot", Path("/repository-under-test"))
        mocked.assert_called_once()
        parse.assert_not_called()
        self.assertIn("-tags=netpilot_native_composition", mocked.call_args.args[0])

    def test_default_thresholds_are_unchanged(self) -> None:
        self.assertEqual(
            DEFAULT_REQUIREMENTS,
            {
                "./cmd/netpilot": 75.0,
                "./internal/appservice": 80.0,
                "./internal/compiler/mihomo": 95.0,
                "./internal/importer/clash": 95.0,
                "./internal/policycatalog": 80.0,
                "./internal/redaction": 90.0,
                "./internal/routing": 85.0,
                "./mobile/netpilot": 95.0,
            },
        )

    def test_default_mobile_gate_still_fails_below_95_without_rounding_up(self) -> None:
        def coverage(package: str, _repository: Path) -> CoverageResult:
            if package == "./mobile/netpilot":
                return CoverageResult(package, 94999, 100000)
            return CoverageResult(package, 100, 100)

        output = StringIO()
        with patch("sys.argv", ["assert_go_coverage.py"]):
            with patch(
                "scripts.assert_go_coverage.run_coverage", side_effect=coverage
            ) as mocked:
                with redirect_stdout(output):
                    result = main()
        self.assertEqual(result, 1)
        self.assertEqual(
            [call.args[0] for call in mocked.call_args_list], list(DEFAULT_REQUIREMENTS)
        )
        self.assertIn("package=./mobile/netpilot status=failed", output.getvalue())
        self.assertIn("minimum=95.0", output.getvalue())

    def test_default_gate_returns_failure_when_test_runner_raises(self) -> None:
        error_output = StringIO()
        with patch("sys.argv", ["assert_go_coverage.py"]):
            with patch(
                "scripts.assert_go_coverage.run_coverage",
                side_effect=CoverageGateError("actual tests failed"),
            ):
                with redirect_stderr(error_output):
                    result = main()
        self.assertEqual(result, 1)
        self.assertIn("actual tests failed", error_output.getvalue())


if __name__ == "__main__":
    unittest.main()
