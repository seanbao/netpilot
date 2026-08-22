//go:build linux

package targetlab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
)

func awaitProxySetup(t *testing.T, lab *Lab, stage string) ProxySetupEvidence {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		evidence := lab.ProxySetupEvidence()
		for _, event := range evidence.Events {
			if event.Stage == stage {
				return evidence
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("setup stage %s did not arrive", stage)
	return ProxySetupEvidence{}
}

func TestProxySetupNormalAssociationRemainsSeparateFromBusinessEvidence(t *testing.T) {
	lab := startProtocolTestLab(t)
	manifest := lab.Manifest()
	target := protocolTestTarget(t, lab, "udp_receipt", "ipv4", "health")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	packet, err := newProtocolCalibrationPacket(ctx, manifest, target, true, &packetTrace{})
	if err != nil {
		t.Fatal(err)
	}
	defer packet.Close()
	evidence := awaitProxySetup(t, lab, "udp_associate_reply")
	want := []string{"tcp_accept", "greeting_header", "greeting_methods", "method_reply", "request_header", "request_address", "udp_associate_request", "relay_allocate", "udp_associate_reply"}
	var stages []string
	for i, event := range evidence.Events {
		stages = append(stages, event.Stage)
		if event.Sequence != uint64(i+1) || event.ConnectionSequence != 1 || event.AddressFamily != "ipv4" || event.ObservedAt.IsZero() || event.ObservedAt.Location() != time.UTC || event.Outcome != "ok" {
			t.Fatalf("invalid handshake event: %+v", event)
		}
	}
	if !reflect.DeepEqual(stages, want) || evidence.ConnectionCount != 1 || evidence.Dropped != 0 || evidence.RunID != manifest.RunID {
		t.Fatalf("handshake stages or identity differ: %+v", evidence)
	}
	before := lab.ProtocolEvidence()
	if len(before.Receipts) != 0 || len(before.Flows) != 0 || len(before.Datagrams) != 0 || len(before.Associations) != 1 || before.Associations[0].Outcome != "opened" {
		t.Fatal("setup events became business success evidence", before)
	}
	id := "cal-" + randomIdentity()
	request, _ := json.Marshal(udpRequest{manifest.RunID, id})
	if _, err = packet.WriteTo(request, packet.remote); err != nil {
		t.Fatal(err)
	}
	wire := make([]byte, 8192)
	n, _, err := packet.ReadFrom(wire)
	if err != nil {
		t.Fatal(err)
	}
	var response ProtocolResponse
	if json.Unmarshal(wire[:n], &response) != nil || !validateProtocolResponse(manifest, target, id, "CONTROLLED_PROXY", response) {
		t.Fatal("ordinary associated UDP response changed")
	}
	awaitProtocolEvidence(t, lab, func(e ProtocolEvidence) bool { return len(e.Receipts) == 1 && len(e.Datagrams) == 2 })
	after := lab.ProtocolEvidence()
	if after.Dropped != 0 || after.RejectedFragments != 0 || after.RejectedPeers != 0 || after.RejectedAuthorities != 0 {
		t.Fatal("setup trace changed business counters", after)
	}
	// Returned slices are a snapshot rather than mutable storage owned by the lab.
	evidence.Events[0].Stage = "modified"
	if lab.ProxySetupEvidence().Events[0].Stage != "tcp_accept" {
		t.Fatal("caller modified retained setup events")
	}
}

func TestProxySetupIncompleteHandshakeDoesNotOpenAssociation(t *testing.T) {
	for _, partial := range []string{"greeting", "associate_address"} {
		t.Run(partial, func(t *testing.T) {
			lab := startProtocolTestLab(t)
			conn, err := net.Dial("tcp4", lab.Manifest().SOCKS5Addresses["ipv4"])
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(time.Second))
			if partial == "greeting" {
				_, err = conn.Write([]byte{5})
			} else {
				_, err = conn.Write([]byte{5, 1, 0})
				var reply [2]byte
				if _, err := io.ReadFull(conn, reply[:]); err != nil || reply != [2]byte{5, 0} {
					t.Fatal("method reply changed", reply, err)
				}
				_, err = conn.Write([]byte{5, 3, 0, 1, 127, 0})
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
				t.Fatal(err)
			}
			evidence := awaitProxySetup(t, lab, "handler_return")
			stage, count := "greeting_header", 1
			if partial == "associate_address" {
				stage, count = "request_address", 2
			}
			found := false
			for _, event := range evidence.Events {
				if event.Stage == stage && event.Outcome == "truncated" && event.Bytes == count {
					found = true
				}
				if event.Stage == "udp_associate_request" || event.Stage == "relay_allocate" || event.Stage == "udp_associate_reply" {
					t.Fatal("partial handshake advanced to UDP association", event)
				}
			}
			if !found {
				t.Fatal("partial read stage/byte count not retained", evidence)
			}
			business := lab.ProtocolEvidence()
			if len(business.Associations) != 0 || len(business.Receipts) != 0 || business.Dropped != 0 || business.RejectedFragments != 0 || business.RejectedPeers != 0 || business.RejectedAuthorities != 0 {
				t.Fatal("incomplete setup modified business evidence", business)
			}
		})
	}
}

func TestProxySetupEventsRemainBoundedAndExcludeErrorText(t *testing.T) {
	p := &protocolLab{}
	for i := 0; i < maxProxySetupEvents+2; i++ {
		p.setupAccepted("ipv4")
	}
	p.setupEvent(1, "ipv4", "greeting_header", setupIOOutcome(errors.New("secret-password private.example")), 0)
	if len(p.setup.Events) != maxProxySetupEvents || p.setup.Dropped != 3 || p.setup.ConnectionCount != maxProxySetupEvents+2 || p.evidence.Dropped != 0 {
		t.Fatalf("setup or business bound changed: events=%d dropped=%d connections=%d businessDropped=%d", len(p.setup.Events), p.setup.Dropped, p.setup.ConnectionCount, p.evidence.Dropped)
	}
	for i, event := range p.setup.Events {
		if event.Sequence != uint64(i+1) || event.ConnectionSequence != uint64(i+1) {
			t.Fatal("setup identity changed at bound", event)
		}
	}
	p = &protocolLab{}
	p.setupEvent(1, "ipv4", "request_address", setupIOOutcome(errors.New("secret-password private.example")), 0)
	raw, err := json.Marshal(p.setup)
	if err != nil || strings.Contains(string(raw), "secret-password") || strings.Contains(string(raw), "private.example") || p.setup.Events[0].Outcome != "io_error" {
		t.Fatal("raw error text escaped typed setup evidence", string(raw), err)
	}
}

func TestProxySetupFullTraceDoesNotPreventOrdinaryUDP(t *testing.T) {
	lab := startProtocolTestLab(t)
	for i := 0; i < maxProxySetupEvents; i++ {
		lab.extended.setupAccepted("ipv4")
	}
	target := protocolTestTarget(t, lab, "udp_receipt", "ipv4", "health")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, _, err := exchangeProtocolCalibration(ctx, lab.Manifest(), target, "cal-"+randomIdentity(), true, &packetTrace{}); err != nil {
		t.Fatal("full setup trace prevented the original UDP workload", err)
	}
	setup := lab.ProxySetupEvidence()
	business := lab.ProtocolEvidence()
	if len(setup.Events) != maxProxySetupEvents || setup.ConnectionCount != maxProxySetupEvents+1 || setup.Dropped == 0 || len(business.Receipts) != 1 || business.Dropped != 0 || business.RejectedFragments != 0 || business.RejectedPeers != 0 || business.RejectedAuthorities != 0 {
		t.Fatal("full setup trace changed independent business acceptance", setup.Dropped, business)
	}
}

type setupCountingConn struct {
	reader        *bytes.Reader
	reads, writes int
	deadlines     int
	wire          bytes.Buffer
}

func (c *setupCountingConn) Read(p []byte) (int, error)  { c.reads++; return c.reader.Read(p) }
func (c *setupCountingConn) Write(p []byte) (int, error) { c.writes++; return c.wire.Write(p) }
func (c *setupCountingConn) Close() error                { return nil }
func (c *setupCountingConn) LocalAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 12345}
}
func (c *setupCountingConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 54321}
}
func (c *setupCountingConn) SetDeadline(time.Time) error      { c.deadlines++; return nil }
func (c *setupCountingConn) SetReadDeadline(time.Time) error  { return nil }
func (c *setupCountingConn) SetWriteDeadline(time.Time) error { return nil }

func TestProxySetupPreservesOriginalControlReadWriteAndDeadlineCalls(t *testing.T) {
	p := &protocolLab{resources: map[io.Closer]struct{}{}, owners: map[string]protocolOwner{}}
	defer p.close()
	conn := &setupCountingConn{reader: bytes.NewReader([]byte{5, 1, 0, 5, 3, 0, 1, 0, 0, 0, 0, 0, 0})}
	p.handleSOCKS(conn, "ipv4", p.setupAccepted("ipv4"))
	// Header, methods, request, address, port, then the original control-close
	// observation; one method reply and one UDP ASSOC reply; original 3s/2m deadlines.
	if conn.reads != 6 || conn.writes != 2 || conn.deadlines != 2 || conn.wire.Len() != 12 || !bytes.Equal(conn.wire.Bytes()[:5], []byte{5, 0, 5, 0, 0}) {
		t.Fatalf("control I/O changed: reads=%d writes=%d deadlines=%d wire=%x", conn.reads, conn.writes, conn.deadlines, conn.wire.Bytes())
	}
}

func TestProxySetupRelayAllocationFailureRemainsFailureReply(t *testing.T) {
	p := &protocolLab{resources: map[io.Closer]struct{}{}, owners: map[string]protocolOwner{}}
	defer p.close()
	conn := &setupCountingConn{reader: bytes.NewReader([]byte{5, 1, 0, 5, 3, 0, 1, 0, 0, 0, 0, 0, 0})}
	// An IPv4 local socket cannot allocate the requested IPv6 relay. This checks
	// the existing allocation failure path without reserving ports or retrying.
	p.handleSOCKS(conn, "ipv6", p.setupAccepted("ipv6"))
	var allocationFailure, replied bool
	for _, event := range p.setup.Events {
		allocationFailure = allocationFailure || event.Stage == "relay_allocate" && event.Outcome == "io_error"
		replied = replied || event.Stage == "udp_associate_reply" && event.Outcome == "ok" && event.Bytes == 10
	}
	if !allocationFailure || !replied || len(p.evidence.Associations) != 0 || !bytes.Equal(conn.wire.Bytes()[:5], []byte{5, 0, 5, 1, 0}) || conn.reads != 5 || conn.writes != 2 || conn.deadlines != 1 {
		t.Fatalf("relay failure was lost or promoted: events=%+v wire=%x reads=%d writes=%d deadlines=%d", p.setup.Events, conn.wire.Bytes(), conn.reads, conn.writes, conn.deadlines)
	}
}
