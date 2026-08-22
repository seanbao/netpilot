#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=env.sh
source "$REPO_ROOT/scripts/env.sh"

AAR_ABI=""
AAR_VARIANT="standard"
TARGET_PLATFORM=""
SPLIT_PER_ABI=0
REUSE_BUILT_APKS=0
ADB_SERIAL="${ADB_SERIAL:-${ANDROID_SERIAL:-}}"
GRADLEW="${GRADLEW:-$REPO_ROOT/ui/flutter/android/gradlew}"
ADB="${ADB:-adb}"
DEBUG_X64_APK="${DEBUG_X64_APK:-$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-debug.apk}"
DEBUG_ARM64_APK="${DEBUG_ARM64_APK:-$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk}"
DEBUG_ANDROID_TEST_APK="${DEBUG_ANDROID_TEST_APK:-$REPO_ROOT/ui/flutter/build/app/outputs/apk/androidTest/debug/app-debug-androidTest.apk}"
BUILD_EVIDENCE_TOOL="${BUILD_EVIDENCE_TOOL:-$REPO_ROOT/scripts/android_debug_build_evidence.py}"
CONFIRM_DEVICE_INSTALL_TOOL="${CONFIRM_DEVICE_INSTALL_TOOL:-$REPO_ROOT/scripts/android_confirm_miui_usb_install.py}"
BUILD_EVIDENCE_DIR="${BUILD_EVIDENCE_DIR:-$REPO_ROOT/ui/flutter/build/app/outputs/apk}"
CONFIRM_DEVICE_INSTALL_UI=0

usage() {
    cat <<'EOF'
Usage: scripts/android-install-debug-test.sh --aar-abi ABI --target-platform PLATFORM [options]

Install the debug application APK and only after that installation succeeds install the
debug androidTest APK. Separate Gradle invocations are intentional: multiple install tasks
in one invocation have no stable task ordering contract.

Required:
  --aar-abi ABI              x86_64 or arm64-v8a.
  --target-platform PLATFORM android-x64 or android-arm64, matching the ABI.

Options:
  --serial SERIAL            Bind Gradle and every direct adb install to one exact device.
  --split-per-abi            Pass -Psplit-per-abi=true to both Gradle invocations.
  --reuse-built-apks         Verify current source/AAR/APKs against build evidence before install.
  --confirm-device-install-ui
                             Confirm only an exact MIUI SecurityCenter USB-install dialog.
  -h, --help                 Show this help.
EOF
}

require_option_value() {
    local option="$1"
    if (($# < 2)) || [[ -z "$2" ]]; then
        echo "$option requires a non-empty value." >&2
        exit 2
    fi
}

while (($#)); do
    case "$1" in
        --aar-abi)
            require_option_value "$@"
            AAR_ABI="$2"
            shift 2
            ;;
        --target-platform)
            require_option_value "$@"
            TARGET_PLATFORM="$2"
            shift 2
            ;;
        --serial)
            require_option_value "$@"
            ADB_SERIAL="$2"
            shift 2
            ;;
        --split-per-abi)
            SPLIT_PER_ABI=1
            shift
            ;;
        --reuse-built-apks)
            REUSE_BUILT_APKS=1
            shift
            ;;
        --confirm-device-install-ui)
            CONFIRM_DEVICE_INSTALL_UI=1
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

case "$AAR_ABI:$TARGET_PLATFORM" in
    x86_64:android-x64|arm64-v8a:android-arm64)
        ;;
    *)
        echo "--aar-abi and --target-platform must be a supported matching pair." >&2
        exit 2
        ;;
esac

if [[ "$ADB_SERIAL" == *[[:space:]]* ]]; then
    echo "--serial or ANDROID_SERIAL must not contain whitespace." >&2
    exit 2
fi
if ((CONFIRM_DEVICE_INSTALL_UI)) && [[ -z "$ADB_SERIAL" ]]; then
    echo "--confirm-device-install-ui requires one explicit --serial or ANDROID_SERIAL." >&2
    exit 2
fi

run_test_install() {
    local confirmation_pid=""
    local status=0
    if ((CONFIRM_DEVICE_INSTALL_UI)); then
        python3 "$CONFIRM_DEVICE_INSTALL_TOOL" \
            --adb "$ADB" \
            --serial "$ADB_SERIAL" \
            --timeout-seconds 180 &
        confirmation_pid=$!
    fi
    if "$@"; then
        status=0
    else
        status=$?
    fi
    if [[ -n "$confirmation_pid" ]]; then
        if kill -0 "$confirmation_pid" 2>/dev/null; then
            kill "$confirmation_pid" 2>/dev/null || true
        fi
        wait "$confirmation_pid" 2>/dev/null || true
    fi
    return "$status"
}

case "$AAR_ABI" in
    x86_64)
        debug_app_apk="$DEBUG_X64_APK"
        aar_path="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-$AAR_VARIANT-x86_64.aar"
        ;;
    arm64-v8a)
        debug_app_apk="$DEBUG_ARM64_APK"
        aar_path="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-$AAR_VARIANT-arm64-v8a.aar"
        ;;
esac
build_evidence="$BUILD_EVIDENCE_DIR/netpilot-$AAR_VARIANT-$AAR_ABI-debug-build.evidence"
evidence_args=(
    --repo-root "$REPO_ROOT"
    --evidence "$build_evidence"
    --aar-abi "$AAR_ABI"
    --target-platform "$TARGET_PLATFORM"
    --aar "$aar_path"
    --app-apk "$debug_app_apk"
    --test-apk "$DEBUG_ANDROID_TEST_APK"
)
if ((SPLIT_PER_ABI)); then
    evidence_args+=(--split-per-abi)
fi

if ((REUSE_BUILT_APKS)); then
    for apk in "$debug_app_apk" "$DEBUG_ANDROID_TEST_APK"; do
        if [[ ! -f "$apk" ]]; then
            echo "Existing debug APK is missing: $apk" >&2
            exit 2
        fi
    done
    if ! command -v "$ADB" >/dev/null 2>&1; then
        echo "adb is unavailable: $ADB" >&2
        exit 2
    fi

    printf 'Verifying current source, AAR, application APK, and androidTest APK build evidence.\n'
    PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
        verify \
        "${evidence_args[@]}"

    printf 'Installing existing debug application APK before androidTest APK.\n'
    adb_args=()
    if [[ -n "$ADB_SERIAL" ]]; then
        adb_args=(-s "$ADB_SERIAL")
    fi
    "$ADB" "${adb_args[@]}" install -r "$debug_app_apk"

    printf 'Application installation succeeded; installing existing debug androidTest APK.\n'
    run_test_install "$ADB" "${adb_args[@]}" install -r -t "$DEBUG_ANDROID_TEST_APK"
    exit 0
fi

if [[ ! -x "$GRADLEW" ]]; then
    echo "Gradle wrapper is not executable: $GRADLEW" >&2
    exit 2
fi

gradle_properties=(
    "-PnetpilotAarAbi=$AAR_ABI"
    "-PnetpilotAarVariant=$AAR_VARIANT"
    "-Ptarget-platform=$TARGET_PLATFORM"
)
if ((SPLIT_PER_ABI)); then
    gradle_properties+=("-Psplit-per-abi=true")
fi
if [[ -n "$ADB_SERIAL" ]]; then
    export ANDROID_SERIAL="$ADB_SERIAL"
fi

cd "$REPO_ROOT/ui/flutter/android"

printf 'Installing debug application APK before androidTest APK.\n'
"$GRADLEW" "${gradle_properties[@]}" installDebug

printf 'Application installation succeeded; installing debug androidTest APK.\n'
run_test_install "$GRADLEW" "${gradle_properties[@]}" installDebugAndroidTest

printf 'Writing source/AAR/application/androidTest content evidence for later reuse.\n'
PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
    write \
    "${evidence_args[@]}"
