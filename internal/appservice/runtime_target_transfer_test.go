package appservice

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func targetTransferFixture(t *testing.T, store *stateStore) (*Service, RuntimeTargetPlanRequest, RuntimeTargetEvent, model.RuntimeObservation) {
	t.Helper()
	svc, req := runtimeTargetTestService(t, store)
	if store != nil {
		upsertRuntimePolicyForTest(t, svc, req.ProfileID, model.RuntimePolicy{Enabled: true, LogLevel: "info",
			CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}, Strategy: "balanced"})
	}
	req.NowUnixMS = time.Now().Add(-10 * time.Second).UnixMilli()
	plan := runtimeTargetTestBuild(t, svc, req)
	event := runtimeTargetTestEvent(plan, "download.example", "DIRECT", strings.Repeat("b", 32)+":1", "returned_connection", req.NowUnixMS+10)
	event.OwnerEpoch = "rm1:" + strings.Repeat("a", 32) + ":1"
	event.AdapterChain = []string{"DIRECT"}
	event.DestinationIP = "198.51.100.1"
	start := event.EndedUnixNS + 1_000_000
	o := model.RuntimeObservation{ID: "first-monitor-id", ProfileID: req.ProfileID, State: "active", Network: "tcp", Host: event.Host,
		Destination: "198.51.100.1:443", Rule: "MATCH", Outbound: "DIRECT", OutboundType: "Direct", Chain: []string{"DIRECT"},
		CreatedAt: start / 1_000_000_000, ObservedAt: (start + 1_000_000_000) / 1_000_000_000,
		DownloadBytes: 2_000_000, Transfer: &model.RuntimeTransferObservation{NativeOwnerEpoch: event.OwnerEpoch, AttemptID: event.AttemptID,
			Windows: []model.RuntimeTransferWindow{{Sequence: 1, StartedUnixNS: start, ObservedUnixNS: start + 1_000_000_000,
				ElapsedNS: 1_000_000_000, DownloadEndBytes: 2_000_000}}}}
	return svc, req, event, o
}

func admitTargetTransferFixture(t *testing.T, svc *Service, req RuntimeTargetPlanRequest, events ...RuntimeTargetEvent) RuntimeTargetReportResult {
	t.Helper()
	result, err := svc.ReportRuntimeTargetEvidence(context.Background(), RuntimeTargetReportRequest{ExpectedOwnerEpoch: events[0].OwnerEpoch,
		ProfileID: req.ProfileID, ArtifactSHA256: req.ArtifactSHA256, NetworkContext: req.NetworkContext, NowUnixMS: req.NowUnixMS + 3_000, Events: events})
	if err != nil || result.AcceptedCount != uint32(len(events)) {
		t.Fatalf("native target admission: %+v %v", result, err)
	}
	return result
}

func reportTargetTransferFixture(t *testing.T, svc *Service, o model.RuntimeObservation, replacement bool) {
	t.Helper()
	req := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{ProfileID: o.ProfileID, Observations: []model.RuntimeObservation{o}})
	if replacement {
		req.Provenance.Producer.OpaqueID = "rm1:" + strings.Repeat("c", 32)
		req.Provenance.Producer.Generation++
	}
	result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), req)
	if err != nil || result.AcceptedCount+result.DuplicateCount != 1 {
		t.Fatalf("raw report: %+v %v", result, err)
	}
}

func targetTransferStream(t *testing.T, svc *Service, event RuntimeTargetEvent) runtimeTargetTransferStream {
	t.Helper()
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	stream := store.runtimeTargetTransfers[runtimeTransferKey{event.OwnerEpoch, event.AttemptID}]
	if stream == nil {
		t.Fatal("missing admitted stream")
	}
	copy := *stream
	copy.Admission.AdapterChain = append([]string(nil), stream.Admission.AdapterChain...)
	if stream.Last != nil {
		copy.Last = &cloneRuntimeObservations([]model.RuntimeObservation{*stream.Last})[0]
	}
	return copy
}

func TestTargetTransferProductionReportsJoinInEitherOrderWithoutBusinessWrites(t *testing.T) {
	for _, windowsFirst := range []bool{false, true} {
		t.Run(fmt.Sprint(windowsFirst), func(t *testing.T) {
			svc, req, event, raw := targetTransferFixture(t, nil)
			if windowsFirst {
				reportTargetTransferFixture(t, svc, raw, false)
				if len(svc.stateStore().runtimeTargetTransfers) != 0 {
					t.Fatal("raw monitor report created target authority")
				}
			}
			result := admitTargetTransferFixture(t, svc, req, event)
			version := svc.stateStore().versionLocked()
			if !windowsFirst {
				reportTargetTransferFixture(t, svc, raw, false)
			}
			stream := targetTransferStream(t, svc, event)
			if stream.Progress.Windows != 1 || stream.Progress.DownloadBytes != 2_000_000 || stream.Progress.ElapsedNS != 1_000_000_000 ||
				stream.Progress.MissingWindows || stream.Progress.Terminal || stream.Last == nil {
				t.Fatalf("wrong measured progress: %+v", stream.Progress)
			}
			if stream.Admission.Target.Identity.Value != "download.example" || stream.Admission.Path.Type != routing.PathTypeDirect ||
				stream.Admission.ArtifactSHA256 != req.ArtifactSHA256 || stream.Admission.AdmissionStateVersion != result.SourceStateVersion ||
				stream.Admission.TargetEpoch != result.Receipts[0].AcceptedTargetEpoch || stream.Admission.TargetEpoch == 0 ||
				stream.Admission.RuleFingerprint != event.RuleFingerprint {
				t.Fatalf("borrowed or missing native source: %+v", stream.Admission)
			}
			// A new carrier and diagnostic ID still refer to the original native
			// stream. They must not become additional samples or new source owners.
			raw.ID = "replacement-monitor-id"
			reportTargetTransferFixture(t, svc, raw, true)
			again := targetTransferStream(t, svc, event)
			if !reflect.DeepEqual(stream.Progress, again.Progress) || !reflect.DeepEqual(stream.Admission, again.Admission) || svc.stateStore().versionLocked() != version {
				t.Fatal("carrier replay changed progress, custody or business generation")
			}
		})
	}
}

func TestTargetTransferKeepsIdleAndGapUnknownWithoutCountingUnobservedBytes(t *testing.T) {
	svc, req, event, raw := targetTransferFixture(t, nil)
	admitTargetTransferFixture(t, svc, req, event)
	reportTargetTransferFixture(t, svc, raw, false)
	first := raw.Transfer.Windows[0]
	idle := model.RuntimeTransferWindow{Sequence: 2, StartedUnixNS: first.ObservedUnixNS, ObservedUnixNS: first.ObservedUnixNS + 1_000_000_000,
		ElapsedNS: 1_000_000_000, DownloadStartBytes: 2_000_000, DownloadEndBytes: 2_000_000}
	raw.Transfer.Windows = append(raw.Transfer.Windows, idle)
	raw.ObservedAt = idle.ObservedUnixNS / 1_000_000_000
	reportTargetTransferFixture(t, svc, raw, false)
	gap := model.RuntimeTransferWindow{Sequence: 5, StartedUnixNS: idle.ObservedUnixNS + 2_000_000_000, ObservedUnixNS: idle.ObservedUnixNS + 3_000_000_000,
		ElapsedNS: 1_000_000_000, DownloadStartBytes: 8_000_000, DownloadEndBytes: 10_000_000, Terminal: true}
	raw.State, raw.ClosedAt, raw.ObservedAt = "closed", gap.ObservedUnixNS/1_000_000_000, gap.ObservedUnixNS/1_000_000_000
	raw.DownloadBytes, raw.Transfer.Windows = gap.DownloadEndBytes, []model.RuntimeTransferWindow{gap}
	reportTargetTransferFixture(t, svc, raw, false)
	want := targetTransferStream(t, svc, event)
	if want.Progress.Windows != 3 || want.Progress.DownloadWindows != 2 || want.Progress.IdleWindows != 1 ||
		want.Progress.DownloadBytes != 4_000_000 || want.Progress.ElapsedNS != 3_000_000_000 || want.Progress.IdleElapsedNS != 1_000_000_000 ||
		!want.Progress.MissingWindows || !want.Progress.Terminal {
		t.Fatalf("gap or pause became invented progress: %+v", want.Progress)
	}
	raw.ID = "new-id-after-close"
	reportTargetTransferFixture(t, svc, raw, true)
	if got := targetTransferStream(t, svc, event); !reflect.DeepEqual(got.Progress, want.Progress) {
		t.Fatal("terminal replay counted twice")
	}
}

func TestTargetTransferAdmissionRejectsMismatchedTargetPathAndWindowCustody(t *testing.T) {
	for name, change := range map[string]func(*model.RuntimeObservation){
		"owner": func(o *model.RuntimeObservation) {
			o.Transfer.NativeOwnerEpoch = "rm1:" + strings.Repeat("c", 32) + ":1"
		},
		"attempt":                func(o *model.RuntimeObservation) { o.Transfer.AttemptID = strings.Repeat("b", 32) + ":2" },
		"shared_ip_other_domain": func(o *model.RuntimeObservation) { o.Host = "other.example" },
		"other_ip":               func(o *model.RuntimeObservation) { o.Destination = "198.51.100.2:443" },
		"other_port":             func(o *model.RuntimeObservation) { o.Destination = "198.51.100.1:8443" },
		"group_leaf":             func(o *model.RuntimeObservation) { o.Chain = []string{"other-leaf", "DIRECT"} },
		"outbound":               func(o *model.RuntimeObservation) { o.Outbound = "AUTO" },
		"transport":              func(o *model.RuntimeObservation) { o.Network = "udp" },
		"before_dial": func(o *model.RuntimeObservation) {
			o.Transfer.Windows[0].StartedUnixNS -= 10_000_000
			o.CreatedAt = o.Transfer.Windows[0].StartedUnixNS / 1_000_000_000
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, req, event, raw := targetTransferFixture(t, nil)
			admitTargetTransferFixture(t, svc, req, event)
			change(&raw)
			reportTargetTransferFixture(t, svc, raw, false)
			if got := targetTransferStream(t, svc, event); got.Progress.Windows != 0 || got.Last != nil {
				t.Fatal("unrelated raw bytes entered target evidence")
			}
		})
	}
}

func TestTargetTransferCustodyOutlivesDiagnosticRingButExpiresOnTargetClear(t *testing.T) {
	svc, req, event, raw := targetTransferFixture(t, nil)
	admitTargetTransferFixture(t, svc, req, event)
	for batch := 0; batch < 2; batch++ {
		var events []RuntimeTargetEvent
		for i := 0; i < 140; i++ {
			copy := event
			copy.AttemptID = strings.Repeat("b", 32) + fmt.Sprintf(":%d", batch*140+i+2)
			offset := int64(batch*140+i+1) * 10_000_000
			copy.StartedUnixNS += offset
			copy.EndedUnixNS += offset
			copy.ObservedUnixNS += offset
			events = append(events, copy)
		}
		admitTargetTransferFixture(t, svc, req, events...)
	}
	store := svc.stateStore()
	for _, known := range store.state.RuntimeTargetLearning.RecentEvents {
		if known.AttemptID == event.AttemptID {
			t.Fatal("test did not evict diagnostic event")
		}
	}
	reportTargetTransferFixture(t, svc, raw, false)
	stream := targetTransferStream(t, svc, event)
	if stream.Progress.DownloadBytes != 2_000_000 {
		t.Fatal("diagnostic capacity erased independent stream admission")
	}
	_, err := svc.ClearRuntimeTargetEvidence(context.Background(), RuntimeTargetClearRequest{ProfileID: req.ProfileID, NetworkContext: req.NetworkContext,
		ExpectedConfigurationRevision: stream.Admission.Scope.ConfigurationRevision, ExpectedScopeEpoch: stream.Admission.ScopeEpoch,
		ExpectedTargetEpoch: stream.Admission.TargetEpoch, Target: stream.Admission.Target.Identity, NowUnixMS: req.NowUnixMS + 4_000})
	if err != nil {
		t.Fatal(err)
	}
	reportTargetTransferFixture(t, svc, raw, true)
	if len(store.runtimeTargetTransfers) != 0 {
		t.Fatal("clear restored old stream authority from retained raw telemetry")
	}
}

func TestTargetTransferSQLiteRestartPreservesRawHistoryWithoutRevivingCustody(t *testing.T) {
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	svc, req, event, raw := targetTransferFixture(t, store)
	admitTargetTransferFixture(t, svc, req, event)
	raw.State, raw.ClosedAt, raw.Transfer.Windows[0].Terminal = "closed", raw.ObservedAt, true
	reportTargetTransferFixture(t, svc, raw, false)
	if stream := targetTransferStream(t, svc, event); stream.Progress.Windows != 1 {
		t.Fatal("test never established custody before restart")
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	replacement := newServiceWithStore(reopened)
	defer replacement.Close()
	if len(reopened.state.Observations[req.ProfileID]) != 1 || reopened.state.Observations[req.ProfileID][0].Transfer == nil {
		t.Fatal("raw transfer history was lost")
	}
	if len(reopened.runtimeTargetTransfers) != 0 {
		t.Fatal("raw history restored execution custody")
	}
	reportTargetTransferFixture(t, replacement, raw, true)
	if len(reopened.runtimeTargetTransfers) != 0 {
		t.Fatal("new reporter promoted old persisted raw history")
	}
}

func TestTargetTransferFailedNativeCommitCannotGrantCustody(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, req, event, raw := targetTransferFixture(t, store)
	reportTargetTransferFixture(t, svc, raw, false)
	db := store.coreState.history.db
	if _, err := db.Exec(`CREATE TRIGGER deny_transfer_commit BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT, 'injected target commit failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ReportRuntimeTargetEvidence(context.Background(), RuntimeTargetReportRequest{ExpectedOwnerEpoch: event.OwnerEpoch,
		ProfileID: req.ProfileID, ArtifactSHA256: req.ArtifactSHA256, NetworkContext: req.NetworkContext,
		NowUnixMS: req.NowUnixMS + 3_000, Events: []RuntimeTargetEvent{event}})
	if err == nil || len(svc.stateStore().runtimeTargetTransfers) != 0 {
		t.Fatalf("failed target commit: err=%v streams=%d", err, len(svc.stateStore().runtimeTargetTransfers))
	}
	if _, err := db.Exec("DROP TRIGGER deny_transfer_commit"); err != nil {
		t.Fatal(err)
	}
	admitTargetTransferFixture(t, svc, req, event)
	if stream := targetTransferStream(t, svc, event); stream.Progress.Windows != 1 {
		t.Fatal("committed retry did not join retained raw window")
	}
}

func TestTargetTransferCapacityAndScopeFencesPreserveUnknown(t *testing.T) {
	svc, req, event, raw := targetTransferFixture(t, nil)
	admitTargetTransferFixture(t, svc, req, event)
	stream := targetTransferStream(t, svc, event)
	store := svc.stateStore()
	store.mu.Lock()
	for i := 1; i < maxRuntimeTargetTransferStreams; i++ {
		admission := stream.Admission
		admission.Key.attempt = fmt.Sprintf("%s:%d", strings.Repeat("d", 32), i)
		admitRuntimeTargetTransfersLocked(store, []runtimeTransferAdmission{admission}, req.NowUnixMS+3_000)
	}
	refused := stream.Admission
	refused.Key.attempt = strings.Repeat("e", 32) + ":1"
	admitRuntimeTargetTransfersLocked(store, []runtimeTransferAdmission{refused}, req.NowUnixMS+3_000)
	if len(store.runtimeTargetTransfers) != maxRuntimeTargetTransferStreams || store.runtimeTargetTransfers[refused.Key] != nil {
		t.Fatal("capacity displaced a live stream or admitted unlimited records")
	}
	store.mu.Unlock()
	reportTargetTransferFixture(t, svc, raw, false)
	if got := targetTransferStream(t, svc, event); got.Progress.Windows != 1 {
		t.Fatal("capacity pressure evicted original custody")
	}
	// Actual network-context publication fences all old records. Retained raw
	// observations cannot be relabeled with the replacement network's scope.
	req.NetworkContext.Revision++
	req.NetworkContext.AndroidNetworkGeneration++
	req.NowUnixMS += 4_000
	runtimeTargetTestBuild(t, svc, req)
	reportTargetTransferFixture(t, svc, raw, true)
	if len(store.runtimeTargetTransfers) != 0 {
		t.Fatal("network change relabeled old transfer")
	}
}

func TestTargetTransferCancelledFailedOrIncompleteWinnerIsNotAdmitted(t *testing.T) {
	for name, change := range map[string]func(*RuntimeTargetEvent){
		"failed": func(e *RuntimeTargetEvent) {
			e.DialOutcome, e.Disposition, e.FailureKind = "failed", "failed", "connection_refused"
		},
		"cancelled":          func(e *RuntimeTargetEvent) { e.ContextState = "cancelled" },
		"closed_loser":       func(e *RuntimeTargetEvent) { e.Disposition = "late_closed"; e.ConnectionCloseRequested = true },
		"missing_leaf":       func(e *RuntimeTargetEvent) { e.ActualAdapter = "" },
		"chain_disagreement": func(e *RuntimeTargetEvent) { e.AdapterChain = []string{"other"} },
	} {
		t.Run(name, func(t *testing.T) {
			svc, req, event, raw := targetTransferFixture(t, nil)
			change(&event)
			admitTargetTransferFixture(t, svc, req, event)
			reportTargetTransferFixture(t, svc, raw, false)
			if len(svc.stateStore().runtimeTargetTransfers) != 0 {
				t.Fatal("non-winning or incomplete native fact granted transfer custody")
			}
		})
	}
}
