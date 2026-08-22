#!/usr/bin/env bash
set -euo pipefail
umask 077

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"


PACKAGE_NAME="app.netpilot.android"
TEST_PACKAGE_NAME="app.netpilot.android.test"
PRIVATE_YAML="${NETPILOT_PRIVATE_YAML:-$REPO_ROOT/.private/clash-meta-android.yaml}"
AAR_PATH="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-standard-arm64-v8a.aar"
APP_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk"
TEST_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/androidTest/debug/app-debug-androidTest.apk"
BUILD_EVIDENCE="$REPO_ROOT/ui/flutter/build/app/outputs/apk/netpilot-standard-arm64-v8a-debug-build.evidence"
BUILD_EVIDENCE_TOOL="$REPO_ROOT/scripts/android_debug_build_evidence.py"
PRIVATE_YAML_SOURCE_TOOL="$REPO_ROOT/scripts/android_private_yaml_device_source.py"
INSTALL_DEBUG_TEST="$REPO_ROOT/scripts/android-install-debug-test.sh"
DEVICE_CONTRACT="$REPO_ROOT/scripts/assert_android_device_contract.sh"
DEVICE_UI_READY="$REPO_ROOT/scripts/assert_android_device_ui_ready.py"
INSTALLED_APK_CONTRACT="$REPO_ROOT/scripts/assert_android_installed_apk_contract.sh"
LIVE_YAML_ASSET_CONTRACT="$REPO_ROOT/scripts/assert_android_live_yaml_test_asset.py"
PERMISSION_GATE="$REPO_ROOT/scripts/android-vpn-permission-e2e-gate.sh"
LIVE_YAML_GATE="$REPO_ROOT/scripts/android-live-yaml-smoke-arm64.sh"
NOTIFICATION_GATE="$REPO_ROOT/scripts/android-notification-stop-process-death-gate.sh"
NATIVE_GATE="$REPO_ROOT/scripts/android-native-runtime-process-death-gate.sh"
STICKY_COMPATIBILITY_EXIT_STATUS=75
WORKMANAGER_COMPATIBILITY_EXIT_STATUS=76
NATIVE_RECOVERY_TIMEOUT_SECONDS=180
REQUIRED_PHYSICAL_DEVICE_API=29
EXIT_CLEANUP_ADB_TIMEOUT_SECONDS="${ANDROID_PHYSICAL_ARM64_EXIT_CLEANUP_ADB_TIMEOUT_SECONDS:-5}"

ALLOW_APP_DATA_RESET=0
ADB_BIN="${ADB_BIN:-adb}"
ADB_SERIAL="${ANDROID_SERIAL:-}"
PRIVATE_YAML_DEVICE_PATH="${ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH:-}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-physical-arm64-runtime-suite/$(date +%Y%m%d-%H%M%S)}"
DEVICE_MUTATION_STARTED=0
SUITE_COMPLETED=0
CURRENT_STAGE="preflight"
STARTED_AT="$(date -Is)"
DEVICE_API=""
DEVICE_MANUFACTURER=""
FROZEN_BUILD_EVIDENCE=""
FROZEN_CANONICAL_BUILD_EVIDENCE=""
PRIVATE_YAML_SOURCE_EVIDENCE=""
FIXTURE_SHA256=""
FIXTURE_BYTES=""
PRIVATE_YAML_DEVICE_SHA256=""
PRIVATE_YAML_DEVICE_BYTES=""
PRIVATE_YAML_SOURCE_EVIDENCE_SHA256=""
FROZEN_BUILD_EVIDENCE_SHA256=""
XIAOMI_AUTOSTART_BASELINE_CONFIRMED=0

declare -A STAGE_STATUS=(
    [native_process_death_direct]="pending"
    [native_process_death_workmanager]="pending"
    [native_process_death_sticky]="pending"
    [permission]="pending"
    [live_yaml]="pending"
    [notification_stop]="pending"
)

usage() {
    cat <<'EOF'
Usage: scripts/android-physical-arm64-runtime-suite.sh \
  --serial SERIAL --private-yaml-device-path PATH --allow-app-data-reset [--out DIR]

Build and install one exact ARM64 debug app/test pair, then run the mandatory physical-device
direct-deadline native runtime process-death path, strict but non-blocking WorkManager and
START_STICKY OEM compatibility probes, VPN permission, notification Stop process-death, and
private-YAML data-plane gates without rebuilding or replacing those APK bytes. The required direct
autonomous-recovery path and the compatibility probes run first so later UI/data-plane soak cannot
invalidate their environment.

This suite is for a disposable test device and deletes ALL app.netpilot.android and
app.netpilot.android.test data, including saved profiles, settings, and history.
--allow-app-data-reset explicitly authorizes this invocation's data deletion, APK
reinstall, force-stops, and app permission changes; it is required before any work.
It is forwarded to the live YAML child gate only after this explicit opt-in.
Stop permission alone does not authorize this suite. The separate workflow that
preserves saved configuration/history must not use it.
It requires the current Xiaomi physical arm64-v8a API 29 baseline and a readable private YAML
fixture. The required physical baseline is the Xiaomi API 29 reference device; latest-Android
compatibility remains a build/API-branch contract plus an external release matrix.
PATH must name one safe .yaml/.yml file directly under /sdcard/Documents/clash.
EOF
}

while (($#)); do
    case "$1" in
        --allow-app-data-reset)
            ALLOW_APP_DATA_RESET=1
            shift
            ;;
        --serial)
            [[ $# -ge 2 && -n "$2" ]] || {
                echo "--serial requires a value." >&2
                exit 2
            }
            ADB_SERIAL="$2"
            shift 2
            ;;
        --out)
            [[ $# -ge 2 && -n "$2" ]] || {
                echo "--out requires a value." >&2
                exit 2
            }
            OUT_DIR="$2"
            shift 2
            ;;
        --private-yaml-device-path)
            [[ $# -ge 2 && -n "$2" ]] || {
                echo "--private-yaml-device-path requires a value." >&2
                exit 2
            }
            PRIVATE_YAML_DEVICE_PATH="$2"
            shift 2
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

if ((!ALLOW_APP_DATA_RESET)); then
    echo "This disposable-test-device gate deletes ALL saved app.netpilot.android and app.netpilot.android.test data (including profiles, settings, and history), reinstalls APKs, and changes app permissions. Re-run with --allow-app-data-reset only for this invocation if you authorize those changes." >&2
    exit 2
fi

# Load toolchain settings only after this invocation explicitly permits app data reset.
# shellcheck source=env.sh
# shellcheck disable=SC1091
source "$REPO_ROOT/scripts/env.sh"

if [[ -z "$ADB_SERIAL" ]]; then
    echo "--serial or ANDROID_SERIAL is required; implicit device selection is forbidden." >&2
    exit 2
fi
if [[ "$ADB_SERIAL" == *[[:space:]]* ]]; then
    echo "--serial must not contain whitespace." >&2
    exit 2
fi
if [[ ! "$EXIT_CLEANUP_ADB_TIMEOUT_SECONDS" =~ ^[1-9][0-9]*$ ]]; then
    echo "ANDROID_PHYSICAL_ARM64_EXIT_CLEANUP_ADB_TIMEOUT_SECONDS must be a positive integer." >&2
    exit 2
fi
if [[ -z "$PRIVATE_YAML_DEVICE_PATH" ]]; then
    echo "--private-yaml-device-path or ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH is required." >&2
    exit 2
fi
if [[ ! "$PRIVATE_YAML_DEVICE_PATH" =~ ^/sdcard/Documents/clash/[A-Za-z0-9][A-Za-z0-9._-]{0,199}\.(yaml|yml)$ ]]; then
    echo "Private YAML device path must be one safe .yaml/.yml file directly under /sdcard/Documents/clash." >&2
    exit 2
fi
if [[ -L "$OUT_DIR" ]]; then
    echo "Evidence directory must not be a symbolic link: $OUT_DIR" >&2
    exit 2
fi
if [[ -e "$OUT_DIR" ]]; then
    if [[ ! -d "$OUT_DIR" ]] ||
        find "$OUT_DIR" -mindepth 1 -print -quit 2>/dev/null | grep -q .; then
        echo "Evidence directory must be new or empty: $OUT_DIR" >&2
        exit 2
    fi
fi
if [[ ! -r "$PRIVATE_YAML" || ! -s "$PRIVATE_YAML" ]]; then
    echo "Private YAML is missing, unreadable, or empty; set NETPILOT_PRIVATE_YAML to an ignored .yaml/.yml file." >&2
    exit 2
fi
export NETPILOT_PRIVATE_YAML="$PRIVATE_YAML"

mkdir -p "$OUT_DIR/checkpoints"
chmod 700 "$OUT_DIR"
export ANDROID_SERIAL="$ADB_SERIAL"
FROZEN_BUILD_EVIDENCE="$OUT_DIR/frozen-build-evidence.txt"
FROZEN_CANONICAL_BUILD_EVIDENCE="$OUT_DIR/frozen-canonical-build-evidence.txt"
PRIVATE_YAML_SOURCE_EVIDENCE="$OUT_DIR/private-yaml-device-source.txt"

log() {
    printf '[%s] %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$OUT_DIR/suite.log"
}

adb_shell() {
    "$ADB_BIN" -s "$ADB_SERIAL" shell "$@"
}

run_logged() {
    local name="$1"
    shift
    log "START $name"
    {
        printf '$'
        printf ' %q' "$@"
        printf '\n\n'
        "$@"
    } >"$OUT_DIR/$name.log" 2>&1
    log "OK $name"
}

assert_device_ui_ready() {
    local phase="$1"
    [[ "$phase" =~ ^[a-z0-9-]+$ ]] || {
        echo "Internal device UI readiness phase is unsafe: $phase" >&2
        return 2
    }
    PYTHONDONTWRITEBYTECODE=1 python3 "$DEVICE_UI_READY" \
        --adb "$ADB_BIN" \
        --serial "$ADB_SERIAL" \
        --out "$OUT_DIR/device-ui-readiness-${phase}.txt" \
        >"$OUT_DIR/device-ui-readiness-${phase}.stdout.txt"
}

build_evidence_args=(
    --repo-root "$REPO_ROOT"
    --evidence "$BUILD_EVIDENCE"
    --aar-abi arm64-v8a
    --target-platform android-arm64
    --aar "$AAR_PATH"
    --app-apk "$APP_APK"
    --test-apk "$TEST_APK"
    --split-per-abi
)

private_yaml_source_value() {
    local key="$1"
    awk -F= -v key="$key" '$1 == key { print $2 }' "$PRIVATE_YAML_SOURCE_EVIDENCE"
}

verify_private_yaml_local_binding() {
    local output_path="$1"
    PYTHONDONTWRITEBYTECODE=1 python3 "$PRIVATE_YAML_SOURCE_TOOL" \
        --fixture "$PRIVATE_YAML" \
        --verify-local-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE" \
        >"$output_path"
}

verify_private_yaml_device_binding() {
    local output_path="$1"
    PYTHONDONTWRITEBYTECODE=1 python3 "$PRIVATE_YAML_SOURCE_TOOL" \
        --adb "$ADB_BIN" \
        --serial "$ADB_SERIAL" \
        --device-path "$PRIVATE_YAML_DEVICE_PATH" \
        --fixture "$PRIVATE_YAML" \
        --verify-device-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE" \
        >"$output_path"
}

verify_private_yaml_asset_binding() {
    local output_stem="$1"
    verify_private_yaml_device_binding "${output_stem}-device.txt"
    PYTHONDONTWRITEBYTECODE=1 python3 "$LIVE_YAML_ASSET_CONTRACT" \
        --fixture "$PRIVATE_YAML" \
        --private-yaml-source-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE" \
        --test-apk "$TEST_APK" \
        --app-apk "$APP_APK" \
        --out "${output_stem}-asset.txt" \
        >"${output_stem}-asset.stdout.txt"
}

require_xiaomi_autostart_permission() {
    local phase="$1"
    local quiet="${2:-0}"
    [[ "$phase" =~ ^[a-z0-9-]+$ ]] || return 2
    [[ "$quiet" == "0" || "$quiet" == "1" ]] || return 2
    adb_shell appops get "$PACKAGE_NAME" 10008 \
        >"$OUT_DIR/xiaomi-autostart-$phase.txt" 2>&1
    if ! grep -Eq \
        '^MIUIOP\(10008\):[[:space:]]*allow([;[:space:]]|$)' \
        "$OUT_DIR/xiaomi-autostart-$phase.txt"; then
        if [[ "$quiet" == "0" ]]; then
            echo "Xiaomi physical acceptance requires NetPilot enabled in MIUI 自启动管理." >&2
        fi
        return 1
    fi
    XIAOMI_AUTOSTART_BASELINE_CONFIRMED=1
}

restore_xiaomi_autostart_permission() {
    local phase="$1"
    [[ "$phase" =~ ^[a-z0-9-]+$ ]] || return 2
    if ((XIAOMI_AUTOSTART_BASELINE_CONFIRMED == 0)); then
        echo "Refusing to grant Xiaomi autostart without a confirmed pre-mutation baseline." >&2
        return 1
    fi
    local attempt=0
    for attempt in 1 2 3; do
        adb_shell appops set "$PACKAGE_NAME" 10008 allow \
            >"$OUT_DIR/xiaomi-autostart-$phase-attempt-$attempt-set.txt" 2>&1
        sleep 1
        if require_xiaomi_autostart_permission \
            "${phase}-attempt-$attempt-after" 1; then
            sleep 1
            if require_xiaomi_autostart_permission \
                "${phase}-attempt-$attempt-stable" 1; then
                return
            fi
        fi
    done
    echo "Xiaomi autostart did not converge after $phase." >&2
    return 1
}

verify_frozen_evidence() {
    cmp -s "$FROZEN_CANONICAL_BUILD_EVIDENCE" "$BUILD_EVIDENCE" || {
        echo "Canonical build evidence changed during the physical runtime suite." >&2
        return 1
    }
    [[ "$(sha256sum "$PRIVATE_YAML_SOURCE_EVIDENCE" | awk '{print $1}')" == \
        "$PRIVATE_YAML_SOURCE_EVIDENCE_SHA256" ]] || {
        echo "Private YAML device-source evidence changed during the physical runtime suite." >&2
        return 1
    }
    [[ "$(sha256sum "$FROZEN_BUILD_EVIDENCE" | awk '{print $1}')" == \
        "$FROZEN_BUILD_EVIDENCE_SHA256" ]] || {
        echo "Frozen combined evidence changed during the physical runtime suite." >&2
        return 1
    }
}

write_state() {
    local suite_status="$1"
    local temporary="$OUT_DIR/.run-state.$$"
    {
        printf 'schema=netpilot.android-physical-arm64-runtime-suite.v3\n'
        printf 'suite_status=%s\n' "$suite_status"
        printf 'current_stage=%s\n' "$CURRENT_STAGE"
        printf 'started_at=%s\n' "$STARTED_AT"
        printf 'updated_at=%s\n' "$(date -Is)"
        printf 'device_api=%s\n' "${DEVICE_API:-unknown}"
        printf 'device_manufacturer=%s\n' "${DEVICE_MANUFACTURER:-unknown}"
        printf 'device_abi=arm64-v8a\n'
        printf 'permission_status=%s\n' "${STAGE_STATUS[permission]}"
        printf 'live_yaml_status=%s\n' "${STAGE_STATUS[live_yaml]}"
        printf 'notification_stop_status=%s\n' "${STAGE_STATUS[notification_stop]}"
        printf 'native_process_death_direct_status=%s\n' \
            "${STAGE_STATUS[native_process_death_direct]}"
        printf 'native_process_death_workmanager_status=%s\n' \
            "${STAGE_STATUS[native_process_death_workmanager]}"
        printf 'native_process_death_sticky_status=%s\n' \
            "${STAGE_STATUS[native_process_death_sticky]}"
        printf 'fixture_sha256=%s\n' "${FIXTURE_SHA256:-unknown}"
        printf 'fixture_bytes=%s\n' "${FIXTURE_BYTES:-unknown}"
        printf 'private_yaml_device_path=%s\n' "$PRIVATE_YAML_DEVICE_PATH"
        printf 'private_yaml_device_sha256=%s\n' \
            "${PRIVATE_YAML_DEVICE_SHA256:-unknown}"
        printf 'private_yaml_device_bytes=%s\n' \
            "${PRIVATE_YAML_DEVICE_BYTES:-unknown}"
        printf 'private_yaml_source_chain_match=%s\n' \
            "$([[ -s "$PRIVATE_YAML_SOURCE_EVIDENCE" ]] && awk -F= \
                '$1 == "private_yaml_source_chain_match" { print $2 }' \
                "$PRIVATE_YAML_SOURCE_EVIDENCE" || printf 'unverified')"
        if [[ -s "$FROZEN_BUILD_EVIDENCE" ]]; then
            awk -F= '
                $1 == "source_sha256" { print "source_sha256=" $2 }
                $1 == "aar_sha256" { print "aar_sha256=" $2 }
                $1 == "app_apk_sha256" { print "app_apk_sha256=" $2 }
                $1 == "test_apk_sha256" { print "test_apk_sha256=" $2 }
            ' "$FROZEN_BUILD_EVIDENCE"
        fi
    } >"$temporary"
    mv -f "$temporary" "$OUT_DIR/run-state.txt"
}

write_exit_cleanup_evidence() {
    local device_transport="$1"
    local cleanup_status="$2"
    local temporary="$OUT_DIR/.final-cleanup-evidence.$$"
    {
        printf 'schema=netpilot.android-physical-arm64-runtime-suite-exit-cleanup.v1\n'
        printf 'device_transport=%s\n' "$device_transport"
        printf 'cleanup_status=%s\n' "$cleanup_status"
    } >"$temporary"
    mv -f "$temporary" "$OUT_DIR/final-cleanup-evidence.txt"
}

exit_cleanup_adb() {
    timeout --signal=TERM --kill-after=2s \
        "${EXIT_CLEANUP_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" "$@"
}

best_effort_cleanup() {
    if ((!DEVICE_MUTATION_STARTED)); then
        write_exit_cleanup_evidence not_checked skipped_no_device_mutation
        return
    fi

    set +e
    local device_transport
    device_transport="$(exit_cleanup_adb get-state 2>/dev/null)"
    local device_status=$?
    device_transport="${device_transport//$'\r'/}"
    if ((device_status != 0)) || [[ "$device_transport" != "device" ]]; then
        write_exit_cleanup_evidence unavailable skipped_device_unavailable
        set -e
        return
    fi

    local cleanup_status="completed"
    exit_cleanup_adb shell am force-stop "$TEST_PACKAGE_NAME" \
        >"$OUT_DIR/final-cleanup-force-stop-test.txt" 2>&1 || \
        cleanup_status="completed_with_errors"
    exit_cleanup_adb shell am force-stop "$PACKAGE_NAME" \
        >"$OUT_DIR/final-cleanup-force-stop-app.txt" 2>&1 || \
        cleanup_status="completed_with_errors"
    exit_cleanup_adb shell pm clear "$PACKAGE_NAME" \
        >"$OUT_DIR/final-cleanup-pm-clear-app.txt" 2>&1 || \
        cleanup_status="completed_with_errors"
    exit_cleanup_adb shell pm clear "$TEST_PACKAGE_NAME" \
        >"$OUT_DIR/final-cleanup-pm-clear-test.txt" 2>&1 || \
        cleanup_status="completed_with_errors"
    if ((XIAOMI_AUTOSTART_BASELINE_CONFIRMED)); then
        sleep 1
        local autostart_restored=0
        local autostart_attempt=0
        for autostart_attempt in 1 2 3; do
            exit_cleanup_adb shell appops set "$PACKAGE_NAME" 10008 allow \
                >"$OUT_DIR/final-cleanup-xiaomi-autostart-$autostart_attempt-set.txt" \
                2>&1 || continue
            sleep 1
            exit_cleanup_adb shell appops get "$PACKAGE_NAME" 10008 \
                >"$OUT_DIR/final-cleanup-xiaomi-autostart-$autostart_attempt-get.txt" \
                2>&1 || continue
            if grep -Eq '^MIUIOP\(10008\):[[:space:]]*allow([;[:space:]]|$)' \
                "$OUT_DIR/final-cleanup-xiaomi-autostart-$autostart_attempt-get.txt"; then
                sleep 1
                exit_cleanup_adb shell appops get "$PACKAGE_NAME" 10008 \
                    >"$OUT_DIR/final-cleanup-xiaomi-autostart-$autostart_attempt-stable.txt" \
                    2>&1 || continue
                if grep -Eq '^MIUIOP\(10008\):[[:space:]]*allow([;[:space:]]|$)' \
                    "$OUT_DIR/final-cleanup-xiaomi-autostart-$autostart_attempt-stable.txt"; then
                    autostart_restored=1
                    break
                fi
            fi
        done
        ((autostart_restored == 1)) || cleanup_status="completed_with_errors"
    fi
    exit_cleanup_adb shell appops set "$PACKAGE_NAME" ACTIVATE_VPN default \
        >"$OUT_DIR/final-cleanup-appop-set.txt" 2>&1 || \
        cleanup_status="completed_with_errors"
    exit_cleanup_adb uninstall "$TEST_PACKAGE_NAME" \
        >"$OUT_DIR/final-cleanup-uninstall-test.txt" 2>&1 || \
        cleanup_status="completed_with_errors"
    write_exit_cleanup_evidence available "$cleanup_status"
    set -e
}

on_exit() {
    local status=$?
    trap - EXIT
    if ((SUITE_COMPLETED)); then
        exit "$status"
    fi
    STAGE_STATUS["$CURRENT_STAGE"]="${STAGE_STATUS[$CURRENT_STAGE]:-failed}"
    if [[ "${STAGE_STATUS[$CURRENT_STAGE]}" == "running" ]]; then
        STAGE_STATUS["$CURRENT_STAGE"]="failed"
    fi
    write_state "failed" || true
    best_effort_cleanup || true
    exit "$status"
}
trap on_exit EXIT

checkpoint() {
    local checkpoint_name="$1"
    local checkpoint_dir="$OUT_DIR/checkpoints/$checkpoint_name"
    mkdir -p "$checkpoint_dir"

    "$DEVICE_CONTRACT" \
        --serial "$ADB_SERIAL" \
        --expected-api "$DEVICE_API" \
        --expected-abi arm64-v8a \
        --same-as "$OUT_DIR/device-before.txt" \
        --out "$checkpoint_dir/device.txt" \
        >"$checkpoint_dir/device.stdout.txt"
    verify_frozen_evidence
    verify_private_yaml_asset_binding "$checkpoint_dir/private-yaml"
    PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
        verify \
        "${build_evidence_args[@]}" \
        >"$checkpoint_dir/build-evidence.txt"
    "$INSTALLED_APK_CONTRACT" \
        --serial "$ADB_SERIAL" \
        --package "$PACKAGE_NAME" \
        --apk "$APP_APK" \
        --out "$checkpoint_dir/installed-app.txt" \
        >"$checkpoint_dir/installed-app.stdout.txt"
    "$INSTALLED_APK_CONTRACT" \
        --serial "$ADB_SERIAL" \
        --package "$TEST_PACKAGE_NAME" \
        --apk "$TEST_APK" \
        --out "$checkpoint_dir/installed-test.txt" \
        >"$checkpoint_dir/installed-test.stdout.txt"
}

require_stage_passed() {
    local stage="$1"
    local summary="$2"
    local marker="$3"
    if [[ ! -s "$summary" ]] || ! grep -qxF "$marker" "$summary"; then
        echo "$stage did not publish the exact required pass marker: $marker" >&2
        return 1
    fi
}

require_native_process_death_stage_passed() {
    local stage="$1"
    local summary="$2"
    local expected_wake_evidence_mode="$3"

    require_stage_passed \
        "$stage" \
        "$summary" \
        "android_native_runtime_process_death_gate=passed"
    if ! grep -qxF \
        "android_native_runtime_wake_evidence_mode=$expected_wake_evidence_mode" \
        "$summary"; then
        echo "$stage did not publish the exact required wake evidence mode: " \
            "$expected_wake_evidence_mode" >&2
        return 1
    fi
    if ! grep -qxF \
        "android_native_runtime_oem_autostart_requirement=xiaomi_allowed" \
        "$summary"; then
        echo "$stage did not prove the Xiaomi autonomous-recovery permission." >&2
        return 1
    fi
}

require_workmanager_redispatch_compatibility_unavailable() {
    local evidence_dir="$1"
    local classification="$evidence_dir/workmanager-redispatch-compatibility.txt"
    if [[ ! -s "$classification" ]]; then
        echo "WorkManager compatibility stage omitted its strict classification evidence." >&2
        return 1
    fi
    local -a lines=()
    mapfile -t lines <"$classification"
    if ((${#lines[@]} != 3)) ||
        [[ "${lines[0]}" != \
            "schema=netpilot.android-workmanager-redispatch-compatibility.v1" ]] ||
        [[ "${lines[1]}" != \
            "android_workmanager_redispatch_compatibility=oem_redispatch_unavailable" ]] ||
        [[ "${lines[2]}" != \
            "android_workmanager_redispatch_product_gate=not_failed" ]]; then
        echo "WorkManager compatibility classification is not the exact three-line contract." >&2
        return 1
    fi
}

require_workmanager_compatibility_classified() {
    local stage="$1"
    local summary="$2"
    local evidence_dir="$3"
    case "${STAGE_STATUS[$stage]}" in
        passed)
            require_native_process_death_stage_passed \
                "$stage" \
                "$summary" \
                workmanager_persistent
            ;;
        oem_redispatch_unavailable)
            require_workmanager_redispatch_compatibility_unavailable "$evidence_dir"
            ;;
        *)
            echo "WorkManager compatibility stage has no accepted exact classification: " \
                "${STAGE_STATUS[$stage]}" >&2
            return 1
            ;;
    esac
}

require_sticky_compatibility_unavailable() {
    local evidence_dir="$1"
    local classification="$evidence_dir/sticky-redelivery-compatibility.txt"
    if [[ ! -s "$classification" ]]; then
        echo "Sticky compatibility stage omitted its strict classification evidence." >&2
        return 1
    fi
    local -a lines=()
    mapfile -t lines <"$classification"
    if ((${#lines[@]} != 3)) ||
        [[ "${lines[0]}" != \
            "schema=netpilot.android-sticky-redelivery-compatibility.v1" ]] ||
        [[ "${lines[1]}" != \
            "android_sticky_redelivery_compatibility=oem_redelivery_unavailable" ]] ||
        [[ "${lines[2]}" != \
            "android_sticky_redelivery_product_gate=not_failed" ]]; then
        echo "Sticky compatibility classification is not the exact three-line contract." >&2
        return 1
    fi
}

require_sticky_compatibility_classified() {
    local stage="$1"
    local summary="$2"
    local evidence_dir="$3"
    case "${STAGE_STATUS[$stage]}" in
        passed)
            require_native_process_death_stage_passed \
                "$stage" \
                "$summary" \
                sticky_authority_recovery
            ;;
        oem_redelivery_unavailable)
            require_sticky_compatibility_unavailable "$evidence_dir"
            ;;
        *)
            echo "Sticky compatibility stage has no accepted exact classification: " \
                "${STAGE_STATUS[$stage]}" >&2
            return 1
            ;;
    esac
}

run_stage() {
    local stage="$1"
    local summary="$2"
    local marker="$3"
    local expected_wake_evidence_mode="$4"
    shift 4

    CURRENT_STAGE="$stage"
    STAGE_STATUS["$stage"]="running"
    write_state "running"
    assert_device_ui_ready "before-${stage//_/-}"
    checkpoint "before-$stage"
    run_logged "stage-$stage" "$@"
    if [[ -n "$expected_wake_evidence_mode" ]]; then
        require_native_process_death_stage_passed \
            "$stage" \
            "$summary" \
            "$expected_wake_evidence_mode"
    else
        require_stage_passed "$stage" "$summary" "$marker"
    fi
    checkpoint "after-$stage"
    STAGE_STATUS["$stage"]="passed"
    write_state "running"
}

run_workmanager_compatibility_stage() {
    local stage="$1"
    local summary="$2"
    local marker="$3"
    local expected_wake_evidence_mode="$4"
    local evidence_dir
    evidence_dir="$(dirname "$summary")"
    shift 4

    CURRENT_STAGE="$stage"
    STAGE_STATUS["$stage"]="running"
    write_state "running"
    assert_device_ui_ready "before-${stage//_/-}"
    checkpoint "before-$stage"

    local command_status=0
    log "START stage-$stage"
    {
        printf '$'
        printf ' %q' "$@"
        printf '\n\n'
        if "$@"; then
            command_status=0
        else
            command_status=$?
        fi
    } >"$OUT_DIR/stage-$stage.log" 2>&1
    printf 'workmanager_gate_exit_status=%s\n' "$command_status" \
        >"$OUT_DIR/stage-$stage.exit-status.txt"

    if ((command_status == 0)); then
        require_native_process_death_stage_passed \
            "$stage" \
            "$summary" \
            "$expected_wake_evidence_mode"
        STAGE_STATUS["$stage"]="passed"
        log "OK stage-$stage"
    elif ((command_status == WORKMANAGER_COMPATIBILITY_EXIT_STATUS)); then
        require_workmanager_redispatch_compatibility_unavailable "$evidence_dir"
        STAGE_STATUS["$stage"]="oem_redispatch_unavailable"
        log "COMPAT stage-$stage: OEM did not redispatch the persisted WorkManager request"
    else
        echo "$stage failed with blocking exit status $command_status." >&2
        return "$command_status"
    fi

    checkpoint "after-$stage"
    write_state "running"
}

run_sticky_compatibility_stage() {
    local stage="$1"
    local summary="$2"
    local marker="$3"
    local expected_wake_evidence_mode="$4"
    local evidence_dir
    evidence_dir="$(dirname "$summary")"
    shift 4

    CURRENT_STAGE="$stage"
    STAGE_STATUS["$stage"]="running"
    write_state "running"
    assert_device_ui_ready "before-${stage//_/-}"
    checkpoint "before-$stage"

    local command_status=0
    log "START stage-$stage"
    {
        printf '$'
        printf ' %q' "$@"
        printf '\n\n'
        if "$@"; then
            command_status=0
        else
            command_status=$?
        fi
    } >"$OUT_DIR/stage-$stage.log" 2>&1
    printf 'sticky_gate_exit_status=%s\n' "$command_status" \
        >"$OUT_DIR/stage-$stage.exit-status.txt"

    if ((command_status == 0)); then
        require_native_process_death_stage_passed \
            "$stage" \
            "$summary" \
            "$expected_wake_evidence_mode"
        STAGE_STATUS["$stage"]="passed"
        log "OK stage-$stage"
    elif ((command_status == STICKY_COMPATIBILITY_EXIT_STATUS)); then
        require_sticky_compatibility_unavailable "$evidence_dir"
        STAGE_STATUS["$stage"]="oem_redelivery_unavailable"
        log "COMPAT stage-$stage: OEM did not redeliver START_STICKY"
    else
        echo "$stage failed with blocking exit status $command_status." >&2
        return "$command_status"
    fi

    checkpoint "after-$stage"
    write_state "running"
}

DEVICE_API="$(adb_shell getprop ro.build.version.sdk | tr -d '\r')"
if [[ ! "$DEVICE_API" =~ ^[1-9][0-9]*$ ]] ||
    ((DEVICE_API != REQUIRED_PHYSICAL_DEVICE_API)); then
    echo "The Xiaomi physical ARM64 runtime suite requires Android API " \
        "$REQUIRED_PHYSICAL_DEVICE_API; selected device reports '$DEVICE_API'." >&2
    exit 2
fi
DEVICE_MANUFACTURER="$(adb_shell getprop ro.product.manufacturer | tr -d '\r')"
if [[ "$(tr '[:upper:]' '[:lower:]' <<<"$DEVICE_MANUFACTURER" | xargs)" != "xiaomi" ]]; then
    echo "The required physical baseline is Xiaomi; selected device reports " \
        "'${DEVICE_MANUFACTURER:-unknown}'." >&2
    exit 2
fi
current_android_user="$(adb_shell am get-current-user | tr -d '\r')"
printf 'current_android_user=%s\n' "$current_android_user" \
    >"$OUT_DIR/current-android-user.txt"
if [[ "$current_android_user" != "0" ]]; then
    echo "The unified physical runtime suite currently requires Android user 0; " \
        "current user is '$current_android_user'." >&2
    exit 2
fi

log "Binding the suite to one physical arm64 device and boot session."
"$DEVICE_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --expected-api "$DEVICE_API" \
    --expected-abi arm64-v8a \
    --out "$OUT_DIR/device-before.txt" \
    >"$OUT_DIR/device-before.stdout.txt"
grep -qxF "android_device_kind=physical" "$OUT_DIR/device-before.txt" || {
    echo "The unified ARM64 suite rejects emulator devices." >&2
    exit 2
}
assert_device_ui_ready before-build

log "Binding the safe device YAML source to the local private fixture before build or mutation."
PYTHONDONTWRITEBYTECODE=1 python3 "$PRIVATE_YAML_SOURCE_TOOL" \
    --adb "$ADB_BIN" \
    --serial "$ADB_SERIAL" \
    --device-path "$PRIVATE_YAML_DEVICE_PATH" \
    --fixture "$PRIVATE_YAML" \
    --out "$PRIVATE_YAML_SOURCE_EVIDENCE" \
    >"$OUT_DIR/private-yaml-device-source.stdout.txt"
PRIVATE_YAML_DEVICE_SHA256="$(private_yaml_source_value private_yaml_device_sha256)"
PRIVATE_YAML_DEVICE_BYTES="$(private_yaml_source_value private_yaml_device_bytes)"
FIXTURE_SHA256="$(private_yaml_source_value private_yaml_fixture_sha256)"
FIXTURE_BYTES="$(private_yaml_source_value private_yaml_fixture_bytes)"
grep -qxF "private_yaml_source_chain_match=true" "$PRIVATE_YAML_SOURCE_EVIDENCE"
PRIVATE_YAML_SOURCE_EVIDENCE_SHA256="$(
    sha256sum "$PRIVATE_YAML_SOURCE_EVIDENCE" | awk '{print $1}'
)"
verify_private_yaml_local_binding "$OUT_DIR/private-yaml-local-before-build.txt"
require_xiaomi_autostart_permission "before-install"
write_state "preparing"

log "Building one ARM64 AAR and installing one exact app/test APK pair."
run_logged build-arm64-aar make -C "$REPO_ROOT" android-aar-arm64
verify_private_yaml_device_binding \
    "$OUT_DIR/private-yaml-device-after-aar-before-install.txt"
assert_device_ui_ready before-install
DEVICE_MUTATION_STARTED=1
run_logged install-arm64-app-test "$INSTALL_DEBUG_TEST" \
    --serial "$ADB_SERIAL" \
    --aar-abi arm64-v8a \
    --target-platform android-arm64 \
    --split-per-abi \
    --confirm-device-install-ui

restore_xiaomi_autostart_permission "after-install"
require_xiaomi_autostart_permission "after-install"

for artifact in "$AAR_PATH" "$APP_APK" "$TEST_APK" "$BUILD_EVIDENCE"; do
    if [[ ! -s "$artifact" ]]; then
        echo "Required unified-suite artifact is missing or empty: $artifact" >&2
        exit 1
    fi
done
PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
    verify \
    "${build_evidence_args[@]}" \
    >"$OUT_DIR/build-evidence-initial.txt"
cp "$BUILD_EVIDENCE" "$FROZEN_CANONICAL_BUILD_EVIDENCE"
{
    cat "$FROZEN_CANONICAL_BUILD_EVIDENCE"
    printf '\n'
    cat "$PRIVATE_YAML_SOURCE_EVIDENCE"
} >"$FROZEN_BUILD_EVIDENCE"
FROZEN_BUILD_EVIDENCE_SHA256="$(
    sha256sum "$FROZEN_BUILD_EVIDENCE" | awk '{print $1}'
)"
verify_frozen_evidence
verify_private_yaml_asset_binding "$OUT_DIR/live-yaml"
checkpoint "00-installed"

run_stage \
    native_process_death_direct \
    "$OUT_DIR/01-native-process-death-direct/summary.txt" \
    "android_native_runtime_process_death_gate=passed" \
    "direct_deadline_isolated" \
    "$NATIVE_GATE" \
    --serial "$ADB_SERIAL" \
    --out "$OUT_DIR/01-native-process-death-direct" \
    --skip-build \
    --recovery-timeout "$NATIVE_RECOVERY_TIMEOUT_SECONDS" \
    --force-deadline-watchdog

run_workmanager_compatibility_stage \
    native_process_death_workmanager \
    "$OUT_DIR/02-native-process-death-workmanager/summary.txt" \
    "android_native_runtime_process_death_gate=passed" \
    "workmanager_persistent" \
    "$NATIVE_GATE" \
    --serial "$ADB_SERIAL" \
    --out "$OUT_DIR/02-native-process-death-workmanager" \
    --skip-build \
    --recovery-timeout "$NATIVE_RECOVERY_TIMEOUT_SECONDS" \
    --workmanager-fallback

run_sticky_compatibility_stage \
    native_process_death_sticky \
    "$OUT_DIR/03-native-process-death-sticky/summary.txt" \
    "android_native_runtime_process_death_gate=passed" \
    "sticky_authority_recovery" \
    "$NATIVE_GATE" \
    --serial "$ADB_SERIAL" \
    --out "$OUT_DIR/03-native-process-death-sticky" \
    --skip-build \
    --recovery-timeout "$NATIVE_RECOVERY_TIMEOUT_SECONDS" \
    --sticky-authority-recovery

run_stage \
    permission \
    "$OUT_DIR/04-permission/summary.txt" \
    "android_vpn_permission_e2e=passed" \
    "" \
    "$PERMISSION_GATE" \
    --serial "$ADB_SERIAL" \
    --out "$OUT_DIR/04-permission" \
    --expected-abi arm64-v8a \
    --require-physical \
    --skip-build \
    --already-installed

run_stage \
    notification_stop \
    "$OUT_DIR/05-notification-stop/verify-process-death-contract.log" \
    "android_notification_stop_process_death=passed" \
    "" \
    "$NOTIFICATION_GATE" \
    --serial "$ADB_SERIAL" \
    --out "$OUT_DIR/05-notification-stop" \
    --skip-build \
    --already-reinstalled

run_stage \
    live_yaml \
    "$OUT_DIR/06-live-yaml/summary.txt" \
    "android_live_yaml_smoke_arm64=passed" \
    "" \
    "$LIVE_YAML_GATE" \
    --allow-app-data-reset \
    --serial "$ADB_SERIAL" \
    --out "$OUT_DIR/06-live-yaml" \
    --skip-build \
    --already-reinstalled \
    --keep-test-package

CURRENT_STAGE="final_cleanup"
write_state "cleaning"
log "Strictly cleaning NetPilot test state while retaining the tested main APK."
adb_shell am force-stop "$TEST_PACKAGE_NAME" >"$OUT_DIR/final-force-stop-test.txt"
adb_shell am force-stop "$PACKAGE_NAME" >"$OUT_DIR/final-force-stop-app.txt"
adb_shell pm clear "$PACKAGE_NAME" | tr -d '\r' >"$OUT_DIR/final-pm-clear-app.txt"
adb_shell pm clear "$TEST_PACKAGE_NAME" | tr -d '\r' >"$OUT_DIR/final-pm-clear-test.txt"
grep -qxF "Success" "$OUT_DIR/final-pm-clear-app.txt"
grep -qxF "Success" "$OUT_DIR/final-pm-clear-test.txt"
restore_xiaomi_autostart_permission "final-cleanup"
adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN default \
    >"$OUT_DIR/final-appop-set.txt"
adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN \
    >"$OUT_DIR/final-appop.txt"
"$ADB_BIN" -s "$ADB_SERIAL" uninstall "$TEST_PACKAGE_NAME" \
    | tr -d '\r' >"$OUT_DIR/final-uninstall-test.txt"
grep -qxF "Success" "$OUT_DIR/final-uninstall-test.txt"
adb_shell pm path "$TEST_PACKAGE_NAME" >"$OUT_DIR/final-test-package-path.txt" 2>&1 || true
if grep -q '^package:' "$OUT_DIR/final-test-package-path.txt"; then
    echo "The private-fixture AndroidTest package remained installed after strict cleanup." >&2
    exit 1
fi

"$DEVICE_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --expected-api "$DEVICE_API" \
    --expected-abi arm64-v8a \
    --same-as "$OUT_DIR/device-before.txt" \
    --out "$OUT_DIR/device-after.txt" \
    >"$OUT_DIR/device-after.stdout.txt"
verify_frozen_evidence
PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
    verify \
    "${build_evidence_args[@]}" \
    >"$OUT_DIR/build-evidence-final.txt"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --package "$PACKAGE_NAME" \
    --apk "$APP_APK" \
    --out "$OUT_DIR/installed-app-final.txt" \
    >"$OUT_DIR/installed-app-final.stdout.txt"

verify_frozen_evidence
verify_private_yaml_asset_binding "$OUT_DIR/private-yaml-before-summary"
require_native_process_death_stage_passed \
    native_process_death_direct \
    "$OUT_DIR/01-native-process-death-direct/summary.txt" \
    direct_deadline_isolated
require_workmanager_compatibility_classified \
    native_process_death_workmanager \
    "$OUT_DIR/02-native-process-death-workmanager/summary.txt" \
    "$OUT_DIR/02-native-process-death-workmanager"
require_sticky_compatibility_classified \
    native_process_death_sticky \
    "$OUT_DIR/03-native-process-death-sticky/summary.txt" \
    "$OUT_DIR/03-native-process-death-sticky"
CURRENT_STAGE="complete"
write_state "passed"
{
    printf 'android_physical_arm64_runtime_suite=passed\n'
    printf 'android_physical_arm64_runtime_suite_device_api=%s\n' "$DEVICE_API"
    printf 'android_physical_arm64_runtime_suite_device_abi=arm64-v8a\n'
    printf 'android_physical_arm64_runtime_suite_device_manufacturer=%s\n' \
        "$DEVICE_MANUFACTURER"
    printf 'android_physical_arm64_runtime_suite_required_physical_baseline=xiaomi_api29\n'
    printf 'android_physical_arm64_runtime_suite_xiaomi_autostart=passed\n'
    printf 'android_physical_arm64_runtime_suite_latest_android_compatibility=build_api_branches_external_release_matrix\n'
    printf 'android_physical_arm64_runtime_suite_permission=passed\n'
    printf 'android_physical_arm64_runtime_suite_live_yaml=passed\n'
    printf 'android_physical_arm64_runtime_suite_notification_stop=passed\n'
    printf 'android_physical_arm64_runtime_suite_native_process_death_direct=passed\n'
    printf '%s\n' \
        'android_physical_arm64_runtime_suite_native_process_death_direct_wake_evidence_mode=direct_deadline_isolated'
    printf 'android_physical_arm64_runtime_suite_native_process_death_direct_required=true\n'
    printf 'android_physical_arm64_runtime_suite_native_process_death_workmanager=%s\n' \
        "${STAGE_STATUS[native_process_death_workmanager]}"
    printf '%s\n' \
        'android_physical_arm64_runtime_suite_native_process_death_workmanager_wake_evidence_mode=workmanager_persistent'
    printf 'android_physical_arm64_runtime_suite_native_process_death_workmanager_required=false\n'
    printf '%s\n' \
        'android_physical_arm64_runtime_suite_native_process_death_workmanager_product_dependency=false'
    printf 'android_physical_arm64_runtime_suite_native_process_death_sticky=%s\n' \
        "${STAGE_STATUS[native_process_death_sticky]}"
    printf '%s\n' \
        'android_physical_arm64_runtime_suite_native_process_death_sticky_wake_evidence_mode=sticky_authority_recovery'
    printf 'android_physical_arm64_runtime_suite_native_process_death_sticky_required=false\n'
    printf 'android_physical_arm64_runtime_suite_native_process_death_sticky_product_dependency=false\n'
    printf 'android_physical_arm64_runtime_suite_source_sha256=%s\n' \
        "$(awk -F= '$1 == "source_sha256" { print $2 }' "$FROZEN_BUILD_EVIDENCE")"
    printf 'android_physical_arm64_runtime_suite_aar_sha256=%s\n' \
        "$(awk -F= '$1 == "aar_sha256" { print $2 }' "$FROZEN_BUILD_EVIDENCE")"
    printf 'android_physical_arm64_runtime_suite_app_apk_sha256=%s\n' \
        "$(awk -F= '$1 == "app_apk_sha256" { print $2 }' "$FROZEN_BUILD_EVIDENCE")"
    printf 'android_physical_arm64_runtime_suite_test_apk_sha256=%s\n' \
        "$(awk -F= '$1 == "test_apk_sha256" { print $2 }' "$FROZEN_BUILD_EVIDENCE")"
    printf 'android_physical_arm64_runtime_suite_fixture_sha256=%s\n' "$FIXTURE_SHA256"
    printf 'android_physical_arm64_runtime_suite_fixture_bytes=%s\n' "$FIXTURE_BYTES"
    printf 'android_physical_arm64_runtime_suite_private_yaml_device_path=%s\n' \
        "$PRIVATE_YAML_DEVICE_PATH"
    printf 'android_physical_arm64_runtime_suite_private_yaml_device_sha256=%s\n' \
        "$PRIVATE_YAML_DEVICE_SHA256"
    printf 'android_physical_arm64_runtime_suite_private_yaml_device_bytes=%s\n' \
        "$PRIVATE_YAML_DEVICE_BYTES"
    printf 'android_physical_arm64_runtime_suite_private_yaml_source_chain_match=true\n'
    printf 'android_physical_arm64_runtime_suite_test_package_removed=true\n'
    printf 'android_physical_arm64_runtime_suite_main_apk_retained=true\n'
    printf 'android_physical_arm64_browser_uid_ui_acceptance=not_run_required_separately\n'
} | tee "$OUT_DIR/summary.txt"

SUITE_COMPLETED=1
trap - EXIT
log "Unified physical ARM64 runtime suite passed; evidence=$OUT_DIR"
