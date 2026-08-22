#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat <<'EOF'
Usage: scripts/android-vpn-permission-e2e-gate.sh [options]

Reset Android VPN consent and drive the production Flutter Start -> system consent -> Stop -> Start
-> Stop lifecycle through stable accessibility identifiers. Require native successor cursors plus
fresh Flutter busy=false heartbeats after every terminal state.

Options:
  --destructive-test-device SERIAL
                   Required reset opt-in for the same explicit --serial dedicated test device.
                   Skip-build/already-installed do not authorize data clearing.
  --serial SERIAL  Required explicit dedicated-device serial matching --destructive-test-device.
  --out DIR             Evidence directory.
  --expected-abi ABI    x86_64 (default) or arm64-v8a.
  --require-physical    Reject an emulator; valid only with arm64-v8a.
  --skip-build          Reuse only when source, AAR, app APK, and test APK match build evidence.
  --already-installed   With --skip-build, verify and reuse the exact installed app/test APKs.
  -h, --help            Show this help.
EOF
}

# Reset-only gate: authorization is per invocation and exact dedicated device.
# Neither environment serials nor skip-build/already-installed authorize reset.
_np_reset_args=("$@")
_np_reset_scope=""; _np_reset_serial=""; _np_reset_scope_count=0; _np_reset_serial_count=0
for ((_np_reset_i=0; _np_reset_i<${#_np_reset_args[@]}; _np_reset_i++)); do
    case "${_np_reset_args[_np_reset_i]}" in
        -h|--help) usage; exit 0;;
        --serial|--destructive-test-device)
            [[ $((_np_reset_i + 1)) -lt ${#_np_reset_args[@]} ]] || { echo 'Missing explicit destructive device scope value.' >&2; exit 2; }
            if [[ "${_np_reset_args[_np_reset_i]}" == '--serial' ]]; then
                _np_reset_serial="${_np_reset_args[_np_reset_i + 1]}"
                _np_reset_serial_count=$((_np_reset_serial_count + 1))
            else
                _np_reset_scope="${_np_reset_args[_np_reset_i + 1]}"
                _np_reset_scope_count=$((_np_reset_scope_count + 1))
            fi
            _np_reset_i=$((_np_reset_i + 1))
            ;;
        --out|--expected-abi|--arm-timeout|--recovery-timeout)
            [[ $((_np_reset_i + 1)) -lt ${#_np_reset_args[@]} ]] || { echo 'Missing gate option value.' >&2; exit 2; }
            _np_reset_i=$((_np_reset_i + 1))
            ;;
    esac
done
if [[ "$_np_reset_scope_count" -ne 1 || "$_np_reset_serial_count" -ne 1 ||
      ! "$_np_reset_scope" =~ ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$ ||
      "$_np_reset_scope" != "$_np_reset_serial" ]]; then
    echo 'Reset-only gate refused: pass --serial SERIAL --destructive-test-device SERIAL for one dedicated disposable test device.' >&2
    exit 2
fi
unset _np_reset_args _np_reset_scope _np_reset_serial _np_reset_scope_count _np_reset_serial_count _np_reset_i

umask 077

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
RUNTIME_LOG_REDACTOR="$REPO_ROOT/scripts/redact_android_runtime_log.py"

# shellcheck source=env.sh
source "$REPO_ROOT/scripts/env.sh"

PACKAGE_NAME="${PACKAGE_NAME:-app.netpilot.android}"
TEST_PACKAGE_NAME="${TEST_PACKAGE_NAME:-app.netpilot.android.test}"
RUNNER="${RUNNER:-androidx.test.runner.AndroidJUnitRunner}"
TEST_CLASS="app.netpilot.android.VpnPermissionFlutterEndToEndInstrumentedTest"
TEST_NAME="ungrantedConsentFlutterStartStopRestartAndFinalStopRemainUsable"
TEST_ARGUMENT="netpilotVpnPermissionE2e"
STAGE_STATUS_KEY="netpilot_vpn_permission_e2e_stage"
REQUIRED_STAGES=(
    "flutter_start_button_clicked"
    "system_dialog_positive_button_clicked"
    "op214_applied_artifacts_identical"
    "flutter_heartbeat_running_busy_false"
    "flutter_stop_button_clicked"
    "flutter_stopped_successor_busy_false"
    "flutter_restart_button_clicked"
    "flutter_restart_running_busy_false"
    "flutter_final_stop_button_clicked"
    "flutter_final_stopped_successor_busy_false"
)
INSTALL_DEBUG_TEST="$REPO_ROOT/scripts/android-install-debug-test.sh"
DEVICE_CONTRACT="$REPO_ROOT/scripts/assert_android_device_contract.sh"
INSTALLED_APK_CONTRACT="$REPO_ROOT/scripts/assert_android_installed_apk_contract.sh"
INSTRUMENTATION_CONTRACT="$REPO_ROOT/scripts/assert_android_instrumentation_one_test.py"
BUILD_EVIDENCE_TOOL="$REPO_ROOT/scripts/android_debug_build_evidence.py"
DEBUG_X64_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-debug.apk"
DEBUG_ARM64_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk"
DEBUG_TEST_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/androidTest/debug/app-debug-androidTest.apk"
BUILD_EVIDENCE_DIR="$REPO_ROOT/ui/flutter/build/app/outputs/apk"
ADB_BIN="${ADB_BIN:-adb}"
ADB_SERIAL="${ADB_SERIAL:-${ANDROID_SERIAL:-}}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-vpn-permission-e2e/$(date +%Y%m%d-%H%M%S)}"
RUN_BUILD=1
ALREADY_INSTALLED=0
EXPECTED_ABI="${EXPECTED_ABI:-x86_64}"
REQUIRE_PHYSICAL=0
INSTRUMENTATION_TIMEOUT_SECONDS="${INSTRUMENTATION_TIMEOUT_SECONDS:-900}"
DIAGNOSTIC_ADB_TIMEOUT_SECONDS="${DIAGNOSTIC_ADB_TIMEOUT_SECONDS:-20}"
device_api=""
VPN_APPOP_RESTORE_MODE="default"
VPN_APPOP_SNAPSHOT_TAKEN=0
PACKAGE_ORIGINALLY_INSTALLED=0
GATE_DEVICE_MUTATION_STARTED=0


while (($#)); do
    case "$1" in
        --destructive-test-device)
            shift 2
            ;;
        --serial)
            [[ $# -ge 2 && -n "$2" ]] || { echo "--serial requires a value" >&2; exit 2; }
            ADB_SERIAL="$2"
            shift 2
            ;;
        --out)
            [[ $# -ge 2 && -n "$2" ]] || { echo "--out requires a value" >&2; exit 2; }
            OUT_DIR="$2"
            shift 2
            ;;
        --expected-abi)
            [[ $# -ge 2 && -n "$2" ]] || { echo "--expected-abi requires a value" >&2; exit 2; }
            EXPECTED_ABI="$2"
            shift 2
            ;;
        --require-physical)
            REQUIRE_PHYSICAL=1
            shift
            ;;
        --skip-build)
            RUN_BUILD=0
            shift
            ;;
        --already-installed)
            ALREADY_INSTALLED=1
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

case "$EXPECTED_ABI" in
    x86_64)
        AAR_TARGET="android-aar-x64"
        TARGET_PLATFORM="android-x64"
        AAR_PATH="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-standard-x86_64.aar"
        APP_APK="$DEBUG_X64_APK"
        INSTALL_ABI_ARGS=(--aar-abi x86_64 --target-platform android-x64)
        ;;
    arm64-v8a)
        AAR_TARGET="android-aar-arm64"
        TARGET_PLATFORM="android-arm64"
        AAR_PATH="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-standard-arm64-v8a.aar"
        APP_APK="$DEBUG_ARM64_APK"
        INSTALL_ABI_ARGS=(--aar-abi arm64-v8a --target-platform android-arm64 --split-per-abi)
        ;;
    *)
        echo "--expected-abi must be x86_64 or arm64-v8a." >&2
        exit 2
        ;;
esac
if ((REQUIRE_PHYSICAL)) && [[ "$EXPECTED_ABI" != "arm64-v8a" ]]; then
    echo "--require-physical is supported only with --expected-abi arm64-v8a." >&2
    exit 2
fi
if ((ALREADY_INSTALLED && RUN_BUILD)); then
    echo "--already-installed requires --skip-build." >&2
    exit 2
fi
if [[ ! "$INSTRUMENTATION_TIMEOUT_SECONDS" =~ ^[1-9][0-9]*$ ]]; then
    echo "INSTRUMENTATION_TIMEOUT_SECONDS must be a positive integer." >&2
    exit 2
fi
if [[ ! "$DIAGNOSTIC_ADB_TIMEOUT_SECONDS" =~ ^[1-9][0-9]*$ ]]; then
    echo "DIAGNOSTIC_ADB_TIMEOUT_SECONDS must be a positive integer." >&2
    exit 2
fi
BUILD_EVIDENCE="$BUILD_EVIDENCE_DIR/netpilot-standard-$EXPECTED_ABI-debug-build.evidence"
BUILD_EVIDENCE_ARGS=(
    --repo-root "$REPO_ROOT"
    --evidence "$BUILD_EVIDENCE"
    --aar-abi "$EXPECTED_ABI"
    --target-platform "$TARGET_PLATFORM"
    --aar "$AAR_PATH"
    --app-apk "$APP_APK"
    --test-apk "$DEBUG_TEST_APK"
)
if [[ "$EXPECTED_ABI" == "arm64-v8a" ]]; then
    BUILD_EVIDENCE_ARGS+=(--split-per-abi)
fi

if [[ -z "$ADB_SERIAL" ]]; then
    mapfile -t online_devices < <("$ADB_BIN" devices | awk 'NR > 1 && $2 == "device" { print $1 }')
    if ((${#online_devices[@]} != 1)); then
        echo "Select exactly one online Android device with --serial or ANDROID_SERIAL." >&2
        exit 2
    fi
    ADB_SERIAL="${online_devices[0]}"
fi
export ANDROID_SERIAL="$ADB_SERIAL"

mkdir -p "$OUT_DIR"
chmod 700 "$OUT_DIR"
RUN_MARKER="$OUT_DIR/run-marker.txt"

log() {
    printf '[%s] %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$OUT_DIR/gate.log"
}

adb_shell() {
    "$ADB_BIN" -s "$ADB_SERIAL" shell "$@"
}

capture_adb_text() {
    local destination="$1"
    shift
    local temporary="$destination.tmp.$$"
    local status=0

    if timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" "$@" >"$temporary" 2>&1; then
        mv -f "$temporary" "$destination"
        return 0
    else
        status=$?
    fi
    {
        printf 'diagnostic_capture_status=failed\n'
        printf 'diagnostic_capture_exit_status=%s\n' "$status"
        sed -n '1,200p' "$temporary"
    } >"$destination"
    rm -f "$temporary"
    return "$status"
}

capture_exit_screenshot() {
    local screenshot="$OUT_DIR/screenshot-exit.png"
    local temporary="$screenshot.tmp.$$"
    local stderr_file="$OUT_DIR/screenshot-exit.stderr.txt"

    if timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" exec-out screencap -p \
        >"$temporary" 2>"$stderr_file" &&
        [[ -s "$temporary" ]]; then
        mv -f "$temporary" "$screenshot"
    else
        rm -f "$temporary"
        printf 'diagnostic_capture_status=failed\n' >>"$stderr_file"
    fi
}

capture_exit_ui_hierarchy() {
    local remote_xml="/data/local/tmp/netpilot-vpn-permission-e2e-ui-$$.xml"
    local local_xml="$OUT_DIR/uiautomator-exit.xml"
    local temporary="$local_xml.tmp.$$"
    local capture_log="$OUT_DIR/uiautomator-exit.capture.txt"

    if timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell uiautomator dump --compressed "$remote_xml" \
        >"$capture_log" 2>&1 &&
        timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$ADB_SERIAL" pull "$remote_xml" "$temporary" \
            >>"$capture_log" 2>&1 &&
        [[ -s "$temporary" ]]; then
        mv -f "$temporary" "$local_xml"
    else
        rm -f "$temporary"
        printf 'diagnostic_capture_status=failed\n' >>"$capture_log"
    fi
    timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell rm -f "$remote_xml" \
        >/dev/null 2>&1 || true
}

capture_exit_logcat() {
    local unfiltered="$OUT_DIR/.logcat-exit.tmp.$$"
    local destination="$OUT_DIR/logcat-exit.txt"
    local redaction_status=0

    timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" logcat -d -v threadtime -t 4000 \
        'NetpilotVpnService:V' 'NetpilotRuntime:V' 'NetpilotDurableHost:V' \
        'NetpilotMain:V' 'TunnelTransitions:V' 'TunnelNativeWorker:V' \
        'Vpn:V' 'VpnManagerService:V' 'ConnectivityService:I' \
        'AndroidRuntime:E' 'TestRunner:V' 'ActivityTaskManager:I' \
        'PackageInstaller:I' '*:S' \
        >"$unfiltered" 2>&1 || true
    PYTHONDONTWRITEBYTECODE=1 python3 "$RUNTIME_LOG_REDACTOR" \
        --input "$unfiltered" \
        --output "$destination" \
        --report "$OUT_DIR/logcat-exit-redaction.txt" || redaction_status=$?
    rm -f "$unfiltered"
    return "$redaction_status"
}

capture_device_after_if_missing() {
    if [[ -s "$OUT_DIR/device-after.txt" ]]; then
        return 0
    fi
    if [[ ! "$device_api" =~ ^[1-9][0-9]*$ ]]; then
        printf 'android_device_contract=capture_unavailable\n' >"$OUT_DIR/device-after.txt"
        return 0
    fi

    if ! timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$DEVICE_CONTRACT" \
        --serial "$ADB_SERIAL" \
        --expected-api "$device_api" \
        --expected-abi "$EXPECTED_ABI" \
        --out "$OUT_DIR/device-after.txt" \
        >"$OUT_DIR/device-after.stdout.txt" 2>"$OUT_DIR/device-after.stderr.txt"; then
        printf 'android_device_contract=capture_failed\n' >"$OUT_DIR/device-after.txt"
        return 0
    fi
    if [[ -s "$OUT_DIR/device-before.txt" ]]; then
        if cmp -s "$OUT_DIR/device-before.txt" "$OUT_DIR/device-after.txt"; then
            printf 'android_device_continuity=passed\n' \
                >"$OUT_DIR/device-continuity-exit.txt"
        else
            printf 'android_device_continuity=changed\n' \
                >"$OUT_DIR/device-continuity-exit.txt"
        fi
    fi
}

capture_exit_diagnostics() {
    local exit_status="$1"
    {
        printf 'gate_exit_status=%s\n' "$exit_status"
        printf 'diagnostic_scope=permission_ui_and_android_system_state\n'
        printf 'private_configuration_content_captured=false\n'
    } >"$OUT_DIR/exit-status.txt"

    if [[ -z "$ADB_SERIAL" ]] ||
        [[ "$(
            timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
                "$ADB_BIN" -s "$ADB_SERIAL" get-state 2>/dev/null || true
        )" != "device" ]]; then
        printf 'diagnostic_capture_status=device_unavailable\n' \
            >"$OUT_DIR/diagnostic-capture.txt"
        capture_device_after_if_missing
        return 0
    fi

    capture_exit_screenshot
    capture_exit_ui_hierarchy
    capture_exit_logcat
    capture_adb_text "$OUT_DIR/vpn-management-exit.txt" shell dumpsys vpn_management || true
    capture_adb_text "$OUT_DIR/connectivity-exit.txt" shell dumpsys connectivity || true
    capture_adb_text "$OUT_DIR/window-exit.txt" shell dumpsys window || true
    capture_adb_text "$OUT_DIR/activity-exit.txt" shell dumpsys activity activities || true
    capture_adb_text "$OUT_DIR/appops-exit.txt" \
        shell appops get "$PACKAGE_NAME" ACTIVATE_VPN || true
    capture_device_after_if_missing
    printf 'diagnostic_capture_status=completed_best_effort\n' \
        >"$OUT_DIR/diagnostic-capture.txt"
}

snapshot_vpn_appop_for_cleanup() {
    local output=""
    local parsed_mode=""
    local package_listing=""

    if ! package_listing="$(adb_shell pm list packages "$PACKAGE_NAME" 2>&1)"; then
        printf '%s\n' "$package_listing" >"$OUT_DIR/package-original.txt"
        echo "Could not determine whether $PACKAGE_NAME was installed before the gate." >&2
        return 1
    fi
    printf '%s\n' "$package_listing" >"$OUT_DIR/package-original.txt"
    if ! printf '%s\n' "$package_listing" | tr -d '\r' |
        grep -qxF "package:$PACKAGE_NAME"; then
        PACKAGE_ORIGINALLY_INSTALLED=0
        VPN_APPOP_RESTORE_MODE="default"
        VPN_APPOP_SNAPSHOT_TAKEN=1
        printf 'vpn_appop_restore_mode=default\n' \
            >"$OUT_DIR/appops-restore-plan.txt"
        printf 'ACTIVATE_VPN: default (package not installed before gate)\n' \
            >"$OUT_DIR/appops-original.txt"
        return 0
    fi
    PACKAGE_ORIGINALLY_INSTALLED=1
    if ! output="$(adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN 2>&1)"; then
        printf '%s\n' "$output" >"$OUT_DIR/appops-original.txt"
        echo "Could not snapshot ACTIVATE_VPN before the gate; refusing device mutation." >&2
        return 1
    fi
    printf '%s\n' "$output" >"$OUT_DIR/appops-original.txt"
    parsed_mode="$(
        printf '%s\n' "$output" |
            sed -nE 's/.*ACTIVATE_VPN:[[:space:]]*([[:alpha:]_]+).*/\1/p' |
            head -n 1
    )"
    case "$parsed_mode" in
        allow|ignore|deny|default|foreground|errored)
            VPN_APPOP_RESTORE_MODE="$parsed_mode"
            ;;
        *)
            VPN_APPOP_RESTORE_MODE="default"
            ;;
    esac
    VPN_APPOP_SNAPSHOT_TAKEN=1
    printf 'vpn_appop_restore_mode=%s\n' "$VPN_APPOP_RESTORE_MODE" \
        >"$OUT_DIR/appops-restore-plan.txt"
}

cleanup() {
    local cleanup_status=0
    local package_listing=""
    local package_query_status=0
    local package_installed=0
    set +e
    {
        printf 'cleanup_started=true\n'
        if ((!GATE_DEVICE_MUTATION_STARTED)); then
            printf 'cleanup_stop=skipped_no_device_mutation\n'
            printf 'cleanup_appop_restore=skipped_no_device_mutation\n'
            printf 'cleanup_status=0\n'
            return 0
        fi
        timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$ADB_SERIAL" shell am force-stop "$TEST_PACKAGE_NAME" ||
            cleanup_status=1
        timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$ADB_SERIAL" shell am force-stop "$PACKAGE_NAME" ||
            cleanup_status=1
        package_listing="$(
            timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
                "$ADB_BIN" -s "$ADB_SERIAL" shell pm list packages "$PACKAGE_NAME" 2>&1
        )" || package_query_status=$?
        if ((package_query_status == 0)) &&
            printf '%s\n' "$package_listing" | tr -d '\r' |
                grep -qxF "package:$PACKAGE_NAME"; then
            package_installed=1
        elif ((package_query_status != 0)); then
            printf 'cleanup_package_query=failed status=%s output=%s\n' \
                "$package_query_status" "$package_listing"
            cleanup_status=1
        fi
        if ((VPN_APPOP_SNAPSHOT_TAKEN && package_installed)); then
            timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
                "$ADB_BIN" -s "$ADB_SERIAL" shell appops set "$PACKAGE_NAME" \
                ACTIVATE_VPN "$VPN_APPOP_RESTORE_MODE" ||
                cleanup_status=1
            timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
                "$ADB_BIN" -s "$ADB_SERIAL" shell appops get "$PACKAGE_NAME" \
                ACTIVATE_VPN || cleanup_status=1
        elif ((VPN_APPOP_SNAPSHOT_TAKEN && !PACKAGE_ORIGINALLY_INSTALLED)); then
            printf 'cleanup_appop_restore=skipped_package_still_absent\n'
        else
            printf 'cleanup_appop_restore=failed_snapshot_missing\n'
            cleanup_status=1
        fi
        printf 'cleanup_status=%s\n' "$cleanup_status"
    } >"$OUT_DIR/cleanup.txt" 2>&1
    return "$cleanup_status"
}

on_exit() {
    local exit_status=$?
    local cleanup_status=0
    trap - EXIT
    set +e
    capture_exit_diagnostics "$exit_status"
    cleanup || cleanup_status=$?
    if ((exit_status == 0 && cleanup_status != 0)); then
        exit_status="$cleanup_status"
    fi
    exit "$exit_status"
}

assert_physical_device_awake_and_unlocked() {
    local phase="$1"
    local power_file="$OUT_DIR/device-ui-$phase-power.txt"
    local policy_file="$OUT_DIR/device-ui-$phase-window-policy.txt"
    local window_file="$OUT_DIR/device-ui-$phase-window.txt"
    local trust_file="$OUT_DIR/device-ui-$phase-trust.txt"
    local combined="$OUT_DIR/.device-ui-$phase.tmp.$$"

    capture_adb_text "$power_file" shell dumpsys power || {
        echo "Could not read physical-device power state before the VPN gate." >&2
        exit 1
    }
    capture_adb_text "$policy_file" shell dumpsys window policy || {
        echo "Could not read physical-device keyguard policy before the VPN gate." >&2
        exit 1
    }
    capture_adb_text "$window_file" shell dumpsys window || {
        echo "Could not read physical-device window state before the VPN gate." >&2
        exit 1
    }
    capture_adb_text "$trust_file" shell dumpsys trust || true
    {
        sed -n '1,2000p' "$policy_file"
        sed -n '1,2000p' "$window_file"
        sed -n '1,2000p' "$trust_file"
    } >"$combined"

    if ! grep -Eq \
        'mWakefulness=Awake|Wakefulness:[[:space:]]*Awake|mInteractive=true|Display Power:[[:space:]]*state=ON' \
        "$power_file"; then
        rm -f "$combined"
        echo "Physical device is not awake. Wake it, keep the screen on, unlock it, and rerun the gate." >&2
        exit 1
    fi
    if grep -Eiq \
        'Device locked:[[:space:]]*true|\(current\):.*deviceLocked=(1|true)|isKeyguardLocked=true|isStatusBarKeyguard=true|mShowingLockscreen=true|mKeyguardShowing=true|isKeyguardShowing=true|^[[:space:]]*(showing|mIsShowing)=true([[:space:]]|$)' \
        "$combined"; then
        rm -f "$combined"
        echo "Physical device is locked. Unlock it and keep the screen on before rerunning the gate." >&2
        exit 1
    fi
    if ! grep -Eiq \
        'Device locked:[[:space:]]*false|\(current\):.*deviceLocked=(0|false)|isKeyguardLocked=false|isStatusBarKeyguard=false|mShowingLockscreen=false|mKeyguardShowing=false|isKeyguardShowing=false|^[[:space:]]*(showing|mIsShowing)=false([[:space:]]|$)' \
        "$combined"; then
        rm -f "$combined"
        echo "Could not prove that the physical device is unlocked; refusing to mutate app or VPN state." >&2
        exit 1
    fi
    rm -f "$combined"
    printf 'physical_device_ui_contract=awake_unlocked\n' \
        >"$OUT_DIR/device-ui-$phase.txt"
}
trap on_exit EXIT

device_api="$(adb_shell getprop ro.build.version.sdk | tr -d '\r')"
if [[ ! "$device_api" =~ ^[1-9][0-9]*$ ]]; then
    echo "Selected device returned an invalid Android API: ${device_api:-missing}." >&2
    exit 1
fi
log "Binding the gate to one exact online $EXPECTED_ABI device and boot session."
"$DEVICE_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --expected-api "$device_api" \
    --expected-abi "$EXPECTED_ABI" \
    --out "$OUT_DIR/device-before.txt" \
    >"$OUT_DIR/device-before.stdout.txt"
if ((REQUIRE_PHYSICAL)) && ! grep -qxF "android_device_kind=physical" "$OUT_DIR/device-before.txt"; then
    echo "The physical Flutter lifecycle gate rejects emulator devices." >&2
    exit 1
fi
if ((REQUIRE_PHYSICAL)); then
    log "Failing fast unless the physical device is awake and unlocked."
    assert_physical_device_awake_and_unlocked pre-build
fi
snapshot_vpn_appop_for_cleanup

if ((RUN_BUILD)); then
    log "Building and installing the current $EXPECTED_ABI debug app and androidTest APK."
    make -C "$REPO_ROOT" "$AAR_TARGET"
    GATE_DEVICE_MUTATION_STARTED=1
    "$INSTALL_DEBUG_TEST" \
        --serial "$ADB_SERIAL" \
        "${INSTALL_ABI_ARGS[@]}"
elif ((ALREADY_INSTALLED)); then
    log "Verifying exact local build evidence before reusing already-installed APK bytes."
    for artifact in "$AAR_PATH" "$APP_APK" "$DEBUG_TEST_APK" "$BUILD_EVIDENCE"; do
        if [[ ! -f "$artifact" ]]; then
            echo "Expected reusable build artifact/evidence does not exist: $artifact" >&2
            exit 1
        fi
    done
    PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
        verify \
        "${BUILD_EVIDENCE_ARGS[@]}" \
        | tee "$OUT_DIR/build-evidence-before.txt"
else
    log "Verifying current source/AAR/APK build evidence before reinstalling exact artifacts."
    GATE_DEVICE_MUTATION_STARTED=1
    "$INSTALL_DEBUG_TEST" \
        --serial "$ADB_SERIAL" \
        "${INSTALL_ABI_ARGS[@]}" \
        --reuse-built-apks
fi
for artifact in "$AAR_PATH" "$APP_APK" "$DEBUG_TEST_APK" "$BUILD_EVIDENCE"; do
    if [[ ! -f "$artifact" ]]; then
        echo "Expected current build artifact/evidence does not exist: $artifact" >&2
        exit 1
    fi
done
cp "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"

log "Verifying device-installed app/test APK bytes against the exact local artifacts."
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --apk "$APP_APK" \
    --out "$OUT_DIR/installed-app-before.txt" \
    >"$OUT_DIR/installed-app-before.stdout.txt"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --package "$TEST_PACKAGE_NAME" \
    --apk "$DEBUG_TEST_APK" \
    --out "$OUT_DIR/installed-test-before.txt" \
    >"$OUT_DIR/installed-test-before.stdout.txt"

GATE_DEVICE_MUTATION_STARTED=1
log "Clearing durable app/test state and revoking prior VPN consent."
adb_shell pm clear "$PACKAGE_NAME" | tr -d '\r' | tee "$OUT_DIR/pm-clear-app.txt"
adb_shell pm clear "$TEST_PACKAGE_NAME" | tr -d '\r' | tee "$OUT_DIR/pm-clear-test.txt"
grep -qxF "Success" "$OUT_DIR/pm-clear-app.txt" || {
    echo "pm clear failed for $PACKAGE_NAME; verify the device's USB-debugging security controls." >&2
    exit 1
}
grep -qxF "Success" "$OUT_DIR/pm-clear-test.txt" || {
    echo "pm clear failed for $TEST_PACKAGE_NAME; verify the device's USB-debugging security controls." >&2
    exit 1
}
adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN default
adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN | tee "$OUT_DIR/appops-before.txt"

{
    printf 'android_vpn_flutter_lifecycle_run_id=%s-%s\n' "$(date -u +%Y%m%dT%H%M%SZ)" "$$"
    printf 'android_vpn_flutter_lifecycle_device_serial=%s\n' "$ADB_SERIAL"
    printf 'android_vpn_flutter_lifecycle_device_api=%s\n' "$device_api"
    printf 'android_vpn_flutter_lifecycle_device_abi=%s\n' "$EXPECTED_ABI"
    printf 'android_vpn_flutter_lifecycle_source_sha256=%s\n' \
        "$(awk -F= '$1 == "source_sha256" { print $2 }' "$BUILD_EVIDENCE")"
    printf 'android_vpn_flutter_lifecycle_aar_sha256=%s\n' \
        "$(sha256sum "$AAR_PATH" | awk '{print $1}')"
    printf 'android_vpn_flutter_lifecycle_app_apk_sha256=%s\n' \
        "$(sha256sum "$APP_APK" | awk '{print $1}')"
    printf 'android_vpn_flutter_lifecycle_test_apk_sha256=%s\n' \
        "$(sha256sum "$DEBUG_TEST_APK" | awk '{print $1}')"
} >"$RUN_MARKER"

if ((REQUIRE_PHYSICAL)); then
    log "Rechecking awake/unlocked state immediately before instrumentation."
    assert_physical_device_awake_and_unlocked pre-instrumentation
fi
log "Running real Flutter Start, consent, Stop, restart, and final Stop lifecycle."
set +e
timeout --signal=TERM --kill-after=10s "${INSTRUMENTATION_TIMEOUT_SECONDS}s" \
    "$ADB_BIN" -s "$ADB_SERIAL" shell am instrument -w -r \
    -e "$TEST_ARGUMENT" true \
    -e class "$TEST_CLASS#$TEST_NAME" \
    "$TEST_PACKAGE_NAME/$RUNNER" \
    2>&1 | tee "$OUT_DIR/instrumentation.txt"
instrumentation_status=${PIPESTATUS[0]}
set -e

if ((instrumentation_status != 0)); then
    echo "VPN permission instrumentation exited with status $instrumentation_status." >&2
    exit "$instrumentation_status"
fi
ordered_stage_args=()
for stage in "${REQUIRED_STAGES[@]}"; do
    ordered_stage_args+=(--ordered-status "$STAGE_STATUS_KEY=$stage")
done
PYTHONDONTWRITEBYTECODE=1 python3 "$INSTRUMENTATION_CONTRACT" \
    --output "$OUT_DIR/instrumentation.txt" \
    --run-marker "$RUN_MARKER" \
    --class "$TEST_CLASS" \
    --test "$TEST_NAME" \
    "${ordered_stage_args[@]}" \
    | tee "$OUT_DIR/instrumentation-contract.txt"

log "Rechecking device continuity and installed app/test APK hashes after the Flutter lifecycle."
"$DEVICE_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --expected-api "$device_api" \
    --expected-abi "$EXPECTED_ABI" \
    --same-as "$OUT_DIR/device-before.txt" \
    --out "$OUT_DIR/device-after.txt" \
    >"$OUT_DIR/device-after.stdout.txt"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --apk "$APP_APK" \
    --out "$OUT_DIR/installed-app-after.txt" \
    >"$OUT_DIR/installed-app-after.stdout.txt"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --package "$TEST_PACKAGE_NAME" \
    --apk "$DEBUG_TEST_APK" \
    --out "$OUT_DIR/installed-test-after.txt" \
    >"$OUT_DIR/installed-test-after.stdout.txt"

log "Revalidating the immutable build-evidence snapshot after instrumentation."
if ! cmp -s "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"; then
    echo "Android debug build evidence changed during the permission lifecycle gate." >&2
    exit 1
fi
PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
    verify \
    "${BUILD_EVIDENCE_ARGS[@]}" \
    | tee "$OUT_DIR/build-evidence-after.txt"

adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN | tee "$OUT_DIR/appops-after.txt"
app_apk_sha256="$(sha256sum "$APP_APK" | awk '{print $1}')"
test_apk_sha256="$(sha256sum "$DEBUG_TEST_APK" | awk '{print $1}')"
{
    printf 'android_vpn_permission_e2e=passed\n'
    printf 'android_vpn_permission_e2e_device_serial=%s\n' "$ADB_SERIAL"
    printf 'android_vpn_permission_e2e_device_api=%s\n' "$device_api"
    printf 'android_vpn_permission_e2e_device_abi=%s\n' "$EXPECTED_ABI"
    printf 'android_vpn_permission_e2e_test=%s#%s\n' "$TEST_CLASS" "$TEST_NAME"
    printf 'android_vpn_permission_e2e_build_evidence=%s\n' "$OUT_DIR/build-evidence.txt"
    printf 'android_vpn_permission_e2e_source_sha256=%s\n' \
        "$(awk -F= '$1 == "source_sha256" { print $2 }' "$BUILD_EVIDENCE")"
    printf 'android_vpn_permission_e2e_aar_sha256=%s\n' \
        "$(sha256sum "$AAR_PATH" | awk '{print $1}')"
    printf 'android_vpn_permission_e2e_app_apk_sha256=%s\n' "$app_apk_sha256"
    printf 'android_vpn_permission_e2e_test_apk_sha256=%s\n' "$test_apk_sha256"
    printf 'android_vpn_permission_e2e_flutter_start=accessibility_button_clicked\n'
    printf 'android_vpn_permission_e2e_system_dialog=positive_button_clicked\n'
    printf 'android_vpn_permission_e2e_op214=applied_artifacts_identical\n'
    printf 'android_vpn_permission_e2e_flutter_first_running=busy_false\n'
    printf 'android_vpn_permission_e2e_flutter_first_stop=stopped_successor_busy_false\n'
    printf 'android_vpn_permission_e2e_flutter_restart=running_successor_busy_false\n'
    printf 'android_vpn_permission_e2e_flutter_final_stop=stopped_successor_busy_false\n'
    printf 'android_vpn_permission_e2e_instrumentation=%s\n' "$OUT_DIR/instrumentation.txt"
} | tee "$OUT_DIR/summary.txt"
log "Flutter Start, real VPN permission, Stop, restart, and final Stop lifecycle gate passed."
