#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat <<'EOF'
Usage: scripts/android-native-runtime-process-death-gate.sh [options]

Run a destructive API-level Android contract for the durable native-runtime ledger. The gate
starts and reloads a real VPN through typed Host mutations, freezes the old process after its
terminal native receipt but before the Host CAS, kills that still-live PID, and proves attempt+1 cold
recovery in a fresh process without launching MainActivity.

Physical acceptance supports Android API 29 or newer. Newer Android compatibility remains covered
by the same source, targetSdk/compileSdk build, API-branch tests, and the external release matrix.

Options:
  --destructive-test-device SERIAL
                   Required reset opt-in for the same explicit --serial dedicated test device.
                   Skip-build/already-installed do not authorize data clearing.
  --serial SERIAL  Required explicit dedicated-device serial matching --destructive-test-device.
  --out DIR             Evidence directory.
  --skip-build          Reuse installed debug app and androidTest APKs only when both
                        exactly match the local Gradle outputs by SHA-256.
  --arm-timeout SEC     Wait for the old-process terminal receipt. Default: 180.
  --recovery-timeout SEC
                        Wait for pre-expiry cold recovery. Default: 180.
  --workmanager-fallback
                        Isolated fallback: attribute the fresh process to the frozen persistent
                        WorkManager request after quiescing direct deadline jobs and suppressing
                        START_STICKY restart.
  --force-deadline-watchdog
                        Isolated fallback: suppress START_STICKY, isolate WorkManager, freeze the
                        old process, then require a direct deadline JobService wake.
  --sticky-authority-recovery
                        Explicitly select the default release gate: isolate WorkManager and direct
                        deadline jobs, then require Android START_STICKY Authority recovery.
  --keep-running        Leave the recovered VPN running after success.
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


SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=scripts/env.sh
source "$REPO_ROOT/scripts/env.sh"

PACKAGE_NAME="${PACKAGE_NAME:-app.netpilot.android}"
TEST_PACKAGE_NAME="${TEST_PACKAGE_NAME:-app.netpilot.android.test}"
RUNNER="${RUNNER:-androidx.test.runner.AndroidJUnitRunner}"
SEED_CLASS="app.netpilot.android.NativeRuntimeProcessDeathSeedInstrumentedTest"
SEED_TEST="seedPersistedRuntimeAndDurableTunnelRequest"
INSTRUMENTATION_CONTRACT="$REPO_ROOT/scripts/assert_android_instrumentation_one_test.py"
RECEIVER_COMPONENT="$PACKAGE_NAME/.NativeRuntimeProcessDeathProbeReceiver"
KILL_RECEIVER_COMPONENT="$PACKAGE_NAME/.NativeRuntimeProcessDeathKillReceiver"
QUICK_SETTINGS_TILE_COMPONENT="$PACKAGE_NAME/.NetpilotQuickSettingsTileService"
START_ACTION="$PACKAGE_NAME.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_START"
FREEZE_ACTION="$PACKAGE_NAME.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_FREEZE"
QUIESCE_ACTION="$PACKAGE_NAME.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_QUIESCE"
KILL_ACTION="$PACKAGE_NAME.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_KILL"
QUERY_TILE_COMPONENT_STATE_ACTION="$PACKAGE_NAME.DEBUG_NATIVE_RUNTIME_QUERY_TILE_COMPONENT_STATE"
SET_TILE_COMPONENT_STATE_ACTION="$PACKAGE_NAME.DEBUG_NATIVE_RUNTIME_SET_TILE_COMPONENT_STATE"
PROBE_ACTION="$PACKAGE_NAME.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_PROBE"
CLEANUP_ACTION="$PACKAGE_NAME.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_CLEANUP"
SEED_DEVICE_PATH="files/netpilot-native-runtime-process-death-seed.json"
FREEZE_DEVICE_PATH="files/netpilot-native-runtime-freeze.json"
PROBE_DEVICE_PATH="files/netpilot-native-runtime-recovery.json"
KILL_DEVICE_PATH="files/netpilot-native-runtime-process-kill.json"
WORKER_INVOCATIONS_DEVICE_PATH="files/netpilot-durable-recovery-worker-invocations.json"
WAKE_EVIDENCE_MODE_EXTRA="netpilot_wake_evidence_mode"
STICKY_AUTHORITY_WAKE_EVIDENCE_MODE="sticky_authority_recovery"
WORKMANAGER_WAKE_EVIDENCE_MODE="workmanager_persistent"
DIRECT_DEADLINE_WAKE_EVIDENCE_MODE="direct_deadline_isolated"
SERVICE_START_QUEUE_CONTRACT="$REPO_ROOT/scripts/assert_android_service_start_queue.py"
PROCESS_KILL_CONTRACT="$REPO_ROOT/scripts/assert_android_native_runtime_process_kill.py"
STICKY_REDELIVERY_COMPATIBILITY_CONTRACT="$REPO_ROOT/scripts/assert_android_sticky_redelivery_compatibility.py"
STICKY_COMPATIBILITY_RECOVERY_TIMEOUT_SECONDS=180
STICKY_COMPATIBILITY_MINIMUM_ABSENCE_MS=175000
MIN_SUPPORTED_DEVICE_API=29
WORKMANAGER_COMPATIBILITY_EXIT_STATUS=76
DEBUG_X64_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-debug.apk"
DEBUG_ARM64_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk"
DEBUG_ANDROID_TEST_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/androidTest/debug/app-debug-androidTest.apk"
INSTALL_DEBUG_TEST="$REPO_ROOT/scripts/android-install-debug-test.sh"
INSTALLED_APK_CONTRACT="$REPO_ROOT/scripts/assert_android_installed_apk_contract.sh"
BUILD_EVIDENCE_TOOL="$REPO_ROOT/scripts/android_debug_build_evidence.py"
BUILD_EVIDENCE_DIR="$REPO_ROOT/ui/flutter/build/app/outputs/apk"

ADB_SERIAL="${ADB_SERIAL:-${ANDROID_SERIAL:-}}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-native-runtime-process-death/$(date +%Y%m%d-%H%M%S)}"
ARM_TIMEOUT_SECONDS="${ARM_TIMEOUT_SECONDS:-180}"
RECOVERY_TIMEOUT_SECONDS="${RECOVERY_TIMEOUT_SECONDS:-180}"
ADB_TRANSPORT_UNAVAILABLE_STATUS=74
ADB_TRANSPORT_PROBE_TIMEOUT_SECONDS=5
ADB_EXIT_CLEANUP_TIMEOUT_SECONDS=15
RUN_BUILD=1
KEEP_RUNNING=0
PACKAGE_INSTALLED=0
APP_UID=""
OLD_PID=""
NEW_PID=""
OLD_PROCESS_KILLED=0
KILL_REQUESTED_UNIX_MS=""
OLD_PID_EXIT_OBSERVED_UNIX_MS=""
NEW_PID_OBSERVED_UNIX_MS=""
STICKY_RECOVERY_RECORDED_UNIX_MS=""
STICKY_RECOVERY_ATTRIBUTION_OBSERVED_UNIX_MS=""
STICKY_RECOVERY_START_ID=""
STICKY_RECOVERY_FRAMEWORK_FLAGS=""
STICKY_RECOVERY_KIND=""
WORKER_ATTRIBUTION_OBSERVED_UNIX_MS=""
WORKMANAGER_SYSTEM_JOB_ATTRIBUTION_OBSERVED_UNIX_MS=""
WORKMANAGER_QUIESCE_BROADCAST_UNIX_MS=""
WORKMANAGER_QUIESCENCE_CONFIRMED_UNIX_MS=""
FREEZE_BROADCAST_UNIX_MS=""
DEADLINE_INVOCATION_RECORDED_UNIX_MS=""
DEADLINE_ATTRIBUTION_OBSERVED_UNIX_MS=""
FIRST_PROBE_BROADCAST_UNIX_MS=""
PROBE_BROADCAST_COUNT=0
FORCE_WORKMANAGER_FALLBACK=0
FORCE_DEADLINE_WATCHDOG=0
FORCE_STICKY_AUTHORITY_RECOVERY=0
WAKE_EVIDENCE_MODE=""
VERIFIED_WAKE_SOURCE=""
SERVICE_START_QUEUE_POLICY=""
CONTINUOUS_LOGCAT_PID=""
PID_TIMELINE_PID=""
CONTINUOUS_EVIDENCE_TOKEN=""
CONTINUOUS_EVIDENCE_START_OBSERVED=0
PACKAGE_PID=""
DEVICE_MANUFACTURER=""
OEM_AUTOSTART_REQUIREMENT="not_applicable"
OEM_AUTOSTART_BASELINE_CONFIRMED=0
QUICK_SETTINGS_TILE_ORIGINAL_STATE=""
QUICK_SETTINGS_TILE_MUTATED=0


while (($#)); do
    case "$1" in
        --destructive-test-device)
            shift 2
            ;;
        --serial)
            ADB_SERIAL="$2"
            shift 2
            ;;
        --out)
            OUT_DIR="$2"
            shift 2
            ;;
        --skip-build)
            RUN_BUILD=0
            shift
            ;;
        --arm-timeout)
            ARM_TIMEOUT_SECONDS="$2"
            shift 2
            ;;
        --recovery-timeout)
            RECOVERY_TIMEOUT_SECONDS="$2"
            shift 2
            ;;
        --keep-running)
            KEEP_RUNNING=1
            shift
            ;;
        --workmanager-fallback)
            FORCE_WORKMANAGER_FALLBACK=1
            shift
            ;;
        --force-deadline-watchdog)
            FORCE_DEADLINE_WATCHDOG=1
            shift
            ;;
        --sticky-authority-recovery)
            FORCE_STICKY_AUTHORITY_RECOVERY=1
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

if ((FORCE_WORKMANAGER_FALLBACK + FORCE_DEADLINE_WATCHDOG + FORCE_STICKY_AUTHORITY_RECOVERY > 1)); then
    echo "--workmanager-fallback, --force-deadline-watchdog, and " \
        "--sticky-authority-recovery " \
        "are mutually exclusive." >&2
    exit 2
fi
if ((FORCE_WORKMANAGER_FALLBACK)); then
    WAKE_EVIDENCE_MODE="$WORKMANAGER_WAKE_EVIDENCE_MODE"
elif ((FORCE_DEADLINE_WATCHDOG)); then
    WAKE_EVIDENCE_MODE="$DIRECT_DEADLINE_WAKE_EVIDENCE_MODE"
else
    FORCE_STICKY_AUTHORITY_RECOVERY=1
    WAKE_EVIDENCE_MODE="$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE"
fi
if [[ "$WAKE_EVIDENCE_MODE" == "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]; then
    SERVICE_START_QUEUE_POLICY="--require-empty"
else
    SERVICE_START_QUEUE_POLICY="--require-empty-not-sticky"
fi
for timeout in "$ARM_TIMEOUT_SECONDS" "$RECOVERY_TIMEOUT_SECONDS"; do
    if [[ ! "$timeout" =~ ^[1-9][0-9]*$ ]]; then
        echo "Gate timeouts must be positive integers." >&2
        exit 2
    fi
done
if [[ "$WAKE_EVIDENCE_MODE" == "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]] &&
    ((RECOVERY_TIMEOUT_SECONDS < STICKY_COMPATIBILITY_RECOVERY_TIMEOUT_SECONDS)); then
    echo "START_STICKY compatibility classification requires a recovery timeout of at least" \
        "${STICKY_COMPATIBILITY_RECOVERY_TIMEOUT_SECONDS}s." >&2
    exit 2
fi

mkdir -p "$OUT_DIR"

log() {
    printf '[%s] %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$OUT_DIR/gate.log"
}

adb_device() {
    adb -s "$ADB_SERIAL" "$@"
}

adb_shell() {
    adb -s "$ADB_SERIAL" shell "$@"
}

adb_exec_out() {
    adb -s "$ADB_SERIAL" exec-out "$@"
}

selected_adb_device_online() {
    local state=""
    local status=0
    state="$(
        timeout --foreground "${ADB_TRANSPORT_PROBE_TIMEOUT_SECONDS}s" \
            adb -s "$ADB_SERIAL" get-state 2>/dev/null |
            tr -d '\r'
    )" || status=$?
    ((status == 0)) && [[ "$state" == "device" ]]
}

bounded_exit_adb_device() {
    selected_adb_device_online || return "$ADB_TRANSPORT_UNAVAILABLE_STATUS"
    local status=0
    timeout --foreground "${ADB_EXIT_CLEANUP_TIMEOUT_SECONDS}s" \
        adb -s "$ADB_SERIAL" "$@" || status=$?
    if ((status != 0)) && ! selected_adb_device_online; then
        return "$ADB_TRANSPORT_UNAVAILABLE_STATUS"
    fi
    return "$status"
}

bounded_exit_adb_shell() {
    bounded_exit_adb_device shell "$@"
}

record_device_transport_failure() {
    local context="$1"
    [[ "$context" =~ ^[a-z0-9-]+$ ]] || {
        echo "Internal adb transport failure context is unsafe: $context" >&2
        return 2
    }
    local destination="$OUT_DIR/device-transport-failure.txt"
    if [[ -e "$destination" ]]; then
        return
    fi
    local temporary="$OUT_DIR/.device-transport-failure.tmp"
    {
        printf 'schema=netpilot.android-device-transport-failure.v1\n'
        printf 'device_transport_observation=invalid\n'
        printf 'device_transport_failure=adb_transport_unavailable\n'
        printf 'device_transport_context=%s\n' "$context"
        printf 'device_transport_host_observed_at=%s\n' "$(date -Is)"
    } >"$temporary"
    mv -f "$temporary" "$destination"
}

capture_bounded_exit_adb_device() {
    local context="$1"
    local destination="$2"
    shift 2
    local status=0
    bounded_exit_adb_device "$@" >"$destination" 2>&1 || status=$?
    if ((status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_device_transport_failure "$context"
    fi
    return "$status"
}

capture_bounded_exit_adb_shell() {
    local context="$1"
    local destination="$2"
    shift 2
    capture_bounded_exit_adb_device "$context" "$destination" shell "$@"
}

capture_bounded_exit_jobscheduler() {
    local context="$1"
    local destination="$2"
    if [[ ! "$APP_UID" =~ ^[1-9][0-9]*$ ]]; then
        echo "Cannot capture bounded JobScheduler evidence without the app uid." >&2
        return 1
    fi
    local snapshot="$OUT_DIR/.bounded-jobscheduler.$$"
    local status=0
    bounded_exit_adb_shell dumpsys jobscheduler >"$snapshot" 2>&1 || status=$?
    {
        printf 'netpilot_app_uid=%s\n' "$APP_UID"
        cat "$snapshot"
    } >"$destination"
    rm -f "$snapshot"
    if ((status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_device_transport_failure "$context"
    fi
    return "$status"
}

online_devices() {
    adb devices | awk 'NR > 1 && $2 == "device" {print $1}'
}

pick_device() {
    if [[ -n "$ADB_SERIAL" ]]; then
        if [[ "$(adb -s "$ADB_SERIAL" get-state 2>/dev/null || true)" != "device" ]]; then
            echo "adb device '$ADB_SERIAL' is not online." >&2
            exit 2
        fi
        export ANDROID_SERIAL="$ADB_SERIAL"
        return
    fi
    mapfile -t devices < <(online_devices)
    if ((${#devices[@]} != 1)); then
        echo "Expected exactly one online adb device; pass --serial SERIAL." >&2
        adb devices -l >&2 || true
        exit 2
    fi
    ADB_SERIAL="${devices[0]}"
    export ANDROID_SERIAL="$ADB_SERIAL"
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

capture_jobscheduler() {
    local destination="$1"
    if [[ ! "$APP_UID" =~ ^[1-9][0-9]*$ ]]; then
        echo "Cannot capture JobScheduler evidence without the app uid." >&2
        return 1
    fi
    {
        printf 'netpilot_app_uid=%s\n' "$APP_UID"
        adb_shell dumpsys jobscheduler
    } >"$destination" 2>&1
}

capture_scheduler_environment() {
    local label="$1"
    local context="scheduler-$label"
    capture_bounded_exit_jobscheduler \
        "$context" \
        "$OUT_DIR/jobscheduler-$label.txt" || return $?
    capture_bounded_exit_adb_shell \
        "$context" \
        "$OUT_DIR/thermal-$label.txt" \
        dumpsys thermalservice || return $?
    capture_bounded_exit_adb_shell \
        "$context" \
        "$OUT_DIR/battery-$label.txt" \
        dumpsys battery || return $?
}

require_scheduler_environment_ready() {
    local label="$1"
    local jobs="$OUT_DIR/jobscheduler-$label.txt"
    local thermal="$OUT_DIR/thermal-$label.txt"
    local result="$OUT_DIR/scheduler-environment-$label.txt"
    local validation_status=0
    if python3 - "$jobs" "$thermal" "$PACKAGE_NAME" "${device_api:-35}" >"$result" <<'PY'
from pathlib import Path
import re
import sys

jobs_path, thermal_path, package, device_api_raw = sys.argv[1:]
device_api = int(device_api_raw)
jobs = Path(jobs_path).read_text(encoding="utf-8", errors="replace")
thermal = Path(thermal_path).read_text(encoding="utf-8", errors="replace")
reasons = []
warnings = []
evidence_reasons = []

app_uids = re.findall(r"(?m)^netpilot_app_uid=([1-9][0-9]*)$", jobs)
if len(app_uids) != 1:
    evidence_reasons.append("jobscheduler_app_uid_missing_or_duplicated")

terminal_marker = "Concurrency:" if device_api == 29 else "Idle contexts ("
section_positions = []
for marker in ("Pending queue:", "Active jobs:", terminal_marker):
    matches = list(re.finditer(rf"(?m)^{re.escape(marker)}", jobs))
    if len(matches) != 1:
        evidence_reasons.append(
            "jobscheduler_" + marker.split()[0].lower() + "_section_missing_or_duplicated"
        )
    else:
        section_positions.append(matches[0].start())
if len(section_positions) == 3 and section_positions != sorted(section_positions):
    evidence_reasons.append("jobscheduler_sections_out_of_order")

statuses = re.findall(r"(?m)^\s*Thermal Status:\s*(-?\d+)\s*$", thermal)
if len(statuses) != 1:
    evidence_reasons.append("android_thermal_status_missing_or_duplicated")

legacy_thermal_states = re.findall(
    r"(?m)^\s*In thermal throttling\?:\s*(true|false)\s*$",
    jobs,
)
if statuses == ["-2147483648"]:
    if device_api != 29:
        evidence_reasons.append("android_thermal_status_unknown_outside_api29")
    elif len(legacy_thermal_states) != 1:
        evidence_reasons.append("api29_jobscheduler_thermal_state_not_proven_safe")

if evidence_reasons:
    print("scheduler_environment=evidence_invalid")
    print("scheduler_environment_kind=evidence_invalid")
    for reason in dict.fromkeys(evidence_reasons):
        print(f"scheduler_environment_reason={reason}")
    raise SystemExit(2)

if "JobScheduler.Temperature mTemperatureAllowfalse" in jobs:
    # Some OEMs expose this package-independent advisory while the current NetPilot jobs remain
    # unrestricted. Preserve it as evidence, but do not let an undocumented global flag replace
    # the app-specific restriction or Android thermal-status contracts below.
    warnings.append("oem_jobscheduler_temperature_disallowed")

status = statuses[0]
if status == "-2147483648":
    if legacy_thermal_states == ["true"]:
        reasons.append("api29_jobscheduler_thermal_throttling")
    else:
        warnings.append("android_thermal_status_unavailable_api29")
elif int(status) >= 2:
    reasons.append(f"android_thermal_status_{status}")

for block in re.split(r"(?m)(?=^  JOB )", jobs):
    first = block.splitlines()[0] if block else ""
    if package in first and "Restricted due to: thermal." in block:
        reasons.append("netpilot_job_thermal_restricted")
        break

if reasons:
    print("scheduler_environment=blocked")
    print("scheduler_environment_kind=thermal")
    for reason in dict.fromkeys(reasons):
        print(f"scheduler_environment_reason={reason}")
    raise SystemExit(1)

print("scheduler_environment=ready")
for warning in warnings:
    print(f"scheduler_environment_warning={warning}")
PY
    then
        validation_status=0
    else
        validation_status=$?
    fi
    case "$validation_status" in
        0)
            return 0
            ;;
        1)
            echo "Android/ColorOS is thermally restricting autonomous Service recovery; " \
                "cool the physical device before rerunning this gate. Evidence: $result" >&2
            return 1
            ;;
        2)
            echo "Android scheduler environment evidence is incomplete or malformed; " \
                "refusing to classify it as ready. Evidence: $result" >&2
            return 2
            ;;
        *)
            echo "Android scheduler environment validation failed unexpectedly: " \
                "status=$validation_status evidence=$result" >&2
            return "$validation_status"
            ;;
    esac
}

require_kill_boundary_thermal_ready() {
    local label="$1"
    local jobs="$OUT_DIR/jobscheduler-$label.txt"
    local thermal="$OUT_DIR/thermal-$label.txt"
    local result="$OUT_DIR/environment-$label.txt"
    local validation_status=0
    if python3 - "$jobs" "$thermal" "$PACKAGE_NAME" "${device_api:-35}" >"$result" <<'PY'
from pathlib import Path
import re
import sys

jobs_path, thermal_path, package, device_api_raw = sys.argv[1:]
device_api = int(device_api_raw)
jobs = Path(jobs_path).read_text(encoding="utf-8", errors="replace")
thermal = Path(thermal_path).read_text(encoding="utf-8", errors="replace")
reasons = []
evidence_reasons = []

app_uids = re.findall(r"(?m)^netpilot_app_uid=([1-9][0-9]*)$", jobs)
if len(app_uids) != 1:
    evidence_reasons.append("jobscheduler_app_uid_missing_or_duplicated")

terminal_marker = "Concurrency:" if device_api == 29 else "Idle contexts ("
section_positions = []
for marker in ("Pending queue:", "Active jobs:", terminal_marker):
    matches = list(re.finditer(rf"(?m)^{re.escape(marker)}", jobs))
    if len(matches) != 1:
        evidence_reasons.append(
            "jobscheduler_" + marker.split()[0].lower() + "_section_missing_or_duplicated"
        )
    else:
        section_positions.append(matches[0].start())
if len(section_positions) == 3 and section_positions != sorted(section_positions):
    evidence_reasons.append("jobscheduler_sections_out_of_order")

statuses = re.findall(r"(?m)^\s*Thermal Status:\s*(-?\d+)\s*$", thermal)
if len(statuses) != 1:
    evidence_reasons.append("android_thermal_status_missing_or_duplicated")

legacy_thermal_states = re.findall(
    r"(?m)^\s*In thermal throttling\?:\s*(true|false)\s*$",
    jobs,
)
if statuses == ["-2147483648"]:
    if device_api != 29:
        evidence_reasons.append("android_thermal_status_unknown_outside_api29")
    elif len(legacy_thermal_states) != 1:
        evidence_reasons.append("api29_jobscheduler_thermal_state_not_proven_safe")

if evidence_reasons:
    print("environment_evidence=evidence_invalid")
    for reason in dict.fromkeys(evidence_reasons):
        print(f"environment_evidence_reason={reason}")
    raise SystemExit(2)

status = statuses[0]
if status == "-2147483648" and legacy_thermal_states == ["true"]:
    reasons.append("api29_jobscheduler_thermal_throttling")
elif status != "-2147483648" and int(status) >= 3:
    reasons.append(f"android_thermal_status_{status}")

for block in re.split(r"(?m)(?=^  JOB )", jobs):
    first = block.splitlines()[0] if block else ""
    if package in first and "Restricted due to: thermal." in block:
        reasons.append("netpilot_job_thermal_restricted")
        break

if reasons:
    print("environment_blocked_thermal=true")
    for reason in dict.fromkeys(reasons):
        print(f"environment_blocked_thermal_reason={reason}")
    raise SystemExit(1)

print("environment_blocked_thermal=false")
PY
    then
        validation_status=0
    else
        validation_status=$?
    fi
    case "$validation_status" in
        0)
            return 0
            ;;
        1)
            echo "environment_blocked_thermal=true: Android/ColorOS became thermally unsafe " \
                "at the process-death kill boundary; aborting before the attributed test kill. " \
                "Evidence: $result" >&2
            return 1
            ;;
        2)
            echo "environment_evidence=evidence_invalid: the process-death kill boundary " \
                "lacks complete scheduler or thermal evidence; aborting before the kill. " \
                "Evidence: $result" >&2
            return 2
            ;;
        *)
            echo "Kill-boundary environment validation failed unexpectedly: " \
                "status=$validation_status evidence=$result" >&2
            return "$validation_status"
            ;;
    esac
}

start_continuous_process_evidence() {
    local adb_bin
    adb_bin="$(command -v adb)"
    # shellcheck disable=SC2016 # The external bash receives positional arguments deliberately.
    setsid bash -c '
        set -o pipefail
        "$1" -s "$2" logcat -v threadtime |
            grep --line-buffered -E \
                "app\\.netpilot|NetpilotVpnService|netpilot_verified_service_start|JobScheduler|JobService|SystemJobService|WorkManager|ActivityManager|AndroidRuntime|thermal|Temperature|Oplus.*[Jj]ob"
    ' _ "$adb_bin" "$ADB_SERIAL" >"$OUT_DIR/continuous-filtered-logcat.txt" 2>&1 &
    CONTINUOUS_LOGCAT_PID=$!

    # shellcheck disable=SC2016 # The external bash receives positional arguments deliberately.
    setsid bash -c '
        set -o pipefail
        adb_bin=$1
        serial=$2
        package=$3
        awk_program=$4
        while :; do
            observed_status=0
            observed="$("$adb_bin" -s "$serial" shell date +%s%3N 2>/dev/null |
                tr -d "\r")" || observed_status=$?
            pidof_status=0
            pids="$("$adb_bin" -s "$serial" shell pidof "$package" 2>/dev/null |
                tr -d "\r")" || pidof_status=$?
            printf "observed_unix_ms=%s clock_status=%s pidof=%s pidof_status=%s\n" \
                "${observed:-unavailable}" "$observed_status" \
                "${pids:-absent}" "$pidof_status"
            ps_status=0
            "$adb_bin" -s "$serial" shell ps -A -o USER,PID,PPID,STAT,NAME 2>/dev/null |
                tr -d "\r" |
                awk -v package="$package" "$awk_program" || ps_status=$?
            printf "ps_status=%s\n" "$ps_status"
            sleep 0.25
        done
    ' _ "$adb_bin" "$ADB_SERIAL" "$PACKAGE_NAME" 'index($0, package) { print }' \
        >"$OUT_DIR/process-timeline.txt" 2>&1 &
    PID_TIMELINE_PID=$!
}

emit_continuous_evidence_heartbeat() {
    local phase="$1"
    local marker
    marker="app.netpilot continuous_evidence phase=$phase token=$CONTINUOUS_EVIDENCE_TOKEN"
    adb_shell log -p i -t NetpilotStickyCompatibility "$marker" >/dev/null
    local deadline=$((SECONDS + 10))
    while ((SECONDS < deadline)); do
        if grep -Fq "$marker" "$OUT_DIR/continuous-filtered-logcat.txt"; then
            return
        fi
        sleep 0.2
    done
    echo "Continuous logcat did not capture the $phase heartbeat." >&2
    return 1
}

start_continuous_evidence_observation() {
    CONTINUOUS_EVIDENCE_TOKEN="cep1:$(
        od -An -N16 -tx1 /dev/urandom | tr -d ' \n'
    )"
    [[ "$CONTINUOUS_EVIDENCE_TOKEN" =~ ^cep1:[0-9a-f]{32}$ ]] || {
        echo "Could not create a canonical continuous-evidence token." >&2
        return 1
    }
    emit_continuous_evidence_heartbeat start
    CONTINUOUS_EVIDENCE_START_OBSERVED=1
}

stop_continuous_process_evidence() {
    local pid
    for pid in "$PID_TIMELINE_PID" "$CONTINUOUS_LOGCAT_PID"; do
        if [[ "$pid" =~ ^[1-9][0-9]*$ ]]; then
            kill -- "-$pid" >/dev/null 2>&1 || true
            wait "$pid" >/dev/null 2>&1 || true
        fi
    done
    PID_TIMELINE_PID=""
    CONTINUOUS_LOGCAT_PID=""
}

freeze_continuous_process_evidence() {
    ((CONTINUOUS_EVIDENCE_START_OBSERVED == 1)) || {
        echo "Continuous evidence never captured its start heartbeat." >&2
        return 1
    }
    [[ "$CONTINUOUS_LOGCAT_PID" =~ ^[1-9][0-9]*$ ]] &&
        kill -0 "$CONTINUOUS_LOGCAT_PID" 2>/dev/null || {
        echo "Continuous logcat collector exited before the compatibility boundary." >&2
        return 1
    }
    [[ "$PID_TIMELINE_PID" =~ ^[1-9][0-9]*$ ]] &&
        kill -0 "$PID_TIMELINE_PID" 2>/dev/null || {
        echo "Continuous process collector exited before the compatibility boundary." >&2
        return 1
    }
    emit_continuous_evidence_heartbeat end
    stop_continuous_process_evidence
    local observation_end_unix_ms
    observation_end_unix_ms="$(device_unix_ms)"
    {
        printf 'schema=netpilot.android-continuous-process-evidence.v1\n'
        printf 'continuous_evidence_token=%s\n' "$CONTINUOUS_EVIDENCE_TOKEN"
        printf 'continuous_logcat_alive_before_stop=true\n'
        printf 'continuous_process_timeline_alive_before_stop=true\n'
        printf 'continuous_evidence_start_heartbeat_observed=true\n'
        printf 'continuous_evidence_end_heartbeat_observed=true\n'
        printf 'continuous_evidence_observation_end_unix_ms=%s\n' \
            "$observation_end_unix_ms"
    } >"$OUT_DIR/continuous-evidence-health.txt"
}

capture_recovery_wait_checkpoint() {
    local elapsed="$1"
    local prefix="$OUT_DIR/recovery-wait-${elapsed}s"
    local context="recovery-wait-${elapsed}s"
    capture_bounded_exit_jobscheduler \
        "$context" \
        "$prefix-jobscheduler.txt" || return $?
    capture_bounded_exit_adb_shell \
        "$context" \
        "$prefix-services.txt" \
        dumpsys activity services "$PACKAGE_NAME" || return $?
    capture_bounded_exit_adb_shell \
        "$context" \
        "$prefix-processes.txt" \
        dumpsys activity processes || return $?
    capture_bounded_exit_adb_shell \
        "$context" \
        "$prefix-package.txt" \
        dumpsys package "$PACKAGE_NAME" || return $?
    capture_bounded_exit_adb_shell \
        "$context" \
        "$prefix-thermal.txt" \
        dumpsys thermalservice || return $?
    capture_bounded_exit_adb_shell \
        "$context" \
        "$prefix-battery.txt" \
        dumpsys battery || return $?
}

validate_quiesced_jobscheduler() {
    local snapshot="$1"
    python3 - \
        "$snapshot" \
        "$PACKAGE_NAME" \
        "$WAKE_EVIDENCE_MODE" \
        "$device_api" \
        "$OUT_DIR/quiesced.json" <<'PY'
import json
from pathlib import Path
import re
import sys

snapshot, package, wake_evidence_mode, device_api_raw, quiesced_path = sys.argv[1:]
device_api = int(device_api_raw)
lines = Path(snapshot).read_text(encoding="utf-8", errors="replace").splitlines()
quiesced = json.loads(
    Path(quiesced_path).read_text(encoding="utf-8", errors="replace")
)
work_component = f"{package}/androidx.work.impl.background.systemjob.SystemJobService"
try:
    top_level_end = lines.index("Pending queue:")
except ValueError as error:
    raise SystemExit("JobScheduler snapshot lacks the current 'Pending queue:' section") from error
job_starts = [
    index
    for index, line in enumerate(lines[:top_level_end])
    if line.startswith("  JOB ")
]
job_blocks = [
    "\n".join(
        lines[
            start : (
                job_starts[index + 1]
                if index + 1 < len(job_starts)
                else top_level_end
            )
        ]
    )
    for index, start in enumerate(job_starts)
]
work_blocks = [
    block
    for block in job_blocks
    if work_component in block.splitlines()[0]
]

def section(start: str, end_prefix: str) -> list[str]:
    try:
        start_index = lines.index(start) + 1
        end_index = next(
            index
            for index in range(start_index, len(lines))
            if lines[index].startswith(end_prefix)
        )
    except (ValueError, StopIteration) as error:
        raise SystemExit(
            f"JobScheduler snapshot lacks the current {start!r} section"
        ) from error
    return lines[start_index:end_index]

current_lines = (
    section("Pending queue:", "Active jobs:")
    + section(
        "Active jobs:",
        "Concurrency:" if device_api == 29 else "Idle contexts (",
    )
)
current_work = [
    line
    for line in current_lines
    if work_component in line
]
header = re.compile(
    r"^  JOB (?:(?P<namespace>[^:\s]+):)?#?u\d+a\d+/(?P<job_id>-?\d+):"
)
if wake_evidence_mode == "workmanager_persistent":
    workmanager = quiesced.get("workmanager")
    if not isinstance(workmanager, dict):
        raise SystemExit("quiesced evidence has no WorkManager identity")
    exact_infos = workmanager.get("exact_effect_work_infos")
    periodic_infos = workmanager.get("periodic_safety_net_work_infos")
    if (
        not isinstance(exact_infos, list)
        or len(exact_infos) != 1
        or not isinstance(exact_infos[0], dict)
        or not isinstance(periodic_infos, list)
        or len(periodic_infos) != 1
        or not isinstance(periodic_infos[0], dict)
    ):
        raise SystemExit(
            "quiesced evidence does not contain one exact and one periodic WorkInfo"
        )
    expected = {
        "exact": exact_infos[0].get("uuid"),
        "periodic": periodic_infos[0].get("uuid"),
    }
    if any(not isinstance(value, str) or not value for value in expected.values()):
        raise SystemExit("quiesced WorkManager UUID evidence is invalid")
    required_system_jobs = workmanager.get("required_system_jobs")
    if (
        not isinstance(required_system_jobs, dict)
        or set(required_system_jobs) != {"namespace", "exact", "periodic"}
    ):
        raise SystemExit("quiesced WorkManager system job evidence is invalid")
    namespace = required_system_jobs.get("namespace")
    if namespace != "androidx.work.systemjobscheduler":
        raise SystemExit("quiesced WorkManager system job namespace is invalid")
    expected_system_jobs = {}
    for kind, info in (
        ("exact", exact_infos[0]),
        ("periodic", periodic_infos[0]),
    ):
        mapping = required_system_jobs.get(kind)
        if (
            not isinstance(mapping, dict)
            or set(mapping) != {"work_uuid", "generation", "job_id"}
            or mapping.get("work_uuid") != expected[kind]
            or mapping.get("generation") != info.get("generation")
            or isinstance(mapping.get("job_id"), bool)
            or not isinstance(mapping.get("job_id"), int)
            or mapping["job_id"] < 0
        ):
            raise SystemExit(
                f"quiesced {kind} WorkManager system job mapping is invalid"
            )
        expected_system_jobs[(namespace, mapping["job_id"])] = kind
    if len(expected_system_jobs) != 2:
        raise SystemExit("quiesced WorkManager system job IDs are not distinct")
    expected_system_job_ids = {
        job_id: kind for (_, job_id), kind in expected_system_jobs.items()
    }
    if len(work_blocks) != 2:
        raise SystemExit(
            "WorkManager fallback must preserve exactly two top-level recovery jobs: "
            + repr(work_blocks)
        )
    matched = set()
    for index, block in enumerate(work_blocks):
        match = header.match(block.splitlines()[0])
        if match is None:
            raise SystemExit("WorkManager recovery job header is invalid")
        observed_namespace = match.group("namespace")
        observed_job_id = int(match.group("job_id"))
        if device_api == 29:
            if observed_namespace is not None:
                raise SystemExit(
                    "API 29 WorkManager job unexpectedly exposes a namespace: "
                    + repr(observed_namespace)
                )
            kind = expected_system_job_ids.get(observed_job_id)
            identity = (None, observed_job_id)
        else:
            identity = (observed_namespace, observed_job_id)
            kind = expected_system_jobs.get(identity)
        if kind is None:
            raise SystemExit(
                "WorkManager fallback preserved an unexpected system job: "
                + repr(identity)
            )
        matched.add(kind)
    if len(matched) != 2:
        raise SystemExit(
            "WorkManager fallback did not preserve both required system jobs"
        )
else:
    if work_blocks:
        raise SystemExit(
            "quiesced snapshot still contains top-level WorkManager jobs: "
            + repr(work_blocks)
        )
    if current_work:
        raise SystemExit(
            "quiesced snapshot still contains pending/active WorkManager jobs: "
            + repr(current_work)
        )

direct = {
    1313865985: (
        f"{package}/.AndroidPlatformDurableRecoveryDeadlineJobServiceA",
        f"{package}/app.netpilot.android.AndroidPlatformDurableRecoveryDeadlineJobServiceA",
    ),
    1313865986: (
        f"{package}/.AndroidPlatformDurableRecoveryDeadlineJobServiceB",
        f"{package}/app.netpilot.android.AndroidPlatformDurableRecoveryDeadlineJobServiceB",
    ),
}
found = {}
for line in lines[:top_level_end]:
    match = header.match(line)
    if match is None:
        continue
    job_id = int(match.group("job_id"))
    expected = direct.get(job_id)
    if expected is None:
        continue
    if match.group("namespace") is not None or not any(
        component in line for component in expected
    ):
        raise SystemExit("direct deadline job mapping is invalid: " + line)
    if job_id in found:
        raise SystemExit(f"direct deadline job {job_id} is duplicated")
    found[job_id] = line
current_direct = [
    line
    for line in current_lines
    if any(component in line for expected in direct.values() for component in expected)
]
if wake_evidence_mode == "direct_deadline_isolated" and not found:
    raise SystemExit(
        "quiesced snapshot must preserve a direct rolling deadline baton; found="
        + repr(sorted(found))
    )
if (
    wake_evidence_mode in {
        "sticky_authority_recovery",
        "workmanager_persistent",
    }
    and (found or current_direct)
):
    raise SystemExit(
        f"{wake_evidence_mode} isolation still contains direct deadline jobs: "
        + repr({"top_level": sorted(found), "current": current_direct})
    )
if wake_evidence_mode not in {
    "direct_deadline_isolated",
    "sticky_authority_recovery",
    "workmanager_persistent",
}:
    raise SystemExit(
        "quiesced snapshot validator received unsupported wake evidence mode: "
        + wake_evidence_mode
    )
PY
}

capture_stable_responsive_quiescence() {
    local expected_pid="$1"
    local first="$OUT_DIR/jobscheduler-after-quiesce-responsive-1.txt"
    local second="$OUT_DIR/jobscheduler-after-quiesce-responsive-2.txt"

    require_old_pid_unchanged "$expected_pid"
    capture_jobscheduler "$first"
    validate_quiesced_jobscheduler "$first"
    require_old_pid_unchanged "$expected_pid"
    sleep 1
    capture_jobscheduler "$second"
    validate_quiesced_jobscheduler "$second"
    require_old_pid_unchanged "$expected_pid"
    WORKMANAGER_QUIESCENCE_CONFIRMED_UNIX_MS="$(device_unix_ms)"
    log "Confirmed two stable responsive snapshots with competing wake sources isolated"
}

capture_frozen_quiescence() {
    local expected_pid="$1"
    local snapshot="$OUT_DIR/jobscheduler-after-freeze.txt"

    require_old_pid_unchanged "$expected_pid"
    capture_jobscheduler "$snapshot"
    validate_quiesced_jobscheduler "$snapshot"
    require_old_pid_unchanged "$expected_pid"
    log "Confirmed frozen snapshot keeps only the selected wake source armed"
}

single_package_pid() {
    local output=""
    local status=0
    output="$(adb_shell pidof "$PACKAGE_NAME" 2>/dev/null | tr -d '\r')" || status=$?
    if ((status != 0)); then
        if ! selected_adb_device_online; then
            return "$ADB_TRANSPORT_UNAVAILABLE_STATUS"
        fi
        if ((status == 1)) && [[ -z "$output" ]]; then
            return 1
        fi
        echo "pidof failed while the selected adb device remained online: status=$status" >&2
        return 2
    fi
    if [[ -z "$output" ]]; then
        return 1
    fi
    if [[ ! "$APP_UID" =~ ^[1-9][0-9]*$ ]]; then
        echo "Cannot identify $PACKAGE_NAME processes without the installed app uid." >&2
        return 2
    fi
    read -r -a pids <<<"$output"
    local -a app_pids=()
    local pid=""
    for pid in "${pids[@]}"; do
        if [[ ! "$pid" =~ ^[1-9][0-9]*$ ]]; then
            echo "pidof returned an invalid $PACKAGE_NAME process list: '$output'." >&2
            return 2
        fi

        local process_status=""
        local process_status_result=0
        process_status="$(
            adb_shell cat "/proc/$pid/status" 2>/dev/null |
                tr -d '\r'
        )" || process_status_result=$?
        if ((process_status_result != 0)); then
            if ! selected_adb_device_online; then
                return "$ADB_TRANSPORT_UNAVAILABLE_STATUS"
            fi
            if adb_shell test -d "/proc/$pid" 2>/dev/null; then
                echo "Cannot inspect uid ownership for live process $pid." >&2
                return 2
            fi
            if ! selected_adb_device_online; then
                return "$ADB_TRANSPORT_UNAVAILABLE_STATUS"
            fi
            # Short-lived helpers such as `run-as PACKAGE cat ...` can disappear
            # between pidof and /proc inspection. They are not package absence or
            # evidence of a second application process.
            continue
        fi

        local uid_fields=""
        uid_fields="$(
            awk '
                $1 == "Uid:" {
                    print $2 " " $3 " " $4 " " $5
                    exit
                }
            ' <<<"$process_status"
        )"
        local uid_real=""
        local uid_effective=""
        local uid_saved=""
        local uid_filesystem=""
        local uid_extra=""
        read -r uid_real uid_effective uid_saved uid_filesystem uid_extra \
            <<<"$uid_fields"
        if [[ ! "$uid_real" =~ ^[0-9]+$ ]] ||
            [[ ! "$uid_effective" =~ ^[0-9]+$ ]] ||
            [[ ! "$uid_saved" =~ ^[0-9]+$ ]] ||
            [[ ! "$uid_filesystem" =~ ^[0-9]+$ ]] ||
            [[ -n "$uid_extra" ]]; then
            echo "Cannot parse uid ownership for process $pid." >&2
            return 2
        fi
        if [[ "$uid_real" == "$APP_UID" ]] &&
            [[ "$uid_effective" == "$APP_UID" ]] &&
            [[ "$uid_saved" == "$APP_UID" ]] &&
            [[ "$uid_filesystem" == "$APP_UID" ]]; then
            app_pids+=("$pid")
        fi
    done
    if ((${#app_pids[@]} == 0)); then
        return 1
    fi
    if ((${#app_pids[@]} != 1)); then
        echo "Expected exactly one uid-owned $PACKAGE_NAME process, got '${app_pids[*]}'" \
            "from pidof '$output'." >&2
        return 2
    fi
    printf '%s\n' "${app_pids[0]}"
}

capture_single_package_pid_allow_absent() {
    local context="$1"
    local status=0
    PACKAGE_PID=""
    PACKAGE_PID="$(single_package_pid 2>/dev/null)" || status=$?
    case "$status" in
        0|1)
            return 0
            ;;
        "$ADB_TRANSPORT_UNAVAILABLE_STATUS")
            record_device_transport_failure "$context"
            echo "Selected adb device became unavailable during $context; " \
                "the process observation is invalid." >&2
            return "$ADB_TRANSPORT_UNAVAILABLE_STATUS"
            ;;
        *)
            echo "NetPilot process identity probe failed during $context: status=$status" >&2
            return "$status"
            ;;
    esac
}

require_old_pid_unchanged() {
    local expected_pid="$1"
    capture_single_package_pid_allow_absent "old-pid-fence" || return $?
    local current_pid="$PACKAGE_PID"
    if [[ -z "$current_pid" ]]; then
        echo "Old process pid $expected_pid exited during the forced freeze handshake." >&2
        return 1
    fi
    if [[ "$current_pid" != "$expected_pid" ]]; then
        echo "Old process changed during the forced freeze handshake: $expected_pid -> $current_pid." >&2
        return 1
    fi
}

read_private_json() {
    local device_path="$1"
    local destination="$2"
    adb_exec_out run-as "$PACKAGE_NAME" cat "$device_path" >"$destination"
    python3 -m json.tool "$destination" >/dev/null
}

json_boolean() {
    local path="$1"
    local field="$2"
    python3 - "$path" "$field" <<'PY'
import json
import pathlib
import sys

value = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
raise SystemExit(0 if value.get(sys.argv[2]) is True else 1)
PY
}

json_integer() {
    local path="$1"
    local field="$2"
    python3 - "$path" "$field" <<'PY'
import json
import pathlib
import sys

value = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")).get(sys.argv[2])
if isinstance(value, bool) or not isinstance(value, int) or value <= 0:
    raise SystemExit(1)
print(value)
PY
}

json_nonnegative_integer() {
    local path="$1"
    local field="$2"
    python3 - "$path" "$field" <<'PY'
import json
import pathlib
import sys

value = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")).get(sys.argv[2])
if isinstance(value, bool) or not isinstance(value, int) or value < 0:
    raise SystemExit(1)
print(value)
PY
}

json_string_equals() {
    local path="$1"
    local field="$2"
    local expected="$3"
    python3 - "$path" "$field" "$expected" <<'PY'
import json
import pathlib
import sys

value = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
raise SystemExit(0 if value.get(sys.argv[2]) == sys.argv[3] else 1)
PY
}

device_unix_ms() {
    local value
    value="$(adb_shell date +%s%3N 2>/dev/null | tr -d '\r' || true)"
    if [[ ! "$value" =~ ^[1-9][0-9]{12,}$ ]]; then
        echo "Device did not provide a millisecond Unix timestamp: '$value'." >&2
        return 1
    fi
    printf '%s\n' "$value"
}

write_process_observation() {
    if [[ -z "$VERIFIED_WAKE_SOURCE" ]]; then
        echo "Cannot write process observation before the wake source is verified." >&2
        return 1
    fi
    python3 - \
        "$OUT_DIR/process-observation.json" \
        "$APP_UID" \
        "$OLD_PID" \
        "$NEW_PID" \
        "$KILL_REQUESTED_UNIX_MS" \
        "$OLD_PID_EXIT_OBSERVED_UNIX_MS" \
        "$NEW_PID_OBSERVED_UNIX_MS" \
        "$WAKE_EVIDENCE_MODE" \
        "$VERIFIED_WAKE_SOURCE" \
        "$STICKY_RECOVERY_RECORDED_UNIX_MS" \
        "$STICKY_RECOVERY_ATTRIBUTION_OBSERVED_UNIX_MS" \
        "$STICKY_RECOVERY_START_ID" \
        "$STICKY_RECOVERY_FRAMEWORK_FLAGS" \
        "$STICKY_RECOVERY_KIND" \
        "$WORKMANAGER_SYSTEM_JOB_ATTRIBUTION_OBSERVED_UNIX_MS" \
        "$WORKER_ATTRIBUTION_OBSERVED_UNIX_MS" \
        "$FIRST_PROBE_BROADCAST_UNIX_MS" \
        "$PROBE_BROADCAST_COUNT" \
        "$WORKMANAGER_QUIESCE_BROADCAST_UNIX_MS" \
        "$WORKMANAGER_QUIESCENCE_CONFIRMED_UNIX_MS" \
        "$FREEZE_BROADCAST_UNIX_MS" \
        "$DEADLINE_INVOCATION_RECORDED_UNIX_MS" \
        "$DEADLINE_ATTRIBUTION_OBSERVED_UNIX_MS" <<'PY'
import json
from pathlib import Path
import sys

(
    destination,
    app_uid,
    old_pid,
    new_pid,
    kill_requested,
    old_pid_exit,
    new_pid_observed,
    wake_evidence_mode,
    verified_wake_source,
    sticky_recovery_recorded,
    sticky_recovery_observed,
    sticky_recovery_start_id,
    sticky_recovery_flags,
    sticky_recovery_kind,
    workmanager_system_job_attribution_observed,
    worker_attribution_observed,
    first_probe,
    probe_count,
    quiesce_broadcast,
    quiescence_confirmed,
    freeze_broadcast,
    deadline_recorded,
    deadline_observed,
) = sys.argv[1:]
expected_wake_source = {
    "sticky_authority_recovery": "android_start_sticky",
    "workmanager_persistent": "os_persistent_recovery",
    "direct_deadline_isolated": "direct_deadline_jobscheduler",
}[wake_evidence_mode]
if verified_wake_source != expected_wake_source:
    raise SystemExit(
        "verified wake source does not match the selected evidence mode: "
        f"{verified_wake_source!r} != {expected_wake_source!r}"
    )
value = {
    "schema_version": 1,
    "wake_source": verified_wake_source,
    "app_uid": int(app_uid),
    "old_pid": int(old_pid),
    "new_pid": int(new_pid),
    "kill_requested_unix_ms": int(kill_requested),
    "old_pid_exit_observed_unix_ms": int(old_pid_exit),
    "new_pid_observed_unix_ms": int(new_pid_observed),
    "wake_evidence_mode": wake_evidence_mode,
    "first_probe_broadcast_unix_ms": int(first_probe),
    "probe_broadcast_count": int(probe_count),
    "debug_recover_broadcast_count": 0,
}
if wake_evidence_mode == "sticky_authority_recovery":
    value.update(
        {
            "workmanager_quiesce_broadcast_unix_ms": int(quiesce_broadcast),
            "workmanager_quiescence_confirmed_unix_ms": int(quiescence_confirmed),
            "freeze_broadcast_unix_ms": int(freeze_broadcast),
            "sticky_recovery_recorded_unix_ms": int(sticky_recovery_recorded),
            "sticky_recovery_attribution_observed_unix_ms": int(
                sticky_recovery_observed
            ),
            "sticky_recovery_start_id": int(sticky_recovery_start_id),
            "sticky_recovery_framework_flags": int(sticky_recovery_flags),
            "sticky_recovery_kind": sticky_recovery_kind,
        }
    )
elif wake_evidence_mode == "direct_deadline_isolated":
    value.update(
        {
            "workmanager_quiesce_broadcast_unix_ms": int(quiesce_broadcast),
            "workmanager_quiescence_confirmed_unix_ms": int(quiescence_confirmed),
            "freeze_broadcast_unix_ms": int(freeze_broadcast),
            "deadline_invocation_recorded_unix_ms": int(deadline_recorded),
            "deadline_attribution_observed_unix_ms": int(deadline_observed),
        }
    )
elif wake_evidence_mode == "workmanager_persistent":
    value.update(
        {
            "workmanager_quiesce_broadcast_unix_ms": int(quiesce_broadcast),
            "workmanager_quiescence_confirmed_unix_ms": int(
                quiescence_confirmed
            ),
            "freeze_broadcast_unix_ms": int(freeze_broadcast),
            "workmanager_system_job_attribution_observed_unix_ms": int(
                workmanager_system_job_attribution_observed
            ),
            "worker_attribution_observed_unix_ms": int(worker_attribution_observed),
        }
    )
else:
    raise SystemExit(f"unsupported wake evidence mode: {wake_evidence_mode}")
Path(destination).write_text(json.dumps(value, sort_keys=True) + "\n", encoding="utf-8")
PY
}

broadcast_action() {
    local action="$1"
    local destination="$2"
    shift 2
    adb_shell am broadcast -W -a "$action" -n "$RECEIVER_COMPONENT" "$@" \
        >"$destination" 2>&1 || true
}

require_broadcast_result() {
    local action="$1"
    local expected="$2"
    local destination="$3"
    shift 3
    broadcast_action "$action" "$destination" "$@"
    if ! grep -Fq "data=\"$expected\"" "$destination"; then
        echo "Debug receiver did not return '$expected' for $action." >&2
        sed -n '1,160p' "$destination" >&2
        return 1
    fi
}

require_process_kill_broadcast() {
    local pid="$1"
    local destination="$2"
    if [[ ! "$pid" =~ ^[1-9][0-9]*$ ]]; then
        echo "Refusing to request process death for an invalid pid: '$pid'." >&2
        return 2
    fi
    require_old_pid_unchanged "$pid"
    adb_shell am broadcast -W \
        -a "$KILL_ACTION" \
        -n "$KILL_RECEIVER_COMPONENT" \
        --ei netpilot_old_pid "$pid" \
        >"$destination" 2>&1 || true
    if ! grep -Fq 'data="native_runtime_process_death_killed"' "$destination"; then
        echo "Independent same-app process did not confirm exact old-process death." >&2
        sed -n '1,160p' "$destination" >&2
        return 1
    fi
}

query_quick_settings_tile_component_state() {
    local destination="$1"
    local output=""
    local state=""
    output="$(
        adb_shell am broadcast -W \
            -a "$QUERY_TILE_COMPONENT_STATE_ACTION" \
            -n "$KILL_RECEIVER_COMPONENT" 2>&1
    )" || true
    printf '%s\n' "$output" >"$destination"
    state="$(
        sed -n \
            's/.*data="native_runtime_tile_component_state:\([0-4]\)".*/\1/p' \
            <<<"$output" |
            sort -u
    )"
    if [[ ! "$state" =~ ^[0-4]$ ]]; then
        echo "Could not read the exact quick-settings tile component state." >&2
        sed -n '1,160p' "$destination" >&2
        return 1
    fi
    printf '%s\n' "$state"
}

set_quick_settings_tile_component_state() {
    local requested="$1"
    local destination="$2"
    local output=""
    if [[ ! "$requested" =~ ^[0-4]$ ]]; then
        echo "Refusing to set an invalid quick-settings tile component state: '$requested'." >&2
        return 2
    fi
    output="$(
        adb_shell am broadcast -W \
            -a "$SET_TILE_COMPONENT_STATE_ACTION" \
            -n "$KILL_RECEIVER_COMPONENT" \
            --ei netpilot_tile_component_state "$requested" 2>&1
    )" || true
    printf '%s\n' "$output" >"$destination"
    if ! grep -Fq \
        "data=\"native_runtime_tile_component_state_set:$requested\"" \
        "$destination"; then
        echo "Could not set the exact quick-settings tile component state to $requested." >&2
        sed -n '1,160p' "$destination" >&2
        return 1
    fi
}

isolate_quick_settings_tile_wake() {
    local original=""
    local isolated=""
    original="$(
        query_quick_settings_tile_component_state \
            "$OUT_DIR/quick-settings-tile-state-before-isolation.txt"
    )"
    QUICK_SETTINGS_TILE_ORIGINAL_STATE="$original"
    case "$original" in
        0|1)
            set_quick_settings_tile_component_state \
                2 "$OUT_DIR/quick-settings-tile-disable.txt"
            QUICK_SETTINGS_TILE_MUTATED=1
            ;;
        2|3|4)
            printf 'quick-settings tile already disabled with state=%s\n' "$original" \
                >"$OUT_DIR/quick-settings-tile-disable.txt"
            ;;
        *)
            echo "Unsupported quick-settings tile component state: '$original'." >&2
            return 2
            ;;
    esac
    isolated="$(
        query_quick_settings_tile_component_state \
            "$OUT_DIR/quick-settings-tile-state-isolated.txt"
    )"
    if [[ "$isolated" != "2" && "$isolated" != "3" && "$isolated" != "4" ]]; then
        echo "Quick-settings tile remained enabled during wake-source isolation: $isolated" >&2
        return 1
    fi
    {
        printf 'schema=netpilot.android-quick-settings-tile-wake-isolation.v1\n'
        printf 'component=%s\n' "$QUICK_SETTINGS_TILE_COMPONENT"
        printf 'original_state=%s\n' "$original"
        printf 'isolated_state=%s\n' "$isolated"
        printf 'component_mutated=%s\n' \
            "$([[ "$QUICK_SETTINGS_TILE_MUTATED" == 1 ]] && printf true || printf false)"
        printf 'tile_removed=false\n'
    } >"$OUT_DIR/quick-settings-tile-wake-isolation.txt"
}

restore_quick_settings_tile_wake() {
    if [[ -z "$QUICK_SETTINGS_TILE_ORIGINAL_STATE" ]]; then
        return
    fi
    local command_status=0
    local restored=""
    if ((QUICK_SETTINGS_TILE_MUTATED)); then
        set_quick_settings_tile_component_state \
            "$QUICK_SETTINGS_TILE_ORIGINAL_STATE" \
            "$OUT_DIR/quick-settings-tile-restore-command.txt" || command_status=$?
        ((command_status == 0)) || return "$command_status"
    else
        printf 'quick-settings tile state required no restoration\n' \
            >"$OUT_DIR/quick-settings-tile-restore-command.txt"
    fi
    restored="$(
        query_quick_settings_tile_component_state \
            "$OUT_DIR/quick-settings-tile-state-restored.txt"
    )"
    if [[ "$restored" != "$QUICK_SETTINGS_TILE_ORIGINAL_STATE" ]]; then
        echo "Quick-settings tile component state was not restored: " \
            "$restored != $QUICK_SETTINGS_TILE_ORIGINAL_STATE" >&2
        return 1
    fi
    {
        printf 'restored_state=%s\n' "$restored"
        printf 'restoration=passed\n'
    } >>"$OUT_DIR/quick-settings-tile-wake-isolation.txt"
}

require_service_start_queue() {
    local snapshot="$1"
    local destination="$2"
    local policy="$3"
    if [[ "$policy" != "--require-empty" &&
        "$policy" != "--require-empty-not-sticky" ]]; then
        echo "Unsupported Service start queue policy: $policy" >&2
        return 2
    fi
    PYTHONDONTWRITEBYTECODE=1 python3 "$SERVICE_START_QUEUE_CONTRACT" \
        --input "$snapshot" \
        --api-level "$device_api" \
        "$policy" \
        >"$destination"
}

require_oem_autonomous_recovery_permission() {
    local normalized=""
    normalized="$(tr '[:upper:]' '[:lower:]' <<<"$DEVICE_MANUFACTURER" | xargs)"
    if [[ "$normalized" != "xiaomi" ]]; then
        {
            printf 'schema=netpilot.android-oem-autonomous-recovery-permission.v1\n'
            printf 'manufacturer=%s\n' "$DEVICE_MANUFACTURER"
            printf 'oem_autostart_requirement=not_applicable\n'
        } >"$OUT_DIR/oem-autonomous-recovery-permission.txt"
        OEM_AUTOSTART_REQUIREMENT="not_applicable"
        return
    fi
    capture_bounded_exit_adb_shell \
        "xiaomi-autostart-preflight" \
        "$OUT_DIR/xiaomi-autostart-appop.txt" \
        appops get "$PACKAGE_NAME" 10008
    if ! grep -Eq \
        '^MIUIOP\(10008\):[[:space:]]*allow([;[:space:]]|$)' \
        "$OUT_DIR/xiaomi-autostart-appop.txt"; then
        echo "Xiaomi autonomous recovery is disabled for $PACKAGE_NAME; enable NetPilot " \
            "in MIUI 自启动管理 before running the physical recovery gate." >&2
        return 1
    fi
    {
        printf 'schema=netpilot.android-oem-autonomous-recovery-permission.v1\n'
        printf 'manufacturer=%s\n' "$DEVICE_MANUFACTURER"
        printf 'oem_autostart_requirement=xiaomi_miuiop_10008\n'
        printf 'oem_autostart_state=allow\n'
    } >"$OUT_DIR/oem-autonomous-recovery-permission.txt"
    OEM_AUTOSTART_REQUIREMENT="xiaomi_allowed"
    OEM_AUTOSTART_BASELINE_CONFIRMED=1
}

restore_oem_autonomous_recovery_permission_after_clear() {
    local phase="$1"
    if [[ ! "$phase" =~ ^[a-z0-9-]+$ ]]; then
        echo "Internal OEM autostart restoration phase is unsafe: '$phase'." >&2
        return 2
    fi
    local normalized=""
    normalized="$(tr '[:upper:]' '[:lower:]' <<<"$DEVICE_MANUFACTURER" | xargs)"
    if [[ "$normalized" != "xiaomi" ]]; then
        return
    fi
    if ((OEM_AUTOSTART_BASELINE_CONFIRMED == 0)); then
        echo "Refusing to grant Xiaomi autostart without a confirmed pre-clear baseline." >&2
        return 1
    fi
    capture_bounded_exit_adb_shell \
        "xiaomi-autostart-$phase-before" \
        "$OUT_DIR/xiaomi-autostart-$phase-before.txt" \
        appops get "$PACKAGE_NAME" 10008
    sleep 1
    local attempt=0
    for attempt in 1 2 3; do
        capture_bounded_exit_adb_shell \
            "xiaomi-autostart-$phase-attempt-$attempt-restore" \
            "$OUT_DIR/xiaomi-autostart-$phase-attempt-$attempt-restore.txt" \
            appops set "$PACKAGE_NAME" 10008 allow
        sleep 1
        capture_bounded_exit_adb_shell \
            "xiaomi-autostart-$phase-attempt-$attempt-after" \
            "$OUT_DIR/xiaomi-autostart-$phase-attempt-$attempt-after.txt" \
            appops get "$PACKAGE_NAME" 10008
        if grep -Eq \
            '^MIUIOP\(10008\):[[:space:]]*allow([;[:space:]]|$)' \
            "$OUT_DIR/xiaomi-autostart-$phase-attempt-$attempt-after.txt"; then
            sleep 1
            capture_bounded_exit_adb_shell \
                "xiaomi-autostart-$phase-attempt-$attempt-stable" \
                "$OUT_DIR/xiaomi-autostart-$phase-attempt-$attempt-stable.txt" \
                appops get "$PACKAGE_NAME" 10008
            if grep -Eq \
                '^MIUIOP\(10008\):[[:space:]]*allow([;[:space:]]|$)' \
                "$OUT_DIR/xiaomi-autostart-$phase-attempt-$attempt-stable.txt"; then
                {
                    printf 'oem_autostart_restoration_phase=%s\n' "$phase"
                    printf 'oem_autostart_restoration_attempt=%s\n' "$attempt"
                    printf 'oem_autostart_restoration=passed\n'
                } >>"$OUT_DIR/oem-autonomous-recovery-permission.txt"
                return
            fi
        fi
    done
    echo "Xiaomi autonomous-recovery permission did not converge after $phase cleanup." >&2
    return 1
}

wait_for_freeze() {
    local allow_unfreeze="${1:-1}"
    if [[ "$allow_unfreeze" != "0" && "$allow_unfreeze" != "1" ]]; then
        echo "wait_for_freeze allow_unfreeze must be 0 or 1." >&2
        return 2
    fi
    local deadline=$((SECONDS + ARM_TIMEOUT_SECONDS))
    local candidate="$OUT_DIR/.freeze-candidate.json"
    while ((SECONDS < deadline)); do
        if read_private_json "$FREEZE_DEVICE_PATH" "$candidate" 2>/dev/null; then
            if json_boolean "$candidate" ok; then
                if json_string_equals "$candidate" freeze_phase frozen; then
                    mv "$candidate" "$OUT_DIR/freeze.json"
                    log "Old process published terminal native receipt behind its repository fence"
                    return
                fi
                if ! json_string_equals "$candidate" freeze_phase ready_for_quiesce &&
                    ! json_string_equals "$candidate" freeze_phase quiesced; then
                    cp "$candidate" "$OUT_DIR/freeze-invalid-phase.json"
                    echo "Old-process freeze evidence has an invalid phase." >&2
                    python3 -m json.tool "$candidate" >&2 || true
                    return 1
                fi
            else
                cp "$candidate" "$OUT_DIR/freeze-failure.json"
                echo "Old-process native scenario failed before freeze." >&2
                python3 -m json.tool "$candidate" >&2 || true
                return 1
            fi
        fi
        capture_single_package_pid_allow_absent "freeze-wait" || return $?
        local arm_pid="$PACKAGE_PID"
        if [[ -z "$arm_pid" ]]; then
            echo "Old-process native scenario exited before publishing freeze evidence." >&2
            return 1
        fi
        if ((allow_unfreeze)); then
            {
                printf '[%s] pid=%s ' "$(date +%H:%M:%S)" "$arm_pid"
                adb_shell am unfreeze "$PACKAGE_NAME"
            } >>"$OUT_DIR/arm-process-unfreeze.log" 2>&1 || true
        fi
        sleep 1
    done
    echo "Timed out waiting for old-process terminal receipt after ${ARM_TIMEOUT_SECONDS}s." >&2
    return 1
}

wait_for_quiesce_ready() {
    local deadline=$((SECONDS + ARM_TIMEOUT_SECONDS))
    local candidate="$OUT_DIR/.quiesce-ready-candidate.json"
    while ((SECONDS < deadline)); do
        if read_private_json "$FREEZE_DEVICE_PATH" "$candidate" 2>/dev/null; then
            if json_boolean "$candidate" ok; then
                if json_string_equals "$candidate" freeze_phase ready_for_quiesce; then
                    mv "$candidate" "$OUT_DIR/quiesce-ready.json"
                    log "Old process holds the repository fence and is ready for application-side wake isolation"
                    return
                fi
                cp "$candidate" "$OUT_DIR/quiesce-ready-invalid-phase.json"
                echo "Forced old-process evidence did not enter ready_for_quiesce." >&2
                python3 -m json.tool "$candidate" >&2 || true
                return 1
            fi
            cp "$candidate" "$OUT_DIR/freeze-failure.json"
            echo "Old-process native scenario failed before quiesce became ready." >&2
            python3 -m json.tool "$candidate" >&2 || true
            return 1
        fi
        capture_single_package_pid_allow_absent "quiesce-ready-wait" || return $?
        local arm_pid="$PACKAGE_PID"
        if [[ -z "$arm_pid" ]]; then
            echo "Old-process native scenario exited before quiesce became ready." >&2
            return 1
        fi
        {
            printf '[%s] pid=%s ' "$(date +%H:%M:%S)" "$arm_pid"
            adb_shell am unfreeze "$PACKAGE_NAME"
        } >>"$OUT_DIR/arm-process-unfreeze.log" 2>&1 || true
        sleep 1
    done
    echo "Timed out waiting for the responsive quiesce fence after ${ARM_TIMEOUT_SECONDS}s." >&2
    return 1
}

wait_for_quiesced() {
    local deadline=$((SECONDS + ARM_TIMEOUT_SECONDS))
    local candidate="$OUT_DIR/.quiesced-candidate.json"
    while ((SECONDS < deadline)); do
        if read_private_json "$FREEZE_DEVICE_PATH" "$candidate" 2>/dev/null; then
            if json_boolean "$candidate" ok; then
                if json_string_equals "$candidate" freeze_phase quiesced; then
                    mv "$candidate" "$OUT_DIR/quiesced.json"
                    log "Application-side wake isolation completed under the repository fence"
                    return
                fi
                if ! json_string_equals "$candidate" freeze_phase ready_for_quiesce; then
                    cp "$candidate" "$OUT_DIR/quiesced-invalid-phase.json"
                    echo "Forced old-process evidence did not enter quiesced." >&2
                    python3 -m json.tool "$candidate" >&2 || true
                    return 1
                fi
            else
                cp "$candidate" "$OUT_DIR/freeze-failure.json"
                echo "Old-process native scenario failed during application-side quiesce." >&2
                python3 -m json.tool "$candidate" >&2 || true
                return 1
            fi
        fi
        require_old_pid_unchanged "$OLD_PID"
        sleep 1
    done
    echo "Timed out waiting for application-side wake isolation after ${ARM_TIMEOUT_SECONDS}s." >&2
    return 1
}

require_pid_live_unstopped_snapshot() {
    local pid="$1"
    local destination="$2"
    local snapshot=""
    local state=""
    local uid_fields=""
    local uid_real=""
    local uid_effective=""
    local uid_saved=""
    local uid_filesystem=""
    local uid_extra=""
    local status=0
    if snapshot="$(
        adb_shell run-as "$PACKAGE_NAME" cat "/proc/$pid/status" 2>&1
    )"; then
        status=0
    else
        status=$?
    fi
    state="$(
        printf '%s\n' "$snapshot" |
            awk '$1 == "State:" {print $2; exit}' |
            tr -d '\r'
    )"
    state="${state:-missing}"
    uid_fields="$(
        printf '%s\n' "$snapshot" |
            awk '$1 == "Uid:" {print $2 " " $3 " " $4 " " $5; exit}' |
            tr -d '\r'
    )"
    read -r uid_real uid_effective uid_saved uid_filesystem uid_extra \
        <<<"$uid_fields"
    {
        printf 'observed_process_state=%s\n' "$state"
        printf 'expected_app_uid=%s\n' "$APP_UID"
        printf '%s\n' "$snapshot"
    } >"$destination"
    if ((status != 0)) || [[ "$state" == "missing" ]]; then
        echo "Old pid $pid was not readable at the kill boundary: state=$state" >&2
        return 1
    fi
    if [[ "$state" == "T" || "$state" == "t" ]]; then
        echo "Old pid $pid remained SIGSTOP-frozen at the kill boundary: state=$state" >&2
        return 1
    fi
    if [[ "$state" == "Z" || "$state" == "X" || "$state" == "x" ]]; then
        echo "Old pid $pid was not live at the kill boundary: state=$state" >&2
        return 1
    fi
    if [[ ! "$APP_UID" =~ ^[1-9][0-9]*$ ]] ||
        [[ "$uid_real" != "$APP_UID" ]] ||
        [[ "$uid_effective" != "$APP_UID" ]] ||
        [[ "$uid_saved" != "$APP_UID" ]] ||
        [[ "$uid_filesystem" != "$APP_UID" ]] ||
        [[ -n "$uid_extra" ]]; then
        echo "Old pid $pid is not owned exclusively by app uid $APP_UID at the kill boundary: " \
            "uid='$uid_fields'" >&2
        return 1
    fi
}

wait_for_pid_exit() {
    local pid="$1"
    local deadline=$((SECONDS + 20))
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "old-pid-exit-wait" || return $?
        local current="$PACKAGE_PID"
        if [[ -z "$current" || "$current" != "$pid" ]]; then
            return
        fi
        sleep 1
    done
    echo "Timed out waiting for old pid $pid to exit." >&2
    return 1
}

write_workmanager_redispatch_compatibility_unavailable() {
    local cutoff="$OUT_DIR/recovery-wait-cutoff.txt"
    local environment="$OUT_DIR/scheduler-environment-recovery-timeout.txt"
    local classification="$OUT_DIR/workmanager-redispatch-compatibility.txt"
    local temporary="$OUT_DIR/.workmanager-redispatch-compatibility.$$"

    if ((FORCE_WORKMANAGER_FALLBACK != 1)) ||
        [[ "$WAKE_EVIDENCE_MODE" != "$WORKMANAGER_WAKE_EVIDENCE_MODE" ]]; then
        echo "WorkManager redispatch compatibility is only valid for " \
            "--workmanager-fallback." >&2
        return 1
    fi

    if python3 - "$cutoff" "$environment" >"$temporary" <<'PY'
from pathlib import Path
import re
import sys

cutoff_path, environment_path = map(Path, sys.argv[1:])
try:
    cutoff_lines = cutoff_path.read_text(encoding="utf-8").splitlines()
    environment_lines = environment_path.read_text(encoding="utf-8").splitlines()
except OSError as error:
    print(f"WorkManager compatibility evidence is unreadable: {error}", file=sys.stderr)
    raise SystemExit(1)

expected_keys = (
    "schema",
    "wake_evidence_mode",
    "recovery_wait_cutoff_kind",
    "recovery_wait_cutoff_unix_ms",
    "recovery_wait_cutoff_observed_unix_ms",
    "old_lease_until_unix_ms",
    "recovery_wait_result",
    "recovery_wait_classification",
)
if len(cutoff_lines) != len(expected_keys):
    print("Autonomous-recovery cutoff is not the exact no-fresh-PID contract.", file=sys.stderr)
    raise SystemExit(1)

values = {}
for expected_key, line in zip(expected_keys, cutoff_lines, strict=True):
    if "=" not in line:
        print("Autonomous-recovery cutoff contains a malformed line.", file=sys.stderr)
        raise SystemExit(1)
    key, value = line.split("=", 1)
    if key != expected_key or not value:
        print("Autonomous-recovery cutoff fields are missing or out of order.", file=sys.stderr)
        raise SystemExit(1)
    values[key] = value

if values["schema"] != "netpilot.android-autonomous-recovery-cutoff.v1":
    print("Autonomous-recovery cutoff schema is unsupported.", file=sys.stderr)
    raise SystemExit(1)
if values["wake_evidence_mode"] != "workmanager_persistent":
    print("Autonomous-recovery cutoff is not WorkManager-only evidence.", file=sys.stderr)
    raise SystemExit(1)
if values["recovery_wait_result"] != "no_fresh_pid":
    print("A late or wrong-source PID cannot be an OEM compatibility result.", file=sys.stderr)
    raise SystemExit(1)
if values["recovery_wait_classification"] != "autonomous_recovery_missing":
    print("Autonomous recovery was not strictly classified as missing.", file=sys.stderr)
    raise SystemExit(1)

timestamp_keys = (
    "recovery_wait_cutoff_unix_ms",
    "recovery_wait_cutoff_observed_unix_ms",
    "old_lease_until_unix_ms",
)
if any(not re.fullmatch(r"[1-9][0-9]{12,}", values[key]) for key in timestamp_keys):
    print("Autonomous-recovery cutoff timestamps are invalid.", file=sys.stderr)
    raise SystemExit(1)
cutoff_unix_ms = int(values["recovery_wait_cutoff_unix_ms"])
observed_unix_ms = int(values["recovery_wait_cutoff_observed_unix_ms"])
lease_unix_ms = int(values["old_lease_until_unix_ms"])
if observed_unix_ms < cutoff_unix_ms or cutoff_unix_ms > lease_unix_ms:
    print("Autonomous-recovery cutoff was not observed within the old lease.", file=sys.stderr)
    raise SystemExit(1)
cutoff_kind = values["recovery_wait_cutoff_kind"]
if cutoff_kind == "old_lease_deadline":
    if cutoff_unix_ms != lease_unix_ms:
        print("Old-lease cutoff does not equal the old lease deadline.", file=sys.stderr)
        raise SystemExit(1)
elif cutoff_kind == "configured_timeout":
    if cutoff_unix_ms >= lease_unix_ms:
        print("Configured timeout did not precede the old lease deadline.", file=sys.stderr)
        raise SystemExit(1)
else:
    print("Autonomous-recovery cutoff kind is unsupported.", file=sys.stderr)
    raise SystemExit(1)

if not environment_lines or environment_lines[0] != "scheduler_environment=ready":
    print("Scheduler environment was not strictly classified as ready.", file=sys.stderr)
    raise SystemExit(1)
warnings = environment_lines[1:]
if (
    any(
        not line.startswith("scheduler_environment_warning=")
        or line == "scheduler_environment_warning="
        for line in warnings
    )
    or len(warnings) != len(set(warnings))
):
    print("Scheduler environment ready evidence is malformed.", file=sys.stderr)
    raise SystemExit(1)

print("schema=netpilot.android-workmanager-redispatch-compatibility.v1")
print("android_workmanager_redispatch_compatibility=oem_redispatch_unavailable")
print("android_workmanager_redispatch_product_gate=not_failed")
PY
    then
        mv -f -- "$temporary" "$classification"
        return 0
    fi
    rm -f -- "$temporary"
    return 1
}

wait_for_new_pid() {
    local old_pid="$1"
    local deadline=$((SECONDS + RECOVERY_TIMEOUT_SECONDS))
    local started_at=$SECONDS
    local captured_20s=0
    local captured_40s=0
    local old_lease_until_unix_ms=""
    local recovery_wait_cutoff_unix_ms=""
    local recovery_wait_cutoff_kind="configured_timeout"
    if [[ "$WAKE_EVIDENCE_MODE" != "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]; then
        old_lease_until_unix_ms="$(
            json_integer "$OUT_DIR/freeze.json" old_lease_until_unix_ms
        )" || {
            echo "Cannot determine the old claim lease deadline for autonomous recovery." >&2
            return 2
        }
        if [[ ! "$KILL_REQUESTED_UNIX_MS" =~ ^[1-9][0-9]{12,}$ ]]; then
            echo "Cannot determine the process-kill timestamp for autonomous recovery." >&2
            return 2
        fi
        local configured_cutoff_unix_ms
        configured_cutoff_unix_ms=$((
            KILL_REQUESTED_UNIX_MS + RECOVERY_TIMEOUT_SECONDS * 1000
        ))
        recovery_wait_cutoff_unix_ms="$configured_cutoff_unix_ms"
        if ((old_lease_until_unix_ms <= configured_cutoff_unix_ms)); then
            recovery_wait_cutoff_unix_ms="$old_lease_until_unix_ms"
            recovery_wait_cutoff_kind="old_lease_deadline"
        fi
    fi
    local late_pid=""
    local cutoff_host_deadline_initialized=0
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "new-pid-wait" || return $?
        local current="$PACKAGE_PID"
        if [[ "$current" == "$old_pid" ]]; then
            echo "Killed process pid=$old_pid reappeared without a fresh process identity." >&2
            return 1
        fi
        local observed_device_unix_ms=""
        if [[ "$WAKE_EVIDENCE_MODE" != "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]; then
            if [[ -n "$current" ]] || ((cutoff_host_deadline_initialized == 0)); then
                observed_device_unix_ms="$(device_unix_ms)" || return $?
                if ((observed_device_unix_ms >= recovery_wait_cutoff_unix_ms)); then
                    late_pid="$current"
                    break
                fi
            fi
            if ((cutoff_host_deadline_initialized == 0)); then
                local remaining_cutoff_ms=$((
                    recovery_wait_cutoff_unix_ms - observed_device_unix_ms
                ))
                local remaining_cutoff_seconds=$((
                    (remaining_cutoff_ms + 999) / 1000
                ))
                local cutoff_host_deadline=$((SECONDS + remaining_cutoff_seconds))
                if ((cutoff_host_deadline < deadline)); then
                    deadline="$cutoff_host_deadline"
                fi
                cutoff_host_deadline_initialized=1
            fi
        fi
        if [[ -n "$current" ]]; then
            NEW_PID="$current"
            if [[ -n "$observed_device_unix_ms" ]]; then
                NEW_PID_OBSERVED_UNIX_MS="$observed_device_unix_ms"
            else
                NEW_PID_OBSERVED_UNIX_MS="$(device_unix_ms)"
            fi
            log "OS persistent recovery created fresh pid=$NEW_PID without a debug probe"
            return
        fi
        local elapsed=$((SECONDS - started_at))
        if ((elapsed >= 20 && captured_20s == 0)); then
            capture_recovery_wait_checkpoint 20 || return $?
            captured_20s=1
        fi
        if ((elapsed >= 40 && captured_40s == 0)); then
            capture_recovery_wait_checkpoint 40 || return $?
            captured_40s=1
        fi
        sleep 0.2
    done
    if [[ "$WAKE_EVIDENCE_MODE" == "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]; then
        capture_recovery_wait_checkpoint "$RECOVERY_TIMEOUT_SECONDS" || return $?
        local final_prefix="$OUT_DIR/recovery-wait-${RECOVERY_TIMEOUT_SECONDS}s"
        cp -- "$final_prefix-services.txt" \
            "$OUT_DIR/recovery-wait-final-services.txt"
        cp -- "$final_prefix-package.txt" \
            "$OUT_DIR/recovery-wait-final-package.txt"
        cp -- "$final_prefix-thermal.txt" \
            "$OUT_DIR/recovery-wait-final-thermal.txt"
        cp -- "$final_prefix-jobscheduler.txt" \
            "$OUT_DIR/recovery-wait-final-jobscheduler.txt"
        capture_scheduler_environment "recovery-timeout" || return $?
        require_scheduler_environment_ready "recovery-timeout" || return $?
        freeze_continuous_process_evidence
        local minimum_absence_ms=$((RECOVERY_TIMEOUT_SECONDS * 1000 - 5000))
        if ((minimum_absence_ms < STICKY_COMPATIBILITY_MINIMUM_ABSENCE_MS)); then
            minimum_absence_ms="$STICKY_COMPATIBILITY_MINIMUM_ABSENCE_MS"
        fi
        if PYTHONDONTWRITEBYTECODE=1 python3 \
            "$STICKY_REDELIVERY_COMPATIBILITY_CONTRACT" \
            --evidence-dir "$OUT_DIR" \
            --package "$PACKAGE_NAME" \
            --old-pid "$old_pid" \
            --minimum-absence-ms "$minimum_absence_ms" \
            --device-api "$device_api" \
            >"$OUT_DIR/sticky-redelivery-compatibility.txt"; then
            log "Android did not redeliver START_STICKY within the compatibility window"
            echo "Timed out waiting for an autonomous recovery PID after " \
                "${RECOVERY_TIMEOUT_SECONDS}s; strict evidence classified this as an " \
                "optional OEM redelivery limitation." >&2
            return 75
        fi
        echo "START_STICKY timed out, but the evidence did not satisfy the strict " \
            "OEM-redelivery compatibility classification." >&2
        return 1
    fi
    local cutoff_observed_unix_ms
    cutoff_observed_unix_ms="$(device_unix_ms)" || return $?
    {
        printf 'schema=netpilot.android-autonomous-recovery-cutoff.v1\n'
        printf 'wake_evidence_mode=%s\n' "$WAKE_EVIDENCE_MODE"
        printf 'recovery_wait_cutoff_kind=%s\n' "$recovery_wait_cutoff_kind"
        printf 'recovery_wait_cutoff_unix_ms=%s\n' "$recovery_wait_cutoff_unix_ms"
        printf 'recovery_wait_cutoff_observed_unix_ms=%s\n' \
            "$cutoff_observed_unix_ms"
        printf 'old_lease_until_unix_ms=%s\n' "$old_lease_until_unix_ms"
        if [[ -n "$late_pid" ]]; then
            printf 'recovery_wait_result=late_fresh_pid\n'
            printf 'recovery_wait_late_pid=%s\n' "$late_pid"
        else
            printf 'recovery_wait_result=no_fresh_pid\n'
        fi
    } >"$OUT_DIR/recovery-wait-cutoff.txt"
    local environment_capture_status=0
    capture_scheduler_environment "recovery-timeout" || environment_capture_status=$?
    if ((environment_capture_status != 0)); then
        if ((environment_capture_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
            printf 'recovery_wait_classification=device_transport_unavailable\n' \
                >>"$OUT_DIR/recovery-wait-cutoff.txt"
        else
            printf 'recovery_wait_classification=evidence_invalid\n' \
                >>"$OUT_DIR/recovery-wait-cutoff.txt"
        fi
        if ((environment_capture_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
            return "$environment_capture_status"
        fi
        echo "Could not capture the Android scheduler environment at the autonomous " \
            "recovery cutoff; refusing to classify incomplete evidence as a product timeout." >&2
        return "$environment_capture_status"
    fi
    local environment_validation_status=0
    require_scheduler_environment_ready "recovery-timeout" || \
        environment_validation_status=$?
    case "$environment_validation_status" in
        0)
            printf 'recovery_wait_classification=autonomous_recovery_missing\n' \
                >>"$OUT_DIR/recovery-wait-cutoff.txt"
            ;;
        1)
            printf 'recovery_wait_classification=environment_blocked\n' \
                >>"$OUT_DIR/recovery-wait-cutoff.txt"
            echo "Autonomous recovery timed out while Android reported a thermal environment block; " \
                "this run remains failed and is classified separately from an application invariant." >&2
            return 1
            ;;
        2)
            printf 'recovery_wait_classification=evidence_invalid\n' \
                >>"$OUT_DIR/recovery-wait-cutoff.txt"
            echo "Autonomous recovery reached its cutoff with incomplete or malformed " \
                "scheduler environment evidence." >&2
            return 2
            ;;
        *)
            printf 'recovery_wait_classification=evidence_invalid\n' \
                >>"$OUT_DIR/recovery-wait-cutoff.txt"
            return "$environment_validation_status"
            ;;
    esac
    if [[ -n "$late_pid" ]]; then
        echo "Fresh pid=$late_pid was first observed at or after the autonomous recovery " \
            "cutoff and cannot satisfy the pre-expiry contract." >&2
    elif [[ "$recovery_wait_cutoff_kind" == "old_lease_deadline" ]]; then
        echo "Timed out waiting for an autonomous recovery PID before the old claim lease " \
            "deadline." >&2
    else
        echo "Timed out waiting for an autonomous recovery PID after " \
            "${RECOVERY_TIMEOUT_SECONDS}s." >&2
    fi
    if ((FORCE_WORKMANAGER_FALLBACK)) &&
        [[ "$WAKE_EVIDENCE_MODE" == "$WORKMANAGER_WAKE_EVIDENCE_MODE" ]] &&
        [[ -z "$late_pid" ]]; then
        if ! write_workmanager_redispatch_compatibility_unavailable; then
            echo "WorkManager recovery was missing, but its cutoff evidence did not " \
                "satisfy the strict OEM compatibility contract." >&2
            return 1
        fi
        log "Android did not redispatch the persisted WorkManager request within the cutoff"
        echo "Strict WorkManager-only evidence classified this as an optional OEM " \
            "redispatch limitation." >&2
        return "$WORKMANAGER_COMPATIBILITY_EXIT_STATUS"
    fi
    return 1
}

wait_for_sticky_recovery_process_start() {
    local expected_pid="$1"
    local deadline=$((SECONDS + 10))
    local candidate="$OUT_DIR/.sticky-recovery-process-start-candidate.txt"
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "sticky-process-attribution" || return $?
        local current="$PACKAGE_PID"
        if [[ "$current" != "$expected_pid" ]]; then
            echo "Service hosting-source proof requires pid=$expected_pid, got '${current:-absent}'." >&2
            return 1
        fi
        adb_device logcat -d -v threadtime ActivityManager:I '*:S' \
            >"$candidate" 2>&1 || true
        if python3 - "$candidate" "$expected_pid" "$PACKAGE_NAME" <<'PY'
from pathlib import Path
import re
import sys

source, expected_pid, package = sys.argv[1:]
lines = Path(source).read_text(encoding="utf-8", errors="replace").splitlines()

start = re.compile(
    rf"\bActivityManager\b.*\bStart proc\s+{int(expected_pid)}:"
    rf"{re.escape(package)}(?:/|:)\S*"
)
matches = [line for line in lines if start.search(line)]
if not matches:
    raise SystemExit(1)
if len(matches) != 1:
    print(
        f"expected one ActivityManager start source for pid={expected_pid}, got {len(matches)}",
        file=sys.stderr,
    )
    raise SystemExit(2)
hosting = re.search(r"\bfor service\s+\{(?P<component>[^}\s]+)\}", matches[0])
if hosting is None:
    print("new PID hosting source is not a parseable Service component", file=sys.stderr)
    raise SystemExit(2)
component = hosting.group("component")
component_package, separator, class_name = component.partition("/")
if not separator:
    print("new PID hosting source has no component class", file=sys.stderr)
    raise SystemExit(2)
if class_name.startswith("."):
    class_name = component_package + class_name
elif "." not in class_name:
    class_name = f"{component_package}.{class_name}"
normalized = f"{component_package}/{class_name}"
expected = f"{package}/{package}.NetpilotVpnService"
forbidden = {
    f"{package}/androidx.work.impl.background.systemjob.SystemJobService",
    f"{package}/{package}.AndroidPlatformDurableRecoveryDeadlineJobServiceA",
    f"{package}/{package}.AndroidPlatformDurableRecoveryDeadlineJobServiceB",
}
if normalized in forbidden:
    print("new PID was created by Worker/direct-deadline JobService", file=sys.stderr)
    raise SystemExit(2)
if normalized != expected:
    print(f"new PID hosting source is not NetpilotVpnService: {normalized}", file=sys.stderr)
    raise SystemExit(2)
print("android_sticky_recovery_process_start=passed")
PY
        then
            mv "$candidate" "$OUT_DIR/process-start-after-new-pid.txt"
            log "ActivityManager attributed fresh pid=$expected_pid to NetpilotVpnService"
            return
        else
            local status=$?
            if ((status != 1)); then
                cp "$candidate" "$OUT_DIR/process-start-invalid.txt"
                return "$status"
            fi
        fi
        sleep 0.2
    done
    echo "Timed out waiting for the fresh PID ActivityManager hosting source." >&2
    return 1
}

wait_for_sticky_recovery_attribution() {
    local expected_pid="$1"
    local deadline=$((SECONDS + RECOVERY_TIMEOUT_SECONDS))
    local candidate="$OUT_DIR/.sticky-recovery-logcat-candidate.txt"
    local selected="$OUT_DIR/.sticky-recovery-selected.json"
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "sticky-callback-attribution" || return $?
        local current="$PACKAGE_PID"
        if [[ "$current" != "$expected_pid" ]]; then
            echo "START_STICKY recovery attribution requires pid=$expected_pid, " \
                "got '${current:-absent}'." >&2
            return 1
        fi
        adb_device logcat -d -v threadtime NetpilotVpnService:I '*:S' \
            >"$candidate" 2>&1 || true
        if python3 - \
            "$candidate" "$selected" "$expected_pid" "$KILL_REQUESTED_UNIX_MS" <<'PY'
import json
from pathlib import Path
import re
import sys

source, destination, expected_pid, killed = sys.argv[1:]
expected_pid = int(expected_pid)
killed = int(killed)
pattern = re.compile(
    r"netpilot_verified_service_start schema=1 "
    r"pid=(?P<pid>\d+) start_id=(?P<start_id>\d+) flags=(?P<flags>\d+) "
    r"redelivered=(?P<redelivered>true|false) retry=(?P<retry>true|false) "
    r"kind=(?P<kind>durable_dispatch|durable_recovery|notification_stop|sticky_recovery) "
    r"ordinal=(?P<ordinal>\d+) recorded_unix_ms=(?P<recorded>\d+)\s*$"
)
matches = []
for line in Path(source).read_text(encoding="utf-8", errors="replace").splitlines():
    match = pattern.search(line)
    if match is None:
        continue
    value = {
        key: int(match.group(key))
        for key in ("pid", "start_id", "flags", "ordinal", "recorded")
    }
    value["kind"] = match.group("kind")
    value["redelivered"] = match.group("redelivered") == "true"
    value["retry"] = match.group("retry") == "true"
    if (
        value["pid"] == expected_pid
        and value["start_id"] > 0
        and value["flags"] == 0
        and not value["redelivered"]
        and not value["retry"]
        and value["kind"] == "sticky_recovery"
        and value["ordinal"] > 0
        and value["recorded"] >= killed
    ):
        matches.append(value)
if not matches:
    raise SystemExit(1)
selected = min(matches, key=lambda value: (value["recorded"], value["ordinal"]))
Path(destination).write_text(json.dumps(selected, sort_keys=True) + "\n", encoding="utf-8")
PY
        then
            mv "$candidate" "$OUT_DIR/sticky-recovery-before-first-probe.log"
            STICKY_RECOVERY_RECORDED_UNIX_MS="$(
                json_integer "$selected" recorded
            )"
            STICKY_RECOVERY_START_ID="$(json_integer "$selected" start_id)"
            STICKY_RECOVERY_FRAMEWORK_FLAGS="$(
                json_nonnegative_integer "$selected" flags
            )"
            STICKY_RECOVERY_KIND="$(
                python3 - "$selected" <<'PY'
import json
from pathlib import Path
import sys
print(json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))["kind"])
PY
            )"
            STICKY_RECOVERY_ATTRIBUTION_OBSERVED_UNIX_MS="$(device_unix_ms)"
            mv "$selected" "$OUT_DIR/sticky-recovery-attribution.json"
            VERIFIED_WAKE_SOURCE="android_start_sticky"
            log "Fresh pid=$expected_pid received a verified START_STICKY Authority callback"
            return
        fi
        sleep 0.2
    done
    echo "Timed out waiting for verified START_STICKY recovery before the first probe." >&2
    return 1
}

wait_for_workmanager_process_start() {
    local expected_pid="$1"
    local deadline=$((SECONDS + 10))
    local candidate="$OUT_DIR/.workmanager-process-start-candidate.txt"
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "workmanager-process-attribution" || return $?
        local current="$PACKAGE_PID"
        if [[ "$current" != "$expected_pid" ]]; then
            echo "WorkManager hosting-source proof requires pid=$expected_pid, " \
                "got '${current:-absent}'." >&2
            return 1
        fi
        adb_device logcat -d -v threadtime \
            ActivityManager:I WM-SystemJobService:D '*:S' \
            >"$candidate" 2>&1 || true
        if python3 - \
            "$candidate" "$OUT_DIR/freeze.json" "$expected_pid" "$PACKAGE_NAME" <<'PY'
import json
from pathlib import Path
import re
import sys

source, frozen_path, expected_pid, package = sys.argv[1:]
expected_pid = int(expected_pid)
lines = Path(source).read_text(encoding="utf-8", errors="replace").splitlines()
frozen = json.loads(Path(frozen_path).read_text(encoding="utf-8"))
infos = frozen.get("workmanager", {}).get("exact_effect_work_infos", [])
if not isinstance(infos, list) or len(infos) != 1 or not isinstance(infos[0], dict):
    raise SystemExit(2)
work_uuid = infos[0].get("uuid")
generation = infos[0].get("generation")
if not isinstance(work_uuid, str) or not isinstance(generation, int):
    raise SystemExit(2)

start = re.compile(
    rf"\bActivityManager\b.*\bStart proc\s+{expected_pid}:"
    rf"{re.escape(package)}(?:/|:)\S*"
)
start_indexes = [index for index, line in enumerate(lines) if start.search(line)]
if not start_indexes:
    raise SystemExit(1)
if len(start_indexes) != 1:
    raise SystemExit(
        f"expected one ActivityManager start source for pid={expected_pid}, "
        f"got {len(start_indexes)}"
    )
start_line = lines[start_indexes[0]]
hosting = re.search(r"\bfor service\s+\{(?P<component>[^}\s]+)\}", start_line)
expected_component = (
    f"{package}/androidx.work.impl.background.systemjob.SystemJobService"
)
if hosting is None or hosting.group("component") != expected_component:
    raise SystemExit(
        "new WorkManager PID hosting source is not SystemJobService: "
        + (hosting.group("component") if hosting is not None else "unparseable")
    )
callback = re.compile(
    rf"\s{expected_pid}\s+\d+\s+\w\s+WM-SystemJobService:\s+"
    rf"onStartJob for WorkGenerationalId\(workSpecId={re.escape(work_uuid)}, "
    rf"generation={generation}\)"
)
callback_indexes = [
    index for index, line in enumerate(lines) if callback.search(line)
]
if not callback_indexes:
    raise SystemExit(1)
if min(callback_indexes) <= start_indexes[0]:
    raise SystemExit("frozen WorkSpec callback did not follow the new-PID process start")
print("android_workmanager_process_start=passed")
print(f"android_workmanager_process_start_work_uuid={work_uuid}")
print(f"android_workmanager_process_start_generation={generation}")
PY
        then
            mv "$candidate" "$OUT_DIR/process-start-after-new-pid.txt"
            WORKMANAGER_SYSTEM_JOB_ATTRIBUTION_OBSERVED_UNIX_MS="$(device_unix_ms)"
            log "ActivityManager and SystemJobService attributed fresh pid=$expected_pid to the frozen WorkSpec"
            return
        else
            local status=$?
            if ((status != 1)); then
                cp "$candidate" "$OUT_DIR/process-start-invalid.txt"
                return "$status"
            fi
        fi
        sleep 0.2
    done
    echo "Timed out waiting for frozen WorkSpec SystemJobService attribution." >&2
    return 1
}

wait_for_workmanager_attribution() {
    local expected_pid="$1"
    local deadline=$((SECONDS + RECOVERY_TIMEOUT_SECONDS))
    local candidate="$OUT_DIR/.worker-invocations-candidate.json"
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "workmanager-worker-attribution" || return $?
        local current="$PACKAGE_PID"
        if [[ "$current" != "$expected_pid" ]]; then
            echo "WorkManager attribution requires existing pid=$expected_pid, got '${current:-absent}'." >&2
            return 1
        fi
        if read_private_json "$WORKER_INVOCATIONS_DEVICE_PATH" "$candidate" 2>/dev/null && \
            python3 - "$candidate" "$OUT_DIR/freeze.json" "$expected_pid" <<'PY'
import json
from pathlib import Path
import sys

invocations = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
frozen = json.loads(Path(sys.argv[2]).read_text(encoding="utf-8"))
expected_pid = int(sys.argv[3])
if invocations.get("schema_version") != 1:
    raise SystemExit(1)
values = invocations.get("invocations")
if not isinstance(values, list):
    raise SystemExit(1)
workmanager = frozen.get("workmanager")
if not isinstance(workmanager, dict):
    raise SystemExit(1)
exact = workmanager.get("exact_effect_work_infos")
if not isinstance(exact, list) or len(exact) != 1:
    raise SystemExit(1)
old_uuid = exact[0].get("uuid")
effect_id = workmanager.get("effect_id")
old_attempt = frozen.get("old_attempt")

def matches(value, *, attempt, uuid=None, exclude_uuid=None):
    if not isinstance(value, dict) or value.get("pid") != expected_pid:
        return False
    work_uuid = value.get("work_uuid")
    if uuid is not None and work_uuid != uuid:
        return False
    if exclude_uuid is not None and work_uuid == exclude_uuid:
        return False
    target = value.get("target")
    return (
        isinstance(target, dict)
        and target.get("scope") == "exact_effect"
        and target.get("effect_id") == effect_id
        and target.get("next_attempt") == attempt
    )

replacement_invoked = any(
    matches(value, attempt=old_attempt + 1, exclude_uuid=old_uuid) for value in values
)
raise SystemExit(0 if replacement_invoked else 1)
PY
        then
            mv "$candidate" "$OUT_DIR/worker-invocations-before-first-probe.json"
            WORKER_ATTRIBUTION_OBSERVED_UNIX_MS="$(device_unix_ms)"
            VERIFIED_WAKE_SOURCE="os_persistent_recovery"
            log "New PID invoked the attempt+1 replacement Worker"
            return
        fi
        sleep 1
    done
    echo "Timed out waiting for WorkManager Worker attribution before the first probe." >&2
    if [[ -f "$candidate" ]]; then
        python3 -m json.tool "$candidate" >&2 || true
    fi
    return 1
}

wait_for_deadline_attribution() {
    local expected_pid="$1"
    local deadline=$((SECONDS + RECOVERY_TIMEOUT_SECONDS))
    local candidate="$OUT_DIR/.deadline-invocations-candidate.json"
    local selected_time="$OUT_DIR/.deadline-invocation-time"
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "deadline-callback-attribution" || return $?
        local current="$PACKAGE_PID"
        if [[ "$current" != "$expected_pid" ]]; then
            echo "Deadline attribution requires existing pid=$expected_pid, got '${current:-absent}'." >&2
            return 1
        fi
        if read_private_json "$WORKER_INVOCATIONS_DEVICE_PATH" "$candidate" 2>/dev/null && \
            python3 - "$candidate" "$expected_pid" "$KILL_REQUESTED_UNIX_MS" >"$selected_time" <<'PY'
import json
from pathlib import Path
import re
import sys

document = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
expected_pid = int(sys.argv[2])
kill_requested = int(sys.argv[3])
if document.get("schema_version") != 1:
    raise SystemExit(1)
values = document.get("deadline_invocations")
if not isinstance(values, list):
    raise SystemExit(1)
slots = {1313865985: "a", 1313865986: "b"}
token = re.compile(
    r"[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-"
    r"[89ab][0-9a-f]{3}-[0-9a-f]{12}\Z"
)
matches = []
for value in values:
    if not isinstance(value, dict):
        continue
    job_id = value.get("job_id")
    recorded = value.get("recorded_unix_ms")
    if (
        value.get("pid") == expected_pid
        and isinstance(recorded, int)
        and not isinstance(recorded, bool)
        and recorded >= kill_requested
        and slots.get(job_id) == value.get("slot")
        and isinstance(value.get("token"), str)
        and token.fullmatch(value["token"]) is not None
        and isinstance(value.get("ordinal"), int)
        and not isinstance(value.get("ordinal"), bool)
        and value["ordinal"] > 0
        and value.get("rearm_confirmed") is True
    ):
        matches.append(recorded)
if not matches:
    raise SystemExit(1)
print(min(matches))
PY
        then
            mv "$candidate" "$OUT_DIR/deadline-invocations-before-workmanager.json"
            DEADLINE_INVOCATION_RECORDED_UNIX_MS="$(cat "$selected_time")"
            DEADLINE_ATTRIBUTION_OBSERVED_UNIX_MS="$(device_unix_ms)"
            VERIFIED_WAKE_SOURCE="direct_deadline_jobscheduler"
            log "Direct deadline JobService invocation attributed to fresh pid=$expected_pid"
            return
        fi
        sleep 1
    done
    echo "Timed out waiting for direct deadline JobService attribution." >&2
    if [[ -f "$candidate" ]]; then
        python3 -m json.tool "$candidate" >&2 || true
    fi
    return 1
}

wait_for_deadline_process_start() {
    local expected_pid="$1"
    local deadline=$((SECONDS + 10))
    local candidate="$OUT_DIR/.deadline-process-start-candidate.txt"
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "deadline-process-attribution" || return $?
        local current="$PACKAGE_PID"
        if [[ "$current" != "$expected_pid" ]]; then
            echo "Deadline process attribution requires existing pid=$expected_pid, " \
                "got '${current:-absent}'." >&2
            return 1
        fi
        adb_device logcat -d -v threadtime ActivityManager:I '*:S' \
            >"$candidate" 2>&1 || true
        if python3 - "$candidate" "$expected_pid" "$PACKAGE_NAME" <<'PY'
from pathlib import Path
import re
import sys

source, expected_pid, package = sys.argv[1:]
expected_pid = int(expected_pid)
lines = Path(source).read_text(encoding="utf-8", errors="replace").splitlines()

def invalid(message):
    print(message, file=sys.stderr)
    raise SystemExit(2)

start = re.compile(
    rf"\bActivityManager\b.*\bStart proc\s+{expected_pid}:"
    rf"{re.escape(package)}(?:/|:)\S*.*\bfor service\s+"
    r"\{(?P<component>[^}\s]+)\}"
)
components = [match.group("component") for line in lines if (match := start.search(line))]
if not components:
    raise SystemExit(1)
if len(components) != 1:
    invalid(
        f"direct deadline isolation expected one process start for pid={expected_pid}, "
        f"got {len(components)}"
    )
raw_component = components[0]
try:
    component_package, class_name = raw_component.split("/", 1)
except ValueError as error:
    invalid(f"direct deadline process start has malformed component: {raw_component}")
if class_name.startswith("."):
    class_name = component_package + class_name
elif "." not in class_name:
    class_name = f"{component_package}.{class_name}"
normalized = f"{component_package}/{class_name}"
allowed = {
    f"{package}/{package}.AndroidPlatformDurableRecoveryDeadlineJobServiceA",
    f"{package}/{package}.AndroidPlatformDurableRecoveryDeadlineJobServiceB",
}
if normalized not in allowed:
    invalid(
        "direct deadline isolation was bypassed; fresh process hosting source is "
        + normalized
    )
print("android_direct_deadline_process_start=passed")
print(f"android_direct_deadline_process_start_component={normalized}")
PY
        then
            mv "$candidate" "$OUT_DIR/process-start-after-new-pid.txt"
            log "ActivityManager attributed fresh pid=$expected_pid to a direct deadline JobService"
            return
        else
            local status=$?
            if ((status != 1)); then
                cp "$candidate" "$OUT_DIR/process-start-invalid.txt"
                return "$status"
            fi
        fi
        sleep 0.2
    done
    echo "Timed out waiting for direct deadline ActivityManager process attribution." >&2
    return 1
}

wait_for_recovery() {
    local expected_pid="$1"
    local deadline=$((SECONDS + RECOVERY_TIMEOUT_SECONDS))
    local attempt=0
    local candidate="$OUT_DIR/.recovery-candidate.json"
    while ((SECONDS < deadline)); do
        capture_single_package_pid_allow_absent "terminal-recovery-probe" || return $?
        local current="$PACKAGE_PID"
        if [[ "$current" != "$expected_pid" ]]; then
            echo "Read-only probe requires existing pid=$expected_pid, got '${current:-absent}'." >&2
            return 1
        fi
        attempt=$((attempt + 1))
        if ((attempt == 1)); then
            FIRST_PROBE_BROADCAST_UNIX_MS="$(device_unix_ms)"
        fi
        PROBE_BROADCAST_COUNT=$attempt
        write_process_observation
        broadcast_action "$PROBE_ACTION" "$OUT_DIR/recovery-broadcast-$attempt.log"
        capture_single_package_pid_allow_absent "terminal-recovery-post-probe" || return $?
        current="$PACKAGE_PID"
        if [[ "$current" != "$expected_pid" ]]; then
            echo "Read-only probe changed recovery process: $expected_pid -> '${current:-absent}'." >&2
            return 1
        fi
        if read_private_json "$PROBE_DEVICE_PATH" "$candidate" 2>/dev/null; then
            if json_boolean "$candidate" ok; then
                local evidence_pid
                evidence_pid="$(json_integer "$candidate" new_pid)"
                if [[ "$evidence_pid" != "$expected_pid" ]]; then
                    echo "Recovery evidence changed pid: expected $expected_pid, got $evidence_pid." >&2
                    return 1
                fi
                mv "$candidate" "$OUT_DIR/recovery.json"
                log "Fresh process published terminal cold-recovery evidence; verifying timing contract"
                return
            fi
            cp "$candidate" "$OUT_DIR/recovery-last-pending.json"
        fi
        sleep 1
    done
    echo "Timed out waiting for native cold recovery after ${RECOVERY_TIMEOUT_SECONDS}s." >&2
    if [[ -f "$OUT_DIR/recovery-last-pending.json" ]]; then
        python3 -m json.tool "$OUT_DIR/recovery-last-pending.json" >&2 || true
    fi
    return 1
}

collect_device_state() {
    if [[ -z "$ADB_SERIAL" ]]; then
        return
    fi
    capture_bounded_exit_adb_device \
        "device-state-collection" \
        "$OUT_DIR/adb-devices.txt" \
        devices -l || return $?
    capture_bounded_exit_adb_shell \
        "device-state-collection" \
        "$OUT_DIR/services.txt" \
        dumpsys activity services "$PACKAGE_NAME" || return $?
    if [[ -n "$APP_UID" ]]; then
        capture_bounded_exit_jobscheduler \
            "device-state-collection" \
            "$OUT_DIR/jobscheduler-final.txt" || return $?
    fi
    capture_bounded_exit_adb_device \
        "device-state-collection" \
        "$OUT_DIR/logcat.txt" \
        logcat -d -v threadtime || return $?
    capture_bounded_exit_adb_device \
        "device-state-collection" \
        "$OUT_DIR/activity-launch.log" \
        logcat -d -v threadtime ActivityTaskManager:I '*:S' || return $?
}

kill_old_process_if_needed() {
    if [[ -z "$OLD_PID" ]] || ((OLD_PROCESS_KILLED)); then
        return
    fi
    local current=""
    local status=0
    current="$(
        bounded_exit_adb_shell pidof "$PACKAGE_NAME" 2>/dev/null |
            tr -d '\r'
    )" || status=$?
    if ((status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_device_transport_failure "exit-old-pid-cleanup"
        return "$status"
    fi
    if ((status != 0 && status != 1)); then
        echo "Could not inspect the old NetPilot process during bounded cleanup: status=$status" >&2
        return "$status"
    fi
    if [[ "$current" == "$OLD_PID" ]]; then
        bounded_exit_adb_shell am force-stop "$PACKAGE_NAME" \
            >/dev/null 2>&1 || status=$?
        if ((status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
            record_device_transport_failure "exit-old-pid-cleanup"
            return "$status"
        fi
        ((status == 0)) || return "$status"
    fi
    OLD_PROCESS_KILLED=1
}

cleanup_service() {
    if ((KEEP_RUNNING)) || ((PACKAGE_INSTALLED == 0)); then
        return
    fi
    local cleanup_status=0
    local command_status=0
    capture_bounded_exit_adb_shell \
        "cleanup-broadcast" \
        "$OUT_DIR/cleanup-broadcast.log" \
        am broadcast -W -a "$CLEANUP_ACTION" -n "$RECEIVER_COMPONENT" || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    command_status=0
    capture_bounded_exit_adb_shell \
        "cleanup-force-stop-test" \
        "$OUT_DIR/cleanup-force-stop-test.log" \
        am force-stop "$TEST_PACKAGE_NAME" || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    command_status=0
    capture_bounded_exit_adb_shell \
        "cleanup-force-stop-app" \
        "$OUT_DIR/cleanup-force-stop-app.log" \
        am force-stop "$PACKAGE_NAME" || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    command_status=0
    capture_bounded_exit_adb_shell \
        "cleanup-pm-clear-app" \
        "$OUT_DIR/cleanup-pm-clear-app.log" \
        pm clear "$PACKAGE_NAME" || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    command_status=0
    capture_bounded_exit_adb_shell \
        "cleanup-pm-clear-test" \
        "$OUT_DIR/cleanup-pm-clear-test.log" \
        pm clear "$TEST_PACKAGE_NAME" || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    grep -qxF "Success" "$OUT_DIR/cleanup-pm-clear-app.log" || cleanup_status=1
    grep -qxF "Success" "$OUT_DIR/cleanup-pm-clear-test.log" || cleanup_status=1
    command_status=0
    capture_bounded_exit_adb_shell \
        "cleanup-vpn-appop-set" \
        "$OUT_DIR/cleanup-vpn-appop-set.log" \
        appops set "$PACKAGE_NAME" ACTIVATE_VPN default || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    command_status=0
    capture_bounded_exit_adb_shell \
        "cleanup-vpn-appop-get" \
        "$OUT_DIR/cleanup-vpn-appop.log" \
        appops get "$PACKAGE_NAME" ACTIVATE_VPN || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    local remaining_pid=""
    command_status=0
    remaining_pid="$(
        bounded_exit_adb_shell pidof "$PACKAGE_NAME" 2>/dev/null |
            tr -d '\r'
    )" || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_device_transport_failure "cleanup-process-check"
        return "$command_status"
    elif ((command_status != 0 && command_status != 1)); then
        cleanup_status=1
    fi
    printf 'netpilot_cleanup_remaining_pid=%s\n' "${remaining_pid:-absent}" \
        >"$OUT_DIR/cleanup-process.txt"
    if [[ -n "$remaining_pid" ]]; then
        echo "Cleanup left the NetPilot process running: pid=$remaining_pid." >&2
        cleanup_status=1
    fi
    command_status=0
    capture_bounded_exit_adb_shell \
        "cleanup-service-check" \
        "$OUT_DIR/cleanup-services.txt" \
        dumpsys activity services "$PACKAGE_NAME" || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    if grep -Fq "$PACKAGE_NAME/.NetpilotVpnService" "$OUT_DIR/cleanup-services.txt"; then
        echo "Cleanup left NetpilotVpnService registered." >&2
        cleanup_status=1
    fi
    command_status=0
    capture_bounded_exit_jobscheduler \
        "cleanup-jobscheduler-check" \
        "$OUT_DIR/cleanup-jobscheduler.txt" || command_status=$?
    if ((command_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        return "$command_status"
    elif ((command_status != 0)); then
        cleanup_status=1
    fi
    if ! python3 - "$OUT_DIR/cleanup-jobscheduler.txt" "$PACKAGE_NAME" \
        "${device_api:-35}" \
        >"$OUT_DIR/cleanup-jobscheduler-contract.txt" <<'PY'
from pathlib import Path
import sys

snapshot, package, device_api_raw = sys.argv[1:]
device_api = int(device_api_raw)
lines = Path(snapshot).read_text(encoding="utf-8", errors="replace").splitlines()
top_level = [
    line for line in lines if line.startswith("  JOB ") and package in line
]

def current_section(start, end):
    try:
        first = lines.index(start) + 1
        last = next(
            index for index in range(first, len(lines)) if lines[index].startswith(end)
        )
    except (ValueError, StopIteration) as error:
        print(f"cleanup JobScheduler snapshot lacks {start!r}", file=sys.stderr)
        raise SystemExit(2) from error
    return lines[first:last]

current = (
    current_section("Pending queue:", "Active jobs:")
    + current_section(
        "Active jobs:",
        "Concurrency:" if device_api == 29 else "Idle contexts (",
    )
)
pending_or_active = [line for line in current if package in line]
if top_level or pending_or_active:
    print(
        "cleanup left NetPilot jobs: "
        + repr({"top_level": top_level, "pending_or_active": pending_or_active}),
        file=sys.stderr,
    )
    raise SystemExit(1)
print("android_native_runtime_process_death_cleanup_jobs=absent")
PY
    then
        cleanup_status=1
    fi
    return "$cleanup_status"
}

record_transport_cleanup_deferred() {
    {
        printf 'schema=netpilot.android-device-cleanup.v1\n'
        printf 'device_cleanup_status=deferred\n'
        printf 'device_cleanup_reason=adb_transport_unavailable\n'
        printf 'device_cleanup_host_observed_at=%s\n' "$(date -Is)"
    } >"$OUT_DIR/device-cleanup.txt"
}

on_exit() {
    local status=$?
    trap - EXIT
    local cleanup_status=0
    stop_continuous_process_evidence || true
    if ((status == ADB_TRANSPORT_UNAVAILABLE_STATUS)) ||
        [[ -e "$OUT_DIR/device-transport-failure.txt" ]]; then
        record_transport_cleanup_deferred
        if ((status == 0 || status == 75)); then
            status="$ADB_TRANSPORT_UNAVAILABLE_STATUS"
        fi
        exit "$status"
    fi
    restore_quick_settings_tile_wake || cleanup_status=$?
    if ((cleanup_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_transport_cleanup_deferred
        if ((status == 0 || status == 75 || status == 76)); then
            status="$cleanup_status"
        fi
        exit "$status"
    elif ((cleanup_status != 0 && (status == 0 || status == 75 || status == 76))); then
        status="$cleanup_status"
    fi
    cleanup_status=0
    collect_device_state || cleanup_status=$?
    if ((cleanup_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_transport_cleanup_deferred
        if ((status == 0 || status == 75)); then
            status="$cleanup_status"
        fi
        exit "$status"
    fi
    cleanup_status=0
    kill_old_process_if_needed || cleanup_status=$?
    if ((cleanup_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_transport_cleanup_deferred
        if ((status == 0 || status == 75)); then
            status="$cleanup_status"
        fi
        exit "$status"
    fi
    cleanup_status=0
    cleanup_service || cleanup_status=$?
    if ((cleanup_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_transport_cleanup_deferred
    fi
    if ((cleanup_status != 0 && (status == 0 || status == 75 || status == 76))); then
        status="$cleanup_status"
    fi
    cleanup_status=0
    restore_oem_autonomous_recovery_permission_after_clear "exit-cleanup" || \
        cleanup_status=$?
    if ((cleanup_status == ADB_TRANSPORT_UNAVAILABLE_STATUS)); then
        record_transport_cleanup_deferred
    fi
    if ((cleanup_status != 0 && (status == 0 || status == 75 || status == 76))); then
        status="$cleanup_status"
    fi
    exit "$status"
}
trap on_exit EXIT

pick_device
log "Using ANDROID_SERIAL=$ADB_SERIAL"

device_api="$(adb_shell getprop ro.build.version.sdk | tr -d '\r')"
if [[ ! "$device_api" =~ ^[0-9]+$ ]] ||
    ((device_api < MIN_SUPPORTED_DEVICE_API)); then
    echo "Native process-death gate requires API $MIN_SUPPORTED_DEVICE_API or newer; " \
        "device reports '$device_api'." >&2
    exit 2
fi
DEVICE_MANUFACTURER="$(
    adb_shell getprop ro.product.manufacturer | tr -d '\r'
)"
if [[ -z "$DEVICE_MANUFACTURER" || "$DEVICE_MANUFACTURER" == *$'\n'* ]]; then
    echo "Cannot determine one Android device manufacturer." >&2
    exit 2
fi
device_abi="$(adb_shell getprop ro.product.cpu.abi | tr -d '\r')"
case "$device_abi" in
    x86_64)
        aar_abi="x86_64"
        aar_make_target="android-aar-x64"
        flutter_target="android-x64"
        aar_path="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-standard-x86_64.aar"
        debug_apk="$DEBUG_X64_APK"
        split_per_abi=0
        ;;
    arm64-v8a)
        aar_abi="arm64-v8a"
        aar_make_target="android-aar-arm64"
        flutter_target="android-arm64"
        aar_path="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-standard-arm64-v8a.aar"
        debug_apk="$DEBUG_ARM64_APK"
        split_per_abi=1
        ;;
    *)
        echo "Unsupported device ABI '$device_abi'; expected x86_64 or arm64-v8a." >&2
        exit 2
        ;;
esac
current_android_user="$(adb_shell am get-current-user | tr -d '\r')"
printf 'current_android_user=%s\n' "$current_android_user" \
    >"$OUT_DIR/current-android-user.txt"
if [[ "$current_android_user" != "0" ]]; then
    echo "Native process-death evidence currently requires Android user 0; " \
        "current user is '$current_android_user'." >&2
    exit 2
fi
log "Device API=$device_api ABI=$device_abi"

install_arguments=(
    --serial "$ADB_SERIAL"
    --aar-abi "$aar_abi"
    --target-platform "$flutter_target"
)
build_evidence_arguments=(
    --repo-root "$REPO_ROOT"
    --evidence "$BUILD_EVIDENCE_DIR/netpilot-standard-$aar_abi-debug-build.evidence"
    --aar-abi "$aar_abi"
    --target-platform "$flutter_target"
    --aar "$aar_path"
    --app-apk "$debug_apk"
    --test-apk "$DEBUG_ANDROID_TEST_APK"
)
if ((split_per_abi)); then
    install_arguments+=(--split-per-abi)
    build_evidence_arguments+=(--split-per-abi)
fi

if ((RUN_BUILD)); then
    run_logged build-aar bash -lc \
        "cd '$REPO_ROOT' && source scripts/env.sh && make '$aar_make_target'"
    run_logged install-debug-test "$INSTALL_DEBUG_TEST" "${install_arguments[@]}"
fi

run_logged verify-current-build-evidence \
    env PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
    verify \
    "${build_evidence_arguments[@]}"
cp "$BUILD_EVIDENCE_DIR/netpilot-standard-$aar_abi-debug-build.evidence" \
    "$OUT_DIR/build-evidence.txt"

run_logged verify-installed-debug-apk \
    "$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --apk "$debug_apk" \
    --package "$PACKAGE_NAME" \
    --out "$OUT_DIR/installed-app-apk.txt"
run_logged verify-installed-debug-android-test-apk \
    "$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --apk "$DEBUG_ANDROID_TEST_APK" \
    --package "$TEST_PACKAGE_NAME" \
    --out "$OUT_DIR/installed-android-test-apk.txt"

if ! adb_shell pm path "$PACKAGE_NAME" >"$OUT_DIR/package-path.txt" 2>&1; then
    echo "$PACKAGE_NAME is not installed; rerun without --skip-build." >&2
    exit 2
fi
PACKAGE_INSTALLED=1
APP_UID="$(
    adb_shell cmd package list packages -U "$PACKAGE_NAME" |
        awk -v expected="package:$PACKAGE_NAME" '
            $1 == expected {
                for (field_index = 2; field_index <= NF; field_index += 1) {
                    if ($field_index ~ /^uid:[0-9]+$/) {
                        sub(/^uid:/, "", $field_index)
                        print $field_index
                        exit
                    }
                }
            }
        ' |
        tr -d '\r'
)"
if [[ ! "$APP_UID" =~ ^[1-9][0-9]*$ ]]; then
    # Older Android releases expose userId while current API 35 uses appId.
    APP_UID="$(
        adb_shell dumpsys package "$PACKAGE_NAME" |
            awk -F= '
                /^[[:space:]]*(userId|appId)=/ {
                    gsub(/[[:space:]]/, "", $2)
                    print $2
                    exit
                }
            ' |
            tr -d '\r'
    )"
fi
if [[ ! "$APP_UID" =~ ^[1-9][0-9]*$ ]]; then
    echo "Cannot determine the installed app uid for $PACKAGE_NAME." >&2
    exit 2
fi

log "Checking OEM autonomous-recovery permission"
require_oem_autonomous_recovery_permission

log "Capturing Android/ColorOS autonomous recovery environment"
capture_scheduler_environment "preflight"
if [[ "$WAKE_EVIDENCE_MODE" != "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]; then
    require_scheduler_environment_ready "preflight"
fi

log "Resetting destructive test authority and Android process state"
adb_shell pm clear "$PACKAGE_NAME" >"$OUT_DIR/pm-clear-app.log" 2>&1
adb_shell pm clear "$TEST_PACKAGE_NAME" >"$OUT_DIR/pm-clear-test.log" 2>&1
grep -qxF "Success" "$OUT_DIR/pm-clear-app.log" || {
    echo "pm clear failed for $PACKAGE_NAME; verify the device's USB-debugging security controls." >&2
    exit 1
}
grep -qxF "Success" "$OUT_DIR/pm-clear-test.log" || {
    echo "pm clear failed for $TEST_PACKAGE_NAME; verify the device's USB-debugging security controls." >&2
    exit 1
}
restore_oem_autonomous_recovery_permission_after_clear "scenario-reset"
log "Temporarily isolating the configured quick-settings tile as a competing system wake"
isolate_quick_settings_tile_wake
adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN allow >"$OUT_DIR/vpn-appop-set.log" 2>&1
adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN >"$OUT_DIR/vpn-appop.log" 2>&1
grep -Eq 'ACTIVATE_VPN:[[:space:]]*allow([;[:space:]]|$)' "$OUT_DIR/vpn-appop.log" || {
    echo "Could not prove ACTIVATE_VPN allow mode for the destructive gate." >&2
    exit 1
}
adb_device logcat -c
start_continuous_process_evidence
start_continuous_evidence_observation

log "Seeding persisted Core profile/runtime data without a legacy tunnel session"
printf 'native_runtime_seed_started_at=%s\n' "$(date -Is)" >"$OUT_DIR/seed-run-marker.txt"
if ! adb_shell am instrument -w -r \
    -e netpilotNativeRuntimeProcessDeathSeed true \
    -e class "$SEED_CLASS" \
    "$TEST_PACKAGE_NAME/$RUNNER" >"$OUT_DIR/seed-instrumentation.log" 2>&1; then
    echo "Native process-death seed instrumentation failed." >&2
    exit 1
fi
PYTHONDONTWRITEBYTECODE=1 python3 "$INSTRUMENTATION_CONTRACT" \
    --output "$OUT_DIR/seed-instrumentation.log" \
    --run-marker "$OUT_DIR/seed-run-marker.txt" \
    --class "$SEED_CLASS" \
    --test "$SEED_TEST" \
    >"$OUT_DIR/seed-instrumentation-contract.txt"
read_private_json "$SEED_DEVICE_PATH" "$OUT_DIR/seed-before-start.json"
restore_oem_autonomous_recovery_permission_after_clear "post-seed"

log "Submitting production typed Host Start and Reload"
require_broadcast_result \
    "$START_ACTION" \
    "native_runtime_process_death_requested" \
    "$OUT_DIR/start-broadcast.log" \
    --es "$WAKE_EVIDENCE_MODE_EXTRA" "$WAKE_EVIDENCE_MODE"
read_private_json "$SEED_DEVICE_PATH" "$OUT_DIR/seed.json"
wait_for_quiesce_ready
OLD_PID="$(json_integer "$OUT_DIR/quiesce-ready.json" old_pid)"
capture_single_package_pid_allow_absent "quiesce-ready-pid-check"
current_pid="$PACKAGE_PID"
if [[ "$current_pid" != "$OLD_PID" ]]; then
    echo "Old-process evidence pid $OLD_PID differs from package pid $current_pid." >&2
    exit 1
fi

log "Capturing JobScheduler backing before the old-process kill"
capture_jobscheduler "$OUT_DIR/jobscheduler-before-kill.txt"
adb_shell dumpsys thermalservice >"$OUT_DIR/thermal-before-kill.txt" 2>&1
adb_shell dumpsys battery >"$OUT_DIR/battery-before-kill.txt" 2>&1
adb_shell dumpsys activity services "$PACKAGE_NAME" \
    >"$OUT_DIR/services-before-kill.txt" 2>&1
require_service_start_queue \
    "$OUT_DIR/services-before-kill.txt" \
    "$OUT_DIR/service-start-queue-before-kill.txt" \
    "$SERVICE_START_QUEUE_POLICY"
if [[ "$WAKE_EVIDENCE_MODE" != "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]; then
    require_scheduler_environment_ready "before-kill"
fi
log "Requesting application-side competing-wake isolation under the repository fence"
WORKMANAGER_QUIESCE_BROADCAST_UNIX_MS="$(device_unix_ms)"
require_broadcast_result \
    "$QUIESCE_ACTION" \
    "native_runtime_process_death_quiesce_requested" \
    "$OUT_DIR/quiesce-broadcast.log"
wait_for_quiesced
capture_stable_responsive_quiescence "$OLD_PID"
adb_shell dumpsys activity services "$PACKAGE_NAME" \
    >"$OUT_DIR/services-after-quiesce.txt" 2>&1
require_service_start_queue \
    "$OUT_DIR/services-after-quiesce.txt" \
    "$OUT_DIR/service-start-queue-after-quiesce.txt" \
    "$SERVICE_START_QUEUE_POLICY"
FREEZE_BROADCAST_UNIX_MS="$(device_unix_ms)"
require_broadcast_result \
    "$FREEZE_ACTION" \
    "native_runtime_process_death_freeze_requested" \
    "$OUT_DIR/freeze-broadcast.log"
wait_for_freeze 0
frozen_pid="$(json_integer "$OUT_DIR/freeze.json" old_pid)"
if [[ "$frozen_pid" != "$OLD_PID" ]]; then
    echo "Frozen evidence changed old pid: $OLD_PID -> $frozen_pid." >&2
    exit 1
fi
require_old_pid_unchanged "$OLD_PID"
log "Keeping the repository-fenced old process live to avoid SIGSTOP-specific OEM policy"
capture_frozen_quiescence "$OLD_PID"
capture_single_package_pid_allow_absent "frozen-pid-check"
current_pid="$PACKAGE_PID"
if [[ "$current_pid" != "$OLD_PID" ]]; then
    echo "Wake-source isolation changed the frozen process: $OLD_PID -> $current_pid." >&2
    exit 1
fi

log "Rechecking thermal environment at the process-death kill boundary"
capture_scheduler_environment "kill-boundary"
require_kill_boundary_thermal_ready "kill-boundary"
require_pid_live_unstopped_snapshot \
    "$OLD_PID" \
    "$OUT_DIR/old-process-state-at-kill-boundary.txt"
restore_oem_autonomous_recovery_permission_after_clear "kill-boundary"

log "Killing repository-fenced live old process pid=$OLD_PID from an independent same-app process"
require_process_kill_broadcast "$OLD_PID" "$OUT_DIR/kill-old-process-broadcast.log"
read_private_json "$KILL_DEVICE_PATH" "$OUT_DIR/kill-old-process.json"
PYTHONDONTWRITEBYTECODE=1 python3 "$PROCESS_KILL_CONTRACT" \
    --freeze "$OUT_DIR/freeze.json" \
    --kill-evidence "$OUT_DIR/kill-old-process.json" \
    --old-pid "$OLD_PID" \
    --app-uid "$APP_UID" \
    --package "$PACKAGE_NAME" \
    >"$OUT_DIR/kill-old-process-contract.txt"
KILL_REQUESTED_UNIX_MS="$(
    json_integer "$OUT_DIR/kill-old-process.json" kill_requested_unix_ms
)"
wait_for_pid_exit "$OLD_PID"
OLD_PID_EXIT_OBSERVED_UNIX_MS="$(device_unix_ms)"
OLD_PROCESS_KILLED=1

log "Waiting for an OS persistent wake to create a fresh process; no debug broadcasts allowed"
wait_for_new_pid "$OLD_PID"
capture_jobscheduler "$OUT_DIR/jobscheduler-immediate-after-new-pid.txt"
if [[ "$WAKE_EVIDENCE_MODE" == "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]; then
    log "Proving that Android created the fresh process for NetpilotVpnService START_STICKY"
    wait_for_sticky_recovery_process_start "$NEW_PID"
    log "Waiting for verified START_STICKY recovery before the first read-only terminal probe"
    wait_for_sticky_recovery_attribution "$NEW_PID"
elif ((FORCE_DEADLINE_WATCHDOG)); then
    log "Proving that a direct deadline JobService created the fresh process"
    wait_for_deadline_process_start "$NEW_PID"
    log "Waiting for direct deadline attribution before the first read-only terminal probe"
    wait_for_deadline_attribution "$NEW_PID"
elif ((FORCE_WORKMANAGER_FALLBACK)); then
    log "Proving that SystemJobService created the fresh PID for the frozen WorkSpec"
    wait_for_workmanager_process_start "$NEW_PID"
fi
capture_jobscheduler "$OUT_DIR/jobscheduler-after-new-pid.txt"
if ((FORCE_WORKMANAGER_FALLBACK)); then
    log "Waiting for WorkManager attribution before sending the first read-only probe"
    wait_for_workmanager_attribution "$NEW_PID"
fi
capture_jobscheduler "$OUT_DIR/jobscheduler-before-first-probe.txt"
log "Waiting for verified attempt+1 cold recovery before the old lease expires in pid=$NEW_PID"
wait_for_recovery "$NEW_PID"
adb_shell dumpsys activity services "$PACKAGE_NAME" \
    >"$OUT_DIR/services-after-new-pid-recovery.txt" 2>&1
require_service_start_queue \
    "$OUT_DIR/services-after-new-pid-recovery.txt" \
    "$OUT_DIR/service-start-queue-after-new-pid-recovery.txt" \
    "$SERVICE_START_QUEUE_POLICY"

collect_device_state
verifier_args=(
    --seed "$OUT_DIR/seed.json"
    --freeze "$OUT_DIR/freeze.json"
    --probe "$OUT_DIR/recovery.json"
    --process-observation "$OUT_DIR/process-observation.json"
    --activity-log "$OUT_DIR/activity-launch.log"
    --jobscheduler-before-kill "$OUT_DIR/jobscheduler-before-kill.txt"
    --jobscheduler-after-new-pid "$OUT_DIR/jobscheduler-after-new-pid.txt"
    --jobscheduler-after-quiesce-responsive-1 \
        "$OUT_DIR/jobscheduler-after-quiesce-responsive-1.txt"
    --jobscheduler-after-quiesce-responsive-2 \
        "$OUT_DIR/jobscheduler-after-quiesce-responsive-2.txt"
    --jobscheduler-after-freeze "$OUT_DIR/jobscheduler-after-freeze.txt"
    --process-start-log "$OUT_DIR/process-start-after-new-pid.txt"
    --device-api "$device_api"
    --old-pid "$OLD_PID"
    --new-pid "$NEW_PID"
)
if ((FORCE_DEADLINE_WATCHDOG)); then
    verifier_args+=(
        --require-deadline-watchdog
    )
elif ((FORCE_WORKMANAGER_FALLBACK)); then
    verifier_args+=(
        --require-workmanager-fallback
    )
fi
python3 "$REPO_ROOT/scripts/assert_android_native_runtime_process_death.py" \
    "${verifier_args[@]}" | tee "$OUT_DIR/summary.txt"
printf 'android_native_runtime_oem_autostart_requirement=%s\n' \
    "$OEM_AUTOSTART_REQUIREMENT" | tee -a "$OUT_DIR/summary.txt"
log "Native runtime process-death gate passed; evidence=$OUT_DIR"
