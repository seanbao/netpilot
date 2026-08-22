#!/usr/bin/env python3
"""Verify that an Android APK carries NetPilot's exact legal/source documents."""

from __future__ import annotations

import argparse
from pathlib import Path
import sys
from zipfile import BadZipFile, ZipFile


REPOSITORY = Path(__file__).resolve().parents[1]
LEGAL_ASSETS = {
    "assets/flutter_assets/assets/legal/LICENSE.txt": "LICENSE",
    "assets/flutter_assets/assets/legal/THIRD_PARTY_NOTICES.md": "THIRD_PARTY_NOTICES.md",
    "assets/flutter_assets/assets/legal/SOURCE.md": "SOURCE.md",
    "assets/flutter_assets/assets/legal/PRIVACY.md": "PRIVACY.md",
    "assets/flutter_assets/assets/legal/GO_SQLITE3_LICENSE.txt": "ui/flutter/assets/legal/GO_SQLITE3_LICENSE.txt",
    "assets/flutter_assets/assets/legal/JULIANDAY_LICENSE.txt": "ui/flutter/assets/legal/JULIANDAY_LICENSE.txt",
    "assets/flutter_assets/assets/legal/GOFRS_UUID_LICENSE.txt": "ui/flutter/assets/legal/GOFRS_UUID_LICENSE.txt",
    "assets/flutter_assets/assets/legal/OKHTTP_LICENSE.txt": "ui/flutter/assets/legal/OKHTTP_LICENSE.txt",
    "assets/flutter_assets/assets/legal/OKIO_LICENSE.txt": "ui/flutter/assets/legal/OKIO_LICENSE.txt",
    "assets/flutter_assets/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json": "ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json",
    "assets/flutter_assets/assets/legal/MAVEN_WORK_RUNTIME_2.11.2.pom": "ui/flutter/assets/legal/MAVEN_WORK_RUNTIME_2.11.2.pom",
    "assets/flutter_assets/assets/legal/MAVEN_ROOM_RUNTIME_ANDROID_2.7.0.pom": "ui/flutter/assets/legal/MAVEN_ROOM_RUNTIME_ANDROID_2.7.0.pom",
    "assets/flutter_assets/assets/legal/GO_KRYPTO_LICENSE.json": "ui/flutter/assets/legal/GO_KRYPTO_LICENSE.json",
    "assets/flutter_assets/assets/legal/BROTLI_LICENSE.json": "ui/flutter/assets/legal/BROTLI_LICENSE.json",
    "assets/flutter_assets/assets/legal/AJG_FORM_LICENSE.json": "ui/flutter/assets/legal/AJG_FORM_LICENSE.json",
    "assets/flutter_assets/assets/legal/GENERIC_LIST_GO_LICENSE.json": "ui/flutter/assets/legal/GENERIC_LIST_GO_LICENSE.json",
    "assets/flutter_assets/assets/legal/BODGIT_PLUMBING_LICENSE.json": "ui/flutter/assets/legal/BODGIT_PLUMBING_LICENSE.json",
    "assets/flutter_assets/assets/legal/BODGIT_WINDOWS_LICENSE.json": "ui/flutter/assets/legal/BODGIT_WINDOWS_LICENSE.json",
    'assets/flutter_assets/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json': 'ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json',
    'assets/flutter_assets/assets/legal/MAVEN_ANNOTATION_JVM_1.9.1.pom': 'ui/flutter/assets/legal/MAVEN_ANNOTATION_JVM_1.9.1.pom',
    'assets/flutter_assets/assets/legal/MAVEN_EXIFINTERFACE_1.4.1.pom': 'ui/flutter/assets/legal/MAVEN_EXIFINTERFACE_1.4.1.pom',
    'assets/flutter_assets/assets/legal/MAVEN_ROOM_COMMON_JVM_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_ROOM_COMMON_JVM_2.7.0.pom',
    'assets/flutter_assets/assets/legal/MAVEN_SQLITE_ANDROID_2.5.0.pom': 'ui/flutter/assets/legal/MAVEN_SQLITE_ANDROID_2.5.0.pom',
    'assets/flutter_assets/assets/legal/MAVEN_SQLITE_FRAMEWORK_ANDROID_2.5.0.pom': 'ui/flutter/assets/legal/MAVEN_SQLITE_FRAMEWORK_ANDROID_2.5.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json': 'ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.activity_activity_1.8.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.activity_activity_1.8.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.annotation_annotation-experimental_1.4.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.annotation_annotation-experimental_1.4.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.arch.core_core-common_2.2.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.arch.core_core-common_2.2.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.arch.core_core-runtime_2.2.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.arch.core_core-runtime_2.2.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.collection_collection-jvm_1.4.2.pom': 'ui/flutter/assets/legal/MAVEN_androidx.collection_collection-jvm_1.4.2.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.concurrent_concurrent-futures-ktx_1.1.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.concurrent_concurrent-futures-ktx_1.1.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.concurrent_concurrent-futures_1.1.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.concurrent_concurrent-futures_1.1.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.core_core-ktx_1.13.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.core_core-ktx_1.13.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.core_core_1.13.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.core_core_1.13.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.customview_customview_1.0.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.customview_customview_1.0.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.fragment_fragment_1.7.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.fragment_fragment_1.7.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.interpolator_interpolator_1.0.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.interpolator_interpolator_1.0.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common-java8_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common-java8_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core-ktx_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core-ktx_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-process_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-process_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-runtime_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-runtime_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-service_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-service_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel-savedstate_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel-savedstate_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel_2.7.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel_2.7.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.loader_loader_1.0.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.loader_loader_1.0.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.profileinstaller_profileinstaller_1.3.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.profileinstaller_profileinstaller_1.3.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.savedstate_savedstate_1.2.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.savedstate_savedstate_1.2.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.startup_startup-runtime_1.1.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.startup_startup-runtime_1.1.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.tracing_tracing-ktx_1.2.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.tracing_tracing-ktx_1.2.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.tracing_tracing_1.2.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.tracing_tracing_1.2.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.versionedparcelable_versionedparcelable_1.1.1.pom': 'ui/flutter/assets/legal/MAVEN_androidx.versionedparcelable_versionedparcelable_1.1.1.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.viewpager_viewpager_1.0.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.viewpager_viewpager_1.0.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.window.extensions.core_core_1.0.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.window.extensions.core_core_1.0.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.window_window-java_1.2.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.window_window-java_1.2.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_androidx.window_window_1.2.0.pom': 'ui/flutter/assets/legal/MAVEN_androidx.window_window_1.2.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_com.getkeepsafe.relinker_relinker_1.4.5.pom': 'ui/flutter/assets/legal/MAVEN_com.getkeepsafe.relinker_relinker_1.4.5.pom',
 'assets/flutter_assets/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk7_1.9.10.pom': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk7_1.9.10.pom',
 'assets/flutter_assets/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk8_1.9.10.pom': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk8_1.9.10.pom',
 'assets/flutter_assets/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib_2.3.20.pom': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib_2.3.20.pom',
 'assets/flutter_assets/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-android_1.9.0.pom': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-android_1.9.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-core-jvm_1.9.0.pom': 'ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-core-jvm_1.9.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_org.jetbrains_annotations_23.0.0.pom': 'ui/flutter/assets/legal/MAVEN_org.jetbrains_annotations_23.0.0.pom',
 'assets/flutter_assets/assets/legal/MAVEN_org.jspecify_jspecify_1.0.0.pom': 'ui/flutter/assets/legal/MAVEN_org.jspecify_jspecify_1.0.0.pom',

}


class AndroidLegalAssetVerificationError(RuntimeError):
    """Raised when an APK omits or changes a required legal asset."""


def verify_android_legal_assets(
    apk: Path,
    repository: Path = REPOSITORY,
) -> None:
    if not apk.is_file():
        raise AndroidLegalAssetVerificationError(f"APK is missing: {apk}")
    try:
        with ZipFile(apk) as archive:
            names = archive.namelist()
            for asset, source_relative in LEGAL_ASSETS.items():
                if names.count(asset) != 1:
                    raise AndroidLegalAssetVerificationError(
                        f"APK must contain exactly one {asset}; found {names.count(asset)}"
                    )
                source = repository / source_relative
                if not source.is_file():
                    raise AndroidLegalAssetVerificationError(
                        f"legal source file is missing: {source_relative}"
                    )
                if archive.read(asset) != source.read_bytes():
                    raise AndroidLegalAssetVerificationError(
                        f"APK legal asset differs from source: {asset}"
                    )
    except (BadZipFile, KeyError, OSError) as error:
        raise AndroidLegalAssetVerificationError(
            f"cannot inspect APK legal assets: {error}"
        ) from error


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--apk", type=Path, required=True)
    parser.add_argument("--repository", type=Path, default=REPOSITORY)
    args = parser.parse_args()
    try:
        verify_android_legal_assets(args.apk, args.repository)
    except AndroidLegalAssetVerificationError as error:
        print(f"android legal assets: {error}", file=sys.stderr)
        return 1
    print("android_legal_assets=verified")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

