#!/usr/bin/env python3
"""Generate or read-only verify NetPilot's pinned protobuf bindings."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
from typing import Any, Iterable


REPOSITORY = Path(__file__).resolve().parents[1]
FINGERPRINT_PATTERN = re.compile(r"^sha256:[0-9a-f]{64}$")
SHA256_PATTERN = re.compile(r"^[0-9a-f]{64}$")


class BindingGenerationError(RuntimeError):
    """Raised when a pinned tool or generated binding violates the contract."""


@dataclass(frozen=True)
class LockedPubPackage:
    version: str
    sha256: str


@dataclass(frozen=True)
class BindingTree:
    name: str
    generated: Path
    committed: Path


def load_toolchain(path: Path) -> dict[str, Any]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise BindingGenerationError(f"cannot read toolchain manifest {path}: {error}") from error
    if not isinstance(value, dict):
        raise BindingGenerationError(f"toolchain manifest {path} must contain an object")
    return value


def locked_pub_package(lockfile: Path, package: str) -> LockedPubPackage:
    """Read one hosted package version and archive hash without a YAML dependency."""

    try:
        lines = lockfile.read_text(encoding="utf-8").splitlines()
    except OSError as error:
        raise BindingGenerationError(f"cannot read Dart lockfile {lockfile}: {error}") from error

    header = f"  {package}:"
    start = next((index for index, line in enumerate(lines) if line == header), None)
    if start is None:
        raise BindingGenerationError(f"Dart lockfile has no {package!r} package")
    end = next(
        (
            index
            for index in range(start + 1, len(lines))
            if lines[index].startswith("  ")
            and not lines[index].startswith("    ")
            and lines[index].endswith(":")
        ),
        len(lines),
    )
    block = lines[start + 1 : end]
    version = _lock_scalar(block, "    version:")
    archive_sha256 = _lock_scalar(block, "      sha256:")
    if not version:
        raise BindingGenerationError(f"Dart lockfile package {package!r} has no version")
    if SHA256_PATTERN.fullmatch(archive_sha256) is None:
        raise BindingGenerationError(
            f"Dart lockfile package {package!r} has an invalid archive SHA-256"
        )
    return LockedPubPackage(version=version, sha256=archive_sha256)


def _lock_scalar(lines: Iterable[str], prefix: str) -> str:
    for line in lines:
        if line.startswith(prefix):
            return line[len(prefix) :].strip().strip('"')
    return ""


def compare_trees(expected: Path, actual: Path) -> tuple[str, ...]:
    expected_files = _tree_files(expected)
    actual_files = _tree_files(actual)
    differences: list[str] = []
    for relative in sorted(expected_files.keys() - actual_files.keys()):
        differences.append(f"missing committed file: {relative}")
    for relative in sorted(actual_files.keys() - expected_files.keys()):
        differences.append(f"unexpected committed file: {relative}")
    for relative in sorted(expected_files.keys() & actual_files.keys()):
        if expected_files[relative] != actual_files[relative]:
            differences.append(f"stale committed file: {relative}")
    return tuple(differences)


def _tree_files(root: Path) -> dict[str, bytes]:
    if not root.is_dir():
        return {}
    result: dict[str, bytes] = {}
    for path in sorted(root.rglob("*")):
        if path.is_symlink():
            raise BindingGenerationError(f"generated binding tree must not contain symlinks: {path}")
        if path.is_file():
            result[path.relative_to(root).as_posix()] = path.read_bytes()
    return result


def _nested(mapping: dict[str, Any], *keys: str) -> Any:
    value: Any = mapping
    for key in keys:
        if not isinstance(value, dict) or key not in value:
            raise BindingGenerationError(f"toolchain manifest is missing {'.'.join(keys)}")
        value = value[key]
    return value


def _run(command: list[str], *, cwd: Path, capture: bool = False) -> str:
    try:
        completed = subprocess.run(
            command,
            cwd=cwd,
            check=False,
            capture_output=capture,
            text=True,
        )
    except OSError as error:
        raise BindingGenerationError(f"cannot execute {command[0]}: {error}") from error
    if completed.returncode != 0:
        detail = ""
        if capture:
            detail = (completed.stdout + completed.stderr).strip()
        suffix = f"\n{detail}" if detail else ""
        raise BindingGenerationError(
            f"command failed with exit code {completed.returncode}: {shlex.join(command)}{suffix}"
        )
    return completed.stdout.strip() if capture else ""


def _dart_sdk_version(dart: str, repository: Path) -> str:
    try:
        completed = subprocess.run(
            [dart, "--version"],
            cwd=repository,
            check=False,
            capture_output=True,
            text=True,
        )
    except OSError as error:
        raise BindingGenerationError(f"cannot execute {dart}: {error}") from error
    output = (completed.stdout + completed.stderr).strip()
    match = re.search(r"Dart SDK version: ([^ ]+)", output)
    if completed.returncode != 0 or match is None:
        raise BindingGenerationError(f"cannot determine Dart SDK version from: {output}")
    return match.group(1)


def _require_command(name: str) -> str:
    path = shutil.which(name)
    if path is None:
        raise BindingGenerationError(f"required command is unavailable: {name}")
    return path


def _verify_exact(name: str, actual: str, expected: str) -> None:
    if actual != expected:
        raise BindingGenerationError(f"{name} version {actual!r} does not match pinned {expected!r}")


def _package_root(package_config: Path, package: str) -> Path:
    try:
        config = json.loads(package_config.read_text(encoding="utf-8"))
        packages = config["packages"]
    except (OSError, KeyError, TypeError, json.JSONDecodeError) as error:
        raise BindingGenerationError(
            f"cannot read Dart package configuration {package_config}: {error}; "
            "run dart pub get --enforce-lockfile"
        ) from error
    entry = next(
        (item for item in packages if isinstance(item, dict) and item.get("name") == package),
        None,
    )
    if entry is None or not isinstance(entry.get("rootUri"), str):
        raise BindingGenerationError(f"Dart package configuration has no {package!r} package")
    from urllib.parse import unquote, urlparse

    parsed = urlparse(entry["rootUri"])
    if parsed.scheme != "file":
        raise BindingGenerationError(f"Dart package {package!r} must resolve to a local file URI")
    return Path(unquote(parsed.path)).resolve()


def _metadata_files(
    *,
    fingerprint: str,
    source_sha256: str,
    protocol_version: int,
) -> tuple[str, str, str]:
    go = f'''// Code generated by scripts/generate_bridge_bindings.py. DO NOT EDIT.

package contractv1

const (
\tProtocolVersion uint32 = {protocol_version}
\tSchemaFingerprint = "{fingerprint}"
\tSchemaSourceSHA256 = "{source_sha256}"
)
'''
    dart = f'''// Code generated by scripts/generate_bridge_bindings.py. DO NOT EDIT.

const int netPilotProtocolVersion = {protocol_version};
const String netPilotSchemaFingerprint =
    '{fingerprint}';
const String netPilotSchemaSourceSha256 =
    '{source_sha256}';
'''
    java = f'''// Code generated by scripts/generate_bridge_bindings.py. DO NOT EDIT.
package app.netpilot.contract.v1;

public final class SchemaMetadata {{
  public static final int PROTOCOL_VERSION = {protocol_version};
  public static final String SCHEMA_FINGERPRINT = "{fingerprint}";
  public static final String SCHEMA_SOURCE_SHA256 = "{source_sha256}";

  private SchemaMetadata() {{}}
}}
'''
    return go, dart, java


def _generate(repository: Path, protoc: str, workspace: Path) -> tuple[BindingTree, ...]:
    contract_root = repository / "contracts"
    schema_root = contract_root / "netpilot" / "v1"
    manifest = load_toolchain(schema_root / "toolchain.json")
    expected_protoc = str(_nested(manifest, "descriptor_generator", "version"))
    actual_protoc = _run([protoc, "--version"], cwd=repository, capture=True)
    _verify_exact("protoc", actual_protoc, expected_protoc)

    proto_files = tuple(
        path.relative_to(contract_root).as_posix() for path in sorted(schema_root.glob("*.proto"))
    )
    if not proto_files:
        raise BindingGenerationError("no bridge protobuf sources found")

    fingerprint = (schema_root / "schema.fingerprint").read_text(encoding="utf-8").strip()
    source_sha256 = (schema_root / "schema-source.sha256").read_text(encoding="utf-8").strip()
    if FINGERPRINT_PATTERN.fullmatch(fingerprint) is None:
        raise BindingGenerationError("schema.fingerprint is not a canonical SHA-256 fingerprint")
    if SHA256_PATTERN.fullmatch(source_sha256) is None:
        raise BindingGenerationError("schema-source.sha256 is not a canonical SHA-256 hash")
    protocol_version = _nested(manifest, "protocol_version")
    if not isinstance(protocol_version, int) or protocol_version < 1:
        raise BindingGenerationError("protocol_version must be a positive integer")

    go_config = _nested(manifest, "language_generators", "go")
    go_module = str(_nested(go_config, "module"))
    go_version = str(_nested(go_config, "version"))
    actual_go_version = _run(
        ["go", "list", "-mod=readonly", "-m", "-f", "{{.Version}}", go_module],
        cwd=repository,
        capture=True,
    )
    _verify_exact(go_module, actual_go_version, go_version)
    go_plugin = workspace / "tools" / "protoc-gen-go"
    go_plugin.parent.mkdir(parents=True)
    _run(
        [
            "go",
            "build",
            "-mod=readonly",
            "-trimpath",
            "-o",
            str(go_plugin),
            f"{go_module}/cmd/protoc-gen-go",
        ],
        cwd=repository,
    )
    actual_go_plugin = _run([str(go_plugin), "--version"], cwd=repository, capture=True)
    _verify_exact("protoc-gen-go", actual_go_plugin, f"protoc-gen-go {go_version}")

    dart_config = _nested(manifest, "language_generators", "dart")
    dart_package = str(_nested(dart_config, "package"))
    dart_version = str(_nested(dart_config, "version"))
    dart_sha256 = str(_nested(dart_config, "archive_sha256"))
    dart_runtime_package = str(_nested(dart_config, "runtime_package"))
    dart_runtime_version = str(_nested(dart_config, "runtime_version"))
    dart_runtime_sha256 = str(_nested(dart_config, "runtime_archive_sha256"))
    dart_formatter_version = str(_nested(dart_config, "formatter_dart_sdk_version"))
    dart_lock = repository / "ui" / "flutter" / "pubspec.lock"
    _verify_pub_lock(dart_lock, dart_package, dart_version, dart_sha256)
    _verify_pub_lock(
        dart_lock,
        dart_runtime_package,
        dart_runtime_version,
        dart_runtime_sha256,
    )
    support_packages = dart_config.get("support_packages", [])
    if not isinstance(support_packages, list):
        raise BindingGenerationError("Dart support_packages must be a list")
    for support_package in support_packages:
        if not isinstance(support_package, dict):
            raise BindingGenerationError("each Dart support package pin must be an object")
        _verify_pub_lock(
            dart_lock,
            str(_nested(support_package, "package")),
            str(_nested(support_package, "version")),
            str(_nested(support_package, "archive_sha256")),
        )
    dart = _require_command("dart")
    _verify_exact("Dart formatter SDK", _dart_sdk_version(dart, repository), dart_formatter_version)
    package_config = repository / "ui" / "flutter" / ".dart_tool" / "package_config.json"
    dart_plugin = _package_root(package_config, dart_package) / "bin" / "protoc_plugin.dart"
    if not dart_plugin.is_file():
        raise BindingGenerationError(f"pinned Dart generator entrypoint is missing: {dart_plugin}")
    dart_wrapper = workspace / "tools" / "protoc-gen-dart"
    dart_wrapper.write_text(
        "#!/usr/bin/env bash\nset -euo pipefail\n"
        f"exec {shlex.quote(dart)} --packages={shlex.quote(str(package_config))} "
        f"{shlex.quote(str(dart_plugin))}\n",
        encoding="utf-8",
    )
    dart_wrapper.chmod(0o755)

    java_config = _nested(manifest, "language_generators", "java_lite")
    _verify_exact(
        "Java lite generator",
        str(_nested(java_config, "generator_version")),
        expected_protoc,
    )
    java_coordinate = str(_nested(java_config, "runtime_coordinate"))
    java_sha256 = str(_nested(java_config, "runtime_jar_sha256"))
    if SHA256_PATTERN.fullmatch(java_sha256) is None:
        raise BindingGenerationError("Java lite runtime JAR SHA-256 is invalid")
    gradle = (repository / "ui" / "flutter" / "android" / "app" / "build.gradle.kts").read_text(
        encoding="utf-8"
    )
    if java_coordinate not in gradle or java_sha256 not in gradle:
        raise BindingGenerationError(
            "Android Gradle configuration does not pin the Java lite runtime coordinate and SHA-256"
        )

    go_output = workspace / "go"
    dart_output = workspace / "dart"
    java_output = workspace / "java"
    go_output.mkdir()
    dart_output.mkdir()
    java_output.mkdir()
    common = [
        protoc,
        "--proto_path=.",
        "--fatal_warnings",
    ]
    _run(
        [
            *common,
            f"--plugin=protoc-gen-go={go_plugin}",
            f"--go_out={go_output}",
            "--go_opt=paths=source_relative",
            *proto_files,
        ],
        cwd=contract_root,
    )
    _run(
        [
            *common,
            f"--plugin=protoc-gen-dart={dart_wrapper}",
            f"--dart_out={dart_output}",
            *proto_files,
        ],
        cwd=contract_root,
    )
    _run(
        [*common, f"--java_out=lite:{java_output}", *proto_files],
        cwd=contract_root,
    )

    generated_go = go_output / "netpilot" / "v1"
    generated_dart = dart_output / "netpilot" / "v1"
    generated_java = java_output / "app" / "netpilot" / "contract" / "v1"
    go_metadata, dart_metadata, java_metadata = _metadata_files(
        fingerprint=fingerprint,
        source_sha256=source_sha256,
        protocol_version=protocol_version,
    )
    (generated_go / "schema_metadata.go").write_text(go_metadata, encoding="utf-8")
    (generated_dart / "schema_metadata.dart").write_text(dart_metadata, encoding="utf-8")
    (generated_java / "SchemaMetadata.java").write_text(java_metadata, encoding="utf-8")
    # protoc_plugin 22.1.0 supports the app's Dart 3.3 language floor. Its
    # output is normalized by the formatter shipped in the repository-pinned
    # Flutter SDK so both generation and formatting remain byte-reproducible.
    _run([dart, "format", str(dart_output)], cwd=repository, capture=True)

    return (
        BindingTree(
            name="Go",
            generated=generated_go,
            committed=repository / "internal" / "contract" / "gen" / "netpilot" / "v1",
        ),
        BindingTree(
            name="Dart",
            generated=generated_dart,
            committed=repository / "ui" / "flutter" / "lib" / "bridge" / "gen" / "netpilot" / "v1",
        ),
        BindingTree(
            name="Java lite",
            generated=generated_java,
            committed=(
                repository
                / "ui"
                / "flutter"
                / "android"
                / "app"
                / "src"
                / "main"
                / "java"
                / "app"
                / "netpilot"
                / "contract"
                / "v1"
            ),
        ),
    )


def _verify_pub_lock(
    lockfile: Path,
    package: str,
    expected_version: str,
    expected_sha256: str,
) -> None:
    actual = locked_pub_package(lockfile, package)
    _verify_exact(f"Dart package {package}", actual.version, expected_version)
    _verify_exact(f"Dart archive {package}", actual.sha256, expected_sha256)


def _replace_tree(source: Path, destination: Path) -> None:
    if destination.exists():
        shutil.rmtree(destination)
    destination.parent.mkdir(parents=True, exist_ok=True)
    shutil.copytree(source, destination)


def generate_or_verify(repository: Path, protoc: str, *, write: bool) -> None:
    with tempfile.TemporaryDirectory(prefix="netpilot-bridge-bindings-") as directory:
        trees = _generate(repository.resolve(), protoc, Path(directory))
        if write:
            for tree in trees:
                _replace_tree(tree.generated, tree.committed)
                print(f"bridge_bindings_written_{tree.name.lower().replace(' ', '_')}={tree.committed}")
            return

        failures: list[str] = []
        for tree in trees:
            differences = compare_trees(tree.generated, tree.committed)
            failures.extend(f"{tree.name}: {difference}" for difference in differences)
        if failures:
            detail = "\n".join(f"- {failure}" for failure in failures)
            raise BindingGenerationError(
                "committed protobuf bindings do not match pinned generation; "
                f"run scripts/generate_bridge_bindings.py --write\n{detail}"
            )


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repository", type=Path, default=REPOSITORY)
    parser.add_argument("--protoc", default=os.environ.get("PROTOC", "protoc"))
    parser.add_argument(
        "--write",
        action="store_true",
        help="replace only the three committed generated binding roots",
    )
    args = parser.parse_args()
    try:
        generate_or_verify(args.repository, args.protoc, write=args.write)
    except (BindingGenerationError, OSError) as error:
        print(f"bridge bindings: {error}", file=sys.stderr)
        return 1
    print("bridge_bindings=passed")
    print("bridge_bindings_mode=" + ("write" if args.write else "read_only_check"))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
