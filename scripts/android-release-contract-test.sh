#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# shellcheck source=env.sh
source "$SCRIPT_DIR/env.sh"

OUT_DIR="${OUT_DIR:-$REPO_ROOT/tmp/android-release-contract/$(date +%Y%m%d-%H%M%S)}"
AAR_ABI="${ANDROID_RELEASE_CONTRACT_ABI:-x86_64}"
AAR_VARIANT="standard"
AAR_PATH="$REPO_ROOT/ui/flutter/android/app/libs/netpilot-$AAR_VARIANT-$AAR_ABI.aar"
case "$AAR_ABI" in
    x86_64)
        APK_PATH="$REPO_ROOT/ui/flutter/build/app/outputs/flutter-apk/app-release.apk"
        TARGET_PLATFORM="android-x64"
        ARTIFACT_LABEL="x64"
        BUILD_EXTRA_ARGS=()
        VERIFY_EXTRA_ARGS=()
        AAR_MAKE_TARGET="android-aar-x64"
        ;;
    arm64-v8a)
        APK_PATH="$REPO_ROOT/ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk"
        TARGET_PLATFORM="android-arm64"
        ARTIFACT_LABEL="arm64-v8a"
        BUILD_EXTRA_ARGS=(--split-per-abi)
        VERIFY_EXTRA_ARGS=(--flutter-split-per-abi)
        AAR_MAKE_TARGET="android-aar-arm64"
        ;;
    *)
        echo "Unsupported Android release contract ABI: $AAR_ABI" >&2
        exit 2
        ;;
esac
APK_SHA1_PATH="$APK_PATH.sha1"
CONTRACT_APK_PATH="$OUT_DIR/app-$ARTIFACT_LABEL-ephemeral-release.apk"
mkdir -p "$REPO_ROOT/tmp"
WORK_DIR="$(mktemp -d "$REPO_ROOT/tmp/netpilot-release-contract-XXXXXX")"
BACKUP_APK=""
BACKUP_APK_SHA1=""
ORIGINAL_APK_PRESENT=0
ORIGINAL_APK_SHA1_PRESENT=0
BUILD_STARTED=0

cleanup() {
    # A failed preflight can run before either original has been inventoried.
    # Nothing in the build output belongs to this run until Flutter starts.
    if ((BUILD_STARTED == 0)); then
        rm -rf "$WORK_DIR"
        return
    fi
    if [[ -n "$BACKUP_APK" && -f "$BACKUP_APK" ]]; then
        mv -f "$BACKUP_APK" "$APK_PATH"
    elif ((ORIGINAL_APK_PRESENT == 0)); then
        rm -f "$APK_PATH"
    else
        echo "warning: release contract could not restore the original APK backup" >&2
    fi
    if [[ -n "$BACKUP_APK_SHA1" && -f "$BACKUP_APK_SHA1" ]]; then
        mv -f "$BACKUP_APK_SHA1" "$APK_SHA1_PATH"
    elif ((ORIGINAL_APK_SHA1_PRESENT == 0)); then
        rm -f "$APK_SHA1_PATH"
    else
        echo "warning: release contract could not restore the original APK checksum backup" >&2
    fi
    rm -rf "$WORK_DIR"
}
trap cleanup EXIT

sha256_file() {
    python3 - "$1" <<'PY'
from pathlib import Path
import hashlib
import sys

digest = hashlib.sha256()
with Path(sys.argv[1]).open("rb") as handle:
    for chunk in iter(lambda: handle.read(1024 * 1024), b""):
        digest.update(chunk)
print(digest.hexdigest())
PY
}

file_size() {
    python3 - "$1" <<'PY'
from pathlib import Path
import sys

print(Path(sys.argv[1]).stat().st_size)
PY
}

mkdir -p "$OUT_DIR"
chmod 700 "$OUT_DIR"
if [[ -f "$APK_PATH" ]]; then
    ORIGINAL_APK_PRESENT=1
    candidate="$WORK_DIR/original-app-release.apk"
    cp -p "$APK_PATH" "$candidate"
    cmp -s "$APK_PATH" "$candidate"
    BACKUP_APK="$candidate"
fi
if [[ -f "$APK_SHA1_PATH" ]]; then
    ORIGINAL_APK_SHA1_PRESENT=1
    candidate="$WORK_DIR/original-app-release.apk.sha1"
    cp -p "$APK_SHA1_PATH" "$candidate"
    cmp -s "$APK_SHA1_PATH" "$candidate"
    BACKUP_APK_SHA1="$candidate"
fi
if [[ ! -s "$AAR_PATH" ]]; then
    echo "Android release contract requires the prebuilt $AAR_VARIANT $AAR_ABI AAR: $AAR_PATH" >&2
    echo "Run make $AAR_MAKE_TARGET first." >&2
    exit 1
fi
PYTHONDONTWRITEBYTECODE=1 python3 "$SCRIPT_DIR/assert_android_aar_contract.py" \
    --aar "$AAR_PATH" \
    --expected-abi "$AAR_ABI" \
    >"$OUT_DIR/aar-verification.txt"
export NETPILOT_ANDROID_AAR_ABI="$AAR_ABI"
export NETPILOT_ANDROID_AAR_VARIANT="$AAR_VARIANT"

KEY_PASSWORD="$(python3 -c 'import secrets; print(secrets.token_urlsafe(24))')"
RELEASE_KEYSTORE="$WORK_DIR/release.jks"
DEBUG_KEYSTORE="$WORK_DIR/debug.jks"
RELEASE_ALIAS="netpilot-release-contract"
DEBUG_ALIAS="netpilot-debug-contract"

keytool -genkeypair -noprompt \
    -keystore "$RELEASE_KEYSTORE" \
    -storetype JKS \
    -storepass "$KEY_PASSWORD" \
    -keypass "$KEY_PASSWORD" \
    -alias "$RELEASE_ALIAS" \
    -dname "CN=NetPilot Ephemeral Release,O=NetPilot" \
    -keyalg RSA \
    -keysize 3072 \
    -validity 30 \
    >"$OUT_DIR/release-keytool.log" 2>&1
keytool -genkeypair -noprompt \
    -keystore "$DEBUG_KEYSTORE" \
    -storetype JKS \
    -storepass "$KEY_PASSWORD" \
    -keypass "$KEY_PASSWORD" \
    -alias "$DEBUG_ALIAS" \
    -dname "CN=Android Debug,O=Android" \
    -keyalg RSA \
    -keysize 2048 \
    -validity 30 \
    >"$OUT_DIR/debug-keytool.log" 2>&1
chmod 600 "$RELEASE_KEYSTORE" "$DEBUG_KEYSTORE"

keytool -exportcert \
    -keystore "$RELEASE_KEYSTORE" \
    -storepass "$KEY_PASSWORD" \
    -alias "$RELEASE_ALIAS" \
    -file "$WORK_DIR/release.der" \
    >/dev/null 2>&1
keytool -exportcert \
    -keystore "$DEBUG_KEYSTORE" \
    -storepass "$KEY_PASSWORD" \
    -alias "$DEBUG_ALIAS" \
    -file "$WORK_DIR/debug.der" \
    >/dev/null 2>&1
RELEASE_CERT_SHA256="$(sha256_file "$WORK_DIR/release.der")"
DEBUG_CERT_SHA256="$(sha256_file "$WORK_DIR/debug.der")"

export NETPILOT_ANDROID_KEYSTORE="$RELEASE_KEYSTORE"
export NETPILOT_ANDROID_STORE_PASSWORD="$KEY_PASSWORD"
export NETPILOT_ANDROID_KEY_ALIAS="$RELEASE_ALIAS"
export NETPILOT_ANDROID_KEY_PASSWORD="$KEY_PASSWORD"
export NETPILOT_ANDROID_KEYSTORE_TYPE="JKS"
export NETPILOT_ANDROID_CERT_SHA256="$RELEASE_CERT_SHA256"

BUILD_STARTED=1
(
    cd "$REPO_ROOT/ui/flutter"
    flutter build apk --release \
        --target-platform "$TARGET_PLATFORM" \
        "${BUILD_EXTRA_ARGS[@]}" \
        --no-pub
)
python3 "$SCRIPT_DIR/assert_android_release.py" \
    --apk "$APK_PATH" \
    --expected-cert-sha256 "$RELEASE_CERT_SHA256" \
    --expected-abi "$AAR_ABI" \
    "${VERIFY_EXTRA_ARGS[@]}" \
    >"$OUT_DIR/release-verification.txt"
python3 "$SCRIPT_DIR/verify_apk_elf_alignment.py" "$APK_PATH" >"$OUT_DIR/elf-alignment.txt"
cp -p "$APK_PATH" "$WORK_DIR/verified.apk"
CONTRACT_APK_SHA256="$(sha256_file "$WORK_DIR/verified.apk")"
if ! grep -Fxq "android_release_apk_sha256=$CONTRACT_APK_SHA256" "$OUT_DIR/release-verification.txt"; then
    echo "Contract APK changed after release verification" >&2
    exit 1
fi
mv -f "$WORK_DIR/verified.apk" "$CONTRACT_APK_PATH"

if (
    cd "$REPO_ROOT/ui/flutter/android"
    NETPILOT_ANDROID_KEYSTORE="$DEBUG_KEYSTORE" \
    NETPILOT_ANDROID_STORE_PASSWORD="$KEY_PASSWORD" \
    NETPILOT_ANDROID_KEY_ALIAS="$DEBUG_ALIAS" \
    NETPILOT_ANDROID_KEY_PASSWORD="$KEY_PASSWORD" \
    NETPILOT_ANDROID_KEYSTORE_TYPE=JKS \
    NETPILOT_ANDROID_CERT_SHA256="$DEBUG_CERT_SHA256" \
        ./gradlew --no-daemon :app:validateReleaseSigning \
        >"$OUT_DIR/debug-certificate-rejection.txt" 2>&1
); then
    echo "Gradle accepted an Android Debug certificate for a release build" >&2
    exit 1
fi
grep -q "Android Debug certificates are forbidden" "$OUT_DIR/debug-certificate-rejection.txt"

{
    echo "android_release_contract=passed"
    echo "certificate_sha256=$RELEASE_CERT_SHA256"
    echo "apk_sha256=$CONTRACT_APK_SHA256"
    echo "apk_size_bytes=$(file_size "$CONTRACT_APK_PATH")"
    echo "debug_certificate_rejected=true"
    echo "abi=$AAR_ABI"
    echo "artifact=$CONTRACT_APK_PATH"
} >"$OUT_DIR/summary.txt"
cat "$OUT_DIR/summary.txt"
