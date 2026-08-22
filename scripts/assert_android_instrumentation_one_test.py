#!/usr/bin/env python3
"""Verify that one current Android instrumentation testcase passed without a skip."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from pathlib import Path
import re
import sys
from typing import Sequence


class InstrumentationVerificationError(RuntimeError):
    """Raised when instrumentation output is stale, incomplete, or non-passing."""


@dataclass(frozen=True)
class VerifiedInstrumentation:
    output_path: Path
    run_marker_path: Path
    class_name: str
    test_name: str


def _mtime_ns(path: Path, *, label: str) -> int:
    try:
        if not path.is_file():
            raise InstrumentationVerificationError(f"{label} is missing or not a file: {path}")
        return path.stat().st_mtime_ns
    except OSError as error:
        raise InstrumentationVerificationError(f"cannot inspect {label} {path}: {error}") from error


def verify_one_test(
    output_path: Path,
    *,
    run_marker_path: Path,
    expected_class: str,
    expected_test: str,
    ordered_statuses: Sequence[tuple[str, str]] = (),
) -> VerifiedInstrumentation:
    if not expected_class or not expected_test:
        raise InstrumentationVerificationError(
            "expected instrumentation class and test must be non-empty"
        )
    marker_mtime_ns = _mtime_ns(run_marker_path, label="instrumentation run marker")
    output_mtime_ns = _mtime_ns(output_path, label="instrumentation output")
    if output_mtime_ns <= marker_mtime_ns:
        raise InstrumentationVerificationError(
            f"instrumentation output does not postdate run marker: {output_path}"
        )
    try:
        output = output_path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as error:
        raise InstrumentationVerificationError(
            f"cannot read UTF-8 instrumentation output {output_path}: {error}"
        ) from error

    required_markers = (
        f"INSTRUMENTATION_STATUS: class={expected_class}",
        f"INSTRUMENTATION_STATUS: test={expected_test}",
        "INSTRUMENTATION_STATUS: numtests=1",
    )
    for marker in required_markers:
        if marker not in output:
            raise InstrumentationVerificationError(
                "instrumentation did not execute the required one-test identity"
            )
    exact_markers = (
        "INSTRUMENTATION_STATUS_CODE: 1",
        "INSTRUMENTATION_STATUS_CODE: 0",
        "OK (1 test)",
        "INSTRUMENTATION_CODE: -1",
    )
    for marker in exact_markers:
        if output.count(marker) != 1:
            raise InstrumentationVerificationError(
                f"instrumentation did not report exactly one passing test marker: {marker}"
            )
    if re.search(r"(?m)^INSTRUMENTATION_STATUS_CODE: -[1-4]\s*$", output):
        raise InstrumentationVerificationError(
            "instrumentation testcase failed, errored, was ignored, or was skipped"
        )
    if any(
        marker in output
        for marker in (
            "FAILURES!!!",
            "OK (0 tests)",
            "Tests run: 0",
            "INSTRUMENTATION_FAILED",
            "Process crashed.",
        )
    ):
        raise InstrumentationVerificationError(
            "instrumentation output contains a failure or zero-test result"
        )
    previous_offset = -1
    for key, value in ordered_statuses:
        if not key or not value or any(character in key for character in "=\r\n") or any(
            character in value for character in "\r\n"
        ):
            raise InstrumentationVerificationError(
                "ordered instrumentation status keys/values must be non-empty single lines"
            )
        marker = f"INSTRUMENTATION_STATUS: {key}={value}"
        offsets = [
            match.start()
            for match in re.finditer(rf"(?m)^{re.escape(marker)}[ \t\r]*$", output)
        ]
        if len(offsets) != 1:
            raise InstrumentationVerificationError(
                f"instrumentation omitted or duplicated required ordered status: {key}={value}"
            )
        if offsets[0] <= previous_offset:
            raise InstrumentationVerificationError(
                f"instrumentation required statuses are out of order at: {key}={value}"
            )
        previous_offset = offsets[0]
    return VerifiedInstrumentation(
        output_path=output_path,
        run_marker_path=run_marker_path,
        class_name=expected_class,
        test_name=expected_test,
    )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--run-marker", type=Path, required=True)
    parser.add_argument("--class", dest="expected_class", required=True)
    parser.add_argument("--test", dest="expected_test", required=True)
    parser.add_argument(
        "--ordered-status",
        action="append",
        default=[],
        metavar="KEY=VALUE",
        help="Require one exact instrumentation status in argument order.",
    )
    return parser.parse_args()


def _parse_ordered_statuses(values: Sequence[str]) -> tuple[tuple[str, str], ...]:
    statuses: list[tuple[str, str]] = []
    for item in values:
        if "=" not in item:
            raise InstrumentationVerificationError(
                f"ordered instrumentation status must be KEY=VALUE: {item!r}"
            )
        key, value = item.split("=", 1)
        statuses.append((key, value))
    return tuple(statuses)


def main() -> int:
    args = parse_args()
    try:
        ordered_statuses = _parse_ordered_statuses(args.ordered_status)
        verified = verify_one_test(
            args.output,
            run_marker_path=args.run_marker,
            expected_class=args.expected_class,
            expected_test=args.expected_test,
            ordered_statuses=ordered_statuses,
        )
    except InstrumentationVerificationError as error:
        print(f"android instrumentation contract: {error}", file=sys.stderr)
        return 1
    print("android_instrumentation_one_test=passed")
    print(f"android_instrumentation_class={verified.class_name}")
    print(f"android_instrumentation_test={verified.test_name}")
    print(f"android_instrumentation_output={verified.output_path}")
    print(f"android_instrumentation_run_marker={verified.run_marker_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
