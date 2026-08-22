#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=env.sh
source "$REPO_ROOT/scripts/env.sh"

PACKAGE_NAME="${PACKAGE_NAME:-app.netpilot.android}"
MAIN_ACTIVITY="${MAIN_ACTIVITY:-app.netpilot.android/.MainActivity}"
APK_PATH="${APK_PATH:-$REPO_ROOT/ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-preflight/$(date +%Y%m%d-%H%M%S)}"
ADB_SERIAL="${ADB_SERIAL:-${ANDROID_SERIAL:-}}"
ADB_BIN="${ADB_BIN:-adb}"
INSTALL_APK=0
LAUNCH_APP=0
REQUIRE_RELEASE_SIGNATURE=0
REQUIRE_DEVICE=0
EXPECTED_CERT_SHA256="${NETPILOT_ANDROID_CERT_SHA256:-}"

usage() {
    cat <<'EOF'
Usage: scripts/android-preflight.sh [options]

Check whether the current NetPilot APK and connected Android device are ready
for real VPN/TUN validation. The default mode is read-only: it does not install
or launch the app.

Options:
  --apk PATH          APK to inspect. Defaults to the arm64 release APK.
  --out DIR           Output directory. Default: tmp/android-preflight/<timestamp>.
  --serial SERIAL     adb device serial. Required when multiple devices are online.
  --install           Install the APK before checking installed package state.
  --launch            Launch the app after checking package state.
  --require-device    Fail unless one online device has the exact APK installed
                      and the device preflight reaches device_preflight_ready.
  --require-release-signature
                       Require the APK to match NETPILOT_ANDROID_CERT_SHA256.
  --expected-cert-sha256 SHA256
                       Expected release signer fingerprint; implies signature requirement.
  -h, --help          Show this help.
EOF
}

while (($#)); do
    case "$1" in
        --apk)
            APK_PATH="$2"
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
        --install)
            INSTALL_APK=1
            shift
            ;;
        --launch)
            LAUNCH_APP=1
            shift
            ;;
        --require-device)
            REQUIRE_DEVICE=1
            shift
            ;;
        --require-release-signature)
            REQUIRE_RELEASE_SIGNATURE=1
            shift
            ;;
        --expected-cert-sha256)
            REQUIRE_RELEASE_SIGNATURE=1
            EXPECTED_CERT_SHA256="$2"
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

if [[ -n "$ADB_SERIAL" &&
    ! "$ADB_SERIAL" =~ ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$ ]]; then
    echo "--serial must be one safe adb serial." >&2
    exit 2
fi

mkdir -p "$OUT_DIR"

run_capture_status() {
    local name="$1"
    shift
    {
        printf '$'
        printf ' %q' "$@"
        printf '\n\n'
        "$@"
    } >"$OUT_DIR/$name" 2>&1
}

run_capture() {
    run_capture_status "$@" || true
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

human_bytes() {
    local bytes="${1:-0}"
    awk -v bytes="$bytes" 'BEGIN {
        split("B KiB MiB GiB", units, " ");
        value = bytes + 0;
        unit = 1;
        while (value >= 1024 && unit < 4) {
            value = value / 1024;
            unit++;
        }
        if (unit == 1) {
            printf "%d %s", value, units[unit];
        } else {
            printf "%.1f %s", value, units[unit];
        }
    }'
}

first_aapt() {
    if [[ -n "${NETPILOT_AAPT_BIN:-}" ]]; then
        if [[ -x "$NETPILOT_AAPT_BIN" ]]; then
            printf '%s\n' "$NETPILOT_AAPT_BIN"
        fi
        return
    fi
    if command -v aapt >/dev/null 2>&1; then
        command -v aapt
        return
    fi
    find "$ANDROID_HOME/build-tools" -name aapt -type f 2>/dev/null | sort | tail -n 1
}

write_apk_report() {
    local report="$OUT_DIR/apk-report.txt"
    {
        echo "apk_path=$APK_PATH"
        if [[ ! -f "$APK_PATH" ]]; then
            echo "apk_exists=false"
            echo "apk_next_action=Run make release-apk, or pass --apk PATH."
            return
        fi

        local size sha aapt_bin
        size="$(stat -c '%s' "$APK_PATH")"
        sha="$(sha256sum "$APK_PATH" | awk '{print $1}')"
        echo "apk_exists=true"
        echo "apk_size_bytes=$size"
        echo "apk_size_human=$(human_bytes "$size")"
        echo "apk_sha256=$sha"
        if ((REQUIRE_RELEASE_SIGNATURE)); then
            if [[ -z "$EXPECTED_CERT_SHA256" ]]; then
                echo "apk_release_signature=missing_expected_certificate"
            elif python3 "$REPO_ROOT/scripts/assert_android_release.py" \
                --apk "$APK_PATH" \
                --expected-cert-sha256 "$EXPECTED_CERT_SHA256" \
                >"$OUT_DIR/apk-release-signature.txt" 2>&1; then
                echo "apk_release_signature=verified"
            else
                echo "apk_release_signature=invalid"
            fi
        else
            echo "apk_release_signature=not_required"
        fi
        echo
        echo "top_compressed_apk_entries:"
        if command -v zipinfo >/dev/null 2>&1 && command -v unzip >/dev/null 2>&1; then
            if unzip -tqq "$APK_PATH" >"$OUT_DIR/apk-zip-contract.txt" 2>&1; then
                echo "apk_zip_contract=verified"
            else
                echo "apk_zip_contract=invalid"
            fi
            zipinfo -l "$APK_PATH" >"$OUT_DIR/apk-zipinfo.txt" 2>&1 || true
            awk '
                $10 != "" && $4 ~ /^[0-9]+$/ && $6 ~ /^[0-9]+$/ {
                    print $6 "\t" $4 "\t" $10
                }
            ' "$OUT_DIR/apk-zipinfo.txt" \
                | sort -nr \
                | head -n 12 \
                >"$OUT_DIR/apk-top-entries.tsv" || true
            awk -F '\t' '{print "compressed_bytes=" $1 " uncompressed_bytes=" $2 " path=" $3}' "$OUT_DIR/apk-top-entries.tsv"
            awk -F '\t' '$3 ~ /^lib\// {print $3 "\t" $1 "\t" $2}' "$OUT_DIR/apk-top-entries.tsv" >"$OUT_DIR/apk-native-libs.tsv" || true
        else
            echo "zipinfo_missing=true"
            echo "apk_zip_contract=tooling_missing"
        fi

        aapt_bin="$(first_aapt)"
        if [[ -n "$aapt_bin" ]]; then
            run_capture "apk-badging.txt" "$aapt_bin" dump badging "$APK_PATH"
            run_capture "apk-manifest.txt" "$aapt_bin" dump xmltree "$APK_PATH" AndroidManifest.xml
            echo
            local network_security_config="missing"
            if [[ -f "$OUT_DIR/apk-zipinfo.txt" ]]; then
                while IFS= read -r xml_entry; do
                    if "$aapt_bin" dump xmltree "$APK_PATH" "$xml_entry" 2>/dev/null | grep -q "network-security-config"; then
                        network_security_config="present"
                        echo "$xml_entry" >"$OUT_DIR/apk-network-security-config-path.txt"
                        break
                    fi
                done < <(awk '$10 ~ /^res\/.*\.xml$/ {print $10}' "$OUT_DIR/apk-zipinfo.txt")
            fi
            local vpn_service bind_vpn foreground_service foreground_special network_config_attribute
            vpn_service="$(signal_status "$OUT_DIR/apk-manifest.txt" "NetpilotVpnService")"
            bind_vpn="$(signal_status "$OUT_DIR/apk-manifest.txt" "android.permission.BIND_VPN_SERVICE")"
            foreground_service="$(signal_status "$OUT_DIR/apk-manifest.txt" "android.permission.FOREGROUND_SERVICE")"
            foreground_special="$(signal_status "$OUT_DIR/apk-manifest.txt" "FOREGROUND_SERVICE_SPECIAL_USE")"
            network_config_attribute="$(signal_status "$OUT_DIR/apk-manifest.txt" "networkSecurityConfig")"
            echo "apk_contains_network_security_config=$network_security_config"
            echo "apk_declares_vpn_service=$vpn_service"
            echo "apk_declares_bind_vpn_service=$bind_vpn"
            echo "apk_declares_foreground_service=$foreground_service"
            echo "apk_declares_foreground_service_special_use=$foreground_special"
            echo "apk_declares_network_security_config=$network_config_attribute"
            if [[ "$network_security_config" == present &&
                "$vpn_service" == present &&
                "$bind_vpn" == present &&
                "$foreground_service" == present &&
                "$foreground_special" == present &&
                "$network_config_attribute" == present ]]; then
                echo "apk_manifest_contract=verified"
            else
                echo "apk_manifest_contract=invalid"
            fi
        else
            echo "aapt_missing=true"
            echo "apk_manifest_contract=tooling_missing"
        fi
    } >"$report"
}

adb_shell_value() {
    "${ADB[@]}" shell "$@" 2>/dev/null | tr -d '\r' | sed -n '1p' || true
}

write_device_report() {
    local report="$OUT_DIR/device-report.txt"
    if ! command -v "$ADB_BIN" >/dev/null 2>&1; then
        {
            echo "adb_available=false"
            echo "device_status=adb_missing"
            echo "device_mutation=false"
            echo "device_next_action=Install Android platform-tools or run through scripts/env.sh."
        } >"$report"
        return
    fi

    if ! run_capture_status "adb-devices.txt" "$ADB_BIN" devices -l; then
        {
            echo "adb_available=true"
            echo "adb_snapshot_source=adb-devices.txt"
            echo "device_status=adb_query_failed"
            echo "device_mutation=false"
            echo "device_next_action=Inspect adb-devices.txt, restore adb access, then rerun preflight."
        } >"$report"
        return
    fi

    local -a device_records=()
    local -a online_devices=()
    local record listed_serial listed_state
    mapfile -t device_records < <(
        awk '
            /^List of devices attached\r?$/ {
                in_device_list = 1
                next
            }
            in_device_list && NF >= 2 {
                state = $2
                sub(/\r$/, "", state)
                print $1 "\t" state
            }
        ' "$OUT_DIR/adb-devices.txt"
    )
    for record in "${device_records[@]}"; do
        IFS=$'\t' read -r listed_serial listed_state <<<"$record"
        if [[ "$listed_state" == device ]]; then
            online_devices+=("$listed_serial")
        fi
    done

    if [[ -z "$ADB_SERIAL" ]]; then
        if ((${#online_devices[@]} == 0)); then
            {
                echo "adb_available=true"
                echo "adb_snapshot_source=adb-devices.txt"
                echo "listed_devices=${#device_records[@]}"
                echo "online_devices=0"
                echo "device_status=no_online_device"
                echo "device_mutation=false"
                echo "device_next_action=Connect an Android device or emulator, enable USB debugging, then rerun make android-preflight."
            } >"$report"
            return
        fi
        if ((${#online_devices[@]} > 1)); then
            {
                echo "adb_available=true"
                echo "adb_snapshot_source=adb-devices.txt"
                echo "listed_devices=${#device_records[@]}"
                echo "online_devices=${#online_devices[@]}"
                printf 'device_serials=%s\n' "${online_devices[*]}"
                echo "device_status=multiple_online_devices"
                echo "device_mutation=false"
                echo "device_next_action=Pass --serial SERIAL or set ANDROID_SERIAL."
            } >"$report"
            return
        fi
        ADB_SERIAL="${online_devices[0]}"
    fi

    local selected_device_adb_state="missing"
    for record in "${device_records[@]}"; do
        IFS=$'\t' read -r listed_serial listed_state <<<"$record"
        if [[ "$listed_serial" == "$ADB_SERIAL" ]]; then
            selected_device_adb_state="$listed_state"
            break
        fi
    done
    if [[ "$selected_device_adb_state" != device ]]; then
        local selected_device_next_action
        case "$selected_device_adb_state" in
            missing)
                selected_device_next_action="Connect the selected device, enable USB debugging, and rerun preflight."
                ;;
            unauthorized)
                selected_device_next_action="Unlock the selected device, accept the USB debugging RSA prompt, and rerun preflight."
                ;;
            offline)
                selected_device_next_action="Reconnect the selected device or restart adb until its state is device, then rerun preflight."
                ;;
            recovery|sideload)
                selected_device_next_action="Boot the selected device into normal Android with USB debugging enabled, then rerun preflight."
                ;;
            *)
                selected_device_next_action="Make the selected serial available in adb state device, then rerun preflight."
                ;;
        esac
        {
            echo "adb_available=true"
            echo "adb_snapshot_source=adb-devices.txt"
            echo "listed_devices=${#device_records[@]}"
            echo "online_devices=${#online_devices[@]}"
            echo "device_serial=$ADB_SERIAL"
            echo "selected_device_adb_state=$selected_device_adb_state"
            echo "install_requested=$(if ((INSTALL_APK)); then echo true; else echo false; fi)"
            echo "install_status=$(if ((INSTALL_APK)); then echo not_attempted_device_unavailable; else echo not_requested; fi)"
            echo "launch_requested=$(if ((LAUNCH_APP)); then echo true; else echo false; fi)"
            echo "launch_status=$(if ((LAUNCH_APP)); then echo not_attempted_device_unavailable; else echo not_requested; fi)"
            echo "device_status=selected_device_not_online"
            echo "device_mutation=false"
            echo "device_next_action=$selected_device_next_action"
        } >"$report"
        return
    fi

    ADB=("$ADB_BIN" -s "$ADB_SERIAL")
    local selected_device_probe_state="command_failed"
    if run_capture_status "adb-selected-device-state.txt" "${ADB[@]}" get-state; then
        local selected_device_probe_raw
        selected_device_probe_raw="$(
            awk '
                NR > 2 && NF {
                    value = $0
                }
                END {
                    sub(/\r$/, "", value)
                    print value
                }
            ' "$OUT_DIR/adb-selected-device-state.txt"
        )"
        case "$selected_device_probe_raw" in
            device|offline|unauthorized|recovery|sideload)
                selected_device_probe_state="$selected_device_probe_raw"
                ;;
            "")
                selected_device_probe_state="empty"
                ;;
            *)
                selected_device_probe_state="unexpected"
                ;;
        esac
    fi
    if [[ "$selected_device_probe_state" != device ]]; then
        {
            echo "adb_available=true"
            echo "adb_snapshot_source=adb-devices.txt"
            echo "listed_devices=${#device_records[@]}"
            echo "online_devices=${#online_devices[@]}"
            echo "device_serial=$ADB_SERIAL"
            echo "selected_device_adb_state=$selected_device_adb_state"
            echo "selected_device_probe_state=$selected_device_probe_state"
            echo "install_requested=$(if ((INSTALL_APK)); then echo true; else echo false; fi)"
            echo "install_status=$(if ((INSTALL_APK)); then echo not_attempted_device_unreachable; else echo not_requested; fi)"
            echo "launch_requested=$(if ((LAUNCH_APP)); then echo true; else echo false; fi)"
            echo "launch_status=$(if ((LAUNCH_APP)); then echo not_attempted_device_unreachable; else echo not_requested; fi)"
            echo "device_status=selected_device_unreachable"
            echo "device_mutation=false"
            echo "device_next_action=Restore the selected device to stable adb state device, then rerun preflight."
        } >"$report"
        return
    fi

    local install_status="not_requested"
    local installed_apk_contract="not_requested"
    if ((INSTALL_APK)); then
        if [[ -f "$APK_PATH" ]]; then
            if run_capture_status "adb-install.txt" "${ADB[@]}" install -r "$APK_PATH"; then
                install_status="succeeded"
            else
                install_status="failed"
            fi
        else
            echo "APK not found: $APK_PATH" >"$OUT_DIR/adb-install.txt"
            install_status="apk_missing"
        fi
    fi

    run_capture "device-props.txt" "${ADB[@]}" shell getprop
    run_capture "package-dumpsys.txt" "${ADB[@]}" shell dumpsys package "$PACKAGE_NAME"
    run_capture "appops.txt" "${ADB[@]}" shell appops get "$PACKAGE_NAME"
    run_capture "services.txt" "${ADB[@]}" shell dumpsys activity services "$PACKAGE_NAME"

    local package_path package_installed activity_resolve
    package_path="$(adb_shell_value pm path "$PACKAGE_NAME")"
    if [[ "$package_path" == package:* ]]; then
        package_installed=true
    else
        package_installed=false
    fi
    activity_resolve="$(adb_shell_value cmd package resolve-activity --brief -n "$MAIN_ACTIVITY")"

    # --require-device means the selected device must run the exact local APK,
    # even when this invocation is intentionally read-only and does not install.
    # An arbitrary pre-existing package is not sufficient device proof.
    if ((INSTALL_APK || REQUIRE_DEVICE)) && [[ "$package_installed" == true ]]; then
        if ((INSTALL_APK)) && [[ "$install_status" != succeeded ]]; then
            :
        elif [[ ! -f "$APK_PATH" ]]; then
            echo "Verified local APK does not exist: $APK_PATH" \
                >"$OUT_DIR/installed-apk-contract-command.txt"
            installed_apk_contract="failed"
        elif run_capture_status \
            "installed-apk-contract-command.txt" \
            env ADB_BIN="$ADB_BIN" \
            "$REPO_ROOT/scripts/assert_android_installed_apk_contract.sh" \
            --serial "$ADB_SERIAL" \
            --apk "$APK_PATH" \
            --package "$PACKAGE_NAME" \
            --out "$OUT_DIR/installed-apk-contract.txt"; then
            installed_apk_contract="verified"
        else
            installed_apk_contract="failed"
        fi
    fi

    local launch_status="not_requested"
    if ((LAUNCH_APP)); then
        if [[ "$package_installed" != true ]]; then
            launch_status="package_not_installed"
        elif run_capture_status "launch.txt" "${ADB[@]}" shell am start -W -n "$MAIN_ACTIVITY"; then
            launch_status="succeeded"
        else
            launch_status="failed"
        fi
    fi

    {
        echo "adb_available=true"
        echo "online_devices=${#online_devices[@]}"
        echo "device_serial=$ADB_SERIAL"
        echo "android_release=$(adb_shell_value getprop ro.build.version.release)"
        echo "android_sdk=$(adb_shell_value getprop ro.build.version.sdk)"
        echo "device_manufacturer=$(adb_shell_value getprop ro.product.manufacturer)"
        echo "device_model=$(adb_shell_value getprop ro.product.model)"
        echo "device_abis=$(adb_shell_value getprop ro.product.cpu.abilist)"
        echo "package_name=$PACKAGE_NAME"
        echo "package_installed=$package_installed"
        echo "package_path=${package_path:-}"
        echo "install_requested=$(if ((INSTALL_APK)); then echo true; else echo false; fi)"
        echo "install_status=$install_status"
        echo "installed_apk_contract=$installed_apk_contract"
        echo "main_activity=$MAIN_ACTIVITY"
        echo "activity_resolves=$(if [[ -n "$activity_resolve" && "$activity_resolve" != "No activity found" ]]; then echo true; else echo false; fi)"
        echo "launch_requested=$(if ((LAUNCH_APP)); then echo true; else echo false; fi)"
        echo "launch_status=$launch_status"
        echo "vpn_service_in_package=$(signal_status "$OUT_DIR/package-dumpsys.txt" "NetpilotVpnService")"
        echo "bind_vpn_service_in_package=$(signal_status "$OUT_DIR/package-dumpsys.txt" "android.permission.BIND_VPN_SERVICE")"
        echo "foreground_service_permission_in_package=$(signal_status "$OUT_DIR/package-dumpsys.txt" "android.permission.FOREGROUND_SERVICE")"
        echo "activate_vpn_appop=$(grep -Ei "ACTIVATE_VPN" "$OUT_DIR/appops.txt" | head -n 1 | tr -d '\r' || true)"
        echo "post_notification_appop=$(grep -Ei "POST_NOTIFICATION|POST_NOTIFICATIONS" "$OUT_DIR/appops.txt" | head -n 1 | tr -d '\r' || true)"
        if ((INSTALL_APK)) && [[ "$install_status" != succeeded ]]; then
            echo "device_status=install_failed"
            echo "device_next_action=Inspect adb-install.txt, correct the APK/device failure, and rerun preflight."
        elif [[ "$package_installed" != true ]]; then
            echo "device_status=package_not_installed"
            echo "device_next_action=Run make install-release-apk, or rerun make android-preflight with --install."
        elif ((INSTALL_APK || REQUIRE_DEVICE)) && [[ "$installed_apk_contract" != verified ]]; then
            echo "device_status=installed_apk_unverified"
            echo "device_next_action=Inspect installed-apk-contract-command.txt; the installed base APK must match the local APK byte for byte."
        elif ((LAUNCH_APP)) && [[ "$launch_status" != succeeded ]]; then
            echo "device_status=launch_failed"
            echo "device_next_action=Inspect launch.txt, correct the Activity startup failure, and rerun preflight."
        else
            echo "device_status=package_available"
            echo "device_next_action=Run make android-startup-diagnostics while reproducing VPN startup, then run make android-connected-test for full validation."
        fi
    } >"$report"
}

write_summary() {
    local summary="$OUT_DIR/preflight-summary.txt"
    local apk_status zip_contract manifest_contract signature_status device_status overall_status
    apk_status="$(awk -F= '$1 == "apk_exists" {print $2; exit}' "$OUT_DIR/apk-report.txt" 2>/dev/null || true)"
    zip_contract="$(awk -F= '$1 == "apk_zip_contract" {print $2; exit}' "$OUT_DIR/apk-report.txt" 2>/dev/null || true)"
    manifest_contract="$(awk -F= '$1 == "apk_manifest_contract" {print $2; exit}' "$OUT_DIR/apk-report.txt" 2>/dev/null || true)"
    signature_status="$(awk -F= '$1 == "apk_release_signature" {print $2; exit}' "$OUT_DIR/apk-report.txt" 2>/dev/null || true)"
    device_status="$(awk -F= '$1 == "device_status" {print $2; exit}' "$OUT_DIR/device-report.txt" 2>/dev/null || true)"

    if [[ "$apk_status" != true ]]; then
        overall_status="apk_missing"
    elif [[ "$zip_contract" != verified ]]; then
        overall_status="apk_zip_${zip_contract:-missing}"
    elif [[ "$manifest_contract" != verified ]]; then
        overall_status="apk_manifest_${manifest_contract:-missing}"
    elif ((REQUIRE_RELEASE_SIGNATURE)) && [[ "$signature_status" != verified ]]; then
        overall_status="release_signature_${signature_status:-missing}"
    else
        case "$device_status" in
            package_available) overall_status="device_preflight_ready" ;;
            package_not_installed) overall_status="device_needs_install" ;;
            install_failed) overall_status="device_install_failed" ;;
            installed_apk_unverified) overall_status="device_installed_apk_unverified" ;;
            launch_failed) overall_status="device_launch_failed" ;;
            no_online_device)
                if ((REQUIRE_DEVICE || INSTALL_APK || LAUNCH_APP)); then
                    overall_status="blocked_no_online_device"
                else
                    overall_status="host_ready_no_device"
                fi
                ;;
            multiple_online_devices) overall_status="blocked_multiple_devices" ;;
            selected_device_not_online) overall_status="blocked_selected_device_not_online" ;;
            selected_device_unreachable) overall_status="blocked_selected_device_unreachable" ;;
            adb_query_failed) overall_status="blocked_adb_query_failed" ;;
            adb_missing) overall_status="blocked_adb_missing" ;;
            *) overall_status="blocked_unknown_device_status" ;;
        esac
    fi

    {
        echo "NetPilot Android preflight"
        echo "captured_at=$(date -Is)"
        echo "repo_root=$REPO_ROOT"
        echo "overall_status=$overall_status"
        echo "require_device=$REQUIRE_DEVICE"
        echo "apk_report=$OUT_DIR/apk-report.txt"
        echo "device_report=$OUT_DIR/device-report.txt"
        echo
        sed -n '1,80p' "$OUT_DIR/apk-report.txt" 2>/dev/null || true
        echo
        sed -n '1,80p' "$OUT_DIR/device-report.txt" 2>/dev/null || true
        echo
        echo "Output directory:"
        echo "$OUT_DIR"
        echo
        echo "Key files:"
        echo "- preflight-summary.txt"
        echo "- apk-report.txt"
        echo "- device-report.txt"
        if [[ -f "$OUT_DIR/apk-top-entries.tsv" ]]; then
            echo "- apk-top-entries.tsv"
        fi
        if [[ -f "$OUT_DIR/apk-manifest.txt" ]]; then
            echo "- apk-manifest.txt"
        fi
        if [[ -f "$OUT_DIR/package-dumpsys.txt" ]]; then
            echo "- package-dumpsys.txt"
        fi
        if [[ -f "$OUT_DIR/appops.txt" ]]; then
            echo "- appops.txt"
        fi
    } >"$summary"
    cat "$summary"
}

write_apk_report
write_device_report
write_summary

overall_status="$(awk -F= '$1 == "overall_status" {print $2; exit}' "$OUT_DIR/preflight-summary.txt")"
if ((REQUIRE_DEVICE)) && [[ "$overall_status" != "device_preflight_ready" ]]; then
    exit 1
fi
case "$overall_status" in
    apk_missing|apk_zip_*|apk_manifest_*|release_signature_*|device_install_failed|device_installed_apk_unverified|device_launch_failed|blocked_*) exit 1 ;;
esac
