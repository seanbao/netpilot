#!/usr/bin/env bash
set -euo pipefail
umask 077

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=env.sh
source "$REPO_ROOT/scripts/env.sh"

PACKAGE_NAME="app.netpilot.android"
TEST_PACKAGE_NAME="app.netpilot.android.test"
RUNNER="androidx.test.runner.AndroidJUnitRunner"
TEST_CLASS="app.netpilot.android.FullPhysicalFlutterUiJourneyInstrumentedTest"
TEST_NAME="privateYamlSystemPickerPreviewConsentBrowserRestartAndExportStayOneJourney"
CLEANUP_CLASS="app.netpilot.android.FullPhysicalUiJourneyCleanupInstrumentedTest"
CLEANUP_TEST="stopDurableVpnWithoutClearingJourneyEvidence"
TEST_ARGUMENT="netpilotFullPhysicalUiJourney"
REFERENCE_API29_ARGUMENT="netpilotFullPhysicalUiReferenceApi29"
REFERENCE_API29_FILE_NAME_ARGUMENT="netpilotFullPhysicalUiReferenceApi29FileName"
YAML_SHA_ARGUMENT="netpilotFullUiYamlSha256"
YAML_BYTES_ARGUMENT="netpilotFullUiYamlBytes"
STAGE_STATUS_KEY="netpilot_full_physical_ui_stage"
PASS_STATUS_LINE="INSTRUMENTATION_STATUS: netpilot_full_physical_ui_journey=passed"
REQUIRED_STAGES=(
    "system_picker_import_cancelled_zero_profiles"
    "system_picker_import_confirmed_one_profile"
    "flutter_op126_preview_visible_zero_mutation"
    "vpn_consent_cancelled_start_retryable"
    "vpn_consent_waiting_flutter_cancel_available"
    "flutter_pending_start_cancelled_stopped"
    "first_start_consent_granted_running"
    "first_running_quick_settings_guide_acknowledged"
    "cycle_1_browser_baidu_page_render_success"
    "cycle_1_browser_baidu_exact_observation"
    "cycle_1_browser_google_page_render_success"
    "cycle_1_browser_google_exact_observation"
    "cycle_1_flutter_diagnostics_domains_visible"
    "cycle_1_flutter_stop_settled"
    "cycle_2_flutter_start_new_session"
    "cycle_2_browser_baidu_page_render_success"
    "cycle_2_browser_baidu_exact_observation"
    "cycle_2_browser_google_page_render_success"
    "cycle_2_browser_google_exact_observation"
    "cycle_2_flutter_diagnostics_domains_visible"
    "final_flutter_stop_settled"
    "system_picker_diagnostics_export_verified"
)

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
INSTRUMENTATION_CONTRACT="$REPO_ROOT/scripts/assert_android_instrumentation_one_test.py"
EVIDENCE_CONTRACT="$REPO_ROOT/scripts/assert_android_full_ui_journey_evidence.py"
CLEANUP_EVIDENCE_CONTRACT="$REPO_ROOT/scripts/assert_android_full_ui_cleanup_evidence.py"
SOURCE_CONTRACT="$REPO_ROOT/scripts/assert_android_full_ui_journey_source_contract.py"
RUNTIME_LOG_REDACTOR="$REPO_ROOT/scripts/redact_android_runtime_log.py"

ADB_BIN="${ADB_BIN:-adb}"
ADB_SERIAL="${ANDROID_SERIAL:-}"
PRIVATE_YAML_DEVICE_PATH="${ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH:-}"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-physical-arm64-full-ui-journey/$(date +%Y%m%d-%H%M%S)}"
INSTRUMENTATION_TIMEOUT_SECONDS="${INSTRUMENTATION_TIMEOUT_SECONDS:-1800}"
DIAGNOSTIC_ADB_TIMEOUT_SECONDS="${DIAGNOSTIC_ADB_TIMEOUT_SECONDS:-20}"
RUN_BUILD=1
REFERENCE_API29=0
APKS_ALREADY_REINSTALLED=0
ACKNOWLEDGED_APP_DATA_CLEAR=0
DEVICE_MUTATION_STARTED=0
JOURNEY_PASSED=0
EXIT_DIAGNOSTICS_CAPTURED=0
EXIT_SCREENSHOT_CAPTURE_STATUS="not_run"
FAILURE_SCENE_CAPTURED=0
FAILURE_SCENE_CAPTURE_STATUS="not_run"
FAILURE_SCENE_CAPTURE_BEFORE_CLEANUP_STATUS="not_run"
FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS="not_run"
FAILURE_SCENE_HIERARCHY_CAPTURE_STATUS="not_run"
FAILURE_SCENE_REMOTE_CLEANUP_STATUS="not_run"
FAILURE_SCENE_SENSITIVE_UI_STATUS="unknown"
FAILURE_FORCE_STOP_TEST_STATUS="not_run"
FAILURE_FORCE_STOP_TARGET_STATUS="not_run"
FAILURE_CLEANUP_STOP_STATUS="not_run"
FAILURE_CONTRACT_CAPTURE_STATUS="not_run"
FAILURE_TEST_UNINSTALL_STATUS="not_run"
FINAL_CLEANUP_VERIFICATION_STATUS="not_run"
REFERENCE_API29_HOST_EXPORT_CLEANUP_STATUS="not_applicable"
STARTED_AT="$(date -Is)"
DEVICE_API=""
FIXTURE_SHA256=""
FIXTURE_BYTES=""
FROZEN_BUILD_EVIDENCE=""
FROZEN_CANONICAL_BUILD_EVIDENCE=""
PRIVATE_YAML_SOURCE_EVIDENCE=""
PRIVATE_YAML_DEVICE_SHA256=""
PRIVATE_YAML_DEVICE_BYTES=""
PRIVATE_YAML_SOURCE_EVIDENCE_SHA256=""
FROZEN_BUILD_EVIDENCE_SHA256=""

usage() {
    cat <<'EOF'
Usage: scripts/android-physical-arm64-full-ui-journey.sh \
  --serial SERIAL --private-yaml-device-path PATH \
  --acknowledge-app-data-clear [--out DIR] [--skip-build] [--already-reinstalled]
  [--reference-api29]

Run one physical arm64 Flutter UI journey through the audited system picker,
pure OP126 preview, Android VPN denial/retry, default-browser ACTION_VIEW
traffic, exact Core connection-monitor evidence, Stop/restart, and real
system-picker diagnostics export.

DESTRUCTIVE PRECONDITION:
  --acknowledge-app-data-clear confirms that the one initial `pm clear` destroys
  all saved NetPilot profiles, settings, diagnostics, and app/test state. The
  gate performs that clear exactly once before the journey. It never clears,
  reinstalls, or replaces APK bytes between journey steps, and it retains the
  tested main APK plus final stopped app state for manual testing.

Options:
  --serial SERIAL                 Explicit physical arm64 device.
  --private-yaml-device-path PATH Safe .yaml/.yml directly under
                                  /sdcard/Documents/clash by default, or
                                  safe .yaml.txt/.yml.txt under /sdcard/Download
                                  with --reference-api29.
  --out DIR                       New or empty evidence directory.
  --acknowledge-app-data-clear    Required acknowledgement described above.
  --skip-build                    Verify and reinstall already-built exact APKs.
  --already-reinstalled           With --skip-build, reuse the caller's immediately
                                  preceding ordered app/androidTest reinstall.
  --reference-api29               Run the explicit API 29 reference-device profile;
                                  the default gate remains API 35 or newer.
  -h, --help                      Show this help.

This gate does not run curl, ping, DNS, TCP, TLS, or other shell L4 probes.
Browser acceptance comes only from audited default-browser ACTION_VIEW UI,
site-feature accessibility rendering with known error pages rejected, and
typed exact-session Core observations with positive downstream bytes.
EOF
}

while (($#)); do
    case "$1" in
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
        --acknowledge-app-data-clear)
            ACKNOWLEDGED_APP_DATA_CLEAR=1
            shift
            ;;
        --skip-build)
            RUN_BUILD=0
            shift
            ;;
        --reference-api29)
            REFERENCE_API29=1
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

if [[ -z "$ADB_SERIAL" ]]; then
    echo "--serial or ANDROID_SERIAL is required; implicit device selection is forbidden." >&2
    exit 2
fi
if [[ "$ADB_SERIAL" == *[[:space:]]* ]]; then
    echo "--serial must not contain whitespace." >&2
    exit 2
fi
if ((!ACKNOWLEDGED_APP_DATA_CLEAR)); then
    echo "Refusing to run: --acknowledge-app-data-clear is required because the one initial" >&2
    echo "pm clear destroys all saved NetPilot profiles, settings, diagnostics, and app state." >&2
    exit 2
fi
if [[ -z "$PRIVATE_YAML_DEVICE_PATH" ]]; then
    echo "--private-yaml-device-path or ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH is required." >&2
    exit 2
fi
if ((REFERENCE_API29)); then
    if [[ ! "$PRIVATE_YAML_DEVICE_PATH" =~ ^/sdcard/Download/[A-Za-z0-9][A-Za-z0-9._-]{0,194}\.(yaml|yml)\.txt$ ]]; then
        echo "Reference API 29 private YAML must be one safe .yaml.txt/.yml.txt directly under /sdcard/Download." >&2
        exit 2
    fi
    REFERENCE_API29_FILE_NAME_VALUE="$(basename -- "$PRIVATE_YAML_DEVICE_PATH")"
else
    if [[ ! "$PRIVATE_YAML_DEVICE_PATH" =~ ^/sdcard/Documents/clash/[A-Za-z0-9][A-Za-z0-9._-]{0,199}\.(yaml|yml)$ ]]; then
        echo "Private YAML device path must be one safe .yaml/.yml file directly under /sdcard/Documents/clash." >&2
        exit 2
    fi
    REFERENCE_API29_FILE_NAME_VALUE="not_applicable"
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
if [[ ! "$INSTRUMENTATION_TIMEOUT_SECONDS" =~ ^[1-9][0-9]*$ ]]; then
    echo "INSTRUMENTATION_TIMEOUT_SECONDS must be a positive integer." >&2
    exit 2
fi
if [[ ! "$DIAGNOSTIC_ADB_TIMEOUT_SECONDS" =~ ^[1-9][0-9]*$ ]]; then
    echo "DIAGNOSTIC_ADB_TIMEOUT_SECONDS must be a positive integer." >&2
    exit 2
fi

mkdir -p "$OUT_DIR"
chmod 700 "$OUT_DIR"
export ANDROID_SERIAL="$ADB_SERIAL"
RUN_MARKER="$OUT_DIR/run-marker.txt"
FROZEN_BUILD_EVIDENCE="$OUT_DIR/frozen-build-evidence.txt"
FROZEN_CANONICAL_BUILD_EVIDENCE="$OUT_DIR/frozen-canonical-build-evidence.txt"
PRIVATE_YAML_SOURCE_EVIDENCE="$OUT_DIR/private-yaml-device-source.txt"

log() {
    printf '[%s] %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$OUT_DIR/gate.log"
}

adb_shell() {
    "$ADB_BIN" -s "$ADB_SERIAL" shell "$@"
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

build_value() {
    local key="$1"
    awk -F= -v key="$key" '$1 == key { print $2 }' "$FROZEN_BUILD_EVIDENCE"
}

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
    local checkpoint_name="$1"
    verify_private_yaml_device_binding \
        "$OUT_DIR/private-yaml-device-${checkpoint_name}.txt"
    PYTHONDONTWRITEBYTECODE=1 python3 "$LIVE_YAML_ASSET_CONTRACT" \
        --fixture "$PRIVATE_YAML" \
        --private-yaml-source-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE" \
        --test-apk "$TEST_APK" \
        --app-apk "$APP_APK" \
        --out "$OUT_DIR/live-yaml-asset-${checkpoint_name}.txt" \
        >"$OUT_DIR/live-yaml-asset-${checkpoint_name}.stdout.txt"
}

prepare_reference_api29_picker_source() {
    ((REFERENCE_API29)) || return 0
    local scan_output="$OUT_DIR/reference-api29-media-scan.txt"
    local query_output="$OUT_DIR/reference-api29-media-row.txt"
    local query_stderr="$OUT_DIR/reference-api29-media-row.stderr.txt"
    local expected_data="/storage/emulated/0/Download/$REFERENCE_API29_FILE_NAME_VALUE"
    local query_command
    local existing_exact_row=0

    log "Publishing the exact reference API 29 Download file to MediaProvider."
    query_command="content query --uri content://media/external/file "
    query_command+="--projection _id:_display_name:mime_type:_data "
    query_command+="--where \"_display_name='$REFERENCE_API29_FILE_NAME_VALUE'\""

    if timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell "$query_command" \
        2>"$query_stderr" | tr -d '\r' >"$query_output" &&
        [[ "$(grep -c '^Row: ' "$query_output")" == "1" ]] &&
        grep -qF "_display_name=$REFERENCE_API29_FILE_NAME_VALUE" "$query_output" &&
        grep -qF "mime_type=text/plain" "$query_output" &&
        grep -qF "_data=$expected_data" "$query_output"; then
        existing_exact_row=1
        printf '%s\n' \
            "reference_api29_media_publish=passed" \
            "reference_api29_media_publish_mode=existing_exact_row" \
            >"$scan_output"
    fi

    if ((existing_exact_row == 0)); then
        if ! timeout --signal=TERM --kill-after=2s \
            "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$ADB_SERIAL" shell am broadcast \
            -a android.intent.action.MEDIA_SCANNER_SCAN_FILE \
            -d "file://$PRIVATE_YAML_DEVICE_PATH" \
            | tr -d '\r' >"$scan_output"; then
            echo "Reference API 29 media scan did not complete within the bounded timeout." >&2
            return 1
        fi
        grep -qxF "Broadcast completed: result=0" "$scan_output" || {
            echo "Reference API 29 media scan did not complete successfully." >&2
            return 1
        }
        if ! timeout --signal=TERM --kill-after=2s \
            "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$ADB_SERIAL" shell "$query_command" \
            2>"$query_stderr" | tr -d '\r' >"$query_output"; then
            echo "Reference API 29 MediaProvider row query timed out after scanning." >&2
            return 1
        fi
    fi

    [[ "$(grep -c '^Row: ' "$query_output")" == "1" ]] || {
        echo "Reference API 29 Download file did not resolve to one MediaProvider row." >&2
        return 1
    }
    grep -qF "_display_name=$REFERENCE_API29_FILE_NAME_VALUE" "$query_output"
    grep -qF "mime_type=text/plain" "$query_output"
    grep -qF "_data=$expected_data" "$query_output"

    # DocumentsUI API 29 caches Download roots across invocations. Terminating only the audited
    # picker process forces the next production ACTION_OPEN_DOCUMENT to observe the scanned row.
    timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell am force-stop com.google.android.documentsui \
        >"$OUT_DIR/reference-api29-picker-force-stop.txt"
}

verify_reference_api29_export_cleanup() {
    ((REFERENCE_API29)) || return 0
    local evidence_path="$OUT_DIR/reference-api29-export-cleanup.txt"
    local query_path="$OUT_DIR/reference-api29-export-row-after.txt"
    local -a identities=()
    local -a display_names=()
    local identity
    local display_name
    local row_id

    mapfile -t identities < <(
        sed -n \
            's/^INSTRUMENTATION_STATUS: netpilot_full_physical_ui_exact_callback_row_identity=//p' \
            "$OUT_DIR/instrumentation.txt"
    )
    mapfile -t display_names < <(
        sed -n \
            's/^INSTRUMENTATION_STATUS: netpilot_full_physical_ui_actual_document_display_name=//p' \
            "$OUT_DIR/instrumentation.txt"
    )
    if ((${#identities[@]} != 1 || ${#display_names[@]} != 1)); then
        echo "Reference API 29 export cleanup requires one exact row identity and display name." >&2
        return 1
    fi
    identity="${identities[0]}"
    display_name="${display_names[0]}"
    if [[ ! "$identity" =~ ^external_primary:([1-9][0-9]*)$ ]]; then
        echo "Reference API 29 export row identity is not canonical: $identity" >&2
        return 1
    fi
    row_id="${BASH_REMATCH[1]}"
    if [[ ! "$display_name" =~ ^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\.(txt|plain)$ ]]; then
        echo "Reference API 29 export display name is not canonical: $display_name" >&2
        return 1
    fi
    if ! timeout --signal=TERM --kill-after=2s \
        "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell content query \
        --uri "content://media/external/file/$row_id" \
        --projection _id:_display_name:_data \
        2>"$OUT_DIR/reference-api29-export-row-after.stderr.txt" \
        | tr -d '\r' >"$query_path"; then
        echo "Reference API 29 exact export row absence query failed." >&2
        return 1
    fi
    grep -qxF "No result found." "$query_path" || {
        echo "Reference API 29 exact export MediaStore row remains after callback delete." >&2
        return 1
    }
    if ! "$ADB_BIN" -s "$ADB_SERIAL" shell test \
        ! -e "/sdcard/Download/$display_name"; then
        echo "Reference API 29 exact export file remains after callback delete." >&2
        return 1
    fi
    printf '%s\n' \
        "reference_api29_export_cleanup=passed" \
        "reference_api29_export_row_identity=$identity" \
        "reference_api29_export_row_absent=true" \
        "reference_api29_export_file_absent=true" \
        >"$evidence_path"
    REFERENCE_API29_HOST_EXPORT_CLEANUP_STATUS="passed"
}

verify_frozen_evidence() {
    cmp -s "$FROZEN_CANONICAL_BUILD_EVIDENCE" "$BUILD_EVIDENCE" || {
        echo "Canonical build evidence changed during the full UI journey." >&2
        return 1
    }
    [[ "$(sha256sum "$PRIVATE_YAML_SOURCE_EVIDENCE" | awk '{print $1}')" == \
        "$PRIVATE_YAML_SOURCE_EVIDENCE_SHA256" ]] || {
        echo "Private YAML device-source evidence changed during the full UI journey." >&2
        return 1
    }
    [[ "$(sha256sum "$FROZEN_BUILD_EVIDENCE" | awk '{print $1}')" == \
        "$FROZEN_BUILD_EVIDENCE_SHA256" ]] || {
        echo "Frozen combined evidence changed during the full UI journey." >&2
        return 1
    }
}

capture_primary_display_png() {
    local artifact_stem="$1"
    local contract_key="$2"
    local display_ids_path="$OUT_DIR/${artifact_stem}-display-ids.txt"
    local display_ids_raw="$OUT_DIR/.${artifact_stem}-display-ids.raw"
    local display_ids_stderr="$OUT_DIR/${artifact_stem}-display-ids.stderr.txt"
    local screenshot_path="$OUT_DIR/${artifact_stem}.png"
    local screenshot_tmp="$OUT_DIR/.${artifact_stem}.png.tmp"
    local screenshot_stderr="$OUT_DIR/${artifact_stem}.stderr.txt"
    local contract_path="$OUT_DIR/${artifact_stem}-contract.txt"
    local contract_tmp="$OUT_DIR/.${artifact_stem}-contract.txt.tmp"
    local failure_reason=""
    local display_id=""
    local png_magic=""
    local screenshot_bytes=""
    local -a primary_display_ids=()

    rm -f \
        "$display_ids_raw" \
        "$display_ids_path" \
        "$screenshot_path" \
        "$screenshot_tmp" \
        "$contract_tmp"

    if ! timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell dumpsys SurfaceFlinger --display-id \
        >"$display_ids_raw" 2>"$display_ids_stderr"; then
        failure_reason="display_id_query_failed"
    else
        tr -d '\r' <"$display_ids_raw" >"$display_ids_path"
        mapfile -t primary_display_ids < <(
            sed -n \
                's/^Display \([0-9][0-9]*\) (HWC display 0):.*$/\1/p' \
                "$display_ids_path"
        )
        if ((${#primary_display_ids[@]} != 1)); then
            failure_reason="primary_display_id_not_unique"
        else
            display_id="${primary_display_ids[0]}"
        fi
    fi
    rm -f "$display_ids_raw"

    if [[ -z "$failure_reason" ]]; then
        if ! timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$ADB_SERIAL" exec-out \
            screencap -d "$display_id" -p \
            >"$screenshot_tmp" 2>"$screenshot_stderr"; then
            failure_reason="screencap_failed"
        elif [[ ! -s "$screenshot_tmp" ]]; then
            failure_reason="empty_png"
        else
            png_magic="$(
                LC_ALL=C od -An -tx1 -N8 "$screenshot_tmp" |
                    tr -d '[:space:]'
            )"
            if [[ "$png_magic" != "89504e470d0a1a0a" ]]; then
                failure_reason="invalid_png_magic"
            else
                screenshot_bytes="$(wc -c <"$screenshot_tmp" | tr -d '[:space:]')"
                if [[ ! "$screenshot_bytes" =~ ^[1-9][0-9]*$ ]]; then
                    failure_reason="invalid_png_byte_count"
                fi
            fi
        fi
    fi

    if [[ -n "$failure_reason" ]]; then
        rm -f "$screenshot_tmp" "$screenshot_path"
        {
            printf '%s_png_contract=failed\n' "$contract_key"
            printf '%s_failure_reason=%s\n' "$contract_key" "$failure_reason"
            printf '%s_display_id=%s\n' "$contract_key" "${display_id:-unresolved}"
            printf '%s_png_magic=%s\n' "$contract_key" "${png_magic:-unavailable}"
        } >"$contract_tmp"
        mv "$contract_tmp" "$contract_path"
        return 1
    fi

    mv "$screenshot_tmp" "$screenshot_path"
    {
        printf '%s_png_contract=passed\n' "$contract_key"
        printf '%s_display_id=%s\n' "$contract_key" "$display_id"
        printf '%s_png_magic=%s\n' "$contract_key" "$png_magic"
        printf '%s_png_bytes=%s\n' "$contract_key" "$screenshot_bytes"
    } >"$contract_tmp"
    mv "$contract_tmp" "$contract_path"
    return 0
}

capture_exit_screenshot() {
    if capture_primary_display_png "screenshot-exit" "screenshot_exit"; then
        EXIT_SCREENSHOT_CAPTURE_STATUS="passed"
        return 0
    fi
    EXIT_SCREENSHOT_CAPTURE_STATUS="failed"
    return 1
}

capture_failure_scene_screenshot() {
    if capture_primary_display_png \
        "screenshot-failure-before-cleanup" \
        "failure_scene_screenshot"; then
        FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS="passed"
        return 0
    fi
    FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS="failed"
    return 1
}

capture_failure_scene_hierarchy() {
    local remote_path="/data/local/tmp/netpilot-full-ui-failure-window-$$.xml"
    local hierarchy_path="$OUT_DIR/window-hierarchy-failure-before-cleanup.xml"
    local hierarchy_tmp="$OUT_DIR/.window-hierarchy-failure-before-cleanup.xml.tmp"
    local validation_path="$OUT_DIR/window-hierarchy-failure-before-cleanup.validation.txt"
    local validation_tmp="$OUT_DIR/.window-hierarchy-failure-before-cleanup.validation.tmp"
    local dump_stdout="$OUT_DIR/window-hierarchy-failure-before-cleanup.dump.stdout.txt"
    local dump_stderr="$OUT_DIR/window-hierarchy-failure-before-cleanup.dump.stderr.txt"
    local pull_stdout="$OUT_DIR/window-hierarchy-failure-before-cleanup.pull.stdout.txt"
    local pull_stderr="$OUT_DIR/window-hierarchy-failure-before-cleanup.pull.stderr.txt"
    local remote_prepare="$OUT_DIR/window-hierarchy-failure-before-cleanup.remote-prepare.txt"
    local remote_cleanup="$OUT_DIR/window-hierarchy-failure-before-cleanup.remote-cleanup.txt"
    local contract_path="$OUT_DIR/window-hierarchy-failure-before-cleanup-contract.txt"
    local contract_tmp="$OUT_DIR/.window-hierarchy-failure-before-cleanup-contract.txt.tmp"
    local failure_reason=""
    local hierarchy_bytes=""
    local hierarchy_sha256=""
    local hierarchy_node_count=""
    local hierarchy_package_count=""
    local hierarchy_redacted_attribute_count=""
    local hierarchy_sensitive_ui=""

    rm -f \
        "$hierarchy_path" \
        "$hierarchy_tmp" \
        "$validation_path" \
        "$validation_tmp" \
        "$contract_tmp"

    if ! timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell rm -f "$remote_path" \
        >"$remote_prepare" 2>&1; then
        failure_reason="remote_prepare_cleanup_failed"
    elif ! timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell uiautomator dump "$remote_path" \
        >"$dump_stdout" 2>"$dump_stderr"; then
        failure_reason="uiautomator_dump_failed"
    elif ! timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" pull "$remote_path" "$hierarchy_tmp" \
        >"$pull_stdout" 2>"$pull_stderr"; then
        failure_reason="hierarchy_pull_failed"
    elif [[ ! -s "$hierarchy_tmp" ]]; then
        failure_reason="empty_hierarchy"
    elif ! python3 - "$hierarchy_tmp" >"$validation_tmp" <<'PY'
import os
import pathlib
import sys
import xml.etree.ElementTree as ET

path = pathlib.Path(sys.argv[1])
try:
    tree = ET.parse(path)
    root = tree.getroot()
except (ET.ParseError, OSError) as error:
    raise SystemExit(f"invalid_xml={error}")
if root.tag != "hierarchy":
    raise SystemExit(f"invalid_root={root.tag}")
nodes = list(root.iter("node"))
if not nodes:
    raise SystemExit("node_count=0")
packages = {
    node.attrib.get("package", "").strip()
    for node in nodes
    if node.attrib.get("package", "").strip()
}
if not packages:
    raise SystemExit("package_count=0")
sensitive_ui = any(
    node.attrib.get("resource-id", "") == "netpilot.config.scroll"
    or (
        node.attrib.get("class", "") == "android.widget.EditText"
        and len(node.attrib.get("text", "")) > 128
    )
    for node in nodes
)
text_attributes = (
    "text",
    "content-desc",
    "hint-text",
    "tooltip-text",
    "pane-title",
    "error",
    "state-description",
)
redacted_attribute_count = 0
for node in nodes:
    for attribute in text_attributes:
        value = node.attrib.get(attribute, "")
        if not value:
            continue
        node.set(attribute, f"[redacted {attribute} chars={len(value)}]")
        redacted_attribute_count += 1
redacted_path = path.with_name(path.name + ".redacted")
try:
    tree.write(redacted_path, encoding="utf-8", xml_declaration=True)
    os.replace(redacted_path, path)
finally:
    redacted_path.unlink(missing_ok=True)
print(f"hierarchy_node_count={len(nodes)}")
print(f"hierarchy_package_count={len(packages)}")
print(f"hierarchy_redacted_attribute_count={redacted_attribute_count}")
print(f"hierarchy_sensitive_ui={'true' if sensitive_ui else 'false'}")
PY
    then
        failure_reason="invalid_hierarchy_xml"
    else
        hierarchy_bytes="$(wc -c <"$hierarchy_tmp" | tr -d '[:space:]')"
        hierarchy_sha256="$(sha256sum "$hierarchy_tmp" | awk '{print $1}')"
        hierarchy_node_count="$(
            awk -F= '$1 == "hierarchy_node_count" { print $2; exit }' "$validation_tmp"
        )"
        hierarchy_package_count="$(
            awk -F= '$1 == "hierarchy_package_count" { print $2; exit }' "$validation_tmp"
        )"
        hierarchy_redacted_attribute_count="$(
            awk -F= '$1 == "hierarchy_redacted_attribute_count" { print $2; exit }' \
                "$validation_tmp"
        )"
        hierarchy_sensitive_ui="$(
            awk -F= '$1 == "hierarchy_sensitive_ui" { print $2; exit }' \
                "$validation_tmp"
        )"
        if [[ ! "$hierarchy_bytes" =~ ^[1-9][0-9]*$ ]] ||
            [[ ! "$hierarchy_sha256" =~ ^[0-9a-f]{64}$ ]] ||
            [[ ! "$hierarchy_node_count" =~ ^[1-9][0-9]*$ ]] ||
            [[ ! "$hierarchy_package_count" =~ ^[1-9][0-9]*$ ]] ||
            [[ ! "$hierarchy_redacted_attribute_count" =~ ^[0-9]+$ ]] ||
            [[ ! "$hierarchy_sensitive_ui" =~ ^(true|false)$ ]]; then
            failure_reason="invalid_hierarchy_metrics"
        fi
    fi

    if timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell rm -f "$remote_path" \
        >"$remote_cleanup" 2>&1; then
        FAILURE_SCENE_REMOTE_CLEANUP_STATUS="passed"
    else
        FAILURE_SCENE_REMOTE_CLEANUP_STATUS="failed"
        if [[ -z "$failure_reason" ]]; then
            failure_reason="remote_final_cleanup_failed"
        fi
    fi

    if [[ -n "$failure_reason" ]]; then
        rm -f "$hierarchy_path" "$hierarchy_tmp" "$validation_path" "$validation_tmp"
        FAILURE_SCENE_HIERARCHY_CAPTURE_STATUS="failed"
        {
            printf 'failure_scene_hierarchy_contract=failed\n'
            printf 'failure_scene_hierarchy_failure_reason=%s\n' "$failure_reason"
            printf 'failure_scene_hierarchy_remote_cleanup=%s\n' \
                "$FAILURE_SCENE_REMOTE_CLEANUP_STATUS"
            printf 'failure_scene_sensitive_ui=%s\n' \
                "$FAILURE_SCENE_SENSITIVE_UI_STATUS"
        } >"$contract_tmp"
        mv "$contract_tmp" "$contract_path"
        return 1
    fi

    mv "$hierarchy_tmp" "$hierarchy_path"
    mv "$validation_tmp" "$validation_path"
    FAILURE_SCENE_HIERARCHY_CAPTURE_STATUS="passed"
    FAILURE_SCENE_SENSITIVE_UI_STATUS="$hierarchy_sensitive_ui"
    {
        printf 'failure_scene_hierarchy_contract=passed\n'
        printf 'failure_scene_hierarchy_remote_cleanup=passed\n'
        printf 'failure_scene_hierarchy_bytes=%s\n' "$hierarchy_bytes"
        printf 'failure_scene_hierarchy_sha256=%s\n' "$hierarchy_sha256"
        printf 'failure_scene_hierarchy_node_count=%s\n' "$hierarchy_node_count"
        printf 'failure_scene_hierarchy_package_count=%s\n' "$hierarchy_package_count"
        printf 'failure_scene_hierarchy_text_redaction=passed\n'
        printf 'failure_scene_hierarchy_redacted_attribute_count=%s\n' \
            "$hierarchy_redacted_attribute_count"
        printf 'failure_scene_hierarchy_sensitive_ui=%s\n' \
            "$FAILURE_SCENE_SENSITIVE_UI_STATUS"
    } >"$contract_tmp"
    mv "$contract_tmp" "$contract_path"
    return 0
}

capture_failure_scene() {
    if ((FAILURE_SCENE_CAPTURED)); then
        [[ "$FAILURE_SCENE_CAPTURE_STATUS" == "passed" ]]
        return
    fi
    FAILURE_SCENE_CAPTURED=1
    FAILURE_SCENE_CAPTURE_BEFORE_CLEANUP_STATUS="passed"
    local hierarchy_status=0
    local screenshot_status=0

    log "Failure evidence: capturing the active display and UI hierarchy before force-stop cleanup."
    capture_failure_scene_hierarchy || hierarchy_status=$?
    if ((hierarchy_status != 0)); then
        FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS="omitted_hierarchy_unverified"
        rm -f \
            "$OUT_DIR/screenshot-failure-before-cleanup.png" \
            "$OUT_DIR/screenshot-failure-before-cleanup-contract.txt"
    elif [[ "$FAILURE_SCENE_SENSITIVE_UI_STATUS" == "true" ]]; then
        FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS="omitted_sensitive_ui"
        rm -f \
            "$OUT_DIR/screenshot-failure-before-cleanup.png" \
            "$OUT_DIR/screenshot-failure-before-cleanup-contract.txt"
    else
        capture_failure_scene_screenshot || screenshot_status=$?
    fi
    if ((screenshot_status == 0 && hierarchy_status == 0)); then
        FAILURE_SCENE_CAPTURE_STATUS="passed"
    else
        FAILURE_SCENE_CAPTURE_STATUS="failed"
    fi
    {
        printf 'failure_scene_capture=%s\n' "$FAILURE_SCENE_CAPTURE_STATUS"
        printf 'failure_scene_capture_before_cleanup=%s\n' \
            "$FAILURE_SCENE_CAPTURE_BEFORE_CLEANUP_STATUS"
        printf 'failure_scene_screenshot_png_contract=%s\n' \
            "$FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS"
        printf 'failure_scene_hierarchy_contract=%s\n' \
            "$FAILURE_SCENE_HIERARCHY_CAPTURE_STATUS"
        printf 'failure_scene_hierarchy_remote_cleanup=%s\n' \
            "$FAILURE_SCENE_REMOTE_CLEANUP_STATUS"
        printf 'failure_scene_sensitive_ui=%s\n' \
            "$FAILURE_SCENE_SENSITIVE_UI_STATUS"
    } >"$OUT_DIR/failure-scene-capture-result.txt"
    [[ "$FAILURE_SCENE_CAPTURE_STATUS" == "passed" ]]
}

capture_exit_diagnostics() {
    if ((EXIT_DIAGNOSTICS_CAPTURED)); then
        return
    fi
    local screenshot_status=0
    local logcat_redaction_status=0
    EXIT_DIAGNOSTICS_CAPTURED=1
    set +e
    capture_exit_screenshot || screenshot_status=$?
    timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" logcat -d -v threadtime -t 6000 \
        >"$OUT_DIR/logcat-exit-unredacted.tmp" 2>&1
    PYTHONDONTWRITEBYTECODE=1 python3 "$RUNTIME_LOG_REDACTOR" \
        --input "$OUT_DIR/logcat-exit-unredacted.tmp" \
        --output "$OUT_DIR/logcat-exit.txt" \
        --report "$OUT_DIR/logcat-exit-redaction.txt" || logcat_redaction_status=$?
    rm -f "$OUT_DIR/logcat-exit-unredacted.tmp"
    timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell dumpsys vpn_management \
        >"$OUT_DIR/vpn-management-exit.txt" 2>&1
    timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s" \
        "$ADB_BIN" -s "$ADB_SERIAL" shell dumpsys activity activities \
        >"$OUT_DIR/activity-exit.txt" 2>&1
    set -e
    if ((logcat_redaction_status != 0)); then
        return "$logcat_redaction_status"
    fi
    return "$screenshot_status"
}

run_failure_cleanup_stop() {
    if ((!DEVICE_MUTATION_STARTED)) || ((JOURNEY_PASSED)); then
        return
    fi
    local cleanup_status
    local overall_status=0
    log "Failure cleanup: terminating the stale test runner while preserving the target URI grant."
    if adb_shell am force-stop "$TEST_PACKAGE_NAME" \
        >"$OUT_DIR/failure-force-stop-test.txt" 2>&1; then
        FAILURE_FORCE_STOP_TEST_STATUS="passed"
    else
        FAILURE_FORCE_STOP_TEST_STATUS="failed"
        overall_status=1
    fi

    log "Failure cleanup: recovering the persistent export lease and invoking production Host Stop."
    if timeout --signal=TERM --kill-after=10s 300s \
        "$ADB_BIN" -s "$ADB_SERIAL" shell am instrument -w -r \
        -e class "$CLEANUP_CLASS#$CLEANUP_TEST" \
        "$TEST_PACKAGE_NAME/$RUNNER" \
        >"$OUT_DIR/failure-cleanup-stop.txt" 2>&1; then
        cleanup_status=0
    else
        cleanup_status=$?
    fi
    local cleanup_evidence_status
    if PYTHONDONTWRITEBYTECODE=1 python3 "$CLEANUP_EVIDENCE_CONTRACT" \
        --input "$OUT_DIR/failure-cleanup-stop.txt" \
        --out "$OUT_DIR/failure-cleanup-evidence-contract.txt" \
        >"$OUT_DIR/failure-cleanup-evidence-contract.stdout.txt" \
        2>"$OUT_DIR/failure-cleanup-evidence-contract.stderr.txt"; then
        cleanup_evidence_status=0
    else
        cleanup_evidence_status=$?
    fi
    log "Failure cleanup: terminating the target only after export-lease recovery."
    if adb_shell am force-stop "$PACKAGE_NAME" \
        >"$OUT_DIR/failure-force-stop-target.txt" 2>&1; then
        FAILURE_FORCE_STOP_TARGET_STATUS="passed"
    else
        FAILURE_FORCE_STOP_TARGET_STATUS="failed"
        overall_status=1
    fi
    if ((cleanup_status == 0 && cleanup_evidence_status == 0)); then
        FAILURE_CLEANUP_STOP_STATUS="passed"
    else
        FAILURE_CLEANUP_STOP_STATUS="failed"
        overall_status=1
    fi
    {
        printf 'failure_force_stop_test=%s\n' "$FAILURE_FORCE_STOP_TEST_STATUS"
        printf 'failure_force_stop_target=%s\n' "$FAILURE_FORCE_STOP_TARGET_STATUS"
        printf 'failure_cleanup_stop=%s\n' "$FAILURE_CLEANUP_STOP_STATUS"
        printf 'failure_cleanup_exit_status=%s\n' "$cleanup_status"
        printf 'failure_cleanup_evidence_exit_status=%s\n' "$cleanup_evidence_status"
    } >"$OUT_DIR/failure-cleanup-result.txt"
    return "$overall_status"
}

run_final_cleanup_verification() {
    local cleanup_status
    log "Verifying typed STOPPED state and zero shared private-fixture residue."
    if timeout --signal=TERM --kill-after=10s 300s \
        "$ADB_BIN" -s "$ADB_SERIAL" shell am instrument -w -r \
        -e class "$CLEANUP_CLASS#$CLEANUP_TEST" \
        "$TEST_PACKAGE_NAME/$RUNNER" \
        >"$OUT_DIR/final-cleanup-verification.txt" 2>&1; then
        cleanup_status=0
    else
        cleanup_status=$?
    fi
    local cleanup_evidence_status
    if PYTHONDONTWRITEBYTECODE=1 python3 "$CLEANUP_EVIDENCE_CONTRACT" \
        --input "$OUT_DIR/final-cleanup-verification.txt" \
        --out "$OUT_DIR/final-cleanup-evidence-contract.txt" \
        --require-completed-export-attempt \
        >"$OUT_DIR/final-cleanup-evidence-contract.stdout.txt" \
        2>"$OUT_DIR/final-cleanup-evidence-contract.stderr.txt"; then
        cleanup_evidence_status=0
    else
        cleanup_evidence_status=$?
    fi
    if ((cleanup_status != 0 || cleanup_evidence_status != 0)); then
        FINAL_CLEANUP_VERIFICATION_STATUS="failed"
        {
            printf 'final_cleanup_verification=failed\n'
            printf 'cleanup_exit_status=%s\n' "$cleanup_status"
            printf 'cleanup_evidence_exit_status=%s\n' "$cleanup_evidence_status"
        } >"$OUT_DIR/final-cleanup-verification-result.txt"
        return 1
    fi
    FINAL_CLEANUP_VERIFICATION_STATUS="passed"
    {
        printf 'final_cleanup_verification=passed\n'
        printf 'cleanup_exit_status=0\n'
        printf 'cleanup_evidence_exit_status=0\n'
    } >"$OUT_DIR/final-cleanup-verification-result.txt"
    return 0
}

capture_final_contracts() {
    if [[ ! "$DEVICE_API" =~ ^[1-9][0-9]*$ ]]; then
        FAILURE_CONTRACT_CAPTURE_STATUS="failed"
        printf 'failure_contract_capture=failed\nreason=device_api_unavailable\n' \
            >"$OUT_DIR/failure-contract-capture-result.txt"
        return 1
    fi
    local contract_status=0
    if ! "$DEVICE_CONTRACT" \
        --serial "$ADB_SERIAL" \
        --expected-api "$DEVICE_API" \
        --expected-abi arm64-v8a \
        --same-as "$OUT_DIR/device-before.txt" \
        --out "$OUT_DIR/device-after.txt" \
        >"$OUT_DIR/device-after.stdout.txt" 2>&1; then
        contract_status=1
    fi
    if [[ -s "$FROZEN_CANONICAL_BUILD_EVIDENCE" && -s "$BUILD_EVIDENCE" ]]; then
        if ! verify_frozen_evidence; then
            contract_status=1
        fi
        if ! PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
            verify \
            "${build_evidence_args[@]}" \
            >"$OUT_DIR/build-evidence-after.txt" 2>&1; then
            contract_status=1
        fi
    else
        contract_status=1
    fi
    if [[ -s "$APP_APK" ]]; then
        if ! "$INSTALLED_APK_CONTRACT" \
            --serial "$ADB_SERIAL" \
            --package "$PACKAGE_NAME" \
            --apk "$APP_APK" \
            --out "$OUT_DIR/installed-app-after.txt" \
            >"$OUT_DIR/installed-app-after.stdout.txt" 2>&1; then
            contract_status=1
        fi
    else
        contract_status=1
    fi
    if [[ -s "$TEST_APK" ]]; then
        if ! "$INSTALLED_APK_CONTRACT" \
            --serial "$ADB_SERIAL" \
            --package "$TEST_PACKAGE_NAME" \
            --apk "$TEST_APK" \
            --out "$OUT_DIR/installed-test-after.txt" \
            >"$OUT_DIR/installed-test-after.stdout.txt" 2>&1; then
            contract_status=1
        fi
    else
        contract_status=1
    fi
    if ((contract_status == 0)); then
        FAILURE_CONTRACT_CAPTURE_STATUS="passed"
    else
        FAILURE_CONTRACT_CAPTURE_STATUS="failed"
    fi
    printf 'failure_contract_capture=%s\n' "$FAILURE_CONTRACT_CAPTURE_STATUS" \
        >"$OUT_DIR/failure-contract-capture-result.txt"
    return "$contract_status"
}

uninstall_test_package() {
    local output_path="$1"
    local raw_output="${output_path}.raw"
    local uninstall_status
    if "$ADB_BIN" -s "$ADB_SERIAL" uninstall "$TEST_PACKAGE_NAME" \
        >"$raw_output" 2>&1; then
        uninstall_status=0
    else
        uninstall_status=$?
    fi
    tr -d '\r' <"$raw_output" >"$output_path"
    rm -f "$raw_output"
    if ((uninstall_status != 0)) || ! grep -qxF "Success" "$output_path"; then
        printf 'uninstall_exit_status=%s\n' "$uninstall_status" \
            >"${output_path}.result"
        return 1
    fi
    printf 'uninstall_exit_status=0\n' >"${output_path}.result"
    return 0
}

on_exit() {
    local exit_status=$?
    trap - EXIT
    if ((exit_status != 0)); then
        if ((DEVICE_MUTATION_STARTED)); then
            capture_failure_scene || true
            run_failure_cleanup_stop || true
            capture_exit_diagnostics || true
            capture_final_contracts || true
            if uninstall_test_package "$OUT_DIR/failure-uninstall-test-package.txt"; then
                FAILURE_TEST_UNINSTALL_STATUS="passed"
            else
                FAILURE_TEST_UNINSTALL_STATUS="failed"
            fi
        fi
        {
            printf 'android_physical_arm64_full_ui_journey=failed\n'
            printf 'instrumented_finally_completion=unverified\n'
            printf 'failure_scene_capture=%s\n' "$FAILURE_SCENE_CAPTURE_STATUS"
            printf 'failure_scene_capture_before_cleanup=%s\n' \
                "$FAILURE_SCENE_CAPTURE_BEFORE_CLEANUP_STATUS"
            printf 'failure_scene_screenshot_png_contract=%s\n' \
                "$FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS"
            printf 'failure_scene_hierarchy_contract=%s\n' \
                "$FAILURE_SCENE_HIERARCHY_CAPTURE_STATUS"
            printf 'failure_scene_hierarchy_remote_cleanup=%s\n' \
                "$FAILURE_SCENE_REMOTE_CLEANUP_STATUS"
            printf 'failure_scene_sensitive_ui=%s\n' \
                "$FAILURE_SCENE_SENSITIVE_UI_STATUS"
            printf 'failure_force_stop_test=%s\n' "$FAILURE_FORCE_STOP_TEST_STATUS"
            printf 'failure_force_stop_target=%s\n' "$FAILURE_FORCE_STOP_TARGET_STATUS"
            printf 'failure_cleanup_stop=%s\n' "$FAILURE_CLEANUP_STOP_STATUS"
            printf 'failure_contract_capture=%s\n' "$FAILURE_CONTRACT_CAPTURE_STATUS"
            printf 'failure_test_package_uninstall=%s\n' "$FAILURE_TEST_UNINSTALL_STATUS"
            printf 'exit_screenshot_png_contract=%s\n' "$EXIT_SCREENSHOT_CAPTURE_STATUS"
            printf 'same_app_state_between_steps=true\n'
            printf 'browser_acceptance_source=android_action_view_ui\n'
            printf 'browser_page_render_proof=accessibility_site_feature_allowlist\n'
            printf 'shell_l4_probe_used=false\n'
        } >"$OUT_DIR/failure-summary.txt"
    fi
    exit "$exit_status"
}
trap on_exit EXIT

log "Validating the fail-closed source contract before any device mutation."
PYTHONDONTWRITEBYTECODE=1 python3 "$SOURCE_CONTRACT" \
    --repo-root "$REPO_ROOT" \
    --out "$OUT_DIR/source-contract.txt" \
    >"$OUT_DIR/source-contract.stdout.txt"

DEVICE_API="$(adb_shell getprop ro.build.version.sdk | tr -d '\r')"
if [[ ! "$DEVICE_API" =~ ^[1-9][0-9]*$ ]]; then
    echo "The full physical UI journey could not read a canonical Android API level." >&2
    exit 2
fi
if ((REFERENCE_API29)); then
    if [[ "$DEVICE_API" != "29" ]]; then
        echo "The reference API 29 full UI journey requires exact Android API 29." >&2
        exit 2
    fi
    ACCEPTANCE_API_PROFILE="reference_api29"
    REFERENCE_API29_VALUE="true"
else
    if ((DEVICE_API < 35)); then
        echo "The default full physical UI journey requires Android API 35 or newer." >&2
        exit 2
    fi
    ACCEPTANCE_API_PROFILE="api35_plus"
    REFERENCE_API29_VALUE="false"
fi

log "Binding the run to one physical arm64 device and exact boot session."
"$DEVICE_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --expected-api "$DEVICE_API" \
    --expected-abi arm64-v8a \
    --out "$OUT_DIR/device-before.txt" \
    >"$OUT_DIR/device-before.stdout.txt"
grep -qxF "android_device_kind=physical" "$OUT_DIR/device-before.txt" || {
    echo "The full UI journey rejects emulator devices." >&2
    exit 1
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

if ((RUN_BUILD)); then
    log "Building one current arm64 AAR and one exact app/androidTest APK pair."
    make -C "$REPO_ROOT" android-aar-arm64 >"$OUT_DIR/build-arm64-aar.txt" 2>&1
    verify_private_yaml_device_binding \
        "$OUT_DIR/private-yaml-device-after-aar-before-install.txt"
    assert_device_ui_ready before-install
    DEVICE_MUTATION_STARTED=1
    "$INSTALL_DEBUG_TEST" \
        --serial "$ADB_SERIAL" \
        --aar-abi arm64-v8a \
        --target-platform android-arm64 \
        --split-per-abi \
        --confirm-device-install-ui \
        >"$OUT_DIR/install-app-test.txt" 2>&1
else
    log "Verifying the already-built exact arm64 app/androidTest APK pair."
    verify_private_yaml_device_binding \
        "$OUT_DIR/private-yaml-device-before-reused-install.txt"
    assert_device_ui_ready before-install
    DEVICE_MUTATION_STARTED=1
    if ((APKS_ALREADY_REINSTALLED)); then
        log "Reusing the caller's immediately preceding ordered app/androidTest reinstall."
        printf 'install_mode=caller_ordered_reinstall\n' >"$OUT_DIR/install-app-test.txt"
    else
        log "Reinstalling the already-built exact arm64 app/androidTest APK pair."
        "$INSTALL_DEBUG_TEST" \
            --serial "$ADB_SERIAL" \
            --aar-abi arm64-v8a \
            --target-platform android-arm64 \
            --split-per-abi \
            --reuse-built-apks \
            --confirm-device-install-ui \
            >"$OUT_DIR/install-app-test.txt" 2>&1
    fi
fi

for artifact in "$AAR_PATH" "$APP_APK" "$TEST_APK" "$BUILD_EVIDENCE"; do
    if [[ ! -s "$artifact" ]]; then
        echo "Required full UI journey artifact is missing or empty: $artifact" >&2
        exit 1
    fi
done

log "Freezing source/AAR/app/test APK hashes and verifying packaged private YAML bytes."
PYTHONDONTWRITEBYTECODE=1 python3 "$BUILD_EVIDENCE_TOOL" \
    verify \
    "${build_evidence_args[@]}" \
    >"$OUT_DIR/build-evidence-before.txt"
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
verify_private_yaml_asset_binding "before"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --package "$PACKAGE_NAME" \
    --apk "$APP_APK" \
    --out "$OUT_DIR/installed-app-before.txt" \
    >"$OUT_DIR/installed-app-before.stdout.txt"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --package "$TEST_PACKAGE_NAME" \
    --apk "$TEST_APK" \
    --out "$OUT_DIR/installed-test-before.txt" \
    >"$OUT_DIR/installed-test-before.stdout.txt"

assert_device_ui_ready before-pm-clear
log "DESTRUCTIVE ACKNOWLEDGED: the next one-time pm clear destroys all saved NetPilot profiles,"
log "settings, diagnostics, and app/test state. No later journey step clears or replaces state."
adb_shell pm clear "$PACKAGE_NAME" | tr -d '\r' >"$OUT_DIR/pm-clear-app-once.txt"
adb_shell pm clear "$TEST_PACKAGE_NAME" | tr -d '\r' >"$OUT_DIR/pm-clear-test-once.txt"
grep -qxF "Success" "$OUT_DIR/pm-clear-app-once.txt" || {
    echo "One-time main app pm clear failed; verify USB-debugging security controls." >&2
    exit 1
}
grep -qxF "Success" "$OUT_DIR/pm-clear-test-once.txt" || {
    echo "One-time test app pm clear failed; verify USB-debugging security controls." >&2
    exit 1
}
if ((DEVICE_API >= 33)); then
    adb_shell pm grant "$PACKAGE_NAME" android.permission.POST_NOTIFICATIONS \
        >"$OUT_DIR/notification-grant.txt"
fi
adb_shell appops set "$PACKAGE_NAME" ACTIVATE_VPN default >"$OUT_DIR/vpn-appop-reset.txt"
adb_shell appops get "$PACKAGE_NAME" ACTIVATE_VPN >"$OUT_DIR/vpn-appop-before.txt"

{
    printf 'schema=netpilot.android-physical-arm64-full-ui-journey.v1\n'
    printf 'started_at=%s\n' "$STARTED_AT"
    printf 'device_serial=%s\n' "$ADB_SERIAL"
    printf 'device_api=%s\n' "$DEVICE_API"
    printf 'acceptance_api_profile=%s\n' "$ACCEPTANCE_API_PROFILE"
    printf 'device_abi=arm64-v8a\n'
    printf 'boot_id=%s\n' \
        "$(awk -F= '$1 == "android_device_boot_id" { print $2 }' "$OUT_DIR/device-before.txt")"
    printf 'source_sha256=%s\n' "$(build_value source_sha256)"
    printf 'aar_sha256=%s\n' "$(build_value aar_sha256)"
    printf 'app_apk_sha256=%s\n' "$(build_value app_apk_sha256)"
    printf 'test_apk_sha256=%s\n' "$(build_value test_apk_sha256)"
    printf 'fixture_sha256=%s\n' "$FIXTURE_SHA256"
    printf 'fixture_bytes=%s\n' "$FIXTURE_BYTES"
    printf 'private_yaml_device_path=%s\n' "$PRIVATE_YAML_DEVICE_PATH"
    printf 'private_yaml_device_sha256=%s\n' "$PRIVATE_YAML_DEVICE_SHA256"
    printf 'private_yaml_device_bytes=%s\n' "$PRIVATE_YAML_DEVICE_BYTES"
    printf 'private_yaml_source_chain_match=true\n'
    printf 'pm_clear_count_main=1\n'
    printf 'pm_clear_count_test=1\n'
    printf 'same_app_state_between_steps=true\n'
    printf 'browser_acceptance_source=android_action_view_ui\n'
    printf 'browser_page_render_proof=accessibility_site_feature_allowlist\n'
    printf 'shell_l4_probe_used=false\n'
    printf 'failure_cleanup_strategy=instrumented_finally_then_host_pre_cleanup_capture_test_stop_grant_preserving_cleanup_target_stop\n'
} >"$RUN_MARKER"

prepare_reference_api29_picker_source
assert_device_ui_ready before-instrumentation
log "Running one uninterrupted Flutter/system-picker/VPN/browser/diagnostics journey."
set +e
timeout --signal=TERM --kill-after=15s "${INSTRUMENTATION_TIMEOUT_SECONDS}s" \
    "$ADB_BIN" -s "$ADB_SERIAL" shell am instrument -w -r \
    -e "$TEST_ARGUMENT" true \
    -e "$REFERENCE_API29_ARGUMENT" "$REFERENCE_API29_VALUE" \
    -e "$REFERENCE_API29_FILE_NAME_ARGUMENT" "$REFERENCE_API29_FILE_NAME_VALUE" \
    -e "$YAML_SHA_ARGUMENT" "$FIXTURE_SHA256" \
    -e "$YAML_BYTES_ARGUMENT" "$FIXTURE_BYTES" \
    -e class "$TEST_CLASS#$TEST_NAME" \
    "$TEST_PACKAGE_NAME/$RUNNER" \
    2>&1 | tee "$OUT_DIR/instrumentation.txt"
instrumentation_status=${PIPESTATUS[0]}
set -e
if ((instrumentation_status != 0)); then
    echo "Full physical UI instrumentation failed with status $instrumentation_status." >&2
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
    >"$OUT_DIR/instrumentation-contract.txt"
pass_status_count="$(
    awk -v marker="$PASS_STATUS_LINE" '$0 == marker { count += 1 } END { print count + 0 }' \
        "$OUT_DIR/instrumentation.txt"
)"
if [[ "$pass_status_count" != "1" ]]; then
    echo "Full UI test must emit its exact instrumentation pass marker once; found $pass_status_count." >&2
    exit 1
fi

PYTHONDONTWRITEBYTECODE=1 python3 "$EVIDENCE_CONTRACT" \
    --input "$OUT_DIR/instrumentation.txt" \
    --out "$OUT_DIR/full-ui-evidence-contract.txt" \
    >"$OUT_DIR/full-ui-evidence-contract.stdout.txt"
verify_reference_api29_export_cleanup
grep -E "^INSTRUMENTATION_STATUS: ${STAGE_STATUS_KEY}=|^INSTRUMENTATION_STATUS: netpilot_full_physical_ui_" \
    "$OUT_DIR/instrumentation.txt" >"$OUT_DIR/stage-evidence.txt"
session_evidence_count="$(
    awk -F= '$1 == "session_evidence_count" { print $2; exit }' \
        "$OUT_DIR/full-ui-evidence-contract.txt"
)"
artifact_evidence_count="$(
    awk -F= '$1 == "artifact_evidence_count" { print $2; exit }' \
        "$OUT_DIR/full-ui-evidence-contract.txt"
)"
browser_page_render_evidence_count="$(
    awk -F= '$1 == "browser_page_render_evidence_count" { print $2; exit }' \
        "$OUT_DIR/full-ui-evidence-contract.txt"
)"
positive_download_observation_count="$(
    awk -F= '$1 == "positive_download_observation_count" { print $2; exit }' \
        "$OUT_DIR/full-ui-evidence-contract.txt"
)"

log "Revalidating the same device boot, source/AAR/APKs, and installed bytes after all steps."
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
    >"$OUT_DIR/build-evidence-after.txt"
verify_private_yaml_asset_binding "after"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --package "$PACKAGE_NAME" \
    --apk "$APP_APK" \
    --out "$OUT_DIR/installed-app-after.txt" \
    >"$OUT_DIR/installed-app-after.stdout.txt"
"$INSTALLED_APK_CONTRACT" \
    --serial "$ADB_SERIAL" \
    --package "$TEST_PACKAGE_NAME" \
    --apk "$TEST_APK" \
    --out "$OUT_DIR/installed-test-after.txt" \
    >"$OUT_DIR/installed-test-after.stdout.txt"

run_final_cleanup_verification || {
    echo "Final cleanup did not prove typed STOPPED state and zero fixture residue." >&2
    exit 1
}
capture_exit_diagnostics
log "Removing only the private-fixture androidTest package; retaining the tested app and stopped state."
uninstall_test_package "$OUT_DIR/uninstall-test-package.txt" || {
    echo "The private-fixture androidTest package could not be removed securely." >&2
    exit 1
}

verify_frozen_evidence
verify_private_yaml_asset_binding "before-summary"
SUMMARY_TMP="$OUT_DIR/.summary.txt.tmp"
{
    printf 'android_physical_arm64_full_ui_journey=passed\n'
    printf 'android_physical_arm64_full_ui_journey_source_sha256=%s\n' \
        "$(build_value source_sha256)"
    printf 'android_physical_arm64_full_ui_journey_aar_sha256=%s\n' \
        "$(build_value aar_sha256)"
    printf 'android_physical_arm64_full_ui_journey_app_apk_sha256=%s\n' \
        "$(build_value app_apk_sha256)"
    printf 'android_physical_arm64_full_ui_journey_test_apk_sha256=%s\n' \
        "$(build_value test_apk_sha256)"
    printf 'android_physical_arm64_full_ui_journey_device_api=%s\n' "$DEVICE_API"
    printf 'android_physical_arm64_full_ui_journey_api_profile=%s\n' \
        "$ACCEPTANCE_API_PROFILE"
    printf 'android_physical_arm64_full_ui_journey_device_abi=arm64-v8a\n'
    printf 'android_physical_arm64_full_ui_journey_boot_id=%s\n' \
        "$(awk -F= '$1 == "android_device_boot_id" { print $2 }' "$OUT_DIR/device-before.txt")"
    printf 'android_physical_arm64_full_ui_journey_fixture_sha256=%s\n' "$FIXTURE_SHA256"
    printf 'android_physical_arm64_full_ui_journey_fixture_bytes=%s\n' "$FIXTURE_BYTES"
    printf 'android_physical_arm64_full_ui_journey_private_yaml_device_path=%s\n' \
        "$PRIVATE_YAML_DEVICE_PATH"
    printf 'android_physical_arm64_full_ui_journey_private_yaml_device_sha256=%s\n' \
        "$PRIVATE_YAML_DEVICE_SHA256"
    printf 'android_physical_arm64_full_ui_journey_private_yaml_device_bytes=%s\n' \
        "$PRIVATE_YAML_DEVICE_BYTES"
    printf 'android_physical_arm64_full_ui_journey_private_yaml_source_chain_match=true\n'
    printf 'android_physical_arm64_full_ui_journey_stage_count=%s\n' "${#REQUIRED_STAGES[@]}"
    printf 'android_physical_arm64_full_ui_journey_session_evidence_count=%s\n' \
        "$session_evidence_count"
    printf 'android_physical_arm64_full_ui_journey_artifact_evidence_count=%s\n' \
        "$artifact_evidence_count"
    printf 'android_physical_arm64_full_ui_journey_browser_page_render_evidence_count=%s\n' \
        "$browser_page_render_evidence_count"
    printf 'android_physical_arm64_full_ui_journey_positive_download_observation_count=%s\n' \
        "$positive_download_observation_count"
    printf 'same_app_state_between_steps=true\n'
    printf 'browser_acceptance_source=android_action_view_ui\n'
    printf 'browser_page_render_proof=accessibility_site_feature_allowlist\n'
    printf 'shell_l4_probe_used=false\n'
    printf 'structured_evidence_contract=passed\n'
    printf 'final_stopped_evidence=passed\n'
    printf 'instrumented_finally_completion=passed\n'
    printf 'reference_api29_host_export_cleanup=%s\n' \
        "$REFERENCE_API29_HOST_EXPORT_CLEANUP_STATUS"
    printf 'final_cleanup_verification=%s\n' "$FINAL_CLEANUP_VERIFICATION_STATUS"
    printf 'exit_screenshot_png_contract=%s\n' "$EXIT_SCREENSHOT_CAPTURE_STATUS"
    printf 'test_package_uninstall=passed\n'
    printf 'main_apk_retained=true\n'
    printf 'final_app_state_retained=true\n'
} >"$SUMMARY_TMP"
mv "$SUMMARY_TMP" "$OUT_DIR/summary.txt"
JOURNEY_PASSED=1
cat "$OUT_DIR/summary.txt"

trap - EXIT
log "Full physical arm64 UI journey passed; evidence=$OUT_DIR"
