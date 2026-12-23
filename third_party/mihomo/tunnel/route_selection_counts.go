package tunnel

import (
	"sync/atomic"

	C "github.com/metacubex/mihomo/constant"
)

// Anonymous, process-local totals for guard checks, returned actors and
// inconclusive closes. Each row describes an observation, never a path score.
// No destination, provider or application identity is collected here.
type selectionReviewTotals struct {
	// A usable ClientHello permits a comparison. Only the subsequent
	// actual overlapping attempts can count as a race.
	tcpHelloIncomplete  atomic.Int64
	tcpHelloNonTLS      atomic.Int64
	tcpHelloUnsupported atomic.Int64
	tcpHelloTrailing    atomic.Int64
	// Each eligible TLS transaction records one standby disposition. A
	// scheduled goroutine is not a dial, and a cancellation is not a loss.
	tcpHelloPrimary, tcpHelloStandby            helloAttemptTotals
	tcpHelloOpening, tcpHelloFollowup           atomic.Int64
	siblingControl, siblingPilot                siblingRaceTotals
	siblingDeferred                             atomic.Int64
	tcpHelloOverlapWrites, tcpHelloOverlapBytes atomic.Int64
	tcpInteractionHistory                       atomic.Int64
	// Mutually exclusive subsets of unsupported. Neither an unknown type
	// nor a malformed message is classified as an encrypted ClientHello.
	tcpHelloPrivate                         atomic.Int64
	tcpHelloEarlyData                       atomic.Int64
	tcpHelloOversize                        atomic.Int64
	tcpPostHelloPending                     atomic.Int64
	tcpRelayFatalAlert                      atomic.Int64
	tcpPostHelloWait, tcpPostHelloPreferred atomic.Int64
	tcpHelloReady                           atomic.Int64
	udpQUICTrial                            atomic.Int64
	udpRescueTimers                         atomic.Int64
	udpRescueWaitMicros                     atomic.Int64
	udpRescueEarly                          atomic.Int64
	udpRescueSetups                         atomic.Int64
	udpRescueSetupMicros                    atomic.Int64
	udpRescueCancelled                      atomic.Int64
	udpRescueDeadline                       atomic.Int64
	udpRescueGuarded                        atomic.Int64
	udpRescueSetupFailed                    atomic.Int64
	udpRescueSetupErrors                    atomic.Int64
	udpRescueReplies                        atomic.Int64
	udpRescueReplyMicros                    atomic.Int64
	udpQUICOpenReplies                      atomic.Int64
	udpQUICFollowups                        atomic.Int64
	tcpDirectWonRace                        atomic.Int64
	tcpProxyBeatDirect                      atomic.Int64
	tcpProxyOnlyRace                        atomic.Int64
	tcpKeptWithDirect                       atomic.Int64
	tcpChangedWithDirect                    atomic.Int64
	tcpNoDirectOption                       atomic.Int64
	tcpDirectSelected                       atomic.Int64
	tcpDirectLoopbackBlocked                atomic.Int64
	tcpDirectOtherAddressBlocked            atomic.Int64
	udpDirectOption                         atomic.Int64
	udpNoDirectOption                       atomic.Int64
	udpDirectSelected                       atomic.Int64
	closeNoPeerEOF                          atomic.Int64
	closeTransportIO                        atomic.Int64
	closeUnfinishedWrite                    atomic.Int64
	closeNonQUIC                            atomic.Int64
	closeUnconfirmedStream                  atomic.Int64
	closePeerReset                          atomic.Int64
	closePeerNoWait                         atomic.Int64
	closeProxyRefusal                       atomic.Int64
}

type helloAttemptTotals struct {
	idle, cancelled, valid, failed, other atomic.Int64
}

var reviews selectionReviewTotals

func (r *selectionReviewTotals) declinedClientHello(extension uint16) {
	r.tcpHelloUnsupported.Add(1)
	switch extension {
	case 0xfe0d, 0xfd00:
		r.tcpHelloPrivate.Add(1)
	case 0x002a:
		r.tcpHelloEarlyData.Add(1)
	}
}

func countSelectionReview(m *C.Metadata, network C.NetWork, selectedDirect bool) {
	switch network {
	case C.UDP:
		if m.RouteSelectionBasis == "exploration" {
			reviews.udpQUICTrial.Add(1)
		}
		if !m.RouteDirectCandidate {
			reviews.udpNoDirectOption.Add(1)
		} else {
			reviews.udpDirectOption.Add(1)
			if selectedDirect {
				reviews.udpDirectSelected.Add(1)
			}
		}
	case C.TCP:
		switch {
		case m.RouteDirectRaced && selectedDirect:
			reviews.tcpDirectWonRace.Add(1)
		case m.RouteDirectRaced:
			reviews.tcpProxyBeatDirect.Add(1)
		case m.RouteSelectionBasis == "tls_race":
			reviews.tcpProxyOnlyRace.Add(1)
		case selectedDirect:
			reviews.tcpDirectSelected.Add(1)
		case !m.RouteDirectCandidate:
			reviews.tcpNoDirectOption.Add(1)
		case m.RouteSource == "yaml":
			reviews.tcpKeptWithDirect.Add(1)
		default:
			reviews.tcpChangedWithDirect.Add(1)
		}
	}
}

func AppendSelectionReviewCounts(dst map[string]int64) {
	dst["tcpHelloOpening"] = reviews.tcpHelloOpening.Load()
	dst["tcpHelloFollowup"] = reviews.tcpHelloFollowup.Load()
	dst["tcpSiblingDeferred"] = reviews.siblingDeferred.Load()
	dst["tcpSiblingControlIdle"] = reviews.siblingControl.idle.Load()
	dst["tcpSiblingControlPrimary"] = reviews.siblingControl.primary.Load()
	dst["tcpSiblingControlStandby"] = reviews.siblingControl.standby.Load()
	dst["tcpSiblingControlOther"] = reviews.siblingControl.other.Load()
	dst["tcpSiblingControlDirect"] = reviews.siblingControl.direct.Load()
	dst["tcpSiblingControlOverlapWrites"] = reviews.siblingControl.writes.Load()
	dst["tcpSiblingControlOverlapBytes"] = reviews.siblingControl.bytes.Load()
	dst["tcpSiblingControlHandoffMicros"] = reviews.siblingControl.handoffMicros.Load()
	dst["tcpSiblingPilotIdle"] = reviews.siblingPilot.idle.Load()
	dst["tcpSiblingPilotPrimary"] = reviews.siblingPilot.primary.Load()
	dst["tcpSiblingPilotStandby"] = reviews.siblingPilot.standby.Load()
	dst["tcpSiblingPilotOther"] = reviews.siblingPilot.other.Load()
	dst["tcpSiblingPilotDirect"] = reviews.siblingPilot.direct.Load()
	dst["tcpSiblingPilotOverlapWrites"] = reviews.siblingPilot.writes.Load()
	dst["tcpSiblingPilotOverlapBytes"] = reviews.siblingPilot.bytes.Load()
	dst["tcpSiblingPilotHandoffMicros"] = reviews.siblingPilot.handoffMicros.Load()
	dst["tcpHelloPrimaryIdle"] = reviews.tcpHelloPrimary.idle.Load()
	dst["tcpHelloPrimaryCancelled"] = reviews.tcpHelloPrimary.cancelled.Load()
	dst["tcpHelloPrimaryValid"] = reviews.tcpHelloPrimary.valid.Load()
	dst["tcpHelloPrimaryFailed"] = reviews.tcpHelloPrimary.failed.Load()
	dst["tcpHelloPrimaryOther"] = reviews.tcpHelloPrimary.other.Load()
	dst["tcpHelloStandbyIdle"] = reviews.tcpHelloStandby.idle.Load()
	dst["tcpHelloStandbyCancelled"] = reviews.tcpHelloStandby.cancelled.Load()
	dst["tcpHelloStandbyValid"] = reviews.tcpHelloStandby.valid.Load()
	dst["tcpHelloStandbyFailed"] = reviews.tcpHelloStandby.failed.Load()
	dst["tcpHelloStandbyOther"] = reviews.tcpHelloStandby.other.Load()
	dst["tcpHelloOverlapWrites"] = reviews.tcpHelloOverlapWrites.Load()
	dst["tcpHelloOverlapBytes"] = reviews.tcpHelloOverlapBytes.Load()
	dst["tcpInteractionHistory"] = reviews.tcpInteractionHistory.Load()
	dst["tcpHelloIncomplete"] = reviews.tcpHelloIncomplete.Load()
	dst["tcpHelloNonTLS"] = reviews.tcpHelloNonTLS.Load()
	dst["tcpHelloUnsupported"] = reviews.tcpHelloUnsupported.Load()
	dst["tcpHelloTrailing"] = reviews.tcpHelloTrailing.Load()
	dst["tcpHelloReady"] = reviews.tcpHelloReady.Load()
	dst["tcpHelloPrivate"] = reviews.tcpHelloPrivate.Load()
	dst["tcpHelloEarlyData"] = reviews.tcpHelloEarlyData.Load()
	dst["tcpHelloOversize"] = reviews.tcpHelloOversize.Load()
	dst["tcpPostHelloPending"] = reviews.tcpPostHelloPending.Load()
	dst["tcpRelayFatalAlert"] = reviews.tcpRelayFatalAlert.Load()
	dst["tcpPostHelloWait"] = reviews.tcpPostHelloWait.Load()
	dst["tcpPostHelloPreferred"] = reviews.tcpPostHelloPreferred.Load()
	dst["udpQUICTrial"] = reviews.udpQUICTrial.Load()
	dst["udpRescueTimers"] = reviews.udpRescueTimers.Load()
	dst["udpRescueWaitMicros"] = reviews.udpRescueWaitMicros.Load()
	dst["udpRescueEarly"] = reviews.udpRescueEarly.Load()
	dst["udpRescueSetups"] = reviews.udpRescueSetups.Load()
	dst["udpRescueSetupMicros"] = reviews.udpRescueSetupMicros.Load()
	dst["udpRescueCancelled"] = reviews.udpRescueCancelled.Load()
	dst["udpRescueDeadline"] = reviews.udpRescueDeadline.Load()
	dst["udpRescueGuarded"] = reviews.udpRescueGuarded.Load()
	dst["udpRescueSetupFailed"] = reviews.udpRescueSetupFailed.Load()
	dst["udpRescueSetupErrors"] = reviews.udpRescueSetupErrors.Load()
	dst["udpRescueReplies"] = reviews.udpRescueReplies.Load()
	dst["udpRescueReplyMicros"] = reviews.udpRescueReplyMicros.Load()
	dst["udpQUICOpenReplies"] = reviews.udpQUICOpenReplies.Load()
	dst["udpQUICFollowups"] = reviews.udpQUICFollowups.Load()
	dst["tcpDirectWonRace"] = reviews.tcpDirectWonRace.Load()
	dst["tcpProxyBeatDirect"] = reviews.tcpProxyBeatDirect.Load()
	dst["tcpProxyOnlyRace"] = reviews.tcpProxyOnlyRace.Load()
	dst["tcpKeptWithDirect"] = reviews.tcpKeptWithDirect.Load()
	dst["tcpChangedWithDirect"] = reviews.tcpChangedWithDirect.Load()
	dst["tcpNoDirectOption"] = reviews.tcpNoDirectOption.Load()
	dst["tcpDirectSelected"] = reviews.tcpDirectSelected.Load()
	dst["tcpDirectLoopbackBlocked"] = reviews.tcpDirectLoopbackBlocked.Load()
	dst["tcpDirectOtherAddressBlocked"] = reviews.tcpDirectOtherAddressBlocked.Load()
	dst["udpDirectOption"] = reviews.udpDirectOption.Load()
	dst["udpNoDirectOption"] = reviews.udpNoDirectOption.Load()
	dst["udpDirectSelected"] = reviews.udpDirectSelected.Load()
	dst["closeNoPeerEOF"] = reviews.closeNoPeerEOF.Load()
	dst["closeTransportIO"] = reviews.closeTransportIO.Load()
	dst["closeUnfinishedWrite"] = reviews.closeUnfinishedWrite.Load()
	dst["closeNonQUIC"] = reviews.closeNonQUIC.Load()
	dst["closeUnconfirmedStream"] = reviews.closeUnconfirmedStream.Load()
	dst["closePeerReset"] = reviews.closePeerReset.Load()
	dst["closePeerNoWait"] = reviews.closePeerNoWait.Load()
	dst["closeProxyRefusal"] = reviews.closeProxyRefusal.Load()
}
