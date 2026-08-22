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
	"github.com/seanbao/netpilot/internal/routing"
)

// These are public current-scope Core capability equivalents. Trusted test
// ports authenticate their own fixtures; they do not establish native DNS,
// fake-pool, socket, installed-holder or Android product acceptance.
func temporaryScopedCurrentRequest(svc *Service, req RuntimeTemporaryTargetRouteContextRequest) RuntimeTemporaryTargetRouteContextRequest {
	r := *req.Scoped
	r.ExpectedStateVersion = svc.stateStore().versionLocked()
	req.Scoped = &r
	return req
}

func temporaryScopedCopyPort(port *temporaryScopedTestPort) *temporaryScopedTestPort {
	p := *port
	p.facts = cloneRuntimeTemporaryTargetScopedContext(RuntimeTemporaryTargetScopedContext{Source: port.facts}).Source
	p.onCurrent, p.onPrepare = nil, nil
	return &p
}

func temporaryScopedRevoke(t *testing.T, svc *Service, req RuntimeTemporaryTargetRouteContextRequest, r RuntimeTemporaryTargetRouteMutationResult, nonce int) *CoreMutationOutcome {
	t.Helper()
	command := mutationRequestForTest(t, time.Now(), nonce, CoreMutationRevokeRuntimeTemporaryTargetRoute,
		revokeRuntimeTemporaryTargetMutationPayload{ProfileID: req.ProfileID, RecordID: r.RecordID, ExpectedRecordRevision: r.RecordRevision,
			ExpectedRecordSHA256: r.RecordSHA256, ExpectedSlotRevision: r.SlotRevision})
	outcome, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	return outcome
}

func TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	collection := enhancementCollectionPrepare(t, svc, req.ProfileID, time.Now)
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	query := RuntimeEnhancementTargetQuery{Target: port.facts.Target, DNSContextID: port.facts.DNSContextID,
		RuleSpace: port.facts.Rule.RuleSpace, RuleFingerprint: port.facts.Rule.RuleFingerprint, OriginalAdapter: port.facts.Rule.OriginalAdapter,
		BindingOrdinal: port.facts.Rule.BindingOrdinal, Candidates: []routing.ScopedNativeRankCandidate{{Identity: "trusted-learning:original", Direction: "direct"}}}
	// Start/settle are independent native learning facts under a publicly issued
	// cohort, not hand-created old learning epochs used as execution authority.
	for _, target := range []routing.TargetIdentity{req.Scoped.Target, {Kind: routing.TargetDomain, Value: "b.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}} {
		q := query
		q.Target.Identity = target
		at := time.Now().UnixMilli()
		w := &enhancementLearningTestWitness{lease: collection.Leases()[0], current: true, facts: RuntimeEnhancementTargetOutcome{Query: q,
			CandidateIdentity: q.Candidates[0].Identity, AttemptID: "trusted-learning:" + target.Value, Kind: "transport_closed",
			StartedAtUnixMS: at, ObservedAtUnixMS: at, UploadBytes: 7, DownloadBytes: 11}}
		if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || result.Accepted != 1 {
			t.Fatal("public current scoped learning seed", result, err)
		}
	}
	req = temporaryScopedCurrentRequest(svc, req)
	applied, use := temporaryScopedUseFixture(t, svc, req, port)
	before := cloneRuntimeTemporaryTargetRoutes(svc.stateStore().state.RuntimeTemporaryTargetRoutes)
	read, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: req.ProfileID, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(read.Entries) != 2 {
		t.Fatal("seeded cache read", read, err)
	}
	clear := mutationRequestForTest(t, time.Now(), 899101, CoreMutationClearEnhancementTargetCache,
		map[string]any{"expected_cache_revision": read.CacheRevision, "profile_id": req.ProfileID,
			"target": map[string]any{"family": req.Scoped.Target.Family, "kind": req.Scoped.Target.Kind, "port": req.Scoped.Target.Port,
				"protocol": req.Scoped.Target.Protocol, "value": req.Scoped.Target.Value}})
	cleared, err := svc.ExecuteCoreMutation(context.Background(), clear)
	if err != nil || cleared.State != MutationStateCommitted || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeTemporaryTargetRoutes) || !use.execution.Current() {
		t.Fatal("learning clear revoked independent temporary directive", cleared, err)
	}
	after, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: req.ProfileID, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(after.Entries) != 1 || after.Entries[0].Target.Value != "b.example" {
		t.Fatal("one-target clear affected another target", after, err)
	}
	installation := &temporaryScopedInstallationTestPort{current: true, installed: []*RuntimeTemporaryTargetScopedExecutionLease{use.execution},
		facts: RuntimeTemporaryTargetScopedInstallationFacts{ProfileID: req.ProfileID, ConfigurationRevision: req.ExpectedConfigurationRevision,
			CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256, Publication: port.facts.Publication, InstallationReference: "trusted-holder:after-clear", CollectionEpoch: applied.TemporaryTargetRoute.Epoch}}
	status, err := svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target}, installation)
	if err != nil || status.ExecutionStatuses[applied.TemporaryTargetRoute.RecordID].State != "confirmed_active" {
		t.Fatal("clear lost separate actual-holder witness", status, err)
	}
	use.facts.AttemptReference, use.facts.StartedAtUnixMS, use.facts.SettledAtUnixMS = "trusted-use:after-clear", time.Now().UnixMilli(), time.Now().UnixMilli()
	result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{use})
	if err != nil || result.AcceptedCount != 1 || !reflect.DeepEqual(before.Records[0].Scoped, svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records[0].Scoped) {
		t.Fatal("clear rejected actual independent use or renewed deadline", result, err)
	}
	current := temporaryScopedExecutionRequest(svc, req, applied)
	reprepared, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), current, temporaryScopedCopyPort(port))
	if err != nil || !reprepared.Current() || !reflect.DeepEqual(before.Records[0].Scoped, reprepared.Record()) {
		t.Fatal("clear prevented same-branch current reprepare", reprepared, err)
	}
	clearReceipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(cleared.Result)
	if err != nil || clearReceipt.AffectedTargets != 1 || clearReceipt.SnapshotID == "" {
		t.Fatal("exact scoped clear receipt", clearReceipt, err)
	}
	restore := mutationRequestForTest(t, time.Now(), 899102, CoreMutationRestoreEnhancementTargetCache,
		RestoreRuntimeEnhancementTargetCacheMutationRequest{ExpectedCacheRevision: after.CacheRevision, ProfileID: req.ProfileID, SnapshotID: clearReceipt.SnapshotID})
	restored, err := svc.ExecuteCoreMutation(context.Background(), restore)
	if err != nil || restored.State != MutationStateCommitted || !use.execution.Current() || !reflect.DeepEqual(before.Records[0].Scoped, use.execution.Record()) {
		t.Fatal("restoring learning modified independent temporary capability", restored, err)
	}
	cacheAfterRestore, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: req.ProfileID, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(cacheAfterRestore.Entries) != 2 {
		t.Fatal("exact scoped cache restore lost original target", cacheAfterRestore, err)
	}
	// Learning expiry does not shorten the original 15-minute directive.
	late := time.UnixMilli(port.facts.ValidUntilUnixMS + 1)
	still, err := svc.readRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target}, func() time.Time { return late })
	if err != nil || still.Records[0].State != RuntimeTemporaryTargetActive || !reflect.DeepEqual(before.Records[0].Scoped, still.Records[0].Scoped) {
		t.Fatal("learning/native metadata TTL changed independent directive", still, err)
	}
}

func TestScopedTemporaryRepeatedReplacementExactCASAndBoundedTombstones(t *testing.T) {
	svc, req, port, reader := temporaryScopedFixture(t, nil)
	trace := os.Getenv("NETPILOT_TEMPORARY_REPLACEMENT_TRACE") == "1"
	if trace {
		t.Logf("temporary replacement original fixture: graph_issued_ms=%d graph_until_ms=%d prepared_issued_ms=%d prepared_until_ms=%d observation_until_ms=%d replacements=70 duration_seconds=900; trusted-port Core, not native/VPN",
			reader.graph.IssuedAtUnixMS, reader.graph.ValidUntilUnixMS, port.facts.IssuedAtUnixMS, port.facts.ValidUntilUnixMS, port.facts.ObservationValidUntilUnixMS)
	}
	oldEmpty := temporaryScopedPreview(t, svc, req, port, 900)
	_, first := temporaryScopedApply(t, svc, oldEmpty, 899200)
	if first.State != MutationStateCommitted {
		t.Fatal(first)
	}
	oldID, oldDigest := first.TemporaryTargetRoute.RecordID, first.TemporaryTargetRoute.RecordSHA256
	var last *CoreMutationOutcome
	for i := 0; i < 70; i++ {
		req = temporaryScopedCurrentRequest(svc, req)
		if trace {
			t.Logf("temporary replacement original iteration: i=%d graph_reads_before=%d source_checks_before=%d graph_issued_ms=%d graph_until_ms=%d prepared_issued_ms=%d prepared_until_ms=%d observation_until_ms=%d",
				i, reader.graphReads, reader.sourceCalls.Load(), reader.graph.IssuedAtUnixMS, reader.graph.ValidUntilUnixMS,
				port.facts.IssuedAtUnixMS, port.facts.ValidUntilUnixMS, port.facts.ObservationValidUntilUnixMS)
		}
		preview := temporaryScopedPreview(t, svc, req, port, 900)
		if i == 0 && (preview.ReplacesRecordID != oldID || preview.ReplacesRecordRevision != first.TemporaryTargetRoute.RecordRevision) {
			t.Fatal("replacement failed exact prior-record review", preview)
		}
		_, last = temporaryScopedApply(t, svc, preview, 899201+i)
		if last.State != MutationStateCommitted || runtimeTemporaryTargetActiveCount(svc.stateStore().state.RuntimeTemporaryTargetRoutes) != 1 {
			t.Fatal("public replacement lost sole active slot", i, last)
		}
	}
	read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target})
	if err != nil || len(read.Records) != 65 || read.Records[0].Scoped.RecordID != last.TemporaryTargetRoute.RecordID {
		t.Fatal("replacement history not bounded newest-first", read, err)
	}
	for _, stored := range read.Records {
		if stored.Scoped.RecordID == oldID || stored.Scoped.IdentitySHA256 == oldDigest {
			t.Fatal("old terminal record retained beyond 64 history bound")
		}
		if stored.State != RuntimeTemporaryTargetActive && (stored.Revision <= stored.Scoped.Revision || temporaryScopedRecordDigest(*stored.Scoped) != stored.Scoped.IdentitySHA256) {
			t.Fatal("terminal transition rewrote immutable provenance", stored)
		}
	}
	stale := temporaryScopedRevoke(t, svc, req, *first.TemporaryTargetRoute, 899275)
	if stale.State == MutationStateCommitted {
		t.Fatal("pruned old revoke affected current slot")
	}
	ended := temporaryScopedRevoke(t, svc, req, *last.TemporaryTargetRoute, 899276)
	if ended.State != MutationStateCommitted || ended.TemporaryTargetRoute.State != RuntimeTemporaryTargetRevoked || ended.TemporaryTargetRoute.RecordRevision <= last.TemporaryTargetRoute.RecordRevision || ended.TemporaryTargetRoute.RecordSHA256 != last.TemporaryTargetRoute.RecordSHA256 {
		t.Fatal("exact revoke lost outer transition revision", ended)
	}
	// Revoke is idempotent for an exact current terminal tombstone, while an
	// old review remains unusable even after the original record is pruned.
	again := temporaryScopedRevoke(t, svc, req, *ended.TemporaryTargetRoute, 899277)
	if again.State != MutationStateCommitted || !reflect.DeepEqual(again.TemporaryTargetRoute, ended.TemporaryTargetRoute) {
		t.Fatal("exact terminal revoke changed immutable receipt", again)
	}
	if _, rejected := temporaryScopedApply(t, svc, oldEmpty, 899278); rejected.State == MutationStateCommitted {
		t.Fatal("pruning revived old empty-slot review")
	}
	if err := validateRuntimeTemporaryTargetRoutes(&svc.stateStore().state); err != nil {
		t.Fatal(err)
	}
}

func TestScopedTemporaryActiveCapacityAndGlobalUseNewestWindow(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	var witnesses []*temporaryScopedUseTestWitness
	var first RuntimeTemporaryTargetScopedUseFacts
	for i := 0; i < 16; i++ {
		req = temporaryScopedCurrentRequest(svc, req)
		req.Scoped.Target.Port = uint16(443 + i)
		p := temporaryScopedCopyPort(port)
		p.facts.Target.Identity = req.Scoped.Target
		p.facts.ObservationReference = fmt.Sprintf("trusted-observation:capacity-%d", i)
		req.Scoped.ObservationReference = p.facts.ObservationReference
		_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, p, 900), 899300+i)
		if applied.State != MutationStateCommitted {
			t.Fatal("active capacity positive", i, applied)
		}
		lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, req, applied), p)
		if err != nil || !lease.Current() {
			t.Fatal(lease, err)
		}
		r := lease.Record()
		at := time.Now().UnixMilli()
		witnesses = append(witnesses, &temporaryScopedUseTestWitness{current: true, execution: lease, facts: RuntimeTemporaryTargetScopedUseFacts{SchemaVersion: 1,
			RecordID: r.RecordID, RecordRevision: r.Revision, RecordSHA256: r.IdentitySHA256, StartedAtUnixMS: at, SettledAtUnixMS: at,
			CandidateReference: r.Source.SelectedCandidate.CandidateReference, AdapterChain: append([]string(nil), r.Source.SelectedCandidate.NativeChain.AdapterChain...),
			DialOutcome: "returned_connection", OriginalDestinationIP: "93.184.216.34", DestinationIP: "93.184.216.34"}})
	}
	req = temporaryScopedCurrentRequest(svc, req)
	req.Scoped.Target.Port = 459
	over := temporaryScopedCopyPort(port)
	over.facts.Target.Identity, over.facts.ObservationReference = req.Scoped.Target, req.Scoped.ObservationReference
	read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRoutePreviewRequest{Context: req,
		ExpectedSlotRevision: read.SlotRevision, SelectedCandidateReference: over.facts.OriginalCandidateReference, DurationSeconds: 900}, over); !errors.Is(err, ErrRuntimeTemporaryTargetRouteCapacity) {
		t.Fatal("seventeenth active directive admitted", err)
	}
	for i, witness := range witnesses {
		for j := 0; j < 8; j++ {
			witness.facts.AttemptReference = fmt.Sprintf("trusted-use:global-%02d-%02d", i, j)
			witness.facts.SettledAtUnixMS = time.Now().UnixMilli()
			if i == 0 && j == 0 {
				first = witness.facts
			}
			result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{witness})
			if err != nil || result.AcceptedCount+result.IgnoredCount != 1 {
				t.Fatal("actual-use bound sequence", result, err)
			}
		}
	}
	count, retained := 0, map[string]bool{}
	for _, stored := range svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records {
		if len(stored.ScopedRecentUses) > 8 {
			t.Fatal("per-record history exceeds eight")
		}
		count += len(stored.ScopedRecentUses)
		for _, fact := range stored.ScopedRecentUses {
			retained[fact.AttemptReference] = true
		}
	}
	if count != 64 || retained[first.AttemptReference] || !retained["trusted-use:global-15-07"] {
		t.Fatal("global history did not retain newest 64", count, retained)
	}
	evicted := *witnesses[0]
	evicted.facts = first
	result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{&evicted})
	if err != nil || result.DuplicateCount != 0 || result.IgnoredCount != 1 {
		t.Fatal("evicted replay claimed retained duplicate", result, err)
	}
	if err := validateRuntimeTemporaryTargetRoutes(&svc.stateStore().state); err != nil {
		t.Fatal(err)
	}
}

func TestScopedTemporaryCurrentSourceABAAndFailedRetirementRetry(t *testing.T) {
	for _, changed := range []string{"network", "dns", "selection_generation", "network_sqlite_rollback"} {
		t.Run(changed, func(t *testing.T) {
			var store *stateStore
			if changed == "network_sqlite_rollback" {
				var err error
				store, err = newFileStore(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
			}
			svc, req, port, _ := temporaryScopedFixture(t, store)
			_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899500)
			if applied.State != MutationStateCommitted {
				t.Fatal(applied)
			}
			old := cloneRuntimeTemporaryTargetRoutes(svc.stateStore().state.RuntimeTemporaryTargetRoutes)
			fresh := temporaryScopedCopyPort(port)
			switch changed {
			case "dns":
				fresh.facts.DNSContextID = "trusted-dns:changed"
			case "selection_generation":
				fresh.facts.Candidates[0].NativeChain.Generations[0].Generation++
			default:
				fresh.facts.NetworkContextID = "trusted-network:changed"
			}
			if changed == "network_sqlite_rollback" {
				if _, err := store.coreState.history.db.Exec(`CREATE TRIGGER fail_scoped_retirement BEFORE UPDATE ON core_business_state WHEN instr(NEW.payload, 'invalidated') > 0 BEGIN SELECT RAISE(ABORT, 'controlled retirement failure'); END`); err != nil {
					t.Fatal(err)
				}
			}
			request := temporaryScopedExecutionRequest(svc, req, applied)
			if lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), request, fresh); err == nil || lease != nil {
				t.Fatal("changed source allocated execution", lease, err)
			}
			if changed == "network_sqlite_rollback" {
				if !reflect.DeepEqual(old, store.state.RuntimeTemporaryTargetRoutes) {
					t.Fatal("failed retirement leaked uncommitted business state")
				}
				if _, err := store.coreState.history.db.Exec("DROP TRIGGER fail_scoped_retirement"); err != nil {
					t.Fatal(err)
				}
				request.ExpectedStateVersion = store.versionLocked()
				if lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), request, fresh); err == nil || lease != nil {
					t.Fatal("exact retirement retry minted execution", lease, err)
				}
			}
			stored := svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records[0]
			if stored.State != RuntimeTemporaryTargetInvalidated || stored.Revision <= stored.Scoped.Revision || !reflect.DeepEqual(stored.Scoped, old.Records[0].Scoped) {
				t.Fatal("actual source change failed durable retirement", stored)
			}
			request.ExpectedStateVersion = svc.stateStore().versionLocked()
			if lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), request, port); err == nil || lease != nil {
				t.Fatal("returning old network/DNS/selection revived retired record", lease, err)
			}
		})
	}
}

func TestScopedTemporaryConfigurationEditUndoAndConcurrentPrepareCannotRevive(t *testing.T) {
	for _, phase := range []string{"configuration_edit_undo", "policy_edit_undo", "edit_during_prepare"} {
		t.Run(phase, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899600)
			if applied.State != MutationStateCommitted {
				t.Fatal(applied)
			}
			old := cloneRuntimeTemporaryTargetRoutes(svc.stateStore().state.RuntimeTemporaryTargetRoutes)
			config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
			content, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{ProfileID: req.ProfileID, ExpectedContentSHA256: config.Profile.ContentSHA256})
			if err != nil {
				t.Fatal(err)
			}
			edit := func() {
				if phase == "policy_edit_undo" {
					changed := config.RuntimePolicy
					changed.Enabled = !changed.Enabled
					for i, policy := range []model.RuntimePolicy{changed, config.RuntimePolicy} {
						payload := runtimePolicyMutationPayloadForTest(t, svc, req.ProfileID, policy)
						command := mutationRequestForTest(t, time.Now(), 899610+i, CoreMutationUpsertRuntimePolicy, payload)
						if outcome, err := svc.ExecuteCoreMutation(context.Background(), command); err != nil || outcome.State != MutationStateCommitted {
							t.Fatal("current public policy edit", outcome, err)
						}
					}
					return
				}
				hash := config.Profile.ContentSHA256
				profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{ProfileID: &req.ProfileID, ExpectedProfileContentSHA256: &hash,
					SourceName: config.Profile.SourceName, Content: content.Content + "\n# scoped temporary configuration ABA\n"})
				if err != nil {
					t.Fatal(err)
				}
				hash = profile.ContentSHA256
				if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{ProfileID: &req.ProfileID, ExpectedProfileContentSHA256: &hash,
					SourceName: config.Profile.SourceName, Content: content.Content}); err != nil {
					t.Fatal(err)
				}
			}
			request := temporaryScopedExecutionRequest(svc, req, applied)
			if phase == "edit_during_prepare" {
				port.onPrepare = edit
			} else {
				edit()
				request.ExpectedStateVersion = svc.stateStore().versionLocked()
			}
			if lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), request, port); err == nil || lease != nil {
				t.Fatal("configuration/policy ABA admitted old record", lease, err)
			}
			stored := svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records[0]
			if stored.State != RuntimeTemporaryTargetInvalidated || !reflect.DeepEqual(old.Records[0].Scoped, stored.Scoped) {
				t.Fatal("edit/undo did not preserve terminal old provenance", stored)
			}
		})
	}
}

func TestScopedTemporaryOriginalLifetimesExpireAtBoundaryWithoutRenewal(t *testing.T) {
	for _, duration := range []uint32{300, 900, 1800} {
		t.Run(fmt.Sprint(duration), func(t *testing.T) {
			svc, req, port, reader := temporaryScopedFixture(t, nil)
			_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, duration), 899700)
			if applied.State != MutationStateCommitted {
				t.Fatal(applied)
			}
			before := cloneRuntimeTemporaryTargetRoutes(svc.stateStore().state.RuntimeTemporaryTargetRoutes)
			expiry := before.Records[0].Scoped.ExpiresAtUnixMS
			// Reissue only actual short native metadata before directive expiry.
			at := time.UnixMilli(expiry - 1)
			reader.graph.CaptureID, reader.graph.IssuedAtUnixMS, reader.graph.ValidUntilUnixMS = strings.Repeat("7", 32), at.UnixMilli()-1, at.UnixMilli()+29_000
			fresh := temporaryScopedCopyPort(port)
			fresh.facts.EnhancementCaptureID = reader.graph.CaptureID
			fresh.facts.CaptureReference, fresh.facts.IssuedAtUnixMS, fresh.facts.ValidUntilUnixMS = "trusted-prepare:last-millisecond", at.UnixMilli(), reader.graph.ValidUntilUnixMS
			fresh.facts.OriginalObservedAtUnixMS, fresh.facts.ObservationValidUntilUnixMS = at.UnixMilli()-3, at.UnixMilli()+29_997
			fresh.facts.Observation.StartedAtUnixMS, fresh.facts.Observation.SettledAtUnixMS = at.UnixMilli()-2, at.UnixMilli()-1
			request := temporaryScopedExecutionRequest(svc, req, applied)
			lease, err := svc.prepareRuntimeScopedTemporaryTargetExecution(context.Background(), request, fresh, func() time.Time { return at })
			if err != nil || !lease.Current() || lease.ValidUntilUnixMS() != expiry || !reflect.DeepEqual(lease.Record(), before.Records[0].Scoped) {
				t.Fatal("last valid allocation renewed directive lifetime", lease, err)
			}
			at = time.UnixMilli(expiry)
			if lease.Current() {
				t.Fatal("new allocation admitted at directive expiry")
			}
			read, err := svc.readRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target}, func() time.Time { return at })
			if err != nil || len(read.Records) != 1 || read.Records[0].State != RuntimeTemporaryTargetExpired || !reflect.DeepEqual(read.Records[0].Scoped, before.Records[0].Scoped) || read.Records[0].Revision <= read.Records[0].Scoped.Revision {
				t.Fatal("expiry did not preserve immutable original 5/15/30m record", read, err)
			}
			request.ExpectedStateVersion = svc.stateStore().versionLocked()
			if lease, err := svc.prepareRuntimeScopedTemporaryTargetExecution(context.Background(), request, fresh, func() time.Time { return at }); err == nil || lease != nil {
				t.Fatal("fresh metadata revived expired directive", lease, err)
			}
		})
	}
}

func TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp(t *testing.T) {
	for _, identity := range []string{"shared_domain_a", "shared_domain_b", "different_port", "udp", "ipv4_literal", "ipv6_literal", "dns_ttl", "fake_mapping"} {
		t.Run(identity, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixtureWithSetup(t, nil, func(_ *EnhancementGroupGrantReviewRequest, reader *enhancementExecutionTestReader) {
				// The actual trusted native occurrence is a MATCH rule; every exact
				// target below can legitimately hit this same group without spoofing
				// a Domain a.example occurrence for a literal or another domain.
				reader.capture.Rules[0].RuleKind, reader.capture.Rules[0].RuleValue = "Match", ""
			})
			switch identity {
			case "shared_domain_b":
				req.Scoped.Target.Value = "b.example"
			case "different_port":
				req.Scoped.Target.Port = 8443
			case "udp":
				req.Scoped.Target.Protocol = routing.TargetUDP
				port.facts.Observation.DialOutcome = "returned_packet_connection"
			case "ipv4_literal":
				req.Scoped.Target.Kind, req.Scoped.Target.Value, req.Scoped.Target.Family = routing.TargetIPv4, "93.184.216.34", routing.TargetFamilyIPv4
				port.facts.Target.Source = routing.TargetSourceIP
			case "ipv6_literal":
				req.Scoped.Target.Kind, req.Scoped.Target.Value, req.Scoped.Target.Family = routing.TargetIPv6, "2606:4700:4700::1111", routing.TargetFamilyIPv6
				port.facts.Target.Source = routing.TargetSourceIP
				port.facts.Observation.OriginalDestinationIP, port.facts.Observation.DestinationIP = req.Scoped.Target.Value, req.Scoped.Target.Value
			case "dns_ttl":
				port.facts.Target.Source, port.facts.Target.DNSValidUntilUnixMS = routing.TargetSourceDNS, time.Now().Add(10*time.Second).UnixMilli()
				port.facts.ValidUntilUnixMS = port.facts.Target.DNSValidUntilUnixMS
			case "fake_mapping":
				port.facts.Target.Source, port.facts.Target.Confidence = routing.TargetSourceFakeIP, routing.TargetConfidenceCurrentMapping
				port.facts.Observation.DestinationIsFakeIP, port.facts.Observation.OriginalDestinationIP = true, "198.18.0.2"
			}
			port.facts.Target.Identity = req.Scoped.Target
			preview := temporaryScopedPreview(t, svc, req, port, 900)
			_, applied := temporaryScopedApply(t, svc, preview, 899800)
			if applied.State != MutationStateCommitted || preview.Scoped.Source.Target.Identity != req.Scoped.Target {
				t.Fatal("valid exact identity declined", applied, preview)
			}
			lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, req, applied), port)
			if err != nil || !lease.Current() || lease.Record().Source.Source.Target.Identity != req.Scoped.Target {
				t.Fatal("exact current identity not retained by opaque execution", lease, err)
			}
			if identity == "dns_ttl" && (preview.ValidUntilUnixMS != port.facts.Target.DNSValidUntilUnixMS || lease.ValidUntilUnixMS() != port.facts.Target.DNSValidUntilUnixMS) {
				t.Fatal("DNS lease was renewed beyond original TTL")
			}
			for _, alter := range []string{"domain", "port", "protocol", "family", "kind"} {
				foreign := req.Scoped.Target
				switch alter {
				case "domain":
					foreign.Kind, foreign.Value, foreign.Family = routing.TargetDomain, "other.example", routing.TargetFamilyAny
				case "port":
					foreign.Port++
				case "protocol":
					if foreign.Protocol == routing.TargetTCP {
						foreign.Protocol = routing.TargetUDP
					} else {
						foreign.Protocol = routing.TargetTCP
					}
				case "family":
					if foreign.Family == routing.TargetFamilyAny {
						foreign.Family = routing.TargetFamilyIPv6
					} else {
						foreign.Family = routing.TargetFamilyAny
					}
				case "kind":
					foreign.Kind, foreign.Value, foreign.Family = routing.TargetIPv4, "8.8.8.8", routing.TargetFamilyIPv4
				}
				read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &foreign})
				if err == nil && len(read.Records) != 0 {
					t.Fatal("distinct identity borrowed same-IP directive", alter, read)
				}
			}
		})
	}
}

func TestScopedTemporaryPlainLeafRuleNeedsNoInventedGroupGeneration(t *testing.T) {
	svc, req, port, reader := temporaryScopedFixtureWithSetup(t, nil, func(_ *EnhancementGroupGrantReviewRequest, reader *enhancementExecutionTestReader) {
		row := &reader.capture.Rules[0]
		row.OriginalAdapter, row.AdapterKind, row.AdapterIsGroup = "DIRECT", "Direct", false
		reader.graph.Roots = append(reader.graph.Roots, RuntimeEnhancementRoot{Name: "DIRECT", ObjectID: "n1"})
	})
	no := false
	review, err := svc.PreviewEnhancementRuleGrant(context.Background(), EnhancementRuleGrantReviewRequest{ProfileID: req.ProfileID,
		ExpectedStateVersion: svc.stateStore().versionLocked(), ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256, BindingOrdinal: port.facts.Rule.BindingOrdinal,
		Permissions: EnhancementGrantPermissionIntent{WithinOriginalGroup: &no, OtherGroupNames: []string{"AUTO"}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal("explicit leaf rule review", err)
	}
	command := mutationRequestForTest(t, time.Now(), 899820, CoreMutationConfirmEnhancementGrant, confirmEnhancementGrantMutationPayload{
		ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256, ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	confirmed, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil || confirmed.State != MutationStateCommitted {
		t.Fatal(confirmed, err)
	}
	req = temporaryScopedCurrentRequest(svc, req)
	r := confirmed.EnhancementGrant
	req.Scoped.GrantRecordID, req.Scoped.GrantRecordRevision, req.Scoped.GrantRecordSHA256, req.Scoped.GrantSlotRevision = r.RecordID, r.Revision, r.RecordSHA256, r.SlotRevision
	port.facts.Candidates[0].RootName, port.facts.Candidates[0].RootRuntimeIdentity = "DIRECT", reader.graph.Objects[1].RuntimeIdentity
	port.facts.Candidates[0].NativeChain = RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"DIRECT"}}
	_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899821)
	if applied.State != MutationStateCommitted {
		t.Fatal("plain leaf required fabricated group edge", applied)
	}
	lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, req, applied), port)
	if err != nil || !lease.Current() || len(lease.Record().Source.SelectedCandidate.NativeChain.Generations) != 0 {
		t.Fatal("plain leaf execution fabricated generations", lease, err)
	}
	// Turning on a separate probe permission is an independent fresh review;
	// it must never be inferred from the leaf's ordinary route permission.
	if *lease.Grant().Binding().Permissions.ActiveProbe || *lease.Grant().Binding().Permissions.Hedge || *lease.Grant().Binding().Permissions.DirectToProxy {
		t.Fatal("leaf route review inferred diagnostic/direction permission")
	}
}

func TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening(t *testing.T) {
	for _, bad := range []string{"dns_ttl_extension", "expired_dns", "literal_dns_source", "literal_destination_mismatch", "udp_tcp_return", "tcp_packet_return", "fake_same_actual", "nonfake_changed_actual", "chain_empty", "chain_nine", "generation_nine", "generation_zero", "generation_duplicate"} {
		t.Run(bad, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			switch bad {
			case "dns_ttl_extension":
				port.facts.Target.Source, port.facts.Target.DNSValidUntilUnixMS = routing.TargetSourceDNS, port.facts.ValidUntilUnixMS-1
			case "expired_dns":
				port.facts.Target.Source, port.facts.Target.DNSValidUntilUnixMS = routing.TargetSourceDNS, time.Now().UnixMilli()
			case "literal_dns_source", "literal_destination_mismatch":
				req.Scoped.Target.Kind, req.Scoped.Target.Value, req.Scoped.Target.Family = routing.TargetIPv4, "8.8.8.8", routing.TargetFamilyIPv4
				port.facts.Target.Identity = req.Scoped.Target
				if bad == "literal_destination_mismatch" {
					port.facts.Target.Source = routing.TargetSourceIP
				} else {
					port.facts.Target.Source, port.facts.Target.DNSValidUntilUnixMS = routing.TargetSourceDNS, port.facts.ValidUntilUnixMS
				}
			case "udp_tcp_return":
				req.Scoped.Target.Protocol, port.facts.Target.Identity.Protocol = routing.TargetUDP, routing.TargetUDP
				port.facts.Observation.DialOutcome = "returned_connection"
			case "tcp_packet_return":
				port.facts.Observation.DialOutcome = "returned_packet_connection"
			case "fake_same_actual":
				port.facts.Observation.DestinationIsFakeIP = true
			case "nonfake_changed_actual":
				port.facts.Observation.OriginalDestinationIP = "198.18.0.2"
			case "chain_empty":
				port.facts.Candidates[0].NativeChain.AdapterChain = nil
			case "chain_nine":
				port.facts.Candidates[0].NativeChain.AdapterChain = make([]string, 9)
			case "generation_nine":
				port.facts.Candidates[0].NativeChain.Generations = make([]RuntimeEnhancementNativeChainGeneration, 9)
			case "generation_zero":
				port.facts.Candidates[0].NativeChain.Generations[0].Generation = 0
			case "generation_duplicate":
				g := port.facts.Candidates[0].NativeChain.Generations[0]
				port.facts.Candidates[0].NativeChain.Generations = append(port.facts.Candidates[0].NativeChain.Generations, g)
			}
			if result, err := svc.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port); err == nil || result.Scoped != nil {
				t.Fatal("invalid identity/DNS/chain provenance admitted", result, err)
			}
		})
	}
}

type temporaryScopedControlledStatusPort struct {
	*temporaryScopedInstallationTestPort
	onRead, onCurrent func()
	observedAt        func() int64
}

func (p *temporaryScopedControlledStatusPort) ReadRuntimeTemporaryTargetScopedExecution(context.Context, string) (RuntimeTemporaryTargetScopedInstallationWitness, error) {
	if p.onRead != nil {
		p.onRead()
	}
	return p, nil
}
func (p *temporaryScopedControlledStatusPort) NativeCurrent() bool {
	if p.onCurrent != nil {
		p.onCurrent()
	}
	return p.current
}
func (p *temporaryScopedControlledStatusPort) Facts() RuntimeTemporaryTargetScopedInstallationFacts {
	f := p.temporaryScopedInstallationTestPort.Facts()
	if p.observedAt != nil {
		f.ObservedAtUnixMS = p.observedAt()
	}
	return f
}

func TestScopedTemporaryStatusSourceRecordCancelAndFinalClockMatrix(t *testing.T) {
	for _, bad := range []string{"valid_actual_holder", "wrong_profile", "wrong_configuration", "wrong_catalog", "wrong_owner", "future_epoch", "zero_epoch", "missing_installation", "duplicate_holder", "foreign_holder", "native_lost", "cancelled_final", "deadline_crossed_final", "state_changed_after_read", "durability_uncertain"} {
		t.Run(bad, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			port.facts.ValidUntilUnixMS = time.Now().Add(2 * time.Second).UnixMilli()
			applied, use := temporaryScopedUseFixture(t, svc, req, port)
			base := &temporaryScopedInstallationTestPort{current: true, installed: []*RuntimeTemporaryTargetScopedExecutionLease{use.execution},
				facts: RuntimeTemporaryTargetScopedInstallationFacts{ProfileID: req.ProfileID, ConfigurationRevision: req.ExpectedConfigurationRevision,
					CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256, Publication: port.facts.Publication, InstallationReference: "trusted-holder:matrix", CollectionEpoch: applied.TemporaryTargetRoute.Epoch}}
			p := &temporaryScopedControlledStatusPort{temporaryScopedInstallationTestPort: base}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			at := time.Now()
			calls := 0
			if bad == "deadline_crossed_final" {
				p.observedAt = func() int64 { return at.UnixMilli() }
			}
			switch bad {
			case "wrong_profile":
				base.facts.ProfileID = "foreign-profile"
			case "wrong_configuration":
				base.facts.ConfigurationRevision = "sha256:" + strings.Repeat("f", 64)
			case "wrong_catalog":
				base.facts.CatalogIdentitySHA256 = "sha256:" + strings.Repeat("f", 64)
			case "wrong_owner":
				base.facts.Publication.OwnerEpoch = "foreign-native-owner"
			case "future_epoch":
				base.facts.CollectionEpoch++
			case "zero_epoch":
				base.facts.CollectionEpoch = 0
			case "missing_installation":
				base.facts.InstallationReference = ""
			case "duplicate_holder":
				base.installed = append(base.installed, use.execution)
			case "foreign_holder":
				other, otherReq, otherPort, _ := temporaryScopedFixture(t, nil)
				_, otherUse := temporaryScopedUseFixture(t, other, otherReq, otherPort)
				base.installed = []*RuntimeTemporaryTargetScopedExecutionLease{otherUse.execution}
			case "native_lost":
				base.current = false
			case "cancelled_final", "deadline_crossed_final":
				p.onCurrent = func() {
					calls++
					if calls >= 2 {
						if bad == "cancelled_final" {
							cancel()
						} else {
							at = time.UnixMilli(use.execution.ValidUntilUnixMS())
						}
					}
				}
			case "state_changed_after_read":
				p.onRead = func() {
					ended := temporaryScopedRevoke(t, svc, req, *applied.TemporaryTargetRoute, 899850)
					if ended.State != MutationStateCommitted {
						t.Fatal(ended)
					}
				}
			case "durability_uncertain":
				svc.stateStore().durabilityUncertain = true
			}
			read, err := svc.readRuntimeScopedTemporaryTargetRouteWithExecution(ctx, RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target}, p, func() time.Time {
				if bad != "deadline_crossed_final" {
					return time.Now()
				}
				return at
			})
			state := read.ExecutionStatuses[applied.TemporaryTargetRoute.RecordID].State
			if (bad == "cancelled_final" || bad == "deadline_crossed_final") && calls != 2 {
				t.Fatal("final source-validation boundary was not actually reached", calls, read, err)
			}
			if bad == "valid_actual_holder" {
				if err != nil || state != "confirmed_active" {
					t.Fatal("valid actual opaque holder declined", read, err)
				}
			} else if state == "confirmed_active" || state == "confirmed_inactive" {
				t.Fatal("stale/foreign/cancelled/uncertain status claimed actual installation", bad, read, err)
			}
		})
	}
}

type temporaryScopedFinalUseWitness struct {
	*temporaryScopedUseTestWitness
	onCurrent func()
}

func (w *temporaryScopedFinalUseWitness) NativeCurrent() bool {
	if w.onCurrent != nil {
		w.onCurrent()
	}
	return w.current
}

func TestScopedTemporaryTypedUseFinalClockAndNativeLossCannotCommit(t *testing.T) {
	for _, reason := range []string{"native_lost_final", "cancelled_final", "report_window_crossed_final", "clock_rollback_final"} {
		t.Run(reason, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			_, use := temporaryScopedUseFixture(t, svc, req, port)
			before := cloneRuntimeTemporaryTargetRoutes(svc.stateStore().state.RuntimeTemporaryTargetRoutes)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			at := time.Now()
			calls := 0
			w := &temporaryScopedFinalUseWitness{temporaryScopedUseTestWitness: use}
			w.onCurrent = func() {
				calls++
				if calls == 2 {
					switch reason {
					case "native_lost_final":
						use.current = false
					case "cancelled_final":
						cancel()
					case "report_window_crossed_final":
						at = time.UnixMilli(use.facts.SettledAtUnixMS + runtimeTemporaryTargetReportWindowMS)
					case "clock_rollback_final":
						at = at.Add(-time.Second)
					}
				}
			}
			result, err := svc.reportRuntimeScopedTemporaryTargetUses(ctx, req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{w}, func() time.Time { return at })
			if err == nil || result.AcceptedCount != 0 || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeTemporaryTargetRoutes) || calls != 2 {
				t.Fatal("final validation committed expired/cancelled/lost use fact", result, err, calls)
			}
		})
	}
}

func TestScopedTemporaryTypedUseSQLiteRestartPreservesExactFactWithoutAuthority(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, req, port, _ := temporaryScopedFixture(t, store)
	applied, use := temporaryScopedUseFixture(t, svc, req, port)
	if result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{use}); err != nil || result.AcceptedCount != 1 {
		t.Fatal(result, err)
	}
	before := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	next := newServiceWithStore(reopened)
	defer next.Close()
	read, err := next.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, RecordID: applied.TemporaryTargetRoute.RecordID})
	if err != nil || len(read.Records) != 1 || !reflect.DeepEqual(before, reopened.state.RuntimeTemporaryTargetRoutes) || !reflect.DeepEqual(read.Records[0].ScopedRecentUses[0], use.facts) {
		t.Fatal("restart changed exact persisted native-use fact", read, err)
	}
	if read.ExecutionStatuses[applied.TemporaryTargetRoute.RecordID].State != "unavailable" {
		t.Fatal("durable use recreated installed capability", read)
	}
	if result, err := next.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{use}); err != nil || result.RejectedCount != 1 {
		t.Fatal("old-process opaque use entered reopened store", result, err)
	}
}

func TestScopedTemporaryAcceptedCatalogRemainsIndependentOfCompilerTickets(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	// Eviction removes only compiler review tickets. The publicly admitted
	// native catalog and confirmed current grant remain the actual sources.
	svc.stateStore().runtimeArtifactIssued = nil
	_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899880)
	if applied.State != MutationStateCommitted {
		t.Fatal("compiler-ticket eviction revoked accepted native source", applied)
	}
	lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, req, applied), port)
	if err != nil || !lease.Current() {
		t.Fatal("accepted native source required old compiler ticket", lease, err)
	}
}

func TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority(t *testing.T) {
	svc, req, port, reader := temporaryScopedFixture(t, nil)
	applied, use := temporaryScopedUseFixture(t, svc, req, port)
	oldCatalog := req.Scoped.CatalogIdentitySHA256
	oldPublication := reader.capture.Publication
	for i := 0; i < 2; i++ {
		publication := oldPublication
		publication.NativeEpoch += uint64(i + 1)
		if i == 0 {
			publication.RuleRevision = "sha256:" + strings.Repeat("8", 64)
		}
		reader.capture.Publication, reader.graph.Publication = publication, publication
		config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
		admitted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: req.ProfileID,
			ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			ExpectedOwnerEpoch: publication.OwnerEpoch, ExpectedArtifactSHA256: publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, reader)
		if err != nil || admitted.Catalog.IdentitySHA256 == oldCatalog {
			t.Fatal("fresh public native publication not admitted", admitted, err)
		}
		request := temporaryScopedExecutionRequest(svc, req, applied)
		if lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), request, port); err == nil || lease != nil {
			t.Fatal("new catalog revived old grant/temporary execution", lease, err)
		}
		if use.execution.Current() {
			t.Fatal("old allocation gate remained current after catalog replacement")
		}
		use.facts.AttemptReference = fmt.Sprintf("trusted-late-use:catalog-%d", i)
		use.facts.SettledAtUnixMS = time.Now().UnixMilli()
		if result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{use}); err != nil || result.RejectedCount != 1 || result.Receipts[0].ReasonCode != "temporary_source_changed" {
			t.Fatal("late old-source fact borrowed new catalog", result, err)
		}
	}
	// Restored rule bytes have a new monotonic publication. They cannot restore
	// the old opaque execution anchor; a fresh explicit review is required.
	if reader.capture.Publication.RuleRevision != oldPublication.RuleRevision || len(svc.stateStore().enhancementGrantCommitted) != 0 {
		t.Fatal("forward-content ABA rebuilt a committed private grant")
	}
}

type temporaryScopedPrepareBarrier struct {
	port             *temporaryScopedTestPort
	entered, release chan struct{}
}

func (p *temporaryScopedPrepareBarrier) PrepareRuntimeTemporaryTargetScoped(ctx context.Context, req RuntimeTemporaryTargetScopedPrepareRequest) (RuntimeTemporaryTargetScopedPreparedWitness, error) {
	close(p.entered)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.release:
	}
	return p.port.PrepareRuntimeTemporaryTargetScoped(ctx, req)
}

func TestScopedTemporaryConcurrentReplacementRetiresInFlightExactSlot(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	_, first := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899890)
	if first.State != MutationStateCommitted {
		t.Fatal(first)
	}
	request := temporaryScopedExecutionRequest(svc, req, first)
	barrier := &temporaryScopedPrepareBarrier{port: temporaryScopedCopyPort(port), entered: make(chan struct{}), release: make(chan struct{})}
	type completed struct {
		lease *RuntimeTemporaryTargetScopedExecutionLease
		err   error
	}
	done := make(chan completed, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() {
		lease, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(ctx, request, barrier)
		done <- completed{lease, err}
	}()
	select {
	case <-barrier.entered:
	case <-ctx.Done():
		t.Fatal("native prepare did not enter outside-lock boundary")
	}
	req = temporaryScopedCurrentRequest(svc, req)
	_, second := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899891)
	close(barrier.release)
	result := <-done
	if result.err == nil || result.lease != nil || second.State != MutationStateCommitted || second.TemporaryTargetRoute.RecordID == first.TemporaryTargetRoute.RecordID {
		t.Fatal("in-flight old exact-slot preparation survived public replacement", result, second)
	}
	current, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, req, second), port)
	if err != nil || !current.Current() || current.Record().RecordID != second.TemporaryTargetRoute.RecordID {
		t.Fatal("replacement prevented valid new exact-slot preparation", current, err)
	}
}
