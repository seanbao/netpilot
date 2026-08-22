#!/usr/bin/env python3
"""Validate exact-session Mihomo retirement markers in a continuous logcat stream."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from pathlib import Path
import re
import sys


MARKER_NAME = "NETPILOT_RETIREMENT_MARKER"
RUN_ID_PATTERN = re.compile(r"[A-Za-z0-9][A-Za-z0-9._-]{7,95}")
MARKER_PATTERN = re.compile(
    rf"\b{MARKER_NAME} "
    r"run_id=([A-Za-z0-9][A-Za-z0-9._-]{7,95}) "
    r"cycle=([12]) "
    r"phase=(retirement_begin|quiet_begin|retirement_end) "
    r"service_generation=([1-9][0-9]*) "
    r"elapsed_ms=([1-9][0-9]*) "
    r"pid=([1-9][0-9]*)\b"
)
THREADTIME_PID_PATTERN = re.compile(
    r"^\s*(?:[0-9]{4}-)?[0-9]{2}-[0-9]{2}\s+"
    r"[0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]+\s+"
    r"([1-9][0-9]*)\s+[1-9][0-9]*\s+[VDIWEFAS]\s+"
)
EXPECTED_MARKERS = (
    (1, "retirement_begin"),
    (1, "quiet_begin"),
    (1, "retirement_end"),
    (2, "retirement_begin"),
    (2, "quiet_begin"),
    (2, "retirement_end"),
)
QUIET_TEARDOWN_ERRORS = (
    "vpnservice.protect rejected socket",
    "mihomo platform is unavailable",
    "mihomo platform unavailable",
    "mihomo runtime shutdown failed",
    "network monitor stop failed",
    "physical route clear failed",
    "close exact vpn tun failed",
    "durable owner-free cleanup checkpoint failed",
    "vpn service cleanup worker failed",
)
MINIMUM_QUIET_WINDOW_MS = 10_000


class RetirementLogcatContractError(ValueError):
    """Raised when the retirement logcat evidence is incomplete or inconsistent."""


@dataclass(frozen=True)
class RetirementMarker:
    line_number: int
    cycle: int
    phase: str
    service_generation: int
    elapsed_ms: int
    pid: int


@dataclass(frozen=True)
class RetirementLogcatProof:
    run_id: str
    pid: int
    cycle_service_generations: tuple[int, int]
    quiet_line_counts: tuple[int, int]


def _threadtime_pid(line: str) -> int | None:
    match = THREADTIME_PID_PATTERN.match(line)
    return int(match.group(1)) if match else None


def validate_retirement_logcat(text: str, run_id: str) -> RetirementLogcatProof:
    """Validate two ordered Stop retirement windows for one exact L4a run."""

    if RUN_ID_PATTERN.fullmatch(run_id) is None:
        raise RetirementLogcatContractError(
            "retirement run ID is not a safe 8-96 character log token"
        )

    lines = text.splitlines()
    markers: list[RetirementMarker] = []
    for line_number, line in enumerate(lines, start=1):
        match = MARKER_PATTERN.search(line)
        if match is None or match.group(1) != run_id:
            continue
        marker_pid = int(match.group(6))
        logcat_pid = _threadtime_pid(line)
        if logcat_pid is None:
            raise RetirementLogcatContractError(
                f"line {line_number}: retirement marker lacks a threadtime PID"
            )
        if logcat_pid != marker_pid:
            raise RetirementLogcatContractError(
                f"line {line_number}: marker PID {marker_pid} differs from "
                f"logcat PID {logcat_pid}"
            )
        markers.append(
            RetirementMarker(
                line_number=line_number,
                cycle=int(match.group(2)),
                phase=match.group(3),
                service_generation=int(match.group(4)),
                elapsed_ms=int(match.group(5)),
                pid=marker_pid,
            )
        )

    actual_order = tuple((marker.cycle, marker.phase) for marker in markers)
    if actual_order != EXPECTED_MARKERS:
        raise RetirementLogcatContractError(
            "exact run must contain each cycle marker once and in order: "
            f"expected={EXPECTED_MARKERS} actual={actual_order}"
        )

    pids = {marker.pid for marker in markers}
    if len(pids) != 1:
        raise RetirementLogcatContractError(
            f"retirement markers crossed process PIDs: {sorted(pids)}"
        )
    exact_pid = next(iter(pids))
    elapsed_values = [marker.elapsed_ms for marker in markers]
    if elapsed_values != sorted(elapsed_values):
        raise RetirementLogcatContractError(
            "retirement marker elapsed time moved backwards: "
            f"{elapsed_values}"
        )

    generations: list[int] = []
    quiet_line_counts: list[int] = []
    for cycle in (1, 2):
        cycle_markers = [marker for marker in markers if marker.cycle == cycle]
        cycle_generations = {
            marker.service_generation for marker in cycle_markers
        }
        if len(cycle_generations) != 1:
            raise RetirementLogcatContractError(
                f"cycle {cycle} markers crossed Service generations: "
                f"{sorted(cycle_generations)}"
            )
        generations.append(next(iter(cycle_generations)))

        retirement_begin_elapsed_ms = cycle_markers[0].elapsed_ms
        quiet_begin_elapsed_ms = cycle_markers[1].elapsed_ms
        retirement_end_elapsed_ms = cycle_markers[2].elapsed_ms
        if not (
            retirement_begin_elapsed_ms
            <= quiet_begin_elapsed_ms
            < retirement_end_elapsed_ms
        ):
            raise RetirementLogcatContractError(
                f"cycle {cycle} elapsed markers are not begin <= quiet < end: "
                f"{retirement_begin_elapsed_ms},"
                f"{quiet_begin_elapsed_ms},"
                f"{retirement_end_elapsed_ms}"
            )
        quiet_duration_ms = retirement_end_elapsed_ms - quiet_begin_elapsed_ms
        if quiet_duration_ms < MINIMUM_QUIET_WINDOW_MS:
            raise RetirementLogcatContractError(
                f"cycle {cycle} quiet interval is only {quiet_duration_ms} ms; "
                f"at least {MINIMUM_QUIET_WINDOW_MS} ms is required"
            )

        quiet_begin = cycle_markers[1].line_number
        retirement_end = cycle_markers[2].line_number
        quiet_lines = lines[quiet_begin: retirement_end - 1]
        quiet_line_counts.append(len(quiet_lines))
        for offset, line in enumerate(quiet_lines, start=quiet_begin + 1):
            if _threadtime_pid(line) != exact_pid:
                continue
            normalized = line.casefold()
            matched_error = next(
                (
                    error
                    for error in QUIET_TEARDOWN_ERRORS
                    if error in normalized
                ),
                None,
            )
            if matched_error is not None:
                raise RetirementLogcatContractError(
                    f"cycle {cycle} quiet interval line {offset} contains "
                    f"teardown error {matched_error!r}: {line.strip()}"
                )

    if generations[1] <= generations[0]:
        raise RetirementLogcatContractError(
            "second Start did not advance the Service generation: "
            f"{generations[0]} -> {generations[1]}"
        )

    return RetirementLogcatProof(
        run_id=run_id,
        pid=exact_pid,
        cycle_service_generations=(generations[0], generations[1]),
        quiet_line_counts=(quiet_line_counts[0], quiet_line_counts[1]),
    )


def _parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description=(
            "Assert two exact, ordered and error-free Mihomo retirement quiet "
            "windows in a continuous Android threadtime logcat stream."
        )
    )
    parser.add_argument("--logcat", required=True, type=Path)
    parser.add_argument("--run-id", required=True)
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = _parse_args(sys.argv[1:] if argv is None else argv)
    try:
        text = args.logcat.read_text(encoding="utf-8", errors="replace")
        proof = validate_retirement_logcat(text, args.run_id)
    except (OSError, RetirementLogcatContractError) as failure:
        print(f"retirement_logcat_contract=failed detail={failure}", file=sys.stderr)
        return 1

    print("retirement_logcat_contract=passed")
    print(f"retirement_logcat_run_id={proof.run_id}")
    print(f"retirement_logcat_pid={proof.pid}")
    print(
        "retirement_logcat_cycle_1_service_generation="
        f"{proof.cycle_service_generations[0]}"
    )
    print(
        "retirement_logcat_cycle_2_service_generation="
        f"{proof.cycle_service_generations[1]}"
    )
    print(
        "retirement_logcat_quiet_line_counts="
        f"{proof.quiet_line_counts[0]},{proof.quiet_line_counts[1]}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
