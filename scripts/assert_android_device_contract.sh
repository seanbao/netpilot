#!/usr/bin/env bash
set -euo pipefail

ADB_BIN="${ADB_BIN:-adb}"
SERIAL="${ANDROID_SERIAL:-}"
EXPECTED_API=""
EXPECTED_ABI=""
OUT_FILE=""
SAME_AS_FILE=""

usage() {
    cat <<'EOF'
Usage: scripts/assert_android_device_contract.sh --serial SERIAL --expected-api API --expected-abi ABI [--out FILE] [--same-as FILE]

Fail unless the selected online adb device has the exact requested Android API
and primary ABI. This prevents an x64 or newer emulator from satisfying the
API 24 arm64 device matrix by accident.

When --out is set, the script atomically writes the values read from adb so the
connected-test verifier can consume real device evidence instead of a caller-
supplied API label.

When --same-as is set, the freshly captured identity must exactly match the
earlier evidence, including the kernel boot ID. This rejects device replacement
or reboot between the before/after checkpoints.
EOF
}

while (($#)); do
    case "$1" in
        --serial)
            SERIAL="$2"
            shift 2
            ;;
        --expected-api)
            EXPECTED_API="$2"
            shift 2
            ;;
        --expected-abi)
            EXPECTED_ABI="$2"
            shift 2
            ;;
        --out)
            OUT_FILE="$2"
            shift 2
            ;;
        --same-as)
            SAME_AS_FILE="$2"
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

if [[ -z "$SERIAL" || -z "$EXPECTED_API" || -z "$EXPECTED_ABI" ]]; then
    echo "--serial, --expected-api, and --expected-abi are required." >&2
    exit 2
fi
if [[ ! "$EXPECTED_API" =~ ^[1-9][0-9]*$ ]]; then
    echo "--expected-api must be a positive integer." >&2
    exit 2
fi

state="$($ADB_BIN -s "$SERIAL" get-state 2>/dev/null | tr -d '\r')"
if [[ "$state" != "device" ]]; then
    echo "Android device '$SERIAL' is not online; adb state is '${state:-missing}'." >&2
    exit 1
fi

actual_api="$($ADB_BIN -s "$SERIAL" shell getprop ro.build.version.sdk | tr -d '\r')"
actual_abi="$($ADB_BIN -s "$SERIAL" shell getprop ro.product.cpu.abi | tr -d '\r')"
actual_fingerprint="$($ADB_BIN -s "$SERIAL" shell getprop ro.build.fingerprint | tr -d '\r')"
actual_boot_id="$($ADB_BIN -s "$SERIAL" shell cat /proc/sys/kernel/random/boot_id | tr -d '\r')"
actual_qemu="$($ADB_BIN -s "$SERIAL" shell getprop ro.kernel.qemu | tr -d '\r')"
actual_boot_qemu="$($ADB_BIN -s "$SERIAL" shell getprop ro.boot.qemu | tr -d '\r')"
actual_hardware="$($ADB_BIN -s "$SERIAL" shell getprop ro.hardware | tr -d '\r')"
actual_device="$($ADB_BIN -s "$SERIAL" shell getprop ro.product.device | tr -d '\r')"
actual_manufacturer="$($ADB_BIN -s "$SERIAL" shell getprop ro.product.manufacturer | tr -d '\r')"
actual_model="$($ADB_BIN -s "$SERIAL" shell getprop ro.product.model | tr -d '\r')"
if [[ "$actual_api" != "$EXPECTED_API" ]]; then
    echo "Android API mismatch on '$SERIAL': got '${actual_api:-missing}', expected '$EXPECTED_API'." >&2
    exit 1
fi
if [[ "$actual_abi" != "$EXPECTED_ABI" ]]; then
    echo "Android primary ABI mismatch on '$SERIAL': got '${actual_abi:-missing}', expected '$EXPECTED_ABI'." >&2
    exit 1
fi
if [[ -z "$actual_fingerprint" ]]; then
    echo "Android build fingerprint is missing on '$SERIAL'." >&2
    exit 1
fi
if [[ ! "$actual_boot_id" =~ ^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$ ]]; then
    echo "Android kernel boot ID is missing or malformed on '$SERIAL'." >&2
    exit 1
fi
emulator_signal="$SERIAL $actual_fingerprint $actual_hardware $actual_device"
if [[ "$SERIAL" == emulator-* ||
      "$actual_qemu" == "1" ||
      "$actual_boot_qemu" == "1" ||
      "$emulator_signal" =~ (goldfish|ranchu|cuttlefish|cutf_cvm|vbox|generic_x86|sdk_gphone|emulator) ]]; then
    device_kind="emulator"
else
    device_kind="physical"
fi

report="$(printf '%s\n' \
    "android_device_contract=passed" \
    "android_device_serial=$SERIAL" \
    "android_device_api=$actual_api" \
    "android_device_primary_abi=$actual_abi" \
    "android_device_build_fingerprint=$actual_fingerprint" \
    "android_device_boot_id=${actual_boot_id,,}" \
    "android_device_kind=$device_kind" \
    "android_device_hardware=$actual_hardware" \
    "android_device_product=$actual_device" \
    "android_device_manufacturer=$actual_manufacturer" \
    "android_device_model=$actual_model")"

if [[ -n "$SAME_AS_FILE" ]]; then
    if [[ ! -f "$SAME_AS_FILE" ]]; then
        echo "Android device continuity evidence does not exist: $SAME_AS_FILE" >&2
        exit 2
    fi
    earlier_report="$(cat "$SAME_AS_FILE")"
    if [[ "$earlier_report" != "$report" ]]; then
        echo "Android device continuity mismatch: the selected device or boot session changed." >&2
        diff -u "$SAME_AS_FILE" <(printf '%s\n' "$report") >&2 || true
        exit 1
    fi
fi
printf '%s\n' "$report"

if [[ -n "$OUT_FILE" ]]; then
    out_dir="$(dirname "$OUT_FILE")"
    mkdir -p "$out_dir"
    tmp_file="$(mktemp "$out_dir/.android-device-contract.XXXXXX")"
    cleanup() {
        rm -f "$tmp_file"
    }
    trap cleanup EXIT
    printf '%s\n' "$report" >"$tmp_file"
    mv -f "$tmp_file" "$OUT_FILE"
    trap - EXIT
fi
