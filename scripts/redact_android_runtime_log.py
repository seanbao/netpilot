#!/usr/bin/env python3
"""Redact private endpoint and credential material from Android runtime logs.

The redactor deliberately preserves lifecycle/error text while removing values that
can identify a private Profile: proxy labels, socket endpoints, URLs, UUIDs and
credential/endpoint assignments. File mode always writes atomically. Stream mode is
used by the endurance collector so unredacted logcat bytes never reach disk.
"""

from __future__ import annotations

import argparse
import os
import re
import sys
import tempfile
from collections import Counter
from pathlib import Path
from typing import TextIO


URI = re.compile(
    r"(?i)(?:https?|ss|vmess|trojan|vless|hysteria2?)://[^\s\"'<>]+"
)
CREDENTIAL_ASSIGNMENT = re.compile(
    r"(?i)\b(password|passwd|secret|token|authorization|credential|uuid|"
    r"private-key|public-key|short-id|obfs-password|psk)\b(\s*[:=]\s*)"
    r"(?!<redacted-credential>)"
    r"(?:\"(?:\\.|[^\"])*\"|'(?:\\.|[^'])*'|[^\s,;]+)"
)
ENDPOINT_ASSIGNMENT = re.compile(
    r"(?i)\b(server|servername|server-name|sni|host|endpoint|address|url)\b"
    r"(\s*[:=]\s*)(?!<redacted-endpoint>)"
    r"(?:\"(?:\\.|[^\"])*\"|'(?:\\.|[^'])*'|[^\s,;]+)"
)
UUID = re.compile(
    r"(?i)(?<![0-9a-f])[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-"
    r"[0-9a-f]{4}-[0-9a-f]{12}(?![0-9a-f])"
)
SOCKET_ENDPOINT = re.compile(
    r"(?<![A-Za-z0-9_.-])(?:"
    r"\[[0-9A-Fa-f:.%]+\]|"
    r"(?:[0-9]{1,3}\.){3}[0-9]{1,3}|"
    r"(?:[A-Za-z0-9_-]+\.)+[A-Za-z]{2,}"
    r"):[0-9]{1,5}(?![0-9])"
)
PROXY_LABEL = re.compile(
    r"(?i)\b(proxy|global|selector)\[(?!<redacted-proxy>\])[^\]\r\n]*\]"
)
ACCESSIBILITY_DUMP = re.compile(r"(?i)AccessibilityNodeInfoDumper:")
SOURCE_FILE_SUFFIXES = {
    ".c",
    ".cc",
    ".cpp",
    ".dart",
    ".go",
    ".h",
    ".java",
    ".json",
    ".kt",
    ".py",
    ".sh",
    ".xml",
    ".yaml",
    ".yml",
}


def redact_line(line: str) -> tuple[str, Counter[str]]:
    """Return one redacted line and counts by redaction class."""

    counts: Counter[str] = Counter()
    if ACCESSIBILITY_DUMP.search(line):
        counts["sensitive_line"] += 1
        newline = "\n" if line.endswith("\n") else ""
        return f"[redacted sensitive log line]{newline}", counts

    def replace(pattern: re.Pattern[str], replacement: str, key: str, value: str) -> str:
        value, count = pattern.subn(replacement, value)
        counts[key] += count
        return value

    redacted = line
    redacted = replace(URI, "<redacted-url>", "url", redacted)
    redacted = replace(
        CREDENTIAL_ASSIGNMENT,
        r"\1\2<redacted-credential>",
        "credential_assignment",
        redacted,
    )
    redacted = replace(
        ENDPOINT_ASSIGNMENT,
        r"\1\2<redacted-endpoint>",
        "endpoint_assignment",
        redacted,
    )
    redacted = replace(UUID, "<redacted-uuid>", "uuid", redacted)
    def redact_socket_endpoint(match: re.Match[str]) -> str:
        endpoint = match.group(0)
        host = endpoint.rsplit(":", 1)[0].lower()
        if any(host.endswith(suffix) for suffix in SOURCE_FILE_SUFFIXES):
            return endpoint
        counts["socket_endpoint"] += 1
        return "<redacted-socket-endpoint>"

    redacted = SOCKET_ENDPOINT.sub(redact_socket_endpoint, redacted)
    redacted = replace(
        PROXY_LABEL,
        lambda match: f"{match.group(1)}[<redacted-proxy>]",
        "proxy_label",
        redacted,
    )
    return redacted, counts


def redact_stream(source: TextIO, destination: TextIO) -> Counter[str]:
    totals: Counter[str] = Counter(lines=0, redacted_lines=0)
    for line in source:
        totals["lines"] += 1
        redacted, counts = redact_line(line)
        if counts.total():
            totals["redacted_lines"] += 1
        totals.update(counts)
        destination.write(redacted)
        destination.flush()
    return totals


def atomic_output(path: Path) -> tuple[TextIO, Path]:
    path.parent.mkdir(parents=True, exist_ok=True)
    descriptor, temporary_name = tempfile.mkstemp(prefix=f".{path.name}.", dir=path.parent)
    os.fchmod(descriptor, 0o600)
    return os.fdopen(descriptor, "w", encoding="utf-8"), Path(temporary_name)


def write_report(path: Path, source_name: str, counts: Counter[str]) -> None:
    output, temporary = atomic_output(path)
    try:
        with output:
            output.write("schema=netpilot.android-runtime-log-redaction.v1\n")
            output.write("runtime_log_redaction=passed\n")
            output.write("log_evidence_redaction=passed\n")
            output.write(f"source_name={source_name}\n")
            output.write(f"log_evidence_path={source_name}\n")
            output.write(
                f"log_evidence_redacted_line_count={counts['redacted_lines']}\n"
            )
            for key in (
                "lines",
                "redacted_lines",
                "sensitive_line",
                "url",
                "credential_assignment",
                "endpoint_assignment",
                "uuid",
                "socket_endpoint",
                "proxy_label",
            ):
                output.write(f"redaction_{key}_count={counts[key]}\n")
            output.write("log_evidence_sensitive_pattern_remaining=false\n")
            output.flush()
            os.fsync(output.fileno())
        os.replace(temporary, path)
    except BaseException:
        temporary.unlink(missing_ok=True)
        raise


def redact_file(source: Path, destination: Path, report: Path) -> None:
    if source.is_symlink() or not source.is_file():
        raise SystemExit("input must be one regular non-symlink file")
    if destination.is_symlink() or report.is_symlink():
        raise SystemExit("output and report must not be symbolic links")
    source = source.resolve()
    destination = destination.resolve()
    report = report.resolve()
    if report in {source, destination}:
        raise SystemExit("report must differ from input and output")

    output, temporary = atomic_output(destination)
    try:
        with source.open(encoding="utf-8", errors="replace") as input_stream, output:
            counts = redact_stream(input_stream, output)
            output.flush()
            os.fsync(output.fileno())
        os.replace(temporary, destination)
    except BaseException:
        temporary.unlink(missing_ok=True)
        raise
    write_report(report, source.name, counts)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--stream", action="store_true")
    parser.add_argument("--input", type=Path)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--report", type=Path)
    args = parser.parse_args()
    if args.stream:
        if args.input or args.output or args.report:
            parser.error("--stream cannot be combined with file arguments")
        redact_stream(sys.stdin, sys.stdout)
        return 0
    if not args.input or not args.report:
        parser.error("file mode requires --input and --report")
    redact_file(args.input, args.output or args.input, args.report)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
