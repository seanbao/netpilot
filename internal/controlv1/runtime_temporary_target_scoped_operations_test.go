package controlv1

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// A trusted in-process test port, not a native actor/socket/VPN claim. All
// permissions are nevertheless created by the actual public review+journal.
type scopedTemporaryControlWitness struct {
	port  *scopedTemporaryControlPort
	grant *appservice.RuntimeEnhancementExecutionLease
	facts appservice.RuntimeTemporaryTargetScopedPreparedFacts
}
type scopedTemporaryControlPort struct {
	f        *enhancementControlFixture
	current  bool
	reads    int
	observed int64
}

type scopedTemporaryControlComparison struct {
	facts   appservice.RuntimeTemporaryTargetScopedComparisonFacts
	current bool
}

func (w *scopedTemporaryControlComparison) NativeCurrent() bool { return w.current }
func (w *scopedTemporaryControlComparison) Facts() appservice.RuntimeTemporaryTargetScopedComparisonFacts {
	return w.facts
}

// Public proof-only requests contain no fabricated Scoped/DNS/branch DTO.
// The trusted test port stands for an actual ledger; it proves the protocol
// and Core join, not native source authenticity or device execution.
func TestScopedTemporaryPublicComparisonOnlyPreviewAndApplyAfterObservationExpires(t *testing.T) {
	f, p, q := newScopedTemporaryControlFixture(t)
	version, err := modelStateVersion(q.Scoped.ExpectedStateVersion)
	if err != nil {
		t.Fatal(err)
	}
	grant, err := f.svc.IssueRuntimeEnhancementExecution(t.Context(), appservice.RuntimeEnhancementBindingRequest{
		ProfileID: q.ProfileId, RecordID: q.Scoped.GrantRecordId, ExpectedStateVersion: version,
		ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: q.Scoped.CatalogIdentitySha256})
	if err != nil {
		t.Fatal(err)
	}
	target, err := modelRuntimeTargetIdentity(q.Scoped.Target)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := p.prepare(t.Context(), appservice.RuntimeTemporaryTargetScopedPrepareRequest{ObservationReference: q.Scoped.ObservationReference, Target: target, Grant: grant})
	if err != nil {
		t.Fatal(err)
	}
	facts := prepared.Facts()
	now := time.Now().UnixMilli()
	facts.OriginalObservedAtUnixMS, facts.ObservationValidUntilUnixMS = now-45_000, now-15_000
	facts.Observation.StartedAtUnixMS, facts.Observation.SettledAtUnixMS = now-44_999, now-44_998
	b := grant.Binding()
	proof := &scopedTemporaryControlComparison{current: true, facts: appservice.RuntimeTemporaryTargetScopedComparisonFacts{
		ComparisonReference: "fixture-comparison:completed", ManualAuthorizationReference: "fixture-consent:explicit",
		ObservationReference: facts.ObservationReference, AttemptReference: facts.Observation.AttemptReference,
		GrantRecordID: b.RecordID, GrantRecordSHA256: b.RecordSHA256, GrantSlotRevision: b.SlotRevision,
		Publication: facts.Publication, Target: target, Rule: facts.Rule, NetworkContextID: facts.NetworkContextID, DNSContextID: facts.DNSContextID,
		OriginalCandidateReference: facts.OriginalCandidateReference, SelectedCandidateReference: facts.Candidates[1].CandidateReference,
		DestinationIP: facts.Observation.DestinationIP, StartedAtUnixMS: now - 44_000, VerifiedAtUnixMS: now - 43_000, ValidUntilUnixMS: now + 77_000,
		Original: routing.TargetVerificationResult{Path: facts.OriginalCandidateReference, Target: target, ContextValid: true,
			Layers: []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "failed", Failure: "transport_failed"}}},
		Selected: routing.TargetVerificationResult{Path: facts.Candidates[1].CandidateReference, Target: target, ContextValid: true, CertificateSHA256: strings.Repeat("d", 64),
			Layers: []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "verified"}}},
	}}
	proof.facts.IdentitySHA256, err = appservice.RuntimeTemporaryTargetScopedComparisonIdentity(proof.facts)
	if err != nil {
		t.Fatal(err)
	}
	prepares := 0
	f.e.TemporaryTargetReader = runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{
		PrepareScoped: func(context.Context, appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
			t.Fatal("public comparison path attempted expired ordinary preparation")
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		},
		ReadScopedComparison: func(_ context.Context, ref string) (appservice.RuntimeTemporaryTargetScopedComparisonWitness, error) {
			if ref != proof.facts.ComparisonReference {
				return nil, appservice.ErrRuntimeTemporaryTargetRouteObservation
			}
			return proof, nil
		},
		PrepareComparison: func(_ context.Context, r appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
			prepares++
			if r.ComparisonReference != proof.facts.ComparisonReference || r.SelectedCandidateReference != proof.facts.SelectedCandidateReference ||
				r.Target != target || r.ObservationReference != facts.ObservationReference || r.Grant == nil || !r.Grant.Current() {
				return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
			}
			value := facts
			binding := r.Grant.Binding()
			value.CatalogCaptureID, value.EnhancementCaptureID = binding.CatalogCaptureID, binding.CaptureID
			value.IssuedAtUnixMS = max(time.Now().UnixMilli(), binding.IssuedAtUnixMS)
			value.ValidUntilUnixMS = min(value.IssuedAtUnixMS+30_000, binding.ValidUntilUnixMS, proof.facts.ValidUntilUnixMS)
			return &scopedTemporaryControlWitness{port: p, grant: r.Grant, facts: value}, nil
		},
	})
	q.Scoped = nil
	q.ComparisonReference, q.SelectedCandidateReference, q.DurationSeconds = proof.facts.ComparisonReference, proof.facts.SelectedCandidateReference, 900
	envelope := coreReadEnvelopeForTest(time.Now(), "proof-only-preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: q}})
	response := executeEnvelopeForTest(t, f.e, envelope)
	value := response.GetExecute().GetPreviewRuntimeTemporaryTargetRoute()
	if response.GetError() != nil || value == nil || value.Scoped == nil || value.PreviewId == "" || prepares != 1 ||
		value.Scoped.OriginalObservedAtUnixMs != facts.OriginalObservedAtUnixMS ||
		value.Scoped.ObservationValidUntilUnixMs != facts.ObservationValidUntilUnixMS ||
		value.Scoped.ValidUntilUnixMs <= facts.ObservationValidUntilUnixMS || len(value.Scoped.VerifiedAddresses) != 1 {
		t.Fatal("proof-only public request did not join current short custody", response, prepares)
	}
	out := executeEnvelopeForTest(t, f.e, scopedTemporaryCommand(t, &pb.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: q.ProfileId,
		ExpectedSlotRevision: value.SlotRevision, PreviewId: value.PreviewId, PreviewSha256: value.PreviewSha256}, 982080))
	if result := out.GetExecute().GetApplyRuntimeTemporaryTargetRoute(); out.GetError() != nil || result == nil || result.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("public proof-only preview could not commit its exact original handle", out)
	}
	for _, mutate := range []func(*pb.PreviewRuntimeTemporaryTargetRouteRequest){
		func(q *pb.PreviewRuntimeTemporaryTargetRouteRequest) { q.ComparisonReference = "unknown-proof" },
		func(q *pb.PreviewRuntimeTemporaryTargetRouteRequest) { q.SelectedCandidateReference = "" },
		func(q *pb.PreviewRuntimeTemporaryTargetRouteRequest) {
			q.Observation = &pb.RuntimeTemporaryTargetObservationRef{}
		},
	} {
		bad := proto.Clone(q).(*pb.PreviewRuntimeTemporaryTargetRouteRequest)
		mutate(bad)
		before := prepares
		response := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "bad-proof-only", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: bad}}))
		if response.GetError() == nil || prepares != before {
			t.Fatal("invalid proof-only request reached actor preparation", response, prepares, before)
		}
	}
}

type scopedTemporaryControlInstallation struct {
	facts  appservice.RuntimeTemporaryTargetScopedInstallationFacts
	leases []*appservice.RuntimeTemporaryTargetScopedExecutionLease
}

func (*scopedTemporaryControlInstallation) NativeCurrent() bool { return true }
func (w *scopedTemporaryControlInstallation) Facts() appservice.RuntimeTemporaryTargetScopedInstallationFacts {
	return w.facts
}
func (w *scopedTemporaryControlInstallation) Installed() []*appservice.RuntimeTemporaryTargetScopedExecutionLease {
	return w.leases
}

type scopedTemporaryControlUse struct {
	lease *appservice.RuntimeTemporaryTargetScopedExecutionLease
	facts appservice.RuntimeTemporaryTargetScopedUseFacts
}

func (*scopedTemporaryControlUse) NativeCurrent() bool { return true }
func (w *scopedTemporaryControlUse) Execution() *appservice.RuntimeTemporaryTargetScopedExecutionLease {
	return w.lease
}
func (w *scopedTemporaryControlUse) Facts() appservice.RuntimeTemporaryTargetScopedUseFacts {
	return w.facts
}

func (w *scopedTemporaryControlWitness) NativeCurrent() bool { return w.port.current }
func (w *scopedTemporaryControlWitness) Grant() *appservice.RuntimeEnhancementExecutionLease {
	return w.grant
}
func (w *scopedTemporaryControlWitness) Facts() appservice.RuntimeTemporaryTargetScopedPreparedFacts {
	return w.facts
}
func (p *scopedTemporaryControlPort) prepare(ctx context.Context, req appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	p.reads++
	if ctx.Err() != nil || !p.current || req.Grant == nil || !req.Grant.Current() || req.ObservationReference != "fixture-native-observed:temporary" {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	b := req.Grant.Binding()
	root := p.f.reader.graph.Objects[0].RuntimeIdentity
	branch := func(ref, direction, leaf string, child int) appservice.RuntimeTemporaryTargetScopedCandidate {
		return appservice.RuntimeTemporaryTargetScopedCandidate{CandidateReference: ref, Direction: direction, RootName: "AUTO",
			RootRuntimeIdentity: root, LeafName: leaf, NativeChain: appservice.RuntimeEnhancementTargetNativeChainMetadata{
				AdapterChain: []string{"AUTO", leaf}, Generations: []appservice.RuntimeEnhancementNativeChainGeneration{{
					ObjectIdentity: root, ChildIdentity: p.f.reader.graph.Objects[child].RuntimeIdentity, Generation: 1}}}}
	}
	now := time.Now().UnixMilli()
	rule := p.f.reader.catalog.Rules[2]
	rule.Dependencies = append([]routing.RouteCatalogDependency{}, rule.Dependencies...)
	facts := appservice.RuntimeTemporaryTargetScopedPreparedFacts{SchemaVersion: 1, CaptureReference: "fixture-native-prepared:temporary",
		ObservationReference: req.ObservationReference, Target: routing.TargetDescriptor{Identity: req.Target, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
		Rule: rule, Publication: b.Publication, CatalogCaptureID: b.CatalogCaptureID, EnhancementCaptureID: b.CaptureID,
		NetworkContextID: "fixture-network:original", DNSContextID: "fixture-dns:original", IssuedAtUnixMS: now, ValidUntilUnixMS: min(b.ValidUntilUnixMS, p.observed+30_000),
		OriginalObservedAtUnixMS: p.observed, ObservationValidUntilUnixMS: p.observed + 30_000,
		Candidates:                 []appservice.RuntimeTemporaryTargetScopedCandidate{branch("fixture-branch:original", "direct", "DIRECT", 1), branch("fixture-branch:selected", "proxy", "demo", 2)},
		OriginalCandidateReference: "fixture-branch:original", OriginalDirection: "direct",
		Observation: appservice.RuntimeTemporaryTargetScopedObservation{AttemptReference: "fixture-native-settled:temporary",
			StartedAtUnixMS: p.observed, SettledAtUnixMS: p.observed, DialOutcome: "failed", OriginalDestinationIP: "93.184.216.34", DestinationIP: "93.184.216.34"}}
	return &scopedTemporaryControlWitness{port: p, grant: req.Grant, facts: facts}, nil
}

func newScopedTemporaryControlFixture(t *testing.T) (*enhancementControlFixture, *scopedTemporaryControlPort, *pb.PreviewRuntimeTemporaryTargetRouteRequest) {
	t.Helper()
	f := newEnhancementControlFixture(t, true)
	q := f.previewRequest(true)
	q.Permissions.DirectToProxy = proto.Bool(true) // Separate explicit direction permission.
	review := f.preview(t, q)
	confirmed := executeEnvelopeForTest(t, f.e, enhancementControlConfirm(t, review, 982001)).GetExecute().GetConfirmEnhancementGrant()
	if confirmed == nil || confirmed.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("public grant confirmation failed", confirmed)
	}
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	version, err := stateVersionMessage(config.StateVersion)
	if err != nil {
		t.Fatal(err)
	}
	p := &scopedTemporaryControlPort{f: f, current: true, observed: time.Now().UnixMilli()}
	f.e.TemporaryTargetReader = runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{PrepareScoped: p.prepare})
	target := &pb.RuntimeTargetIdentity{Kind: "domain", Value: "temporary.example", Port: 443, Protocol: "tcp", Family: "any"}
	read := executeEnvelopeForTest(t, f.e, scopedTemporaryReadEnvelope(f.profile, target)).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if read == nil || read.SlotRevision == "" {
		t.Fatal("public empty target read failed", read)
	}
	return f, p, &pb.PreviewRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedSlotRevision: read.SlotRevision, Scoped: &pb.RuntimeTemporaryTargetScopedReference{ExpectedStateVersion: version,
			CatalogIdentitySha256: f.choices.CatalogIdentitySha256, ObservationReference: "fixture-native-observed:temporary", Target: target,
			GrantRecordId: confirmed.Result.RecordId, GrantRecordRevision: confirmed.Result.Revision,
			GrantRecordSha256: confirmed.Result.RecordSha256, GrantSlotRevision: confirmed.Result.SlotRevision}}
}

func scopedTemporaryReadEnvelope(profile string, target *pb.RuntimeTargetIdentity) *pb.RequestEnvelope {
	return coreReadEnvelopeForTest(time.Now(), "scoped-temporary-read", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeTemporaryTargetRoute{
		ReadRuntimeTemporaryTargetRoute: &pb.ReadRuntimeTemporaryTargetRouteRequest{Selector: &pb.ReadRuntimeTemporaryTargetRouteRequest_TargetSlot{
			TargetSlot: &pb.RuntimeTemporaryTargetSlotSelector{ProfileId: profile, Target: target}}}}})
}
func scopedTemporaryCommand(t *testing.T, payload proto.Message, nonce int) *pb.RequestEnvelope {
	t.Helper()
	execute := &pb.ExecuteRequest{}
	operation := pb.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
	switch q := payload.(type) {
	case *pb.ApplyRuntimeTemporaryTargetRouteRequest:
		execute.Operation = &pb.ExecuteRequest_ApplyRuntimeTemporaryTargetRoute{ApplyRuntimeTemporaryTargetRoute: q}
	case *pb.RevokeRuntimeTemporaryTargetRouteRequest:
		operation = pb.Operation_OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE
		execute.Operation = &pb.ExecuteRequest_RevokeRuntimeTemporaryTargetRoute{RevokeRuntimeTemporaryTargetRoute: q}
	default:
		t.Fatalf("unexpected scoped temporary payload %T", payload)
	}
	canonical, err := CanonicalMutationPayload(payload)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	created, expires := now.Add(-time.Minute).UnixMilli(), now.Add(time.Hour).UnixMilli()
	envelope := coreReadEnvelopeForTest(now, "scoped-temporary-mutation", execute)
	envelope.MutationRef = &pb.MutationRef{Operation: operation, LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce),
		PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)), CreatedUnixMs: created, ExpiresUnixMs: expires}
	return envelope
}
func executeScopedTemporaryForTest(t *testing.T, f *enhancementControlFixture, name string, envelope *pb.RequestEnvelope) *pb.ResponseEnvelope {
	t.Helper()
	raw := f.e.Execute(context.Background(), marshalEnvelopeForTest(t, envelope))
	response := &pb.ResponseEnvelope{}
	if err := proto.Unmarshal(raw, response); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("NETPILOT_SCOPED_TEMPORARY_EXPORT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for suffix, bytes := range map[string][]byte{"request.pb": marshalEnvelopeForTest(t, envelope), "response.pb": raw} {
			if err := os.WriteFile(filepath.Join(dir, name+"."+suffix), bytes, 0600); err != nil {
				t.Fatal(err)
			}
		}
		for suffix, message := range map[string]proto.Message{"request.json": envelope, "response.json": response} {
			bytes, err := (protojson.MarshalOptions{Indent: "  "}).Marshal(message)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name+"."+suffix), bytes, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return response
}

func TestScopedTemporaryBinaryPublicPreviewApplyReplayQueryReadOfflineRevoke(t *testing.T) {
	f, port, q := newScopedTemporaryControlFixture(t)
	grantBefore := proto.Clone(f.read(t).Slots[0].Record)
	baseline, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	previewEnvelope := func(q *pb.PreviewRuntimeTemporaryTargetRouteRequest) *pb.RequestEnvelope {
		return coreReadEnvelopeForTest(time.Now(), "scoped-temporary-preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: q}})
	}
	choiceEnvelope := executeScopedTemporaryForTest(t, f, "candidates-only", previewEnvelope(q))
	if choiceEnvelope.GetError() != nil {
		t.Fatal("public scoped preview failed", choiceEnvelope)
	}
	choices := choiceEnvelope.GetExecute().GetPreviewRuntimeTemporaryTargetRoute()
	if choices == nil || choices.Scoped == nil || len(choices.Scoped.Candidates) != 2 || choices.Scoped.SelectedCandidate != nil || choices.PreviewId != "" || choices.Authority != nil || choices.SelectedPath != nil {
		t.Fatal("scoped candidates fabricated legacy authority or an executable preview", choices)
	}
	if choiceEnvelope.GetCompletedUnixMs() < choices.Scoped.IssuedAtUnixMs || choiceEnvelope.GetCompletedUnixMs() >= choices.Scoped.ValidUntilUnixMs {
		t.Fatal("real response completion predates actual preparation or extends its original deadline", choiceEnvelope)
	}
	q.SelectedCandidateReference = "fixture-branch:selected"
	selected := executeScopedTemporaryForTest(t, f, "selected-preview", previewEnvelope(q)).GetExecute().GetPreviewRuntimeTemporaryTargetRoute()
	if selected == nil || selected.Scoped == nil || selected.Scoped.SelectedCandidate.GetCandidateReference() != q.SelectedCandidateReference || selected.PreviewId == "" || selected.Authority != nil || selected.MatchScope != nil || len(selected.Candidates) != 0 {
		t.Fatal("selected native branch did not produce a separate scoped lease", selected)
	}
	apply := scopedTemporaryCommand(t, &pb.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, PreviewId: selected.PreviewId,
		PreviewSha256: selected.PreviewSha256, ExpectedSlotRevision: selected.SlotRevision}, 982002)
	committed := executeScopedTemporaryForTest(t, f, "apply", apply).GetExecute().GetApplyRuntimeTemporaryTargetRoute()
	if committed == nil || committed.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("scoped apply failed", committed)
	}
	port.current = false // Replay/query/revoke must not renew or need native preparation.
	readCount := port.reads
	if replay := executeScopedTemporaryForTest(t, f, "apply-replay", apply).GetExecute().GetApplyRuntimeTemporaryTargetRoute(); !proto.Equal(replay, committed) {
		t.Fatal("replay changed the immutable result", replay)
	}
	query := coreReadEnvelopeForTest(time.Now(), "scoped-temporary-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: apply.MutationRef}}})
	queried := executeScopedTemporaryForTest(t, f, "query", query).GetExecute().GetQueryMutation()
	if queried == nil || !proto.Equal(queried.TemporaryTargetRoute, committed.Result) {
		t.Fatal("query lost its actual typed receipt", queried)
	}
	readEnvelope := scopedTemporaryReadEnvelope(f.profile, q.Scoped.Target)
	read := executeScopedTemporaryForTest(t, f, "saved-native-unavailable", readEnvelope).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if read == nil || len(read.Records) != 1 || read.Records[0].Scoped == nil {
		t.Fatal("scoped record unreadable", read)
	}
	r := read.Records[0]
	if r.Authority != nil || r.SelectedPath != nil || r.MatchScope != nil || r.SourceObservation != nil || r.RecordId != committed.Result.RecordId ||
		r.Scoped.Revision != committed.Result.RecordRevision || r.ExecutionStatus.State != pb.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE ||
		r.ExpiresAtUnixMs-r.CreatedAtUnixMs != 900_000 || r.Scoped.Source.SelectedCandidate.CandidateReference != q.SelectedCandidateReference {
		t.Fatal("saved desired provenance claimed installation or legacy custody", r)
	}
	revoke := scopedTemporaryCommand(t, &pb.RevokeRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, RecordId: r.RecordId,
		ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSha256: r.RecordSha256, ExpectedSlotRevision: r.SlotRevision}, 982003)
	revoked := executeScopedTemporaryForTest(t, f, "offline-revoke", revoke).GetExecute().GetRevokeRuntimeTemporaryTargetRoute()
	if revoked == nil || revoked.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("offline exact revoke failed", revoked)
	}
	after := executeScopedTemporaryForTest(t, f, "revoked-native-unavailable", readEnvelope).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if after == nil || len(after.Records) != 1 || after.Records[0].Scoped.Revision != r.Scoped.Revision || after.Records[0].RecordRevision <= r.RecordRevision ||
		after.Records[0].ExpiresAtUnixMs != r.ExpiresAtUnixMs || after.Records[0].RecordSha256 != r.RecordSha256 || port.reads != readCount {
		t.Fatal("revocation rewrote source/deadline, reparsed authority or omitted history", after)
	}
	current, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || current.ConfigurationRevision != baseline.ConfigurationRevision || !reflect.DeepEqual(current.RuntimePolicy, baseline.RuntimePolicy) ||
		!reflect.DeepEqual(current.RuleOverlays, baseline.RuleOverlays) || !proto.Equal(grantBefore, f.read(t).Slots[0].Record) {
		t.Fatal("temporary operation changed original configuration", err)
	}
}

func TestScopedTemporaryBinaryRejectsMixedLegacyArmsAndForgedReferences(t *testing.T) {
	f, p, q := newScopedTemporaryControlFixture(t)
	oldRequest := &pb.PreviewRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
		ExpectedSlotRevision: q.ExpectedSlotRevision, Observation: &pb.RuntimeTemporaryTargetObservationRef{Target: q.Scoped.Target},
		SelectedPath: &pb.PathRef{Type: pb.PathType_PATH_TYPE_DIRECT}}
	legacy := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "legacy-no-permission", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: oldRequest}}))
	if legacy.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || p.reads != 0 {
		t.Fatal("legacy global observation/path still created execution permission", legacy)
	}
	for _, change := range []func(*pb.PreviewRuntimeTemporaryTargetRouteRequest){
		func(v *pb.PreviewRuntimeTemporaryTargetRouteRequest) {
			v.Observation = &pb.RuntimeTemporaryTargetObservationRef{}
		},
		func(v *pb.PreviewRuntimeTemporaryTargetRouteRequest) {
			v.SelectedPath = &pb.PathRef{Type: pb.PathType_PATH_TYPE_DIRECT}
		},
		func(v *pb.PreviewRuntimeTemporaryTargetRouteRequest) {
			v.VerifiedComparisonIdentitySha256 = "sha256:" + strings.Repeat("a", 64)
		},
		func(v *pb.PreviewRuntimeTemporaryTargetRouteRequest) { v.Scoped.ExpectedStateVersion = nil },
		func(v *pb.PreviewRuntimeTemporaryTargetRouteRequest) { v.Scoped.Target.Port = 65536 },
	} {
		bad := proto.Clone(q).(*pb.PreviewRuntimeTemporaryTargetRouteRequest)
		change(bad)
		before := p.reads
		response := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "scoped-mixed", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: bad}}))
		if response.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || p.reads != before {
			t.Fatal("malformed reference reached native prepare", response)
		}
	}
	for _, change := range []func(*pb.PreviewRuntimeTemporaryTargetRouteRequest){
		func(v *pb.PreviewRuntimeTemporaryTargetRouteRequest) { v.SelectedCandidateReference = "demo" },
		func(v *pb.PreviewRuntimeTemporaryTargetRouteRequest) {
			v.Scoped.GrantRecordSha256 = "sha256:" + strings.Repeat("f", 64)
		},
		func(v *pb.PreviewRuntimeTemporaryTargetRouteRequest) {
			v.Scoped.GrantSlotRevision = "sha256:" + strings.Repeat("f", 64)
		},
	} {
		bad := proto.Clone(q).(*pb.PreviewRuntimeTemporaryTargetRouteRequest)
		change(bad)
		response := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "scoped-forged", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: bad}}))
		if response.GetError() == nil || response.GetExecute() != nil {
			t.Fatal("forged identity became a prepared candidate", response)
		}
	}
}

func TestScopedTemporaryProjectionPreservesActualRuleIndexZeroAndDetachedChain(t *testing.T) {
	v := appservice.RuntimeTemporaryTargetScopedContext{Source: appservice.RuntimeTemporaryTargetScopedPreparedFacts{
		Rule: appservice.RuntimeCatalogNativeRule{BindingOrdinal: 7, RuleIndex: 0}}, Candidates: []appservice.RuntimeTemporaryTargetScopedCandidate{
		{NativeChain: appservice.RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"original"}, Generations: []appservice.RuntimeEnhancementNativeChainGeneration{{ObjectIdentity: "actual-object", ChildIdentity: "actual-child", Generation: ^uint64(0)}}}}}}
	r := runtimeTemporaryTargetScopedContextMessage(&v)
	if r.ActualRuleIndex == nil || *r.ActualRuleIndex != 0 || r.BindingOrdinal != 7 || r.Candidates[0].Generations[0].Generation != ^uint64(0) {
		t.Fatal("actual index presence or maximum generation changed", r)
	}
	v.Candidates[0].NativeChain.AdapterChain[0] = "mutated"
	if r.Candidates[0].AdapterChain[0] != "original" {
		t.Fatal("mapper leaked mutable native facts")
	}
}

func TestScopedTemporaryBinaryOpaqueExecutionInstallationUseAndRetirementAreSeparate(t *testing.T) {
	f, port, q := newScopedTemporaryControlFixture(t)
	q.SelectedCandidateReference = "fixture-branch:selected"
	previewEnvelope := coreReadEnvelopeForTest(time.Now(), "scoped-temporary-preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: q}})
	selected := executeScopedTemporaryForTest(t, f, "installed-selected-preview", previewEnvelope).GetExecute().GetPreviewRuntimeTemporaryTargetRoute()
	if selected == nil {
		t.Fatal("selected public preview missing")
	}
	apply := scopedTemporaryCommand(t, &pb.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, PreviewId: selected.PreviewId,
		PreviewSha256: selected.PreviewSha256, ExpectedSlotRevision: selected.SlotRevision}, 982101)
	committed := executeScopedTemporaryForTest(t, f, "installed-apply", apply).GetExecute().GetApplyRuntimeTemporaryTargetRoute()
	if committed == nil || committed.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("apply missing", committed)
	}
	readEnvelope := scopedTemporaryReadEnvelope(f.profile, q.Scoped.Target)
	read := executeEnvelopeForTest(t, f.e, readEnvelope).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	r := read.Records[0]
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	lease, err := f.svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), appservice.RuntimeTemporaryTargetScopedExecutionRequest{
		ProfileID: f.profile, RecordID: r.RecordId, ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSHA256: r.RecordSha256,
		ExpectedSlotRevision: r.SlotRevision, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: q.Scoped.CatalogIdentitySha256, ObservationReference: q.Scoped.ObservationReference},
		runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{PrepareScoped: port.prepare}).(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil || lease == nil || !lease.Current() {
		t.Fatal("public opaque execution issuance failed", err)
	}
	binding := lease.Grant().Binding()
	holder := &scopedTemporaryControlInstallation{facts: appservice.RuntimeTemporaryTargetScopedInstallationFacts{
		ProfileID: f.profile, ConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: binding.CatalogIdentitySHA256,
		Publication: binding.Publication, InstallationReference: "fixture-actual-installed-holder:one", CollectionEpoch: read.TemporaryRoutesEpoch},
		leases: []*appservice.RuntimeTemporaryTargetScopedExecutionLease{lease}}
	f.e.TemporaryTargetReader = runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{PrepareScoped: port.prepare,
		ReadScopedExecution: func(context.Context, string) (appservice.RuntimeTemporaryTargetScopedInstallationWitness, error) {
			holder.facts.ObservedAtUnixMS = time.Now().UnixMilli()
			return holder, nil
		}})
	installed := executeScopedTemporaryForTest(t, f, "actual-opaque-holder-installed", readEnvelope).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if installed == nil || installed.Records[0].ExecutionStatus.State != pb.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE ||
		installed.Records[0].ExecutionStatus.InstallationReference == "" || installed.Records[0].ExecutionStatus.SnapshotSha256 != "" {
		t.Fatal("private installation receipt lost or turned into legacy snapshot", installed)
	}
	now := time.Now().UnixMilli()
	use := &scopedTemporaryControlUse{lease: lease, facts: appservice.RuntimeTemporaryTargetScopedUseFacts{SchemaVersion: 1,
		AttemptReference: "fixture-actual-use:one", RecordID: r.RecordId, RecordRevision: r.Scoped.Revision, RecordSHA256: r.RecordSha256,
		StartedAtUnixMS: now, SettledAtUnixMS: now, DialOutcome: "returned_connection", CandidateReference: q.SelectedCandidateReference,
		AdapterChain: append([]string(nil), r.Scoped.Source.SelectedCandidate.AdapterChain...), OriginalDestinationIP: "93.184.216.34", DestinationIP: "93.184.216.34",
		UploadBytes: ^uint64(0), DownloadBytes: ^uint64(0)}}
	result, err := f.svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), f.profile, []appservice.RuntimeTemporaryTargetScopedUseWitness{use})
	if err != nil || result.AcceptedCount != 1 {
		t.Fatal("original opaque-use report failed", result, err)
	}
	result, err = f.svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), f.profile, []appservice.RuntimeTemporaryTargetScopedUseWitness{use})
	if err != nil || result.DuplicateCount != 1 || result.AcceptedCount != 0 {
		t.Fatal("exact use replay changed result", result, err)
	}
	used := executeScopedTemporaryForTest(t, f, "actual-opaque-use-history", readEnvelope).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if used == nil || len(used.Records[0].ScopedRecentUses) != 1 || len(used.Records[0].RecentUses) != 0 ||
		used.Records[0].ScopedRecentUses[0].DownloadBytes != ^uint64(0) || used.Records[0].ScopedRecentUses[0].RecordRevision != r.Scoped.Revision {
		t.Fatal("typed use copied automatic facts or altered the immutable/max-byte identity", used)
	}
	revoke := scopedTemporaryCommand(t, &pb.RevokeRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, RecordId: r.RecordId,
		ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSha256: r.RecordSha256, ExpectedSlotRevision: r.SlotRevision}, 982102)
	response := executeScopedTemporaryForTest(t, f, "installed-revoke", revoke).GetExecute().GetRevokeRuntimeTemporaryTargetRoute()
	if response == nil || response.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal(response)
	}
	pending := executeScopedTemporaryForTest(t, f, "actual-holder-retirement-pending", readEnvelope).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if pending == nil || pending.Records[0].ExecutionStatus.State != pb.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL {
		t.Fatal("durable revocation impersonated actual native retirement", pending)
	}
	holder.leases = nil
	holder.facts.CollectionEpoch = pending.TemporaryRoutesEpoch
	holder.facts.InstallationReference = "fixture-actual-installed-holder:retired"
	inactive := executeScopedTemporaryForTest(t, f, "actual-holder-confirmed-inactive", readEnvelope).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if inactive == nil || inactive.Records[0].ExecutionStatus.State != pb.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE ||
		len(inactive.Records[0].ScopedRecentUses) != 1 || inactive.Records[0].Scoped.Revision != r.Scoped.Revision || inactive.Records[0].RecordRevision <= r.RecordRevision {
		t.Fatal("actual retirement receipt lost history or immutable versus transition identity", inactive)
	}
}
