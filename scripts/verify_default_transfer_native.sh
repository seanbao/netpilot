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
# Isolate long, rate-limited downloads from the TCP/QUIC selection lab.
# Both use real wall clocks. A slow download must not consume the time
# allocated to a later test process. Keep all per-flow deadlines unchanged.
transfer_tests=(-race -parallel=8 -tags netpilot_transfer_lab -count=1 -v)
# Six distinct destinations start together in both directions. Confirm a
# moderate lead separately with all group members available.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=5m ./mobile/mihomo \
    -run '^TestScopedShort(WaveMeasurement|WaveStableLink|WaveDelayedClose|IndependentModerateLead)$'
# Compare first TLS handoffs, independent new hostnames and the first
# ordinary request after reopening the on-disk store in both directions.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=4m ./mobile/mihomo \
    -run '^TestScoped(FirstInteraction|ConcurrentFirstTLS|ConcurrentBackupCoverage|FirstPlainRequestAfterRestart|SiblingTLSOpening|SiblingTLSLive|OpeningShadow|TransportLearning)$'
# The independent optional TLS authorization uses real certificates and has
# its own cancellation and rate-limit cases, with no external DNS or data.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=3m ./mobile/mihomo \
    -run '^TestScopedBackgroundTLS$'
# Two independent TLS read waits, late replies and ordinary idle reads
# have separate real-time deadlines. The local peer may outlive the client.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=3m ./mobile/mihomo \
    -run '^TestScoped(PostHelloWaitUsesOnlyNewConnections|HTTPSIdleAfterBody)$'
# A proxy accepting TCP is not proof of a response. Exercise both sides of
# the first worker commit and both directions of short HTTP read timeouts.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=2m ./mobile/mihomo \
    -run '^TestScoped(ConcurrentOpeningHTTP(After(ProxyConnect|WorkerDrain|Regrant)|WhileFetchBlocked|AcrossRenewal)|RepeatSilentFetch(Without(Overlap|Direct)Permission|(Reply)?AcrossRenewal)?|(Match|Direct)ShortHTTPReadWait)$'
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=9m ./mobile/mihomo \
    -run '^TestDefaultTransferNative(MeasuredDownload|AutomaticGroupChange)$'
# Serial short requests, silence timers, QUIC and mixed transport
# workloads have independent clocks. Keep the per-flow deadlines.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=4m ./mobile/mihomo \
    -run '^Test(ScopedShortDecisionCost|ScopedShort(JitterKeepsDiscovery|QuickChallengerConfirmation|DirectColdJitterBeforeSustainedDelay|RevisitsImprovedPeerWithoutReset|MultiMemberMatchExploresDirect|MATCHRespondsToChangedDelay|RequestsLearnDistinctRoutesForTwoSites|RequestsKeepFastDirectAndDeferSlowBackup|RequestsMatch(Direct|Backup)PermissionOnly|HTTPSRaceWinnerStillExploresThirdRoute|HTTPSStopsRepeatingLostHeadStart|HTTPSMatchDirectLearnsFasterBackup)|ScopedTLSColdRefusedPrimary)$'
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=4m ./mobile/mihomo \
    -run '^Test(ScopedMatchRepeatedQuietTCP(SplitClient|SplitPeer|PeerFinishHysteria2|UsesNextNaturalConnection|AcrossRefresh|EmptyComparison|DirectToBackup|DirectToBackupAcrossRefresh|DirectEmptyComparison))$'
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=4m ./mobile/mihomo \
    -run '^Test(ScopedQUICOpeningWaitOnNaturalConnection|ScopedMatchQUICSplitDNS(DirectToProxy|ProxyToDirect)|ScopedMatchQUICStableModerateDelay|ScopedMatchQUICMappedRotation(DoesNotPromoteTrial|ConfirmsBalancedReplies)|ScopedMatchQUICRepeatedSlow(HealthyProxy|MappedProxy|Direct)|ScopedMatchDirectQUICInitialUsesBackupSibling|ScopedMatchLargeGroup(SerialFallbackToDirect|FindsLaterProxyAcrossConnections|QUICInitialFallsBackToDirect)|ScopedMatchFiveProxyGroup(LearnsDirect|QUICInitialFallsBackToDirect)|ScopedMatchAndSelectorGrant(LearnDirect|QUICFallback))$'
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=4m ./mobile/mihomo \
    -run '^Test(ScopedNestedAutomaticGroupLearnsEachMember|ScopedResponseWaitingOnOpenConnections|ScopedMixedHTTPS|ScopedConcurrentOpeningHTTP|ScopedTCPUnreachableAndResetLearnDirect|TemporaryScopedLargeGroupCanSelectLastPreparedCandidate|ScopedMatchDelayedHysteria2RefusalUsesOnlyNextNaturalConnection)$'
# Transfer 768 KiB per request in each direction. The winner on a
# handshake is deliberately slower at delivering the body. Also verify
# that fast 1 MiB ranges do not spend whole requests on slower paths.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=3m ./mobile/mihomo \
    -run '^TestScoped(PayloadHTTPS|PromptRangesKeepWinningExit|SetupDominatedRanges)$'
# A long response startup must not look like a sustained stall. Keep a
# separate wall-clock budget for the two real 3 x 1 MiB + 8 MiB transfers.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=3m ./mobile/mihomo \
    -run '^TestScoped(ProgressingRanges|PlayerRangeTransitions)$'
# Keep rates, content and routes identical. Only the first three baseline
# downloads change from serial to simultaneous.
CGO_ENABLED=1 go test "${transfer_tests[@]}" -timeout=5m ./mobile/mihomo \
    -run '^TestScoped(ThreeLeafFairNatural|ConcurrentBaseline)HTTPSDownloads$'
# Exercise production publication, renewal and learning under simultaneous
# short writes. The synthetic origin exists only inside this network namespace.
CGO_ENABLED=1 unshare -Urn sh -ec 'ip link set lo up; ip addr add 198.51.100.10/32 dev lo; exec "$@"' isolated \
    go test -count=1 -race -tags=netpilot_native_composition,netpilot_transfer_lab \
    -run '^TestNativeCompositionConcurrentQuietPorts$' -timeout=90s -v ./mobile/netpilot
printf 'transfer_lab_evidence=%s\n' "$NETPILOT_TRANSFER_LAB_DIR"
