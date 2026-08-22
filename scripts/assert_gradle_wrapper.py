#!/usr/bin/env python3
"""Fail closed unless the Android Gradle wrapper matches a trusted release."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
from pathlib import Path
import re
import sys
from typing import Mapping


@dataclass(frozen=True)
class TrustedGradleRelease:
    distribution_sha256: str
    wrapper_jar_sha256: str


TRUSTED_RELEASES: Mapping[str, TrustedGradleRelease] = {
    "9.1.0": TrustedGradleRelease(
        distribution_sha256="b84e04fa845fecba48551f425957641074fcc00a88a84d2aae5808743b35fc85",
        wrapper_jar_sha256="76805e32c009c0cf0dd5d206bddc9fb22ea42e84db904b764f3047de095493f3",
    ),
}

VERSIONED_DISTRIBUTION = re.compile(
    r"^https://services\.gradle\.org/distributions/gradle-(?P<version>[0-9]+(?:\.[0-9]+)+)-all\.zip$"
)
EXACT_WRAPPER_LAYOUT = {
    "distributionBase": "GRADLE_USER_HOME",
    "distributionPath": "wrapper/dists",
    "validateDistributionUrl": "true",
    "zipStoreBase": "GRADLE_USER_HOME",
    "zipStorePath": "wrapper/dists",
}
EXACT_WRAPPER_KEYS = frozenset(
    {
        *EXACT_WRAPPER_LAYOUT,
        "distributionSha256Sum",
        "distributionUrl",
        "networkTimeout",
    }
)


class GradleWrapperVerificationError(RuntimeError):
    """Raised when wrapper configuration or bytes are not trusted."""


def _read_properties(path: Path) -> dict[str, str]:
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except OSError as error:
        raise GradleWrapperVerificationError(f"cannot read {path}: {error}") from error
    properties: dict[str, str] = {}
    for line_number, line in enumerate(lines, start=1):
        stripped = line.strip()
        if not stripped or stripped.startswith(('#', '!')):
            continue
        if stripped.endswith("\\"):
            raise GradleWrapperVerificationError(
                f"continued properties are not allowed: {path}:{line_number}"
            )
        if "=" not in stripped:
            raise GradleWrapperVerificationError(f"invalid property: {path}:{line_number}")
        key, value = stripped.split("=", 1)
        key = key.strip()
        if key in properties:
            raise GradleWrapperVerificationError(f"duplicate property {key!r}")
        properties[key] = value.strip().replace(r"\:", ":")
    return properties


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    try:
        with path.open("rb") as handle:
            for chunk in iter(lambda: handle.read(1024 * 1024), b""):
                digest.update(chunk)
    except OSError as error:
        raise GradleWrapperVerificationError(f"cannot read {path}: {error}") from error
    return digest.hexdigest()


def verify_gradle_wrapper(
    android_root: Path,
    trusted_releases: Mapping[str, TrustedGradleRelease] = TRUSTED_RELEASES,
) -> str:
    wrapper_root = android_root / "gradle" / "wrapper"
    properties = _read_properties(wrapper_root / "gradle-wrapper.properties")
    if properties.keys() != EXACT_WRAPPER_KEYS:
        missing = sorted(EXACT_WRAPPER_KEYS - properties.keys())
        unexpected = sorted(properties.keys() - EXACT_WRAPPER_KEYS)
        raise GradleWrapperVerificationError(
            "wrapper properties must use the exact supported key set "
            f"(missing={missing}, unexpected={unexpected})"
        )
    for key, expected in EXACT_WRAPPER_LAYOUT.items():
        if properties.get(key) != expected:
            raise GradleWrapperVerificationError(
                f"{key} must be {expected!r}"
            )
    distribution_url = properties.get("distributionUrl", "")
    match = VERSIONED_DISTRIBUTION.fullmatch(distribution_url)
    if match is None:
        raise GradleWrapperVerificationError(
            "distributionUrl must use the versioned services.gradle.org all distribution"
        )
    version = match.group("version")
    trusted = trusted_releases.get(version)
    if trusted is None:
        raise GradleWrapperVerificationError(f"Gradle {version} is not in TRUSTED_RELEASES")

    configured_distribution_sha = properties.get("distributionSha256Sum", "").lower()
    if configured_distribution_sha != trusted.distribution_sha256:
        raise GradleWrapperVerificationError(
            "distributionSha256Sum does not match the trusted release checksum"
        )
    if properties.get("validateDistributionUrl") != "true":
        raise GradleWrapperVerificationError("validateDistributionUrl must be true")
    try:
        timeout_ms = int(properties.get("networkTimeout", ""))
    except ValueError as error:
        raise GradleWrapperVerificationError("networkTimeout must be an integer") from error
    if timeout_ms < 30_000:
        raise GradleWrapperVerificationError("networkTimeout must be at least 30000 ms")

    actual_wrapper_sha = _sha256(wrapper_root / "gradle-wrapper.jar")
    if actual_wrapper_sha != trusted.wrapper_jar_sha256:
        raise GradleWrapperVerificationError(
            f"gradle-wrapper.jar checksum {actual_wrapper_sha} is not trusted for Gradle {version}"
        )
    return version


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--android-root",
        type=Path,
        default=Path("ui/flutter/android"),
        help="Android project containing gradle/wrapper (default: ui/flutter/android)",
    )
    args = parser.parse_args()
    try:
        version = verify_gradle_wrapper(args.android_root)
    except GradleWrapperVerificationError as error:
        print(f"gradle wrapper contract: {error}", file=sys.stderr)
        return 1
    print("gradle_wrapper_contract=passed")
    print(f"gradle_wrapper_version={version}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
