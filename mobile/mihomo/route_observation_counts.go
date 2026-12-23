package mihomo

import (
	"sync/atomic"

	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Anonymous, monotonic counters for this process. Never use these totals
// to score paths. No extra logging, timers or target identifiers on the
// packet path. UDP window updates and retried ACKs must not count twice.
type routeObservationCounts struct {
	backgroundDNSChecks, backgroundDNSReady                                                atomic.Int64
	backgroundObserved                                                                     atomic.Int64
	backgroundBusy                                                                         atomic.Int64
	backgroundEligible                                                                     atomic.Int64
	backgroundPaused                                                                       atomic.Int64
	backgroundLimited                                                                      atomic.Int64
	backgroundStarted                                                                      atomic.Int64
	backgroundAttempts                                                                     atomic.Int64
	backgroundVerified                                                                     atomic.Int64
	backgroundBytes                                                                        atomic.Int64
	backgroundCanceled                                                                     atomic.Int64
	backgroundUnconfirmed                                                                  atomic.Int64
	backgroundPaired                                                                       atomic.Int64
	backgroundDirect                                                                       atomic.Int64
	backgroundProxy                                                                        atomic.Int64
	selectionSlotDeclined, flowSlotMisses                                                  atomic.Int64
	renewalNotified, renewalTimeout, renewalCanceled                                       atomic.Int64
	setupWindowDeferred                                                                    atomic.Int64
	terminalCleared, terminalEvicted, terminalRevoked, terminalWindowElapsed               atomic.Int64
	terminalOutsideWindow                                                                  atomic.Int64
	terminalClaimed, terminalSettled, terminalDeferred, terminalRecovered, terminalExpired atomic.Int64
	quietComparisons, quietReplies                                                         atomic.Int64
	udpReplies, udpDirectReplies, udpFallbackReplies, udpFallbackDirectReplies             atomic.Int64
}

var observedRoutes routeObservationCounts

func (c *routeObservationCounts) recordTerminalRejection(reason appservice.RuntimeTerminalRejection) {
	switch reason {
	case appservice.RuntimeTerminalCleared:
		c.terminalCleared.Add(1)
	case appservice.RuntimeTerminalEvicted:
		c.terminalEvicted.Add(1)
	case appservice.RuntimeTerminalRevoked:
		c.terminalRevoked.Add(1)
	case appservice.RuntimeTerminalWindowElapsed:
		c.terminalWindowElapsed.Add(1)
	}
}

func (c *routeObservationCounts) recordQuiet(ticket *appservice.RuntimeEnhancementTargetSelectionTicket, x appservice.RuntimeEnhancementTargetOutcome) {
	if !ticket.QuietComparisonCarried(x) {
		return
	}
	c.quietComparisons.Add(1)
	if x.DownloadBytes > 0 && x.UploadBytes > 0 {
		c.quietReplies.Add(1)
	}
}

func (c *routeObservationCounts) recordDatagram(x tunnel.RouteScopedUDPOutcomeFacts) {
	if x.Kind != "datagram_bidirectional" || x.DownloadBytes == 0 || x.UploadBytes == 0 {
		return
	}
	c.udpReplies.Add(1)
	if x.QUICInitialFallbackUsed {
		c.udpFallbackReplies.Add(1)
	}
	for _, item := range x.Candidates {
		if item.Identity == x.CandidateIdentity && item.Direction == "direct" {
			c.udpDirectReplies.Add(1)
			if x.QUICInitialFallbackUsed {
				c.udpFallbackDirectReplies.Add(1)
			}
			break
		}
	}
}

func (c *routeObservationCounts) addTo(stats map[string]int64) {
	stats["tcpBackgroundDNSChecks"] = c.backgroundDNSChecks.Load()
	stats["tcpBackgroundDNSReady"] = c.backgroundDNSReady.Load()
	stats["tcpBackgroundObserved"] = c.backgroundObserved.Load()
	stats["tcpBackgroundBusy"] = c.backgroundBusy.Load()
	stats["tcpBackgroundEligible"] = c.backgroundEligible.Load()
	stats["tcpBackgroundPaused"] = c.backgroundPaused.Load()
	stats["tcpBackgroundLimited"] = c.backgroundLimited.Load()
	stats["tcpBackgroundStarted"] = c.backgroundStarted.Load()
	stats["tcpBackgroundAttempts"] = c.backgroundAttempts.Load()
	stats["tcpBackgroundVerified"] = c.backgroundVerified.Load()
	stats["tcpBackgroundBytes"] = c.backgroundBytes.Load()
	stats["tcpBackgroundCanceled"] = c.backgroundCanceled.Load()
	stats["tcpBackgroundUnconfirmed"] = c.backgroundUnconfirmed.Load()
	stats["tcpBackgroundPaired"] = c.backgroundPaired.Load()
	stats["tcpBackgroundDirect"] = c.backgroundDirect.Load()
	stats["tcpBackgroundProxy"] = c.backgroundProxy.Load()
	appservice.AppendLearningCounts(stats)
	sing_tun.AppendUnderlayCounts(stats)
	sing_tun.AppendDNSRelayCounts(stats)
	tunnel.AppendSelectionReviewCounts(stats)
	statistic.DefaultManager.AppendEngineConnectionCounts(stats)
	stats["learningTerminalOutsideWindow"] = c.terminalOutsideWindow.Load()
	// Count rejected selections separately from learning admission attempts.
	// The latter can retry within the original flow's observation window.
	stats["scopedSelectionSlotDeclined"] = c.selectionSlotDeclined.Load()
	stats["learningFlowSlotMisses"] = c.flowSlotMisses.Load()
	stats["scopedSetupWindowDeferred"] = c.setupWindowDeferred.Load()
	// Only the wait outcome. The subsequent, independently validated
	// selection can still retain the original route.
	stats["scopedRenewalNotified"] = c.renewalNotified.Load()
	stats["scopedRenewalTimeout"] = c.renewalTimeout.Load()
	stats["scopedRenewalCanceled"] = c.renewalCanceled.Load()
	stats["scopedApplied"], stats["scopedPlanExpired"], stats["scopedApplyExpired"], stats["scopedDeclined"] = tunnel.ScopedDecisionCounts()
	stats["learningTerminalClaimed"] = c.terminalClaimed.Load()
	stats["learningTerminalSettled"] = c.terminalSettled.Load()
	stats["learningTerminalDeferred"] = c.terminalDeferred.Load()
	stats["learningTerminalRecovered"] = c.terminalRecovered.Load()
	stats["learningTerminalExpired"] = c.terminalExpired.Load()
	stats["learningTerminalCleared"] = c.terminalCleared.Load()
	stats["learningTerminalEvicted"] = c.terminalEvicted.Load()
	stats["learningTerminalRevoked"] = c.terminalRevoked.Load()
	stats["learningTerminalWindowElapsed"] = c.terminalWindowElapsed.Load()
	stats["quietComparisons"] = c.quietComparisons.Load()
	stats["quietReplies"] = c.quietReplies.Load()
	stats["udpReplies"] = c.udpReplies.Load()
	stats["udpDirectReplies"] = c.udpDirectReplies.Load()
	stats["udpFallbackReplies"] = c.udpFallbackReplies.Load()
	stats["udpFallbackDirectReplies"] = c.udpFallbackDirectReplies.Load()
}
