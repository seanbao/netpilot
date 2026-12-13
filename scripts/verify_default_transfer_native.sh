#!/usr/bin/env bash
set -euo pipefail

transfer_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
source "$transfer_root/scripts/env.sh"
cd "$transfer_root"
for transfer_tool in go unshare ip; do
    command -v "$transfer_tool" >/dev/null || { echo "Required transfer-lab tool unavailable: $transfer_tool" >&2; exit 1; }
done
mkdir -p "$transfer_root/tmp"
export NETPILOT_TRANSFER_LAB_DIR="${NETPILOT_TRANSFER_LAB_DIR:-$(mktemp -d "$transfer_root/tmp/default-transfer-lab.XXXXXX")}"
mkdir -p "$NETPILOT_TRANSFER_LAB_DIR"
# Test children own isolated user/network namespaces. No host route, system DNS,
# real subscription, Android device, external proxy or public download is touched.
# Eight independent shaped downloads wait on wall-clock deadlines. Let them
# overlap even when the build limits GOMAXPROCS to a few compiler workers.
CGO_ENABLED=1 go test -race -parallel=8 -tags netpilot_transfer_lab ./mobile/mihomo \
    -run '^Test(DefaultTransferNative(MeasuredDownload|AutomaticGroupChange)|ScopedNestedAutomaticGroupLearnsEachMember|ScopedShort(RequestsLearnDistinctRoutesForTwoSites|RequestsMatchDirectPermissionOnly|HTTPSRaceWinnerStillExploresThirdRoute)|ScopedTLSColdRefusedPrimary|ScopedTCPUnreachableAndResetLearnDirect|TemporaryScopedLargeGroupCanSelectLastPreparedCandidate|ScopedMatchLargeGroup(SerialFallbackToDirect|FindsLaterProxyAcrossConnections|QUICInitialFallsBackToDirect)|ScopedMatchFiveProxyGroup(LearnsDirect|QUICInitialFallsBackToDirect))$' -count=1 -timeout=6m -v
printf 'transfer_lab_evidence=%s\n' "$NETPILOT_TRANSFER_LAB_DIR"
