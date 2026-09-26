//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"net"
	"testing"
	"time"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func TestDesktopTargetVerification(t *testing.T) {
	o := isolated(t)
	s := startTest(t, o)
	c := connect(t, s.Ready(), 'C')
	id := saveProfile(t, c)
	startProfile(t, c, id)
	if _, _, _, err := observeNetwork(); err != nil {
		// The repository's offline network namespace can only observe loopback.
		res := result(t, c, request(t, 226, &pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Context{Context: &pb.RuntimeTargetVerificationContextRequest{ProfileId: id}}})).GetVerifyRuntimeTarget()
		if res.Context != nil || res.Disposition != "unavailable" {
			t.Fatal("invented an underlay")
		}
		return
	}
	s.host.mu.Lock()
	if s.host.engine.network.verification == nil {
		_, err := s.host.engine.buildVerificationContext(context.Background(), id)
		s.host.mu.Unlock()
		t.Fatalf("no installed desktop verification context: %v", err)
	}
	s.host.mu.Unlock()
	// An actual QUIC Initial must reach this local UDP socket. With no
	// answering server the native receipt must show a bounded failed check.
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer packet.Close()
	verifyQUIC(t, c, id, uint32(packet.LocalAddr().(*net.UDPAddr).Port), false)
	packet.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 2048)
	n, _, err := packet.ReadFrom(buf)
	if err != nil || n < 1200 {
		t.Fatalf("missing real QUIC initial: %d %v", n, err)
	}
}
func verifyQUIC(t *testing.T, c net.Conn, id string, port uint32, success bool) {
	t.Helper()
	query := func(q *pb.VerifyRuntimeTargetRequest) *pb.VerifyRuntimeTargetResponse {
		return result(t, c, request(t, 226, q)).GetVerifyRuntimeTarget()
	}
	v := query(&pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Context{Context: &pb.RuntimeTargetVerificationContextRequest{ProfileId: id}}})
	if v.GetContext() == nil {
		t.Fatalf("verification context unavailable: %v", v)
	}
	ticket := &pb.RuntimeTargetVerificationTicket{VerificationId: randomHex(16), Source: v.Context.Source, RouteSnapshotSha256: v.Context.RouteSnapshotSha256, RouteSnapshotGeneration: v.Context.RouteSnapshotGeneration}
	q := &pb.RuntimeTargetVerificationBegin{ProfileId: id, Ticket: ticket, Target: &pb.RuntimeTargetIdentity{Kind: "ipv4", Value: "127.0.0.1", Port: port, Protocol: "udp", Family: "ipv4"}, UseRulePaths: true, TimeoutMs: 1500, DeadlineUnixMs: time.Now().Add(time.Second).UnixMilli(), VerificationMode: proto.String("quic_handshake")}
	r := query(&pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Begin{Begin: q}})
	expiry := time.Now().Add(5 * time.Second)
	for r.Disposition == "running" && time.Now().Before(expiry) {
		time.Sleep(20 * time.Millisecond)
		r = query(&pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Query{Query: ticket}})
	}
	settled := r.Disposition == "completed" || (!success && r.Disposition == "cancelled" && r.ReasonCode == "deadline_exceeded")
	if !settled || len(r.Results) != 1 {
		t.Fatalf("unexpected verification result: %v", r)
	}
	row := r.Results[0]
	if len(row.Layers) < 2 || row.Layers[1].Name != "quic_handshake" || (row.Layers[1].Outcome == "verified") != success {
		t.Fatalf("QUIC evidence: %v", row)
	}
	if success && (row.GetNegotiatedAlpn() != "h3" || row.CertificateSha256 == "" || row.ReadBytes == 0 || row.WrittenBytes == 0) {
		t.Fatalf("incomplete QUIC evidence: %v", row)
	}
}
