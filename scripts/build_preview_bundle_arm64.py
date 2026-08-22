#!/usr/bin/env python3
"""Build and package an ARM64 Debug Preview candidate without using a device."""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

if __package__:
    from . import package_preview_candidate as preview
else:
    import package_preview_candidate as preview


ABI = "arm64-v8a"
TARGET_PLATFORM = "android-arm64"
PLUGIN_REGISTRANT = "ui/flutter/android/app/src/main/java/io/flutter/plugins/GeneratedPluginRegistrant.java"


def freeze_source(root: Path, destination: Path):
    rows = preview.source_snapshot(root)
    for row in rows:
        relative = Path(row["path"])
        path = destination / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(preview.regular(root / relative), path)
        path.chmod(row["mode"])
    if preview.source_snapshot(destination) != rows or preview.source_snapshot(root) != rows:
        raise preview.PackageError("source_changed_while_freezing")
    return rows


def build_preview(root: Path, out: Path):
    root = root.resolve()
    if not out.is_absolute():
        raise preview.PackageError("new_absolute_output_outside_repository_required")
    out = Path(os.path.abspath(out))
    if (out.is_relative_to(root) or out.exists() or not out.parent.is_dir()
            or any(path.is_symlink() for path in (out, *out.parents))):
        raise preview.PackageError("new_absolute_output_outside_repository_required")

    environment = os.environ.copy()
    for name in ("NETPILOT_PRIVATE_YAML", "MAKEFLAGS", "MFLAGS", "MAKEOVERRIDES", "MAKEFILES", "GNUMAKEFLAGS"):
        environment.pop(name, None)
    environment["GOWORK"] = "off"
    environment["NETPILOT_ANDROID_AAR_ABI"] = ABI
    environment["NETPILOT_ANDROID_AAR_VARIANT"] = "standard"

    with tempfile.TemporaryDirectory(prefix="netpilot-preview-arm64-") as directory:
        workspace = Path(directory)
        source = workspace / "source"
        rows = freeze_source(root, source)
        flutter = source / "ui/flutter"
        android = flutter / "android"
        outputs = flutter / "build/app/outputs"
        aar = android / "app/libs/netpilot-standard-arm64-v8a.aar"
        app_apk = outputs / "flutter-apk/app-arm64-v8a-debug.apk"
        gradle_apk = outputs / "apk/debug/app-arm64-v8a-debug.apk"
        test_apk = outputs / "apk/androidTest/debug/app-debug-androidTest.apk"

        subprocess.run(["flutter", "pub", "get", "--enforce-lockfile"], cwd=flutter, env=environment, check=True)
        subprocess.run([
            "flutter", "build", "apk", "--config-only", "--no-pub",
            "--debug", "--split-per-abi", "--target-platform", TARGET_PLATFORM,
        ], cwd=flutter, env=environment, check=True)
        # Flutter generates this build input from the locked package graph.
        prepared = preview.source_snapshot(source)
        if ([row for row in prepared if row["path"] != PLUGIN_REGISTRANT]
                != [row for row in rows if row["path"] != PLUGIN_REGISTRANT]):
            raise preview.PackageError("source_changed_during_flutter_configuration")

        subprocess.run(["make", "android-aar-arm64"], cwd=source, env=environment, check=True)
        gradle = [
            "./gradlew", "--no-daemon",
            f"-PnetpilotAarAbi={ABI}", "-PnetpilotAarVariant=standard",
            f"-Ptarget-platform={TARGET_PLATFORM}", "-Psplit-per-abi=true",
        ]
        subprocess.run(
            [*gradle, ":app:assembleDebug", ":app:assembleDebugAndroidTest"],
            cwd=android, env=environment, check=True,
        )
        preview.verify_android_debug_apk(app_apk, expected_abi=ABI, matching_apk_path=gradle_apk)
        subprocess.run(
            [*gradle, "--offline", f"-PnetpilotInventoryApk={app_apk}", ":app:exportDebugRuntimeInventory"],
            cwd=android, env=environment, check=True,
        )

        if preview.source_snapshot(source) != prepared:
            raise preview.PackageError("source_changed_during_build")
        evidence_path = workspace / "build.evidence"
        manifest = preview.evidence.current_manifest(
            root=source, aar_abi=ABI, target_platform=TARGET_PLATFORM,
            split_per_abi=True, aar=aar, app_apk=app_apk, test_apk=test_apk,
        )
        preview.evidence.write_evidence(evidence_path, manifest)
        return preview.package(
            source, evidence_path, outputs / "netpilot/debug-runtime-inventory.json", None, out,
        )


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    try:
        bundle = build_preview(Path(__file__).resolve().parents[1], args.out)
    except (RuntimeError, OSError, subprocess.CalledProcessError, ValueError) as error:
        print(f"Android Debug Preview build failed: {error}", file=sys.stderr)
        return 1
    print(f"preview_candidate={args.out}")
    print(f"full_source_sha256={bundle['full_source']['sha256']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
