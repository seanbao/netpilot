#!/usr/bin/env python3
"""Verify live evidence for a distinct-package Android VPN takeover."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from pathlib import Path
import re
import sys


class TakeoverEvidenceError(RuntimeError):
    """Raised when the physical takeover evidence is incomplete or contradictory."""


@dataclass(frozen=True)
class VerifiedTakeover:
    nonce: str
    production_uid: int
    competitor_uid: int
    convergence_ms: int


_NONCE = r"takeover-[0-9a-f]{32}"
_ESTABLISHED = re.compile(
    rf"NETPILOT_COMPETING_VPN_ESTABLISHED nonce=({_NONCE}) uid=([0-9]+) fd=([0-9]+)"
)
_CONSENT = re.compile(rf"NETPILOT_COMPETING_VPN_CONSENT_REQUIRED nonce=({_NONCE})")
_LAUNCHER = re.compile(rf"NETPILOT_COMPETING_VPN_LAUNCHER_STARTED nonce=({_NONCE})")
_CONVERGENCE = re.compile(r"NETPILOT_VPN_TAKEOVER_CONVERGENCE_MS=([0-9]+)")
_REPORTED_UID = re.compile(r"NETPILOT_VPN_TAKEOVER_COMPETING_UID=([0-9]+)")
_UID_KEYS = {
    "production_package",
    "production_uid",
    "competitor_package",
    "competitor_uid",
}


def _read(path: Path, *, label: str) -> str:
    try:
        if not path.is_file():
            raise TakeoverEvidenceError(f"{label} is missing or not a file: {path}")
        return path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as error:
        raise TakeoverEvidenceError(f"cannot read {label} {path}: {error}") from error


def _one_match(pattern: re.Pattern[str], value: str, *, label: str) -> re.Match[str]:
    matches = list(pattern.finditer(value))
    if len(matches) != 1:
        raise TakeoverEvidenceError(
            f"{label} must occur exactly once; observed {len(matches)}"
        )
    return matches[0]


def _parse_uid_file(path: Path) -> dict[str, str]:
    values: dict[str, str] = {}
    for line in _read(path, label="package UID evidence").splitlines():
        if not line or line.startswith("#"):
            continue
        key, separator, value = line.partition("=")
        if not separator or key not in _UID_KEYS or not value or key in values:
            raise TakeoverEvidenceError(f"invalid package UID evidence line: {line!r}")
        values[key] = value
    if values.keys() != _UID_KEYS:
        missing = sorted(_UID_KEYS.difference(values))
        raise TakeoverEvidenceError(f"package UID evidence is incomplete: missing {missing}")
    if values["production_package"] != "app.netpilot.android":
        raise TakeoverEvidenceError("package UID evidence names the wrong production package")
    if values["competitor_package"] != "app.netpilot.android.test":
        raise TakeoverEvidenceError("package UID evidence names the wrong competitor package")
    return values


def _positive_int(value: str, *, label: str) -> int:
    if not re.fullmatch(r"[1-9][0-9]*", value):
        raise TakeoverEvidenceError(f"{label} must be a positive decimal integer")
    return int(value)


def verify_takeover_evidence(
    *,
    logcat_path: Path,
    services_path: Path,
    tun_path: Path,
    connectivity_path: Path,
    package_uids_path: Path,
    max_convergence_ms: int = 30_000,
) -> VerifiedTakeover:
    if max_convergence_ms <= 0:
        raise TakeoverEvidenceError("maximum convergence must be positive")

    logcat = _read(logcat_path, label="takeover logcat")
    services = _read(services_path, label="competing service dump")
    tun = _read(tun_path, label="tun0 dump")
    connectivity = _read(connectivity_path, label="connectivity dump")
    uid_values = _parse_uid_file(package_uids_path)
    production_uid = _positive_int(uid_values["production_uid"], label="production UID")
    competitor_uid = _positive_int(uid_values["competitor_uid"], label="competitor UID")
    if production_uid == competitor_uid:
        raise TakeoverEvidenceError("production and competing VPN packages share one UID")

    consent = _one_match(_CONSENT, logcat, label="competing VPN consent marker")
    launcher = _one_match(_LAUNCHER, logcat, label="competing VPN launcher marker")
    established = _one_match(_ESTABLISHED, logcat, label="competing VPN established marker")
    convergence = _one_match(_CONVERGENCE, logcat, label="takeover convergence marker")
    reported_uid = _one_match(_REPORTED_UID, logcat, label="reported competitor UID marker")
    pass_count = len(re.findall(r"(?m)^.*NETPILOT_VPN_TAKEOVER=passed\s*$", logcat))
    if pass_count != 1:
        raise TakeoverEvidenceError(
            f"takeover pass marker must occur exactly once; observed {pass_count}"
        )

    nonce = established.group(1)
    if consent.group(1) != nonce or launcher.group(1) != nonce:
        raise TakeoverEvidenceError("consent, launcher, and establishment nonces do not match")
    established_uid = _positive_int(established.group(2), label="established competitor UID")
    _positive_int(established.group(3), label="competing VPN descriptor")
    printed_uid = _positive_int(reported_uid.group(1), label="reported competitor UID")
    if established_uid != competitor_uid or printed_uid != competitor_uid:
        raise TakeoverEvidenceError(
            "service, instrumentation, and installed competitor UIDs do not agree"
        )

    switch_marker = "Switched from app.netpilot.android to app.netpilot.android.test"
    switch_offsets = [match.start() for match in re.finditer(re.escape(switch_marker), logcat)]
    if len(switch_offsets) != 1:
        raise TakeoverEvidenceError(
            f"Android VPN owner-switch marker must occur exactly once; observed {len(switch_offsets)}"
        )
    if not (consent.start() < switch_offsets[0] < launcher.start() < established.start()):
        raise TakeoverEvidenceError(
            "consent, Android owner switch, launcher, and establishment evidence is out of order"
        )
    suffix = logcat[established.end() :]
    if f"NETPILOT_COMPETING_VPN_REVOKED nonce={nonce}" in suffix:
        raise TakeoverEvidenceError("competing VPN was revoked after it established ownership")
    if f"NETPILOT_COMPETING_VPN_ESTABLISH_FAILED nonce={nonce}" in logcat:
        raise TakeoverEvidenceError("competing VPN reported an establishment failure")

    convergence_ms = _positive_int(convergence.group(1), label="takeover convergence")
    if convergence_ms > max_convergence_ms:
        raise TakeoverEvidenceError(
            f"NetPilot convergence exceeded {max_convergence_ms}ms: {convergence_ms}ms"
        )

    required_service_markers = (
        "app.netpilot.android.test/app.netpilot.android.CompetingTestVpnService",
        "processName=app.netpilot.android.test:competing_vpn",
    )
    if any(marker not in services for marker in required_service_markers):
        raise TakeoverEvidenceError("competing VPN service was not still active after the test")
    if "198.18.0.1/32" not in tun or "state UNKNOWN" not in tun:
        raise TakeoverEvidenceError("competing VPN tun0 address was not still active after the test")
    vpn_rows = [
        line for line in connectivity.splitlines()
        if line.lstrip().startswith("NetworkAgentInfo")
        and re.search(r"\bInterfaceName: tun0\b", line)
        and re.search(r"(?<![.\d])198\.18\.0\.1/32\b", line)
        and (
            ("type: VPN[" in line and "state: CONNECTED/CONNECTED" in line)
            or "ni{VPN CONNECTED extra: VPN:app.netpilot.android.test}" in line
        )
    ]
    if len(vpn_rows) != 1 or set(re.findall(
        r"\b(?:EstablishingAppUid|OwnerUid): (\d+)\b", vpn_rows[0],
    )) != {str(competitor_uid)}:
        raise TakeoverEvidenceError(
            "Android connectivity did not attribute the active VPN to the competing package UID"
        )

    return VerifiedTakeover(
        nonce=nonce,
        production_uid=production_uid,
        competitor_uid=competitor_uid,
        convergence_ms=convergence_ms,
    )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--logcat", type=Path, required=True)
    parser.add_argument("--services", type=Path, required=True)
    parser.add_argument("--tun", type=Path, required=True)
    parser.add_argument("--connectivity", type=Path, required=True)
    parser.add_argument("--package-uids", type=Path, required=True)
    parser.add_argument("--max-convergence-ms", type=int, default=30_000)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        verified = verify_takeover_evidence(
            logcat_path=args.logcat,
            services_path=args.services,
            tun_path=args.tun,
            connectivity_path=args.connectivity,
            package_uids_path=args.package_uids,
            max_convergence_ms=args.max_convergence_ms,
        )
    except TakeoverEvidenceError as error:
        print(f"android VPN takeover evidence: {error}", file=sys.stderr)
        return 1
    print("android_vpn_takeover_evidence=passed")
    print(f"android_vpn_takeover_nonce={verified.nonce}")
    print(f"android_vpn_takeover_production_uid={verified.production_uid}")
    print(f"android_vpn_takeover_competitor_uid={verified.competitor_uid}")
    print(f"android_vpn_takeover_convergence_ms={verified.convergence_ms}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
