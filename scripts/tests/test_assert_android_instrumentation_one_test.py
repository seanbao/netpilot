from pathlib import Path
import tempfile
import unittest

from scripts.assert_android_instrumentation_one_test import (
    InstrumentationVerificationError,
    verify_one_test,
)


TEST_CLASS = "app.netpilot.android.LiveClashMetaAndroidInstrumentedTest"
TEST_NAME = "importedPrivateYamlCompletesTwoDataPlaneCyclesAcrossStopAndRestart"
ORDERED_STATUSES = (
    ("netpilot_stage", "start_clicked"),
    ("netpilot_stage", "running"),
    ("netpilot_stage", "stop_clicked"),
)


def passing_output(*, stage_lines: tuple[str, ...] = ()) -> str:
    stages = "".join(f"INSTRUMENTATION_STATUS: {line}\n" for line in stage_lines)
    return (
        f"INSTRUMENTATION_STATUS: class={TEST_CLASS}\n"
        "INSTRUMENTATION_STATUS: current=1\n"
        "INSTRUMENTATION_STATUS: numtests=1\n"
        f"INSTRUMENTATION_STATUS: test={TEST_NAME}\n"
        "INSTRUMENTATION_STATUS_CODE: 1\n"
        f"{stages}"
        f"INSTRUMENTATION_STATUS: class={TEST_CLASS}\n"
        "INSTRUMENTATION_STATUS: current=1\n"
        "INSTRUMENTATION_STATUS: numtests=1\n"
        f"INSTRUMENTATION_STATUS: test={TEST_NAME}\n"
        "INSTRUMENTATION_STATUS_CODE: 0\n"
        "\nTime: 3.25\n\nOK (1 test)\n"
        "INSTRUMENTATION_CODE: -1\n"
    )


class AndroidInstrumentationOneTestVerifierTest(unittest.TestCase):
    def test_accepts_exactly_one_current_passing_test(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            marker = root / "run-marker.txt"
            output = root / "instrumentation.txt"
            marker.write_text("run_id=test\n", encoding="utf-8")
            output.write_text(passing_output(), encoding="utf-8")

            result = verify_one_test(
                output,
                run_marker_path=marker,
                expected_class=TEST_CLASS,
                expected_test=TEST_NAME,
            )

            self.assertEqual(TEST_CLASS, result.class_name)
            self.assertEqual(TEST_NAME, result.test_name)

    def test_requires_statuses_exactly_once_in_declared_order(self) -> None:
        ordered_lines = tuple(f"{key}={value}" for key, value in ORDERED_STATUSES)
        variants = {
            "missing": ordered_lines[:-1],
            "duplicate": ordered_lines + (ordered_lines[-1],),
            "out_of_order": (ordered_lines[1], ordered_lines[0], ordered_lines[2]),
        }
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            marker = root / "run-marker.txt"
            output = root / "instrumentation.txt"
            marker.write_text("run_id=test\n", encoding="utf-8")
            output.write_text(
                passing_output(stage_lines=ordered_lines),
                encoding="utf-8",
            )
            verify_one_test(
                output,
                run_marker_path=marker,
                expected_class=TEST_CLASS,
                expected_test=TEST_NAME,
                ordered_statuses=ORDERED_STATUSES,
            )

            for label, stage_lines in variants.items():
                with self.subTest(label=label):
                    output.write_text(
                        passing_output(stage_lines=stage_lines),
                        encoding="utf-8",
                    )
                    with self.assertRaises(InstrumentationVerificationError):
                        verify_one_test(
                            output,
                            run_marker_path=marker,
                            expected_class=TEST_CLASS,
                            expected_test=TEST_NAME,
                            ordered_statuses=ORDERED_STATUSES,
                        )

    def test_rejects_skip_failure_zero_tests_and_wrong_identity(self) -> None:
        variants = {
            "skipped": passing_output().replace(
                "INSTRUMENTATION_STATUS_CODE: 0",
                "INSTRUMENTATION_STATUS_CODE: -3",
            ),
            "failure": passing_output()
            .replace("INSTRUMENTATION_STATUS_CODE: 0", "INSTRUMENTATION_STATUS_CODE: -2")
            .replace("OK (1 test)", "FAILURES!!!\nTests run: 1,  Failures: 1"),
            "zero": "Time: 0.01\n\nOK (0 tests)\nINSTRUMENTATION_CODE: -1\n",
            "wrong": passing_output().replace(TEST_NAME, "someOtherTest"),
        }
        for label, content in variants.items():
            with self.subTest(label=label), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                marker = root / "run-marker.txt"
                output = root / "instrumentation.txt"
                marker.write_text("run_id=test\n", encoding="utf-8")
                output.write_text(content, encoding="utf-8")

                with self.assertRaises(InstrumentationVerificationError):
                    verify_one_test(
                        output,
                        run_marker_path=marker,
                        expected_class=TEST_CLASS,
                        expected_test=TEST_NAME,
                    )

    def test_rejects_output_that_does_not_postdate_run_marker(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            marker = root / "run-marker.txt"
            output = root / "instrumentation.txt"
            output.write_text(passing_output(), encoding="utf-8")
            marker.write_text("run_id=newer\n", encoding="utf-8")

            with self.assertRaisesRegex(
                InstrumentationVerificationError,
                "does not postdate",
            ):
                verify_one_test(
                    output,
                    run_marker_path=marker,
                    expected_class=TEST_CLASS,
                    expected_test=TEST_NAME,
                )


if __name__ == "__main__":
    unittest.main()
