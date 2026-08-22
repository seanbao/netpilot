#!/usr/bin/bash -p
set -euo pipefail

build_path="$PATH"
unset BASH_ENV ENV
export PATH="/usr/bin:/bin"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# This assertion is intentionally outside Make. Make execution modes must not
# be able to print, touch, or ignore the isolation check itself.
PATH="$build_path" "$SCRIPT_DIR/assert-verify-local-no-device-isolation.sh"

unset MAKEFLAGS
unset MFLAGS
unset GNUMAKEFLAGS
unset MAKELEVEL
unset MAKE_RESTARTS
unset MAKEOVERRIDES
unset MAKEFILES
unset MAKE

cd "$REPO_ROOT"
export PATH="$build_path"
exec /usr/bin/make --no-print-directory verify-local-inner
