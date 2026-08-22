package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// This trusted-port fixture proves the public Core transaction and its custody
// joins, not actual native actors, VPN routing, probing or download success.
type temporaryScopedTestPort struct {
	facts     RuntimeTemporaryTargetScopedPreparedFacts
	grant     *RuntimeEnhancementExecutionLease
	current   bool
	onPrepare func()
	onCurrent func()
}

func (p *temporaryScopedTestPort) PrepareRuntimeTemporaryTargetScoped(_ context.Context, req RuntimeTemporaryTargetScopedPrepareRequest) (RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if p.onPrepare != nil {
		p.onPrepare()
	}
	if !req.Grant.Current() || req.ObservationReference != p.facts.ObservationReference || req.Target != p.facts.Target.Identity {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	p.grant = req.Grant
	return p, nil
}
func (p *temporaryScopedTestPort) NativeCurrent() bool {
	if p.onCurrent != nil {
		p.onCurrent()
	}
	return p.current
}
func (p *temporaryScopedTestPort) Grant() *RuntimeEnhancementExecutionLease         { return p.grant }
func (p *temporaryScopedTestPort) Facts() RuntimeTemporaryTargetScopedPreparedFacts { return p.facts }

func temporaryScopedFixture(t *testing.T, store *stateStore) (*Service, RuntimeTemporaryTargetRouteContextRequest, *temporaryScopedTestPort, *enhancementExecutionTestReader) {
	return temporaryScopedFixtureWithSetup(t, store, nil)
}

func temporaryScopedFixtureWithSetup(t *testing.T, store *stateStore, setup func(*EnhancementGroupGrantReviewRequest, *enhancementExecutionTestReader)) (*Service, RuntimeTemporaryTargetRouteContextRequest, *temporaryScopedTestPort, *enhancementExecutionTestReader) {
	t.Helper()
	svc, q, reader, now := enhancementExecutionFixture(t, store)
	for i := range reader.capture.Rules {
		row := &reader.capture.Rules[i]
		row.BindingOrdinal, row.RuleDescriptorKnown, row.RuleKind = uint32(i), true, "Domain"
		if i < 3 {
			row.RuleValue = []string{"a.example", "b.example", "c.example"}[i]
		} else {
			row.RuleKind, row.RuleValue = "Match", ""
		}
	}
	if setup != nil {
		setup(&q, reader)
	}
	reader.graph = cloneEnhancementReviewCapture(reader.graph)
	config := runtimeConfigForMutationTest(t, svc, q.ProfileID)
	admitted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: q.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch,
		ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: now.UnixMilli()}, reader)
	if err != nil {
		t.Fatal(err)
	}
	q.ExpectedStateVersion, q.CatalogIdentitySHA256 = admitted.SourceStateVersion, admitted.Catalog.IdentitySHA256
	review, err := svc.PreviewEnhancementGroupGrant(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, now, 898001, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil || outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatalf("public grant confirm: %+v %v", outcome, err)
	}
	ref := RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: svc.stateStore().versionLocked(), CatalogIdentitySHA256: q.CatalogIdentitySHA256,
		ObservationReference: "native-observed:temporary-fixture", Target: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny},
		GrantRecordID: outcome.EnhancementGrant.RecordID, GrantRecordRevision: outcome.EnhancementGrant.Revision,
		GrantRecordSHA256: outcome.EnhancementGrant.RecordSHA256, GrantSlotRevision: outcome.EnhancementGrant.SlotRevision}
	current := time.Now().UnixMilli()
	candidate := RuntimeTemporaryTargetScopedCandidate{CandidateReference: "native-branch:original", Direction: "direct", RootName: "AUTO",
		RootRuntimeIdentity: reader.graph.Objects[0].RuntimeIdentity, LeafName: "DIRECT",
		NativeChain: RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"AUTO", "DIRECT"}, Generations: []RuntimeEnhancementNativeChainGeneration{{ObjectIdentity: reader.graph.Objects[0].RuntimeIdentity, ChildIdentity: reader.graph.Objects[1].RuntimeIdentity, Generation: 1}}}}
	port := &temporaryScopedTestPort{current: true, facts: RuntimeTemporaryTargetScopedPreparedFacts{SchemaVersion: 1,
		CaptureReference: "native-prepared:temporary-fixture", ObservationReference: ref.ObservationReference,
		Target: routing.TargetDescriptor{Identity: ref.Target, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
		Rule:   reader.capture.Rules[0], Publication: reader.graph.Publication, CatalogCaptureID: reader.graph.CatalogCaptureID, EnhancementCaptureID: reader.graph.CaptureID,
		NetworkContextID: "native-network:fixture", DNSContextID: "native-dns:fixture", IssuedAtUnixMS: current, ValidUntilUnixMS: reader.graph.ValidUntilUnixMS,
		OriginalObservedAtUnixMS: current - 3, ObservationValidUntilUnixMS: current - 3 + 30_000,
		OriginalCandidateReference: candidate.CandidateReference, OriginalDirection: "direct", Candidates: []RuntimeTemporaryTargetScopedCandidate{candidate},
		Observation: RuntimeTemporaryTargetScopedObservation{AttemptReference: "native-settled:fixture", StartedAtUnixMS: current - 2, SettledAtUnixMS: current - 1,
			DialOutcome: "failed", OriginalDestinationIP: "93.184.216.34", DestinationIP: "93.184.216.34"}}}
	return svc, RuntimeTemporaryTargetRouteContextRequest{ProfileID: q.ProfileID, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, Scoped: &ref}, port, reader
}

func temporaryScopedPreview(t *testing.T, svc *Service, req RuntimeTemporaryTargetRouteContextRequest, port *temporaryScopedTestPort, duration uint32) RuntimeTemporaryTargetRoutePreview {
	t.Helper()
	read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target})
	if err != nil {
		t.Fatal(err)
	}
	request := RuntimeTemporaryTargetRoutePreviewRequest{Context: req,
		ExpectedSlotRevision: read.SlotRevision, SelectedCandidateReference: port.facts.OriginalCandidateReference, DurationSeconds: duration}
	var preview RuntimeTemporaryTargetRoutePreview
	if os.Getenv("NETPILOT_TEMPORARY_REPLACEMENT_TRACE") == "1" {
		// The public method is exactly the private method with time.Now. Only
		// this opt-in trusted-port diagnostic expands that thin wrapper. Each
		// original clock call still samples time.Now once and returns the same
		// time.Time (including monotonic state). Never log or recheck custody
		// inside the clock; these copied times grant no native authority.
		var calls atomic.Uint64
		var samples [64]atomic.Int64
		clock := func() time.Time {
			at := time.Now()
			index := calls.Add(1) - 1
			if index < uint64(len(samples)) {
				samples[index].Store(at.UnixNano())
			}
			return at
		}
		preview, err = svc.previewRuntimeScopedTemporaryTargetRoute(context.Background(), request, port, clock)
		count := calls.Load()
		retained := min(count, uint64(len(samples)))
		copied := make([]int64, retained)
		for i := range copied {
			copied[i] = samples[i].Load()
		}
		var grantIssued, grantUntil int64
		if preview.Scoped != nil {
			grantIssued, grantUntil = preview.Scoped.Grant.IssuedAtUnixMS, preview.Scoped.Grant.ValidUntilUnixMS
		}
		t.Logf("temporary replacement original-clock trace: clock_calls=%d retained=%d truncated=%v original_clock_unix_ns=%v prepared_issued_ms=%d prepared_until_ms=%d observation_started_ms=%d observation_settled_ms=%d observation_until_ms=%d returned_scoped_context=%v returned_grant_issued_ms=%d returned_grant_until_ms=%d error=%v; Core trusted-port diagnostic only",
			count, retained, count > retained, copied, port.facts.IssuedAtUnixMS, port.facts.ValidUntilUnixMS,
			port.facts.Observation.StartedAtUnixMS, port.facts.Observation.SettledAtUnixMS, port.facts.ObservationValidUntilUnixMS,
			preview.Scoped != nil, grantIssued, grantUntil, err)
	} else {
		preview, err = svc.PreviewRuntimeScopedTemporaryTargetRoute(context.Background(), request, port)
	}
	if err != nil {
		t.Fatal(err)
	}
	return preview
}
func temporaryScopedApply(t *testing.T, svc *Service, preview RuntimeTemporaryTargetRoutePreview, nonce int) (CoreMutationExecuteRequest, *CoreMutationOutcome) {
	t.Helper()
	command := mutationRequestForTest(t, time.Now(), nonce, CoreMutationApplyRuntimeTemporaryTargetRoute, applyRuntimeTemporaryTargetMutationPayload{
		ProfileID: preview.ProfileID, PreviewID: preview.PreviewID, PreviewSHA256: preview.PreviewSHA256, ExpectedSlotRevision: preview.SlotRevision})
	outcome, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	return command, outcome
}

func TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime(t *testing.T) {
	for _, duration := range []uint32{300, 900, 1800} {
		t.Run((time.Duration(duration) * time.Second).String(), func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			before := cloneStateFile(svc.stateStore().state)
			port.onPrepare = func() {
				if !svc.stateStore().mu.TryLock() {
					t.Fatal("native prepare ran under Core mutex")
				}
				svc.stateStore().mu.Unlock()
			}
			preview := temporaryScopedPreview(t, svc, req, port, duration)
			if preview.Scoped == nil || preview.Scoped.SelectedCandidate == nil || preview.SelectedPath != nil || len(preview.Candidates) != 0 ||
				preview.Authority != (routing.TemporaryTargetRouteAuthority{}) || preview.ValidUntilUnixMS != port.facts.ValidUntilUnixMS {
				t.Fatal("legacy authority or renewed native window", preview)
			}
			if !reflect.DeepEqual(before, svc.stateStore().state) {
				t.Fatal("preview wrote business state")
			}
			command, outcome := temporaryScopedApply(t, svc, preview, 898002)
			if outcome.State != MutationStateCommitted || outcome.TemporaryTargetRoute == nil {
				t.Fatalf("apply %+v", outcome)
			}
			read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target})
			if err != nil || len(read.Records) != 1 || read.Records[0].Scoped == nil {
				t.Fatal(read, err)
			}
			r := read.Records[0].Scoped
			if r.ExpiresAtUnixMS-r.CreatedAtUnixMS != int64(duration)*1000 || r.ExpiresAtUnixMS <= port.facts.ValidUntilUnixMS || read.ExecutionStatuses[r.RecordID].State != "unavailable" {
				t.Fatal("directive and native metadata expiry or installation claim conflated", read)
			}
			replay, err := svc.ExecuteCoreMutation(context.Background(), command)
			if err != nil || !replay.Replayed || !reflect.DeepEqual(replay.TemporaryTargetRoute, outcome.TemporaryTargetRoute) {
				t.Fatal("replay renewed directive", replay, err)
			}
			port.current = false
			revoke := mutationRequestForTest(t, time.Now(), 898003, CoreMutationRevokeRuntimeTemporaryTargetRoute, revokeRuntimeTemporaryTargetMutationPayload{ProfileID: req.ProfileID,
				RecordID: r.RecordID, ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.IdentitySHA256, ExpectedSlotRevision: read.SlotRevision})
			ended, err := svc.ExecuteCoreMutation(context.Background(), revoke)
			if err != nil || ended.State != MutationStateCommitted || ended.TemporaryTargetRoute.State != RuntimeTemporaryTargetRevoked {
				t.Fatal("stopped source prevented independent revoke", ended, err)
			}
			if !reflect.DeepEqual(before.Profiles, svc.stateStore().state.Profiles) || !reflect.DeepEqual(before.RoutingPolicy, svc.stateStore().state.RoutingPolicy) || !reflect.DeepEqual(before.RuntimeTargetLearning, svc.stateStore().state.RuntimeTargetLearning) {
				t.Fatal("temporary mutation rewrote YAML, policy or learning")
			}
		})
	}
}

func TestScopedTemporaryRejectsForgedReferenceBranchDirectionAndSource(t *testing.T) {
	for _, reason := range []string{"grant_sha", "grant_slot", "target_port", "rule_occurrence", "metadata_deadline", "destination_private", "fake_destination", "native_lost", "direction", "branch_generation", "old_observation_arm"} {
		t.Run(reason, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			switch reason {
			case "grant_sha":
				req.Scoped.GrantRecordSHA256 = "sha256:" + strings.Repeat("f", 64)
			case "grant_slot":
				req.Scoped.GrantSlotRevision = "sha256:" + strings.Repeat("f", 64)
			case "target_port":
				req.Scoped.Target.Port++
			case "rule_occurrence":
				port.facts.Rule.RuleIndex++
			case "metadata_deadline":
				port.facts.ValidUntilUnixMS++
			case "destination_private":
				port.facts.Observation.DestinationIP = "127.0.0.1"
			case "fake_destination":
				port.facts.Observation.DestinationIsFakeIP = true
			case "native_lost":
				port.current = false
			case "direction":
				port.facts.Candidates[0].Direction = "proxy"
			case "branch_generation":
				port.facts.Candidates[0].NativeChain.Generations[0].Generation = 0
			case "old_observation_arm":
				req.Observation.AttemptID = "legacy"
			}
			before := cloneStateFile(svc.stateStore().state)
			if _, err := svc.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port); err == nil {
				t.Fatal("forged or missing source prepared context")
			}
			if !reflect.DeepEqual(before, svc.stateStore().state) {
				t.Fatal("failed prepare changed business state")
			}
		})
	}
}

func TestScopedTemporarySQLiteInertRecordAndQuerySurviveRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, req, port, _ := temporaryScopedFixture(t, store)
	command, first := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 898005)
	if first.State != MutationStateCommitted {
		t.Fatal(first)
	}
	want := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	next := newServiceWithStore(reopened)
	defer next.Close()
	if !reflect.DeepEqual(want, reopened.state.RuntimeTemporaryTargetRoutes) || len(reopened.runtimeTemporaryTargetPreviews) != 0 || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("restart lost metadata or restored private capability")
	}
	outcome, err := next.QueryCoreMutation(context.Background(), CoreMutationQueryRequest{LogicalID: command.LogicalID})
	if err != nil || outcome.State != MutationStateCommitted || !reflect.DeepEqual(first.TemporaryTargetRoute, outcome.TemporaryTargetRoute) {
		t.Fatal(outcome, err)
	}
	encoded, err := json.Marshal(want)
	if err != nil || strings.Contains(string(encoded), "SnapshotGeneration") || strings.Contains(string(encoded), "PathGraphSHA256") {
		t.Fatal("scoped record invented legacy snapshot/graph", err)
	}
	if _, err := next.ResolveRuntimeScopedTemporaryTargetRouteContext(context.Background(), req, port); !errors.Is(err, ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal("durable record rebuilt authority", err)
	}
}

func temporaryScopedExecutionRequest(svc *Service, req RuntimeTemporaryTargetRouteContextRequest, outcome *CoreMutationOutcome) RuntimeTemporaryTargetScopedExecutionRequest {
	r := outcome.TemporaryTargetRoute
	return RuntimeTemporaryTargetScopedExecutionRequest{ProfileID: req.ProfileID, RecordID: r.RecordID, ExpectedRecordRevision: r.RecordRevision,
		ExpectedRecordSHA256: r.RecordSHA256, ExpectedSlotRevision: r.SlotRevision, ExpectedStateVersion: svc.stateStore().versionLocked(),
		ExpectedConfigurationRevision: req.ExpectedConfigurationRevision, CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256, ObservationReference: req.Scoped.ObservationReference}
}

func TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh_metadata_same_branch", true: "actual_generation_changed"}[changed], func(t *testing.T) {
			svc, req, port, reader := temporaryScopedFixture(t, nil)
			_, outcome := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 898010)
			if outcome.State != MutationStateCommitted {
				t.Fatal(outcome)
			}
			executionRequest := temporaryScopedExecutionRequest(svc, req, outcome)
			first, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), executionRequest, port)
			if err != nil || !first.Current() {
				t.Fatal(first, err)
			}
			before := first.Record()
			if _, err := json.Marshal(first); !errors.Is(err, ErrRuntimeTemporaryTargetRouteSource) || (&RuntimeTemporaryTargetScopedExecutionLease{}).Current() {
				t.Fatal("execution became reconstructible", err)
			}
			future := time.Now().Add(31 * time.Second)
			reader.graph.CaptureID = strings.Repeat("5", 32)
			reader.graph.IssuedAtUnixMS, reader.graph.ValidUntilUnixMS = future.Add(-time.Millisecond).UnixMilli(), future.Add(29*time.Second).UnixMilli()
			port.facts.EnhancementCaptureID = reader.graph.CaptureID
			port.facts.CaptureReference, port.facts.ObservationReference = "native-prepared:second", "native-observed:second"
			port.facts.IssuedAtUnixMS, port.facts.ValidUntilUnixMS = reader.graph.IssuedAtUnixMS, reader.graph.ValidUntilUnixMS
			port.facts.OriginalObservedAtUnixMS, port.facts.ObservationValidUntilUnixMS = future.UnixMilli()-2, future.UnixMilli()-2+30_000
			port.facts.Observation.StartedAtUnixMS, port.facts.Observation.SettledAtUnixMS = future.UnixMilli()-1, future.UnixMilli()
			port.facts.Observation.AttemptReference = "native-settled:second"
			if changed {
				port.facts.Candidates[0].NativeChain.Generations[0].Generation++
			}
			executionRequest.ObservationReference = port.facts.ObservationReference
			second, err := svc.prepareRuntimeScopedTemporaryTargetExecution(context.Background(), executionRequest, port, func() time.Time { return future })
			if changed {
				if err == nil || second != nil || svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records[0].State != RuntimeTemporaryTargetInvalidated {
					t.Fatal("actual chain change did not retire original record", second, err)
				}
				port.facts.Candidates[0].NativeChain.Generations[0].Generation--
				executionRequest.ExpectedStateVersion = svc.stateStore().versionLocked()
				if revived, err := svc.prepareRuntimeScopedTemporaryTargetExecution(context.Background(), executionRequest, port, func() time.Time { return future }); err == nil || revived != nil {
					t.Fatal("ABA revived retired record")
				}
			} else {
				if err != nil || !second.Current() || !reflect.DeepEqual(before, second.Record()) || second.ValidUntilUnixMS() > port.facts.ValidUntilUnixMS || second.Record().ExpiresAtUnixMS != before.ExpiresAtUnixMS {
					t.Fatal("reprepare renewed/rewrote directive or rejected actual same source", second, err)
				}
			}
		})
	}
}

func TestScopedTemporaryFinalNativeDeadlineCancelAndSQLiteExactRetry(t *testing.T) {
	for _, reason := range []string{"native_lost_at_final", "deadline_crossed", "cancelled_at_final", "sqlite_rollback_retry"} {
		t.Run(reason, func(t *testing.T) {
			var store *stateStore
			if reason == "sqlite_rollback_retry" {
				var err error
				store, err = newFileStore(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
			}
			svc, req, port, _ := temporaryScopedFixture(t, store)
			preview := temporaryScopedPreview(t, svc, req, port, 900)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			port.onCurrent = func() {
				calls++
				if calls >= 2 {
					if reason == "native_lost_at_final" {
						port.current = false
					}
					if reason == "cancelled_at_final" {
						cancel()
					}
				}
			}
			command := mutationRequestForTest(t, time.Now(), 898012, CoreMutationApplyRuntimeTemporaryTargetRoute,
				applyRuntimeTemporaryTargetMutationPayload{ProfileID: req.ProfileID, PreviewID: preview.PreviewID, PreviewSHA256: preview.PreviewSHA256, ExpectedSlotRevision: preview.SlotRevision})
			if reason == "sqlite_rollback_retry" {
				if _, err := store.coreState.history.db.Exec(`CREATE TRIGGER fail_scoped_temporary BEFORE UPDATE ON core_business_state WHEN instr(NEW.payload, 'runtime_temporary_target_routes') > 0 BEGIN SELECT RAISE(ABORT, 'controlled scoped temporary failure'); END`); err != nil {
					t.Fatal(err)
				}
			}
			clockCalls := 0
			outcome, err := svc.executeCoreMutationWithClock(ctx, command, func() time.Time {
				clockCalls++
				if reason == "deadline_crossed" && clockCalls >= 4 {
					return time.UnixMilli(preview.ValidUntilUnixMS)
				}
				return time.Now()
			})
			if reason == "sqlite_rollback_retry" {
				if outcome != nil && outcome.State == MutationStateCommitted || store.state.RuntimeTemporaryTargetRoutes != nil {
					t.Fatal("SQLite failure leaked record", outcome, err)
				}
				var raw []byte
				if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&raw); err != nil || bytes.Contains(raw, []byte("runtime_temporary_target_routes")) {
					t.Fatal("failed transaction leaked persisted record", err)
				}
				if _, err := store.coreState.history.db.Exec("DROP TRIGGER fail_scoped_temporary"); err != nil {
					t.Fatal(err)
				}
				port.onCurrent = nil
				resumed, err := svc.ExecuteCoreMutation(context.Background(), command)
				if err != nil || resumed.State != MutationStateCommitted || resumed.TemporaryTargetRoute == nil || runtimeTemporaryTargetActiveCount(store.state.RuntimeTemporaryTargetRoutes) != 1 {
					t.Fatal("exact pending retry failed", resumed, err)
				}
			} else if outcome != nil && outcome.State == MutationStateCommitted || svc.stateStore().state.RuntimeTemporaryTargetRoutes != nil {
				t.Fatal("final source/deadline/cancellation committed", outcome, err)
			}
		})
	}
}
