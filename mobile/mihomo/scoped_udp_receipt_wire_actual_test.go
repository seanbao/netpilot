package mihomo

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"google.golang.org/protobuf/proto"
)

// Actual authorized proxy-group UDP, not literal DIRECT/QUIC/Android proof.
func TestScopedUDPActualReceiptSurvivesPublicWholeWire(t *testing.T) {
	for _, family := range []string{"udp4", "udp6"} {
		t.Run(family, func(t *testing.T) {
			f, planning, _, _, _, _, destination := scopedUDPActualLab(t, family)
			ordinal := uint32(0)
			_, learner := scopedMigrationInstall(t, f, planning, &ordinal, 52401)
			local, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer local.Close()
			payload := []byte("original private matched UDP receipt")
			scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, payload, "A:")
			rows := DrainScopedEnhancementUDPOutcomes(64)
			if len(rows) != 1 {
				t.Fatal("actual matched witness missing", len(rows))
			}
			exact, ok := rows[0].(*ScopedEnhancementUDPOutcome).TargetDatagramExchange()
			if !ok {
				t.Fatal("actual sent/pre-DNAT peer custody missing")
			}
			if result, err := learner.Ingest(t.Context(), rows); err != nil || result.Accepted != 1 || result.Ignored != 0 {
				t.Fatal("actual UDP source persisted before receipt", result, err)
			}
			facts := rows[0].Facts()
			version, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "actual-udp-receipt-"+family, time.Now().Add(time.Minute).UnixMilli()
			q := &pb.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
				Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{
					ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{
						First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile.ID, PageSize: 2, Target: &pb.RuntimeTargetIdentity{
							Kind: string(facts.Query.Target.Identity.Kind), Value: facts.Query.Target.Identity.Value, Port: uint32(facts.Query.Target.Identity.Port), Protocol: string(facts.Query.Target.Identity.Protocol), Family: string(facts.Query.Target.Identity.Family)}}}}}}}}
			request, err := proto.Marshal(q)
			if err != nil {
				t.Fatal(err)
			}
			response := controlv1.NewExecutor(f.service).Execute(context.Background(), request)
			r := new(pb.ResponseEnvelope)
			if err := proto.Unmarshal(response, r); err != nil || r.GetError() != nil {
				t.Fatal("actual whole OP162", err, r.GetError())
			}
			page := r.GetExecute().GetReadRuntimeEnhancementTargetCache()
			if page == nil || len(page.Entries) != 1 {
				t.Fatal("actual entry not projected")
			}
			entry := page.Entries[0]
			if len(entry.DatagramAttempts) != 1 || entry.DatagramAttemptLimit != 16 || entry.DatagramAttemptsTruncated || entry.Transfer != nil {
				t.Fatal("actual UDP became transfer/missing receipt", entry)
			}
			row := entry.DatagramAttempts[0]
			if row.AttemptId != exact.AttemptID || row.CandidateIdentity != exact.CandidateIdentity || row.PeerIp != destination.String() || row.PeerPort != 80 ||
				row.SentBytes != uint64(len(payload)) || row.ReceivedBytes != uint64(len(payload)+2) || row.StartedAtUnixMs != exact.StartedAtUnixMS ||
				row.ObservedAtUnixMs != exact.ObservedAtUnixMS || row.ValidUntilUnixMs <= page.SnapshotUnixMs || row.IdentityKind != "scoped_branch" || row.Stage != "matched_bidirectional" ||
				row.FirstReplyElapsedMs == 0 || row.FirstReplyElapsedMs != exact.FirstReplyElapsedMS || row.QuicInitialState != "non_quic" || row.QuicInitialState != exact.QUICInitialState ||
				row.QuicInitialFallbackUsed || row.QuicInitialAttemptCount != 2 || row.QuicInitialAttemptCount != exact.QUICInitialAttemptCount {
				t.Fatal("whole wire lost exact actual private peer/bytes/original time", row)
			}
			if dir := os.Getenv("NETPILOT_SCOPED_DATAGRAM_RECEIPT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				for suffix, data := range map[string][]byte{"request.pb": request, "response.pb": response} {
					path := filepath.Join(dir, family+"."+suffix)
					file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
					if err != nil {
						t.Fatal("fresh whole actual bytes required", err)
					}
					if _, err := file.Write(data); err != nil {
						_ = file.Close()
						t.Fatal(err)
					}
					if err := file.Close(); err != nil {
						t.Fatal(err)
					}
				}
			}
			t.Logf("actual UDP receipt family=%s attempt=%s peer=%s:%d sent=%d received=%d sha_scope=%s", family, row.AttemptId, row.PeerIp, row.PeerPort, row.SentBytes, row.ReceivedBytes, entry.Source.ScopeSha256)
		})
	}
}
