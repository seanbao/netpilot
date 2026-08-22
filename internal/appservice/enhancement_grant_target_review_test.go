package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// These normal public Preview/Confirm and trusted-port Core controls do not
// prove actual native first-match/socket execution or Android UI acceptance.
type enhancementTargetReviewTestReader struct {
	*enhancementExecutionTestReader
	capture     RuntimeEnhancementTargetCapture
	choices     []RuntimeEnhancementTargetCapture
	valid       bool
	validations int
	onValidate  func()
}

func (r *enhancementTargetReviewTestReader) ReadRuntimeEnhancementTargetCapture(ctx context.Context, req RuntimeEnhancementTargetCaptureRequest) (RuntimeEnhancementTargetCapture, error) {
	if ctx.Err() != nil || !r.valid || req.CatalogCaptureID != r.capture.CatalogCaptureID || req.EnhancementCaptureID != r.capture.EnhancementCaptureID ||
		req.Publication != r.capture.Publication || req.ObservationReference != r.capture.ObservationReference || req.Target != r.capture.Target.Identity {
		return RuntimeEnhancementTargetCapture{}, ErrRuntimeCatalogSource
	}
	return *cloneEnhancementTargetCapture(&r.capture), nil
}

func (r *enhancementTargetReviewTestReader) ValidateRuntimeEnhancementTargetCapture(ctx context.Context, value RuntimeEnhancementTargetCapture) error {
	r.validations++
	if r.onValidate != nil {
		r.onValidate()
	}
	if ctx.Err() != nil || !r.valid {
		return ErrRuntimeCatalogSource
	}
	if value.ObservationReference == r.capture.ObservationReference {
		if reflect.DeepEqual(value, r.capture) {
			return nil
		}
		return ErrRuntimeCatalogSource
	}
	for _, choice := range r.choices {
		if reflect.DeepEqual(value, choice) {
			return nil
		}
	}
	return ErrRuntimeCatalogSource
}

func (r *enhancementTargetReviewTestReader) ReadRuntimeEnhancementTargetChoices(ctx context.Context, req RuntimeEnhancementTargetChoicesCaptureRequest) ([]RuntimeEnhancementTargetCapture, error) {
	if ctx.Err() != nil || !r.valid || req.Publication != r.capture.Publication || req.CatalogCaptureID != r.capture.CatalogCaptureID || req.EnhancementCaptureID != r.capture.EnhancementCaptureID {
		return nil, ErrRuntimeCatalogSource
	}
	var result []RuntimeEnhancementTargetCapture
	for _, value := range r.choices {
		if req.Target == nil || *req.Target == value.Target.Identity {
			result = append(result, *cloneEnhancementTargetCapture(&value))
		}
	}
	return result, nil
}

func enhancementTargetReviewFixture(t *testing.T, store *stateStore) (*Service, EnhancementTargetGrantReviewRequest, *enhancementTargetReviewTestReader, time.Time) {
	t.Helper()
	svc, group, base, now := enhancementReviewTestFixture(t, store)
	for i := range base.capture.Rules {
		row := &base.capture.Rules[i]
		row.BindingOrdinal, row.RuleDescriptorKnown = uint32(i), true
		row.RuleKind, row.RuleValue = "Domain", []string{"a.example", "b.example", "c.example", "fallback.example"}[i]
		if i == 3 {
			row.RuleKind, row.RuleValue = "Match", ""
		}
	}
	base.graph.Roots = append(base.graph.Roots, RuntimeEnhancementRoot{Name: "DIRECT", ObjectID: "n1"})
	enhancementRuntimeTestIDs(base)
	reader := &enhancementTargetReviewTestReader{enhancementExecutionTestReader: &enhancementExecutionTestReader{
		enhancementRuntimeTestReader: &enhancementRuntimeTestReader{enhancementReviewTestReader: base}}, valid: true}
	config := runtimeConfigForMutationTest(t, svc, group.ProfileID)
	accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: group.ProfileID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: base.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: base.capture.Publication.ArtifactSHA256,
		NowUnixMS: now.UnixMilli()}, reader)
	if err != nil {
		t.Fatal(err)
	}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	reader.capture = RuntimeEnhancementTargetCapture{SchemaVersion: 1, CaptureID: "native-target-capture-1", CatalogCaptureID: base.capture.CaptureID,
		EnhancementCaptureID: base.graph.CaptureID, Publication: base.capture.Publication, ObservationReference: "actual-observed-match-1",
		IssuedAtUnixMS: now.UnixMilli(), ValidUntilUnixMS: base.graph.ValidUntilUnixMS, Complete: true,
		Target:       routing.TargetDescriptor{Identity: target, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
		DNSContextID: "actual-native-dns-context", Rule: base.capture.Rules[0]}
	reader.choices = []RuntimeEnhancementTargetCapture{*cloneEnhancementTargetCapture(&reader.capture)}
	return svc, EnhancementTargetGrantReviewRequest{ProfileID: group.ProfileID, ExpectedStateVersion: accepted.SourceStateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256,
		ObservationReference: reader.capture.ObservationReference, Target: target, Permissions: group.Permissions}, reader, now
}

func enhancementTargetConfirm(t *testing.T, svc *Service, req EnhancementTargetGrantReviewRequest, sequence int) (*CoreMutationOutcome, CoreMutationExecuteRequest) {
	t.Helper()
	review, err := svc.PreviewEnhancementTargetGrant(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	command := mutationRequestForTest(t, time.Now(), sequence, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome, err := svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil || outcome.State != MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatal("normal target consent did not commit", outcome, err)
	}
	return outcome, command
}

func TestEnhancementTargetPrivateReviewRetainsOriginalObservationAndDNSDeadline(t *testing.T) {
	svc, req, execution, now := enhancementTargetReviewFixture(t, nil)
	execution.capture.Target.Source = routing.TargetSourceDNS
	execution.capture.Target.DNSValidUntilUnixMS = now.Add(3 * time.Second).UnixMilli()
	execution.capture.ValidUntilUnixMS = execution.capture.Target.DNSValidUntilUnixMS
	beforeTarget := *cloneEnhancementTargetCapture(&execution.capture)
	private := &enhancementTargetReviewTestReader{enhancementExecutionTestReader: &enhancementExecutionTestReader{
		enhancementRuntimeTestReader: &enhancementRuntimeTestReader{enhancementReviewTestReader: &enhancementReviewTestReader{
			runtimeCatalogTestReader: execution.runtimeCatalogTestReader,
			graph:                    cloneEnhancementReviewCapture(execution.graph), graphValid: true}}},
		capture: *cloneEnhancementTargetCapture(&execution.capture), valid: true}
	private.graph.CaptureID = strings.Repeat("6", 32)
	private.graph.IssuedAtUnixMS = now.Add(time.Millisecond).UnixMilli()
	private.graph.ValidUntilUnixMS = private.graph.IssuedAtUnixMS + 30_000
	private.capture.EnhancementCaptureID = private.graph.CaptureID
	private.capture.CaptureID = "native-target-private-review-1"
	private.capture.IssuedAtUnixMS = now.Add(2 * time.Millisecond).UnixMilli()
	factory := &enhancementPrivateReviewTestReader{enhancementRuntimeTestReader: execution.enhancementRuntimeTestReader, private: private}
	store := svc.stateStore()
	store.runtimeCatalogAccepted.Reader = factory
	before, version := cloneStateFile(store.state), store.versionLocked()
	clockCalls := 0
	review, err := svc.previewEnhancementTargetGrant(t.Context(), req, func() time.Time {
		clockCalls++
		if clockCalls == 1 {
			return now
		}
		return now.Add(3 * time.Millisecond)
	})
	if err != nil || review.ValidUntilUnixMS != beforeTarget.ValidUntilUnixMS || factory.factories != 1 ||
		private.validations == 0 || execution.validations != 0 || !reflect.DeepEqual(execution.capture, beforeTarget) ||
		!reflect.DeepEqual(before, store.state) || version != store.versionLocked() {
		t.Fatal("private target review used a global parent or extended the original observation/DNS deadline", review, err)
	}
	lease := store.enhancementGrantPreviews[review.ReviewID]
	execution.valid = false // The execution TARGET delegate cannot stand in for this private witness.
	if lease.Reader != private || lease.TargetCapture == nil || lease.TargetCapture.EnhancementCaptureID != private.graph.CaptureID ||
		lease.TargetCapture.ObservationReference != beforeTarget.ObservationReference ||
		lease.TargetCapture.DNSContextID != beforeTarget.DNSContextID ||
		validateEnhancementGrantReviewLeaseLocked(t.Context(), store, lease, now.Add(4*time.Millisecond)) != nil {
		t.Fatal("private target review validation escaped its retained source")
	}
	if err := validateEnhancementGrantReviewLeaseLocked(t.Context(), store, lease, time.UnixMilli(beforeTarget.ValidUntilUnixMS)); err == nil {
		t.Fatal("fresh private graph extended a target beyond its actual DNS deadline")
	}
	if err := validateEnhancementGrantReviewLeaseLocked(t.Context(), store, lease, now.Add(4*time.Millisecond)); err == nil {
		t.Fatal("expired private target review revived after a clock rollback")
	}
}

func TestEnhancementTargetPublicReviewConfirmCollectionLearnerAndSingleRank(t *testing.T) {
	svc, req, reader, now := enhancementTargetReviewFixture(t, nil)
	before := cloneStateFile(svc.stateStore().state)
	review, err := svc.PreviewEnhancementTargetGrant(context.Background(), req)
	if err != nil || review.Scope.Target == nil || review.Scope.Kind != "target" || review.Scope.Rule != nil || review.Scope.Group != nil ||
		review.Scope.Target.Value != req.Target.Value || review.Scope.Target.Rule.BindingOrdinal != reader.capture.Rule.BindingOrdinal ||
		review.Scope.Target.Rule.RuleFingerprint != reader.capture.Rule.RuleFingerprint || review.ValidUntilUnixMS != reader.capture.ValidUntilUnixMS ||
		!reflect.DeepEqual(before, svc.stateStore().state) || len(svc.stateStore().enhancementGrantCommitted) != 0 {
		t.Fatal("target review did not bind real trusted occurrence or itself granted permission", review, err)
	}
	outcome, _ := enhancementTargetConfirm(t, svc, req, 897100)
	clock := &atomic.Int64{}
	clock.Store(max(time.Now().UnixMilli()+5, now.UnixMilli()+5))
	collection := enhancementCollectionPrepare(t, svc, req.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	if len(collection.Leases()) != 1 || collection.Leases()[0].Binding().Scope.Target == nil {
		t.Fatal("target grant was omitted from actual coherent cohort")
	}
	lease := collection.Leases()[0]
	binding := lease.Binding()
	if binding.RecordID != outcome.EnhancementGrant.RecordID || len(binding.Roots) != 1 || binding.Roots[0].Name != "AUTO" {
		t.Fatal("target scope invented direction/cross-group roots", binding)
	}
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	query := RuntimeEnhancementTargetQuery{Target: reader.capture.Target, DNSContextID: reader.capture.DNSContextID,
		RuleSpace: reader.capture.Rule.RuleSpace, RuleFingerprint: reader.capture.Rule.RuleFingerprint, BindingOrdinal: reader.capture.Rule.BindingOrdinal,
		OriginalAdapter: reader.capture.Rule.OriginalAdapter, Candidates: []routing.ScopedNativeRankCandidate{
			{Identity: "native-original", Direction: "proxy"}, {Identity: "native-allowed-alternate", Direction: "proxy"}}}
	for i := 0; i < 2; i++ {
		enhancementLearningIngest(t, learner, lease, query, clock, "target-dial-failure-"+string(rune('a'+i)), query.Candidates[0].Identity, "adapter_error", "connection_refused")
	}
	health, valid := learner.Read(lease, query, clock.Load())
	if !valid {
		t.Fatal("actual target outcome did not enter target-only learner")
	}
	ranker, err := routing.PrepareScopedNativeRank(collection.Planning().Profile, collection.Planning().Generation, collection.Planning().Behavior, query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, err := routing.RoutePlanTargetMatchKey(query.Target.Identity)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: binding.ValidUntilUnixMS,
		Network: collection.Planning().Network, MatchKey: match, Health: health.Health,
		HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS})
	if err != nil || decision.OrderedCandidateIdentities[0] != query.Candidates[1].Identity {
		t.Fatal("existing single Rank did not use exact scoped target facts", decision, err)
	}
	for _, change := range []func(*RuntimeEnhancementTargetQuery){
		func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Value = "same-ip-other.example" },
		func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Port++ },
		func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Protocol = routing.TargetUDP },
		func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Family = routing.TargetFamilyIPv6 },
		func(q *RuntimeEnhancementTargetQuery) { q.BindingOrdinal++ },
		func(q *RuntimeEnhancementTargetQuery) { q.OriginalAdapter = "DIRECT" },
	} {
		other := query
		change(&other)
		if _, ok := learner.private.key(lease, other, clock.Load()); ok {
			t.Fatal("target consent broadened to another endpoint, rule, group or protocol")
		}
	}
	metadata := lease.Binding()
	metadata.Scope.Target.Value = "caller-mutated.example"
	if lease.Binding().Scope.Target.Value != req.Target.Value || !lease.Current() {
		t.Fatal("read metadata changed private exact-target authority")
	}
}

func TestEnhancementTargetPreviewRejectsWrongFirstMatchIdentityAndMissingNativeSource(t *testing.T) {
	for _, reason := range []string{"missing_facet", "unknown_reference", "wrong_target", "wrong_port", "wrong_protocol", "wrong_family", "missing_dns_identity", "expired_dns", "wrong_first_rule", "earlier_reject", "changed_parent", "unknown_descriptor", "unpermitted_within_node", "noncanonical", "local_domain", "private_ip"} {
		t.Run(reason, func(t *testing.T) {
			svc, req, reader, now := enhancementTargetReviewFixture(t, nil)
			switch reason {
			case "missing_facet":
				svc.stateStore().runtimeCatalogAccepted.Reader = reader.enhancementExecutionTestReader
			case "unknown_reference":
				req.ObservationReference = "caller-invented-reference"
			case "wrong_target":
				req.Target.Value = "shared-ip-other.example"
			case "wrong_port":
				req.Target.Port++
			case "wrong_protocol":
				req.Target.Protocol = routing.TargetUDP
			case "wrong_family":
				req.Target.Family = routing.TargetFamilyIPv6
			case "missing_dns_identity":
				reader.capture.Target.Source = routing.TargetSourceDNS
			case "expired_dns":
				reader.capture.Target.Source, reader.capture.Target.DNSValidUntilUnixMS = routing.TargetSourceDNS, now.UnixMilli()
			case "wrong_first_rule":
				reader.capture.Rule = reader.runtimeCatalogTestReader.capture.Rules[1]
				reader.valid = false
			case "earlier_reject":
				reader.capture.Rule.Disposition = routing.RouteCatalogReject
			case "changed_parent":
				reader.capture.EnhancementCaptureID = "different-parent"
			case "unknown_descriptor":
				reader.capture.Rule.RuleDescriptorKnown = false
			case "unpermitted_within_node":
				reader.capture.Rule = reader.runtimeCatalogTestReader.capture.Rules[1]
			case "noncanonical":
				req.Target.Value = "A.Example."
			case "local_domain":
				req.Target.Value = "printer.local"
			case "private_ip":
				req.Target = routing.TargetIdentity{Kind: routing.TargetIPv4, Value: "192.168.1.10", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv4}
			}
			before := cloneStateFile(svc.stateStore().state)
			if review, err := svc.PreviewEnhancementTargetGrant(context.Background(), req); err == nil || review.ReviewID != "" ||
				!reflect.DeepEqual(before, svc.stateStore().state) || len(svc.stateStore().enhancementGrantCommitted) != 0 {
				t.Fatal("unverified target first-match assertion created consent", review, err)
			}
		})
	}
}

func TestEnhancementTargetReviewNativeWitnessSourceABAAndDeadlineCannotRevive(t *testing.T) {
	for _, reason := range []string{"native_witness", "rule_change", "owner", "deadline", "target_fact"} {
		t.Run(reason, func(t *testing.T) {
			svc, req, reader, now := enhancementTargetReviewFixture(t, nil)
			review, err := svc.PreviewEnhancementTargetGrant(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			store := svc.stateStore()
			lease := store.enhancementGrantPreviews[review.ReviewID]
			original := *cloneEnhancementTargetCapture(&reader.capture)
			later := max(time.Now().UnixMilli()+1, now.UnixMilli()+1)
			switch reason {
			case "native_witness":
				reader.valid = false
			case "rule_change":
				store.runtimeCatalogAccepted.NativeRules[0].RuleIndex++
			case "owner":
				reader.capture.Publication.OwnerEpoch = "other-owner"
			case "deadline":
				later = review.ValidUntilUnixMS
			case "target_fact":
				reader.capture.Target.Identity.Port++
			}
			if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, time.UnixMilli(later)); err == nil {
				t.Fatal("changed target witness passed terminal consent validation")
			}
			reader.capture, reader.valid = original, true
			store.runtimeCatalogAccepted.NativeRules[0] = original.Rule
			if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, time.UnixMilli(max(now.UnixMilli()+2, time.Now().UnixMilli()))); err == nil {
				t.Fatal("retired target review revived after source/clock ABA")
			}
		})
	}
}

func TestEnhancementTargetRestartDesiredRecordsAndJournalReplayRemainInert(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	svc, req, _, _ := enhancementTargetReviewFixture(t, store)
	outcome, command := enhancementTargetConfirm(t, svc, req, 897101)
	state := cloneStateFile(store.state)
	if len(state.EnhancementGrants.Slots) != 1 || state.EnhancementGrants.Slots[0].Record.Scope.Target == nil {
		t.Fatal("target metadata not persisted")
	}
	if replay, err := svc.ExecuteCoreMutation(context.Background(), command); err != nil || !replay.Replayed {
		t.Fatal(replay, err)
	}
	store.enhancementGrantCommitted = nil
	if replay, err := svc.ExecuteCoreMutation(context.Background(), command); err != nil || !replay.Replayed || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("terminal replay restored target authority", replay, err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	fresh, err := newFileStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	freshService := newServiceWithStore(fresh)
	t.Cleanup(func() { _ = freshService.Close() })
	if !reflect.DeepEqual(state.EnhancementGrants, fresh.state.EnhancementGrants) || len(fresh.enhancementGrantCommitted) != 0 || len(fresh.enhancementGrantPreviews) != 0 {
		t.Fatal("restart lost protected desired target metadata or minted private authority")
	}
	encoded, _ := json.Marshal(state.EnhancementGrants.Slots[0].Record)
	if strings.Contains(string(encoded), "ObservationReference") || strings.Contains(string(encoded), "native-target-capture") {
		t.Fatal("private match custody persisted as grant")
	}
	if outcome.EnhancementGrant.RecordID == "" || (&RuntimeEnhancementExecutionLease{}).Current() {
		t.Fatal("literal execution unexpectedly current")
	}
}

func TestEnhancementTargetChoicesStableVisibleProjectionCASExpiryAndAmbiguousOccurrences(t *testing.T) {
	svc, req, reader, now := enhancementTargetReviewFixture(t, nil)
	second := *cloneEnhancementTargetCapture(&reader.capture)
	second.CaptureID, second.ObservationReference = "native-target-capture-2", "actual-observed-match-2"
	// An identical endpoint can have a distinct actual UID/source/subrule
	// occurrence. Never silently pick the latest one for the user's review.
	second.Rule = reader.runtimeCatalogTestReader.capture.Rules[2]
	second.ValidUntilUnixMS = now.Add(5 * time.Second).UnixMilli()
	reader.choices = append(reader.choices, second)
	request := EnhancementTargetChoicesRequest{ProfileID: req.ProfileID, ExpectedStateVersion: req.ExpectedStateVersion,
		ExpectedConfigurationRevision: req.ExpectedConfigurationRevision, CatalogIdentitySHA256: req.CatalogIdentitySHA256, Limit: 1, Target: &req.Target}
	first, err := svc.readEnhancementTargetChoices(context.Background(), request, func() time.Time { return now.Add(time.Millisecond) })
	if err != nil || first.TotalChoices != 2 || first.NextOffset != 1 || len(first.Choices) != 1 {
		t.Fatal(first, err)
	}
	request.Offset, request.ExpectedChoicesRevision = 1, &first.ChoicesRevision
	page, err := svc.readEnhancementTargetChoices(context.Background(), request, func() time.Time { return now.Add(2 * time.Millisecond) })
	if err != nil || page.TotalChoices != 2 || page.ChoicesRevision != first.ChoicesRevision || page.Choices[0].ObservationReference == first.Choices[0].ObservationReference || page.Choices[0].Rule.RuleFingerprint == first.Choices[0].Rule.RuleFingerprint {
		t.Fatal("time-only read changed revision or aliased real ambiguous target occurrences", page, err)
	}
	if _, err := svc.readEnhancementTargetChoices(context.Background(), request, func() time.Time { return now.Add(6 * time.Second) }); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatal("expiry did not fence continuation offsets", err)
	}
	request.Offset, request.ExpectedChoicesRevision = 0, nil
	newView, err := svc.readEnhancementTargetChoices(context.Background(), request, func() time.Time { return now.Add(6 * time.Second) })
	if err != nil || newView.TotalChoices != 1 || newView.ChoicesRevision == first.ChoicesRevision || reader.capture.ValidUntilUnixMS != first.Choices[0].ValidUntilUnixMS {
		t.Fatal("fresh read renewed target/DNS deadline or hid projection change", newView, err)
	}
	request.Offset = 1
	if _, err := svc.ReadEnhancementTargetChoices(context.Background(), request); err == nil {
		t.Fatal("unfenced target continuation accepted")
	}
	if len(svc.stateStore().state.EnhancementGrants.Slots) != 0 || len(svc.stateStore().enhancementGrantPreviews) != 0 {
		t.Fatal("choice read granted permission")
	}
}

func TestEnhancementTargetChoicesArrivalFilterAndDisplayedNativeFactsFenceContinuations(t *testing.T) {
	for _, change := range []string{"arrival", "filter", "displayed_native_rule"} {
		t.Run(change, func(t *testing.T) {
			svc, request, reader, now := enhancementTargetReviewFixture(t, nil)
			req := EnhancementTargetChoicesRequest{ProfileID: request.ProfileID, ExpectedStateVersion: request.ExpectedStateVersion,
				ExpectedConfigurationRevision: request.ExpectedConfigurationRevision, CatalogIdentitySHA256: request.CatalogIdentitySHA256, Limit: 1}
			first, err := svc.readEnhancementTargetChoices(context.Background(), req, func() time.Time { return now.Add(time.Millisecond) })
			if err != nil {
				t.Fatal(err)
			}
			req.Offset, req.ExpectedChoicesRevision = 1, &first.ChoicesRevision
			switch change {
			case "arrival":
				additional := *cloneEnhancementTargetCapture(&reader.capture)
				additional.CaptureID, additional.ObservationReference = "new-arrival-capture", "new-actual-observation"
				reader.choices = append(reader.choices, additional)
			case "filter":
				req.Target = &request.Target
			case "displayed_native_rule":
				// Same visible endpoint/ref is not permission to conceal changed
				// descriptor facts. Source disagreement is an error, not a guessed
				// row freshly read from a different catalog for rendering.
				reader.choices[0].Rule.RuleIndex++
			}
			if _, err := svc.readEnhancementTargetChoices(context.Background(), req, func() time.Time { return now.Add(2 * time.Millisecond) }); err == nil {
				t.Fatal("changed visible projection accepted an old offset fence")
			}
		})
	}
}

func TestEnhancementTargetPublicReviewPreservesCanonicalHostProvenanceAndIndependentDNSDeadline(t *testing.T) {
	for _, test := range []struct {
		name       string
		source     routing.TargetSource
		confidence routing.TargetConfidence
		finite     bool
	}{
		{"static-hosts-observed", routing.TargetSourceHosts, routing.TargetConfidenceObserved, false},
		{"static-hosts-corroborated", routing.TargetSourceHosts, routing.TargetConfidenceCorroborated, false},
		{"static-hosts-current-mapping", routing.TargetSourceHosts, routing.TargetConfidenceCurrentMapping, false},
		{"hosts-finite-answer", routing.TargetSourceHosts, routing.TargetConfidenceCorroborated, true},
		{"dns-finite-answer", routing.TargetSourceDNS, routing.TargetConfidenceCorroborated, true},
		{"fake-ip-current-mapping-no-invented-ttl", routing.TargetSourceFakeIP, routing.TargetConfidenceCurrentMapping, false},
		{"sniffed-observed", routing.TargetSourceSniffed, routing.TargetConfidenceObserved, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, req, reader, now := enhancementTargetReviewFixture(t, nil)
			reader.capture.Target.Source, reader.capture.Target.Confidence = test.source, test.confidence
			if test.finite {
				reader.capture.Target.DNSValidUntilUnixMS = now.Add(10 * time.Second).UnixMilli()
				reader.capture.ValidUntilUnixMS = reader.capture.Target.DNSValidUntilUnixMS
			}
			reader.choices = nil
			original := reader.capture
			review, err := svc.PreviewEnhancementTargetGrant(context.Background(), req)
			if err != nil || review.ValidUntilUnixMS != original.ValidUntilUnixMS || !reflect.DeepEqual(original, reader.capture) {
				t.Fatal("canonical actual host provenance rejected or original DNS deadline changed", review, err)
			}
			if test.finite {
				lease := svc.stateStore().enhancementGrantPreviews[review.ReviewID]
				if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), svc.stateStore(), lease, time.UnixMilli(original.Target.DNSValidUntilUnixMS)); err == nil {
					t.Fatal("target review survived its independent original DNS deadline")
				}
			}
		})
	}
}
