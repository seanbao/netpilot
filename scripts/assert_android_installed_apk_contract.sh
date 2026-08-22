#!/usr/bin/env bash
set -euo pipefail

ADB_BIN="${ADB_BIN:-adb}"
SERIAL="${ANDROID_SERIAL:-}"
APK_PATH=""
PACKAGE_NAME="app.netpilot.android"
OUT_FILE=""
ANDROID_TOYBOX="/system/bin/toybox"
HASH_TIMEOUT_SECONDS="${ANDROID_INSTALLED_APK_HASH_TIMEOUT_SECONDS:-30}"
HASH_MAX_ATTEMPTS="${ANDROID_INSTALLED_APK_HASH_MAX_ATTEMPTS:-3}"

usage() {
    cat <<'EOF'
Usage: scripts/assert_android_installed_apk_contract.sh --serial SERIAL --apk PATH [options]

Fail unless the selected online device has exactly one installed base APK for
the package and its bytes have the same SHA-256 as the verified local APK.

Options:
  --package NAME  Installed application ID. Default: app.netpilot.android
  --out FILE      Atomically write the verified hash evidence to FILE.
EOF
}

while (($#)); do
    case "$1" in
        --serial)
            SERIAL="$2"
            shift 2
            ;;
        --apk)
            APK_PATH="$2"
            shift 2
            ;;
        --package)
            PACKAGE_NAME="$2"
            shift 2
            ;;
        --out)
            OUT_FILE="$2"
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

if [[ -z "$SERIAL" || -z "$APK_PATH" ]]; then
    echo "--serial and --apk are required." >&2
    exit 2
fi
if [[ ! "$HASH_TIMEOUT_SECONDS" =~ ^[1-9][0-9]*$ ]] ||
    [[ ! "$HASH_MAX_ATTEMPTS" =~ ^[1-9][0-9]*$ ]]; then
    echo "Installed APK hash timeout and attempt count must be positive integers." >&2
    exit 2
fi
if [[ ! -f "$APK_PATH" ]]; then
    echo "Verified local APK does not exist: $APK_PATH" >&2
    exit 1
fi

state="$($ADB_BIN -s "$SERIAL" get-state 2>/dev/null | tr -d '\r')"
if [[ "$state" != "device" ]]; then
    echo "Android device '$SERIAL' is not online; adb state is '${state:-missing}'." >&2
    exit 1
fi

mapfile -t installed_paths < <(
    "$ADB_BIN" -s "$SERIAL" shell pm path "$PACKAGE_NAME" \
        | tr -d '\r' \
        | sed -n 's/^package://p'
)
if ((${#installed_paths[@]} != 1)); then
    echo "Installed package '$PACKAGE_NAME' must expose exactly one base APK; found ${#installed_paths[@]}." >&2
    exit 1
fi
installed_path="${installed_paths[0]}"
if [[ -z "$installed_path" ]]; then
    echo "Installed package '$PACKAGE_NAME' returned an empty APK path." >&2
    exit 1
fi
if [[ ! "$installed_path" =~ ^/[-A-Za-z0-9._/+=,@~:]+$ ]]; then
    echo "Installed package '$PACKAGE_NAME' returned an unsafe APK path." >&2
    exit 1
fi

local_sha256="$(sha256sum "$APK_PATH" | awk '{print $1}')"
installed_sha256=""
hash_attempts=0
hash_last_status=0
hash_last_output=""
for ((attempt = 1; attempt <= HASH_MAX_ATTEMPTS; attempt += 1)); do
    hash_attempts="$attempt"
    hash_last_status=0
    hash_last_output="$(
        timeout --foreground --kill-after=2s "${HASH_TIMEOUT_SECONDS}s" \
            "$ADB_BIN" -s "$SERIAL" exec-out \
            "$ANDROID_TOYBOX" sha256sum "$installed_path" 2>&1
    )" || hash_last_status=$?
    hash_last_output="${hash_last_output//$'\r'/}"
    if ((hash_last_status == 0)); then
        mapfile -t hash_lines <<<"$hash_last_output"
        hash_value=""
        reported_path=""
        hash_extra=""
        if ((${#hash_lines[@]} == 1)); then
            read -r hash_value reported_path hash_extra <<<"${hash_lines[0]}"
        fi
        if [[ "$hash_value" =~ ^[a-f0-9]{64}$ ]] &&
            [[ "$reported_path" == "$installed_path" ]] &&
            [[ -z "$hash_extra" ]]; then
            installed_sha256="$hash_value"
            break
        fi
        hash_last_status=65
    fi
    device_state="$($ADB_BIN -s "$SERIAL" get-state 2>/dev/null | tr -d '\r')" || true
    if [[ "$device_state" != "device" ]]; then
        break
    fi
    if ((attempt < HASH_MAX_ATTEMPTS)); then
        sleep 1
    fi
done
if [[ -z "$installed_sha256" ]]; then
    echo "Could not obtain a bounded device-side SHA-256 for '$PACKAGE_NAME' after " \
        "$hash_attempts attempt(s); last status=$hash_last_status, " \
        "output='${hash_last_output//$'\n'/ }'." >&2
    exit 1
fi
if [[ "$installed_sha256" != "$local_sha256" ]]; then
    echo "Installed APK SHA-256 mismatch on '$SERIAL': got $installed_sha256, expected $local_sha256." >&2
    exit 1
fi

report="$(printf '%s\n' \
    "android_installed_apk_contract=passed" \
    "android_installed_apk_serial=$SERIAL" \
    "android_installed_apk_package=$PACKAGE_NAME" \
    "android_installed_apk_local_path=$APK_PATH" \
    "android_installed_apk_device_path=$installed_path" \
    "android_installed_apk_sha256=$local_sha256" \
    "android_installed_apk_hash_source=device_toybox_sha256sum" \
    "android_installed_apk_hash_attempts=$hash_attempts")"
printf '%s\n' "$report"

if [[ -n "$OUT_FILE" ]]; then
    out_dir="$(dirname "$OUT_FILE")"
    mkdir -p "$out_dir"
    tmp_file="$(mktemp "$out_dir/.android-installed-apk-contract.XXXXXX")"
    cleanup() {
        rm -f "$tmp_file"
    }
    trap cleanup EXIT
    printf '%s\n' "$report" >"$tmp_file"
    mv -f "$tmp_file" "$OUT_FILE"
    trap - EXIT
fi
