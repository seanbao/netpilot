package appservice

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type temporaryScopedComparisonTestWitness struct {
	current bool
	facts   RuntimeTemporaryTargetScopedComparisonFacts
}

func (w *temporaryScopedComparisonTestWitness) NativeCurrent() bool { return w.current }
func (w *temporaryScopedComparisonTestWitness) Facts() RuntimeTemporaryTargetScopedComparisonFacts {
	return w.facts
}

type temporaryScopedComparisonTestPort struct {
	*temporaryScopedTestPort
	comparison          *temporaryScopedComparisonTestWitness
	prepareCalls        int
	recordPrepareCalls  int
	now                 func() time.Time
	onComparisonPrepare func()
}

func (p *temporaryScopedComparisonTestPort) ReadRuntimeTemporaryTargetScopedComparison(_ context.Context, reference string) (RuntimeTemporaryTargetScopedComparisonWitness, error) {
	if reference != p.comparison.facts.ComparisonReference {
		return nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	return p.comparison, nil
}

func (p *temporaryScopedComparisonTestPort) prepareCurrent(grant *RuntimeEnhancementExecutionLease, until int64) (RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if grant == nil || !grant.Current() || !p.current {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	now := time.Now()
	if p.now != nil {
		now = p.now()
	}
	b := grant.Binding()
	p.grant = grant
	p.facts.CatalogCaptureID, p.facts.EnhancementCaptureID = b.CatalogCaptureID, b.CaptureID
	p.facts.IssuedAtUnixMS = max(now.UnixMilli(), b.IssuedAtUnixMS)
	p.facts.ValidUntilUnixMS = min(now.UnixMilli()+30_000, b.ValidUntilUnixMS, until)
	return p.temporaryScopedTestPort, nil
}

func (p *temporaryScopedComparisonTestPort) PrepareRuntimeTemporaryTargetScopedComparison(_ context.Context, req RuntimeTemporaryTargetScopedComparisonPrepareRequest) (RuntimeTemporaryTargetScopedPreparedWitness, error) {
	p.prepareCalls++
	if p.onComparisonPrepare != nil {
		p.onComparisonPrepare()
	}
	if p.comparison == nil || !p.comparison.current || req.ComparisonReference != p.comparison.facts.ComparisonReference ||
		req.SelectedCandidateReference != p.comparison.facts.SelectedCandidateReference || req.ObservationReference != p.facts.ObservationReference || req.Target != p.facts.Target.Identity {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	return p.prepareCurrent(req.Grant, p.comparison.facts.ValidUntilUnixMS)
}

func (p *temporaryScopedComparisonTestPort) PrepareRuntimeTemporaryTargetScopedRecord(_ context.Context, req RuntimeTemporaryTargetScopedRecordPrepareRequest) (RuntimeTemporaryTargetScopedPreparedWitness, error) {
	p.recordPrepareCalls++
	if req.Record == nil || !req.Record.Current() {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	record := req.Record.Record()
	if record == nil || len(record.Source.VerifiedAddresses) != 1 || record.Source.VerifiedAddresses[0].VerificationIdentitySHA256 != p.comparison.facts.IdentitySHA256 {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	return p.prepareCurrent(req.Grant, record.ExpiresAtUnixMS)
}
func temporaryScopedComparisonFixture(t *testing.T, connected bool) (*Service, RuntimeTemporaryTargetRoutePreviewRequest, *temporaryScopedComparisonTestPort) {
	return temporaryScopedComparisonFixtureWithStore(t, connected, nil)
}

func temporaryScopedComparisonFixtureWithStore(t *testing.T, connected bool, store *stateStore) (*Service, RuntimeTemporaryTargetRoutePreviewRequest, *temporaryScopedComparisonTestPort) {
	t.Helper()
	svc, req, actual, reader := temporaryScopedFixtureWithSetup(t, store, func(q *EnhancementGroupGrantReviewRequest, reader *enhancementExecutionTestReader) {
		yes := true
		q.Permissions.DirectToProxy = &yes
		reader.graph.Objects[0].EffectiveMembers = append(reader.graph.Objects[0].EffectiveMembers, "n2")
		reader.graph.Objects = append(reader.graph.Objects, RuntimeEnhancementObject{ObjectID: "n2", Name: "demo-ss-1", Kind: "Shadowsocks", Complete: true,
			Direction: "proxy", RuntimeIdentity: "rn1:" + strings.Repeat("c", 32), SemanticSHA256: "sha256:" + strings.Repeat("b", 64)})
		reader.graph.ObjectCount++
	})
	selected := RuntimeTemporaryTargetScopedCandidate{CandidateReference: "native-branch:selected", Direction: "proxy", RootName: "AUTO", RootRuntimeIdentity: reader.graph.Objects[0].RuntimeIdentity,
		LeafName: "demo-ss-1", NativeChain: RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"AUTO", "demo-ss-1"}, Generations: []RuntimeEnhancementNativeChainGeneration{{ObjectIdentity: reader.graph.Objects[0].RuntimeIdentity, ChildIdentity: reader.graph.Objects[2].RuntimeIdentity, Generation: 1}}}}
	actual.facts.Candidates = append(actual.facts.Candidates, selected)
	if connected {
		actual.facts.Observation.DialOutcome = "returned_connection"
	}
	now := time.Now().UnixMilli()
	facts := RuntimeTemporaryTargetScopedComparisonFacts{ComparisonReference: "native-completed-comparison:fixture", ManualAuthorizationReference: "native-user-consent:fixture",
		ObservationReference: req.Scoped.ObservationReference, AttemptReference: actual.facts.Observation.AttemptReference,
		GrantRecordID: req.Scoped.GrantRecordID, GrantRecordSHA256: req.Scoped.GrantRecordSHA256, GrantSlotRevision: req.Scoped.GrantSlotRevision,
		Publication: actual.facts.Publication, Target: req.Scoped.Target, Rule: actual.facts.Rule, NetworkContextID: actual.facts.NetworkContextID, DNSContextID: actual.facts.DNSContextID,
		OriginalCandidateReference: actual.facts.OriginalCandidateReference, SelectedCandidateReference: selected.CandidateReference,
		DestinationIP: actual.facts.Observation.DestinationIP, StartedAtUnixMS: now, VerifiedAtUnixMS: now, ValidUntilUnixMS: now + 120_000,
		Original: routing.TargetVerificationResult{Path: actual.facts.OriginalCandidateReference, Target: req.Scoped.Target, ContextValid: true,
			Layers: []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "failed", Failure: "transport_failed"}}},
		Selected: routing.TargetVerificationResult{Path: selected.CandidateReference, Target: req.Scoped.Target, ContextValid: true, CertificateSHA256: strings.Repeat("d", 64),
			Layers: []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "verified"}}}}
	if connected {
		facts.Original.Layers = []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "failed", Failure: "certificate_invalid"}}
	}
	identity, err := RuntimeTemporaryTargetScopedComparisonIdentity(facts)
	if err != nil {
		t.Fatal(err)
	}
	facts.IdentitySHA256 = identity
	port := &temporaryScopedComparisonTestPort{temporaryScopedTestPort: actual, comparison: &temporaryScopedComparisonTestWitness{current: true, facts: facts}}
	read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target})
	if err != nil {
		t.Fatal(err)
	}
	return svc, RuntimeTemporaryTargetRoutePreviewRequest{Context: req, ExpectedSlotRevision: read.SlotRevision, SelectedCandidateReference: selected.CandidateReference,
		ComparisonReference: facts.ComparisonReference, DurationSeconds: 900}, port
}

func TestScopedTemporaryComparisonConnectedObservationRequiresReproducedLaterFailure(t *testing.T) {
	svc, req, port := temporaryScopedComparisonFixture(t, true)
	preview, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(context.Background(), req, port)
	if err != nil || preview.Scoped == nil || len(preview.Scoped.VerifiedAddresses) != 1 {
		t.Fatal(preview, err)
	}
	port.comparison.facts.Original.Layers = []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "failed", Failure: "transport_failed"}}
	port.comparison.facts.IdentitySHA256, _ = RuntimeTemporaryTargetScopedComparisonIdentity(port.comparison.facts)
	if _, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(context.Background(), req, port); err == nil {
		t.Fatal("returned business adapter was relabeled as adapter failure")
	}
}
func TestScopedTemporaryComparisonFailureCommitsExactDomainAddressConjunction(t *testing.T) {
	svc, req, port := temporaryScopedComparisonFixture(t, false)
	preview, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(context.Background(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	_, outcome := temporaryScopedApply(t, svc, preview, 898020)
	if outcome.State != MutationStateCommitted {
		t.Fatal(outcome)
	}
	r := svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records[0].Scoped
	if len(r.Source.VerifiedAddresses) != 1 || r.Source.VerifiedAddresses[0].Address != port.comparison.facts.DestinationIP ||
		r.Source.VerifiedAddresses[0].VerificationIdentitySHA256 != port.comparison.facts.IdentitySHA256 || r.ExpiresAtUnixMS-r.CreatedAtUnixMS != 900_000 {
		t.Fatal("proof widened target or replaced directive expiry", r)
	}
}
func TestScopedTemporaryComparisonSelfConsistentForeignProofRejected(t *testing.T) {
	for _, reason := range []string{"target", "destination", "actual_rule", "original_attempt", "candidate", "source", "probe_consent", "unknown_original", "deadline", "identity"} {
		t.Run(reason, func(t *testing.T) {
			svc, req, port := temporaryScopedComparisonFixture(t, false)
			p := &port.comparison.facts
			switch reason {
			case "target":
				p.Target.Value = "foreign.example"
				p.Original.Target = p.Target
				p.Selected.Target = p.Target
			case "destination":
				p.DestinationIP = "1.1.1.1"
			case "actual_rule":
				p.Rule.RuleIndex++
			case "original_attempt":
				p.AttemptReference = "foreign-attempt"
			case "candidate":
				p.SelectedCandidateReference = "foreign-candidate"
				p.Selected.Path = p.SelectedCandidateReference
			case "source":
				p.DNSContextID = "foreign-dns"
			case "probe_consent":
				p.ManualAuthorizationReference = ""
			case "unknown_original":
				p.Original.Layers[0].Outcome = "unknown"
			case "deadline":
				p.ValidUntilUnixMS = p.VerifiedAtUnixMS
			}
			p.IdentitySHA256, _ = RuntimeTemporaryTargetScopedComparisonIdentity(*p)
			if reason == "identity" {
				p.IdentitySHA256 = "sha256:" + strings.Repeat("f", 64)
			}
			if _, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(context.Background(), req, port); err == nil {
				t.Fatal("foreign or unverified proof minted conjunction")
			}
		})
	}
}
func TestScopedTemporaryComparisonLostAfterPreviewRejectsCommitWithoutDowngrade(t *testing.T) {
	svc, req, port := temporaryScopedComparisonFixture(t, false)
	preview, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(context.Background(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	port.comparison.current = false
	_, outcome := temporaryScopedApply(t, svc, preview, 898021)
	if outcome.State != MutationStateRejectedTerminal || svc.stateStore().state.RuntimeTemporaryTargetRoutes != nil {
		t.Fatal("lost comparison downgraded to domain-only directive", outcome)
	}
}

func TestScopedTemporaryReviewNearCaptureBoundary(t *testing.T) {
	for _, mode := range []string{"closing", "stable", "refresh_failed", "expired_proof", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			svc, req, port := temporaryScopedComparisonFixture(t, false)
			reader := svc.stateStore().runtimeCatalogAccepted.Reader.(*enhancementExecutionTestReader)
			now := time.Now()
			if mode != "stable" {
				reader.graph.ValidUntilUnixMS = now.Add(2 * time.Second).UnixMilli()
			}
			old := cloneEnhancementReviewCapture(reader.graph)
			reader.fresh = cloneEnhancementReviewCapture(reader.graph)
			reader.fresh.CaptureID = strings.Repeat("4", 32)
			reader.fresh.IssuedAtUnixMS = now.UnixMilli()
			reader.fresh.ValidUntilUnixMS = now.Add(30 * time.Second).UnixMilli()
			proof := port.comparison.facts
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch mode {
			case "refresh_failed":
				reader.refreshError = ErrRuntimeCatalogSource
			case "expired_proof":
				port.comparison.facts.ValidUntilUnixMS = now.UnixMilli()
				port.comparison.facts.IdentitySHA256, _ = RuntimeTemporaryTargetScopedComparisonIdentity(port.comparison.facts)
			case "cancelled":
				cancel()
			}
			preview, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(ctx, req, port)
			switch mode {
			case "closing":
				if err != nil || preview.Scoped == nil || reader.refreshes != 1 || preview.Scoped.Grant.CaptureID != reader.fresh.CaptureID || preview.ValidUntilUnixMS <= old.ValidUntilUnixMS || preview.ValidUntilUnixMS > reader.fresh.ValidUntilUnixMS ||
					preview.ValidUntilUnixMS > proof.ValidUntilUnixMS || preview.Scoped.Grant.RecordID != proof.GrantRecordID || preview.Scoped.Grant.SlotRevision != proof.GrantSlotRevision || port.comparison.facts.ValidUntilUnixMS != proof.ValidUntilUnixMS || port.prepareCalls != 1 {
					t.Fatalf("new review reused a closing window or changed consent: refreshes=%d remaining=%dms err=%v", reader.refreshes, preview.ValidUntilUnixMS-now.UnixMilli(), err)
				}
			case "stable":
				if err != nil || preview.Scoped == nil || reader.refreshes != 0 || preview.Scoped.Grant.CaptureID != old.CaptureID || preview.ValidUntilUnixMS > old.ValidUntilUnixMS {
					t.Fatal("still-current review metadata was replaced", err)
				}
			default:
				want := 0
				if mode == "refresh_failed" {
					want = 1
				}
				if err == nil || reader.refreshes != want || preview.Scoped != nil || port.prepareCalls != 0 {
					t.Fatal("unavailable proof or caller obtained new authority", err, reader.refreshes)
				}
			}
		})
	}
}
