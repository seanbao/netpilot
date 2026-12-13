#!/usr/bin/env bash
set -euo pipefail

datagram_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
source "$datagram_root/scripts/env.sh"
cd "$datagram_root"
for datagram_tool in go unshare ip; do
    command -v "$datagram_tool" >/dev/null || { echo "Required datagram-lab tool unavailable: $datagram_tool" >&2; exit 1; }
done
mkdir -p "$datagram_root/tmp"
datagram_evidence_dir="${NETPILOT_DATAGRAM_LAB_DIR:-$(mktemp -d "$datagram_root/tmp/datagram-native-lab.XXXXXX")}"
mkdir -p "$datagram_evidence_dir"
datagram_evidence_dir="$(cd -- "$datagram_evidence_dir" && pwd -P)"
export NETPILOT_ORDINARY_SIX_SCENE_DIR="$datagram_evidence_dir/ordinary"
export NETPILOT_SCOPED_DIRECT_DATAGRAM_FIXTURE_DIR="$datagram_evidence_dir/scoped"
# Each child has only loopback and documentation addresses. Their ingress
# fixtures exercise actual sockets and Core, without Android TUN involvement.
CGO_ENABLED=1 go test -race -tags netpilot_datagram_lab ./mobile/mihomo \
    -run '^Test(OrdinaryDirectDatagramSixSceneWholeExporter|ScopedDirectDatagramWholeExporter|ScopedUDPActualSetupFailureAndCallerCancellation)$' \
    -count=1 -timeout=200s -v
printf 'datagram_lab_evidence=%s\n' "$datagram_evidence_dir"
