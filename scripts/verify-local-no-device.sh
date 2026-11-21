#!/usr/bin/bash -p
set -euo pipefail

unset \
    BASH_ENV \
    ENV \
    PYTHONHOME \
    PYTHONINSPECT \
    PYTHONOPTIMIZE \
    PYTHONPATH \
    PYTHONSTARTUP \
    PYTHONUSERBASE \
    PYTHONWARNINGS
export PATH="/usr/bin:/bin"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

fail() {
    echo "verify-local no-device setup failed: $*" >&2
    exit 1
}

usage() {
    cat <<'EOF'
Usage: scripts/verify-local-no-device.sh [--probe-only]

Run the local verification gate in a Linux bubblewrap namespace that masks the
host USB bus and replaces every configured SDK adb/emulator entry with
/bin/false. --probe-only validates the isolation without running the gate.
EOF
}

source_tree_sha256() (
    cd "$REPO_ROOT"
    {
        printf '%s\0' \
            Makefile \
            go.mod \
            go.sum \
            ui/flutter/analysis_options.yaml \
            ui/flutter/.metadata \
            ui/flutter/pubspec.lock \
            ui/flutter/pubspec.yaml \
            ui/flutter/android/build.gradle.kts \
            ui/flutter/android/gradlew \
            ui/flutter/android/gradle/wrapper/gradle-wrapper.properties \
            ui/flutter/android/settings.gradle.kts
        find \
            cmd \
            contracts \
            fixtures \
            internal \
            mobile \
            scripts \
            third_party/mihomo \
            ui/flutter/assets \
            ui/flutter/lib \
            ui/flutter/test \
            ui/flutter/tool \
            -type f \
            ! -path '*/__pycache__/*' \
            ! -name '*.pyc' \
            ! -name '*.pyo' \
            -print0
        find ui/flutter/android \
            -type f \
            ! -path '*/.gradle/*' \
            ! -path '*/.kotlin/*' \
            ! -path '*/build/*' \
            ! -path '*/app/libs/*' \
            ! -name '*.hprof' \
            -print0
    } |
        LC_ALL=C sort -zu |
        xargs -0 sha256sum -- |
        sha256sum |
        awk '{print $1}'
)

mode="gate"
case "${1:-}" in
    "")
        ;;
    --probe-only)
        mode="probe"
        ;;
    -h|--help)
        usage
        exit 0
        ;;
    *)
        usage >&2
        exit 2
        ;;
esac
[[ "$#" -le 1 ]] || {
    usage >&2
    exit 2
}

[[ "$(uname -s)" == "Linux" ]] ||
    fail "bubblewrap isolation is supported only on Linux"
[[ "${NETPILOT_VERIFY_LOCAL_NO_DEVICE_SCRIPT_TEST_CHILD:-}" != "1" ]] ||
    fail "a fake-tool script-test child cannot re-enter the public gate"
[[ "${NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE:-}" != "1" ]] ||
    fail "recursive entry is forbidden; the no-device namespace is already active"

# Resolve the same toolchain defaults as scripts/env.sh without sourcing any
# repository code outside the namespace. The inner gate sources env.sh only
# after device, network, PID, and IPC isolation has been validated.
requested_android_home="${ANDROID_HOME:-}"
account_record="$(getent passwd "$(id -u)")" ||
    fail "the current user account cannot be resolved"
IFS=: read -r account_user _ account_uid _ _ account_home _ <<<"$account_record"
[[ "$account_uid" == "$(id -u)" &&
   "$account_home" == /* &&
   "$account_home" == "$(realpath -e -- "$account_home")" &&
   "$(stat -Lc '%u' "$account_home")" == "$account_uid" ]] ||
    fail "the current account has no canonical user-owned home directory"
export HOME="$account_home"
export NETPILOT_TOOLCHAINS="$HOME/.local/share/netpilot-toolchains"
if [[ "$mode" == "probe" && -n "$requested_android_home" ]]; then
    export ANDROID_HOME="$requested_android_home"
else
    export ANDROID_HOME="$NETPILOT_TOOLCHAINS/android-sdk"
fi
export ANDROID_SDK_ROOT="$ANDROID_HOME"
export ANDROID_NDK_HOME="$NETPILOT_TOOLCHAINS/android-sdk/ndk/29.0.14206865"
export FLUTTER_HOME="$NETPILOT_TOOLCHAINS/flutter"
flutter_storage_args=()
if [[ -n "${FLUTTER_STORAGE_BASE_URL:-}" ]]; then
    flutter_storage_args=(--setenv FLUTTER_STORAGE_BASE_URL "$FLUTTER_STORAGE_BASE_URL")
elif [[ "${NETPILOT_USE_CN_MIRROR:-}" == 1 ]]; then
    flutter_storage_args=(--setenv NETPILOT_USE_CN_MIRROR 1)
fi
export JAVA_HOME="$NETPILOT_TOOLCHAINS/jdk-17"
base_build_path="/usr/bin:/bin"

bwrap_override="${NETPILOT_VERIFY_LOCAL_BWRAP_BIN:-}"
if [[ -n "$bwrap_override" ]]; then
    [[ "$mode" == "probe" &&
       "${NETPILOT_VERIFY_LOCAL_TEST_HARNESS:-}" == "1" ]] ||
        fail "a bubblewrap override is allowed only by the probe test harness"
    bwrap_bin="$bwrap_override"
else
    bwrap_bin="$(command -v bwrap || true)"
fi
[[ "$bwrap_bin" == /* && -f "$bwrap_bin" && -x "$bwrap_bin" ]] ||
    fail "bubblewrap is unavailable; refusing to run the gate without isolation"
bwrap_bin="$(realpath -e -- "$bwrap_bin")"
if [[ -z "$bwrap_override" ]]; then
    [[ "$(stat -Lc '%u' "$bwrap_bin")" == "0" ]] ||
        fail "bubblewrap must be owned by root"
    bwrap_mode="$(stat -Lc '%a' "$bwrap_bin")"
    (( (8#$bwrap_mode & 0022) == 0 )) ||
        fail "bubblewrap must not be group- or world-writable"
fi

[[ "$REPO_ROOT" == "$(realpath -e -- "$REPO_ROOT")" ]] ||
    fail "repository root must be an existing canonical absolute path"
[[ "${ANDROID_HOME:-}" == /* &&
   "$ANDROID_HOME" == "$(realpath -e -- "$ANDROID_HOME")" ]] ||
    fail "ANDROID_HOME must be an existing canonical absolute SDK path"
[[ "${ANDROID_SDK_ROOT:-}" == "$ANDROID_HOME" ]] ||
    fail "ANDROID_SDK_ROOT must exactly match ANDROID_HOME"
[[ "${FLUTTER_HOME:-}" == /* &&
   "$FLUTTER_HOME" == "$(realpath -e -- "$FLUTTER_HOME")" ]] ||
    fail "FLUTTER_HOME must be an existing canonical absolute path"
[[ "$NETPILOT_TOOLCHAINS" == "$(realpath -e -- "$NETPILOT_TOOLCHAINS")" &&
   "$JAVA_HOME" == "$(realpath -e -- "$JAVA_HOME")" &&
   "$ANDROID_NDK_HOME" == "$(realpath -e -- "$ANDROID_NDK_HOME")" ]] ||
    fail "the fixed local JDK, Flutter, or Android NDK toolchain is unavailable"
if [[ "$mode" == "gate" ]]; then
    [[ "$ANDROID_HOME" == "$NETPILOT_TOOLCHAINS/android-sdk" ]] ||
        fail "the full gate requires the fixed local Android SDK"
fi

select_canonical_executable() {
    local candidate resolved
    for candidate in "$@"; do
        if [[ -f "$candidate" && -x "$candidate" ]]; then
            resolved="$(realpath -e -- "$candidate")"
            [[ -f "$resolved" && -x "$resolved" ]] ||
                continue
            printf '%s\n' "$resolved"
            return 0
        fi
    done
    return 1
}

go_bin=""
go_root=""
gofmt_bin=""
protoc_bin=""
gomobile_bin=""
gobind_bin=""
java_bin=""
javac_bin=""
flutter_bin=""
dart_bin=""
clang_bin=""
clangxx_bin=""
if [[ "$mode" == "gate" ]]; then
    go_bin="$(select_canonical_executable \
        /usr/local/go/bin/go \
        /usr/bin/go)" ||
        fail "the Go compiler is unavailable at a supported canonical path"
    go_root="$(dirname "$(dirname "$go_bin")")"
    [[ -d "$go_root/pkg/tool" ]] ||
        fail "the selected Go compiler has no matching GOROOT tool directory"
    gofmt_bin="$(select_canonical_executable \
        "$go_root/bin/gofmt")" ||
        fail "gofmt is unavailable beside the selected Go compiler"
    protoc_bin="$(select_canonical_executable \
        /usr/local/bin/protoc \
        /usr/bin/protoc)" ||
        fail "protoc is unavailable at a supported canonical path"
    gomobile_bin="$(select_canonical_executable \
        "$HOME/go/bin/gomobile" \
        /usr/local/bin/gomobile \
        /usr/bin/gomobile)" ||
        fail "gomobile is unavailable at a supported canonical path"
    gobind_bin="$(select_canonical_executable \
        "$HOME/go/bin/gobind" \
        /usr/local/bin/gobind \
        /usr/bin/gobind)" ||
        fail "gobind is unavailable at a supported canonical path"
    java_bin="$(select_canonical_executable "$JAVA_HOME/bin/java")" ||
        fail "java is unavailable in the fixed local JDK"
    javac_bin="$(select_canonical_executable "$JAVA_HOME/bin/javac")" ||
        fail "javac is unavailable in the fixed local JDK"
    flutter_bin="$(select_canonical_executable "$FLUTTER_HOME/bin/flutter")" ||
        fail "flutter is unavailable in the fixed local Flutter SDK"
    dart_bin="$(select_canonical_executable "$FLUTTER_HOME/bin/dart")" ||
        fail "dart is unavailable in the fixed local Flutter SDK"
    ndk_llvm_bin="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin"
    clang_bin="$(select_canonical_executable "$ndk_llvm_bin/clang")" ||
        fail "clang is unavailable in the fixed local Android NDK"
    clangxx_bin="$(select_canonical_executable "$ndk_llvm_bin/clang++")" ||
        fail "clang++ is unavailable in the fixed local Android NDK"
fi

sdk_adb="$ANDROID_HOME/platform-tools/adb"
sdk_emulator="$ANDROID_HOME/emulator/emulator"
for sdk_binary in "$sdk_adb" "$sdk_emulator"; do
    [[ -f "$sdk_binary" && -x "$sdk_binary" && ! -L "$sdk_binary" ]] ||
        fail "required SDK binary is missing, non-executable, or a symlink: $sdk_binary"
done

local_properties=""
local_properties_sha256=""
if [[ "$mode" == "gate" ]]; then
    local_properties="$REPO_ROOT/ui/flutter/android/local.properties"
    [[ -f "$local_properties" && ! -L "$local_properties" ]] ||
        fail "local.properties must be one regular non-symlink file"
    declare -A local_property_values=()
    while IFS= read -r property_line || [[ -n "$property_line" ]]; do
        if [[ -z "$property_line" || "$property_line" == \#* || "$property_line" == \!* ]]; then
            continue
        fi
        [[ "$property_line" =~ ^([A-Za-z][A-Za-z0-9_.-]*)=([^[:cntrl:]\\]*)$ ]] ||
            fail "local.properties must use canonical unescaped key=value lines"
        property_key="${BASH_REMATCH[1]}"
        property_value="${BASH_REMATCH[2]}"
        [[ ! -v "local_property_values[$property_key]" ]] ||
            fail "local.properties contains duplicate key $property_key"
        case "$property_key" in
            sdk.dir|flutter.sdk|flutter.buildMode|flutter.versionName|flutter.versionCode)
                local_property_values["$property_key"]="$property_value"
                ;;
            *)
                fail "local.properties contains unsupported key $property_key"
                ;;
        esac
    done <"$local_properties"
    [[ "${local_property_values[sdk.dir]:-}" == "$ANDROID_HOME" ]] ||
        fail "local.properties sdk.dir does not exactly match ANDROID_HOME"
    [[ "${local_property_values[flutter.sdk]:-}" == "$FLUTTER_HOME" ]] ||
        fail "local.properties flutter.sdk does not exactly match FLUTTER_HOME"
    [[ "${local_property_values[sdk.dir]}" == \
       "$(realpath -e -- "${local_property_values[sdk.dir]}")" ]] ||
        fail "local.properties sdk.dir is not canonical"
    [[ "${local_property_values[flutter.sdk]}" == \
       "$(realpath -e -- "${local_property_values[flutter.sdk]}")" ]] ||
        fail "local.properties flutter.sdk is not canonical"
    local_properties_sha256="$(sha256sum -- "$local_properties" | awk '{print $1}')"
fi

mkdir -p "$REPO_ROOT/tmp"
# Go ignores dot-prefixed directories during ./... discovery. An interrupted
# run may retain generated cgo files here; they must never become test packages.
work_dir="$(mktemp -d "$REPO_ROOT/tmp/.verify-local-no-device.XXXXXX")"
cleanup() {
    rm -rf -- "$work_dir"
}
trap cleanup EXIT

case "$work_dir" in
    *[[:space:]\\]*)
        fail "temporary isolation path contains unsupported whitespace or backslash"
        ;;
esac

blocked_bin="$work_dir/blocked-bin"
tool_bin="$work_dir/tool-bin"
gradle_home="$work_dir/gradle-user-home"
gradle_ro_dep_cache="$work_dir/gradle-ro-dep-cache"
gradle_project_cache="$gradle_home/project-cache"
marker_source="$work_dir/marker-source"
marker_target="$work_dir/marker-target"
run_id="$(basename "$work_dir")"
run_id="${run_id#.}"
marker_token="netpilot-no-device-v1:$run_id"
completion_token="netpilot-no-device-complete-v1:$run_id"
# The namespace has no host network, but pin the conventional ADB client socket
# as a second fail-closed layer. /dev/null cannot be a parent directory.
blocked_adb_server_socket="localfilesystem:/dev/null/netpilot-verify-local-adb-server"
mkdir "$blocked_bin" "$tool_bin" "$gradle_home" "$gradle_ro_dep_cache"
mkdir \
    "$gradle_home/caches" \
    "$gradle_home/daemon" \
    "$gradle_home/kotlin-daemon" \
    "$gradle_project_cache" \
    "$gradle_home/tmp" \
    "$gradle_home/tmp/go" \
    "$gradle_home/workers" \
    "$gradle_home/wrapper" \
    "$gradle_ro_dep_cache/modules-2" \
    "$gradle_ro_dep_cache/modules-2/files-2.1"

# Gradle's general and project-specific caches are mutable even for
# --offline --no-daemon builds: journal-1, fileHashes, executionHistory,
# transforms, workerMain, and the single-use daemon all take locks or write
# process-local state. Keep every one of those paths under this invocation's
# private Gradle home. Only dependency artifacts are shared, through Gradle's
# lock-free read-only dependency-cache contract.
shared_gradle_home="$HOME/.gradle"
# Probe tests that replace bubblewrap never execute Gradle. Give that explicit
# test harness an empty source home so hundreds of script tests do not create
# redundant hard-link snapshots of the developer's real dependency cache.
if [[ "$mode" == "probe" &&
      "${NETPILOT_VERIFY_LOCAL_TEST_HARNESS:-}" == "1" ]]; then
    shared_gradle_home="$work_dir/test-empty-gradle-home"
    mkdir -p "$shared_gradle_home"
fi
shared_modules_cache="$shared_gradle_home/caches/modules-2"
shared_dependency_files="$shared_modules_cache/files-2.1"
gradle_dependency_cache_ready="false"

gradle_dependency_metadata_sha256() (
    local cache_root="$1"
    cd "$cache_root"
    find . \
        -path './files-2.1' -prune -o \
        -type f \
        ! -name '*.lock' \
        ! -name '*.lck' \
        -print0 |
        LC_ALL=C sort -z |
        xargs -0 -r sha256sum -- |
        sha256sum |
        awk '{print $1}'
)

if [[ -d "$shared_modules_cache" &&
      ! -L "$shared_modules_cache" &&
      -d "$shared_dependency_files" &&
      ! -L "$shared_dependency_files" ]]; then
    shared_modules_cache="$(realpath -e -- "$shared_modules_cache")"
    shared_dependency_files="$(realpath -e -- "$shared_dependency_files")"
    [[ "$shared_modules_cache" == "$shared_gradle_home"/caches/modules-2 &&
       "$shared_dependency_files" == "$shared_modules_cache/files-2.1" ]] ||
        fail "the shared Gradle dependency cache escaped the user home"
    [[ -z "$(find "$shared_modules_cache" -type l -print -quit)" ]] ||
        fail "the shared Gradle dependency cache contains a symbolic link"
    [[ "$(stat -Lc '%d' "$shared_dependency_files")" == \
       "$(stat -Lc '%d' "$gradle_ro_dep_cache")" ]] ||
        fail "the shared Gradle dependency cache is on a different filesystem"

    dependency_snapshot_ready="false"
    for _ in 1 2 3; do
        metadata_sha256_before="$(
            gradle_dependency_metadata_sha256 "$shared_modules_cache"
        )"
        find "$gradle_ro_dep_cache/modules-2" -mindepth 1 -maxdepth 1 \
            ! -name 'files-2.1' -exec rm -rf -- {} +
        while IFS= read -r -d '' shared_entry; do
            entry_name="$(basename "$shared_entry")"
            case "$entry_name" in
                files-2.1|*.lock|*.lck)
                    continue
                    ;;
            esac
            [[ ! -L "$shared_entry" ]] ||
                fail "the shared Gradle dependency metadata contains a symbolic link"
            cp -a --reflink=auto -- \
                "$shared_entry" \
                "$gradle_ro_dep_cache/modules-2/"
        done < <(
            find "$shared_modules_cache" -mindepth 1 -maxdepth 1 -print0
        )
        metadata_sha256_after="$(
            gradle_dependency_metadata_sha256 "$shared_modules_cache"
        )"
        metadata_sha256_snapshot="$(
            gradle_dependency_metadata_sha256 \
                "$gradle_ro_dep_cache/modules-2"
        )"
        if [[ "$metadata_sha256_before" == "$metadata_sha256_after" &&
              "$metadata_sha256_after" == "$metadata_sha256_snapshot" ]]; then
            dependency_snapshot_ready="true"
            break
        fi
    done
    [[ "$dependency_snapshot_ready" == "true" ]] ||
        fail "the shared Gradle dependency metadata changed during snapshot"

    # The artifact store is content-addressed and immutable. A hard-link farm
    # snapshots its directory entries without duplicating gigabytes of bytes;
    # the whole read-only cache is mounted read-only inside bubblewrap below.
    cp -al -- \
        "$shared_dependency_files/." \
        "$gradle_ro_dep_cache/modules-2/files-2.1/"
    gradle_dependency_cache_ready="true"
fi

# NetPilot's checksum-pinned Mihomo geodata is outside modules-2. Seed a
# private writable copy (about 30 MiB) so the offline build can validate/use
# it without sharing mutable custom-cache state with another Gradle process.
shared_netpilot_cache="$shared_gradle_home/caches/netpilot"
if [[ -d "$shared_netpilot_cache" && ! -L "$shared_netpilot_cache" ]]; then
    [[ -z "$(find "$shared_netpilot_cache" -type l -print -quit)" ]] ||
        fail "the shared NetPilot Gradle cache contains a symbolic link"
    cp -a --reflink=auto -- \
        "$shared_netpilot_cache" \
        "$gradle_home/caches/"
    find "$gradle_home/caches/netpilot" -type f \
        \( -name '*.lock' -o -name '*.lck' -o -name '*.tmp' \) \
        -delete
fi

# Reuse a checksum-verified Wrapper archive, but never its shared .lck/.ok
# files or extracted directory. The local Wrapper acquires only a local lock
# and extracts into the invocation-local home. The source archive is mounted
# read-only inside the namespace.
/usr/bin/python3 -I -B \
    "$SCRIPT_DIR/assert_gradle_wrapper.py" \
    --android-root "$REPO_ROOT/ui/flutter/android" \
    >/dev/null ||
    fail "the Gradle Wrapper does not match the trusted exact contract"
mapfile -t gradle_wrapper_config < <(
    /usr/bin/python3 -I -B - \
        "$REPO_ROOT/ui/flutter/android/gradle/wrapper/gradle-wrapper.properties" <<'PY'
import hashlib
from pathlib import Path
import re
import sys
from urllib.parse import urlparse

properties = {}
for raw_line in Path(sys.argv[1]).read_text(encoding="utf-8").splitlines():
    line = raw_line.strip()
    if not line or line.startswith(("#", "!")):
        continue
    key, separator, value = line.partition("=")
    if not separator or key in properties:
        raise SystemExit(1)
    properties[key] = value.replace(r"\:", ":")

expected_keys = {
    "distributionBase",
    "distributionPath",
    "distributionSha256Sum",
    "distributionUrl",
    "networkTimeout",
    "validateDistributionUrl",
    "zipStoreBase",
    "zipStorePath",
}
if set(properties) != expected_keys:
    raise SystemExit(1)
if (
    properties["distributionBase"] != "GRADLE_USER_HOME"
    or properties["distributionPath"] != "wrapper/dists"
    or properties["zipStoreBase"] != "GRADLE_USER_HOME"
    or properties["zipStorePath"] != "wrapper/dists"
    or properties["validateDistributionUrl"] != "true"
):
    raise SystemExit(1)

url = properties.get("distributionUrl", "")
archive = Path(urlparse(url).path).name
expected_sha256 = properties.get("distributionSha256Sum", "").lower()
if (
    not re.fullmatch(
        r"https://services\.gradle\.org/distributions/gradle-[0-9]+(?:\.[0-9]+)+-all\.zip",
        url,
    )
    or not re.fullmatch(r"[0-9a-f]{64}", expected_sha256)
):
    raise SystemExit(1)

value = int.from_bytes(hashlib.md5(url.encode("utf-8")).digest(), "big")
alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
parts = []
while value:
    value, remainder = divmod(value, 36)
    parts.append(alphabet[remainder])
url_hash = "".join(reversed(parts)) or "0"

print(archive)
print(archive.removesuffix(".zip"))
print(url_hash)
print(expected_sha256)
PY
) || fail "the Gradle Wrapper distribution contract cannot be parsed"
[[ "${#gradle_wrapper_config[@]}" -eq 4 ]] ||
    fail "the Gradle Wrapper distribution contract is incomplete"
gradle_wrapper_archive="${gradle_wrapper_config[0]}"
gradle_wrapper_distribution="${gradle_wrapper_config[1]}"
gradle_wrapper_url_hash="${gradle_wrapper_config[2]}"
gradle_wrapper_sha256="${gradle_wrapper_config[3]}"
gradle_wrapper_zip_source=""
if [[ -d "$shared_gradle_home/wrapper/dists" ]]; then
    while IFS= read -r -d '' wrapper_candidate; do
        [[ -f "$wrapper_candidate" && ! -L "$wrapper_candidate" ]] ||
            continue
        wrapper_candidate="$(realpath -e -- "$wrapper_candidate")"
        [[ "$(sha256sum -- "$wrapper_candidate" | awk '{print $1}')" == \
           "$gradle_wrapper_sha256" ]] ||
            continue
        gradle_wrapper_zip_source="$wrapper_candidate"
        break
    done < <(
        find "$shared_gradle_home/wrapper/dists" \
            -type f \
            -name "$gradle_wrapper_archive" \
            -print0
    )
fi
if [[ -n "$gradle_wrapper_zip_source" ]]; then
    gradle_wrapper_local_dir="$gradle_home/wrapper/dists/$gradle_wrapper_distribution/$gradle_wrapper_url_hash"
    mkdir -p "$gradle_wrapper_local_dir"
    ln -s \
        "$gradle_wrapper_zip_source" \
        "$gradle_wrapper_local_dir/$gradle_wrapper_archive"
fi
if [[ "$mode" == "gate" ]]; then
    [[ "$gradle_dependency_cache_ready" == "true" ]] ||
        fail "the full gate requires a prepared Gradle read-only dependency cache"
    [[ -d "$gradle_home/caches/netpilot/mihomo-geodata" ]] ||
        fail "the full gate requires the checksum-pinned Mihomo geodata cache"
    [[ -n "$gradle_wrapper_zip_source" ]] ||
        fail "the full gate requires the checksum-verified Gradle Wrapper archive"
fi
ln -s /bin/false "$blocked_bin/adb"
ln -s /bin/false "$blocked_bin/emulator"
if [[ "$mode" == "gate" ]]; then
    ln -s "$go_bin" "$tool_bin/go"
    ln -s "$gofmt_bin" "$tool_bin/gofmt"
    ln -s "$protoc_bin" "$tool_bin/protoc"
    ln -s "$gomobile_bin" "$tool_bin/gomobile"
    ln -s "$gobind_bin" "$tool_bin/gobind"
    ln -s "$java_bin" "$tool_bin/java"
    ln -s "$javac_bin" "$tool_bin/javac"
    ln -s "$flutter_bin" "$tool_bin/flutter"
    ln -s "$dart_bin" "$tool_bin/dart"
    ln -s "$clang_bin" "$tool_bin/clang"
    ln -s "$clangxx_bin" "$tool_bin/clang++"
fi
build_path="$tool_bin:$base_build_path"
printf '%s\n' "$marker_token" >"$marker_source"
printf '%s\n' "outside-the-namespace" >"$marker_target"
chmod 0600 "$marker_source" "$marker_target"

local_properties_mount_args=()
if [[ "$mode" == "gate" ]]; then
    local_properties_copy="$work_dir/local.properties"
    cp -- "$local_properties" "$local_properties_copy"
    chmod 0400 "$local_properties_copy"
    local_properties_mount_args=(
        --ro-bind
        "$local_properties_copy"
        "$local_properties"
    )
fi

gradle_shared_mount_args=(
    --ro-bind
    "$gradle_ro_dep_cache"
    "$gradle_ro_dep_cache"
)
if [[ -n "$gradle_wrapper_zip_source" ]]; then
    gradle_shared_mount_args+=(
        --ro-bind
        "$gradle_wrapper_zip_source"
        "$gradle_wrapper_zip_source"
    )
fi

if [[ "$mode" == "probe" ]]; then
    inner_command=(
        "$SCRIPT_DIR/assert-verify-local-no-device-isolation.sh"
        --complete
        probe
    )
else
    inner_command=("$SCRIPT_DIR/run-verify-local-no-device-inner.sh")
fi

parent_net_namespace="$(stat -Lc '%d:%i' /proc/self/ns/net)"
parent_pid_namespace="$(stat -Lc '%d:%i' /proc/self/ns/pid)"
parent_ipc_namespace="$(stat -Lc '%d:%i' /proc/self/ns/ipc)"
source_sha256_start=""
if [[ "$mode" == "gate" ]]; then
    source_sha256_start="$(source_tree_sha256)"
fi

echo "verify_local_no_device_gate_start=1"
echo "verify_local_no_device_isolation=linux_bubblewrap_v1"
echo "verify_local_no_device_run_id=$run_id"
if [[ "$mode" == "gate" ]]; then
    echo "verify_local_source_sha256_start=$source_sha256_start"
fi

namespace_log="$work_dir/namespace.log"
touch "$namespace_log"
# --clearenv also discards the caller's Go resource limits. Pin the child to
# the host gate's two CPU / 6 GiB envelope, and run one package job at a time
# rather than multiplying runtime workers across simultaneous test binaries.
set +e
"$bwrap_bin" \
    --die-with-parent \
    --new-session \
    --unshare-pid \
    --unshare-ipc \
    --unshare-net \
    --unshare-uts \
    --bind / / \
    --proc /proc \
    --dev /dev \
    --dir /dev/bus \
    --tmpfs /dev/bus/usb \
    --tmpfs /dev/shm \
    --ro-bind /sys /sys \
    --tmpfs /sys/bus/usb \
    --ro-bind "$work_dir" "$work_dir" \
    --bind "$gradle_home" "$gradle_home" \
    "${gradle_shared_mount_args[@]}" \
    --ro-bind /bin/false "$sdk_adb" \
    --ro-bind /bin/false "$sdk_emulator" \
    --ro-bind "$marker_source" "$marker_target" \
    "${local_properties_mount_args[@]}" \
    --chdir "$REPO_ROOT" \
    --clearenv \
    --setenv HOME "$HOME" \
    --setenv USER "$(id -un)" \
    --setenv LOGNAME "$(id -un)" \
    --setenv LANG C.UTF-8 \
    --setenv LC_ALL C.UTF-8 \
    --setenv TERM dumb \
    --setenv NETPILOT_TOOLCHAINS "$NETPILOT_TOOLCHAINS" \
    --setenv ANDROID_HOME "$ANDROID_HOME" \
    --setenv ANDROID_SDK_ROOT "$ANDROID_SDK_ROOT" \
    --setenv ANDROID_NDK_HOME "$ANDROID_NDK_HOME" \
    --setenv FLUTTER_HOME "$FLUTTER_HOME" \
    "${flutter_storage_args[@]}" \
    --setenv JAVA_HOME "${JAVA_HOME:-}" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE 1 \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_DEPTH 1 \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_MARKER_PATH "$marker_target" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_MARKER_TOKEN "$marker_token" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_COMPLETION_TOKEN "$completion_token" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_BLOCKED_BIN "$blocked_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_TOOL_BIN "$tool_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_GO_BIN "$go_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_PROTOC_BIN "$protoc_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_GOMOBILE_BIN "$gomobile_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_GOBIND_BIN "$gobind_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_JAVA_BIN "$java_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_FLUTTER_BIN "$flutter_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_DART_BIN "$dart_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_CLANG_BIN "$clang_bin" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_BUILD_PATH "$build_path" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_HOME "$gradle_home" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_RO_DEP_CACHE "$gradle_ro_dep_cache" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_PROJECT_CACHE "$gradle_project_cache" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_WRAPPER_ZIP "$gradle_wrapper_zip_source" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_NET_NS "$parent_net_namespace" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_PID_NS "$parent_pid_namespace" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_IPC_NS "$parent_ipc_namespace" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_LOCAL_PROPERTIES "$local_properties" \
    --setenv NETPILOT_VERIFY_LOCAL_NO_DEVICE_LOCAL_PROPERTIES_SHA256 "$local_properties_sha256" \
    --setenv ADB_BIN "$blocked_bin/adb" \
    --setenv ADB "$blocked_bin/adb" \
    --setenv ADB_SERVER_SOCKET "$blocked_adb_server_socket" \
    --setenv ANDROID_ADB_SERVER_PORT 0 \
    --setenv GRADLE_USER_HOME "$gradle_home" \
    --setenv GRADLE_RO_DEP_CACHE "$gradle_ro_dep_cache" \
    --setenv GRADLE_OPTS "-XX:ActiveProcessorCount=2 -Dorg.gradle.jvmargs=\"-Xmx1536m -XX:MaxMetaspaceSize=512m -XX:ReservedCodeCacheSize=256m -XX:ActiveProcessorCount=2\" -Dorg.gradle.workers.max=1 -Dorg.gradle.daemon=false -Dorg.gradle.project.kotlin.compiler.execution.strategy=in-process -Dorg.gradle.projectcachedir=$gradle_project_cache" \
    --setenv KOTLIN_DAEMON_RUN_FILES_PATH "$gradle_home/kotlin-daemon" \
    --setenv TMPDIR "$gradle_home/tmp" \
    --setenv GOPROXY off \
    --setenv GOSUMDB off \
    --setenv GOENV off \
    --setenv GOFLAGS -p=1 \
    --setenv GOMAXPROCS 2 \
    --setenv GOMEMLIMIT 4GiB \
    --setenv GOTOOLCHAIN local \
    --setenv GOWORK off \
    --setenv GO111MODULE on \
    --setenv GOPATH "$HOME/go" \
    --setenv GOMODCACHE "$HOME/go/pkg/mod" \
    --setenv GOCACHE "$HOME/.cache/go-build" \
    --setenv GOTMPDIR "$gradle_home/tmp/go" \
    --setenv GOROOT "$go_root" \
    --setenv FLUTTER_SUPPRESS_ANALYTICS true \
    --setenv DART_SUPPRESS_ANALYTICS true \
    --setenv PATH "$blocked_bin:$build_path" \
    --unsetenv ANDROID_SERIAL \
    --unsetenv ADB_VENDOR_KEYS \
    --unsetenv MAKEFLAGS \
    --unsetenv MFLAGS \
    --unsetenv GNUMAKEFLAGS \
    --unsetenv MAKELEVEL \
    --unsetenv MAKE_RESTARTS \
    --unsetenv MAKEOVERRIDES \
    --unsetenv MAKEFILES \
    --unsetenv MAKE \
    --unsetenv BASH_ENV \
    --unsetenv ENV \
    -- \
    "${inner_command[@]}" 2>&1 | tee "$namespace_log"
pipeline_status=("${PIPESTATUS[@]}")
set -e
status="${pipeline_status[0]}"
if [[ "${pipeline_status[1]}" -ne 0 ]]; then
    status="${pipeline_status[1]}"
    echo "verify-local no-device setup failed: namespace log capture failed" >&2
fi

completion_line="verify_local_no_device_completion_${mode}=$completion_token"
if [[ "$status" -eq 0 ]] &&
   ! grep -Fxq "verify_local_no_device_isolation=validated" "$namespace_log"; then
    status=70
    echo "verify-local no-device setup failed: isolation validation handshake is missing" >&2
fi
if [[ "$status" -eq 0 ]] &&
   ! grep -Fxq "$completion_line" "$namespace_log"; then
    status=71
    echo "verify-local no-device setup failed: inner completion handshake is missing" >&2
fi

if [[ "$mode" == "gate" ]]; then
    source_sha256_end="$(source_tree_sha256)"
    echo "verify_local_source_sha256_end=$source_sha256_end"
    if [[ "$status" -eq 0 && "$source_sha256_end" != "$source_sha256_start" ]]; then
        status=72
        echo "verify-local no-device setup failed: verified source changed during the gate" >&2
    fi
fi

echo "verify_local_no_device_gate_end=1"
echo "verify_local_no_device_gate_exit=$status"
exit "$status"
