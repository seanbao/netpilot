package appservice

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRuntimeNoReplyClearsOnReplyOrCleanShutdown(t *testing.T) {
	for _, reason := range []string{"active_without_downstream_traffic", "closed_without_downstream_traffic",
		"closed without downstream traffic", "sustained_without_downstream_traffic"} {
		t.Run(reason, func(t *testing.T) {
			before := model.RuntimeObservation{ID: "conn-1", State: "active", UploadBytes: 392, ObservedAt: 100, Suspect: true, Reason: reason}
			for _, state := range []string{"active", "closed"} {
				after := before
				after.State, after.ObservedAt, after.DownloadBytes = state, 101, 1600
				for _, hasPrevious := range []bool{true, false} {
					got, ok := normalizeRuntimeObservation(after, before, hasPrevious, "test-profile", 101)
					if !ok || got.Suspect || got.Reason != "" {
						t.Fatal("reply kept stale warning", got, ok)
					}
				}
				after.Suspect, after.Reason = false, ""
				if got := mergeRuntimeObservation(before, after); got.Suspect || got.Reason != "" {
					t.Fatal("reply inherited warning", got)
				}
				after.DownloadBytes = 0
				got := mergeRuntimeObservation(before, after)
				if got.Suspect != (state == "active") || got.Suspect != (got.Reason == reason) {
					t.Fatal("unexpected clean shutdown or ongoing state", got)
				}
			}
			for _, strong := range []string{"connection_reset", "zero_download_stall_fallback_recorded"} {
				failed := before
				failed.Reason = strong
				after := mergeRuntimeObservation(failed, before)
				after = mergeRuntimeObservation(after, model.RuntimeObservation{State: "closed", DownloadBytes: 1600})
				if !after.Suspect || after.Reason != strong {
					t.Fatal("independent failure lost", after)
				}
			}
		})
	}
}

func TestRuntimeObservationsUpsertConnectionLifecycle(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	for _, observation := range []model.RuntimeObservation{
		{
			ID:          "conn-1",
			State:       "new",
			Network:     "TCP",
			Host:        "www.google.com",
			Destination: "142.250.72.4:443",
			CreatedAt:   100,
			ObservedAt:  100,
		},
		{
			ID:            "conn-1",
			State:         "active",
			Host:          "www.google.com",
			Destination:   "142.250.72.4:443",
			Outbound:      "Proxy",
			UploadBytes:   512,
			DownloadBytes: 0,
			ObservedAt:    101,
		},
		{
			ID:            "conn-1",
			State:         "closed",
			Host:          "www.google.com",
			Destination:   "142.250.72.4:443",
			Outbound:      "Proxy",
			UploadBytes:   1024,
			DownloadBytes: 0,
			ObservedAt:    102,
			ClosedAt:      102,
			Suspect:       true,
			Reason:        "closed without downstream traffic",
		},
	} {
		if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
			ProfileID:    profile.ID,
			Observations: []model.RuntimeObservation{observation},
		}); err != nil {
			t.Fatalf("report observation %s: %v", observation.State, err)
		}
	}
	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	if len(config.Observations) != 1 {
		t.Fatalf("observations = %#v, want one merged connection", config.Observations)
	}
	got := config.Observations[0]
	if got.State != "closed" || !got.Suspect || got.Reason != "closed without downstream traffic" {
		t.Fatalf("merged observation status mismatch: %#v", got)
	}
	if got.CreatedAt != 100 || got.ObservedAt != 102 || got.ClosedAt != 102 {
		t.Fatalf("merged observation times mismatch: %#v", got)
	}
	if got.Outbound != "Proxy" || got.UploadBytes != 1024 || got.DownloadBytes != 0 {
		t.Fatalf("merged observation traffic mismatch: %#v", got)
	}
	if got.Network != "tcp" {
		t.Fatalf("merged observation network = %q, want tcp", got.Network)
	}
}

func TestObservationReportKeepsSameIDDifferentProducerHistory(t *testing.T) {
	svc := New()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	request := withRuntimeObservationReportProvenanceForTest(svc, model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID, ReceiptOnly: true,
		Observations: []model.RuntimeObservation{{
			ID: "shared", State: "closed", CreatedAt: 100, ClosedAt: 101, Suspect: true,
		}},
	})
	report := func() {
		t.Helper()
		result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), request)
		if err != nil || result.AcceptedCount != 1 {
			t.Fatalf("report: %+v, %v", result, err)
		}
	}
	request.Observations[0].Host = "first.example"
	report()
	request.Provenance.Producer.Generation++
	request.Observations[0].Host = "second.example"
	report()

	// The delayed update must recover the first producer's host from history
	// after its process-local flow has expired.
	store := svc.stateStore()
	store.mu.Lock()
	delete(store.liveObservations, profile.ID)
	store.mu.Unlock()
	request.Provenance.Producer.Generation--
	request.Observations[0].Host = ""
	request.Observations[0].UploadBytes = 10
	report()

	store.mu.Lock()
	defer store.mu.Unlock()
	rows := store.state.Observations[profile.ID]
	if len(rows) != 2 || rows[0].Host != "second.example" || rows[0].UploadBytes != 0 ||
		rows[1].Host != "first.example" || rows[1].UploadBytes != 10 {
		t.Fatalf("cross-producer history changed: %+v", rows)
	}
}

func TestLiveConnectionLifecycleIsVisibleWithoutBecomingErrorLevelHistory(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	before, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config before live report: %v", err)
	}
	observedAt := time.Now().Unix()

	active, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:          "live-success",
			State:       "active",
			Host:        "live.example",
			Destination: "203.0.113.1:443",
			ObservedAt:  observedAt,
		}},
	})
	if err != nil {
		t.Fatalf("report active connection: %v", err)
	}
	if got := observationHosts(active.Observations); !reflect.DeepEqual(got, []string{"live.example"}) {
		t.Fatalf("active observations = %#v, want live connection", got)
	}
	if active.StateVersion != before.StateVersion {
		t.Fatalf("live connection advanced durable state %#v -> %#v", before.StateVersion, active.StateVersion)
	}

	closed, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:            "live-success",
			State:         "closed",
			Host:          "live.example",
			Destination:   "203.0.113.1:443",
			DownloadBytes: 1024,
			ObservedAt:    observedAt + 1,
			ClosedAt:      observedAt + 1,
		}},
	})
	if err != nil {
		t.Fatalf("report successful close: %v", err)
	}
	if got := observationHosts(closed.Observations); !reflect.DeepEqual(got, []string{"live.example"}) ||
		closed.Observations[0].State != "closed" {
		t.Fatalf("recent successful close missing from process-local view: %#v", closed.Observations)
	}
	if closed.StateVersion != before.StateVersion {
		t.Fatalf("discarded close advanced durable state %#v -> %#v", before.StateVersion, closed.StateVersion)
	}
	store := svc.stateStore()
	store.mu.Lock()
	durableCount := len(store.state.Observations[profile.ID])
	liveCount := len(store.liveObservations[profile.ID])
	store.mu.Unlock()
	if durableCount != 0 || liveCount != 1 {
		t.Fatalf("closed lifecycle leaked state: durable=%d live=%d", durableCount, liveCount)
	}
	after, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("query after successful close: %v", err)
	}
	if got := observationHosts(after.Observations); !reflect.DeepEqual(got, []string{"live.example"}) {
		t.Fatalf("short connection disappeared before the next query: %#v", got)
	}
}

func TestStandaloneClosedObservationUsesLiveWindowAndLogPolicy(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	before, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatalf("runtime config before standalone close: %v", err)
	}
	now := time.Now().Unix()
	normal := model.RuntimeObservation{
		ID:            "coalesced-normal-close",
		State:         "closed",
		Host:          "normal.example",
		UploadBytes:   1024,
		DownloadBytes: 0,
		ObservedAt:    now,
		ClosedAt:      now,
	}
	result, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Observations: []model.RuntimeObservation{normal},
	})
	if err != nil {
		t.Fatalf("report standalone normal close: %v", err)
	}
	if result.AcceptedCount != 1 || result.DuplicateCount != 0 ||
		result.RuntimeConfig.StateVersion != before.StateVersion ||
		!runtimeConfigHasObservation(result.RuntimeConfig, normal.ID) {
		t.Fatalf("standalone normal close result = %#v", result)
	}
	store := svc.stateStore()
	store.mu.Lock()
	durableCount := len(store.state.Observations[profileID])
	liveCount := len(store.liveObservations[profileID])
	store.mu.Unlock()
	if durableCount != 0 || liveCount != 1 {
		t.Fatalf("standalone normal close storage = durable %d live %d, want 0/1", durableCount, liveCount)
	}

	suspect := model.RuntimeObservation{
		ID:         "coalesced-suspect-close",
		State:      "closed",
		Host:       "suspect.example",
		ObservedAt: now + 1,
		ClosedAt:   now + 1,
		Suspect:    true,
		Reason:     "connection failed",
	}
	result, err = reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Observations: []model.RuntimeObservation{suspect},
	})
	if err != nil {
		t.Fatalf("report standalone suspect close: %v", err)
	}
	if result.AcceptedCount != 1 || result.RuntimeConfig.StateVersion.Generation <= before.StateVersion.Generation {
		t.Fatalf("standalone suspect close result = %#v, want durable generation advance", result)
	}
	store.mu.Lock()
	durableHosts := observationHosts(store.state.Observations[profileID])
	store.mu.Unlock()
	if !reflect.DeepEqual(durableHosts, []string{"suspect.example"}) {
		t.Fatalf("standalone suspect durable observations = %#v", durableHosts)
	}
}

func TestRuntimeObservationReportDetachesCallerChains(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	request := model.ReportRuntimeObservationRequest{
		ProfileID: profileID,
		Observations: []model.RuntimeObservation{
			{
				ID:         "chain-live",
				State:      "active",
				Chain:      []string{"live-proxy"},
				ObservedAt: 100,
			},
			{
				ID:            "chain-history",
				State:         "closed",
				Chain:         []string{"history-proxy"},
				UploadBytes:   1,
				DownloadBytes: 0,
				ObservedAt:    101,
				ClosedAt:      101,
			},
		},
	}
	if _, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), request); err != nil {
		t.Fatalf("report observations with caller-owned chains: %v", err)
	}
	request.Observations[0].Chain[0] = "mutated-live"
	request.Observations[1].Chain[0] = "mutated-history"

	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatalf("query observations after caller mutation: %v", err)
	}
	chains := make(map[string][]string, len(config.Observations))
	for _, observation := range config.Observations {
		chains[observation.ID] = observation.Chain
	}
	if !reflect.DeepEqual(chains["chain-live"], []string{"live-proxy"}) ||
		!reflect.DeepEqual(chains["chain-history"], []string{"history-proxy"}) {
		t.Fatalf("caller mutation reached Core observation state: %#v", chains)
	}
}

func TestRuntimeObservationLifecycleRejectsRegressions(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	active := model.RuntimeObservation{
		ID:            "monotonic-lifecycle",
		State:         "active",
		Network:       "tcp",
		Host:          "monotonic.example",
		UploadBytes:   10,
		DownloadBytes: 20,
		CreatedAt:     100,
		ObservedAt:    100,
	}
	first, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Observations: []model.RuntimeObservation{active},
	})
	if err != nil || first.AcceptedCount != 1 {
		t.Fatalf("report initial active observation = %#v error %v", first, err)
	}

	regressions := []model.RuntimeObservation{
		{ID: active.ID, State: "active", Host: active.Host, UploadBytes: 10, DownloadBytes: 20, ObservedAt: 99},
		{ID: active.ID, State: "active", Host: active.Host, UploadBytes: 9, DownloadBytes: 20, ObservedAt: 101},
		{ID: active.ID, State: "active", Host: active.Host, UploadBytes: 10, DownloadBytes: 19, ObservedAt: 101},
		{ID: active.ID, State: "new", Host: active.Host, UploadBytes: 10, DownloadBytes: 20, ObservedAt: 101},
		{ID: active.ID, State: "active", Host: active.Host, UploadBytes: 10, DownloadBytes: 20, CreatedAt: 101, ObservedAt: 101},
		{ID: active.ID, State: "active", Network: "udp", Host: active.Host, UploadBytes: 10, DownloadBytes: 20, ObservedAt: 101},
	}
	for index, regression := range regressions {
		result, reportErr := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
			ProfileID:    profileID,
			Observations: []model.RuntimeObservation{regression},
		})
		if reportErr != nil || result.AcceptedCount != 0 || result.IgnoredCount != 1 || result.DuplicateCount != 0 {
			t.Fatalf("regression %d result = %#v error %v", index, result, reportErr)
		}
		got := result.RuntimeConfig.Observations[0]
		if got.State != "active" || got.ObservedAt != active.ObservedAt ||
			got.Network != active.Network || got.UploadBytes != active.UploadBytes || got.DownloadBytes != active.DownloadBytes {
			t.Fatalf("regression %d changed active observation: %#v", index, got)
		}
	}

	closed := active
	closed.State = "closed"
	closed.UploadBytes = 11
	closed.DownloadBytes = 21
	closed.ObservedAt = 102
	closed.ClosedAt = 102
	closedResult, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Observations: []model.RuntimeObservation{closed},
	})
	if err != nil || closedResult.AcceptedCount != 1 || closedResult.RuntimeConfig.Observations[0].State != "closed" {
		t.Fatalf("report closed transition = %#v error %v", closedResult, err)
	}
	closedAtRegression := closed
	closedAtRegression.ObservedAt = 103
	closedAtRegression.ClosedAt = 101
	result, reportErr := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Observations: []model.RuntimeObservation{closedAtRegression},
	})
	if reportErr != nil || result.AcceptedCount != 0 || result.IgnoredCount != 1 {
		t.Fatalf("closed timestamp regression = %#v error %v", result, reportErr)
	}
	for _, state := range []string{"active", "new"} {
		stale := closed
		stale.State = state
		stale.UploadBytes++
		stale.DownloadBytes++
		stale.ObservedAt++
		stale.ClosedAt = 0
		result, reportErr := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
			ProfileID:    profileID,
			Observations: []model.RuntimeObservation{stale},
		})
		if reportErr != nil || result.AcceptedCount != 0 || result.IgnoredCount != 1 ||
			len(result.RuntimeConfig.Observations) != 1 || result.RuntimeConfig.Observations[0].State != "closed" {
			t.Fatalf("post-close %s replay = %#v error %v", state, result, reportErr)
		}
	}
}

func TestDuplicateRuntimeObservationsDoNotExtendReceiveTTL(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	provenance := runtimeEvidenceProvenanceForAppserviceTest(
		svc,
		profileID,
		model.RuntimeEvidenceProducerConnectionMonitor,
	)
	active := model.RuntimeObservation{
		ID:            "duplicate-receive-ttl",
		State:         "active",
		Host:          "duplicate.example",
		Chain:         []string{"DIRECT"},
		UploadBytes:   10,
		DownloadBytes: 20,
		CreatedAt:     100,
		ObservedAt:    101,
	}
	if _, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Provenance:   provenance,
		Observations: []model.RuntimeObservation{active},
	}); err != nil {
		t.Fatalf("report initial active observation: %v", err)
	}

	store := svc.stateStore()
	liveKey := runtimeEvidenceIdentityKey(provenance, active.ID)
	activeSeenAt := time.Now().Unix() - 30
	store.mu.Lock()
	entry := store.liveObservations[profileID][liveKey]
	entry.seenAt = activeSeenAt
	store.liveObservations[profileID][liveKey] = entry
	store.mu.Unlock()
	duplicate, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Provenance:   provenance,
		Observations: []model.RuntimeObservation{active},
	})
	if err != nil || duplicate.DuplicateCount != 1 || duplicate.AcceptedCount != 0 {
		t.Fatalf("duplicate active observation = %#v error %v", duplicate, err)
	}
	store.mu.Lock()
	gotActiveSeenAt := store.liveObservations[profileID][liveKey].seenAt
	store.mu.Unlock()
	if gotActiveSeenAt != activeSeenAt {
		t.Fatalf("duplicate active refreshed seenAt from %d to %d", activeSeenAt, gotActiveSeenAt)
	}

	closed := active
	closed.State = "closed"
	closed.ObservedAt = 102
	closed.ClosedAt = 102
	if _, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Provenance:   provenance,
		Observations: []model.RuntimeObservation{closed},
	}); err != nil {
		t.Fatalf("report closed transition: %v", err)
	}
	closedSeenAt := time.Now().Unix() - 30
	store.mu.Lock()
	entry = store.liveObservations[profileID][liveKey]
	entry.seenAt = closedSeenAt
	store.liveObservations[profileID][liveKey] = entry
	store.mu.Unlock()
	duplicate, err = reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Provenance:   provenance,
		Observations: []model.RuntimeObservation{closed},
	})
	if err != nil || duplicate.DuplicateCount != 1 || duplicate.AcceptedCount != 0 {
		t.Fatalf("duplicate closed observation = %#v error %v", duplicate, err)
	}
	store.mu.Lock()
	gotClosedSeenAt := store.liveObservations[profileID][liveKey].seenAt
	window := maps.Clone(store.liveObservations[profileID])
	store.mu.Unlock()
	if gotClosedSeenAt != closedSeenAt {
		t.Fatalf("duplicate closed refreshed seenAt from %d to %d", closedSeenAt, gotClosedSeenAt)
	}
	if compacted := compactLiveRuntimeObservations(window, closedSeenAt+liveRuntimeObservationTTLSeconds+1); len(compacted) != 0 {
		t.Fatalf("duplicate close extended receive TTL: %#v", compacted)
	}
}

func TestProcessLocalRuntimeObservationWindowIsBoundedAndExpires(t *testing.T) {
	now := time.Now().Unix()
	live := make(map[string]processRuntimeObservation)
	for index := 0; index < maxLiveRuntimeObservations+10; index++ {
		id := fmt.Sprintf("live-%03d", index)
		live[id] = processRuntimeObservation{
			observation: model.RuntimeObservation{
				ID:         id,
				State:      "active",
				ObservedAt: now + int64(index),
			},
			seenAt: now + int64(index),
		}
	}
	live["expired"] = processRuntimeObservation{
		observation: model.RuntimeObservation{
			ID:         "expired",
			State:      "closed",
			ObservedAt: now,
		},
		seenAt: now - liveRuntimeObservationTTLSeconds - 1,
	}

	compacted := compactLiveRuntimeObservations(live, now)
	if len(compacted) != maxLiveRuntimeObservations {
		t.Fatalf("compacted live observations = %d, want %d", len(compacted), maxLiveRuntimeObservations)
	}
	if _, exists := compacted["expired"]; exists {
		t.Fatal("expired process-local observation was retained")
	}
	if _, exists := compacted["live-000"]; exists {
		t.Fatal("oldest process-local observation survived the capacity bound")
	}
}

func TestProcessLocalRuntimeObservationCapacityUsesReceiveOrder(t *testing.T) {
	now := time.Now().Unix()
	live := make(map[string]processRuntimeObservation, maxLiveRuntimeObservations+1)
	live["old-arrival-new-payload"] = processRuntimeObservation{
		observation: model.RuntimeObservation{
			ID:         "old-arrival-new-payload",
			ObservedAt: now + 100_000,
		},
		seenAt: now,
	}
	live["new-arrival-old-payload"] = processRuntimeObservation{
		observation: model.RuntimeObservation{
			ID:         "new-arrival-old-payload",
			ObservedAt: now - 100_000,
		},
		seenAt: now + 1,
	}
	for index := 0; index < maxLiveRuntimeObservations-1; index++ {
		id := fmt.Sprintf("receive-order-%03d", index)
		live[id] = processRuntimeObservation{
			observation: model.RuntimeObservation{ID: id, ObservedAt: now + int64(index)},
			seenAt:      now + int64(index) + 2,
		}
	}

	compacted := compactLiveRuntimeObservations(live, now)
	if _, exists := compacted["old-arrival-new-payload"]; exists {
		t.Fatal("oldest received observation survived because its payload time was newer")
	}
	if _, exists := compacted["new-arrival-old-payload"]; !exists {
		t.Fatal("newer received observation was evicted because its payload time was older")
	}

	tied := make(map[string]processRuntimeObservation, maxLiveRuntimeObservations+1)
	for index := 0; index <= maxLiveRuntimeObservations; index++ {
		id := fmt.Sprintf("tie-%03d", index)
		tied[id] = processRuntimeObservation{
			observation: model.RuntimeObservation{ID: id},
			seenAt:      now,
		}
	}
	compacted = compactLiveRuntimeObservations(tied, now)
	if _, exists := compacted["tie-000"]; exists {
		t.Fatal("capacity tie-break did not evict the lexically first identity")
	}
}

func TestRuntimeReportsPersistWithDebouncedStateWrites(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	statePath := filepath.Join(dataDir, "netpilot-state.json")
	before, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read initial state: %v", err)
	}
	beforeHistory, beforeHistoryVersion, err := store.runtimeHistory.Load(store.runtimeHistoryRef)
	if err != nil {
		t.Fatalf("load initial runtime history: %v", err)
	}

	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{
			{ID: "runtime-debounce-1", State: "closed", Host: "debounce.example", DownloadBytes: 1, ClosedAt: 101},
		},
	}); err != nil {
		t.Fatalf("report runtime observation: %v", err)
	}
	immediate, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read immediate state: %v", err)
	}
	if string(immediate) != string(before) {
		t.Fatalf("runtime report wrote state immediately; want debounced write")
	}
	immediateHistory, immediateHistoryVersion, err := store.runtimeHistory.Load(store.runtimeHistoryRef)
	if err != nil {
		t.Fatalf("load immediate runtime history: %v", err)
	}
	if !reflect.DeepEqual(immediateHistory, beforeHistory) || immediateHistoryVersion != beforeHistoryVersion {
		t.Fatalf("runtime report wrote SQLite history immediately")
	}

	deadline := time.Now().Add(runtimeSaveMinInterval + time.Second)
	for {
		afterHistory, _, err := store.runtimeHistory.Load(store.runtimeHistoryRef)
		if err != nil {
			t.Fatalf("load debounced runtime history: %v", err)
		}
		if profileHistory, exists := afterHistory.Profiles[profile.ID]; exists &&
			reflect.DeepEqual(observationHosts(profileHistory.Observations), []string{"debounce.example"}) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("debounced runtime state was not persisted before deadline")
		}
		time.Sleep(25 * time.Millisecond)
	}
	after, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state after debounced runtime write: %v", err)
	}
	if string(after) != string(before) {
		t.Fatalf("pure runtime history rewrite changed the business JSON snapshot")
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload file store: %v", err)
	}
	if got := observationHosts(reloaded.state.Observations[profile.ID]); !reflect.DeepEqual(got, []string{"debounce.example"}) {
		t.Fatalf("persisted observations = %#v, want debounced entry", got)
	}
}

func TestMetricSamplesKeepExplicitProbeFailures(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	reportAt := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
	evidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-reporting-171", MatchKind: "DOMAIN",
				MatchValue:    "timeout.example",
				Path:          model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Success:       false,
				FailureReason: "timeout",
			},
		},
	}, reportAt)
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	config := evidence.RuntimeConfig
	if len(config.MetricSamples) != 1 {
		t.Fatalf("metric samples = %#v, want explicit timeout failure kept", config.MetricSamples)
	}
	if config.MetricSamples[0].FailureReason != "timeout" {
		t.Fatalf("failure reason = %q, want timeout", config.MetricSamples[0].FailureReason)
	}
}

func TestMetricDecisionCacheRetirementForcesDurableRuntimeBarrier(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "decision-barrier.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	before := upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	// An old runtime cache is a historical fixture. A new diagnostic report
	// cannot relearn it; retiring that derived cache must still force the normal
	// durable barrier without inventing executable-route-change evidence.
	before = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "durable-decision.example", SelectedPath: model.PathRef{Type: "direct"}},
	)

	reportAt := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
	evidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{{ID: "test-metric-runtime-reporting-218", MatchKind: "DOMAIN",
			MatchValue: "durable-decision.example",
			Path:       model.PathRef{Type: "proxy_group", Name: "AUTO"},
			Success:    true,
			LatencyMS:  7,
		}},
	}, reportAt)
	if err != nil {
		t.Fatalf("report metric sample: %v", err)
	}
	config := evidence.RuntimeConfig
	if evidence.ExecutableRouteChanged || evidence.CommittedStateVersion != config.StateVersion ||
		evidence.CommittedUnixSeconds != 0 {
		t.Fatalf("reported durable evidence = %#v, config version %#v", evidence, config.StateVersion)
	}
	if config.StateVersion.Lineage != before.StateVersion.Lineage ||
		config.StateVersion.Generation <= before.StateVersion.Generation {
		t.Fatalf(
			"reported decision StateVersion = %#v, want newer than %#v",
			config.StateVersion,
			before.StateVersion,
		)
	}
	if len(config.DecisionCache) != 0 || evidence.NextDecisionExpiryUnixSeconds != 0 || evidence.AcceptedCount != 1 {
		t.Fatalf("diagnostic report lost receipt or learned a new cache instead of retiring historical cache: %#v", evidence)
	}

	store.mu.Lock()
	pending := store.runtimeSavePending
	baseline := store.runtimeSaveBaseline
	store.mu.Unlock()
	if pending || baseline != nil {
		t.Fatalf(
			"decision-changing metric report left a deferred runtime batch: pending=%t baseline=%v",
			pending,
			baseline != nil,
		)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload file store: %v", err)
	}
	reloadedService := newServiceWithStore(reloaded)
	persisted, err := reloadedService.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: profile.ID},
	)
	if err != nil {
		t.Fatalf("read persisted runtime config: %v", err)
	}
	if persisted.StateVersion != config.StateVersion {
		t.Fatalf(
			"persisted StateVersion = %#v, want reported %#v",
			persisted.StateVersion,
			config.StateVersion,
		)
	}
	if len(persisted.DecisionCache) != 0 || len(persisted.MetricSamples) != 1 || persisted.MetricSamples[0].ID != "test-metric-runtime-reporting-218" {
		t.Fatalf("durable retirement did not preserve the diagnostic receipt: %#v", persisted)
	}
}

func TestMetricSampleWithoutRouteChangeKeepsDeferredBatching(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "metric-batching.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	firstReportAt := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
	firstEvidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{{ID: "test-metric-runtime-reporting-319", MatchKind: "DOMAIN",
			MatchValue: "stable-route.example",
			Path:       model.PathRef{Type: "proxy_group", Name: "AUTO"},
			Success:    true,
			LatencyMS:  7,
		}},
	}, firstReportAt)
	if err != nil {
		t.Fatalf("seed decision cache: %v", err)
	}
	if firstEvidence.ExecutableRouteChanged || firstEvidence.CommittedUnixSeconds != 0 {
		t.Fatalf("initial cache projection invented executable change: %#v", firstEvidence)
	}
	secondEvidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{{ID: "test-metric-runtime-reporting-335", MatchKind: "DOMAIN",
			MatchValue: "stable-route.example",
			Path:       model.PathRef{Type: "proxy_group", Name: "AUTO"},
			Success:    true,
			LatencyMS:  8,
		}},
	}, firstReportAt.Add(time.Second))
	if err != nil {
		t.Fatalf("report same-route metric sample: %v", err)
	}
	first := firstEvidence.RuntimeConfig
	second := secondEvidence.RuntimeConfig
	if secondEvidence.ExecutableRouteChanged {
		t.Fatalf("same-route report claimed executable change: %#v", secondEvidence)
	}
	if secondEvidence.CommittedUnixSeconds != 0 {
		t.Fatalf("same-route report invented a durable transition time: %#v", secondEvidence)
	}
	if secondEvidence.CommittedStateVersion != second.StateVersion {
		t.Fatalf("same-route committed evidence = %#v, config = %#v", secondEvidence, second.StateVersion)
	}
	if second.StateVersion != first.StateVersion {
		t.Fatalf(
			"same-route report exposed deferred StateVersion %#v, want committed %#v",
			second.StateVersion,
			first.StateVersion,
		)
	}
	store.mu.Lock()
	pending := store.runtimeSavePending
	baseline := store.runtimeSaveBaseline
	store.mu.Unlock()
	if !pending || baseline == nil {
		t.Fatalf(
			"same-route metric report bypassed batching: pending=%t baseline=%v",
			pending,
			baseline != nil,
		)
	}
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatalf("flush same-route metric batch: %v", err)
	}
}

func TestMetricReportEvidenceUsesExactLinearizationSnapshot(t *testing.T) {
	type reportOutcome struct {
		evidence *model.ReportMetricSamplesResult
		err      error
	}
	waitForCapture := func(t *testing.T, captured <-chan struct{}) {
		t.Helper()
		select {
		case <-captured:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for report snapshot capture")
		}
	}
	closeRelease := func(release chan struct{}) {
		select {
		case <-release:
		default:
			close(release)
		}
	}

	t.Run("no-route pending batch exposes committed baseline", func(t *testing.T) {
		store, err := newFileStore(t.TempDir())
		if err != nil {
			t.Fatalf("new file store: %v", err)
		}
		svc := newServiceWithStore(store)
		profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
		upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
			Enabled:  true,
			LogLevel: "info",
		})
		reportAt := time.Unix(4_000_000_000, 0)
		first, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
			ProfileID: profile.ID,
			Samples: []model.MetricSample{{ID: "test-metric-runtime-reporting-415", MatchKind: "DOMAIN",
				MatchValue: "linearized-pending.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  10,
			}},
		}, reportAt)
		if err != nil || first.ExecutableRouteChanged || first.CommittedUnixSeconds != 0 {
			t.Fatalf("seed route evidence = %#v error %v", first, err)
		}
		// A ManualProbe diagnostic does not learn a cache or force a barrier.
		// Flush its actual deferred batch to establish the one-receipt committed
		// baseline this concurrency test needs before the second pending report.
		if err := svc.Flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		baseline, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
		if err != nil || baseline.MetricSampleTotal != 1 || len(baseline.DecisionCache) != 0 {
			t.Fatalf("first diagnostic did not form the committed baseline: %#v %v", baseline, err)
		}

		captured := make(chan struct{})
		release := make(chan struct{})
		defer closeRelease(release)
		outcome := make(chan reportOutcome, 1)
		go func() {
			evidence, reportErr := reportMetricSamplesWithEvidenceAtHookForTest(svc,
				context.Background(),
				model.ReportMetricSampleRequest{
					ProfileID: profile.ID,
					Samples: []model.MetricSample{{ID: "test-metric-runtime-reporting-436", MatchKind: "DOMAIN",
						MatchValue: "linearized-pending.example",
						Path:       model.PathRef{Type: "direct"},
						Success:    true,
						LatencyMS:  11,
					}},
				},
				reportAt.Add(time.Second),
				func() {
					close(captured)
					<-release
				},
			)
			outcome <- reportOutcome{evidence: evidence, err: reportErr}
		}()
		waitForCapture(t, captured)
		if err := svc.Flush(context.Background()); err != nil {
			t.Fatalf("flush later pending generation: %v", err)
		}
		later, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
		if err != nil {
			t.Fatalf("read later generation: %v", err)
		}
		closeRelease(release)
		got := <-outcome
		if got.err != nil {
			t.Fatalf("same-route report: %v", got.err)
		}
		if got.evidence.ExecutableRouteChanged ||
			got.evidence.CommittedStateVersion != baseline.StateVersion ||
			got.evidence.RuntimeConfig.StateVersion != baseline.StateVersion ||
			got.evidence.RuntimeConfig.MetricSampleTotal != 1 {
			t.Fatalf("pending report stole later snapshot: %#v", got.evidence)
		}
		if later.StateVersion.Generation <= got.evidence.CommittedStateVersion.Generation ||
			later.MetricSampleTotal != 2 {
			t.Fatalf("later committed generation = %#v", later)
		}
	})

	t.Run("immediate diagnostic commit does not steal later mutation", func(t *testing.T) {
		svc := New()
		profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
		upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
			Enabled:  true,
			LogLevel: "info",
		})
		reportAt := time.Unix(4_000_000_100, 0)
		captured := make(chan struct{})
		release := make(chan struct{})
		defer closeRelease(release)
		outcome := make(chan reportOutcome, 1)
		go func() {
			evidence, reportErr := reportMetricSamplesWithEvidenceAtHookForTest(svc,
				context.Background(),
				model.ReportMetricSampleRequest{
					ProfileID: profile.ID,
					Samples: []model.MetricSample{{ID: "test-metric-runtime-reporting-494", MatchKind: "DOMAIN",
						MatchValue: "linearized-route-change.example",
						Path:       model.PathRef{Type: "direct"},
						Success:    true,
						LatencyMS:  7,
					}},
				},
				reportAt,
				func() {
					close(captured)
					<-release
				},
			)
			outcome <- reportOutcome{evidence: evidence, err: reportErr}
		}()
		waitForCapture(t, captured)
		if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
			ProfileID:  profile.ID,
			SourceName: "after-linearization.yaml",
		}); err != nil {
			t.Fatalf("commit later rename: %v", err)
		}
		later, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
		if err != nil {
			t.Fatalf("read renamed generation: %v", err)
		}
		closeRelease(release)
		got := <-outcome
		if got.err != nil {
			t.Fatalf("route-change report: %v", got.err)
		}
		if got.evidence.ExecutableRouteChanged ||
			got.evidence.CommittedUnixSeconds != 0 ||
			got.evidence.CommittedStateVersion != got.evidence.RuntimeConfig.StateVersion ||
			got.evidence.RuntimeConfig.Profile.SourceName == "after-linearization.yaml" {
			t.Fatalf("route-change report stole later snapshot: %#v", got.evidence)
		}
		if later.StateVersion.Generation <= got.evidence.CommittedStateVersion.Generation ||
			later.Profile.SourceName != "after-linearization.yaml" {
			t.Fatalf("later renamed generation = %#v", later)
		}
	})
}

func TestMetricReportRequiresExpiryReconciliationBeforeLearning(t *testing.T) {
	svc := New()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	reportAt := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
	store := svc.stateStore()
	seedExpiryStateForTest(t, store, profile.ID, reportAt.Unix())
	beforeState := stateSnapshotForTest(store)
	beforeVersion := stateVersionForExpiryTest(store)

	evidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{{ID: "test-metric-runtime-reporting-550", MatchKind: "DOMAIN",
			MatchValue: "new.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
		}},
	}, reportAt)
	if evidence != nil || !errors.Is(err, ErrDecisionCacheExpiryReconciliationRequired) {
		t.Fatalf("report with expired cache = evidence %#v error %v", evidence, err)
	}
	assertStoreStateForTest(t, store, beforeState)
	if got := stateVersionForExpiryTest(store); got != beforeVersion {
		t.Fatalf("rejected report StateVersion = %#v, want %#v", got, beforeVersion)
	}
}

func TestMetricSamplesRejectInvalidOrUnknownPaths(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-reporting-586", MatchKind: "DOMAIN",
				MatchValue: "bad-empty-path.example",
				Success:    true,
				LatencyMS:  1,
			},
			{ID: "test-metric-runtime-reporting-592", MatchKind: "DOMAIN",
				MatchValue: "bad-unknown-path.example",
				Path:       model.PathRef{Type: "proxy_group", Name: "MISSING"},
				Success:    true,
				LatencyMS:  1,
			},
			{ID: "test-metric-runtime-reporting-599", MatchKind: "DOMAIN",
				Path:      model.PathRef{Type: "direct"},
				Success:   true,
				LatencyMS: 1,
			},
			{ID: "test-metric-runtime-reporting-605", MatchKind: "DOMAIN",
				MatchValue: "valid.example",
				Path:       model.PathRef{Type: "group", Name: "AUTO"},
				Success:    true,
				LatencyMS:  8,
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	if len(config.MetricSamples) != 1 {
		t.Fatalf("metric samples = %#v, want only valid known path sample", config.MetricSamples)
	}
	sample := config.MetricSamples[0]
	if sample.MatchValue != "valid.example" {
		t.Fatalf("sample match value = %q, want valid.example", sample.MatchValue)
	}
	if sample.Path.Type != "proxy_group" || sample.Path.Name != "AUTO" {
		t.Fatalf("sample path = %#v, want normalized proxy_group AUTO", sample.Path)
	}
	if len(config.DecisionCache) != 0 {
		t.Fatalf("valid endpoint diagnostic gained production cache authority: %#v", config.DecisionCache)
	}
}
