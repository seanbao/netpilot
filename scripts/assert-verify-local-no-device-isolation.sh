#!/usr/bin/bash -p
set -euo pipefail

inherited_path="${PATH:-}"
unset BASH_ENV ENV
export PATH="/usr/bin:/bin"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

completion_mode=""
case "${1:-}" in
    "")
        ;;
    --complete)
        case "${2:-}" in
            gate|probe)
                completion_mode="$2"
                ;;
            *)
                echo "verify-local no-device isolation check failed: completion mode must be gate or probe" >&2
                exit 2
                ;;
        esac
        [[ "$#" -eq 2 ]] || {
            echo "verify-local no-device isolation check failed: unexpected completion arguments" >&2
            exit 2
        }
        ;;
    *)
        echo "verify-local no-device isolation check failed: unexpected argument" >&2
        exit 2
        ;;
esac

fail() {
    echo "verify-local no-device isolation check failed: $*" >&2
    exit 1
}

same_file_as_false() {
    local candidate="$1"
    local false_identity candidate_identity

    false_identity="$(stat -Lc '%d:%i' /bin/false)" ||
        fail "cannot identify /bin/false"
    candidate_identity="$(stat -Lc '%d:%i' "$candidate")" ||
        fail "cannot identify blocker at $candidate"
    [[ "$candidate_identity" == "$false_identity" ]]
}

require_false_exit() {
    local candidate="$1"
    local status

    set +e
    "$candidate" --netpilot-no-device-probe >/dev/null 2>&1
    status=$?
    set -e
    [[ "$status" -eq 1 ]] ||
        fail "blocker at $candidate returned $status instead of /bin/false status 1"
}

[[ "$(uname -s)" == "Linux" ]] ||
    fail "the isolated inner gate is supported only on Linux"
[[ "${NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE:-}" == "1" ]] ||
    fail "missing active marker; invoke 'make verify-local', not verify-local-inner"
[[ "${NETPILOT_VERIFY_LOCAL_NO_DEVICE_DEPTH:-}" == "1" ]] ||
    fail "invalid isolation depth"

marker_path="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_MARKER_PATH:-}"
marker_token="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_MARKER_TOKEN:-}"
blocked_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_BLOCKED_BIN:-}"
tool_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_TOOL_BIN:-}"
go_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_GO_BIN:-}"
protoc_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_PROTOC_BIN:-}"
gomobile_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_GOMOBILE_BIN:-}"
gobind_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_GOBIND_BIN:-}"
java_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_JAVA_BIN:-}"
flutter_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_FLUTTER_BIN:-}"
dart_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_DART_BIN:-}"
clang_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_CLANG_BIN:-}"
build_path="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_BUILD_PATH:-}"
gradle_home="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_HOME:-}"
gradle_ro_dep_cache="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_RO_DEP_CACHE:-}"
gradle_project_cache="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_PROJECT_CACHE:-}"
gradle_wrapper_zip="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_GRADLE_WRAPPER_ZIP:-}"
android_home="${ANDROID_HOME:-}"
android_sdk_root="${ANDROID_SDK_ROOT:-}"
blocked_adb_server_socket="localfilesystem:/dev/null/netpilot-verify-local-adb-server"
parent_net_namespace="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_NET_NS:-}"
parent_pid_namespace="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_PID_NS:-}"
parent_ipc_namespace="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_PARENT_IPC_NS:-}"
local_properties="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_LOCAL_PROPERTIES:-}"
local_properties_sha256="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_LOCAL_PROPERTIES_SHA256:-}"

[[ "$marker_path" == /* && -f "$marker_path" && ! -L "$marker_path" ]] ||
    fail "the read-only namespace marker is unavailable"
[[ -n "$marker_token" && "$(<"$marker_path")" == "$marker_token" ]] ||
    fail "the namespace marker content does not match"
awk -v target="$marker_path" \
    '$5 == target && $6 ~ /(^|,)ro(,|$)/ { found = 1 } END { exit !found }' \
    /proc/self/mountinfo ||
    fail "the namespace marker is not a read-only bind mount"

[[ -c /dev/null && -r /dev/null && -w /dev/null ]] ||
    fail "/dev/null is not a usable character device"
printf '' >/dev/null ||
    fail "/dev/null rejected a write"
awk '$5 == "/dev" && $0 ~ / - tmpfs / { found = 1 } END { exit !found }' \
    /proc/self/mountinfo ||
    fail "/dev is not a namespace-local minimal tmpfs"
[[ -d /dev/bus/usb ]] ||
    fail "/dev/bus/usb is not present as an isolated mount point"
awk '$5 == "/dev/bus/usb" && $0 ~ / - tmpfs / { found = 1 } END { exit !found }' \
    /proc/self/mountinfo ||
    fail "/dev/bus/usb is not backed by an isolated tmpfs"
[[ -z "$(find /dev/bus/usb -mindepth 1 -print -quit)" ]] ||
    fail "/dev/bus/usb exposes entries inside the no-device namespace"
[[ -d /sys/bus/usb ]] ||
    fail "/sys/bus/usb is not present as an isolated mount point"
awk '$5 == "/sys/bus/usb" && $0 ~ / - tmpfs / { found = 1 } END { exit !found }' \
    /proc/self/mountinfo ||
    fail "/sys/bus/usb is not backed by an isolated tmpfs"
[[ -z "$(find /sys/bus/usb -mindepth 1 -print -quit)" ]] ||
    fail "/sys/bus/usb exposes host USB metadata"
for forbidden_device in \
    /dev/kvm \
    /dev/dri \
    /dev/video0 \
    /dev/ttyUSB0 \
    /dev/ttyACM0 \
    /dev/hidraw0; do
    [[ ! -e "$forbidden_device" ]] ||
        fail "host device node is visible at $forbidden_device"
done

[[ -n "$parent_net_namespace" &&
   "$(stat -Lc '%d:%i' /proc/self/ns/net)" != "$parent_net_namespace" ]] ||
    fail "network namespace was not isolated from the host"
[[ -n "$parent_pid_namespace" &&
   "$(stat -Lc '%d:%i' /proc/self/ns/pid)" != "$parent_pid_namespace" ]] ||
    fail "PID namespace was not isolated from the host"
[[ -n "$parent_ipc_namespace" &&
   "$(stat -Lc '%d:%i' /proc/self/ns/ipc)" != "$parent_ipc_namespace" ]] ||
    fail "IPC namespace was not isolated from the host"
awk 'NR > 2 { interface = $1; sub(/:$/, "", interface); if (interface != "lo") found = 1 } END { exit found }' \
    /proc/net/dev ||
    fail "the isolated network namespace exposes a non-loopback interface"
python3 - <<'PY' ||
import socket

server = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
server.bind(("127.0.0.1", 0))
server.listen(1)
client = socket.create_connection(server.getsockname(), timeout=1)
accepted, _ = server.accept()
client.close()
accepted.close()
server.close()
PY
    fail "isolated loopback is unavailable to local test servers"

[[ "$blocked_bin" == /* && -d "$blocked_bin" ]] ||
    fail "the PATH blocker directory is unavailable"
blocked_parent="${blocked_bin%/blocked-bin}"
[[ "$blocked_parent" != "$blocked_bin" ]] ||
    fail "the PATH blocker directory has an invalid layout"
awk -v target="$blocked_parent" \
    '$5 == target && $6 ~ /(^|,)ro(,|$)/ { found = 1 } END { exit !found }' \
    /proc/self/mountinfo ||
    fail "the no-device marker and blocker directory is not read-only"
[[ "$gradle_home" == "$blocked_parent/gradle-user-home" &&
   "${GRADLE_USER_HOME:-}" == "$gradle_home" &&
   -d "$gradle_home" ]] ||
    fail "Gradle does not use the invocation-local user home"
awk -v target="$gradle_home" \
    '$5 == target && $6 ~ /(^|,)rw(,|$)/ { found = 1 } END { exit !found }' \
    /proc/self/mountinfo ||
    fail "the invocation-local Gradle home is not a writable nested mount"
for local_gradle_state in \
    caches \
    daemon \
    kotlin-daemon \
    project-cache \
    tmp \
    workers \
    wrapper; do
    [[ -d "$gradle_home/$local_gradle_state" &&
       ! -L "$gradle_home/$local_gradle_state" ]] ||
        fail "Gradle state $local_gradle_state is not invocation-local"
done
[[ "$gradle_project_cache" == "$gradle_home/project-cache" &&
   -d "$gradle_project_cache" &&
   ! -L "$gradle_project_cache" &&
   "$gradle_project_cache" != "$REPO_ROOT/ui/flutter/android/.gradle" ]] ||
    fail "Gradle does not use an invocation-local project cache"
for mutable_gradle_cache in \
    "$gradle_home/caches/journal-1" \
    "$gradle_home/caches/modules-2" \
    "$gradle_home/caches/9.1.0/workerMain"; do
    [[ ! -e "$mutable_gradle_cache" || ! -L "$mutable_gradle_cache" ]] ||
        fail "mutable Gradle cache $mutable_gradle_cache is shared by symbolic link"
done
[[ "$gradle_ro_dep_cache" == "$blocked_parent/gradle-ro-dep-cache" &&
   "${GRADLE_RO_DEP_CACHE:-}" == "$gradle_ro_dep_cache" &&
   -d "$gradle_ro_dep_cache/modules-2/files-2.1" &&
   ! -e "$gradle_ro_dep_cache/modules-2/modules-2.lock" &&
   -z "$(find "$gradle_ro_dep_cache" -type l -print -quit)" ]] ||
    fail "Gradle's read-only dependency cache is not an isolated lock-free snapshot"
awk -v target="$gradle_ro_dep_cache" \
    '$5 == target && $6 ~ /(^|,)ro(,|$)/ { found = 1 } END { exit !found }' \
    /proc/self/mountinfo ||
    fail "Gradle's dependency snapshot is not a read-only bind mount"
[[ "${GRADLE_OPTS:-}" == \
   "-XX:ActiveProcessorCount=2 -Dorg.gradle.jvmargs=\"-Xmx1536m -XX:MaxMetaspaceSize=512m -XX:ReservedCodeCacheSize=256m -XX:ActiveProcessorCount=2\" -Dorg.gradle.workers.max=1 -Dorg.gradle.daemon=false -Dorg.gradle.project.kotlin.compiler.execution.strategy=in-process -Dorg.gradle.projectcachedir=$gradle_project_cache" ]] ||
    fail "Gradle resource budget, daemon, Kotlin daemon, or project-cache isolation options are missing"
[[ "${KOTLIN_DAEMON_RUN_FILES_PATH:-}" == "$gradle_home/kotlin-daemon" &&
   "${TMPDIR:-}" == "$gradle_home/tmp" ]] ||
    fail "build daemon or temporary files can escape the invocation-local home"
[[ "${GOPROXY:-}" == "off" && "${GOSUMDB:-}" == "off" ]] ||
    fail "Go dependency resolution is not offline inside the isolated gate"
[[ "${GOENV:-}" == "off" &&
   "${GOFLAGS:-}" == "-p=1" &&
   "${GOMAXPROCS:-}" == "2" &&
   "${GOMEMLIMIT:-}" == "4GiB" &&
   "${GOTOOLCHAIN:-}" == "local" &&
   "${GOWORK:-}" == "off" &&
   "${GO111MODULE:-}" == "on" &&
   "${GOPATH:-}" == "$HOME/go" &&
   "${GOMODCACHE:-}" == "$HOME/go/pkg/mod" &&
   "${GOCACHE:-}" == "$HOME/.cache/go-build" &&
   "${GOTMPDIR:-}" == "$gradle_home/tmp/go" &&
   -d "$GOTMPDIR" &&
   -z "${GOCACHEPROG:-}" ]] ||
    fail "Go execution controls are not pinned to the isolated gate"
for inherited_injection in \
    PYTHONPATH \
    PYTHONHOME \
    PYTHONSTARTUP \
    PYTHONINSPECT \
    PYTHONOPTIMIZE \
    JAVA_TOOL_OPTIONS \
    JDK_JAVA_OPTIONS \
    _JAVA_OPTIONS \
    LD_PRELOAD \
    MAKE \
    SSH_AUTH_SOCK \
    DBUS_SESSION_BUS_ADDRESS \
    DISPLAY \
    WAYLAND_DISPLAY; do
    [[ -z "${!inherited_injection+x}" ]] ||
        fail "inherited execution injection variable $inherited_injection is present"
done

if [[ -n "$local_properties" ]]; then
    [[ -d "$gradle_home/caches/netpilot/mihomo-geodata" &&
       ! -L "$gradle_home/caches/netpilot" &&
       -n "$gradle_wrapper_zip" &&
       -f "$gradle_wrapper_zip" &&
       ! -L "$gradle_wrapper_zip" ]] ||
        fail "the full gate's private geodata seed or Wrapper archive is missing"
    awk -v target="$gradle_wrapper_zip" \
        '$5 == target && $6 ~ /(^|,)ro(,|$)/ { found = 1 } END { exit !found }' \
        /proc/self/mountinfo ||
        fail "the checksum-verified Gradle Wrapper archive is not read-only"
    [[ "$tool_bin" == "$blocked_parent/tool-bin" && -d "$tool_bin" ]] ||
        fail "the curated build-tool directory is unavailable"
    for tool_entry in \
        go \
        gofmt \
        protoc \
        gomobile \
        gobind \
        java \
        javac \
        flutter \
        dart \
        clang \
        clang++; do
        [[ -L "$tool_bin/$tool_entry" && -x "$tool_bin/$tool_entry" ]] ||
            fail "curated build tool $tool_entry is missing or not executable"
    done
    [[ "$go_bin" == "$(realpath -e -- "$tool_bin/go")" &&
       "$protoc_bin" == "$(realpath -e -- "$tool_bin/protoc")" &&
       "$gomobile_bin" == "$(realpath -e -- "$tool_bin/gomobile")" &&
       "$gobind_bin" == "$(realpath -e -- "$tool_bin/gobind")" &&
       "$java_bin" == "$(realpath -e -- "$tool_bin/java")" &&
       "$flutter_bin" == "$(realpath -e -- "$tool_bin/flutter")" &&
       "$dart_bin" == "$(realpath -e -- "$tool_bin/dart")" &&
       "$clang_bin" == "$(realpath -e -- "$tool_bin/clang")" ]] ||
        fail "curated build-tool identities do not match the frozen host tools"
    [[ "${NETPILOT_TOOLCHAINS:-}" == "$HOME/.local/share/netpilot-toolchains" &&
       "${ANDROID_HOME:-}" == "$NETPILOT_TOOLCHAINS/android-sdk" &&
       "${ANDROID_SDK_ROOT:-}" == "$ANDROID_HOME" &&
       "${ANDROID_NDK_HOME:-}" == "$ANDROID_HOME/ndk/29.0.14206865" &&
       "${FLUTTER_HOME:-}" == "$NETPILOT_TOOLCHAINS/flutter" &&
       "${JAVA_HOME:-}" == "$NETPILOT_TOOLCHAINS/jdk-17" ]] ||
        fail "the full gate is not using its fixed local toolchain roots"
    [[ "$build_path" == "$tool_bin:/usr/bin:/bin" &&
       "$inherited_path" == "$blocked_bin:$build_path" ]] ||
        fail "the isolated build PATH is not the exact curated allowlist"
    [[ "${GOROOT:-}" == "$(dirname "$(dirname "$go_bin")")" &&
       -d "$GOROOT/pkg/tool" ]] ||
        fail "GOROOT does not match the curated Go compiler"
    [[ "$(PATH="$inherited_path" command -v go || true)" == "$tool_bin/go" &&
       "$(PATH="$inherited_path" command -v gofmt || true)" == "$tool_bin/gofmt" &&
       "$(PATH="$inherited_path" command -v protoc || true)" == "$tool_bin/protoc" &&
       "$(PATH="$inherited_path" command -v gomobile || true)" == "$tool_bin/gomobile" &&
       "$(PATH="$inherited_path" command -v gobind || true)" == "$tool_bin/gobind" &&
       "$(PATH="$inherited_path" command -v java || true)" == "$tool_bin/java" &&
       "$(PATH="$inherited_path" command -v javac || true)" == "$tool_bin/javac" &&
       "$(PATH="$inherited_path" command -v flutter || true)" == "$tool_bin/flutter" &&
       "$(PATH="$inherited_path" command -v dart || true)" == "$tool_bin/dart" &&
       "$(PATH="$inherited_path" command -v clang || true)" == "$tool_bin/clang" &&
       "$(PATH="$inherited_path" command -v clang++ || true)" == "$tool_bin/clang++" &&
       "$(PATH="$inherited_path" command -v python3 || true)" == "/usr/bin/python3" &&
       "$(PATH="$inherited_path" command -v bash || true)" == "/usr/bin/bash" &&
       "$(PATH="$inherited_path" command -v make || true)" == "/usr/bin/make" ]] ||
        fail "PATH does not resolve every build tool through the curated directory"
    go_version="$("$tool_bin/go" version)" ||
        fail "the curated Go compiler cannot execute"
    [[ "$go_version" == go\ version\ go* ]] ||
        fail "the curated Go compiler returned an invalid version"
    java_version="$("$tool_bin/java" -version 2>&1)" ||
        fail "the curated Java runtime cannot execute"
    [[ "$java_version" == *'version "17.'* ]] ||
        fail "the curated Java runtime is not JDK 17"
    expected_protoc="$(
        python3 - "$REPO_ROOT/contracts/netpilot/v1/toolchain.json" <<'PY'
import json
from pathlib import Path
import sys

payload = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
print(payload["descriptor_generator"]["version"])
PY
    )" ||
        fail "the pinned protoc version cannot be read"
    actual_protoc="$("$tool_bin/protoc" --version)" ||
        fail "the curated protoc cannot execute"
    [[ "$actual_protoc" == "$expected_protoc" ]] ||
        fail "curated protoc version $actual_protoc does not match pinned $expected_protoc"
    [[ -f "$local_properties" && ! -L "$local_properties" &&
       "$local_properties_sha256" =~ ^[0-9a-f]{64}$ ]] ||
        fail "the frozen local.properties evidence is invalid"
    [[ "$(sha256sum -- "$local_properties" | awk '{print $1}')" == \
       "$local_properties_sha256" ]] ||
        fail "the frozen local.properties content changed"
    awk -v target="$local_properties" \
        '$5 == target && $6 ~ /(^|,)ro(,|$)/ { found = 1 } END { exit !found }' \
        /proc/self/mountinfo ||
        fail "local.properties is not a read-only frozen bind mount"
fi
[[ "${ADB_BIN:-}" == "$blocked_bin/adb" && "${ADB:-}" == "$blocked_bin/adb" ]] ||
    fail "ADB and ADB_BIN are not pinned to the blocker"
[[ "${ADB_SERVER_SOCKET:-}" == "$blocked_adb_server_socket" ]] ||
    fail "ADB_SERVER_SOCKET is not pinned to the uncreatable no-device endpoint"
[[ "${ANDROID_ADB_SERVER_PORT:-}" == "0" ]] ||
    fail "ANDROID_ADB_SERVER_PORT is not disabled"
[[ "$(PATH="$blocked_bin:/usr/bin:/bin" command -v adb || true)" == "$blocked_bin/adb" ]] ||
    fail "PATH does not resolve adb to the blocker"
[[ "$(PATH="$blocked_bin:/usr/bin:/bin" command -v emulator || true)" == "$blocked_bin/emulator" ]] ||
    fail "PATH does not resolve emulator to the blocker"

[[ "$android_home" == /* && "$android_sdk_root" == "$android_home" ]] ||
    fail "ANDROID_HOME and ANDROID_SDK_ROOT are not one exact absolute SDK root"
sdk_adb="$android_home/platform-tools/adb"
sdk_emulator="$android_home/emulator/emulator"

for blocker in \
    "$blocked_bin/adb" \
    "$blocked_bin/emulator" \
    "$sdk_adb" \
    "$sdk_emulator"; do
    [[ -x "$blocker" ]] ||
        fail "required blocker is not executable at $blocker"
    same_file_as_false "$blocker" ||
        fail "$blocker is not the /bin/false blocker"
    require_false_exit "$blocker"
done

for target in "$sdk_adb" "$sdk_emulator"; do
    awk -v target="$target" \
        '$5 == target && $6 ~ /(^|,)ro(,|$)/ { found = 1 } END { exit !found }' \
        /proc/self/mountinfo ||
        fail "$target is not a read-only bind mount"
done

echo "verify_local_no_device_isolation=validated"
echo "verify_local_no_device_usb_device_nodes=empty"
echo "verify_local_no_device_usb_sys_bus_view=empty"
echo "verify_local_no_device_network_namespace=isolated"
echo "verify_local_no_device_pid_namespace=isolated"
echo "verify_local_no_device_ipc_namespace=isolated"
echo "verify_local_no_device_environment=allowlisted"
echo "verify_local_no_device_go_flags=$GOFLAGS"
echo "verify_local_no_device_go_max_procs=$GOMAXPROCS"
echo "verify_local_no_device_go_memory_limit=$GOMEMLIMIT"
echo "verify_local_no_device_gradle_home=invocation_local"
echo "verify_local_no_device_gradle_mutable_state=invocation_local"
echo "verify_local_no_device_gradle_project_cache=invocation_local"
echo "verify_local_no_device_gradle_dependency_cache=readonly_snapshot"
echo "verify_local_no_device_gradle_jvm_heap=1536m"
echo "verify_local_no_device_gradle_metaspace=512m"
echo "verify_local_no_device_gradle_code_cache=256m"
echo "verify_local_no_device_gradle_workers=1"
echo "verify_local_no_device_gradle_active_processors=2"
echo "verify_local_no_device_adb_blocked=true"
echo "verify_local_no_device_emulator_blocked=true"
echo "verify_local_no_device_adb_server_socket_blocked=true"
if [[ -n "$local_properties" ]]; then
    echo "verify_local_no_device_go_toolchain=$go_version"
    echo "verify_local_no_device_protoc_toolchain=$actual_protoc"
    echo "verify_local_no_device_java_toolchain=17"
fi
if [[ -n "$completion_mode" ]]; then
    completion_token="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_COMPLETION_TOKEN:-}"
    [[ "$completion_token" =~ ^netpilot-no-device-complete-v1:verify-local-no-device\.[A-Za-z0-9]+$ ]] ||
        fail "completion token is missing or malformed"
    echo "verify_local_no_device_completion_${completion_mode}=$completion_token"
fi
