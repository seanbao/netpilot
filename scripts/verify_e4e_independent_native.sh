#!/usr/bin/env bash
set -euo pipefail

e4e_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
source "$e4e_root/scripts/env.sh"
cd "$e4e_root"
export NETPILOT_E4E_MODE=full
export NETPILOT_E4E_DIRECTION=proxy_to_direct
e4e_smoke_seen=false
e4e_reverse_seen=false
e4e_negative=""
e4e_test='^TestE4EIndependentNativeArms$'
for e4e_arg in "$@"; do
    case "$e4e_arg" in
        --smoke)
            [[ "$e4e_smoke_seen" == false ]] || { echo 'Duplicate --smoke' >&2; exit 2; }
            e4e_smoke_seen=true
            export NETPILOT_E4E_MODE=smoke
            ;;
        --reverse)
            [[ "$e4e_reverse_seen" == false ]] || { echo 'Duplicate --reverse' >&2; exit 2; }
            e4e_reverse_seen=true
            export NETPILOT_E4E_DIRECTION=direct_to_proxy
            ;;
        --negative=equal_paths|--negative=origin_limited|--negative=application_limited)
            [[ -z "$e4e_negative" ]] || { echo 'Duplicate negative condition' >&2; exit 2; }
            e4e_negative="${e4e_arg#--negative=}"
            ;;
        *) echo 'Usage: verify_e4e_independent_native.sh [--reverse | --negative=equal_paths|origin_limited|application_limited] [--smoke]' >&2; exit 2 ;;
    esac
done
[[ "$e4e_reverse_seen" == false || -z "$e4e_negative" ]] || { echo 'Reverse and negative conditions are separate experiments' >&2; exit 2; }
for e4e_tool in go unshare ip; do
    command -v "$e4e_tool" >/dev/null || { echo "Missing tool: $e4e_tool" >&2; exit 1; }
done
export NETPILOT_E4E_CONTRACT="$e4e_root/scripts/e4e_independent_native_contract.json"
if [[ "$NETPILOT_E4E_DIRECTION" == direct_to_proxy ]]; then
    export NETPILOT_E4E_CONTRACT="$e4e_root/scripts/e4e_independent_native_reverse_contract.json"
fi
if [[ -n "$e4e_negative" ]]; then
    export NETPILOT_E4E_NEGATIVE_SCENARIO="$e4e_negative"
    export NETPILOT_E4E_CONTRACT="$e4e_root/scripts/e4e_independent_native_negative_contract.json"
    e4e_test='^TestE4EIndependentNegativeNativeArms$'
fi
if [[ -z "${NETPILOT_E4E_OUTPUT:-}" ]]; then
    mkdir -p -- "$e4e_root/tmp"
    NETPILOT_E4E_OUTPUT="$(mktemp -d "$e4e_root/tmp/e4e-independent.XXXXXX")"
else
    mkdir -p -- "$NETPILOT_E4E_OUTPUT"
fi
export NETPILOT_E4E_OUTPUT
# The Go test refuses an existing manifest. Each child owns one separate user/network
# namespace; no host route, device, private profile, public service or VPN is touched.
CGO_ENABLED=1 go test -race -tags netpilot_transfer_lab ./mobile/mihomo \
    -run "$e4e_test" -count=1 -timeout=52m -v
printf 'e4e_independent_evidence=%s\n' "$NETPILOT_E4E_OUTPUT"
