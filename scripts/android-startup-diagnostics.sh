#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=env.sh
source "$REPO_ROOT/scripts/env.sh"

PACKAGE_NAME="${PACKAGE_NAME:-app.netpilot.android}"
MAIN_ACTIVITY="${MAIN_ACTIVITY:-app.netpilot.android/.MainActivity}"
APK_PATH="${APK_PATH:-$REPO_ROOT/ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk}"
DURATION_SECONDS="${DURATION_SECONDS:-60}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-startup-diagnostics/$(date +%Y%m%d-%H%M%S)}"
INSTALL_APK=0
LAUNCH_APP=1
CLEAR_LOGCAT=1
GRANT_VPN_APP_OP=0
ADB_SERIAL="${ADB_SERIAL:-${ANDROID_SERIAL:-}}"
APP_DIAGNOSTICS_PATH="${APP_DIAGNOSTICS_PATH:-}"
APP_DIAGNOSTICS_ONLY=0
LOGCAT_CAPTURE_MARKER=""

usage() {
    cat <<'EOF'
Usage: scripts/android-startup-diagnostics.sh [options]

Collect Android-side evidence for NetPilot VPN startup problems.

Options:
  --apk PATH              APK to inspect/install. Defaults to the arm64 release APK.
  --app-diagnostics PATH  Include text copied from the app's "Copy diagnostics" action.
  --app-diagnostics-only PATH
                          Analyze copied app diagnostics without requiring adb/device access.
  --install              Install the APK before collecting diagnostics.
  --duration SECONDS     Logcat capture duration. Default: 60.
  --out DIR              Output directory. Default: tmp/android-startup-diagnostics/<timestamp>.
  --serial SERIAL        adb device serial. Required when multiple devices are online.
  --no-launch            Do not launch NetPilot before log capture.
  --no-clear-logcat      Do not clear logcat before capture.
  --grant-vpn-app-op     Run: adb shell appops set app.netpilot.android ACTIVATE_VPN allow.
  -h, --help             Show this help.

During capture, reproduce the issue in the app, then share the output directory.
EOF
}

while (($#)); do
    case "$1" in
        --apk)
            APK_PATH="$2"
            shift 2
            ;;
        --app-diagnostics)
            APP_DIAGNOSTICS_PATH="$2"
            shift 2
            ;;
        --app-diagnostics-only)
            APP_DIAGNOSTICS_PATH="$2"
            APP_DIAGNOSTICS_ONLY=1
            shift 2
            ;;
        --install)
            INSTALL_APK=1
            shift
            ;;
        --duration)
            DURATION_SECONDS="$2"
            shift 2
            ;;
        --out)
            OUT_DIR="$2"
            shift 2
            ;;
        --serial)
            ADB_SERIAL="$2"
            shift 2
            ;;
        --no-launch)
            LAUNCH_APP=0
            shift
            ;;
        --no-clear-logcat)
            CLEAR_LOGCAT=0
            shift
            ;;
        --grant-vpn-app-op)
            GRANT_VPN_APP_OP=1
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

mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd)"

run_capture() {
    local name="$1"
    shift
    {
        printf '$'
        printf ' %q' "$@"
        printf '\n\n'
        "$@"
    } >"$OUT_DIR/$name" 2>&1 || true
}

run_adb_shell_capture() {
    local name="$1"
    shift
    run_capture "$name" "${ADB[@]}" shell "$@"
}

signal_status() {
    local file="$1"
    local pattern="$2"
    if [[ -f "$file" ]] && grep -Eiq "$pattern" "$file"; then
        echo "present"
    else
        echo "missing"
    fi
}

copy_app_diagnostics() {
    if [[ -z "$APP_DIAGNOSTICS_PATH" ]]; then
        return
    fi
    if [[ ! -f "$APP_DIAGNOSTICS_PATH" ]]; then
        echo "App diagnostics file not found: $APP_DIAGNOSTICS_PATH" >&2
        exit 2
    fi
    local destination="$OUT_DIR/app-diagnostics.txt"
    local temporary="$OUT_DIR/.app-diagnostics.txt.tmp.$$"
    cp "$APP_DIAGNOSTICS_PATH" "$temporary"
    chmod u+w "$temporary"
    mv -f "$temporary" "$destination"
}

app_diagnostic_value() {
    local key="$1"
    local file="$OUT_DIR/app-diagnostics.txt"
    if [[ ! -f "$file" ]]; then
        return
    fi
    awk -F= -v key="$key" '$1 == key {sub(/^[^=]*=/, ""); print; exit}' "$file"
}

positive_int() {
    local value="${1:-}"
    [[ "$value" =~ ^[0-9]+$ ]] && ((value > 0))
}

nonnegative_int() {
    local value="${1:-}"
    [[ "$value" =~ ^[0-9]+$ ]]
}

boolean_value() {
    local value="${1:-}"
    [[ "$value" == "true" || "$value" == "false" ]]
}

app_diagnostic_summary_value() {
    local key="$1"
    local file="$OUT_DIR/app-diagnostics-summary.txt"
    if [[ ! -f "$file" ]]; then
        return
    fi
    awk -F= -v key="$key" '$1 == key {sub(/^[^=]*=/, ""); print; exit}' "$file"
}

single_line_value() {
    printf '%s' "${1:-}" | tr '\r\n=' '   ' | sed -E 's/[[:space:]]+/ /g; s/^ //; s/ $//'
}

append_compiled_rule_source_summary() {
    local file="$1"
    local tool="$REPO_ROOT/ui/flutter/tool/diagnostic_report_check.dart"
    local stdout_file="$OUT_DIR/compiled-rule-source-check.txt"
    local stderr_file="$OUT_DIR/compiled-rule-source-check.stderr.txt"

    if [[ ! -f "$tool" ]]; then
        echo "compiled_rule_source_status=unavailable"
        echo "compiled_rule_source_checker_error=diagnostic_report_check.dart not found"
        return
    fi
    if ! command -v dart >/dev/null 2>&1; then
        echo "compiled_rule_source_status=unavailable"
        echo "compiled_rule_source_checker_error=dart command not found"
        return
    fi

    if (cd "$REPO_ROOT/ui/flutter" && dart run tool/diagnostic_report_check.dart "$file" >"$stdout_file" 2>"$stderr_file"); then
        cat "$stdout_file"
        if [[ -s "$stderr_file" ]]; then
            echo "compiled_rule_source_checker_warning=$(single_line_value "$(head -n 5 "$stderr_file")")"
        fi
    else
        local error_text
        error_text="$(cat "$stdout_file" "$stderr_file" 2>/dev/null | head -n 8)"
        echo "compiled_rule_source_status=unavailable"
        echo "compiled_rule_source_checker_error=$(single_line_value "$error_text")"
    fi
}

write_app_diagnostics_summary() {
    local file="$OUT_DIR/app-diagnostics.txt"
    local summary="$OUT_DIR/app-diagnostics-summary.txt"
    if [[ ! -f "$file" ]]; then
        return
    fi

    local diagnostic_state diagnostic_schema_version diagnostic_features status message service_active tun_active command_server_active
    local android_sdk android_release device_manufacturer device_model device_abis battery_optimization_ignored
    local start_request_elapsed_ms start_request_timeout_ms last_error
    local android_main_watchdog_stall_count android_main_watchdog_last_stall_lag_ms
    local android_main_watchdog_pending android_main_watchdog_pending_lag_ms android_main_watchdog_last_stall_stack
    local android_process_exit_count android_process_exit_1_reason android_process_exit_1_reason_code android_process_exit_1_description
    local flutter_heartbeat_watchdog_stall_count flutter_heartbeat_watchdog_last_stall_age_ms
    local flutter_heartbeat_watchdog_max_stall_age_ms flutter_heartbeat_watchdog_last_stall_busy_phase
    local flutter_previous_session_clean_shutdown flutter_previous_session_tunnel_status flutter_previous_session_max_lag_ms
    local flutter_input_pointer_down_count flutter_input_last_pointer_age_ms
    local flutter_previous_session_input_pointer_down_count flutter_previous_session_since_last_input_ms
    local active_tunnel_snapshot_saved
    local runtime_monitor_skipped_event_count runtime_monitor_pending_event_batches runtime_monitor_dropped_event_batches runtime_monitor_last_error
    local path_probe_results path_probe_ok
    local android_vpn_data_plane_available android_vpn_resource_revision
    local android_vpn_tun_open android_vpn_owning_app_routed_inside_vpn
    local android_vpn_network_monitor_running android_vpn_network_ready
    local android_vpn_underlay_applied android_vpn_system_dns_published
    local android_vpn_network_revision android_vpn_system_dns_server_count
    local android_vpn_socket_protector_attached android_vpn_socket_protector_generation
    local android_vpn_protect_attempt_count
    local android_vpn_protect_success_count android_vpn_protect_failure_count
    local android_vpn_protect_without_owner_count
    local android_vpn_exact_route_available
    local android_vpn_exact_route_running android_vpn_exact_route_ready
    local android_vpn_exact_route_cleanup_pending
    local android_vpn_exact_route_exact_owner_consistent
    local android_vpn_exact_route_exact_tun_generation_consistent
    local android_vpn_exact_route_ready_invariants_satisfied
    local android_vpn_exact_route_route_attempt_count
    local android_vpn_exact_route_route_success_count
    local android_vpn_exact_route_protect_rejected_count
    local android_vpn_exact_route_bind_failure_count
    local android_vpn_exact_route_stale_lease_rejected_count
    local android_vpn_exact_route_invalid_fd_rejected_count
    diagnostic_state="$(app_diagnostic_value diagnostic_state)"
    diagnostic_schema_version="$(app_diagnostic_value diagnostic_schema_version)"
    diagnostic_features="$(app_diagnostic_value diagnostic_features)"
    status="$(app_diagnostic_value status)"
    message="$(app_diagnostic_value message)"
    service_active="$(app_diagnostic_value service_active)"
    tun_active="$(app_diagnostic_value tun_active)"
    command_server_active="$(app_diagnostic_value command_server_active)"
    android_sdk="$(app_diagnostic_value android_sdk)"
    android_release="$(app_diagnostic_value android_release)"
    device_manufacturer="$(app_diagnostic_value device_manufacturer)"
    device_model="$(app_diagnostic_value device_model)"
    device_abis="$(app_diagnostic_value device_abis)"
    battery_optimization_ignored="$(app_diagnostic_value battery_optimization_ignored)"
    start_request_elapsed_ms="$(app_diagnostic_value start_request_elapsed_ms)"
    start_request_timeout_ms="$(app_diagnostic_value start_request_timeout_ms)"
    last_error="$(app_diagnostic_value last_error)"
    android_main_watchdog_stall_count="$(app_diagnostic_value android_main_watchdog_stall_count)"
    android_main_watchdog_last_stall_lag_ms="$(app_diagnostic_value android_main_watchdog_last_stall_lag_ms)"
    android_main_watchdog_last_stall_stack="$(app_diagnostic_value android_main_watchdog_last_stall_stack)"
    android_main_watchdog_pending="$(app_diagnostic_value android_main_watchdog_pending)"
    android_main_watchdog_pending_lag_ms="$(app_diagnostic_value android_main_watchdog_pending_lag_ms)"
    android_process_exit_count="$(app_diagnostic_value android_process_exit_count)"
    android_process_exit_1_reason="$(app_diagnostic_value android_process_exit_1_reason)"
    android_process_exit_1_reason_code="$(app_diagnostic_value android_process_exit_1_reason_code)"
    android_process_exit_1_description="$(app_diagnostic_value android_process_exit_1_description)"
    flutter_heartbeat_watchdog_stall_count="$(app_diagnostic_value flutter_heartbeat_watchdog_stall_count)"
    flutter_heartbeat_watchdog_last_stall_age_ms="$(app_diagnostic_value flutter_heartbeat_watchdog_last_stall_age_ms)"
    flutter_heartbeat_watchdog_max_stall_age_ms="$(app_diagnostic_value flutter_heartbeat_watchdog_max_stall_age_ms)"
    flutter_heartbeat_watchdog_last_stall_busy_phase="$(app_diagnostic_value flutter_heartbeat_watchdog_last_stall_busy_phase)"
    flutter_previous_session_clean_shutdown="$(app_diagnostic_value flutter_previous_session_clean_shutdown)"
    flutter_previous_session_tunnel_status="$(app_diagnostic_value flutter_previous_session_tunnel_status)"
    flutter_previous_session_max_lag_ms="$(app_diagnostic_value flutter_previous_session_max_lag_ms)"
    flutter_input_pointer_down_count="$(app_diagnostic_value flutter_input_pointer_down_count)"
    flutter_input_last_pointer_age_ms="$(app_diagnostic_value flutter_input_last_pointer_age_ms)"
    flutter_previous_session_input_pointer_down_count="$(app_diagnostic_value flutter_previous_session_input_pointer_down_count)"
    flutter_previous_session_since_last_input_ms="$(app_diagnostic_value flutter_previous_session_since_last_input_ms)"
    active_tunnel_snapshot_saved="$(app_diagnostic_value active_tunnel_snapshot_saved)"
    runtime_monitor_skipped_event_count="$(app_diagnostic_value runtime_monitor_skipped_event_count)"
    runtime_monitor_pending_event_batches="$(app_diagnostic_value runtime_monitor_pending_event_batches)"
    runtime_monitor_dropped_event_batches="$(app_diagnostic_value runtime_monitor_dropped_event_batches)"
    runtime_monitor_last_error="$(app_diagnostic_value runtime_monitor_last_error)"
    path_probe_results="$(app_diagnostic_value path_probe_results)"
    path_probe_ok="$(app_diagnostic_value path_probe_ok)"
    android_vpn_data_plane_available="$(app_diagnostic_value android_vpn_data_plane_available)"
    android_vpn_resource_revision="$(app_diagnostic_value android_vpn_resource_revision)"
    android_vpn_tun_open="$(app_diagnostic_value android_vpn_tun_open)"
    android_vpn_owning_app_routed_inside_vpn="$(
        app_diagnostic_value android_vpn_owning_app_routed_inside_vpn
    )"
    android_vpn_network_monitor_running="$(app_diagnostic_value android_vpn_network_monitor_running)"
    android_vpn_network_ready="$(app_diagnostic_value android_vpn_network_ready)"
    android_vpn_underlay_applied="$(app_diagnostic_value android_vpn_underlay_applied)"
    android_vpn_system_dns_published="$(app_diagnostic_value android_vpn_system_dns_published)"
    android_vpn_network_revision="$(app_diagnostic_value android_vpn_network_revision)"
    android_vpn_system_dns_server_count="$(app_diagnostic_value android_vpn_system_dns_server_count)"
    android_vpn_socket_protector_attached="$(app_diagnostic_value android_vpn_socket_protector_attached)"
    android_vpn_socket_protector_generation="$(
        app_diagnostic_value android_vpn_socket_protector_generation
    )"
    android_vpn_protect_attempt_count="$(app_diagnostic_value android_vpn_protect_attempt_count)"
    android_vpn_protect_success_count="$(app_diagnostic_value android_vpn_protect_success_count)"
    android_vpn_protect_failure_count="$(app_diagnostic_value android_vpn_protect_failure_count)"
    android_vpn_protect_without_owner_count="$(app_diagnostic_value android_vpn_protect_without_owner_count)"
    android_vpn_exact_route_available="$(app_diagnostic_value android_vpn_exact_route_available)"
    android_vpn_exact_route_running="$(app_diagnostic_value android_vpn_exact_route_running)"
    android_vpn_exact_route_ready="$(app_diagnostic_value android_vpn_exact_route_ready)"
    android_vpn_exact_route_cleanup_pending="$(
        app_diagnostic_value android_vpn_exact_route_cleanup_pending
    )"
    android_vpn_exact_route_exact_owner_consistent="$(
        app_diagnostic_value android_vpn_exact_route_exact_owner_consistent
    )"
    android_vpn_exact_route_exact_tun_generation_consistent="$(
        app_diagnostic_value android_vpn_exact_route_exact_tun_generation_consistent
    )"
    android_vpn_exact_route_ready_invariants_satisfied="$(
        app_diagnostic_value android_vpn_exact_route_ready_invariants_satisfied
    )"
    android_vpn_exact_route_route_attempt_count="$(
        app_diagnostic_value android_vpn_exact_route_route_attempt_count
    )"
    android_vpn_exact_route_route_success_count="$(
        app_diagnostic_value android_vpn_exact_route_route_success_count
    )"
    android_vpn_exact_route_protect_rejected_count="$(
        app_diagnostic_value android_vpn_exact_route_protect_rejected_count
    )"
    android_vpn_exact_route_bind_failure_count="$(
        app_diagnostic_value android_vpn_exact_route_bind_failure_count
    )"
    android_vpn_exact_route_stale_lease_rejected_count="$(
        app_diagnostic_value android_vpn_exact_route_stale_lease_rejected_count
    )"
    android_vpn_exact_route_invalid_fd_rejected_count="$(
        app_diagnostic_value android_vpn_exact_route_invalid_fd_rejected_count
    )"

    if [[ -z "$diagnostic_state" ]]; then
        case "$status:$message:$service_active:$tun_active:$command_server_active" in
            "starting:requesting VPN start:false:"*) diagnostic_state="start_request_not_delivered" ;;
            "running:"*) 
                if [[ "$tun_active" == "false" ]]; then
                    diagnostic_state="running_without_tun"
                elif [[ "$command_server_active" == "false" ]]; then
                    diagnostic_state="running_without_core"
                fi
                ;;
        esac
    fi
    diagnostic_state="${diagnostic_state:-unknown}"

    {
        echo "NetPilot app diagnostics summary"
        echo "app_diagnostics_file=$file"
        echo "diagnostic_state=$diagnostic_state"
        if [[ -n "$diagnostic_schema_version" ]]; then
            echo "diagnostic_schema_version=$diagnostic_schema_version"
        fi
        if [[ -n "$diagnostic_features" ]]; then
            echo "diagnostic_features=$diagnostic_features"
        fi
        echo "status=${status:-unknown}"
        echo "message=${message:-}"
        echo "service_active=${service_active:-unknown}"
        echo "tun_active=${tun_active:-unknown}"
        echo "command_server_active=${command_server_active:-unknown}"
        if [[ -n "$android_vpn_exact_route_available" ]]; then
            echo "android_vpn_exact_route_available=$android_vpn_exact_route_available"
        fi
        if [[ -n "$android_vpn_exact_route_running" ]]; then
            echo "android_vpn_exact_route_running=$android_vpn_exact_route_running"
        fi
        if [[ -n "$android_vpn_exact_route_ready" ]]; then
            echo "android_vpn_exact_route_ready=$android_vpn_exact_route_ready"
        fi
        if [[ -n "$android_vpn_exact_route_cleanup_pending" ]]; then
            echo "android_vpn_exact_route_cleanup_pending=$android_vpn_exact_route_cleanup_pending"
        fi
        if [[ -n "$android_vpn_exact_route_exact_owner_consistent" ]]; then
            echo "android_vpn_exact_route_exact_owner_consistent=$android_vpn_exact_route_exact_owner_consistent"
        fi
        if [[ -n "$android_vpn_exact_route_exact_tun_generation_consistent" ]]; then
            echo "android_vpn_exact_route_exact_tun_generation_consistent=$android_vpn_exact_route_exact_tun_generation_consistent"
        fi
        if [[ -n "$android_vpn_exact_route_ready_invariants_satisfied" ]]; then
            echo "android_vpn_exact_route_ready_invariants_satisfied=$android_vpn_exact_route_ready_invariants_satisfied"
        fi
        if [[ -n "$android_vpn_exact_route_route_attempt_count" ]]; then
            echo "android_vpn_exact_route_route_attempt_count=$android_vpn_exact_route_route_attempt_count"
        fi
        if [[ -n "$android_vpn_exact_route_route_success_count" ]]; then
            echo "android_vpn_exact_route_route_success_count=$android_vpn_exact_route_route_success_count"
        fi
        if [[ -n "$android_vpn_exact_route_protect_rejected_count" ]]; then
            echo "android_vpn_exact_route_protect_rejected_count=$android_vpn_exact_route_protect_rejected_count"
        fi
        if [[ -n "$android_vpn_exact_route_bind_failure_count" ]]; then
            echo "android_vpn_exact_route_bind_failure_count=$android_vpn_exact_route_bind_failure_count"
        fi
        if [[ -n "$android_vpn_exact_route_stale_lease_rejected_count" ]]; then
            echo "android_vpn_exact_route_stale_lease_rejected_count=$android_vpn_exact_route_stale_lease_rejected_count"
        fi
        if [[ -n "$android_vpn_exact_route_invalid_fd_rejected_count" ]]; then
            echo "android_vpn_exact_route_invalid_fd_rejected_count=$android_vpn_exact_route_invalid_fd_rejected_count"
        fi
        if [[ -n "$android_vpn_data_plane_available" ]]; then
            echo "android_vpn_data_plane_available=$android_vpn_data_plane_available"
        fi
        if [[ -n "$android_vpn_resource_revision" ]]; then
            echo "android_vpn_resource_revision=$android_vpn_resource_revision"
        fi
        if [[ -n "$android_vpn_tun_open" ]]; then
            echo "android_vpn_tun_open=$android_vpn_tun_open"
        fi
        if [[ -n "$android_vpn_owning_app_routed_inside_vpn" ]]; then
            echo "android_vpn_owning_app_routed_inside_vpn=$android_vpn_owning_app_routed_inside_vpn"
        fi
        if [[ -n "$android_vpn_network_monitor_running" ]]; then
            echo "android_vpn_network_monitor_running=$android_vpn_network_monitor_running"
        fi
        if [[ -n "$android_vpn_network_ready" ]]; then
            echo "android_vpn_network_ready=$android_vpn_network_ready"
        fi
        if [[ -n "$android_vpn_underlay_applied" ]]; then
            echo "android_vpn_underlay_applied=$android_vpn_underlay_applied"
        fi
        if [[ -n "$android_vpn_system_dns_published" ]]; then
            echo "android_vpn_system_dns_published=$android_vpn_system_dns_published"
        fi
        if [[ -n "$android_vpn_network_revision" ]]; then
            echo "android_vpn_network_revision=$android_vpn_network_revision"
        fi
        if [[ -n "$android_vpn_system_dns_server_count" ]]; then
            echo "android_vpn_system_dns_server_count=$android_vpn_system_dns_server_count"
        fi
        if [[ -n "$android_vpn_socket_protector_attached" ]]; then
            echo "android_vpn_socket_protector_attached=$android_vpn_socket_protector_attached"
        fi
        if [[ -n "$android_vpn_socket_protector_generation" ]]; then
            echo "android_vpn_socket_protector_generation=$android_vpn_socket_protector_generation"
        fi
        if [[ -n "$android_vpn_protect_attempt_count" ]]; then
            echo "android_vpn_protect_attempt_count=$android_vpn_protect_attempt_count"
        fi
        if [[ -n "$android_vpn_protect_success_count" ]]; then
            echo "android_vpn_protect_success_count=$android_vpn_protect_success_count"
        fi
        if [[ -n "$android_vpn_protect_failure_count" ]]; then
            echo "android_vpn_protect_failure_count=$android_vpn_protect_failure_count"
        fi
        if [[ -n "$android_vpn_protect_without_owner_count" ]]; then
            echo "android_vpn_protect_without_owner_count=$android_vpn_protect_without_owner_count"
        fi
        if [[ -n "$android_sdk" ]]; then
            echo "android_sdk=$android_sdk"
        fi
        if [[ -n "$android_release" ]]; then
            echo "android_release=$android_release"
        fi
        if [[ -n "$device_manufacturer" || -n "$device_model" ]]; then
            echo "device=${device_manufacturer:-} ${device_model:-}"
        fi
        if [[ -n "$device_abis" ]]; then
            echo "device_abis=$device_abis"
        fi
        if [[ -n "$battery_optimization_ignored" ]]; then
            echo "battery_optimization_ignored=$battery_optimization_ignored"
        fi
        if [[ -n "$start_request_elapsed_ms" ]]; then
            echo "start_request_elapsed_ms=$start_request_elapsed_ms"
        fi
        if [[ -n "$start_request_timeout_ms" ]]; then
            echo "start_request_timeout_ms=$start_request_timeout_ms"
        fi
        if [[ -n "$last_error" ]]; then
            echo "last_error=$last_error"
        fi
        if [[ -n "$android_main_watchdog_stall_count" ]]; then
            echo "android_main_watchdog_stall_count=$android_main_watchdog_stall_count"
        fi
        if [[ -n "$android_main_watchdog_last_stall_lag_ms" ]]; then
            echo "android_main_watchdog_last_stall_lag_ms=$android_main_watchdog_last_stall_lag_ms"
        fi
        if [[ -n "$android_main_watchdog_last_stall_stack" ]]; then
            echo "android_main_watchdog_last_stall_stack=$android_main_watchdog_last_stall_stack"
        fi
        if [[ -n "$android_main_watchdog_pending" ]]; then
            echo "android_main_watchdog_pending=$android_main_watchdog_pending"
        fi
        if [[ -n "$android_main_watchdog_pending_lag_ms" ]]; then
            echo "android_main_watchdog_pending_lag_ms=$android_main_watchdog_pending_lag_ms"
        fi
        if [[ -n "$android_process_exit_count" ]]; then
            echo "android_process_exit_count=$android_process_exit_count"
        fi
        if [[ -n "$android_process_exit_1_reason" ]]; then
            echo "android_process_exit_1_reason=$android_process_exit_1_reason"
        fi
        if [[ -n "$android_process_exit_1_reason_code" ]]; then
            echo "android_process_exit_1_reason_code=$android_process_exit_1_reason_code"
        fi
        if [[ -n "$android_process_exit_1_description" ]]; then
            echo "android_process_exit_1_description=$android_process_exit_1_description"
        fi
        if [[ -n "$flutter_heartbeat_watchdog_stall_count" ]]; then
            echo "flutter_heartbeat_watchdog_stall_count=$flutter_heartbeat_watchdog_stall_count"
        fi
        if [[ -n "$flutter_heartbeat_watchdog_last_stall_age_ms" ]]; then
            echo "flutter_heartbeat_watchdog_last_stall_age_ms=$flutter_heartbeat_watchdog_last_stall_age_ms"
        fi
        if [[ -n "$flutter_heartbeat_watchdog_max_stall_age_ms" ]]; then
            echo "flutter_heartbeat_watchdog_max_stall_age_ms=$flutter_heartbeat_watchdog_max_stall_age_ms"
        fi
        if [[ -n "$flutter_heartbeat_watchdog_last_stall_busy_phase" ]]; then
            echo "flutter_heartbeat_watchdog_last_stall_busy_phase=$flutter_heartbeat_watchdog_last_stall_busy_phase"
        fi
        if [[ -n "$flutter_input_pointer_down_count" ]]; then
            echo "flutter_input_pointer_down_count=$flutter_input_pointer_down_count"
        fi
        if [[ -n "$flutter_input_last_pointer_age_ms" ]]; then
            echo "flutter_input_last_pointer_age_ms=$flutter_input_last_pointer_age_ms"
        fi
        if [[ -n "$flutter_previous_session_clean_shutdown" ]]; then
            echo "flutter_previous_session_clean_shutdown=$flutter_previous_session_clean_shutdown"
        fi
        if [[ -n "$flutter_previous_session_tunnel_status" ]]; then
            echo "flutter_previous_session_tunnel_status=$flutter_previous_session_tunnel_status"
        fi
        if [[ -n "$flutter_previous_session_max_lag_ms" ]]; then
            echo "flutter_previous_session_max_lag_ms=$flutter_previous_session_max_lag_ms"
        fi
        if [[ -n "$flutter_previous_session_input_pointer_down_count" ]]; then
            echo "flutter_previous_session_input_pointer_down_count=$flutter_previous_session_input_pointer_down_count"
        fi
        if [[ -n "$flutter_previous_session_since_last_input_ms" ]]; then
            echo "flutter_previous_session_since_last_input_ms=$flutter_previous_session_since_last_input_ms"
        fi
        if [[ -n "$active_tunnel_snapshot_saved" ]]; then
            echo "active_tunnel_snapshot_saved=$active_tunnel_snapshot_saved"
        fi
        if [[ -n "$runtime_monitor_skipped_event_count" ]]; then
            echo "runtime_monitor_skipped_event_count=$runtime_monitor_skipped_event_count"
        fi
        if [[ -n "$runtime_monitor_pending_event_batches" ]]; then
            echo "runtime_monitor_pending_event_batches=$runtime_monitor_pending_event_batches"
        fi
        if [[ -n "$runtime_monitor_dropped_event_batches" ]]; then
            echo "runtime_monitor_dropped_event_batches=$runtime_monitor_dropped_event_batches"
        fi
        if [[ -n "$runtime_monitor_last_error" ]]; then
            echo "runtime_monitor_last_error=$runtime_monitor_last_error"
        fi
        if [[ -n "$path_probe_results" ]]; then
            echo "path_probe_results=$path_probe_results"
        fi
        if [[ -n "$path_probe_ok" ]]; then
            echo "path_probe_ok=$path_probe_ok"
        fi
        append_compiled_rule_source_summary "$file"
        echo
        if positive_int "$android_main_watchdog_stall_count" || positive_int "$android_main_watchdog_last_stall_lag_ms"; then
            local watchdog_stack_lc
            watchdog_stack_lc="$(printf '%s' "$android_main_watchdog_last_stall_stack" | tr '[:upper:]' '[:lower:]')"
            if [[ "$watchdog_stack_lc" == *"surfacedestroyed"* || "$watchdog_stack_lc" == *"nativesurfacedestroyed"* || "$watchdog_stack_lc" == *"setwindowstopped"* || "$watchdog_stack_lc" == *"windowmanagerglobal.setstoppedstate"* ]]; then
                echo "freeze_evidence=android_window_teardown_stall"
                echo "freeze_interpretation=Android main thread stalled while Flutter Surface/window teardown was running. If you manually killed NetPilot after it became unresponsive, this is likely end-of-session evidence, not the original freeze cause."
                echo "freeze_next_action=Use flutter_input_* and flutter_previous_session_input_* fields from the next schema to determine whether taps reached Flutter before the manual kill."
            else
                echo "freeze_evidence=android_main_thread_stall"
                echo "freeze_interpretation=Android main thread was unresponsive. This points to a native/UI thread stall rather than only network routing failure."
                echo "freeze_next_action=Inspect android_main_watchdog fields, ApplicationExitInfo, and main-thread operations around diagnostics export, file I/O, service status, and permission dialogs."
            fi
            echo
        elif [[ "$android_main_watchdog_pending" == "true" ]] && positive_int "$android_main_watchdog_pending_lag_ms"; then
            echo "freeze_evidence=android_main_thread_pending"
            echo "freeze_interpretation=Android main thread watchdog had an unacknowledged ping when diagnostics were exported."
            echo "freeze_next_action=Reproduce once more and compare pending_lag_ms with flutter heartbeat lag and process exit reason."
            echo
        elif positive_int "$flutter_heartbeat_watchdog_stall_count" || positive_int "$flutter_heartbeat_watchdog_last_stall_age_ms"; then
            echo "freeze_evidence=flutter_heartbeat_watchdog_stall"
            echo "freeze_interpretation=Flutter stopped sending foreground heartbeats. If android_main_watchdog did not stall, this points to Flutter UI isolate/rendering work or a stuck platform-channel call."
            echo "freeze_next_action=Inspect flutter heartbeat busy phase, frame counters, pending Android request fields, and runtime monitor backpressure counters."
            echo
        elif positive_int "$android_process_exit_count" && [[ -n "$android_process_exit_1_reason" ]]; then
            echo "freeze_evidence=android_process_exit"
            local exit_description_lc
            exit_description_lc="$(printf '%s' "$android_process_exit_1_description" | tr '[:upper:]' '[:lower:]')"
            if [[ "$exit_description_lc" == *"o-stop"* || "$exit_description_lc" == *"o-kill"* || "$exit_description_lc" == *"stop app"* ]]; then
                echo "freeze_interpretation=Android recorded that the previous NetPilot process was stopped by system/vendor policy: $android_process_exit_1_description."
                echo "freeze_next_action=If you manually closed NetPilot after the page became unresponsive, this may only explain how the previous session ended, not the original freeze cause. Reproduce with adb logcat if possible and check OPPO/ColorOS background, battery, task-manager, and app-stop behavior."
            else
                echo "freeze_interpretation=Android recorded a previous process exit reason: $android_process_exit_1_reason."
                echo "freeze_next_action=If reason is anr/crash/crash_native/low_memory, inspect logcat and native crash traces. If user_requested/user_stopped, the app was explicitly stopped."
            fi
            echo
        elif [[ "$flutter_previous_session_clean_shutdown" == "false" && "$flutter_previous_session_tunnel_status" == "running" ]]; then
            echo "freeze_evidence=flutter_previous_session_interrupted"
            echo "freeze_interpretation=Previous Flutter session ended without a clean shutdown marker while VPN was running."
            echo "freeze_next_action=Compare Flutter heartbeat gaps with Android main watchdog and process exit fields to determine whether this was UI isolate stall, native main-thread stall, or process termination."
            echo
        fi
        if positive_int "$flutter_previous_session_input_pointer_down_count"; then
            echo "input_evidence=previous_session_touch_input"
            echo "input_interpretation=Previous session recorded touch input before it ended; if the page did not respond, the exported input timings help distinguish Flutter-handled taps from Android/window input delivery failure."
            if [[ -n "$flutter_previous_session_since_last_input_ms" ]]; then
                echo "input_since_last_ms=$flutter_previous_session_since_last_input_ms"
            fi
            echo
        fi
        if positive_int "$runtime_monitor_dropped_event_batches"; then
            echo "runtime_evidence=runtime_monitor_backpressure"
            echo "runtime_interpretation=Connection events arrived faster than the runtime monitor could process them, so some batches were dropped to keep the UI responsive."
            echo "runtime_next_action=Inspect runtime observations by domain/path and reduce high-frequency diagnostic refreshes before treating this as a routing failure."
            echo
        fi
        if [[ "$status" == "running" ]]; then
            local data_plane_breakpoint
            local exact_route_missing_fields
            local -a missing_exact_route_fields=()
            if [[ "$android_vpn_exact_route_available" != "true" ]]; then
                missing_exact_route_fields+=("android_vpn_exact_route_available")
            fi
            if ! boolean_value "$android_vpn_exact_route_running"; then
                missing_exact_route_fields+=("android_vpn_exact_route_running")
            fi
            if ! boolean_value "$android_vpn_exact_route_ready"; then
                missing_exact_route_fields+=("android_vpn_exact_route_ready")
            fi
            if ! boolean_value "$android_vpn_exact_route_cleanup_pending"; then
                missing_exact_route_fields+=("android_vpn_exact_route_cleanup_pending")
            fi
            if ! boolean_value "$android_vpn_exact_route_exact_owner_consistent"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_exact_owner_consistent"
                )
            fi
            if ! boolean_value "$android_vpn_exact_route_exact_tun_generation_consistent"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_exact_tun_generation_consistent"
                )
            fi
            if ! boolean_value "$android_vpn_exact_route_ready_invariants_satisfied"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_ready_invariants_satisfied"
                )
            fi
            if ! nonnegative_int "$android_vpn_exact_route_route_attempt_count"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_route_attempt_count"
                )
            fi
            if ! nonnegative_int "$android_vpn_exact_route_route_success_count"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_route_success_count"
                )
            fi
            if ! nonnegative_int "$android_vpn_exact_route_protect_rejected_count"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_protect_rejected_count"
                )
            fi
            if ! nonnegative_int "$android_vpn_exact_route_bind_failure_count"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_bind_failure_count"
                )
            fi
            if ! nonnegative_int "$android_vpn_exact_route_stale_lease_rejected_count"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_stale_lease_rejected_count"
                )
            fi
            if ! nonnegative_int "$android_vpn_exact_route_invalid_fd_rejected_count"; then
                missing_exact_route_fields+=(
                    "android_vpn_exact_route_invalid_fd_rejected_count"
                )
            fi
            exact_route_missing_fields="$(
                IFS=,
                echo "${missing_exact_route_fields[*]}"
            )"
            if [[ -n "$exact_route_missing_fields" ]]; then
                data_plane_breakpoint="exact_route_missing"
            elif [[ "$android_vpn_exact_route_cleanup_pending" == "true" ]]; then
                data_plane_breakpoint="cleanup_pending"
            elif [[ "$android_vpn_exact_route_exact_owner_consistent" != "true" ]]; then
                data_plane_breakpoint="owner_mismatch"
            elif [[ "$android_vpn_exact_route_exact_tun_generation_consistent" != "true" ]]; then
                data_plane_breakpoint="tun_generation_mismatch"
            elif [[ "$android_vpn_exact_route_running" != "true" ]]; then
                data_plane_breakpoint="exact_route_not_running"
            elif [[ "$android_vpn_exact_route_ready" != "true" ]]; then
                data_plane_breakpoint="exact_route_not_ready"
            elif [[ "$android_vpn_exact_route_ready_invariants_satisfied" != "true" ]]; then
                data_plane_breakpoint="ready_invariants_failed"
            elif positive_int "$android_vpn_exact_route_protect_rejected_count"; then
                data_plane_breakpoint="route_protect_failed"
            elif positive_int "$android_vpn_exact_route_bind_failure_count"; then
                data_plane_breakpoint="route_bind_failed"
            elif positive_int "$android_vpn_exact_route_stale_lease_rejected_count"; then
                data_plane_breakpoint="route_stale_lease_rejected"
            elif positive_int "$android_vpn_exact_route_invalid_fd_rejected_count"; then
                data_plane_breakpoint="route_invalid_fd_rejected"
            elif [[ "$android_vpn_exact_route_route_attempt_count" == "0" ]]; then
                data_plane_breakpoint="no_exact_route_socket_observed"
            elif [[ "$android_vpn_exact_route_route_success_count" == "0" ]]; then
                data_plane_breakpoint="no_exact_route_socket_succeeded"
            elif [[ "$android_vpn_owning_app_routed_inside_vpn" == "false" ]]; then
                data_plane_breakpoint="mihomo_system_stack_owner_excluded"
            else
                data_plane_breakpoint="exact_route_ready_end_to_end_unverified"
            fi
            echo "android_vpn_data_plane_breakpoint=$data_plane_breakpoint"
            case "$data_plane_breakpoint" in
                exact_route_missing)
                    echo "android_vpn_exact_route_missing_fields=$exact_route_missing_fields"
                    echo "android_vpn_data_plane_missing_fields=$exact_route_missing_fields"
                    echo "android_vpn_data_plane_interpretation=Exact physical-route evidence is missing or malformed. Legacy OP218 ready fields remain readable for compatibility but are not exact-route proof."
                    ;;
                cleanup_pending)
                    echo "android_vpn_data_plane_interpretation=The exact physical-route owner still has a cleanup obligation; it cannot prove a settled running route."
                    ;;
                owner_mismatch)
                    echo "android_vpn_data_plane_interpretation=Command, monitor, TUN, and declared session ownership do not agree for the exact physical route."
                    ;;
                tun_generation_mismatch)
                    echo "android_vpn_data_plane_interpretation=The exact physical-route TUN generation does not match the current TUN resource generation."
                    ;;
                exact_route_not_running)
                    echo "android_vpn_data_plane_interpretation=The app lifecycle says running, but the exact physical-route runtime is not running."
                    ;;
                exact_route_not_ready)
                    echo "android_vpn_data_plane_interpretation=The exact physical-route transaction has not committed a ready route."
                    ;;
                ready_invariants_failed)
                    echo "android_vpn_data_plane_interpretation=The exact physical route reports ready, but its owner, TUN, network, DNS, revision, or cleanup invariants are not all satisfied."
                    ;;
                route_protect_failed)
                    echo "android_vpn_data_plane_interpretation=At least one exact-route upstream socket was rejected by VpnService.protect()."
                    ;;
                route_bind_failed)
                    echo "android_vpn_data_plane_interpretation=At least one exact-route upstream socket could not be duplicated or bound to the committed Android Network."
                    ;;
                route_stale_lease_rejected)
                    echo "android_vpn_data_plane_interpretation=At least one upstream socket used a stale committed-route lease and was rejected."
                    ;;
                route_invalid_fd_rejected)
                    echo "android_vpn_data_plane_interpretation=At least one exact-route socket request carried an invalid file descriptor."
                    ;;
                no_exact_route_socket_observed)
                    echo "android_vpn_data_plane_interpretation=The exact route is ready, but no Mihomo upstream socket has attempted protect plus Network.bindSocket on this route."
                    ;;
                no_exact_route_socket_succeeded)
                    echo "android_vpn_data_plane_interpretation=Exact-route socket attempts exist, but none has completed protect plus Network.bindSocket successfully."
                    ;;
                mihomo_system_stack_owner_excluded)
                    echo "android_vpn_data_plane_interpretation=The exact route is ready, but the Mihomo system-stack owner UID is reported outside the VPN."
                    ;;
                *)
                    echo "android_vpn_data_plane_interpretation=The exact route and at least one route-scoped upstream socket are ready; this still does not prove DNS answers or packet return to an external app."
                    ;;
            esac
            echo
        fi
        case "$diagnostic_state" in
            start_request_not_delivered)
                echo "interpretation=Flutter requested VPN start, but Android has not delivered the request to NetpilotVpnService."
                echo "next_action=Retry once. If repeated, inspect app background restrictions, battery optimization, foreground service permission, app ops, package service declaration, and logcat service_start_command."
                ;;
            waiting_system_vpn_confirmation)
                echo "interpretation=Android is waiting for the system VPN confirmation dialog."
                echo "next_action=Confirm the system VPN dialog. If hidden, return to NetPilot or Android recent apps and check whether the dialog is behind the app."
                ;;
            vpn_core_start_timeout)
                echo "interpretation=NetpilotVpnService started, but Mihomo or external TUN setup did not finish."
                echo "next_action=Inspect compile warnings, Mihomo config/controller/TUN logs, tunnel_start_watchdog, VPN permission errors, and system DNS synchronization."
                ;;
            vpn_permission_denied)
                echo "interpretation=The system VPN dialog was cancelled or denied."
                echo "next_action=Start VPN again and confirm the Android system VPN prompt."
                ;;
            running_without_tun)
                echo "interpretation=The app reports running, but Android TUN is not active."
                echo "next_action=Stop and retry. Inspect VpnService establish errors and copied diagnostics events."
                ;;
            running_without_core)
                echo "interpretation=The app reports running, but the Mihomo runtime lease is not active. The stable command_server_active field now represents that embedded-engine lease."
                echo "next_action=Inspect Mihomo validation/load, loopback controller, external TUN, default-network DNS, and durable reload logs."
                ;;
            path_probe_all_failed)
                echo "interpretation=VPN is running, but all candidate path probes failed."
                echo "next_action=Try another probe URL and inspect candidate paths, Android system DNS synchronization, direct connectivity, and proxy group health."
                ;;
            path_probe_partial_failure)
                echo "interpretation=Legacy diagnostic state: VPN has at least one usable path and at least one failed candidate path."
                echo "next_action=Treat this as path detail, not a runtime failure. Only path_probe_all_failed requires startup-level troubleshooting."
                ;;
            running_data_plane_unverified)
                echo "interpretation=Android VPN, TUN, and the Mihomo control plane are running, but DNS resolution and real traffic have not been verified."
                echo "next_action=Run the in-app path probe, then reproduce the website request and inspect live connections. Resource readiness alone does not prove that the data plane works."
                ;;
            ready)
                if positive_int "$path_probe_results" && [[ "$path_probe_ok" == "$path_probe_results" ]]; then
                    echo "interpretation=Legacy ready state includes a successful path probe, but it is not exact physical-route proof and does not establish a healthy VPN runtime."
                    echo "next_action=Use android_vpn_data_plane_breakpoint and android_vpn_exact_route_* evidence, then reproduce the website request and inspect exact-session live connections."
                else
                    echo "interpretation=Legacy ready state only reports historical resource readiness; exact physical-route evidence, DNS resolution, and real traffic remain unverified."
                    echo "next_action=Collect a current report with android_vpn_exact_route_* fields, run the in-app path probe, then reproduce the website request and inspect exact-session live connections."
                fi
                ;;
            stopped)
                echo "interpretation=The copied app state was exported while VPN was stopped."
                echo "next_action=If this log was exported after a freeze or restart, use the freeze_evidence, Android process exit, and previous Flutter session fields above."
                ;;
            starting)
                echo "interpretation=The Android VPN service accepted startup, but TUN and the native runtime had not settled when diagnostics were exported."
                echo "next_action=If startup remains pending for 135 seconds, retry with an AOT build and inspect the durable-dispatch stage events in a new diagnostic export."
                ;;
            *)
                echo "interpretation=No known diagnostic_state was found in the copied app diagnostics."
                echo "next_action=Copy diagnostics again after reproducing the issue, or collect adb logcat with this script."
                ;;
        esac
        echo
        awk -F= '/^event_[0-9]+=/{print}' "$file" | tail -n 6
    } >"$summary"
}

summarize_startup_logs() {
    local logcat_file="$OUT_DIR/logcat.txt"
    local window_file="$OUT_DIR/logcat-window.txt"
    local filtered_file="$OUT_DIR/logcat-netpilot.txt"
    local signals_file="$OUT_DIR/startup-signals.txt"
    local anchors_file="$OUT_DIR/.logcat-netpilot-anchors.txt"
    local package_regex="${PACKAGE_NAME//./\\.}"
    local package_lc="${PACKAGE_NAME,,}"
    local capture_boundary="missing"
    local package_pids=""

    if [[ ! -f "$logcat_file" ]]; then
        echo "logcat.txt was not captured" >"$signals_file"
        return
    fi

    : >"$window_file"
    if [[ -n "$LOGCAT_CAPTURE_MARKER" ]] && grep -Fq "$LOGCAT_CAPTURE_MARKER" "$logcat_file"; then
        capture_boundary="present"
        awk -v marker="$LOGCAT_CAPTURE_MARKER" '
            found || index($0, marker) { found = 1; print }
        ' "$logcat_file" >"$window_file"
    fi

    grep -Ei \
        "NetPilot|Netpilot|${package_regex}|Mihomo|libbox|sing-box" \
        "$window_file" >"$anchors_file" 2>/dev/null || true
    package_pids="$({
        for file in "$OUT_DIR/app-pid-before-logcat.txt" "$OUT_DIR/app-pid-after-logcat.txt"; do
            if [[ -f "$file" ]]; then
                awk '/^[[:space:]]*[0-9]+([[:space:]]+[0-9]+)*[[:space:]]*$/ {
                    for (field = 1; field <= NF; field++) print $field
                }' "$file"
            fi
        done
        awk '$3 ~ /^[0-9]+$/ { print $3 }' "$anchors_file"
    } | sort -un | paste -sd, -)"

    awk -v package_name="$package_lc" -v pid_csv="$package_pids" '
        BEGIN {
            count = split(pid_csv, values, ",")
            for (item = 1; item <= count; item++) {
                if (values[item] != "") wanted_pid[values[item]] = 1
            }
        }
        {
            line = tolower($0)
            explicit_app_line = index(line, "netpilot") ||
                index(line, package_name) ||
                index(line, "mihomo") ||
                index(line, "libbox") ||
                index(line, "sing-box")
            if (explicit_app_line || ($3 in wanted_pid)) print
        }
    ' "$window_file" >"$filtered_file"
    rm -f "$anchors_file"

    {
        echo "NetPilot startup signal summary"
        echo "logcat_file=$logcat_file"
        echo "logcat_window_file=$window_file"
        echo "filtered_logcat_file=$filtered_file"
        echo "capture_boundary=$capture_boundary"
        echo "package_pids=${package_pids:-none}"
        echo
        echo "activity_launch=$(signal_status "$OUT_DIR/launch.txt" "Starting|Warning|Error|Exception")"
        echo "service_created=$(signal_status "$filtered_file" "NetpilotVpnService.*service created|service created")"
        echo "service_start_command=$(signal_status "$filtered_file" "NetpilotVpnService.*onStartCommand|onStartCommand action")"
        echo "foreground_service_active=$(signal_status "$filtered_file" "foreground service active")"
        echo "start_request_watchdog=$(signal_status "$filtered_file" "start request watchdog fired|Android did not deliver VpnService start")"
        echo "tunnel_start_watchdog=$(signal_status "$filtered_file" "tunnel startup watchdog fired|VPN startup did not finish")"
        echo "vpn_permission_issue=$(signal_status "$filtered_file" "missing VPN permission|vpn permission|ACTIVATE_VPN|BIND_VPN")"
        echo "foreground_service_issue=$(signal_status "$filtered_file" "start foreground failed|ForegroundServiceStartNotAllowedException|foreground service")"
        echo "native_crash=$(signal_status "$filtered_file" "AndroidRuntime|FATAL EXCEPTION|SIGSEGV|panic")"
        echo "mihomo=$(signal_status "$filtered_file" "Mihomo|mihomo runtime|Mihomo TUN|Mihomo controller")"
        echo "legacy_sing_box_or_libbox=$(signal_status "$filtered_file" "libbox|sing-box|starting libbox command server")"
        if [[ -f "$OUT_DIR/app-diagnostics-summary.txt" ]]; then
            echo "app_diagnostic_state=$(app_diagnostic_summary_value diagnostic_state)"
            echo "app_diagnostics_summary=$OUT_DIR/app-diagnostics-summary.txt"
        fi
        echo
        echo "If service_start_command is missing while the UI shows requesting VPN start,"
        echo "focus on Android service delivery, foreground service restrictions, app ops,"
        echo "and package/service declarations. Check services-after.txt and appops-after.txt."
    } >"$signals_file"
}

copy_app_diagnostics
write_app_diagnostics_summary

if ((APP_DIAGNOSTICS_ONLY)); then
    {
        echo "NetPilot Android startup diagnostics"
        echo "captured_at=$(date -Is)"
        echo "repo_root=$REPO_ROOT"
        echo "mode=app-diagnostics-only"
        echo "app_diagnostics_path=$APP_DIAGNOSTICS_PATH"
        echo
        echo "Output directory:"
        echo "$OUT_DIR"
        echo
        echo "Key files:"
        echo "- app-diagnostics.txt"
        echo "- app-diagnostics-summary.txt"
    } | tee "$OUT_DIR/summary.txt"
    exit 0
fi

if ! command -v adb >/dev/null 2>&1; then
    echo "adb is not available. Run through scripts/env.sh or install Android platform-tools." >&2
    exit 2
fi

mapfile -t ONLINE_DEVICES < <(adb devices -l | awk 'NR > 1 && $2 == "device" {print $1}')
if [[ -z "$ADB_SERIAL" ]]; then
    if ((${#ONLINE_DEVICES[@]} == 0)); then
        echo "No online Android device or emulator found." >&2
        adb devices -l >&2 || true
        exit 2
    fi
    if ((${#ONLINE_DEVICES[@]} > 1)); then
        echo "Multiple online devices found. Pass --serial or set ANDROID_SERIAL." >&2
        adb devices -l >&2 || true
        exit 2
    fi
    ADB_SERIAL="${ONLINE_DEVICES[0]}"
fi

ADB=(adb -s "$ADB_SERIAL")

{
    echo "NetPilot Android startup diagnostics"
    echo "captured_at=$(date -Is)"
    echo "repo_root=$REPO_ROOT"
    echo "adb_serial=$ADB_SERIAL"
    echo "package=$PACKAGE_NAME"
    echo "main_activity=$MAIN_ACTIVITY"
    echo "duration_seconds=$DURATION_SECONDS"
    echo "apk_path=$APK_PATH"
    if [[ -n "$APP_DIAGNOSTICS_PATH" ]]; then
        echo "app_diagnostics_path=$APP_DIAGNOSTICS_PATH"
    fi
} >"$OUT_DIR/summary.txt"

run_capture "adb-devices.txt" adb devices -l
run_capture "host-flutter-version.txt" flutter --version
run_capture "host-java-version.txt" java -version

if [[ -f "$APK_PATH" ]]; then
    {
        ls -lh "$APK_PATH"
        sha256sum "$APK_PATH"
    } >"$OUT_DIR/apk.txt" 2>&1 || true
else
    echo "APK not found: $APK_PATH" >"$OUT_DIR/apk.txt"
fi

if ((INSTALL_APK)); then
    run_capture "adb-install.txt" "${ADB[@]}" install -r "$APK_PATH"
fi

if ((GRANT_VPN_APP_OP)); then
    run_capture "appops-grant-vpn.txt" "${ADB[@]}" shell appops set "$PACKAGE_NAME" ACTIVATE_VPN allow
fi

run_capture "device-props.txt" "${ADB[@]}" shell getprop
run_adb_shell_capture "package-dumpsys.txt" dumpsys package "$PACKAGE_NAME"
run_adb_shell_capture "appops-before.txt" appops get "$PACKAGE_NAME"
run_adb_shell_capture "activity-top-before.txt" dumpsys activity top
run_adb_shell_capture "services-before.txt" dumpsys activity services "$PACKAGE_NAME"

if ((CLEAR_LOGCAT)); then
    if ! "${ADB[@]}" logcat -c >/dev/null 2>&1; then
        echo "logcat clear failed; the explicit capture marker will still fence historical entries" >>"$OUT_DIR/summary.txt"
    fi
fi

LOGCAT_CAPTURE_MARKER="netpilot-diagnostics-start-$(date +%s)-$$"
run_adb_shell_capture "logcat-marker.txt" log -p i -t NetpilotDiagnostics "$LOGCAT_CAPTURE_MARKER"

if ((LAUNCH_APP)); then
    run_capture "launch.txt" "${ADB[@]}" shell am start -n "$MAIN_ACTIVITY"
fi

run_adb_shell_capture "app-pid-before-logcat.txt" pidof "$PACKAGE_NAME"

echo "Capturing logcat for ${DURATION_SECONDS}s. Reproduce VPN startup now..." | tee -a "$OUT_DIR/summary.txt"
set +e
timeout "${DURATION_SECONDS}s" "${ADB[@]}" logcat -v threadtime >"$OUT_DIR/logcat.txt" 2>&1
LOGCAT_STATUS=$?
set -e
if [[ $LOGCAT_STATUS -ne 0 && $LOGCAT_STATUS -ne 124 ]]; then
    echo "logcat exited with status $LOGCAT_STATUS" >>"$OUT_DIR/summary.txt"
fi

run_adb_shell_capture "app-pid-after-logcat.txt" pidof "$PACKAGE_NAME"
summarize_startup_logs

run_adb_shell_capture "appops-after.txt" appops get "$PACKAGE_NAME"
run_adb_shell_capture "activity-top-after.txt" dumpsys activity top
run_adb_shell_capture "services-after.txt" dumpsys activity services "$PACKAGE_NAME"
run_adb_shell_capture "notification-after.txt" dumpsys notification
run_adb_shell_capture "connectivity-after.txt" dumpsys connectivity

{
    echo
    echo "Output directory:"
    echo "$OUT_DIR"
    echo
    echo "Key files:"
    echo "- summary.txt"
    echo "- startup-signals.txt"
    if [[ -f "$OUT_DIR/app-diagnostics-summary.txt" ]]; then
        echo "- app-diagnostics-summary.txt"
    fi
    echo "- logcat-netpilot.txt"
    echo "- logcat.txt"
    echo "- services-after.txt"
    echo "- appops-after.txt"
    echo "- package-dumpsys.txt"
} | tee -a "$OUT_DIR/summary.txt"
