#!/usr/bin/env python3
"""Run package-level Go coverage gates for behavior-bearing packages."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import os
from pathlib import Path
import subprocess
import sys
import tempfile


DEFAULT_REQUIREMENTS = {
    "./cmd/netpilot": 75.0,
    "./internal/appservice": 80.0,
    "./internal/compiler/mihomo": 95.0,
    "./internal/importer/clash": 95.0,
    "./internal/policycatalog": 80.0,
    "./internal/redaction": 90.0,
    "./internal/routing": 85.0,
    "./mobile/netpilot": 95.0,
}


class CoverageGateError(RuntimeError):
    """Raised when coverage evidence is malformed or below its threshold."""


@dataclass(frozen=True)
class CoverageResult:
    package: str
    covered_statements: int
    total_statements: int

    @property
    def percentage(self) -> float:
        if self.total_statements == 0:
            raise CoverageGateError(f"{self.package} has no coverable statements")
        return self.covered_statements * 100.0 / self.total_statements


def parse_cover_profile(package: str, profile: Path) -> CoverageResult:
    lines = profile.read_text(encoding="utf-8").splitlines()
    if not lines or not lines[0].startswith("mode: "):
        raise CoverageGateError(f"{package} produced an invalid Go cover profile")

    covered = 0
    total = 0
    for line_number, line in enumerate(lines[1:], start=2):
        fields = line.rsplit(maxsplit=2)
        if len(fields) != 3:
            raise CoverageGateError(
                f"{package} cover profile line {line_number} is malformed"
            )
        try:
            statements = int(fields[1])
            count = int(fields[2])
        except ValueError as error:
            raise CoverageGateError(
                f"{package} cover profile line {line_number} is malformed"
            ) from error
        if statements < 0 or count < 0:
            raise CoverageGateError(
                f"{package} cover profile line {line_number} has negative values"
            )
        total += statements
        if count > 0:
            covered += statements

    result = CoverageResult(package, covered, total)
    _ = result.percentage
    return result


def parse_requirement(value: str) -> tuple[str, float]:
    package, separator, threshold_text = value.rpartition("=")
    if not separator or not package.strip():
        raise argparse.ArgumentTypeError("requirement must be PACKAGE=PERCENT")
    try:
        threshold = float(threshold_text)
    except ValueError as error:
        raise argparse.ArgumentTypeError("coverage percent must be numeric") from error
    if not 0.0 <= threshold <= 100.0:
        raise argparse.ArgumentTypeError("coverage percent must be between 0 and 100")
    return package.strip(), threshold


def run_coverage(package: str, repository: Path) -> CoverageResult:
    with tempfile.TemporaryDirectory(prefix="netpilot-go-coverage-") as directory:
        profile = Path(directory) / "coverage.out"
        command = ["go", "test", "-count=1", "-covermode=atomic"]
        # The real controller composition needs a host-only TUN/platform
        # fixture. Keep it explicit and local to this package, never an AAR tag
        # or an inherited GOFLAGS setting. All tests and thresholds stay intact.
        if package == "./mobile/netpilot":
            command.append("-tags=netpilot_native_composition")
        command.extend([f"-coverprofile={profile}", package])
        coverage_environment = os.environ.copy()
        # A standalone gate must not inherit -run/-skip/-short or tags from
        # GOFLAGS or the persisted Go environment and silently select cases.
        coverage_environment.update(GOFLAGS="", GOENV="off")
        completed = subprocess.run(
            command,
            cwd=repository,
            env=coverage_environment,
            check=False,
            capture_output=True,
            text=True,
        )
        if completed.returncode != 0:
            output = (completed.stdout + completed.stderr).strip()
            raise CoverageGateError(
                f"go test coverage failed for {package} with exit code "
                f"{completed.returncode}:\n{output}"
            )
        return parse_cover_profile(package, profile)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--repository",
        type=Path,
        default=Path(__file__).resolve().parents[1],
    )
    parser.add_argument(
        "--require",
        action="append",
        type=parse_requirement,
        metavar="PACKAGE=PERCENT",
        help="replace the default package thresholds with explicit requirements",
    )
    args = parser.parse_args()
    requirements = dict(args.require or DEFAULT_REQUIREMENTS.items())

    failed = False
    try:
        for package, threshold in requirements.items():
            result = run_coverage(package, args.repository)
            status = "passed" if result.percentage + 1e-9 >= threshold else "failed"
            print(
                f"go_coverage package={package} status={status} "
                f"covered={result.covered_statements} total={result.total_statements} "
                f"percent={result.percentage:.1f} minimum={threshold:.1f}"
            )
            failed = failed or status == "failed"
    except (CoverageGateError, OSError) as error:
        print(f"Go coverage gate: {error}", file=sys.stderr)
        return 1
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
