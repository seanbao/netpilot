#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"


PACKAGE_NAME="app.netpilot.android"
TEST_PACKAGE_NAME="app.netpilot.android.test"
RUNNER="androidx.test.runner.AndroidJUnitRunner"
TEST_CLASS="app.netpilot.android.LiveClashMetaAndroidInstrumentedTest"
TEST_NAME="importedPrivateYamlCompletesTwoDataPlaneCyclesAcrossStopAndRestart"
DATA_PLANE_STAGE_STATUS_KEY="netpilot_live_data_plane_stage"
REQUIRED_DATA_PLANE_STAGES=(
    "cycle_1_resources_ready"
    "cycle_1_protect_exercised"
    "smart_routing_soak_started"
    "smart_routing_soak_crossed_35s"
    "smart_routing_soak_crossed_70s"
    "smart_routing_soak_completed_90s"
    "cycle_2_resources_ready"
    "cycle_2_protect_exercised"
    "policy_builtin_smart_balanced_v1"
    "policy_builtin_low_latency_v1"
    "policy_builtin_stable_v1"
    "policy_builtin_large_transfer_v1"
    "policy_builtin_direct_first_v1"
    "policy_builtin_proxy_first_v1"
    "policy_custom_direct_manual"
    "policy_custom_proxy_latency"
)
PRIVATE_YAML="${NETPILOT_PRIVATE_YAML:-$REPO_ROOT/.private/clash-meta-android.yaml}"
APP_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk"
TEST_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/androidTest/debug/app-debug-androidTest.apk"
AAR_PATH="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-standard-arm64-v8a.aar"
BUILD_EVIDENCE="$REPO_ROOT/ui/flutter/build/app/outputs/apk/netpilot-standard-arm64-v8a-debug-build.evidence"
BUILD_EVIDENCE_TOOL="$REPO_ROOT/scripts/android_debug_build_evidence.py"
INSTALL_DEBUG_TEST="$REPO_ROOT/scripts/android-install-debug-test.sh"
DEVICE_CONTRACT="$REPO_ROOT/scripts/assert_android_device_contract.sh"
INSTALLED_APK_CONTRACT="$REPO_ROOT/scripts/assert_android_installed_apk_contract.sh"
INSTRUMENTATION_CONTRACT="$REPO_ROOT/scripts/assert_android_instrumentation_one_test.py"
LIVE_YAML_ASSET_CONTRACT="$REPO_ROOT/scripts/assert_android_live_yaml_test_asset.py"
RETIREMENT_LOGCAT_CONTRACT="$REPO_ROOT/scripts/assert_android_live_yaml_retirement_logcat.py"
RUNTIME_LOG_REDACTOR="$REPO_ROOT/scripts/redact_android_runtime_log.py"
ALLOW_APP_DATA_RESET=0
ADB_BIN="${ADB_BIN:-adb}"
ADB_SERIAL="${ANDROID_SERIAL:-}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-live-yaml-arm64/$(date +%Y%m%d-%H%M%S)}"
INSTRUMENTATION_TIMEOUT_SECONDS="${INSTRUMENTATION_TIMEOUT_SECONDS:-900}"
RUN_BUILD=1
APKS_ALREADY_REINSTALLED=0
KEEP_TEST_PACKAGE=0
EXPECT_MID_START_NETWORK_RECOVERY=0
CONTINUOUS_LOGCAT_PID=""
CONTINUOUS_LOGCAT_PROCESS_PID=""
CONTINUOUS_LOGCAT_PGID=""

usage() {
    cat <<'EOF'
Usage: scripts/android-live-yaml-smoke-arm64.sh --serial SERIAL --allow-app-data-reset [options]

Build and install the current arm64 app and androidTest APKs, then run the private
Clash Meta YAML data-plane smoke on one explicitly selected physical device.
The private YAML is packaged as a test asset and is never printed by this gate.

This gate is for a disposable test device. It deletes ALL main app and androidTest
app data, including saved profiles, settings, and history; it also reinstalls APKs
and changes notification/VPN permissions. --skip-build and --already-reinstalled
still clear both apps. Stop permission alone does not authorize this gate.
The separate workflow that preserves saved configuration/history must not use it.

Options:
  --allow-app-data-reset Explicitly authorize this invocation's app/test data deletion,
                        reinstall, force-stops, and app permission changes.
  --out DIR             Evidence directory.
  --skip-build          Reuse only when source, AAR, app APK, and test APK match
                        current build evidence; reinstall both APKs by default.
  --already-reinstalled With --skip-build, reuse the caller's immediately preceding
                        ordered reinstall without building or installing again.
  --keep-test-package   With --skip-build, force-stop but retain the androidTest
                        package at exit so a following physical gate can reuse it.
  --expect-mid-start-network-recovery
                        Require an externally injected network loss during the second
                        Start, bounded fail-closed stale-route rejections, and a recovered
                        exact route before continuing the data-plane matrix.
  -h, --help            Show this help.
EOF
}

while (($#)); do
    case "$1" in
        --allow-app-data-reset)
            ALLOW_APP_DATA_RESET=1
            shift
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
        --skip-build)
            RUN_BUILD=0
            shift
            ;;
        --already-reinstalled)
            APKS_ALREADY_REINSTALLED=1
            shift
            ;;
        --keep-test-package)
            KEEP_TEST_PACKAGE=1
            shift
            ;;
        --expect-mid-start-network-recovery)
            EXPECT_MID_START_NETWORK_RECOVERY=1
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

if ((!ALLOW_APP_DATA_RESET)); then
    echo "This disposable-test-device gate deletes ALL saved app.netpilot.android and app.netpilot.android.test data (including profiles, settings, and history), reinstalls APKs, and changes app permissions. Re-run with --allow-app-data-reset only for this invocation if you authorize those changes." >&2
    exit 2
fi

# Load toolchain settings only after this invocation explicitly permits app data reset.
# shellcheck source=env.sh
# shellcheck disable=SC1091
source "$REPO_ROOT/scripts/env.sh"

if ((APKS_ALREADY_REINSTALLED && RUN_BUILD)); then
    echo "--already-reinstalled requires --skip-build." >&2
    exit 2
fi
if ((KEEP_TEST_PACKAGE && RUN_BUILD)); then
    echo "--keep-test-package requires --skip-build." >&2
    exit 2
fi
MID_START_NETWORK_RECOVERY_ARGS=()
if ((EXPECT_MID_START_NETWORK_RECOVERY)); then
    MID_START_NETWORK_RECOVERY_ARGS=(
        -e netpilotExpectedMidStartNetworkRecovery true
    )
    REQUIRED_DATA_PLANE_STAGES=(
        "${REQUIRED_DATA_PLANE_STAGES[@]:0:6}"
        "mid_start_network_recovery_observed"
        "${REQUIRED_DATA_PLANE_STAGES[@]:6}"
    )
fi
if [[ -z "$ADB_SERIAL" ]]; then
    echo "--serial or ANDROID_SERIAL is required; implicit adb device selection is forbidden." >&2
    exit 2
fi
if ! command -v "$ADB_BIN" >/dev/null 2>&1; then
    echo "ADB_BIN does not resolve to an executable: $ADB_BIN" >&2
    exit 2
fi
export ADB_BIN
export ADB="$ADB_BIN"
ADB_DEVICE=("$ADB_BIN" -s "$ADB_SERIAL")
if [[ ! -f "$PRIVATE_YAML" || ! -r "$PRIVATE_YAML" ]]; then
    echo "Private live YAML fixture is missing or unreadable; set NETPILOT_PRIVATE_YAML to an ignored .yaml/.yml file." >&2
    exit 2
fi
if [[ ! -s "$PRIVATE_YAML" ]]; then
    echo "Private live YAML fixture is empty: $PRIVATE_YAML" >&2
    exit 2
fi
if [[ ! "$INSTRUMENTATION_TIMEOUT_SECONDS" =~ ^[1-9][0-9]*$ ]]; then
    echo "INSTRUMENTATION_TIMEOUT_SECONDS must be a positive integer." >&2
    exit 2
fi
private_yaml_sha256="$(sha256sum "$PRIVATE_YAML" | awk '{print $1}')"
private_yaml_bytes="$(wc -c <"$PRIVATE_YAML" | tr -d '[:space:]')"
export NETPILOT_PRIVATE_YAML="$PRIVATE_YAML"
if [[ ! "$private_yaml_sha256" =~ ^[0-9a-f]{64}$ || ! "$private_yaml_bytes" =~ ^[1-9][0-9]*$ ]]; then
    echo "Could not bind the private live YAML to a valid SHA-256 and byte count." >&2
    exit 2
fi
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

export ANDROID_SERIAL="$ADB_SERIAL"
mkdir -p "$OUT_DIR"
RUN_MARKER="$OUT_DIR/run-marker.txt"
CONTINUOUS_LOGCAT="$OUT_DIR/continuous-logcat.txt"

log() {
    printf '[%s] %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$OUT_DIR/gate.log"
}

adb_shell() {
    "${ADB_DEVICE[@]}" shell "$@"
}

continuous_logcat_is_running() {
    local pid="$1"
    local process_state
    kill -0 "$pid" >/dev/null 2>&1 || return 1
    process_state="$(ps -o stat= -p "$pid" 2>/dev/null | tr -d '[:space:]')"
    [[ -n "$process_state" && "$process_state" != Z* ]]
}

continuous_logcat_exact_process_is_running() {
    local current_pgid
    continuous_logcat_is_running "$CONTINUOUS_LOGCAT_PROCESS_PID" || return 1
    current_pgid="$(
        ps -o pgid= -p "$CONTINUOUS_LOGCAT_PROCESS_PID" 2>/dev/null |
            tr -d '[:space:]'
    )"
    [[ -n "$current_pgid" && "$current_pgid" == "$CONTINUOUS_LOGCAT_PGID" ]]
}

continuous_logcat_process_is_running() {
    continuous_logcat_is_running "$CONTINUOUS_LOGCAT_PID" &&
        continuous_logcat_exact_process_is_running
}

start_continuous_logcat() {
    local session_pid_file="$OUT_DIR/.continuous-logcat-session-pid"
    local session_pid_tmp="${session_pid_file}.tmp"
    local startup_status=0

    : >"$CONTINUOUS_LOGCAT"
    rm -f "$session_pid_file" "$session_pid_tmp"
    # The explicit fork keeps one waitable host parent while the child writes the exact
    # session/process-group leader PID before replacing itself with adb.
    # shellcheck disable=SC2016 # The child shell owns its positional parameters.
    setsid --fork --wait bash -c '
        set -e
        session_pid_file=$1
        shift
        printf "%s\n" "$$" >"${session_pid_file}.tmp"
        mv -f "${session_pid_file}.tmp" "$session_pid_file"
        exec "$@"
    ' _ "$session_pid_file" "${ADB_DEVICE[@]}" logcat -T 1 -v threadtime \
        >"$CONTINUOUS_LOGCAT" 2>&1 &
    CONTINUOUS_LOGCAT_PID=$!
    for _ in {1..40}; do
        [[ -s "$session_pid_file" ]] && break
        continuous_logcat_is_running "$CONTINUOUS_LOGCAT_PID" || break
        sleep 0.05
    done
    if [[ -s "$session_pid_file" ]]; then
        CONTINUOUS_LOGCAT_PROCESS_PID="$(
            tr -d '[:space:]' <"$session_pid_file"
        )"
    else
        CONTINUOUS_LOGCAT_PROCESS_PID=""
    fi
    if [[ ! "$CONTINUOUS_LOGCAT_PROCESS_PID" =~ ^[1-9][0-9]*$ ]]; then
        CONTINUOUS_LOGCAT_PROCESS_PID=""
    fi
    CONTINUOUS_LOGCAT_PGID="$(
        ps -o pgid= -p "${CONTINUOUS_LOGCAT_PROCESS_PID:-0}" 2>/dev/null |
            tr -d '[:space:]'
    )"
    if [[ -z "$CONTINUOUS_LOGCAT_PROCESS_PID" ]] ||
        [[ "$CONTINUOUS_LOGCAT_PGID" != "$CONTINUOUS_LOGCAT_PROCESS_PID" ]] ||
        ! continuous_logcat_process_is_running; then
        if [[ "$CONTINUOUS_LOGCAT_PGID" =~ ^[1-9][0-9]*$ ]]; then
            kill -TERM -- "-$CONTINUOUS_LOGCAT_PGID" >/dev/null 2>&1 || true
        fi
        kill -TERM "$CONTINUOUS_LOGCAT_PID" >/dev/null 2>&1 || true
        wait "$CONTINUOUS_LOGCAT_PID" >/dev/null 2>&1 || startup_status=$?
        {
            printf 'continuous_logcat=failed_to_start\n'
            printf 'continuous_logcat_exit_status=%s\n' "$startup_status"
            printf 'continuous_logcat_wait_pid=%s\n' "$CONTINUOUS_LOGCAT_PID"
            printf 'continuous_logcat_process_pid=%s\n' \
                "${CONTINUOUS_LOGCAT_PROCESS_PID:-missing}"
            printf 'continuous_logcat_pgid=%s\n' "${CONTINUOUS_LOGCAT_PGID:-missing}"
        } >"$OUT_DIR/continuous-logcat-capture.txt"
        rm -f "$session_pid_file" "$session_pid_tmp"
        CONTINUOUS_LOGCAT_PID=""
        CONTINUOUS_LOGCAT_PROCESS_PID=""
        CONTINUOUS_LOGCAT_PGID=""
        return 1
    fi
    {
        printf 'continuous_logcat=started\n'
        printf 'continuous_logcat_wait_pid=%s\n' "$CONTINUOUS_LOGCAT_PID"
        printf 'continuous_logcat_process_pid=%s\n' "$CONTINUOUS_LOGCAT_PROCESS_PID"
        printf 'continuous_logcat_pgid=%s\n' "$CONTINUOUS_LOGCAT_PGID"
        printf 'continuous_logcat_file=%s\n' "$CONTINUOUS_LOGCAT"
        printf 'continuous_logcat_cleared=false\n'
        printf 'continuous_logcat_start_scope=tail_1_then_follow\n'
        printf 'continuous_logcat_started_alive=true\n'
    } >"$OUT_DIR/continuous-logcat-capture.txt"
}

stop_continuous_logcat() {
    local wait_pid="${CONTINUOUS_LOGCAT_PID:-}"
    local process_pid="${CONTINUOUS_LOGCAT_PROCESS_PID:-}"
    local pgid="${CONTINUOUS_LOGCAT_PGID:-}"
    local session_pid_file="$OUT_DIR/.continuous-logcat-session-pid"
    [[ -n "$wait_pid" ]] || return 0

    local was_running=0
    local term_sent=0
    local forced_kill=0
    if continuous_logcat_process_is_running; then
        was_running=1
    fi
    if continuous_logcat_exact_process_is_running; then
        if kill -TERM -- "-$pgid" >/dev/null 2>&1; then
            term_sent=1
        fi
        for _ in {1..20}; do
            continuous_logcat_exact_process_is_running || break
            sleep 0.05
        done
        if continuous_logcat_exact_process_is_running; then
            forced_kill=1
            kill -KILL -- "-$pgid" >/dev/null 2>&1 ||
                kill -KILL "$process_pid" >/dev/null 2>&1 ||
                true
        fi
    fi
    for _ in {1..20}; do
        continuous_logcat_is_running "$wait_pid" || break
        sleep 0.05
    done
    if continuous_logcat_is_running "$wait_pid"; then
        forced_kill=1
        kill -KILL "$wait_pid" >/dev/null 2>&1 || true
    fi

    CONTINUOUS_LOGCAT_PID=""
    CONTINUOUS_LOGCAT_PROCESS_PID=""
    CONTINUOUS_LOGCAT_PGID=""

    local stream_status=0
    wait "$wait_pid" >/dev/null 2>&1 || stream_status=$?
    rm -f "$session_pid_file" "${session_pid_file}.tmp"
    {
        printf 'continuous_logcat=stopped\n'
        printf 'continuous_logcat_exit_status=%s\n' "$stream_status"
        printf 'continuous_logcat_was_running_at_stop=%s\n' "$was_running"
        printf 'continuous_logcat_term_sent=%s\n' "$term_sent"
        printf 'continuous_logcat_forced_kill=%s\n' "$forced_kill"
    } >>"$OUT_DIR/continuous-logcat-capture.txt"
    if ((was_running != 1 || term_sent != 1 || forced_kill != 0)); then
        return 1
    fi
    # util-linux setsid --fork --wait returns either the raw terminating signal
    # (15) or a shell-normalized SIGTERM status (143), depending on version.
    # The exact child and successful host-owned TERM delivery were both proven,
    # so all three forms describe the same clean collector retirement boundary.
    [[ "$stream_status" == 0 || "$stream_status" == 15 || "$stream_status" == 143 ]]
}

redact_log_evidence() {
    local log_path="$1"
    local contract_path="$2"
    local redaction_status=0

    [[ -f "$log_path" ]] || {
        echo "Log evidence does not exist for redaction: $log_path" >&2
        return 1
    }
    PYTHONDONTWRITEBYTECODE=1 python3 "$RUNTIME_LOG_REDACTOR" \
        --input "$log_path" \
        --report "$contract_path" || redaction_status=$?
    if ((redaction_status != 0)); then
        rm -f "$log_path"
        printf 'runtime_log_redaction=failed_raw_log_discarded\n' >"$contract_path"
        return "$redaction_status"
    fi
    grep -qx 'runtime_log_redaction=passed' "$contract_path"
    grep -qx 'log_evidence_sensitive_pattern_remaining=false' "$contract_path"
}

capture_device_data_plane_evidence() {
    set +e
    adb_shell dumpsys connectivity >"$OUT_DIR/connectivity-after-instrumentation.txt" 2>&1
    adb_shell dumpsys vpn_management >"$OUT_DIR/vpn-after-instrumentation.txt" 2>&1
    adb_shell ip address show >"$OUT_DIR/ip-address-after-instrumentation.txt" 2>&1
    adb_shell ip rule show >"$OUT_DIR/ip-rule-after-instrumentation.txt" 2>&1
    adb_shell ip route show table all >"$OUT_DIR/ip-route-after-instrumentation.txt" 2>&1
    "${ADB_DEVICE[@]}" logcat -d -v threadtime 2>&1 \
        | grep -Ei 'NetpilotVpnService|GoLog|VpnJni|ConnectivityService|DnsManager|netd|resolv' \
        | tail -n 4000 \
        >"$OUT_DIR/data-plane-logcat.txt"
    set -e
    redact_log_evidence \
        "$OUT_DIR/data-plane-logcat.txt" \
        "$OUT_DIR/data-plane-logcat-redaction.txt"
}

cleanup() {
    set +e
    stop_continuous_logcat || true
    adb_shell am force-stop "$PACKAGE_NAME" >/dev/null 2>&1
    if ((KEEP_TEST_PACKAGE)); then
        adb_shell am force-stop "$TEST_PACKAGE_NAME" \
            >"$OUT_DIR/test-package-cleanup.txt" 2>&1
        printf 'test_package_cleanup=force_stopped_retained\n' \
            >>"$OUT_DIR/test-package-cleanup.txt"
    else
        "${ADB_DEVICE[@]}" uninstall "$TEST_PACKAGE_NAME" \
            >"$OUT_DIR/test-package-cleanup.txt" 2>&1
    fi
}
trap cleanup EXIT

device_api="$(adb_shell getprop ro.build.version.sdk | tr -d '\r')"
if [[ ! "$device_api" =~ ^[1-9][0-9]*$ ]]; then
    echo "Selected device returned an invalid Android API: ${device_api:-missing}." >&2
    exit 1
fi

log "Capturing the selected physical arm64 device identity."
"$DEVICE_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --expected-api "$device_api" \
    --expected-abi arm64-v8a \
    --out "$OUT_DIR/device-before.txt" \
    >"$OUT_DIR/device-before.stdout.txt"
if ! grep -qxF "android_device_kind=physical" "$OUT_DIR/device-before.txt"; then
    echo "The arm64 live YAML gate requires a physical Android device." >&2
    exit 1
fi

install_args=(
    --serial "$ADB_SERIAL"
    --aar-abi arm64-v8a
    --target-platform android-arm64
    --split-per-abi
)
if ((RUN_BUILD)); then
    log "Building the current arm64 AAR used by the installed debug APK."
    make -C "$REPO_ROOT" android-aar-arm64

    log "Building and installing the current arm64 application and androidTest APKs."
    "$INSTALL_DEBUG_TEST" "${install_args[@]}"
elif ((!APKS_ALREADY_REINSTALLED)); then
    log "Verifying and reinstalling the current arm64 application and androidTest APKs."
    "$INSTALL_DEBUG_TEST" "${install_args[@]}" --reuse-built-apks
else
    log "Reusing the caller's immediately preceding ordered app/androidTest reinstall."
fi

for artifact in "$AAR_PATH" "$APP_APK" "$TEST_APK" "$BUILD_EVIDENCE"; do
    if [[ ! -f "$artifact" ]]; then
        echo "Expected current build artifact does not exist: $artifact" >&2
        exit 1
    fi
done

log "Verifying and freezing current source/AAR/APK build evidence."
PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
    verify \
    "${build_evidence_args[@]}" \
    | tee "$OUT_DIR/build-evidence-before.txt"
cp "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"

log "Binding the androidTest asset to the exact private YAML without exposing its content."
PYTHONDONTWRITEBYTECODE=1 python3 "$LIVE_YAML_ASSET_CONTRACT" \
    --fixture "$PRIVATE_YAML" \
    --test-apk "$TEST_APK" \
    --app-apk "$APP_APK" \
    --out "$OUT_DIR/live-yaml-asset.txt" \
    >"$OUT_DIR/live-yaml-asset.stdout.txt"

log "Binding installed app and test APK bytes to the current local artifacts."
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --apk "$APP_APK" \
    --out "$OUT_DIR/installed-app-before.txt" \
    >"$OUT_DIR/installed-app-before.stdout.txt"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --package "$TEST_PACKAGE_NAME" \
    --apk "$TEST_APK" \
    --out "$OUT_DIR/installed-test-before.txt" \
    >"$OUT_DIR/installed-test-before.stdout.txt"

log "Clearing application state and granting notification plus VPN authority."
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
if ((device_api >= 33)); then
    adb_shell pm grant "$PACKAGE_NAME" android.permission.POST_NOTIFICATIONS \
        >"$OUT_DIR/notification-grant.txt"
fi
adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN allow >"$OUT_DIR/appops-set.txt"
adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN >"$OUT_DIR/appops-before.txt"
grep -Eq 'ACTIVATE_VPN:[[:space:]]*allow([;[:space:]]|$)' "$OUT_DIR/appops-before.txt" || {
    echo "Could not prove ACTIVATE_VPN allow mode for the physical data-plane gate." >&2
    exit 1
}

{
    run_nonce="$(od -An -N16 -tx1 /dev/urandom | tr -d '[:space:]')"
    RETIREMENT_RUN_ID="l4a-$(date -u +%Y%m%dT%H%M%SZ)-$run_nonce"
    if [[ ! "$RETIREMENT_RUN_ID" =~ ^[A-Za-z0-9][A-Za-z0-9._-]{7,95}$ ]]; then
        echo "Could not generate a safe retirement evidence run ID." >&2
        exit 1
    fi
    printf 'android_live_yaml_smoke_run_id=%s\n' "$RETIREMENT_RUN_ID"
    printf 'android_live_yaml_smoke_device_serial=%s\n' "$ADB_SERIAL"
    printf 'android_live_yaml_smoke_device_api=%s\n' "$device_api"
    printf 'android_live_yaml_smoke_app_apk_sha256=%s\n' \
        "$(sha256sum "$APP_APK" | awk '{print $1}')"
    printf 'android_live_yaml_smoke_test_apk_sha256=%s\n' \
        "$(sha256sum "$TEST_APK" | awk '{print $1}')"
    printf 'android_live_yaml_smoke_fixture_sha256=%s\n' "$private_yaml_sha256"
    printf 'android_live_yaml_smoke_fixture_bytes=%s\n' "$private_yaml_bytes"
    printf 'android_live_yaml_smoke_expected_mid_start_network_recovery=%s\n' \
        "$EXPECT_MID_START_NETWORK_RECOVERY"
} >"$RUN_MARKER"

log "Starting an uncleared current-tail threadtime logcat stream before instrumentation."
start_continuous_logcat

log "Running exact private YAML smart-routing start, 90-second connectivity soak, Stop, and restart gate."
set +e
timeout --signal=TERM --kill-after=10s "${INSTRUMENTATION_TIMEOUT_SECONDS}s" \
    "${ADB_DEVICE[@]}" shell am instrument -w -r \
    -e netpilotLiveYamlSmoke true \
    -e netpilotLiveYamlSha256 "$private_yaml_sha256" \
    -e netpilotLiveYamlBytes "$private_yaml_bytes" \
    -e netpilotRetirementRunId "$RETIREMENT_RUN_ID" \
    "${MID_START_NETWORK_RECOVERY_ARGS[@]}" \
    -e class "$TEST_CLASS#$TEST_NAME" \
    "$TEST_PACKAGE_NAME/$RUNNER" \
    2>&1 | tee "$OUT_DIR/instrumentation.txt"
instrumentation_status=${PIPESTATUS[0]}
set -e

log "Stopping and flushing the continuous logcat stream after instrumentation."
if ! stop_continuous_logcat; then
    echo "Continuous logcat exited early or required a forced kill; retirement evidence is incomplete." >&2
    exit 1
fi
redact_log_evidence \
    "$CONTINUOUS_LOGCAT" \
    "$OUT_DIR/continuous-logcat-redaction.txt"

log "Capturing Android VPN, route, DNS and Mihomo evidence before cleanup."
capture_device_data_plane_evidence

log "Rechecking device continuity and installed APK bytes after instrumentation."
"$DEVICE_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --expected-api "$device_api" \
    --expected-abi arm64-v8a \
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
    --apk "$TEST_APK" \
    --out "$OUT_DIR/installed-test-after.txt" \
    >"$OUT_DIR/installed-test-after.stdout.txt"

log "Rebinding the private YAML bytes and packaged test asset after instrumentation."
private_yaml_sha256_after="$(sha256sum "$PRIVATE_YAML" | awk '{print $1}')"
private_yaml_bytes_after="$(wc -c <"$PRIVATE_YAML" | tr -d '[:space:]')"
if [[ "$private_yaml_sha256_after" != "$private_yaml_sha256" ||
      "$private_yaml_bytes_after" != "$private_yaml_bytes" ]]; then
    echo "Private live YAML changed during the live YAML gate." >&2
    exit 1
fi
PYTHONDONTWRITEBYTECODE=1 python3 "$LIVE_YAML_ASSET_CONTRACT" \
    --fixture "$PRIVATE_YAML" \
    --test-apk "$TEST_APK" \
    --app-apk "$APP_APK" \
    --out "$OUT_DIR/live-yaml-asset-after.txt" \
    >"$OUT_DIR/live-yaml-asset-after.stdout.txt"

log "Revalidating the immutable source/AAR/APK build evidence after instrumentation."
if ! cmp -s "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"; then
    echo "Android debug build evidence changed during the live YAML gate." >&2
    exit 1
fi
PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
    verify \
    "${build_evidence_args[@]}" \
    | tee "$OUT_DIR/build-evidence-after.txt"

if ((instrumentation_status != 0)); then
    echo "Live YAML instrumentation exited with status $instrumentation_status." >&2
    exit "$instrumentation_status"
fi
ordered_stage_args=()
for stage in "${REQUIRED_DATA_PLANE_STAGES[@]}"; do
    ordered_stage_args+=(--ordered-status "$DATA_PLANE_STAGE_STATUS_KEY=$stage")
done
PYTHONDONTWRITEBYTECODE=1 python3 "$INSTRUMENTATION_CONTRACT" \
    --output "$OUT_DIR/instrumentation.txt" \
    --run-marker "$RUN_MARKER" \
    --class "$TEST_CLASS" \
    --test "$TEST_NAME" \
    "${ordered_stage_args[@]}" \
    | tee "$OUT_DIR/instrumentation-contract.txt"

PYTHONDONTWRITEBYTECODE=1 python3 "$RETIREMENT_LOGCAT_CONTRACT" \
    --logcat "$CONTINUOUS_LOGCAT" \
    --run-id "$RETIREMENT_RUN_ID" \
    | tee "$OUT_DIR/retirement-logcat-contract.txt"

adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN >"$OUT_DIR/appops-after.txt"
{
    printf 'android_live_yaml_smoke_arm64=passed\n'
    printf 'android_live_yaml_smoke_device_serial=%s\n' "$ADB_SERIAL"
    printf 'android_live_yaml_smoke_device_api=%s\n' "$device_api"
    printf 'android_live_yaml_smoke_test=%s#%s\n' "$TEST_CLASS" "$TEST_NAME"
    printf 'android_live_yaml_smoke_fixture_sha256=%s\n' "$private_yaml_sha256"
    printf 'android_live_yaml_smoke_fixture_bytes=%s\n' "$private_yaml_bytes"
    printf 'android_live_yaml_smoke_build_evidence=%s\n' "$OUT_DIR/build-evidence.txt"
    printf 'android_live_yaml_smoke_source_sha256=%s\n' \
        "$(awk -F= '$1 == "source_sha256" { print $2 }' "$BUILD_EVIDENCE")"
    printf 'android_live_yaml_smoke_lifecycle=start-data-stop-start-data-stop\n'
    printf 'android_live_yaml_smoke_smart_routing_soak=90s_crosses_35s_and_70s\n'
    printf 'android_live_yaml_smoke_data_plane=raw_ipv4_tcp,dns_tcp,http_response,tls_https_response,live_connections\n'
    printf 'android_live_yaml_smoke_breakpoints=tun,underlay,system_dns,socket_protect\n'
    printf 'android_live_yaml_smoke_builtin_policy_matrix=6_of_6_data_plane_passed\n'
    printf 'android_live_yaml_smoke_custom_policy_matrix=2_of_2_data_plane_passed\n'
    if ((EXPECT_MID_START_NETWORK_RECOVERY)); then
        printf 'android_live_yaml_smoke_mid_start_network_recovery=passed\n'
    else
        printf 'android_live_yaml_smoke_mid_start_network_recovery=not_injected\n'
    fi
    printf 'android_live_yaml_browser_interactive_acceptance=not_run_required_separately\n'
    printf 'android_live_yaml_smoke_run_marker=%s\n' "$RUN_MARKER"
    printf 'android_live_yaml_smoke_instrumentation=%s\n' "$OUT_DIR/instrumentation.txt"
    printf 'android_live_yaml_smoke_continuous_logcat=%s\n' "$CONTINUOUS_LOGCAT"
    printf 'android_live_yaml_smoke_retirement_logcat_contract=%s\n' \
        "$OUT_DIR/retirement-logcat-contract.txt"
} | tee "$OUT_DIR/summary.txt"
log "Physical arm64 private YAML data-plane and Stop/restart gate passed; browser UI acceptance remains separate."
