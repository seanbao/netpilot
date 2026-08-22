#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat <<'EOF'
Usage: scripts/android-notification-stop-process-death-gate.sh [options]

Publish a real notification Stop action, resolve that exact one-shot PendingIntent with
FLAG_NO_CREATE in an independent debug app process under the same app UID, SIGKILL the old
default process without force-stop, send the framework token, and prove a cold receiver PID
either durably staged StopTunnel or lost the race to the exact process-start ownership-loss Stop.
The gate then kills that receiver PID, reopens SQLite from a third process, and requires the same
command to be Settled with the tunnel Stopped.

Options:
  --destructive-test-device SERIAL
                   Required reset opt-in for the same explicit --serial dedicated test device.
                   Skip-build/already-installed do not authorize data clearing.
  --serial SERIAL  Required explicit dedicated-device serial matching --destructive-test-device.
  --out DIR        Evidence directory.
  --skip-build     Skip AAR/APK builds, reinstall existing app/test APKs in order, then verify them.
  --already-reinstalled
                   With --skip-build, reuse the caller's immediately preceding ordered reinstall.
  -h, --help       Show this help.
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

# shellcheck source=env.sh
source "$REPO_ROOT/scripts/env.sh"

PACKAGE_NAME="${PACKAGE_NAME:-app.netpilot.android}"
TEST_PACKAGE_NAME="${TEST_PACKAGE_NAME:-app.netpilot.android.test}"
RUNNER="${RUNNER:-androidx.test.runner.AndroidJUnitRunner}"
SEED_CLASS="app.netpilot.android.NotificationStopProcessDeathSeedInstrumentedTest"
SEED_TEST="seedStoppedAuthorityForColdNotificationStop"
INSTRUMENTATION_CONTRACT="$REPO_ROOT/scripts/assert_android_instrumentation_one_test.py"
CONTROL_COMPONENT="$PACKAGE_NAME/.NotificationStopProcessDeathControlReceiver"
DISPATCH_COMPONENT="$PACKAGE_NAME/.NotificationStopProcessDeathDispatchReceiver"
PROBE_COMPONENT="$PACKAGE_NAME/.NotificationStopProcessDeathProbeReceiver"
ARM_ACTION="$PACKAGE_NAME.DEBUG_NOTIFICATION_STOP_PROCESS_DEATH_ARM"
DISPATCH_ACTION="$PACKAGE_NAME.DEBUG_NOTIFICATION_STOP_PROCESS_DEATH_DISPATCH"
PROBE_ACTION="$PACKAGE_NAME.DEBUG_NOTIFICATION_STOP_PROCESS_DEATH_PROBE"
TOKEN_EXTRA="netpilot_notification_stop_scenario_token"
ARM_BROADCAST_TIMEOUT_SECONDS=90
DISPATCH_BROADCAST_TIMEOUT_SECONDS=90
PROBE_BROADCAST_TIMEOUT_SECONDS=90
# The ARM JobService may spend up to 120 seconds proving a cold production Start to Stable.
# Durable evidence
# polling therefore owns a distinct 180-second wall-clock budget; broadcast submission stays at
# 90s. Every adb read is bounded separately and consumes this same outer budget.
EVIDENCE_POLL_TIMEOUT_SECONDS=180
EVIDENCE_ADB_CALL_TIMEOUT_SECONDS=5
EVIDENCE_ADB_KILL_GRACE_SECONDS=1
EVIDENCE_POLL_INTERVAL_SECONDS=0.1

BOOTSTRAP_DEVICE_PATH="files/notification-stop-process-death-bootstrap.json"
SEED_DEVICE_PATH="files/notification-stop-process-death-seed.json"
DISPATCH_DEVICE_PATH="files/notification-stop-process-death-dispatch.json"
RECEIVER_DEVICE_PATH="files/notification-stop-process-death-receiver.json"
REOPEN_DEVICE_PATH="files/notification-stop-process-death-reopen.json"
FAILURE_DEVICE_PATH="files/notification-stop-process-death-failure.json"
TASK_DEVICE_PATH="files/notification-stop-process-death-task.json"

DEBUG_ANDROID_TEST_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/androidTest/debug/app-debug-androidTest.apk"
INSTALL_DEBUG_TEST="$REPO_ROOT/scripts/android-install-debug-test.sh"
INSTALLED_APK_CONTRACT="$REPO_ROOT/scripts/assert_android_installed_apk_contract.sh"
VERIFIER="$REPO_ROOT/scripts/assert_android_notification_stop_process_death.py"

ADB_SERIAL="${ADB_SERIAL:-${ANDROID_SERIAL:-}}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-notification-stop-process-death/$(date +%Y%m%d-%H%M%S)}"
RUN_BUILD=1
APKS_ALREADY_REINSTALLED=0
PACKAGE_INSTALLED=0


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
        --already-reinstalled)
            APKS_ALREADY_REINSTALLED=1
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

if ((APKS_ALREADY_REINSTALLED && RUN_BUILD)); then
    echo "--already-reinstalled requires --skip-build." >&2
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

bounded_evidence_adb_exec_out() {
    local deadline_seconds="$1"
    shift
    local remaining_seconds=$((deadline_seconds - SECONDS))
    if ((remaining_seconds <= 0)); then
        return 124
    fi
    local timeout_seconds="$EVIDENCE_ADB_CALL_TIMEOUT_SECONDS"
    if ((timeout_seconds > remaining_seconds)); then
        timeout_seconds="$remaining_seconds"
    fi
    timeout --signal=TERM --kill-after="${EVIDENCE_ADB_KILL_GRACE_SECONDS}s" \
        "${timeout_seconds}s" adb -s "$ADB_SERIAL" exec-out "$@"
}

bounded_broadcast() {
    local timeout_seconds="$1"
    shift
    timeout --signal=TERM --kill-after=5s "${timeout_seconds}s" \
        adb -s "$ADB_SERIAL" shell am broadcast -W "$@"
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
    mapfile -t devices < <(adb devices | awk 'NR > 1 && $2 == "device" {print $1}')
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

read_private_json() {
    local device_path="$1"
    local destination="$2"
    local temporary="${destination}.pull.$$"
    rm -f -- "$temporary"
    if ! adb_exec_out run-as "$PACKAGE_NAME" cat "$device_path" >"$temporary"; then
        rm -f -- "$temporary"
        return 1
    fi
    if ! python3 -m json.tool "$temporary" >/dev/null 2>&1; then
        rm -f -- "$temporary"
        return 1
    fi
    mv -f -- "$temporary" "$destination"
}

copy_private_if_present() {
    local device_path="$1"
    local destination="$2"
    if adb_exec_out run-as "$PACKAGE_NAME" test -f "$device_path" >/dev/null 2>&1; then
        read_private_json "$device_path" "$destination" || true
    fi
}

evidence_matches_token_and_completion() {
    local evidence_path="$1"
    local scenario_token="$2"
    local completion_kind="$3"
    python3 - "$evidence_path" "$scenario_token" "$completion_kind" <<'PY'
import json
from pathlib import Path
import sys

try:
    value = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
except (OSError, UnicodeDecodeError, json.JSONDecodeError):
    raise SystemExit(4)
if not isinstance(value, dict):
    raise SystemExit(4)
if value.get("scenario_token") != sys.argv[2]:
    raise SystemExit(3)
if value.get("schema_version") != 4 or value.get("scenario") != "notification_stop_process_death":
    raise SystemExit(4)

completion_kind = sys.argv[3]
complete = {
    "seed": (
        value.get("action_found_with_no_create") is True
        and isinstance(value.get("arm_start"), dict)
        and value["arm_start"].get("domain") == "android-host-start-session-v1"
        and isinstance(value["arm_start"].get("command"), dict)
        and value["arm_start"]["command"].get("operation") == "StartTunnel"
        and isinstance(value["arm_start"].get("preparation_effect"), dict)
        and value["arm_start"]["preparation_effect"].get("kind") == "PrepareStartArtifact"
        and value["arm_start"]["preparation_effect"].get("ordinal") == 1
        and value["arm_start"]["preparation_effect"].get("state") == "Succeeded"
        and isinstance(value["arm_start"].get("effect"), dict)
        and value["arm_start"]["effect"].get("kind") == "StartNativeTunnel"
        and value["arm_start"]["effect"].get("ordinal") == 2
        and value["arm_start"]["effect"].get("state") == "Succeeded"
        and isinstance(value["arm_start"].get("stable_owner"), dict)
        and value["arm_start"]["stable_owner"].get("phase") == "Stable"
    ),
    "dispatch": (
        value.get("one_shot_consumed") is True
        and value.get("activity_manager_exit_source")
            in ("historical_exit_info", "running_app_processes")
        and isinstance(value.get("activity_manager_exit_observed_elapsed_ms"), int)
        and isinstance(value.get("send_requested_elapsed_ms"), int)
        and value["activity_manager_exit_observed_elapsed_ms"]
            <= value["send_requested_elapsed_ms"]
    ),
    "receiver": (
        isinstance(value.get("terminal"), dict)
        and value["terminal"].get("kind")
            in ("Staged", "Committed", "OwnershipLossStopWonRace")
    ),
    "reopen": value.get("receiver_process_confirmed_dead") is True,
}.get(completion_kind)
if complete is None:
    raise SystemExit(4)
raise SystemExit(0 if complete else 2)
PY
}

failure_matches_token() {
    local evidence_path="$1"
    local scenario_token="$2"
    python3 - "$evidence_path" "$scenario_token" <<'PY'
import json
from pathlib import Path
import sys

try:
    value = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
except (OSError, UnicodeDecodeError, json.JSONDecodeError):
    raise SystemExit(4)
if not isinstance(value, dict):
    raise SystemExit(4)
if value.get("scenario_token") != sys.argv[2]:
    raise SystemExit(3)
if value.get("schema_version") != 4 or value.get("scenario") != "notification_stop_process_death":
    raise SystemExit(4)
stage = value.get("stage")
if not isinstance(stage, str) or not stage:
    raise SystemExit(4)
raise SystemExit(0)
PY
}

task_matches_token_operation_and_outcome() {
    local task_path="$1"
    local outcome_path="$2"
    local scenario_token="$3"
    local expected_operation="$4"
    python3 - "$task_path" "$outcome_path" "$scenario_token" "$expected_operation" <<'PY'
import json
from pathlib import Path
import sys

try:
    task = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
    outcome = json.loads(Path(sys.argv[2]).read_text(encoding="utf-8"))
except (OSError, UnicodeDecodeError, json.JSONDecodeError):
    raise SystemExit(4)
if not isinstance(task, dict) or not isinstance(outcome, dict):
    raise SystemExit(4)
if task.get("scenario_token") != sys.argv[3]:
    raise SystemExit(3)
if task.get("schema_version") != 4 or task.get("scenario") != "notification_stop_process_death":
    raise SystemExit(4)
if task.get("operation") != sys.argv[4]:
    raise SystemExit(2)
if task.get("kind") != "Success":
    raise SystemExit(4)
for field in ("task_id", "owner_generation"):
    value = task.get(field)
    if isinstance(value, bool) or not isinstance(value, int) or value <= 0:
        raise SystemExit(4)
    if outcome.get(field) != value:
        raise SystemExit(4)
raise SystemExit(0)
PY
}

pull_pending_private_json() {
    local device_path="$1"
    local temporary="$2"
    local deadline_seconds="$3"
    rm -f -- "$temporary"
    if ! bounded_evidence_adb_exec_out \
        "$deadline_seconds" run-as "$PACKAGE_NAME" cat "$device_path" \
        >"$temporary" 2>/dev/null; then
        rm -f -- "$temporary"
        return 1
    fi
    if ! python3 -m json.tool "$temporary" >/dev/null 2>&1; then
        rm -f -- "$temporary"
        return 1
    fi
}

fail_if_current_token_failure() {
    local stage="$1"
    local scenario_token="$2"
    local deadline_seconds="$3"
    local temporary="$OUT_DIR/.${stage}.failure.pending.json"
    if ! pull_pending_private_json \
        "$FAILURE_DEVICE_PATH" "$temporary" "$deadline_seconds"; then
        return 1
    fi
    local match_status=0
    failure_matches_token "$temporary" "$scenario_token" || match_status=$?
    case "$match_status" in
        0)
            mv -f -- "$temporary" "$OUT_DIR/device-failure-${stage}.json"
            echo "Debug fixture reported a notification Stop gate failure during $stage." >&2
            return 0
            ;;
        3)
            rm -f -- "$temporary"
            return 1
            ;;
        *)
            mv -f -- "$temporary" "$OUT_DIR/device-failure-${stage}-invalid.json"
            echo "Debug fixture published invalid failure evidence during $stage." >&2
            return 0
            ;;
    esac
}

wait_for_token_evidence() {
    local stage="$1"
    local device_path="$2"
    local destination="$3"
    local completion_kind="$4"
    local temporary="$OUT_DIR/.${stage}.evidence.pending.json"
    local task_temporary="$OUT_DIR/.${stage}.task.pending.json"
    local task_operation=""
    case "$completion_kind" in
        seed) task_operation="arm" ;;
        dispatch) task_operation="dispatch" ;;
        receiver) task_operation="" ;;
        reopen) task_operation="probe" ;;
        *)
            echo "Unknown notification Stop completion kind '$completion_kind'." >&2
            return 2
            ;;
    esac
    local deadline_seconds=$((SECONDS + EVIDENCE_POLL_TIMEOUT_SECONDS))
    while ((SECONDS < deadline_seconds)); do
        # Failure is deliberately checked before success on every poll. An old run's
        # token can remain briefly visible while AtomicFile rotates the device file.
        if fail_if_current_token_failure "$stage" "$scenario_token" "$deadline_seconds"; then
            return 1
        fi
        if pull_pending_private_json "$device_path" "$temporary" "$deadline_seconds"; then
            local match_status=0
            evidence_matches_token_and_completion \
                "$temporary" "$scenario_token" "$completion_kind" || match_status=$?
            case "$match_status" in
                0)
                    if [[ -n "$task_operation" ]]; then
                        if ! pull_pending_private_json "$TASK_DEVICE_PATH" "$task_temporary" \
                            "$deadline_seconds"; then
                            rm -f -- "$temporary"
                            sleep "$EVIDENCE_POLL_INTERVAL_SECONDS"
                            continue
                        fi
                        local task_status=0
                        task_matches_token_operation_and_outcome \
                            "$task_temporary" "$temporary" "$scenario_token" "$task_operation" || \
                            task_status=$?
                        case "$task_status" in
                            0) ;;
                            2|3)
                                rm -f -- "$temporary" "$task_temporary"
                                sleep "$EVIDENCE_POLL_INTERVAL_SECONDS"
                                continue
                                ;;
                            *)
                                mv -f -- "$task_temporary" \
                                    "${destination%.json}-task-invalid.json"
                                rm -f -- "$temporary"
                                echo "Debug fixture published invalid $stage task evidence." >&2
                                return 1
                                ;;
                        esac
                    fi
                    # Close the failure-vs-success observation race before accepting
                    # the token-matched completion artifact.
                    if fail_if_current_token_failure "$stage" "$scenario_token" "$deadline_seconds"; then
                        rm -f -- "$temporary" "$task_temporary"
                        return 1
                    fi
                    mv -f -- "$temporary" "$destination"
                    if [[ -n "$task_operation" ]]; then
                        mv -f -- "$task_temporary" "$OUT_DIR/task-${stage}.json"
                    fi
                    log "Observed token-matched $stage evidence"
                    return 0
                    ;;
                2|3)
                    # Same-token evidence is not terminal yet, or the file is from an old run.
                    rm -f -- "$temporary"
                    ;;
                *)
                    mv -f -- "$temporary" "${destination%.json}-invalid.json"
                    echo "Debug fixture published invalid $stage evidence." >&2
                    return 1
                    ;;
            esac
        fi
        sleep "$EVIDENCE_POLL_INTERVAL_SECONDS"
    done
    rm -f -- "$temporary" "$task_temporary"
    echo "Timed out waiting for token-matched $stage evidence at $device_path." >&2
    return 1
}

collect_device_state() {
    # Diagnostics never overwrite artifacts already accepted by token polling.
    copy_private_if_present "$BOOTSTRAP_DEVICE_PATH" "$OUT_DIR/device-current-bootstrap.json"
    copy_private_if_present "$SEED_DEVICE_PATH" "$OUT_DIR/device-current-seed.json"
    copy_private_if_present "$DISPATCH_DEVICE_PATH" "$OUT_DIR/device-current-dispatch.json"
    copy_private_if_present "$RECEIVER_DEVICE_PATH" "$OUT_DIR/device-current-receiver.json"
    copy_private_if_present "$REOPEN_DEVICE_PATH" "$OUT_DIR/device-current-reopen.json"
    copy_private_if_present "$FAILURE_DEVICE_PATH" "$OUT_DIR/device-current-failure.json"
    copy_private_if_present "$TASK_DEVICE_PATH" "$OUT_DIR/device-current-task.json"
    adb_device logcat -d -v threadtime >"$OUT_DIR/logcat.txt" 2>&1 || true
    adb_shell dumpsys notification --noredact >"$OUT_DIR/dumpsys-notification.txt" 2>&1 || true
    adb_shell ps -A >"$OUT_DIR/processes.txt" 2>&1 || true
}

cleanup() {
    if ((!PACKAGE_INSTALLED)); then
        return
    fi
    local cleanup_status=0
    adb_shell am force-stop "$TEST_PACKAGE_NAME" \
        >"$OUT_DIR/cleanup-force-stop-test.log" 2>&1 || cleanup_status=1
    adb_shell am force-stop "$PACKAGE_NAME" \
        >"$OUT_DIR/cleanup-force-stop-app.log" 2>&1 || cleanup_status=1
    adb_shell pm clear "$PACKAGE_NAME" \
        >"$OUT_DIR/cleanup-pm-clear-app.log" 2>&1 || cleanup_status=1
    adb_shell pm clear "$TEST_PACKAGE_NAME" \
        >"$OUT_DIR/cleanup-pm-clear-test.log" 2>&1 || cleanup_status=1
    grep -qxF "Success" "$OUT_DIR/cleanup-pm-clear-app.log" || cleanup_status=1
    grep -qxF "Success" "$OUT_DIR/cleanup-pm-clear-test.log" || cleanup_status=1
    adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN default \
        >"$OUT_DIR/cleanup-vpn-appop-set.log" 2>&1 || cleanup_status=1
    adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN \
        >"$OUT_DIR/cleanup-vpn-appop.log" 2>&1 || cleanup_status=1
    return "$cleanup_status"
}

on_exit() {
    local status=$?
    local cleanup_status=0
    collect_device_state || true
    cleanup || cleanup_status=$?
    if ((status == 0 && cleanup_status != 0)); then
        status="$cleanup_status"
    fi
    exit "$status"
}
trap on_exit EXIT

pick_device
if ! command -v timeout >/dev/null 2>&1; then
    echo "GNU timeout is required for bounded debug broadcasts." >&2
    exit 2
fi
log "Using ANDROID_SERIAL=$ADB_SERIAL"
device_api="$(adb_shell getprop ro.build.version.sdk | tr -d '\r')"
device_abi="$(adb_shell getprop ro.product.cpu.abi | tr -d '\r')"
if [[ ! "$device_api" =~ ^[1-9][0-9]*$ ]] || ((device_api < 24)); then
    echo "Notification Stop process-death gate requires Android API 24 or newer." >&2
    exit 2
fi
case "$device_abi" in
    x86_64)
        aar_abi="x86_64"
        aar_make_target="android-aar-x64"
        flutter_target="android-x64"
        split_per_abi=0
        debug_apk="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-debug.apk"
        ;;
    arm64-v8a)
        aar_abi="arm64-v8a"
        aar_make_target="android-aar-arm64"
        flutter_target="android-arm64"
        split_per_abi=1
        debug_apk="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk"
        ;;
    *)
        echo "Unsupported device ABI '$device_abi'; expected x86_64 or arm64-v8a." >&2
        exit 2
        ;;
esac
log "Device API=$device_api ABI=$device_abi"

if ((RUN_BUILD)); then
    run_logged build-aar bash -lc \
        "cd '$REPO_ROOT' && source scripts/env.sh && make '$aar_make_target'"
    install_arguments=(
        --aar-abi "$aar_abi"
        --target-platform "$flutter_target"
    )
    if ((split_per_abi)); then
        install_arguments+=(--split-per-abi)
    fi
    run_logged install-debug-test "$INSTALL_DEBUG_TEST" "${install_arguments[@]}"
elif ((!APKS_ALREADY_REINSTALLED)); then
    install_arguments=(
        --aar-abi "$aar_abi"
        --target-platform "$flutter_target"
        --reuse-built-apks
    )
    if ((split_per_abi)); then
        install_arguments+=(--split-per-abi)
    fi
    run_logged reinstall-existing-debug-test "$INSTALL_DEBUG_TEST" "${install_arguments[@]}"
fi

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
PACKAGE_INSTALLED=1

log "Resetting app/test packages and granting destructive gate prerequisites"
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
adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN allow >"$OUT_DIR/vpn-appop-set.log" 2>&1
adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN >"$OUT_DIR/vpn-appop.log" 2>&1
grep -Eq 'ACTIVATE_VPN:[[:space:]]*allow([;[:space:]]|$)' "$OUT_DIR/vpn-appop.log" || {
    echo "Could not prove ACTIVATE_VPN allow mode for the destructive gate." >&2
    exit 1
}
if ((device_api >= 33)); then
    adb_shell pm grant "$PACKAGE_NAME" android.permission.POST_NOTIFICATIONS \
        >"$OUT_DIR/notification-permission.log" 2>&1
fi
adb_device logcat -c

log "Seeding Core state and one canonical Stopped tunnel through production control.v1"
printf 'notification_stop_seed_started_at=%s\n' "$(date -Is)" >"$OUT_DIR/seed-run-marker.txt"
if ! adb_shell am instrument -w -r \
    -e netpilotNotificationStopProcessDeathSeed true \
    -e class "$SEED_CLASS" \
    "$TEST_PACKAGE_NAME/$RUNNER" >"$OUT_DIR/seed-instrumentation.log" 2>&1; then
    echo "Notification Stop process-death seed instrumentation failed." >&2
    exit 1
fi
PYTHONDONTWRITEBYTECODE=1 python3 "$INSTRUMENTATION_CONTRACT" \
    --output "$OUT_DIR/seed-instrumentation.log" \
    --run-marker "$OUT_DIR/seed-run-marker.txt" \
    --class "$SEED_CLASS" \
    --test "$SEED_TEST" \
    >"$OUT_DIR/seed-instrumentation-contract.txt"
read_private_json "$BOOTSTRAP_DEVICE_PATH" "$OUT_DIR/bootstrap.json"

scenario_token="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
if [[ ! "$scenario_token" =~ ^[0-9a-f]{32}$ ]]; then
    echo "Cannot generate the notification Stop scenario token." >&2
    exit 1
fi

log "Submitting a cold production Start and exact framework notification publication"
if ! bounded_broadcast "$ARM_BROADCAST_TIMEOUT_SECONDS" \
    -a "$ARM_ACTION" \
    -n "$CONTROL_COMPONENT" \
    --es "$TOKEN_EXTRA" "$scenario_token" >"$OUT_DIR/arm-broadcast.log" 2>&1; then
    echo "Notification Stop arm broadcast failed." >&2
    exit 1
fi
wait_for_token_evidence \
    "arm-seed" "$SEED_DEVICE_PATH" "$OUT_DIR/seed.json" "seed"

log "Submitting exact SIGKILL -> existing PendingIntent dispatch"
if ! bounded_broadcast "$DISPATCH_BROADCAST_TIMEOUT_SECONDS" \
    -a "$DISPATCH_ACTION" \
    -n "$DISPATCH_COMPONENT" \
    --es "$TOKEN_EXTRA" "$scenario_token" >"$OUT_DIR/dispatch-broadcast.log" 2>&1; then
    echo "Notification Stop independent-process dispatch broadcast failed." >&2
    exit 1
fi
wait_for_token_evidence \
    "dispatch" "$DISPATCH_DEVICE_PATH" "$OUT_DIR/dispatch.json" "dispatch"
wait_for_token_evidence \
    "cold-receiver" "$RECEIVER_DEVICE_PATH" "$OUT_DIR/receiver.json" "receiver"

log "Submitting exact receiver SIGKILL and fresh SQLite reopen from the third process"
if ! bounded_broadcast "$PROBE_BROADCAST_TIMEOUT_SECONDS" \
    -a "$PROBE_ACTION" \
    -n "$PROBE_COMPONENT" \
    --es "$TOKEN_EXTRA" "$scenario_token" >"$OUT_DIR/reopen-broadcast.log" 2>&1; then
    echo "Notification Stop fresh SQLite reopen broadcast failed." >&2
    exit 1
fi
wait_for_token_evidence \
    "fresh-reopen" "$REOPEN_DEVICE_PATH" "$OUT_DIR/reopen.json" "reopen"

run_logged verify-process-death-contract python3 "$VERIFIER" \
    --bootstrap "$OUT_DIR/bootstrap.json" \
    --seed "$OUT_DIR/seed.json" \
    --dispatch "$OUT_DIR/dispatch.json" \
    --receiver "$OUT_DIR/receiver.json" \
    --reopen "$OUT_DIR/reopen.json"

collect_device_state
log "Notification Stop process-death gate passed; evidence=$OUT_DIR"
