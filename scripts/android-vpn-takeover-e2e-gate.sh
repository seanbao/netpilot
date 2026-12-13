#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat <<'EOF'
Usage: scripts/android-vpn-takeover-e2e-gate.sh [options]

Clear the debug app/test data, start NetPilot with pre-authorized VPN access, grant a real
system consent to a distinct androidTest package, and prove NetPilot promptly converges to a
durable Stopped state while the competing VPN remains the Android owner for five seconds.

Options:
  --destructive-test-device SERIAL
                   Required reset opt-in for the same explicit --serial dedicated test device.
                   Skip-build/already-installed do not authorize data clearing.
  --serial SERIAL  Required explicit dedicated-device serial matching --destructive-test-device.
  --out DIR             Evidence directory.
  --expected-abi ABI    arm64-v8a (default) or x86_64.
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
# shellcheck disable=SC1091
source "$REPO_ROOT/scripts/env.sh"

PACKAGE_NAME="${PACKAGE_NAME:-app.netpilot.android}"
TEST_PACKAGE_NAME="${TEST_PACKAGE_NAME:-app.netpilot.android.test}"
RUNNER="${RUNNER:-androidx.test.runner.AndroidJUnitRunner}"
TEST_CLASS="app.netpilot.android.VpnTakeoverConvergenceInstrumentedTest"
TEST_NAME="separatePackageVpnTakeoverConvergesNetpilotToStableStopped"
TEST_ARGUMENT="netpilotVpnTakeoverE2E"
STAGE_STATUS_KEY="netpilot_vpn_takeover_stage"
REQUIRED_STAGES=(
    "netpilot_running_before_takeover"
    "competing_vpn_consent_clicked"
    "competing_vpn_established_distinct_uid"
    "netpilot_stopped_after_takeover"
    "netpilot_stopped_stable_5s"
)
INSTALL_DEBUG_TEST="$REPO_ROOT/scripts/android-install-debug-test.sh"
DEVICE_CONTRACT="$REPO_ROOT/scripts/assert_android_device_contract.sh"
INSTALLED_APK_CONTRACT="$REPO_ROOT/scripts/assert_android_installed_apk_contract.sh"
INSTRUMENTATION_CONTRACT="$REPO_ROOT/scripts/assert_android_instrumentation_one_test.py"
TAKEOVER_EVIDENCE_CONTRACT="$REPO_ROOT/scripts/assert_android_vpn_takeover_evidence.py"
BUILD_EVIDENCE_TOOL="$REPO_ROOT/scripts/android_debug_build_evidence.py"
DEBUG_X64_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-debug.apk"
DEBUG_ARM64_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk"
DEBUG_TEST_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/androidTest/debug/app-debug-androidTest.apk"
BUILD_EVIDENCE_DIR="$REPO_ROOT/ui/flutter/build/app/outputs/apk"
ADB_BIN="${ADB_BIN:-adb}"
ADB_SERIAL="${ADB_SERIAL:-${ANDROID_SERIAL:-}}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-vpn-takeover-e2e/$(date +%Y%m%d-%H%M%S)}"
RUN_BUILD=1
ALREADY_INSTALLED=0
EXPECTED_ABI="${EXPECTED_ABI:-arm64-v8a}"
REQUIRE_PHYSICAL=0
INSTRUMENTATION_TIMEOUT_SECONDS="${INSTRUMENTATION_TIMEOUT_SECONDS:-900}"
DIAGNOSTIC_ADB_TIMEOUT_SECONDS="${DIAGNOSTIC_ADB_TIMEOUT_SECONDS:-20}"
APP_VPN_APPOP_RESTORE_MODE="default"
TEST_VPN_APPOP_RESTORE_MODE="default"
APP_VPN_APPOP_SNAPSHOT_TAKEN=0
TEST_VPN_APPOP_SNAPSHOT_TAKEN=0
GATE_DEVICE_MUTATION_STARTED=0
LOGCAT_START_MARKER=""
device_api=""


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
        echo "--expected-abi must be arm64-v8a or x86_64." >&2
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
if ! command -v "$ADB_BIN" >/dev/null 2>&1; then
    echo "ADB_BIN does not resolve to an executable: $ADB_BIN" >&2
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

capture_logcat() {
    local destination="$1"
    local unfiltered="$destination.unfiltered.$$"
    local redaction_status=0

    if [[ -z "$LOGCAT_START_MARKER" ]]; then
        printf 'takeover log capture has not started\n' >"$destination"
        return 1
    fi
    # Leave shared device history intact. A missing or ambiguous boundary cannot prove this run.
    if ! timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" logcat -d -v threadtime | tr -d '\r' |
        awk -v marker="$LOGCAT_START_MARKER" '
            $NF == marker && $(NF-1) == "NetpilotTakeover:" { matches++; next }
            matches == 1 { print }
            END { if (matches != 1) exit 1 }
        ' >"$unfiltered"; then
        rm -f "$unfiltered"
        printf 'unique takeover log boundary unavailable\n' >"$destination"
        return 1
    fi
    PYTHONDONTWRITEBYTECODE=1 python3 "$RUNTIME_LOG_REDACTOR" \
        --input "$unfiltered" \
        --output "$destination" \
        --report "${destination%.txt}-redaction.txt" || redaction_status=$?
    rm -f "$unfiltered"
    return "$redaction_status"
}

package_is_installed() {
    local package_name="$1"
    adb_shell pm list packages "$package_name" 2>/dev/null | tr -d '\r' |
        grep -qxF "package:$package_name"
}

snapshot_vpn_appop() {
    local label="$1"
    local package_name="$2"
    local output=""
    local mode="default"

    if package_is_installed "$package_name"; then
        if ! output="$(adb_shell appops get "$package_name" ACTIVATE_VPN 2>&1)"; then
            printf '%s\n' "$output" >"$OUT_DIR/appops-$label-original.txt"
            echo "Could not snapshot $package_name ACTIVATE_VPN; refusing device mutation." >&2
            return 1
        fi
        printf '%s\n' "$output" >"$OUT_DIR/appops-$label-original.txt"
        mode="$(
            printf '%s\n' "$output" |
                sed -nE 's/.*ACTIVATE_VPN:[[:space:]]*([[:alpha:]_]+).*/\1/p' |
                head -n 1
        )"
        case "$mode" in
            allow|ignore|deny|default|foreground|errored) ;;
            *) mode="default" ;;
        esac
    else
        printf 'ACTIVATE_VPN: default (package absent before gate)\n' \
            >"$OUT_DIR/appops-$label-original.txt"
    fi

    case "$label" in
        app)
            APP_VPN_APPOP_RESTORE_MODE="$mode"
            APP_VPN_APPOP_SNAPSHOT_TAKEN=1
            ;;
        test)
            TEST_VPN_APPOP_RESTORE_MODE="$mode"
            TEST_VPN_APPOP_SNAPSHOT_TAKEN=1
            ;;
        *)
            echo "unknown app-op snapshot label: $label" >&2
            return 1
            ;;
    esac
    printf 'package=%s\nrestore_mode=%s\n' "$package_name" "$mode" \
        >"$OUT_DIR/appops-$label-restore-plan.txt"
}

restore_vpn_appop() {
    local label="$1"
    local package_name="$2"
    local mode="$3"
    local snapshot_taken="$4"

    if ((snapshot_taken != 1)); then
        printf 'appop_restore_%s=skipped_snapshot_missing\n' "$label"
        return 1
    fi
    if ! package_is_installed "$package_name"; then
        printf 'appop_restore_%s=skipped_package_absent\n' "$label"
        return 0
    fi
    timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell appops set "$package_name" ACTIVATE_VPN "$mode" ||
        return 1
    timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell appops get "$package_name" ACTIVATE_VPN ||
        return 1
}

wait_for_tun0_absent() {
    for _ in {1..40}; do
        if ! adb_shell ip address show dev tun0 >/dev/null 2>&1; then
            return 0
        fi
        sleep 0.25
    done
    return 1
}

cleanup() {
    local cleanup_status=0
    set +e
    {
        printf 'cleanup_started=true\n'
        if ((!GATE_DEVICE_MUTATION_STARTED)); then
            printf 'cleanup_device_mutation=skipped\n'
            printf 'cleanup_status=0\n'
            return 0
        fi
        timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$ADB_SERIAL" shell am force-stop "$TEST_PACKAGE_NAME" ||
            cleanup_status=1
        timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$ADB_SERIAL" shell am force-stop "$PACKAGE_NAME" ||
            cleanup_status=1
        if wait_for_tun0_absent; then
            printf 'cleanup_tun0=absent\n'
        else
            printf 'cleanup_tun0=still_present\n'
            cleanup_status=1
        fi
        restore_vpn_appop app "$PACKAGE_NAME" "$APP_VPN_APPOP_RESTORE_MODE" \
            "$APP_VPN_APPOP_SNAPSHOT_TAKEN" || cleanup_status=1
        restore_vpn_appop test "$TEST_PACKAGE_NAME" "$TEST_VPN_APPOP_RESTORE_MODE" \
            "$TEST_VPN_APPOP_SNAPSHOT_TAKEN" || cleanup_status=1
        printf 'cleanup_status=%s\n' "$cleanup_status"
    } >"$OUT_DIR/cleanup.txt" 2>&1
    capture_adb_text "$OUT_DIR/connectivity-cleanup.txt" shell dumpsys connectivity || true
    capture_adb_text "$OUT_DIR/tun0-cleanup.txt" shell ip address show dev tun0 || true
    return "$cleanup_status"
}

capture_exit_diagnostics() {
    local exit_status="$1"
    printf 'gate_exit_status_before_cleanup=%s\n' "$exit_status" >"$OUT_DIR/exit-status.txt"
    if [[ -z "$ADB_SERIAL" ]] ||
        [[ "$(
            timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
                "$ADB_BIN" -s "$ADB_SERIAL" get-state 2>/dev/null || true
        )" != "device" ]]; then
        printf 'diagnostic_capture_status=device_unavailable\n' \
            >"$OUT_DIR/diagnostic-capture.txt"
        return 0
    fi
    [[ -s "$OUT_DIR/logcat.txt" ]] || capture_logcat "$OUT_DIR/logcat-exit.txt" || true
    [[ -s "$OUT_DIR/connectivity.txt" ]] ||
        capture_adb_text "$OUT_DIR/connectivity-exit.txt" shell dumpsys connectivity || true
    [[ -s "$OUT_DIR/competing-services.txt" ]] ||
        capture_adb_text "$OUT_DIR/competing-services-exit.txt" \
            shell dumpsys activity services "$TEST_PACKAGE_NAME" || true
    capture_adb_text "$OUT_DIR/window-exit.txt" shell dumpsys window || true
    capture_adb_text "$OUT_DIR/appops-app-exit.txt" \
        shell appops get "$PACKAGE_NAME" ACTIVATE_VPN || true
    capture_adb_text "$OUT_DIR/appops-test-exit.txt" \
        shell appops get "$TEST_PACKAGE_NAME" ACTIVATE_VPN || true
    printf 'diagnostic_capture_status=completed_best_effort\n' \
        >"$OUT_DIR/diagnostic-capture.txt"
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
    if ((exit_status == 0)) && [[ -f "$OUT_DIR/summary.txt" ]]; then
        printf 'android_vpn_takeover_cleanup=passed\n' >>"$OUT_DIR/summary.txt"
        log "Competing VPN stopped; VPN app-ops restored; no tun0 remains."
    fi
    printf 'gate_exit_status=%s\ncleanup_exit_status=%s\n' \
        "$exit_status" "$cleanup_status" >>"$OUT_DIR/exit-status.txt"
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
        echo "Could not read physical-device power state before the takeover gate." >&2
        exit 1
    }
    capture_adb_text "$policy_file" shell dumpsys window policy || {
        echo "Could not read physical-device keyguard policy before the takeover gate." >&2
        exit 1
    }
    capture_adb_text "$window_file" shell dumpsys window || {
        echo "Could not read physical-device window state before the takeover gate." >&2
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
        echo "Physical device is not awake. Wake and unlock it before rerunning the gate." >&2
        exit 1
    fi
    if grep -Eiq \
        'Device locked:[[:space:]]*true|\(current\):.*deviceLocked=(1|true)|isKeyguardLocked=true|isStatusBarKeyguard=true|mShowingLockscreen=true|mKeyguardShowing=true|isKeyguardShowing=true|^[[:space:]]*(showing|mIsShowing)=true([[:space:]]|$)' \
        "$combined"; then
        rm -f "$combined"
        echo "Physical device is locked. Unlock it before rerunning the gate." >&2
        exit 1
    fi
    if ! grep -Eiq \
        'Device locked:[[:space:]]*false|\(current\):.*deviceLocked=(0|false)|isKeyguardLocked=false|isStatusBarKeyguard=false|mShowingLockscreen=false|mKeyguardShowing=false|isKeyguardShowing=false|^[[:space:]]*(showing|mIsShowing)=false([[:space:]]|$)' \
        "$combined"; then
        rm -f "$combined"
        echo "Could not prove that the physical device is unlocked; refusing mutation." >&2
        exit 1
    fi
    rm -f "$combined"
    printf 'physical_device_ui_contract=awake_unlocked\n' \
        >"$OUT_DIR/device-ui-$phase.txt"
}

package_uid() {
    local package_name="$1" listing
    if listing="$(adb_shell cmd package list packages -U --user current "$package_name")" &&
        [[ "$listing" == *" uid:"* ]]; then
        # PackageManager also returns prefix matches such as the androidTest package.
        printf '%s\n' "$listing" | tr -d '\r' | awk -v name="package:$package_name" '
            $1 == name && NF == 2 && $2 ~ /^uid:[1-9][0-9]*$/ { print substr($2, 5) }'
        return
    fi
    # Keep older PackageManager implementations that expose only dumpsys userId.
    adb_shell dumpsys package "$package_name" |
        sed -nE 's/^[[:space:]]*userId=([0-9]+).*/\1/p'
}

capture_takeover_evidence() {
    local production_uid
    local competitor_uid

    capture_logcat "$OUT_DIR/logcat.txt"
    capture_adb_text "$OUT_DIR/connectivity.txt" shell dumpsys connectivity
    capture_adb_text "$OUT_DIR/competing-services.txt" \
        shell dumpsys activity services "$TEST_PACKAGE_NAME"
    capture_adb_text "$OUT_DIR/tun0.txt" shell ip address show dev tun0
    capture_adb_text "$OUT_DIR/vpn-management.txt" shell dumpsys vpn_management || true
    capture_adb_text "$OUT_DIR/appops-app-after.txt" \
        shell appops get "$PACKAGE_NAME" ACTIVATE_VPN
    capture_adb_text "$OUT_DIR/appops-test-after.txt" \
        shell appops get "$TEST_PACKAGE_NAME" ACTIVATE_VPN
    production_uid="$(package_uid "$PACKAGE_NAME" | tr -d '\r')"
    competitor_uid="$(package_uid "$TEST_PACKAGE_NAME" | tr -d '\r')"
    if [[ ! "$production_uid" =~ ^[1-9][0-9]*$ ]] ||
        [[ ! "$competitor_uid" =~ ^[1-9][0-9]*$ ]]; then
        echo "Could not bind the takeover to exact production/test package UIDs." >&2
        return 1
    fi
    {
        printf 'production_package=%s\n' "$PACKAGE_NAME"
        printf 'production_uid=%s\n' "$production_uid"
        printf 'competitor_package=%s\n' "$TEST_PACKAGE_NAME"
        printf 'competitor_uid=%s\n' "$competitor_uid"
    } >"$OUT_DIR/package-uids.txt"
}

trap on_exit EXIT

device_api="$(adb_shell getprop ro.build.version.sdk | tr -d '\r')"
if [[ ! "$device_api" =~ ^[1-9][0-9]*$ ]]; then
    echo "Selected device returned an invalid Android API: ${device_api:-missing}." >&2
    exit 1
fi
log "Binding takeover gate to one exact online $EXPECTED_ABI device and boot session."
"$DEVICE_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --expected-api "$device_api" \
    --expected-abi "$EXPECTED_ABI" \
    --out "$OUT_DIR/device-before.txt" \
    >"$OUT_DIR/device-before.stdout.txt"
if ((REQUIRE_PHYSICAL)) && ! grep -qxF "android_device_kind=physical" "$OUT_DIR/device-before.txt"; then
    echo "The physical takeover gate rejects emulator devices." >&2
    exit 1
fi
if ((REQUIRE_PHYSICAL)); then
    assert_physical_device_awake_and_unlocked pre-build
fi
snapshot_vpn_appop app "$PACKAGE_NAME"
snapshot_vpn_appop test "$TEST_PACKAGE_NAME"

if ((RUN_BUILD)); then
    log "Building and installing current $EXPECTED_ABI app/androidTest APKs."
    make -C "$REPO_ROOT" "$AAR_TARGET"
    GATE_DEVICE_MUTATION_STARTED=1
    "$INSTALL_DEBUG_TEST" --serial "$ADB_SERIAL" "${INSTALL_ABI_ARGS[@]}"
elif ((ALREADY_INSTALLED)); then
    log "Verifying current build evidence before reusing installed APK bytes."
    for artifact in "$AAR_PATH" "$APP_APK" "$DEBUG_TEST_APK" "$BUILD_EVIDENCE"; do
        [[ -f "$artifact" ]] || {
            echo "Expected reusable artifact/evidence does not exist: $artifact" >&2
            exit 1
        }
    done
    PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" verify \
        "${BUILD_EVIDENCE_ARGS[@]}" | tee "$OUT_DIR/build-evidence-before.txt"
else
    log "Verifying build evidence and reinstalling exact current artifacts."
    GATE_DEVICE_MUTATION_STARTED=1
    "$INSTALL_DEBUG_TEST" --serial "$ADB_SERIAL" "${INSTALL_ABI_ARGS[@]}" \
        --reuse-built-apks
fi
for artifact in "$AAR_PATH" "$APP_APK" "$DEBUG_TEST_APK" "$BUILD_EVIDENCE"; do
    [[ -f "$artifact" ]] || {
        echo "Expected current build artifact/evidence does not exist: $artifact" >&2
        exit 1
    }
done
cp "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"

log "Verifying installed app/test APK hashes against local artifacts."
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
log "Clearing app/test data and establishing opposite initial VPN app-op states."
adb_shell am force-stop "$TEST_PACKAGE_NAME"
adb_shell am force-stop "$PACKAGE_NAME"
adb_shell pm clear "$PACKAGE_NAME" | tr -d '\r' | tee "$OUT_DIR/pm-clear-app.txt"
adb_shell pm clear "$TEST_PACKAGE_NAME" | tr -d '\r' | tee "$OUT_DIR/pm-clear-test.txt"
grep -qxF "Success" "$OUT_DIR/pm-clear-app.txt" || {
    echo "pm clear failed for $PACKAGE_NAME." >&2
    exit 1
}
grep -qxF "Success" "$OUT_DIR/pm-clear-test.txt" || {
    echo "pm clear failed for $TEST_PACKAGE_NAME." >&2
    exit 1
}
adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN allow
adb_shell appops set "$TEST_PACKAGE_NAME" ACTIVATE_VPN default
adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN | tee "$OUT_DIR/appops-app-before.txt"
adb_shell appops get "$TEST_PACKAGE_NAME" ACTIVATE_VPN | tee "$OUT_DIR/appops-test-before.txt"
LOGCAT_START_MARKER="start-$(python3 -c 'import uuid; print(uuid.uuid4().hex)')"
adb_shell log -p i -t NetpilotTakeover "$LOGCAT_START_MARKER"

{
    printf 'android_vpn_takeover_run_id=%s-%s\n' "$(date -u +%Y%m%dT%H%M%SZ)" "$$"
    printf 'android_vpn_takeover_device_serial=%s\n' "$ADB_SERIAL"
    printf 'android_vpn_takeover_device_api=%s\n' "$device_api"
    printf 'android_vpn_takeover_device_abi=%s\n' "$EXPECTED_ABI"
    printf 'android_vpn_takeover_source_sha256=%s\n' \
        "$(awk -F= '$1 == "source_sha256" { print $2 }' "$BUILD_EVIDENCE")"
    printf 'android_vpn_takeover_aar_sha256=%s\n' "$(sha256sum "$AAR_PATH" | awk '{print $1}')"
    printf 'android_vpn_takeover_app_apk_sha256=%s\n' "$(sha256sum "$APP_APK" | awk '{print $1}')"
    printf 'android_vpn_takeover_test_apk_sha256=%s\n' \
        "$(sha256sum "$DEBUG_TEST_APK" | awk '{print $1}')"
} >"$RUN_MARKER"

if ((REQUIRE_PHYSICAL)); then
    log "Rechecking awake/unlocked state immediately before real VPN consent."
    assert_physical_device_awake_and_unlocked pre-instrumentation
fi
log "Running NetPilot -> distinct-package VPN takeover -> stable Stopped lifecycle."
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
    echo "VPN takeover instrumentation exited with status $instrumentation_status." >&2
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

log "Capturing the still-active competing VPN before cleanup."
capture_takeover_evidence
PYTHONDONTWRITEBYTECODE=1 python3 "$TAKEOVER_EVIDENCE_CONTRACT" \
    --logcat "$OUT_DIR/logcat.txt" \
    --services "$OUT_DIR/competing-services.txt" \
    --tun "$OUT_DIR/tun0.txt" \
    --connectivity "$OUT_DIR/connectivity.txt" \
    --package-uids "$OUT_DIR/package-uids.txt" \
    | tee "$OUT_DIR/takeover-evidence-contract.txt"

log "Rechecking device continuity, installed bytes, and immutable build evidence."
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
if ! cmp -s "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"; then
    echo "Android debug build evidence changed during the takeover gate." >&2
    exit 1
fi
PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" verify \
    "${BUILD_EVIDENCE_ARGS[@]}" | tee "$OUT_DIR/build-evidence-after.txt"

{
    printf 'android_vpn_takeover_e2e=passed\n'
    printf 'android_vpn_takeover_device_serial=%s\n' "$ADB_SERIAL"
    printf 'android_vpn_takeover_device_api=%s\n' "$device_api"
    printf 'android_vpn_takeover_device_abi=%s\n' "$EXPECTED_ABI"
    printf 'android_vpn_takeover_test=%s#%s\n' "$TEST_CLASS" "$TEST_NAME"
    printf 'android_vpn_takeover_source_sha256=%s\n' \
        "$(awk -F= '$1 == "source_sha256" { print $2 }' "$BUILD_EVIDENCE")"
    printf 'android_vpn_takeover_app_apk_sha256=%s\n' "$(sha256sum "$APP_APK" | awk '{print $1}')"
    printf 'android_vpn_takeover_test_apk_sha256=%s\n' \
        "$(sha256sum "$DEBUG_TEST_APK" | awk '{print $1}')"
    printf 'android_vpn_takeover_distinct_package_owner=verified\n'
    printf 'android_vpn_takeover_netpilot_state=stable_stopped_5s\n'
    printf 'android_vpn_takeover_competing_vpn=active_before_cleanup\n'
    printf 'android_vpn_takeover_miui_optimization=unchanged\n'
} | tee "$OUT_DIR/summary.txt"
log "Distinct-package Android VPN takeover and NetPilot Stopped convergence passed."
