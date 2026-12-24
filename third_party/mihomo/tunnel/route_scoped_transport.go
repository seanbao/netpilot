package tunnel

import (
	"context"
	"net"
	"time"

	"github.com/metacubex/mihomo/common/transportstats"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/metacubex/quic-go"
	"github.com/metacubex/sing/common"
)

// Only the actual scoped leaf sees this slot. A speculative dial has no
// influence unless that very socket is promoted. Unsupported wrappers are
// left unmeasured, including tunnels with an unknown first hop.
func (p *routeScopedProxy) meterContext(ctx context.Context) context.Context {
	if p.background != nil || len(p.branch) == 0 {
		return ctx
	}
	switch p.branch[len(p.branch)-1].Type() {
	case C.Hysteria2, C.Tuic, C.AnyTLS:
		return p.link.ContextForUnderlay(ctx, statistic.UnderlayGeneration())
	}
	return ctx
}

func (p *routeScopedProxy) promotedMeter(conn net.Conn) *transportstats.Stream {
	if len(p.branch) == 0 || p.background != nil || !p.leafInvoked.Load() {
		return nil
	}
	switch p.branch[len(p.branch)-1].Type() {
	case C.Hysteria2, C.Tuic, C.AnyTLS:
		return p.link.Promote()
	case C.Direct, C.Socks5, C.Http, C.Shadowsocks, C.ShadowsocksR, C.Vmess, C.Vless, C.Trojan, C.Snell:
		// Only unwrap a verifiable system TCP socket, never the TUN peer.
		return transportstats.Dedicated(conn)
	}
	return nil
}

func (c *routeScopedTCPConn) leafType() C.AdapterType {
	if c.actor == nil || len(c.actor.branch) == 0 {
		return C.Pass
	}
	leaf := c.actor.branch[len(c.actor.branch)-1]
	if leaf == nil {
		return C.Pass
	}
	return leaf.Type()
}

func (c *routeScopedTCPConn) anyTLSPeerFIN() bool {
	if c.leafType() != C.AnyTLS {
		return false
	}
	s, ok := common.Cast[interface{ PeerFIN() bool }](c.Conn)
	return ok && routeNativeConcrete(s, "github.com/metacubex/mihomo/transport/anytls/session", "Stream") && s.PeerFIN()
}

// Distinguish the Close result, stream-specific remote cancellation
// and receipt of the response. A zero code alone proves none
// of the payload, and a non-zero code is never a clean peer stop.
func (c *routeScopedTCPConn) terminalClass(f RouteScopedTCPOutcomeFacts) string {
	if f.Kind != "transport_closed" {
		return ""
	}
	switch c.leafType() {
	case C.AnyTLS:
		if c.anyTLSPeerFIN() {
			return c.classifyPeerEnd(f, true)
		}
	case C.Hysteria2, C.Tuic:
		if st, ok := common.Cast[interface {
			StreamID() quic.StreamID
			Context() context.Context
		}](c.Conn); ok && st.Context() != nil &&
			(c.leafType() == C.Hysteria2 && routeNativeConcrete(st, "github.com/metacubex/mihomo/adapter/outbound", "scopedHysteria2Conn") ||
				c.leafType() == C.Tuic && routeNativeConcrete(st, "github.com/metacubex/mihomo/transport/tuic/types", "quicStreamConn")) {
			if se, ok := context.Cause(st.Context()).(*quic.StreamError); ok && se != nil && se.Remote && se.StreamID == st.StreamID() {
				return c.classifyPeerEnd(f, se.ErrorCode == 0)
			}
		}
	}
	if f.CloseFailed {
		return "other_error"
	}
	if c.ioFailure.Load() == scopedIOFailed || c.ongoingWrites.Load() != 0 {
		return "io_error"
	}
	return "closed"
}

func (c *routeScopedTCPConn) classifyPeerEnd(f RouteScopedTCPOutcomeFacts, zero bool) string {
	switch {
	case !zero:
		return "peer_reset"
	case c.writeStoppedAfterDown.Load():
		return "peer_stop_late_write"
	case c.transferIOFailed() || c.ongoingWrites.Load() != 0 || c.quietRejected.Load() || c.proxyRefusalStream.Load() != 0:
		return "peer_stop_io"
	case !c.strictEOF.Load() || !c.peerEOF.Load() || !c.ownsCommittedStream() || c.flow.responseWaiting.Load() == nil ||
		f.UploadBytes == 0 || f.DownloadBytes == 0 || f.TLSReplyExcluded:
		return "peer_stop_unconfirmed"
	default:
		return "peer_stop_eof"
	}
}

func (c *routeScopedTCPConn) captureTransport() {
	if c.meter == nil {
		return
	}
	c.beforeClose.Do(func() {
		// Linux retires the descriptor in Close. Freeze the observation
		// while it is still ours, even if a terminal is handed to a writer.
		if c.flow != nil && c.upload.Load() > 0 && c.download.Load() > 0 {
			c.finalTransport = c.meter.Sample(time.Now())
		}
		c.meter.End()
	})
}

// TransportObservation is a private witness facet. No address, stream ID,
// socket, payload or route name crosses the bridge. The recipient separately
// validates the exact original custody and final commit before publication.
func (o *RouteScopedTCPOutcome) TransportObservation() (transportstats.Sample, string, bool) {
	if o == nil || o.actor == nil || o.flow == nil || o.flow.actor != o.actor || o.metadata != o.flow.metadata ||
		o.facts.AttemptID != o.flow.facts.AttemptID || o.facts.CandidateIdentity != o.flow.facts.CandidateIdentity ||
		o.facts.Permit != o.flow.facts.Permit || o.facts.Kind != "transport_progress" && (o.facts.Kind != "transport_closed" || o.flow.TerminalOutcome() != o) {
		return transportstats.Sample{}, "", false
	}
	return o.transport, o.terminalReason, true
}

func (o *RouteScopedUDPOutcome) TransportObservation() (transportstats.Sample, string, bool) {
	if o == nil || !o.matched || o.association == nil || o.association.MatchedOutcome() != o ||
		o.facts.Kind != "datagram_bidirectional" || o.facts.UploadBytes == 0 || o.facts.DownloadBytes == 0 {
		return transportstats.Sample{}, "", false
	}
	return o.transport, "", true
}
