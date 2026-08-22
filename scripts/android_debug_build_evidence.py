#!/usr/bin/env python3
"""Write or verify content-addressed Android debug build evidence."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
import io
import os
from pathlib import Path
import stat
import sys
import tarfile
import tempfile
from typing import Iterable


SCHEMA = "netpilot.android-debug-build-evidence.v2"
SHA256_LENGTH = 64
MAX_SOURCE_ARCHIVE_BYTES = 512 * 1024 * 1024
IGNORED_SOURCE_DIRECTORY_NAMES = frozenset({"__pycache__"})
IGNORED_SOURCE_SUFFIXES = frozenset({".pyc", ".pyo"})
SOURCE_INPUTS = (
    "Makefile",
    "go.mod",
    "go.sum",
    "cmd",
    "contracts",
    "fixtures",
    "internal",
    "mobile",
    "third_party/mihomo",
    "scripts",
    "ui/flutter/.metadata",
    "ui/flutter/pubspec.yaml",
    "ui/flutter/pubspec.lock",
    "ui/flutter/assets",
    "ui/flutter/lib",
    "ui/flutter/android/app/build.gradle.kts",
    "ui/flutter/android/app/src",
    "ui/flutter/android/build.gradle.kts",
    "ui/flutter/android/gradle.properties",
    "ui/flutter/android/gradle",
    "ui/flutter/android/gradlew",
    "ui/flutter/android/settings.gradle.kts",
)
REQUIRED_KEYS = (
    "schema",
    "source_sha256",
    "source_file_count",
    "aar_abi",
    "target_platform",
    "split_per_abi",
    "aar_path",
    "aar_sha256",
    "app_apk_path",
    "app_apk_sha256",
    "test_apk_path",
    "test_apk_sha256",
)


class BuildEvidenceError(RuntimeError):
    """Raised when build evidence cannot be created or verified."""


@dataclass(frozen=True)
class SourceIdentity:
    sha256: str
    file_count: int


def _regular_files(root: Path, inputs: Iterable[str]) -> list[Path]:
    files: list[Path] = []
    for relative in inputs:
        candidate = root / relative
        if not candidate.exists():
            raise BuildEvidenceError(f"required source input is missing: {relative}")
        if candidate.is_symlink():
            raise BuildEvidenceError(f"source input must not be a symbolic link: {relative}")
        if candidate.is_file():
            files.append(candidate)
            continue
        if not candidate.is_dir():
            raise BuildEvidenceError(f"source input is not a regular file or directory: {relative}")
        for directory, names, filenames in os.walk(candidate, followlinks=False):
            directory_path = Path(directory)
            for name in names:
                nested = directory_path / name
                if nested.is_symlink():
                    raise BuildEvidenceError(
                        "source input tree must not contain symbolic links: "
                        f"{nested.relative_to(root).as_posix()}"
                    )
            names[:] = [
                name
                for name in names
                if name not in IGNORED_SOURCE_DIRECTORY_NAMES
            ]
            for filename in filenames:
                if Path(filename).suffix in IGNORED_SOURCE_SUFFIXES:
                    continue
                nested = directory_path / filename
                if nested.is_symlink() or not nested.is_file():
                    raise BuildEvidenceError(
                        "source input tree must contain only regular files: "
                        f"{nested.relative_to(root).as_posix()}"
                    )
                files.append(nested)
    files.sort(key=lambda path: path.relative_to(root).as_posix())
    return files


def canonical_source_identity(
    root: Path,
    inputs: Iterable[str] = SOURCE_INPUTS,
) -> SourceIdentity:
    root = root.resolve()
    if not root.is_dir():
        raise BuildEvidenceError(f"repository root is missing or not a directory: {root}")
    files = _regular_files(root, inputs)
    if not files:
        raise BuildEvidenceError("source input set is empty")

    digest = hashlib.sha256()
    digest.update((SCHEMA + "\0").encode("utf-8"))
    for path in files:
        relative = path.relative_to(root).as_posix()
        mode = stat.S_IMODE(path.stat().st_mode)
        content = path.read_bytes()
        digest.update(relative.encode("utf-8"))
        digest.update(b"\0")
        digest.update(f"{mode:o}".encode("ascii"))
        digest.update(b"\0")
        digest.update(str(len(content)).encode("ascii"))
        digest.update(b"\0")
        digest.update(content)
        digest.update(b"\0")
    return SourceIdentity(sha256=digest.hexdigest(), file_count=len(files))


def _artifact_identity(root: Path, path: Path, *, label: str) -> tuple[str, str]:
    root = root.resolve()
    resolved = path.resolve()
    try:
        relative = resolved.relative_to(root).as_posix()
    except ValueError as error:
        raise BuildEvidenceError(f"{label} must be inside repository root: {path}") from error
    if path.is_symlink() or not resolved.is_file():
        raise BuildEvidenceError(f"{label} is missing, not regular, or symbolic: {path}")
    if resolved.stat().st_size <= 0:
        raise BuildEvidenceError(f"{label} is empty: {path}")
    return relative, hashlib.sha256(resolved.read_bytes()).hexdigest()


def archived_source_identity(path: Path, expected_sha256: str) -> SourceIdentity:
    """Read a pinned build snapshot without extracting or executing its contents."""
    if (len(expected_sha256) != SHA256_LENGTH or
            any(c not in "0123456789abcdef" for c in expected_sha256)):
        raise BuildEvidenceError("source archive SHA-256 is not canonical")
    if path.is_symlink() or not path.is_file() or not 0 < path.stat().st_size <= MAX_SOURCE_ARCHIVE_BYTES:
        raise BuildEvidenceError("source archive is missing, symbolic, empty, or too large")
    with path.open("rb") as source:
        raw = source.read(MAX_SOURCE_ARCHIVE_BYTES + 1)
    if len(raw) > MAX_SOURCE_ARCHIVE_BYTES:
        raise BuildEvidenceError("source archive exceeds the bounded snapshot size")
    if hashlib.sha256(raw).hexdigest() != expected_sha256:
        raise BuildEvidenceError("source archive SHA-256 differs from the pinned build snapshot")
    entries: dict[str, tuple[int, bytes]] = {}
    total = 0
    try:
        with tarfile.open(fileobj=io.BytesIO(raw), mode="r:*") as archive:
            for member in archive:
                name = member.name
                relative = Path(name)
                if (not member.isfile() or relative.is_absolute() or ".." in relative.parts or
                        relative.as_posix() != name or name in entries or not name or
                        member.mode < 0 or member.mode > 0o7777 or member.size < 0):
                    raise BuildEvidenceError("source archive contains an unsafe or duplicate member")
                total += member.size
                if total > MAX_SOURCE_ARCHIVE_BYTES or len(entries) >= 50_000:
                    raise BuildEvidenceError("source archive contents exceed the bounded snapshot size")
                stream = archive.extractfile(member)
                if stream is None:
                    raise BuildEvidenceError("source archive member cannot be read")
                content = stream.read(member.size + 1)
                if len(content) != member.size:
                    raise BuildEvidenceError("source archive member size differs from its header")
                entries[name] = (member.mode, content)
    except (tarfile.TarError, EOFError, OSError) as error:
        raise BuildEvidenceError("source archive cannot be read as a complete snapshot") from error
    if not entries:
        raise BuildEvidenceError("source archive input set is empty")
    digest = hashlib.sha256((SCHEMA + "\0").encode("utf-8"))
    for name, (mode, content) in sorted(entries.items()):
        digest.update(name.encode("utf-8") + b"\0")
        digest.update(f"{mode:o}".encode("ascii") + b"\0")
        digest.update(str(len(content)).encode("ascii") + b"\0")
        digest.update(content + b"\0")
    return SourceIdentity(digest.hexdigest(), len(entries))


def current_manifest(
    *,
    root: Path,
    aar_abi: str,
    target_platform: str,
    split_per_abi: bool,
    aar: Path,
    app_apk: Path,
    test_apk: Path,
    source_inputs: Iterable[str] = SOURCE_INPUTS,
) -> dict[str, str]:
    return _artifact_manifest(
        root=root, source=canonical_source_identity(root, source_inputs),
        aar_abi=aar_abi, target_platform=target_platform, split_per_abi=split_per_abi,
        aar=aar, app_apk=app_apk, test_apk=test_apk,
    )


def archived_manifest(
    *, root: Path, source_archive: Path, source_archive_sha256: str,
    aar_abi: str, target_platform: str, split_per_abi: bool,
    aar: Path, app_apk: Path, test_apk: Path,
) -> dict[str, str]:
    """Verify original artifact provenance, without claiming the checkout is unchanged."""
    return _artifact_manifest(
        root=root, source=archived_source_identity(source_archive, source_archive_sha256),
        aar_abi=aar_abi, target_platform=target_platform, split_per_abi=split_per_abi,
        aar=aar, app_apk=app_apk, test_apk=test_apk,
    )


def _artifact_manifest(
    *, root: Path, source: SourceIdentity, aar_abi: str, target_platform: str,
    split_per_abi: bool, aar: Path, app_apk: Path, test_apk: Path,
) -> dict[str, str]:
    supported = {
        ("x86_64", "android-x64", False),
        ("arm64-v8a", "android-arm64", True),
    }
    if (aar_abi, target_platform, split_per_abi) not in supported:
        raise BuildEvidenceError(
            "ABI, target platform, and split-per-ABI mode are not a supported exact build tuple"
        )
    aar_path, aar_sha256 = _artifact_identity(root, aar, label="AAR")
    app_path, app_sha256 = _artifact_identity(root, app_apk, label="application APK")
    test_path, test_sha256 = _artifact_identity(root, test_apk, label="androidTest APK")
    return {
        "schema": SCHEMA,
        "source_sha256": source.sha256,
        "source_file_count": str(source.file_count),
        "aar_abi": aar_abi,
        "target_platform": target_platform,
        "split_per_abi": "1" if split_per_abi else "0",
        "aar_path": aar_path,
        "aar_sha256": aar_sha256,
        "app_apk_path": app_path,
        "app_apk_sha256": app_sha256,
        "test_apk_path": test_path,
        "test_apk_sha256": test_sha256,
    }


def _serialize(manifest: dict[str, str]) -> str:
    return "".join(f"{key}={manifest[key]}\n" for key in REQUIRED_KEYS)


def write_evidence(path: Path, manifest: dict[str, str]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary_name: str | None = None
    try:
        with tempfile.NamedTemporaryFile(
            mode="w",
            encoding="utf-8",
            dir=path.parent,
            prefix=f".{path.name}.",
            delete=False,
        ) as temporary:
            temporary.write(_serialize(manifest))
            temporary.flush()
            os.fsync(temporary.fileno())
            temporary_name = temporary.name
        os.replace(temporary_name, path)
    except OSError as error:
        if temporary_name is not None:
            Path(temporary_name).unlink(missing_ok=True)
        raise BuildEvidenceError(f"cannot write build evidence {path}: {error}") from error


def read_evidence(path: Path) -> dict[str, str]:
    if path.is_symlink() or not path.is_file():
        raise BuildEvidenceError(f"build evidence is missing, not regular, or symbolic: {path}")
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except (OSError, UnicodeDecodeError) as error:
        raise BuildEvidenceError(f"cannot read UTF-8 build evidence {path}: {error}") from error
    manifest: dict[str, str] = {}
    for line in lines:
        if not line or "=" not in line:
            raise BuildEvidenceError(f"build evidence contains a malformed line: {line!r}")
        key, value = line.split("=", 1)
        if key not in REQUIRED_KEYS:
            raise BuildEvidenceError(f"build evidence contains an unknown key: {key}")
        if key in manifest:
            raise BuildEvidenceError(f"build evidence contains a duplicate key: {key}")
        if not value:
            raise BuildEvidenceError(f"build evidence contains an empty value: {key}")
        manifest[key] = value
    missing = [key for key in REQUIRED_KEYS if key not in manifest]
    if missing:
        raise BuildEvidenceError(
            "build evidence is missing required keys: " + ", ".join(missing)
        )
    for key in ("source_sha256", "aar_sha256", "app_apk_sha256", "test_apk_sha256"):
        value = manifest[key]
        if len(value) != SHA256_LENGTH or any(character not in "0123456789abcdef" for character in value):
            raise BuildEvidenceError(f"build evidence contains a non-canonical SHA-256: {key}")
    return manifest


def verify_evidence(path: Path, current: dict[str, str]) -> None:
    recorded = read_evidence(path)
    mismatches = [
        key
        for key in REQUIRED_KEYS
        if recorded.get(key) != current.get(key)
    ]
    if mismatches:
        raise BuildEvidenceError(
            "build evidence does not match current source/artifacts: " + ", ".join(mismatches)
        )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=("write", "verify", "verify-archived"))
    parser.add_argument("--repo-root", type=Path, required=True)
    parser.add_argument("--evidence", type=Path, required=True)
    parser.add_argument("--aar-abi", required=True)
    parser.add_argument("--target-platform", required=True)
    parser.add_argument("--split-per-abi", action="store_true")
    parser.add_argument("--aar", type=Path, required=True)
    parser.add_argument("--app-apk", type=Path, required=True)
    parser.add_argument("--test-apk", type=Path, required=True)
    parser.add_argument("--source-archive", type=Path)
    parser.add_argument("--source-archive-sha256")
    args = parser.parse_args()
    if args.action == "verify-archived":
        if args.source_archive is None or args.source_archive_sha256 is None:
            parser.error("verify-archived requires the original archive and its pinned SHA-256")
    elif args.source_archive is not None or args.source_archive_sha256 is not None:
        parser.error("archived source is only allowed for verify-archived, never write or current-source verify")
    return args


def main() -> int:
    args = parse_args()
    try:
        source_arguments = ({"source_archive": args.source_archive,
                             "source_archive_sha256": args.source_archive_sha256}
                            if args.action == "verify-archived" else {})
        resolver = archived_manifest if args.action == "verify-archived" else current_manifest
        manifest = resolver(
            root=args.repo_root,
            aar_abi=args.aar_abi,
            target_platform=args.target_platform,
            split_per_abi=args.split_per_abi,
            aar=args.aar,
            app_apk=args.app_apk,
            test_apk=args.test_apk,
            **source_arguments,
        )
        if args.action == "write":
            write_evidence(args.evidence, manifest)
            status = "written"
        else:
            verify_evidence(args.evidence, manifest)
            status = "verified"
    except (BuildEvidenceError, OSError) as error:
        print(f"android debug build evidence: {error}", file=sys.stderr)
        return 1
    print(f"android_debug_build_evidence={status}")
    print("android_debug_build_source_scope=" +
          ("archived_build_snapshot" if args.action == "verify-archived" else "current_checkout"))
    print(f"android_debug_build_evidence_path={args.evidence}")
    print(f"android_debug_build_source_sha256={manifest['source_sha256']}")
    print(f"android_debug_build_aar_sha256={manifest['aar_sha256']}")
    print(f"android_debug_build_app_apk_sha256={manifest['app_apk_sha256']}")
    print(f"android_debug_build_test_apk_sha256={manifest['test_apk_sha256']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
