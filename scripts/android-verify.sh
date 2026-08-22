#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=env.sh
source "$REPO_ROOT/scripts/env.sh"

AVD_NAME="${AVD_NAME:-netpilot_atd_api35}"
ADB_SERIAL="${ADB_SERIAL:-${ANDROID_SERIAL:-}}"
SERIAL_WAS_EXPLICIT=0
if [[ -n "$ADB_SERIAL" ]]; then
    SERIAL_WAS_EXPLICIT=1
fi
CLI_SERIAL=""
DISPOSABLE_EMULATOR_PORT=""
DESTRUCTIVE_TEST_DEVICE=""
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-verify/$(date +%Y%m%d-%H%M%S)}"
PACKAGE_NAME="${PACKAGE_NAME:-app.netpilot.android}"
MAIN_ACTIVITY="${MAIN_ACTIVITY:-app.netpilot.android/.MainActivity}"
DEBUG_APK="${DEBUG_APK:-$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-debug.apk}"
FALLBACK_DEBUG_APK="${FALLBACK_DEBUG_APK:-$REPO_ROOT/ui/flutter/build/app/outputs/flutter-apk/app-debug.apk}"
PRIVATE_YAML="${NETPILOT_PRIVATE_YAML:-$REPO_ROOT/.private/clash-meta-android.yaml}"
EMULATOR_ACCEL="${EMULATOR_ACCEL:-auto}"
EMULATOR_MEMORY_MB="${EMULATOR_MEMORY_MB:-4096}"
EMULATOR_CORES="${EMULATOR_CORES:-6}"
EMULATOR_GPU="${EMULATOR_GPU:-}"
EMULATOR_SNAPSHOT="${EMULATOR_SNAPSHOT:-}"
EMULATOR_BOOT_TIMEOUT_SECONDS="${EMULATOR_BOOT_TIMEOUT_SECONDS:-}"
START_EMULATOR=1
KEEP_EMULATOR=0
HEADLESS=1
RUN_LOCAL=1
RUN_CONNECTED=1
RUN_LIVE_YAML=0
RUN_PREFLIGHT=1
EMULATOR_PID=""

usage() {
    cat <<'EOF'
Usage: scripts/android-verify.sh [options]

Run an automated Android verification loop for NetPilot on the local machine.
Choose a disposable test device for connected and live YAML tests. The tool can start
the configured x64 test AVD or reuse the named device. It runs the selected checks and
collects a compact report. Automatic acceleration retries once in software mode if
the first emulator cannot boot.

Options:
  --avd NAME          AVD to start when no device is selected. Default: netpilot_atd_api35.
  --serial SERIAL     Reuse an existing adb device/emulator instead of auto-picking.
  --start-disposable-emulator SERIAL
                      Start the configured test AVD on the exact emulator port, without
                      snapshots. Refuse if any adb device is already attached.
  --destructive-test-device SERIAL
                      Required for connected tests or --live-yaml. Must match the explicit
                      --serial or --start-disposable-emulator for a disposable device.
  --out DIR           Output directory. Default: tmp/android-verify/<timestamp>.
  --live-yaml         Also run the private clash-meta-android.yaml live connectivity smoke.
  --skip-local        Skip go test and Flutter widget tests.
  --skip-connected    Skip Android connected tests.
  --skip-preflight    Skip APK/device preflight report.
  --no-emulator       Do not start an emulator; require an online adb device.
  --no-accel          Force software acceleration instead of automatic fallback.
  --memory MB         Override emulator RAM. Default: 4096.
  --cores N           Override emulator CPU cores. Default: 6.
  --gpu MODE          Pass emulator -gpu MODE, for example swiftshader_indirect.
  --snapshot NAME     Use an emulator quick-boot snapshot name.
  --boot-timeout SEC  Override emulator boot timeout. Default: 180, or 360 with --no-accel.
  --window            Start emulator with a visible window instead of headless mode.
  --keep-emulator     Do not stop an emulator started by this script.
  -h, --help          Show this help.

Typical usage:
  scripts/android-verify.sh --serial emulator-5554 --destructive-test-device emulator-5554
  scripts/android-verify.sh --start-disposable-emulator emulator-5554 --destructive-test-device emulator-5554
EOF
}

while (($#)); do
    case "$1" in
        --avd)
            AVD_NAME="$2"
            shift 2
            ;;
        --serial)
            if [[ $# -lt 2 || ! "$2" =~ ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$ || -n "$CLI_SERIAL" ]]; then
                echo "--serial requires exactly one valid device serial." >&2
                exit 2
            fi
            CLI_SERIAL="$2"
            ADB_SERIAL="$CLI_SERIAL"
            SERIAL_WAS_EXPLICIT=1
            START_EMULATOR=0
            shift 2
            ;;
        --start-disposable-emulator)
            if [[ $# -lt 2 || ! "$2" =~ ^emulator-([0-9]{4})$ || -n "$DISPOSABLE_EMULATOR_PORT" ]]; then
                echo "--start-disposable-emulator requires exactly one emulator serial." >&2
                exit 2
            fi
            DISPOSABLE_EMULATOR_PORT="${BASH_REMATCH[1]}"
            if ((10#$DISPOSABLE_EMULATOR_PORT < 5554 || 10#$DISPOSABLE_EMULATOR_PORT > 5682 ||
                 10#$DISPOSABLE_EMULATOR_PORT % 2 != 0)); then
                echo "--start-disposable-emulator requires an even emulator port from 5554 to 5682." >&2
                exit 2
            fi
            shift 2
            ;;
        --destructive-test-device)
            if [[ $# -lt 2 || ! "$2" =~ ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$ || -n "$DESTRUCTIVE_TEST_DEVICE" ]]; then
                echo "--destructive-test-device requires exactly one valid device serial." >&2
                exit 2
            fi
            DESTRUCTIVE_TEST_DEVICE="$2"
            shift 2
            ;;
        --out)
            OUT_DIR="$2"
            shift 2
            ;;
        --live-yaml)
            RUN_LIVE_YAML=1
            shift
            ;;
        --skip-local)
            RUN_LOCAL=0
            shift
            ;;
        --skip-connected)
            RUN_CONNECTED=0
            shift
            ;;
        --skip-preflight)
            RUN_PREFLIGHT=0
            shift
            ;;
        --no-emulator)
            START_EMULATOR=0
            shift
            ;;
        --no-accel)
            EMULATOR_ACCEL=off
            shift
            ;;
        --memory)
            EMULATOR_MEMORY_MB="$2"
            shift 2
            ;;
        --cores)
            EMULATOR_CORES="$2"
            shift 2
            ;;
        --gpu)
            EMULATOR_GPU="$2"
            shift 2
            ;;
        --snapshot)
            EMULATOR_SNAPSHOT="$2"
            shift 2
            ;;
        --boot-timeout)
            EMULATOR_BOOT_TIMEOUT_SECONDS="$2"
            shift 2
            ;;
        --window)
            HEADLESS=0
            shift
            ;;
        --keep-emulator)
            KEEP_EMULATOR=1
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

if ((RUN_LOCAL == 0 && RUN_CONNECTED == 0 && RUN_LIVE_YAML == 0 && RUN_PREFLIGHT == 0)); then
    echo "Refusing an empty Android verification plan: at least one verification step must run." >&2
    exit 2
fi
if [[ -n "$DISPOSABLE_EMULATOR_PORT" ]]; then
    if ((START_EMULATOR == 0)) || [[ -n "$EMULATOR_SNAPSHOT" ]]; then
        echo "--start-disposable-emulator cannot reuse an emulator or snapshot." >&2
        exit 2
    fi
    ADB_SERIAL=""
    SERIAL_WAS_EXPLICIT=0
    CLI_SERIAL="emulator-$DISPOSABLE_EMULATOR_PORT"
fi
if ((RUN_CONNECTED || RUN_LIVE_YAML)) &&
    [[ -z "$CLI_SERIAL" || "$CLI_SERIAL" != "$DESTRUCTIVE_TEST_DEVICE" ]]; then
    echo "Connected and live YAML tests require an explicit serial and matching --destructive-test-device." >&2
    exit 2
fi

EMULATOR_ACCEL_REQUESTED="$EMULATOR_ACCEL"
mkdir -p "$OUT_DIR"

log() {
    printf '[%s] %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$OUT_DIR/verify.log"
}

run_step() {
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

run_step_allow_failure() {
    local name="$1"
    shift
    log "START $name"
    {
        printf '$'
        printf ' %q' "$@"
        printf '\n\n'
        "$@"
    } >"$OUT_DIR/$name.log" 2>&1 || true
    log "DONE $name"
}

debug_apk_path() {
    if [[ -f "$DEBUG_APK" ]]; then
        printf '%s\n' "$DEBUG_APK"
        return
    fi
    if [[ -f "$FALLBACK_DEBUG_APK" ]]; then
        printf '%s\n' "$FALLBACK_DEBUG_APK"
    fi
}

assert_preflight_ready() {
    local summary="$OUT_DIR/preflight/preflight-summary.txt"
    local status=""
    if [[ -f "$summary" ]]; then
        status="$(awk -F= '$1 == "overall_status" {print $2; exit}' "$summary")"
    fi
    if [[ "$status" == "device_preflight_ready" ]]; then
        return
    fi
    echo "Android preflight did not reach device_preflight_ready; got '${status:-missing}'." >&2
    if [[ -f "$summary" ]]; then
        sed -n '1,120p' "$summary" >&2
    fi
    exit 2
}

online_devices() {
    adb devices | awk 'NR > 1 && $2 == "device" {print $1}'
}

wait_for_android_package_service() {
    local deadline=$((SECONDS + 120))
    while ((SECONDS < deadline)); do
        if adb -s "$ADB_SERIAL" shell cmd package list packages >/dev/null 2>&1; then
            log "Android package service is ready"
            return
        fi
        sleep 2
    done
    echo "Timed out waiting for Android package service on $ADB_SERIAL." >&2
    exit 2
}

assert_selected_device_contract() {
    local api abi avd_name
    api="$(adb -s "$ADB_SERIAL" shell getprop ro.build.version.sdk | tr -d '\r')"
    abi="$(adb -s "$ADB_SERIAL" shell getprop ro.product.cpu.abi | tr -d '\r')"
    if [[ ! "$api" =~ ^[1-9][0-9]*$ ]] || ((api < 24)); then
        echo "Android verification requires API 24 or newer; got '${api:-missing}'." >&2
        exit 2
    fi
    if [[ "$abi" != "x86_64" ]]; then
        echo "android-verify-x64 requires x86_64; got '${abi:-missing}' on $ADB_SERIAL." >&2
        exit 2
    fi
    if ((SERIAL_WAS_EXPLICIT == 0)); then
        if [[ "$ADB_SERIAL" != emulator-* ]]; then
            echo "Implicit Android verification may only use the configured AVD; pass --serial for an existing device." >&2
            exit 2
        fi
        avd_name="$(adb -s "$ADB_SERIAL" emu avd name 2>/dev/null | tr -d '\r' | head -n 1)"
        if [[ "$avd_name" != "$AVD_NAME" ]]; then
            echo "Implicit emulator '$ADB_SERIAL' is AVD '${avd_name:-unknown}', expected '$AVD_NAME'." >&2
            exit 2
        fi
    fi
}

capture_emulator_failure_diagnostics() {
    local accel="$1"
    local reason="$2"
    local exit_status="$3"
    local attempt_name="${accel//[^A-Za-z0-9_-]/_}"
    local diagnostics="$OUT_DIR/emulator-$attempt_name-diagnostics.txt"
    local acceleration_check="not_run_for_software_acceleration"
    local competing_hypervisors=""
    local failure_class="emulator_$reason"

    if [[ "$accel" != "off" ]]; then
        acceleration_check="$(timeout 10 emulator -accel-check 2>&1 || true)"
    fi
    competing_hypervisors="$({
        ps -eo pid=,comm=,args= 2>/dev/null || true
    } | awk '
        $2 ~ /^(VirtualBoxVM|VBoxHeadless|vmware-vmx|qemu-system.*)$/ { print }
    ')"

    if [[ -n "$competing_hypervisors" && "$accel" != "off" ]]; then
        # A competing hypervisor is strong diagnostic evidence, but the emulator
        # log remains authoritative for the exact process failure.
        failure_class="suspected_active_hypervisor_conflict"
    elif [[ "$accel" != "off" && "$acceleration_check" != *"accel:"$'\n'"0"* && "$acceleration_check" != *"accel: 0"* ]]; then
        failure_class="hardware_acceleration_unavailable"
    elif [[ "$accel" == "off" ]]; then
        failure_class="software_emulator_$reason"
    fi

    {
        echo "emulator_failure_contract=diagnostic_only"
        echo "emulator_failure_class=$failure_class"
        echo "emulator_failure_reason=$reason"
        echo "emulator_accel=$accel"
        echo "emulator_exit_status=$exit_status"
        echo "kvm_device_present=$([[ -e /dev/kvm ]] && echo true || echo false)"
        echo "kvm_device_readable=$([[ -r /dev/kvm ]] && echo true || echo false)"
        echo "kvm_device_writable=$([[ -w /dev/kvm ]] && echo true || echo false)"
        echo "competing_hypervisor_detected=$([[ -n "$competing_hypervisors" ]] && echo true || echo false)"
        echo "acceleration_check_begin"
        printf '%s\n' "$acceleration_check"
        echo "acceleration_check_end"
        echo "competing_hypervisors_begin"
        printf '%s\n' "$competing_hypervisors"
        echo "competing_hypervisors_end"
    } >"$diagnostics"
    log "Emulator failure classified as $failure_class (diagnostics=$diagnostics)"
}

start_emulator_attempt() {
    local accel="$1"
    local attempt_name="${accel//[^A-Za-z0-9_-]/_}"
    local attempt_log="$OUT_DIR/emulator-$attempt_name.log"
    local emulator_args=(
        -avd "$AVD_NAME"
        -no-boot-anim
        -no-audio
        -netdelay none
        -netspeed full
        -memory "$EMULATOR_MEMORY_MB"
        -cores "$EMULATOR_CORES"
        -accel "$accel"
    )
    ADB_SERIAL=""
    unset ANDROID_SERIAL
    if [[ -n "$EMULATOR_GPU" ]]; then
        emulator_args+=(-gpu "$EMULATOR_GPU")
    fi
    if [[ -n "$DISPOSABLE_EMULATOR_PORT" ]]; then
        emulator_args+=(-port "$DISPOSABLE_EMULATOR_PORT" -no-snapshot)
    elif [[ -n "$EMULATOR_SNAPSHOT" ]]; then
        emulator_args+=(-snapshot "$EMULATOR_SNAPSHOT")
    else
        emulator_args+=(-no-snapshot-save)
    fi
    if ((HEADLESS)); then
        emulator_args+=(-no-window)
    fi

    log "Starting emulator: $AVD_NAME (accel=$accel)"
    nohup emulator "${emulator_args[@]}" >"$attempt_log" 2>&1 &
    EMULATOR_PID="$!"

    local boot_timeout="$EMULATOR_BOOT_TIMEOUT_SECONDS"
    if [[ -z "$boot_timeout" ]]; then
        if [[ "$accel" == "off" ]]; then
            boot_timeout=360
        else
            boot_timeout=180
        fi
    fi
    local deadline=$((SECONDS + boot_timeout))
    while ((SECONDS < deadline)); do
        if ! kill -0 "$EMULATOR_PID" >/dev/null 2>&1; then
            local emulator_status=0
            wait "$EMULATOR_PID" || emulator_status="$?"
            EMULATOR_PID=""
            ADB_SERIAL=""
            unset ANDROID_SERIAL
            log "Emulator attempt exited before boot (accel=$accel, log=$attempt_log)"
            capture_emulator_failure_diagnostics "$accel" process_exit "$emulator_status"
            return 1
        fi
        mapfile -t devices < <(online_devices)
        if [[ -n "$DISPOSABLE_EMULATOR_PORT" && ${#devices[@]} -gt 0 ]] &&
            [[ ${#devices[@]} -ne 1 || "${devices[0]}" != "$CLI_SERIAL" ]]; then
            echo "Unexpected device appeared while starting disposable emulator $CLI_SERIAL." >&2
            exit 2
        fi
        if ((${#devices[@]} > 0)); then
            ADB_SERIAL="${devices[0]}"
            export ANDROID_SERIAL="$ADB_SERIAL"
            local booted
            booted="$(adb -s "$ADB_SERIAL" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)"
            if [[ "$booted" == "1" ]]; then
                if [[ -n "$DISPOSABLE_EMULATOR_PORT" ]]; then
                    assert_selected_device_contract
                fi
                EMULATOR_ACCEL="$accel"
                log "Emulator booted: $ADB_SERIAL (accel=$accel)"
                adb -s "$ADB_SERIAL" shell input keyevent 82 >/dev/null 2>&1 || true
                wait_for_android_package_service
                return 0
            fi
        fi
        sleep 2
    done

    log "Emulator attempt timed out after ${boot_timeout}s (accel=$accel, log=$attempt_log)"
    if [[ -n "$ADB_SERIAL" && -z "$DISPOSABLE_EMULATOR_PORT" ]]; then
        adb -s "$ADB_SERIAL" emu kill >/dev/null 2>&1 || true
    fi
    kill "$EMULATOR_PID" >/dev/null 2>&1 || true
    wait "$EMULATOR_PID" 2>/dev/null || true
    EMULATOR_PID=""
    ADB_SERIAL=""
    unset ANDROID_SERIAL
    capture_emulator_failure_diagnostics "$accel" boot_timeout 124
    return 1
}

pick_or_start_device() {
    if [[ -n "$ADB_SERIAL" ]]; then
        export ANDROID_SERIAL="$ADB_SERIAL"
        wait_for_android_package_service
        return
    fi

    local devices=()
    if [[ -n "$DISPOSABLE_EMULATOR_PORT" ]]; then
        local attached
        attached="$(adb devices)"
        if ! grep -Fxq "List of devices attached" <<<"$attached" ||
            [[ -n "$(awk 'list && NF {print} /^List of devices attached$/ {list = 1}' <<<"$attached")" ]]; then
            echo "Refusing to start a disposable emulator while another adb device is attached." >&2
            exit 2
        fi
    else
        mapfile -t devices < <(online_devices)
    fi
    if ((${#devices[@]} == 1)); then
        ADB_SERIAL="${devices[0]}"
        export ANDROID_SERIAL="$ADB_SERIAL"
        log "Found one online adb device: $ADB_SERIAL"
        wait_for_android_package_service
        assert_selected_device_contract
        log "Reusing configured AVD: $ADB_SERIAL"
        return
    fi
    if ((${#devices[@]} > 1)); then
        echo "Multiple adb devices are online. Pass --serial SERIAL." >&2
        adb devices -l >&2 || true
        exit 2
    fi
    if ((START_EMULATOR == 0)); then
        echo "No online adb device. Start an emulator or omit --no-emulator." >&2
        adb devices -l >&2 || true
        exit 2
    fi

    if ! emulator -list-avds | grep -Fxq "$AVD_NAME"; then
        echo "AVD '$AVD_NAME' was not found. Available AVDs:" >&2
        emulator -list-avds >&2 || true
        exit 2
    fi

    local attempts=("$EMULATOR_ACCEL")
    if [[ "$EMULATOR_ACCEL" == "auto" ]]; then
        attempts+=(off)
    fi
    local accel
    for accel in "${attempts[@]}"; do
        if start_emulator_attempt "$accel"; then
            return
        fi
        if [[ "$accel" == "auto" ]]; then
            log "Retrying emulator with software acceleration"
        fi
    done
    echo "All emulator boot attempts failed. See $OUT_DIR/emulator-*.log" >&2
    exit 2
}

collect_device_state() {
    if [[ -z "$ADB_SERIAL" ]]; then
        return
    fi
    mkdir -p "$OUT_DIR/android-test-artifacts"
    if [[ -d "$REPO_ROOT/ui/flutter/build/app/reports/androidTests/connected/debug" ]]; then
        cp -a "$REPO_ROOT/ui/flutter/build/app/reports/androidTests/connected/debug" "$OUT_DIR/android-test-artifacts/reports" || true
    fi
    if [[ -d "$REPO_ROOT/ui/flutter/build/app/outputs/androidTest-results/connected/debug" ]]; then
        cp -a "$REPO_ROOT/ui/flutter/build/app/outputs/androidTest-results/connected/debug" "$OUT_DIR/android-test-artifacts/results" || true
    fi
    run_step_allow_failure adb-devices adb devices -l
    run_step_allow_failure device-props adb -s "$ADB_SERIAL" shell getprop
    run_step_allow_failure package-dumpsys adb -s "$ADB_SERIAL" shell dumpsys package "$PACKAGE_NAME"
    run_step_allow_failure appops adb -s "$ADB_SERIAL" shell appops get "$PACKAGE_NAME"
    run_step_allow_failure services adb -s "$ADB_SERIAL" shell dumpsys activity services "$PACKAGE_NAME"
    run_step_allow_failure logcat-netpilot adb -s "$ADB_SERIAL" logcat -d -v threadtime NetPilot:V Netpilot:V AndroidRuntime:E '*:S'
}

cleanup() {
    local status=$?
    if [[ $status -ne 0 ]]; then
        log "Verification failed; collecting device state"
        collect_device_state || true
    fi
    if [[ -n "$EMULATOR_PID" && ("$KEEP_EMULATOR" != "1" || $status -ne 0) ]]; then
        log "Stopping emulator"
        if [[ -n "$DISPOSABLE_EMULATOR_PORT" || -z "$ADB_SERIAL" ]]; then
            kill "$EMULATOR_PID" >/dev/null 2>&1 || true
            wait "$EMULATOR_PID" >/dev/null 2>&1 || true
        else
            adb -s "$ADB_SERIAL" emu kill >/dev/null 2>&1 || kill "$EMULATOR_PID" >/dev/null 2>&1 || true
        fi
    fi
    exit "$status"
}
trap cleanup EXIT

write_summary() {
    {
        echo "NetPilot Android automated verification"
        echo "captured_at=$(date -Is)"
        echo "repo_root=$REPO_ROOT"
        echo "out_dir=$OUT_DIR"
        echo "adb_serial=${ADB_SERIAL:-}"
        echo "avd_name=$AVD_NAME"
        echo "emulator_accel_requested=$EMULATOR_ACCEL_REQUESTED"
        echo "emulator_accel=$EMULATOR_ACCEL"
        echo "emulator_memory_mb=$EMULATOR_MEMORY_MB"
        echo "emulator_cores=$EMULATOR_CORES"
        echo "emulator_gpu=$EMULATOR_GPU"
        echo "emulator_snapshot=$EMULATOR_SNAPSHOT"
        echo "emulator_boot_timeout_seconds=${EMULATOR_BOOT_TIMEOUT_SECONDS:-auto}"
        echo "run_local=$RUN_LOCAL"
        echo "run_connected=$RUN_CONNECTED"
        echo "run_live_yaml=$RUN_LIVE_YAML"
        echo
        echo "Key commands:"
        ((RUN_LOCAL)) && echo "- go test ./..."
        ((RUN_LOCAL)) && echo "- flutter test test/widget_test.dart"
        ((RUN_CONNECTED)) && echo "- make android-connected-test-x64"
        ((RUN_LIVE_YAML)) && echo "- make android-live-yaml-smoke-x64"
        echo
        echo "Logs:"
        find "$OUT_DIR" -maxdepth 1 -type f -printf '%f\n' | sort
    } >"$OUT_DIR/summary.txt"
    cat "$OUT_DIR/summary.txt"
}

pick_or_start_device
assert_selected_device_contract
if ((RUN_CONNECTED || RUN_LIVE_YAML)) && [[ "$ADB_SERIAL" != "$DESTRUCTIVE_TEST_DEVICE" ]]; then
    echo "Selected device differs from the authorized disposable device." >&2
    exit 2
fi

log "Using ANDROID_SERIAL=$ADB_SERIAL"

if ((RUN_LOCAL)); then
    run_step go-test bash -lc "cd '$REPO_ROOT' && go test ./..."
    run_step dart-format-check bash -lc "cd '$REPO_ROOT' && dart format --output=none --set-exit-if-changed ui/flutter/lib ui/flutter/test"
    run_step flutter-widget-test bash -lc "cd '$REPO_ROOT/ui/flutter' && flutter test test/widget_test.dart"
fi

if ((RUN_CONNECTED)); then
    run_step android-connected-test-x64 make -C "$REPO_ROOT" android-connected-test-x64 \
        ANDROID_SERIAL="$ADB_SERIAL" ANDROID_DESTRUCTIVE_TEST_DEVICE="$DESTRUCTIVE_TEST_DEVICE"
fi

if ((RUN_LIVE_YAML)); then
    if [[ ! -f "$PRIVATE_YAML" ]]; then
        echo "Set NETPILOT_PRIVATE_YAML to an ignored .yaml/.yml file before --live-yaml." >&2
        exit 2
    fi
    run_step android-live-yaml-smoke-x64 env NETPILOT_PRIVATE_YAML="$PRIVATE_YAML" \
        make -C "$REPO_ROOT" android-live-yaml-smoke-x64 \
        ANDROID_SERIAL="$ADB_SERIAL" ANDROID_DESTRUCTIVE_TEST_DEVICE="$DESTRUCTIVE_TEST_DEVICE"
fi

if ((RUN_PREFLIGHT)); then
    preflight_apk="$(debug_apk_path)"
    if [[ -n "$preflight_apk" ]]; then
        run_step android-preflight bash -lc "cd '$REPO_ROOT' && ANDROID_SERIAL='$ADB_SERIAL' scripts/android-preflight.sh --apk '$preflight_apk' --serial '$ADB_SERIAL' --install --launch --require-device --out '$OUT_DIR/preflight'"
        assert_preflight_ready
    else
        echo "Android preflight was requested, but no debug APK exists at $DEBUG_APK or $FALLBACK_DEBUG_APK." >&2
        exit 2
    fi
fi

collect_device_state
write_summary
log "Verification complete"
