package appservice

import (
	"sync/atomic"

	"github.com/seanbao/netpilot/internal/routing"
)

// Process totals only. The three session modes are disjoint. A suppressed
// stream has no independent RTT, loss vote, or weight in a timing average.
var transportTotals transportCounts

type transportCounts struct {
	peerStopLate                                                  atomic.Int64
	stopAfterDown                                                 atomic.Int64
	terminal, closed, ioError, otherError                         atomic.Int64
	peerReset, peerStopIO, peerStopUnconfirmed, peerStopEOF       atomic.Int64
	recovered, racePeerStop, serialPeerStop, noSensor             atomic.Int64
	suppressed, correction, tcp, tcpSent                          atomic.Int64
	tcpRetrans, tcpWindow, tcpCongested, tcpRTTMicros             atomic.Int64
	tcpDeviationMicros, tcpMinMicros, quic, quicSent              atomic.Int64
	quicLost, quicRTTMicros, quicDeviationMicros, quicMinMicros   atomic.Int64
	ipFour, ipSix, innerUDP, direct                               atomic.Int64
	proxy, wifi, cellular, other                                  atomic.Int64
	cold, reused, concurrent, shared                              atomic.Int64
	coldRTTMicros, reusedRTTMicros, concurrentRTTMicros, pressure atomic.Int64
	eligible, abstain, common, fast                               atomic.Int64
	slow, confirmed, hit, miss                                    atomic.Int64
	unresolved, raceHit, overturned, reordered                    atomic.Int64
}

func (c *transportCounts) record(r *transportRecord, a scopedAdmission) {
	s := r.sensor
	if s.Terminal != "" {
		c.terminal.Add(1)
		switch s.Terminal {
		case "closed":
			c.closed.Add(1)
		case "io_error":
			c.ioError.Add(1)
		case "peer_reset":
			c.peerReset.Add(1)
		case "peer_stop_late_write":
			c.stopAfterDown.Add(1)
			fallthrough
		case "peer_stop_io":
			c.peerStopIO.Add(1)
		case "peer_stop_unconfirmed":
			c.peerStopUnconfirmed.Add(1)
		case "peer_stop_eof":
			c.peerStopEOF.Add(1)
			if r.rawFailure && a.flow != nil && a.flow.private.stream.timing.short {
				c.recovered.Add(1)
			} else if r.rawFailure && a.flow != nil && a.flow.private.stream.timing.late {
				c.peerStopLate.Add(1)
			}
		default:
			c.otherError.Add(1)
		}
		switch s.Terminal {
		case "peer_stop_late_write", "peer_stop_io", "peer_stop_unconfirmed", "peer_stop_eof":
			if r.tlsRace {
				c.racePeerStop.Add(1)
			} else {
				c.serialPeerStop.Add(1)
			}
		}
	}
	if s.Correction {
		c.correction.Add(1)
	}
	if s.Suppressed {
		c.suppressed.Add(1)
		return
	}
	if s.AtUnixMS == 0 {
		c.noSensor.Add(1)
		return
	}
	if s.Kind == "tcp" {
		c.tcp.Add(1)
		c.tcpSent.Add(int64(s.Sent))
		c.tcpRetrans.Add(int64(s.Retransmitted))
		c.tcpWindow.Add(int64(s.Window))
		if s.Congested {
			c.tcpCongested.Add(1)
		}
		c.tcpRTTMicros.Add(s.RTT.Microseconds())
		c.tcpDeviationMicros.Add(s.Deviation.Microseconds())
		c.tcpMinMicros.Add(s.Minimum.Microseconds())
	} else {
		c.quic.Add(1)
		c.quicSent.Add(int64(s.Sent))
		c.quicLost.Add(int64(s.Lost))
		c.quicRTTMicros.Add(s.RTT.Microseconds())
		c.quicDeviationMicros.Add(s.Deviation.Microseconds())
		c.quicMinMicros.Add(s.Minimum.Microseconds())
	}
	if s.Family == 4 {
		c.ipFour.Add(1)
	} else {
		c.ipSix.Add(1)
	}
	if r.scope.key.Target.Protocol == routing.TargetUDP {
		c.innerUDP.Add(1)
	}
	if r.path.Direction == "direct" {
		c.direct.Add(1)
	} else {
		c.proxy.Add(1)
	}
	switch r.scope.key.Scope.Network.Transport {
	case routing.NetworkTransportWiFi:
		c.wifi.Add(1)
	case routing.NetworkTransportCellular:
		c.cellular.Add(1)
	default:
		c.other.Add(1)
	}
	if s.Shared {
		c.shared.Add(1)
	}
	switch {
	case s.Concurrent:
		c.concurrent.Add(1)
		c.concurrentRTTMicros.Add(s.RTT.Microseconds())
	case s.Reused:
		c.reused.Add(1)
		c.reusedRTTMicros.Add(s.RTT.Microseconds())
	default:
		c.cold.Add(1)
		c.coldRTTMicros.Add(s.RTT.Microseconds())
	}
	if s.cost() == challengerLate {
		c.pressure.Add(1)
	}
}

func appendTransportCounts(dst map[string]int64) {
	dst["learningTransportTerminal"] = transportTotals.terminal.Load()
	dst["learningTransportClosed"] = transportTotals.closed.Load()
	dst["learningTransportIOError"] = transportTotals.ioError.Load()
	dst["learningTransportOtherError"] = transportTotals.otherError.Load()
	dst["learningTransportPeerReset"] = transportTotals.peerReset.Load()
	dst["learningTransportPeerStopIO"] = transportTotals.peerStopIO.Load()
	dst["learningTransportStopAfterDown"] = transportTotals.stopAfterDown.Load()
	dst["learningTransportPeerStopUnconfirmed"] = transportTotals.peerStopUnconfirmed.Load()
	dst["learningTransportPeerStopEOF"] = transportTotals.peerStopEOF.Load()
	dst["learningTransportPeerStopLate"] = transportTotals.peerStopLate.Load()
	dst["learningTransportRecovered"] = transportTotals.recovered.Load()
	dst["learningTransportRacePeerStop"] = transportTotals.racePeerStop.Load()
	dst["learningTransportSerialPeerStop"] = transportTotals.serialPeerStop.Load()
	dst["learningTransportNoSensor"] = transportTotals.noSensor.Load()
	dst["learningTransportSuppressed"] = transportTotals.suppressed.Load()
	dst["learningTransportCorrection"] = transportTotals.correction.Load()
	dst["learningTransportTCP"] = transportTotals.tcp.Load()
	dst["learningTransportTCPSent"] = transportTotals.tcpSent.Load()
	dst["learningTransportTCPRetrans"] = transportTotals.tcpRetrans.Load()
	dst["learningTransportTCPWindow"] = transportTotals.tcpWindow.Load()
	dst["learningTransportTCPCongested"] = transportTotals.tcpCongested.Load()
	dst["learningTransportTCPRTTMicros"] = transportTotals.tcpRTTMicros.Load()
	dst["learningTransportTCPDeviationMicros"] = transportTotals.tcpDeviationMicros.Load()
	dst["learningTransportTCPMinMicros"] = transportTotals.tcpMinMicros.Load()
	dst["learningTransportQUIC"] = transportTotals.quic.Load()
	dst["learningTransportQUICSent"] = transportTotals.quicSent.Load()
	dst["learningTransportQUICLost"] = transportTotals.quicLost.Load()
	dst["learningTransportQUICRTTMicros"] = transportTotals.quicRTTMicros.Load()
	dst["learningTransportQUICDeviationMicros"] = transportTotals.quicDeviationMicros.Load()
	dst["learningTransportQUICMinMicros"] = transportTotals.quicMinMicros.Load()
	dst["learningTransportIPFour"] = transportTotals.ipFour.Load()
	dst["learningTransportIPSix"] = transportTotals.ipSix.Load()
	dst["learningTransportInnerUDP"] = transportTotals.innerUDP.Load()
	dst["learningTransportDirect"] = transportTotals.direct.Load()
	dst["learningTransportProxy"] = transportTotals.proxy.Load()
	dst["learningTransportWifi"] = transportTotals.wifi.Load()
	dst["learningTransportCellular"] = transportTotals.cellular.Load()
	dst["learningTransportOther"] = transportTotals.other.Load()
	dst["learningTransportCold"] = transportTotals.cold.Load()
	dst["learningTransportReused"] = transportTotals.reused.Load()
	dst["learningTransportConcurrent"] = transportTotals.concurrent.Load()
	dst["learningTransportShared"] = transportTotals.shared.Load()
	dst["learningTransportColdRTTMicros"] = transportTotals.coldRTTMicros.Load()
	dst["learningTransportReusedRTTMicros"] = transportTotals.reusedRTTMicros.Load()
	dst["learningTransportConcurrentRTTMicros"] = transportTotals.concurrentRTTMicros.Load()
	dst["learningTransportPressure"] = transportTotals.pressure.Load()
	dst["learningTransportEligible"] = transportTotals.eligible.Load()
	dst["learningTransportAbstain"] = transportTotals.abstain.Load()
	dst["learningTransportCommon"] = transportTotals.common.Load()
	dst["learningTransportFast"] = transportTotals.fast.Load()
	dst["learningTransportSlow"] = transportTotals.slow.Load()
	dst["learningTransportConfirmed"] = transportTotals.confirmed.Load()
	dst["learningTransportHit"] = transportTotals.hit.Load()
	dst["learningTransportMiss"] = transportTotals.miss.Load()
	dst["learningTransportUnresolved"] = transportTotals.unresolved.Load()
	dst["learningTransportRaceHit"] = transportTotals.raceHit.Load()
	dst["learningTransportOverturned"] = transportTotals.overturned.Load()
	dst["learningTransportReordered"] = transportTotals.reordered.Load()
}
