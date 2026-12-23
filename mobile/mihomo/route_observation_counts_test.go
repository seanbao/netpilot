package mihomo

import (
	"testing"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

func TestAnonymousDatagramCounters(t *testing.T) {
	var c routeObservationCounts
	f := tunnel.RouteScopedUDPOutcomeFacts{Kind: "datagram_bidirectional", UploadBytes: 100, DownloadBytes: 50}
	f.Candidates = []tunnel.RouteScopedCandidateFact{{Identity: "A", Direction: "proxy"}, {Identity: "B", Direction: "direct"}}
	f.CandidateIdentity = "A"
	c.recordDatagram(f)
	f.QUICInitialFallbackUsed = true
	f.CandidateIdentity = "B"
	c.recordDatagram(f)
	f.Kind = "datagram_windows"
	c.recordDatagram(f)
	f.Kind = "datagram_bidirectional"
	f.DownloadBytes = 0
	c.recordDatagram(f)
	got := map[string]int64{}
	c.addTo(got)
	// Closed set. An extra key could expose private data through Android diagnostics.
	expected := []string{
		"underlayChanges", "underlayHeld", "underlayResumed", "underlayExpired", "underlayFull",
		"underlayCancelled", "underlayRefresh", "underlayPublished", "underlayFallback",
		"dnsUdpEntries", "dnsUdpStartupRejected", "dnsUdpStartupMicros", "dnsUdpQueuedMicros",
		"dnsUdpHandoffMicros", "dnsUdpAnswerMicros", "dnsUdpWriteMicros",
		"dnsUdpStale", "dnsUdpPhysicalReady", "dnsUdpDeadlines",
		"dnsUdpReceived", "dnsUdpWritten", "dnsUdpWriteError", "dnsUdpCancelled",
		"dnsUdpInvalid", "dnsUdpHandoffFailed", "dnsUdpServerFailure",
		"dnsUdpSlowHandoff", "dnsUdpSlowAnswer", "dnsUdpSlowWrite",
		"tcpEngineConnections", "udpEngineConnections", "tcpBackgroundDNSChecks", "tcpBackgroundDNSReady", "tcpBackgroundCoverage",
		"tcpTrialAdmitted",
		"tcpTrialDeferred",
		"tcpTrialShadow",
		"tcpTrialIndependent",
		"tcpTrialResumed",
		"udpRescueTimers",
		"udpRescueWaitMicros",
		"udpRescueEarly",
		"udpRescueSetups",
		"udpRescueSetupMicros",
		"udpRescueSetupErrors",
		"udpRescueCancelled",
		"udpRescueDeadline",
		"udpRescueGuarded",
		"udpRescueSetupFailed",
		"udpRescueReplies",
		"udpRescueReplyMicros",
		"learningRecentQueuedBatches", "learningRecentQueuedMaxWaitMicros", "learningRecentQueuedUnconfirmed", "learningBatchOpened",
		"learningBatchClosed",
		"learningBatchCombined",
		"learningBatchQueued",
		"learningBatchRecovered",
		"learningBatchSplit",
		"learningBatchRotated",
		"learningBatchWaits",
		"learningBatchWaitMicros",
		"learningBatchTimeouts",
		"learningRowsOriginal",
		"learningRowsSubmitted",
		"learningRowsResubmitted",
		"learningRowsPending",
		"learningRowsConfirmed",
		"learningRowsReturned",
		"learningRowsExpired",
		"learningRowsWithdrawn",
		"learningRowsRejected",
		"learningRowsUnconfirmed",
		"learningLastQueuedId",
		"learningLastQueuedRows",
		"learningLastQueuedRetries",
		"learningLastQueuedWaits",
		"learningLastQueuedTimeouts",
		"learningLastQueuedConfirmed",
		"learningLastQueuedReturned",
		"learningLastQueuedExpired",
		"learningLastQueuedWithdrawn",
		"learningLastQueuedRejected",
		"learningLastQueuedUnconfirmed",
		"tcpBackgroundObserved", "tcpBackgroundBusy", "tcpBackgroundEligible", "tcpBackgroundPaused",
		"tcpBackgroundLimited", "tcpBackgroundStarted", "tcpBackgroundAttempts", "tcpBackgroundVerified",
		"tcpBackgroundBytes", "tcpBackgroundCanceled", "tcpBackgroundUnconfirmed", "tcpBackgroundPaired",
		"tcpBackgroundDirect", "tcpBackgroundProxy", "tcpBackgroundDeferred", "tcpBackgroundSupported",
		"quietComparisons", "quietReplies", "udpReplies",
		"udpDirectReplies", "udpFallbackReplies", "udpFallbackDirectReplies",
		"learningPrepareRejected", "learningBeforeWrite", "learningAfterWrite",
		"learningCompactedHealth", "learningWriteError", "learningDeadline",
		"learningCommitted", "learningBusy", "learningInvalid",
		"learningDnsOffered", "learningDnsJoined", "learningDnsSeparate",
		"learningDnsJoinFailed", "learningBlockedDNS", "learningBlockedTelemetry",
		"learningBlockedOrdinary", "learningBlockedLearning", "learningBlockedCatalog",
		"learningBlockedOther", "tcpPlainDialDirectWon", "tcpPlainDialProxyWon",
		"tcpPlainDialRaced",
		"learningCacheBusy", "learningWriterDeferred", "learningWriterQueued",
		"learningWriterAcquired", "learningWriterExpired", "learningWriterFenced",
		"scopedSelectionSlotDeclined", "learningFlowSlotMisses", "scopedApplied",
		"scopedPlanExpired", "scopedApplyExpired", "scopedDeclined",
		"scopedSetupWindowDeferred", "scopedSetupLease", "scopedSetupDNS", "scopedSetupPlan", "scopedAdmissionRefreshed",
		"scopedRenewalNotified", "scopedRenewalTimeout", "scopedRenewalCanceled",
		"learningTerminalClaimed", "learningTerminalSettled",
		"learningTerminalDeferred", "learningTerminalRecovered", "learningTerminalExpired",
		"learningTerminalCleared", "learningTerminalEvicted", "learningTerminalRevoked",
		"learningTerminalWindowElapsed", "learningAcceptedRows", "learningIgnoredRows",
		"quietIneligible", "quietPeerFinished", "quietCloseRejected",
		"tcpHelloIncomplete", "tcpHelloNonTLS", "tcpHelloUnsupported",
		"tcpHelloTrailing", "tcpHelloReady", "udpQUICTrial", "udpQUICOpenReplies", "udpQUICFollowups",
		"tcpHelloPrimaryIdle", "tcpHelloPrimaryCancelled", "tcpHelloPrimaryValid",
		"tcpHelloPrimaryFailed", "tcpHelloPrimaryOther",
		"tcpHelloOpening", "tcpHelloFollowup", "tcpHelloStandbyIdle", "tcpHelloStandbyCancelled",
		"tcpHelloStandbyValid", "tcpHelloStandbyFailed", "tcpHelloStandbyOther",
		"tcpHelloOverlapWrites", "tcpHelloOverlapBytes", "tcpInteractionHistory",
		"tcpSiblingDeferred",
		"tcpSiblingControlIdle", "tcpSiblingControlPrimary", "tcpSiblingControlStandby",
		"tcpSiblingControlOther", "tcpSiblingControlDirect", "tcpSiblingControlOverlapWrites",
		"tcpSiblingControlOverlapBytes", "tcpSiblingControlHandoffMicros", "tcpSiblingPilotIdle",
		"tcpSiblingPilotPrimary", "tcpSiblingPilotStandby", "tcpSiblingPilotOther",
		"tcpSiblingPilotDirect", "tcpSiblingPilotOverlapWrites", "tcpSiblingPilotOverlapBytes",
		"tcpSiblingPilotHandoffMicros",
		"tcpHelloRecord", "tcpHelloVersion", "tcpHelloFragment",
		"tcpHelloStructure", "tcpHelloExtension", "tcpHelloExtensionFormat",
		"tcpHelloConflict", "tcpHelloKeyShare", "tcpHelloSuite",
		"tcpHelloReadyExtended",
		"tcpHelloRecordVersion", "tcpHelloLegacyVersion", "tcpHelloOfferedVersion",
		"tcpHelloExtensionLow", "tcpHelloExtensionHigh",
		"tcpHelloReadyMultiRecord", "tcpHelloReadyFragmentLimit", "tcpHelloReadyStatusList",
		"tcpHelloPrivate", "tcpHelloEarlyData", "tcpHelloOversize",
		"tcpRelayFatalAlert", "tcpPostHelloPending", "tcpPostHelloWait", "learningPostHelloClaimed", "tcpPostHelloPreferred",
		"learningQUICRotatingClaimed", "learningQUICRecoveryClaimed", "learningPacedReplyClaimed",
		"learningCoverageClaimed", "learningReusedSlotClaimed", "learningTimeoutReviewClaimed",
		"learningRevisitQualified", "learningRevisitRanked",
		"learningQUICSamples", "learningQUICPeerChanges", "learningQUICPeerResumed", "learningQUICBindingChanges",
		"learningQUICCompared", "learningQUICPaired", "tcpDirectWonRace", "tcpProxyBeatDirect",
		"tcpProxyOnlyRace", "tcpKeptWithDirect", "tcpChangedWithDirect",
		"tcpNoDirectOption", "tcpDirectSelected", "tcpDirectLoopbackBlocked", "tcpDirectOtherAddressBlocked",
		"udpDirectOption",
		"udpNoDirectOption", "udpDirectSelected", "closeNoPeerEOF",
		"closeTransportIO", "closeUnfinishedWrite", "closeNonQUIC",
		"closeUnconfirmedStream", "closePeerReset", "closePeerNoWait",
		"closeProxyRefusal", "learningTerminalOutsideWindow", "quietActive",
		"quietBudgetHeld", "quietTransferHeld", "quietResponseSeen", "quietShortFetch", "quietFetchOffered",
		"quietDenied", "quietNoProof", "quietDuration",
		"quietOverlap", "quietFirst", "quietReset",
		"quietNoCandidate", "quietOffered", "quietClaimed",
		"ordinaryDeadline", "ordinaryUnconfirmed", "ordinaryWriterQueued",
		"ordinaryBusy", "ordinaryCommitted",
	}
	for _, name := range expected {
		if n, ok := got[name]; !ok || n < 0 {
			t.Errorf("missing or invalid count %s", name)
		}
	}
	if len(got) != len(expected) || got["scopedSetupWindowDeferred"] != 0 || got["udpReplies"] != 2 || got["udpDirectReplies"] != 1 || got["udpFallbackReplies"] != 1 || got["udpFallbackDirectReplies"] != 1 {
		t.Fatal(got)
	}
}

func TestSetupWindowDeferralHasItsOwnCounter(t *testing.T) {
	var c routeObservationCounts
	c.setupWindowDeferred.Add(1)
	stats := map[string]int64{}
	c.addTo(stats)
	if stats["scopedSetupWindowDeferred"] != 1 || stats["learningTerminalExpired"] != 0 || stats["udpReplies"] != 0 {
		t.Fatal("a pre-dial deferral must not imply a reply or an expired terminal")
	}
}

func TestTerminalRejectionCountsAreNotAcknowledgements(t *testing.T) {
	var c routeObservationCounts
	for _, r := range []appservice.RuntimeTerminalRejection{appservice.RuntimeTerminalUnconfirmed, appservice.RuntimeTerminalEvicted, appservice.RuntimeTerminalCleared, appservice.RuntimeTerminalWindowElapsed, appservice.RuntimeTerminalRevoked} {
		c.recordTerminalRejection(r)
	}
	stats := map[string]int64{}
	c.addTo(stats)
	if stats["learningTerminalSettled"] != 0 || stats["learningTerminalExpired"] != 0 {
		t.Fatal("a rejection was counted as settled or a delivery timeout")
	}
	for _, k := range []string{"Cleared", "Revoked", "Evicted", "WindowElapsed"} {
		if stats["learningTerminal"+k] != 1 {
			t.Fatal("missing retirement reason", k)
		}
	}
}
