package appservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestEvidencePolicyIsolationAndLegacySQLiteKeys(t *testing.T) {
	dir := t.TempDir()
	svc, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true, LogLevel: "info"})
	req := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID, ReceiptOnly: true,
		Observations: []model.RuntimeObservation{{ID: "same-id", State: "closed", Host: "fixture.example", Network: "tcp", CreatedAt: 100, ObservedAt: 101, ClosedAt: 101}},
	})
	for _, bad := range []string{"unknown", strings.Repeat("a", 64), "sha256:" + strings.Repeat("A", 64)} {
		req.Provenance.TunnelArtifact.RoutingPolicySHA256 = bad
		if _, err := svc.ReportRuntimeObservationsWithEvidence(t.Context(), req); !errors.Is(err, ErrRuntimeEvidenceProvenance) {
			t.Fatalf("invalid policy accepted: %v", err)
		}
	}
	want := map[string]int64{}
	for i, policy := range []string{"", "sha256:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("b", 64)} {
		req.Provenance.TunnelArtifact.RoutingPolicySHA256 = policy
		req.EvidenceBatchID = fmt.Sprintf("batch-%d", i)
		req.Observations[0].DownloadBytes = int64(100 + i)
		want[policy] = req.Observations[0].DownloadBytes
		r, err := svc.ReportRuntimeObservationsWithEvidence(t.Context(), req)
		if err != nil || r.AcceptedCount != 1 || r.Provenance.TunnelArtifact.RoutingPolicySHA256 != policy {
			t.Fatalf("receipt %d: %+v %v", i, r, err)
		}
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	after, err := reopened.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range after.Observations {
		policy := row.Provenance.TunnelArtifact.RoutingPolicySHA256
		if n, ok := want[policy]; !ok || n != row.DownloadBytes {
			t.Fatalf("cross-policy observation: %+v", row)
		}
		delete(want, policy)
	}
	if len(want) != 0 {
		t.Fatalf("lost %d owners on restart", len(want))
	}
}

func TestObservationReportReceiptModesSQLitePersistenceAndReplay(t *testing.T) {
	for _, receiptOnly := range []bool{false, true} {
		t.Run(fmt.Sprintf("receipt_only=%t", receiptOnly), func(t *testing.T) {
			dir := t.TempDir()
			svc, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = svc.Close() })
			profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
			upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true, LogLevel: "info"})
			request := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{
				ProfileID: profile.ID, EvidenceBatchID: "receipt-mode-batch", ReceiptOnly: receiptOnly,
				MaxObservations: 1, MaxMetricSamples: 1,
				Observations: []model.RuntimeObservation{{ID: "receipt-mode-flow", State: "active", Network: "tcp", Host: "receipt.example", CreatedAt: 100, ObservedAt: 100, UploadBytes: 10}},
			})
			for _, step := range []struct {
				state               string
				at                  int64
				accepted, duplicate int
			}{
				{"active", 100, 1, 0}, {"active", 100, 0, 1}, {"closed", 101, 1, 0}, {"closed", 101, 0, 1},
			} {
				request.Observations[0].State = step.state
				request.Observations[0].ObservedAt = step.at
				request.Observations[0].Suspect = step.state == "closed"
				if step.state == "closed" {
					request.Observations[0].ClosedAt = step.at
				}
				result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), request)
				if err != nil {
					t.Fatal(err)
				}
				version := observationReportVersionForTest(t, result, receiptOnly, profile.ID)
				if result.AcceptedCount != step.accepted || result.DuplicateCount != step.duplicate || result.IgnoredCount != 0 || result.EvidenceBatchID != request.EvidenceBatchID || !reflect.DeepEqual(result.Provenance, request.Provenance) {
					t.Fatalf("%s receipt changed report semantics: %#v", step.state, result)
				}
				store := svc.stateStore()
				store.mu.Lock()
				committed := store.versionLocked()
				store.mu.Unlock()
				if version != committed {
					t.Fatalf("report version %#v differs from committed %#v", version, committed)
				}
			}
			// Explicit receipt-only on the old convenience method still fulfills its
			// complete-config return contract rather than returning (nil, nil).
			request.ReceiptOnly = true
			full, err := svc.ReportRuntimeObservations(context.Background(), request)
			if err != nil || full == nil || full.Profile == nil || len(full.AvailablePaths) == 0 {
				t.Fatalf("legacy wrapper lost complete response: %#v %v", full, err)
			}
			if err := svc.Flush(context.Background()); err != nil {
				t.Fatal(err)
			}
			before, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
			if err != nil || len(before.Observations) != 1 || before.Observations[0].State != "closed" {
				t.Fatalf("history missing: %#v %v", before, err)
			}
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			after, err := reopened.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
			if err != nil || after.StateVersion != before.StateVersion || !reflect.DeepEqual(after.Observations, before.Observations) {
				t.Fatalf("SQLite reopen changed history/version: %#v %v", after, err)
			}
		})
	}
}

func TestObservationReportReceiptModesRejectUnauthorizedInvalidAndCancelled(t *testing.T) {
	for _, receiptOnly := range []bool{false, true} {
		t.Run(fmt.Sprintf("receipt_only=%t", receiptOnly), func(t *testing.T) {
			svc, profileID := runtimeEvidenceServiceForTest(t)
			request := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{ProfileID: profileID, ReceiptOnly: receiptOnly, Observations: []model.RuntimeObservation{{ID: "receipt-valid", State: "active", Host: "receipt.example"}}})
			for _, mutate := range []func(*model.ReportRuntimeObservationRequest){
				func(r *model.ReportRuntimeObservationRequest) { r.Provenance = nil },
				func(r *model.ReportRuntimeObservationRequest) { r.ProfileID = "profile-not-owned" },
				func(r *model.ReportRuntimeObservationRequest) {
					r.Observations = make([]model.RuntimeObservation, maxRuntimeEvidenceBatchSize+1)
				},
			} {
				bad := request
				mutate(&bad)
				if result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), bad); err == nil || result != nil {
					t.Fatalf("invalid request received acknowledgement: %#v %v", result, err)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if result, err := svc.ReportRuntimeObservationsWithEvidence(ctx, request); !errors.Is(err, context.Canceled) || result != nil {
				t.Fatalf("cancelled report received acknowledgement: %#v %v", result, err)
			}
			request.Observations = append(request.Observations, model.RuntimeObservation{ID: "bad id", ProfileID: profileID, State: "active"})
			result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), request)
			if err != nil || result.AcceptedCount != 1 || result.IgnoredCount != 1 {
				t.Fatalf("partial invalid semantics changed: %#v %v", result, err)
			}
			observationReportVersionForTest(t, result, receiptOnly, profileID)
		})
	}
}

// Invokes a real later mutation/cancellation at the report's existing post-lock
// context boundary, without adding a production test hook or delaying a device.
type observationReportBoundaryContext struct {
	context.Context
	calls       int
	afterUnlock func()
}

func (c *observationReportBoundaryContext) Err() error {
	c.calls++
	if c.calls == 2 {
		c.afterUnlock()
	}
	return c.Context.Err()
}

func TestObservationReportReceiptModesLinearizationAndLateCancellation(t *testing.T) {
	for _, receiptOnly := range []bool{false, true} {
		for _, cancelAfterReport := range []bool{false, true} {
			t.Run(fmt.Sprintf("receipt=%t/cancel=%t", receiptOnly, cancelAfterReport), func(t *testing.T) {
				svc, profileID := runtimeEvidenceServiceForTest(t)
				request := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{ProfileID: profileID, ReceiptOnly: receiptOnly, Observations: []model.RuntimeObservation{{ID: "receipt-linearized", State: "active", Host: "receipt.example"}}})
				store := svc.stateStore()
				store.mu.Lock()
				before := store.versionLocked()
				store.mu.Unlock()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				boundary := &observationReportBoundaryContext{Context: ctx, afterUnlock: func() {
					if cancelAfterReport {
						cancel()
						return
					}
					if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{ProfileID: profileID, SourceName: "later.yaml"}); err != nil {
						t.Fatal(err)
					}
				}}
				result, err := svc.ReportRuntimeObservationsWithEvidence(boundary, request)
				if boundary.calls != 2 {
					t.Fatalf("unexpected cancellation boundary count %d", boundary.calls)
				}
				if cancelAfterReport {
					if !errors.Is(err, context.Canceled) || result != nil {
						t.Fatalf("late cancellation received acknowledgement: %#v %v", result, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				version := observationReportVersionForTest(t, result, receiptOnly, profileID)
				store.mu.Lock()
				later := store.versionLocked()
				store.mu.Unlock()
				if version != before || later.Generation <= version.Generation {
					t.Fatalf("receipt stole later mutation: receipt=%#v before=%#v later=%#v", version, before, later)
				}
			})
		}
	}
}

func TestObservationReportReceiptModesSQLiteCommitFailureDoesNotAcknowledge(t *testing.T) {
	for _, receiptOnly := range []bool{false, true} {
		t.Run(fmt.Sprintf("receipt_only=%t", receiptOnly), func(t *testing.T) {
			svc, err := Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer svc.Close()
			profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
			upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true, LogLevel: "info"})
			store := svc.stateStore()
			store.mu.Lock()
			store.lastRuntimeSaveAt = time.Time{}
			before := store.versionLocked()
			db := store.coreState.history.db
			store.mu.Unlock()
			request := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{ProfileID: profile.ID, ReceiptOnly: receiptOnly, Observations: []model.RuntimeObservation{{ID: "receipt-failed-write", State: "closed", Host: "receipt.example", Suspect: true, CreatedAt: 100, ObservedAt: 101, ClosedAt: 101}}})
			// SQLite itself rejects the write; no fake report delegate bypasses the
			// production transaction and rollback path.
			if _, err := db.Exec("PRAGMA query_only=ON"); err != nil {
				t.Fatal(err)
			}
			result, reportErr := svc.ReportRuntimeObservationsWithEvidence(context.Background(), request)
			if _, err := db.Exec("PRAGMA query_only=OFF"); err != nil {
				t.Fatal(err)
			}
			if reportErr == nil || result != nil {
				t.Fatalf("failed SQLite write received acknowledgement: %#v %v", result, reportErr)
			}
			store.mu.Lock()
			unchanged := store.versionLocked() == before && len(store.state.Observations[profile.ID]) == 0
			store.mu.Unlock()
			if !unchanged {
				t.Fatal("failed SQLite write advanced committed state")
			}
			result, err = svc.ReportRuntimeObservationsWithEvidence(context.Background(), request)
			if err != nil || result.AcceptedCount != 1 {
				t.Fatalf("retry failed to retain exact original observation: %#v %v", result, err)
			}
			version := observationReportVersionForTest(t, result, receiptOnly, profile.ID)
			if version.Generation <= before.Generation {
				t.Fatal("retry did not expose its committed version")
			}
		})
	}
}

func TestObservationReceiptUsesCommittedVersionWhileRuntimeBatchPending(t *testing.T) {
	svc, store, _ := newTransactionalServiceForTest()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true, LogLevel: "info"})
	request := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{ProfileID: profile.ID, ReceiptOnly: true, Observations: []model.RuntimeObservation{{ID: "receipt-pending", State: "closed", Host: "receipt.example", Suspect: true}}})
	store.mu.Lock()
	before := store.versionLocked()
	store.lastRuntimeSaveAt = time.Now()
	store.mu.Unlock()
	result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	version := observationReportVersionForTest(t, result, true, profile.ID)
	store.mu.Lock()
	pending := store.runtimeSavePending && store.runtimeSaveBaseline != nil
	store.mu.Unlock()
	if !pending || version != before {
		t.Fatalf("receipt exposed uncommitted batch: %#v before %#v pending=%t", version, before, pending)
	}
	// A compact receipt must retain the full response's pending-baseline
	// invariant check rather than acknowledge a corrupt batching state.
	store.mu.Lock()
	baseline := store.runtimeSaveBaseline
	store.runtimeSaveBaseline = nil
	store.mu.Unlock()
	for _, receiptOnly := range []bool{false, true} {
		request.ReceiptOnly = receiptOnly
		if result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), request); err == nil || result != nil {
			t.Fatalf("missing pending baseline was acknowledged: %#v %v", result, err)
		}
	}
	store.mu.Lock()
	store.runtimeSaveBaseline = baseline
	store.mu.Unlock()
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	after := store.versionLocked()
	store.mu.Unlock()
	if after.Generation <= version.Generation {
		t.Fatal("flush did not commit pending generation")
	}
}

func observationReportVersionForTest(t *testing.T, result *model.ReportRuntimeObservationsResult, receiptOnly bool, profileID string) model.StateVersion {
	t.Helper()
	if receiptOnly {
		if result.RuntimeConfig != nil || result.Receipt == nil || result.Receipt.ProfileID != profileID {
			t.Fatalf("not an exclusive compact receipt: %#v", result)
		}
		if err := result.Receipt.CommittedStateVersion.ValidateCommitted(); err != nil {
			t.Fatal(err)
		}
		return result.Receipt.CommittedStateVersion
	}
	if result.Receipt != nil || result.RuntimeConfig == nil || result.RuntimeConfig.Profile == nil || len(result.RuntimeConfig.AvailablePaths) == 0 {
		t.Fatalf("not a complete legacy config response: %#v", result)
	}
	return result.RuntimeConfig.StateVersion
}

// Compare the real report path with one valid imported profile and its full
// bounded (1000-row) retained history. Both modes ingest exactly the same active
// heartbeat and ask for the same one-item projection. No persistence or device
// work is included in this host-only allocation/CPU comparison.
func BenchmarkObservationReportReceiptProjection(b *testing.B) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		b.Fatal(err)
	}
	for _, receiptOnly := range []bool{false, true} {
		b.Run(fmt.Sprintf("receipt_only=%t", receiptOnly), func(b *testing.B) {
			svc := New()
			profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "receipt-benchmark.yaml", Content: string(content)})
			if err != nil {
				b.Fatal(err)
			}
			store := svc.stateStore()
			provenance := runtimeEvidenceProvenanceForVersionTest(profile.ID, store.version, model.RuntimeEvidenceProducerConnectionMonitor)
			observations := make([]model.RuntimeObservation, maxObservations)
			for i := range observations {
				observations[i] = model.RuntimeObservation{ID: fmt.Sprintf("retained-%04d", i), ProfileID: profile.ID,
					State: "closed", Network: "tcp", Host: "retained.example", Destination: "192.0.2.1:443",
					Chain: []string{"DIRECT"}, CreatedAt: 100, ObservedAt: 101, ClosedAt: 101,
					Suspect: true, Provenance: cloneRuntimeEvidenceProvenance(provenance)}
			}
			store.state.Observations[profile.ID] = observations
			request := model.ReportRuntimeObservationRequest{
				ProfileID: profile.ID, EvidenceBatchID: "receipt-benchmark", ReceiptOnly: receiptOnly,
				Provenance: provenance, MaxObservations: 1, MaxMetricSamples: 1,
				Observations: []model.RuntimeObservation{{ID: "receipt-benchmark-flow", ProfileID: profile.ID, State: "active", Host: "receipt.example", CreatedAt: 100, ObservedAt: 100}},
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), request); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Exercise the connection monitor's normal small batches of new, successful
// closes after the session has already retained many past errors.
func BenchmarkObservationReportLongRunningSession(b *testing.B) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		b.Fatal(err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "monitor.yaml", Content: string(content),
	})
	if err != nil {
		b.Fatal(err)
	}
	store := svc.stateStore()
	provenance := runtimeEvidenceProvenanceForVersionTest(profile.ID, store.version, model.RuntimeEvidenceProducerConnectionMonitor)
	history := make([]model.RuntimeObservation, 900)
	for i := range history {
		history[i] = model.RuntimeObservation{
			ID: fmt.Sprintf("error-%d", i), ProfileID: profile.ID, State: "closed",
			Network: "tcp", Host: "fixture.example", Chain: []string{"DIRECT"}, Suspect: true,
			CreatedAt: 100, ObservedAt: 101, ClosedAt: 101, Provenance: provenance,
		}
	}
	store.state.Observations[profile.ID] = history
	live := store.liveRuntimeObservationsLocked(profile.ID)
	for _, row := range history[:maxLiveRuntimeObservations] {
		key := runtimeEvidenceIdentityKey(provenance, row.ID)
		live[key] = processRuntimeObservation{observation: row, seenAt: time.Now().Unix()}
	}
	request := model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID, EvidenceBatchID: "monitor-batch", ReceiptOnly: true,
		Provenance: provenance, Observations: make([]model.RuntimeObservation, 6),
	}
	for j := range request.Observations {
		request.Observations[j] = model.RuntimeObservation{
			ProfileID: profile.ID, State: "closed", Network: "tcp", Host: "fixture.example",
			Chain: []string{"DIRECT"}, UploadBytes: 512, DownloadBytes: 512,
			CreatedAt: 200, ObservedAt: 201, ClosedAt: 201,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range request.Observations {
			request.Observations[j].ID = fmt.Sprintf("flow-%d-%d", i, j)
		}
		result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), request)
		if err != nil || result.AcceptedCount != len(request.Observations) {
			b.Fatalf("batch %d: result=%+v err=%v", i, result, err)
		}
	}
}
