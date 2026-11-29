package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// Prime the genuine learner at port80, then observe an independently cold
// port81 and its learned warm selection. Every selection owns a new actual
// source association; reusing an admitted UDP pc cannot stand in for a read.
func TestScopedPrepareReasonActualUDPSuccessPreservesColdAndWarmHealthReadStage(t *testing.T) {
	f, planning, relay, otherRelay, origin, otherOrigin, destination := scopedUDPActualLab(t, "udp4")
	relay.mu.Lock()
	relay.allowed[net.JoinHostPort(destination.String(), "81")] = origin.pc.LocalAddr().(*net.UDPAddr)
	relay.mu.Unlock()
	ordinal := uint32(0)
	_, learner := scopedMigrationInstall(t, f, planning, &ordinal, 61262)
	body := bytes.Repeat([]byte("one exact original UDP datagram\n"), 16)
	ingest := func() {
		t.Helper()
		rows := DrainScopedEnhancementUDPOutcomes(64)
		if len(rows) != 1 {
			t.Fatalf("actual matched datagram witness count=%d want1", len(rows))
		}
		facts := rows[0].Facts()
		if facts.Query.Target.Identity.Protocol != routing.TargetUDP || facts.Kind != "datagram_bidirectional" ||
			facts.UploadBytes != uint64(len(body)) || facts.DownloadBytes != uint64(len(body)+2) {
			t.Fatal("only complete original UDP custody may prime or warm the learner", facts)
		}
		result, err := learner.Ingest(context.Background(), rows)
		if err != nil || result.Accepted != 1 || result.Ignored != 0 {
			t.Fatal("actual original datagram learner ingest", result, err)
		}
	}
	prime, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer prime.Close()
	scopedUDPActualSend(t, prime.LocalAddr(), "scope.example", destination, body, "A:")
	ingest()
	results := make(chan tunnel.RouteSelectionDiagnosticResult, 2)
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if row.EventKind == "selection_return" {
			select {
			case results <- row:
			default:
			}
		}
	})
	t.Cleanup(restore)
	for _, want := range []string{"scoped_learning_read_entry_missing", "scoped_learning_read_accepted"} {
		local, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer local.Close()
		packet := &scopedIngressPacket{payload: append([]byte(nil), body...), local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
		tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "scope.example", DstIP: destination, DstPort: 81})
		select {
		case reply := <-packet.reply:
			if !bytes.Equal(reply, append([]byte("A:"), body...)) {
				t.Fatal("actual complete UDP reply changed")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("actual UDP reply absent")
		}
		select {
		case <-packet.dropped:
		case <-time.After(time.Second):
			t.Fatal("actual UDP packet ownership unsettled")
		}
		select {
		case row := <-results:
			if row.PlanStage != want || row.PlanReason != "confirmed_scoped_native_udp_rank" || row.ApplyStage != "scoped_apply_applied" || !row.SelectorScoped || !row.MetadataScoped {
				t.Fatal("UDP return lost the original sole learner read diagnosis", want, row)
			}
		default:
			t.Fatal("actual UDP selector return absent")
		}
		ingest()
	}
	if relay.associations.Load() != 3 || relay.forwarded.Load() != 3 || origin.requests.Load() != 3 || otherRelay.associations.Load() != 0 || otherOrigin.requests.Load() != 0 {
		t.Fatal("diagnostic read repeated a packet or borrowed another native lane")
	}
}

// Independent inventory of Core's closed prepare decisions. This table is
// diagnostic projection coverage, not a fabricated ticket or native witness.
var scopedPrepareDiagnosticFailureLabels = []string{
	"context_missing", "context_done", "learner_current", "admission_current", "key_invalid", "lease_current",
	"candidate_chain_count", "original_candidate_missing", "chain_capture", "chain_candidate_missing", "chain_candidate_duplicate",
	"rank_prepare", "target_match_key", "comparison_view_missing", "comparison_transfer_missing", "comparison_fence_missing",
	"comparison_write_current", "comparison_changed", "store_busy", "store_prune", "store_capacity", "rank",
	"post_rank_context_done", "post_rank_admission_current", "post_rank_lease_current", "rank_expired", "ticket_current",
	"publish_store_busy", "publish_store_prune", "publish_store_capacity",
}

func TestScopedPrepareFailureDiagnosticClosedMapping(t *testing.T) {
	for _, label := range scopedPrepareDiagnosticFailureLabels {
		stage := "scoped_target_prepare_" + label
		if got := scopedSelectionPrepareDeclineStage(label); got != stage || routeSelectionCaptureCode(got) != stage {
			t.Fatalf("sole Core prepare decision lost: label=%q stage=%q", label, got)
		}
	}
	for _, raw := range []string{"", "accepted", "future_label", "store_busy/private-password", "context_done\nprivate", "https://user:secret@example.test/"} {
		if got := scopedSelectionPrepareDeclineStage(raw); got != "scoped_target_prepare_declined" {
			t.Fatalf("untrusted/success prepare decision escaped failure mapper: %q", got)
		}
	}
	if routeSelectionCaptureCode("scoped_target_prepare_accepted") != "unspecified" {
		t.Fatal("success label became a failure stage")
	}
}

func TestScopedPrepareFailureDiagnosticCaptureKeepsClosedLabelsAndRedactsRawText(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	// Keep each projection below the unchanged encoded-byte reservation. This
	// is label coverage, not permission to enlarge the runtime capture budget.
	for first := 0; first < len(scopedPrepareDiagnosticFailureLabels); first += 8 {
		last := min(first+8, len(scopedPrepareDiagnosticFailureLabels))
		labels := scopedPrepareDiagnosticFailureLabels[first:last]
		encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
		begin := decodeSelectionCapture(t, encoded, err)
		capture := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
		for _, label := range labels {
			row := selectionCaptureModelEvent(capture)
			row.PlanStage = scopedSelectionPrepareDeclineStage(label)
			row.PlanReason = row.PlanStage
			capture.observe(row)
		}
		for _, raw := range []string{"scoped_target_prepare_store_busy/private-password", "scoped_target_prepare_accepted", "scoped_target_prepare_context_done\nprivate", "https://user:secret@example.test/"} {
			row := selectionCaptureModelEvent(capture)
			row.PlanStage, row.PlanReason = raw, raw
			capture.observe(row)
		}
		encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
		report := decodeSelectionCapture(t, encoded, err)
		if len(report.Rows) != len(labels)+4 || report.DroppedCount != 0 || report.Complete || report.CallbacksJoined {
			t.Fatal("projection invented complete custody or lost rows", len(report.Rows))
		}
		for i, label := range labels {
			row := report.Rows[i]
			want := "scoped_target_prepare_" + label
			if row.PlanStage != want || row.PlanReason != want || row.FieldsOmitted || row.SelectorScoped || row.MetadataScoped || !row.OriginalRetained {
				t.Fatal("bounded failure stage altered detached authority facts", label, row)
			}
		}
		for _, row := range report.Rows[len(labels):] {
			if row.PlanStage != "unspecified" || row.PlanReason != "unspecified" || !row.FieldsOmitted {
				t.Fatal("unknown prepare stage was not redacted", row)
			}
		}
		for _, secret := range []string{"private-password", "user:secret", "scoped_target_prepare_accepted", "\\nprivate"} {
			if strings.Contains(encoded, secret) {
				t.Fatal("private or success-as-failure label leaked into capture", secret)
			}
		}
	}
}

// Host-only genuine public Confirm/Core learner and actual tunnel/SOCKS/body.
// Prepare's accepted label must not replace the ticket's original health-read
// diagnosis. No Android, TUN or current-device acceptance is asserted here.
func TestScopedPrepareReasonActualNativeSuccessPreservesHealthReadStage(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61261)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil || learner == nil {
		t.Fatal("genuine learner", err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal("genuine native collection", err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
		t.Fatal("genuine native installation", err)
	}
	// Original Core call, once per independently invalid caller context/witness.
	// The genuine learner is retained; no replacement witness is manufactured.
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		ctx  context.Context
		want string
	}{{nil, "context_missing"}, {cancelled, "context_done"}, {context.Background(), "admission_current"}} {
		ranked, ticket, reason, err := learner.PrepareSelectionWithReason(tc.ctx, nil)
		if !errors.Is(err, appservice.ErrRuntimeEnhancementTargetLearning) || ticket != nil || len(ranked.OrderedCandidateIdentities) != 0 || reason != tc.want || scopedSelectionPrepareDeclineStage(reason) != "scoped_target_prepare_"+tc.want {
			t.Fatal("original Core negative caller created authority or lost its closed decision", reason, err)
		}
	}
	results := make(chan tunnel.RouteSelectionDiagnosticResult, 2)
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if row.EventKind == "selection_return" {
			select {
			case results <- row:
			default:
			}
		}
	})
	t.Cleanup(restore)
	socks.mu.Lock()
	socks.allowedTCP = map[string]bool{"scope.example:81": true, "198.51.100.10:81": true}
	socks.mu.Unlock()
	for _, request := range []struct {
		port  uint16
		stage string
	}{
		{80, "scoped_learning_read_view_missing"},
		{81, "scoped_learning_read_entry_missing"},
		{80, "scoped_learning_read_accepted"},
	} {
		body, metadata, err := scopedTCPExchangePort(t, "scope.example", request.port)
		if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
			t.Fatal("actual original Native request/body", err)
		}
		select {
		case row := <-results:
			if row.PlanStage != request.stage || row.PlanReason != "confirmed_scoped_native_rank" || row.ApplyStage != "scoped_apply_applied" || !row.SelectorScoped || !row.MetadataScoped || strings.HasPrefix(row.PlanStage, "scoped_target_prepare_") {
				t.Fatal("accepted prepare overwrote original health diagnosis or selection", row)
			}
		default:
			t.Fatal("actual selector return missing")
		}
		witnesses := DrainScopedEnhancementTCPOutcomes(64)
		if len(witnesses) == 0 {
			t.Fatal("actual socket outcome custody missing")
		}
		result, err := learner.Ingest(context.Background(), witnesses)
		if err != nil || result.Accepted != len(witnesses) || result.Ignored != 0 {
			t.Fatal("original socket custody ingest", result, err)
		}
	}
	if socks.tcpConnects.Load() != 3 || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("diagnostic repeated requests or changed original selection")
	}
}
