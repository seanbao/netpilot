package tunnel

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/sniffer"
)

// Exercise the post-classification retention policy. The namespace tests
// additionally use the real parser, live retransmissions and HTTP/3 server.
func TestRouteScopedUDPInitialRetainsWholeRetransmissions(t *testing.T) {
	for _, version := range []string{sniffer.QUICInitialV1, sniffer.QUICInitialV2} {
		t.Run(version, func(t *testing.T) {
			c, a, info := initialBufferFixture(t, version)
			timer := c.timer
			for i := 0; i < 8; i++ {
				if i == 6 {
					a.ordinal++
				}
				packet := bytes.Repeat([]byte{byte(i + 1)}, 1280)
				info.StartsClientHello = i%2 == 0
				c.inspectWriteLocked(a, packet, info)
				packet[0] = 0
				if c.pinned || c.timer != timer || c.bufferBytes != len(c.buffer)*1280 || len(c.buffer) > 4 || c.bufferBytes > 8192 {
					t.Fatalf("packet %d changed deadline, pinned or exceeded capacity", i)
				}
				start := 0
				if i >= 4 {
					start = (i/2 - 1) * 2
				}
				if len(c.buffer) != i+1-start {
					t.Fatalf("kept %d packets after %d", len(c.buffer), i+1)
				}
				for j, b := range c.buffer {
					want := j + 1
					if j >= 2 {
						want += start
					}
					if !bytes.Equal(b, bytes.Repeat([]byte{byte(want)}, 1280)) {
						t.Fatal("incomplete or aliased retransmission", i, j)
					}
				}
			}
			if c.bufferRolls != 2 {
				t.Fatal("unexpected number of prefix changes", c.bufferRolls)
			}
			info.StartsClientHello = true
			c.inspectWriteLocked(a, bytes.Repeat([]byte{9}, 1280), info)
			if !c.pinned || c.buffer != nil || c.bufferBytes != 0 || c.timer != nil {
				t.Fatal("renewed lifetime inspection budget")
			}
		})
	}
}

func initialBufferFixture(t *testing.T, version string) (*routeScopedUDPPacketConn, *routeScopedUDPAttempt, sniffer.QUICInitialFallbackInfo) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	a := &routeScopedUDPAttempt{ordinal: 1}
	timer := time.NewTimer(time.Minute)
	t.Cleanup(func() { timer.Stop(); cancel() })
	c := &routeScopedUDPPacketConn{active: a, attemptLimit: 3, ctx: ctx, cancel: cancel, timer: timer}
	return c, a, sniffer.QUICInitialFallbackInfo{State: version, InitialOnly: true, Connection: sniffer.QUICInitialConnectionID{Version: 1, DCIDLength: 8}}
}

func TestRouteScopedUDPInitialCapacityDoesNotBypassAdmission(t *testing.T) {
	for _, name := range []string{"zero_rtt", "other_connection", "other_version", "non_initial", "no_restart", "repeated_packet", "too_large", "attempt_limit", "invalid_first", "reply"} {
		t.Run(name, func(t *testing.T) {
			c, a, info := initialBufferFixture(t, sniffer.QUICInitialV1)
			for i := 0; i < 4; i++ {
				info.StartsClientHello = i == 0 || i == 2 && name != "no_restart"
				value := byte(i + 1)
				if name == "repeated_packet" && i == 2 {
					value = 1
				}
				if name == "invalid_first" && i == 0 {
					info.StartsClientHello = false
				}
				c.inspectWriteLocked(a, bytes.Repeat([]byte{value}, 1280), info)
			}
			n := 1280
			switch name {
			case "zero_rtt":
				info.CoalescedZeroRTT = true
			case "other_connection":
				info.Connection.DCID[0]++
			case "other_version":
				info.Connection.Version++
			case "non_initial":
				info.InitialOnly = false
			case "too_large":
				n = maxQUICInitialBufferBytes - 2*1280 + 1
			case "attempt_limit":
				a.ordinal = c.attemptLimit
			case "reply":
				c.disarmLocked()
			}
			info.StartsClientHello = true
			c.inspectWriteLocked(a, bytes.Repeat([]byte{11}, n), info)
			if !c.pinned || c.timer != nil || c.buffer != nil || c.bufferBytes != 0 || c.ctx.Err() == nil {
				t.Fatal("unsafe overflow left a retry armed")
			}
		})
	}
}

func TestRouteScopedUDPInitialByteBudgetKeepsInFlightReplayImmutable(t *testing.T) {
	c, a, info := initialBufferFixture(t, sniffer.QUICInitialV1)
	for i := 0; i < 3; i++ {
		info.StartsClientHello = i != 1
		c.inspectWriteLocked(a, bytes.Repeat([]byte{byte(i + 1)}, 2400), info)
	}
	batch := slices.Clone(c.buffer)
	info.StartsClientHello = false
	c.inspectWriteLocked(a, bytes.Repeat([]byte{4}, 2400), info)
	if c.pinned || c.bufferBytes != 4800 || len(c.buffer) != 2 || c.buffer[0][0] != 3 || c.buffer[1][0] != 4 {
		t.Fatal("byte pressure split the latest ClientHello")
	}
	for i, b := range batch {
		if !bytes.Equal(b, bytes.Repeat([]byte{byte(i + 1)}, 2400)) {
			t.Fatal("in-flight replay changed")
		}
	}
}
