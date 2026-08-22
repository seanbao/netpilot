#!/usr/bin/bash -p
set -euo pipefail
umask 077

# The caller supplies its already validated toolchain root. Do not invoke a
# toolchain installer, SDK manager or device tool while waiting for the lock.
toolchain_root="${NETPILOT_TOOLCHAINS:?NETPILOT_TOOLCHAINS is required}"
[[ "$#" -gt 0 && "$toolchain_root" == /* && -d "$toolchain_root" &&
   "$toolchain_root" == "$(/usr/bin/realpath -e -- "$toolchain_root")" ]] || {
    echo "Android SDK resource lock requires a command and canonical toolchain root" >&2
    exit 64
}
resource_lock="$toolchain_root/.android-sdk-resource.lock"
[[ ! -L "$resource_lock" ]] || {
    echo "Android SDK resource lock must not be a symbolic link" >&2
    exit 64
}
echo "verify_local_android_sdk_resource=waiting"
# Keep ownership in the foreground flock process. SDK commands can start
# persistent servers (notably adb); they must not inherit the lock descriptor.
exec /usr/bin/flock --exclusive --close -- "$resource_lock" "$@"
