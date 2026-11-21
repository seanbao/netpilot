#!/usr/bin/env bash
set -euo pipefail

export NETPILOT_TOOLCHAINS="${NETPILOT_TOOLCHAINS:-$HOME/.local/share/netpilot-toolchains}"
export ANDROID_HOME="${ANDROID_HOME:-$NETPILOT_TOOLCHAINS/android-sdk}"
export ANDROID_SDK_ROOT="${ANDROID_SDK_ROOT:-$ANDROID_HOME}"
export ANDROID_NDK_HOME="${ANDROID_NDK_HOME:-$ANDROID_HOME/ndk/29.0.14206865}"
export FLUTTER_HOME="${FLUTTER_HOME:-$NETPILOT_TOOLCHAINS/flutter}"
if [[ "${NETPILOT_USE_CN_MIRROR:-}" == 1 && -z "${FLUTTER_STORAGE_BASE_URL:-}" ]]; then
    export FLUTTER_STORAGE_BASE_URL="https://storage.flutter-io.cn"
fi
if [ -x "$NETPILOT_TOOLCHAINS/jdk-17/bin/javac" ]; then
    export JAVA_HOME="${JAVA_HOME:-$NETPILOT_TOOLCHAINS/jdk-17}"
fi
export PATH="${JAVA_HOME:+$JAVA_HOME/bin:}$FLUTTER_HOME/bin:$ANDROID_HOME/emulator:$ANDROID_HOME/platform-tools:$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin:$HOME/go/bin:$PATH"

if [[ "${NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE:-}" == "1" ]]; then
    blocked_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_BLOCKED_BIN:-}"
    tool_bin="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_TOOL_BIN:-}"
    build_path="${NETPILOT_VERIFY_LOCAL_NO_DEVICE_BUILD_PATH:-}"
    if [[ "$blocked_bin" != /* ||
          ! -d "$blocked_bin" ||
          ! -x "$blocked_bin/adb" ||
          ! -x "$blocked_bin/emulator" ||
          "$tool_bin" != /* ||
          ! -d "$tool_bin" ||
          "$build_path" != "$tool_bin:/usr/bin:/bin" ]]; then
        echo "verify-local no-device blocker or curated build path is missing or invalid" >&2
        return 1 2>/dev/null || exit 1
    fi
    export PATH="$blocked_bin:$build_path"
    export ADB_BIN="$blocked_bin/adb"
    export ADB="$blocked_bin/adb"
fi
