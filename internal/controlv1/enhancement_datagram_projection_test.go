package controlv1

import (
	"math"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func TestEnhancementDatagramProjectionIsDetachedExactAndInert(t *testing.T) {
	entry := appservice.RuntimeEnhancementTargetCacheEntry{
		ID: "record", RecordID: "grant", DatagramAttemptLimit: 16, DatagramAttemptsTruncated: true,
		DatagramAttempts: []appservice.RuntimeEnhancementDatagramAttempt{{AttemptID: "actual-attempt", CandidateIdentity: "opaque-candidate",
			PeerIP: "2001:db8::10", PeerPort: 443, SentBytes: math.MaxUint64, ReceivedBytes: math.MaxUint64,
			StartedAtUnixMS: 1000, ObservedAtUnixMS: 1100, ValidUntilUnixMS: 2000, AdapterChain: []string{"DIRECT"}, FirstReplyElapsedMS: 12, QUICInitialState: "quic_v2_initial"},
			{AttemptID: "setup-failed", CandidateIdentity: "another-candidate", Stage: "adapter_error", StartedAtUnixMS: 1101, ObservedAtUnixMS: 1102, ValidUntilUnixMS: 2002}},
	}
	got := enhancementTargetCacheEntryMessage(entry)
	wire, err := proto.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	decoded := new(pb.RuntimeEnhancementTargetCacheEntry)
	if err := proto.Unmarshal(wire, decoded); err != nil || !proto.Equal(got, decoded) {
		t.Fatal("whole typed datagram wire changed", err)
	}
	fact := decoded.DatagramAttempts[0]
	if len(decoded.DatagramAttempts) != 2 || decoded.DatagramAttemptLimit != 16 || !decoded.DatagramAttemptsTruncated ||
		fact.IdentityKind != "scoped_branch" || fact.Stage != "matched_bidirectional" || fact.AttemptId != "actual-attempt" || fact.CandidateIdentity != "opaque-candidate" ||
		fact.PeerIp != "2001:db8::10" || fact.PeerPort != 443 || fact.SentBytes != math.MaxUint64 || fact.ReceivedBytes != math.MaxUint64 ||
		fact.StartedAtUnixMs != 1000 || fact.ObservedAtUnixMs != 1100 || fact.ValidUntilUnixMs != 2000 || decoded.Transfer != nil ||
		fact.FirstReplyElapsedMs != 12 || fact.QuicInitialState != "quic_v2_initial" {
		t.Fatal("UDP projection invented transfer or lost exact source/count/deadline", decoded)
	}
	failure := decoded.DatagramAttempts[1]
	if failure.AttemptId != "setup-failed" || failure.Stage != "adapter_error" || failure.PeerIp != "" ||
		failure.PeerPort != 0 || failure.FirstReplyElapsedMs != 0 || failure.QuicInitialState != "" {
		t.Fatal("setup error was projected as a datagram exchange", failure)
	}
	entry.DatagramAttempts[0].AdapterChain[0] = "changed"
	if got.DatagramAttempts[0].AdapterChain[0] != "DIRECT" {
		t.Fatal("mutable Core caller changed frozen wire projection")
	}
	if empty := enhancementTargetCacheEntryMessage(appservice.RuntimeEnhancementTargetCacheEntry{}); len(empty.DatagramAttempts) != 0 {
		t.Fatal("missing private facts fabricated a UDP receipt")
	}
}
