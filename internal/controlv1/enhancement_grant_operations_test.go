package controlv1

import (
	"context"
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// This deterministic trusted-port fixture exercises real Core transactions and
// strict binary transport, not a loaded native runtime, socket or Android TUN.
type enhancementControlReader struct {
	catalog                  appservice.RuntimeCatalogCapture
	graph                    appservice.RuntimeEnhancementCapture
	badSource                bool
	graphReads, catalogReads int
	onGraphRead              func()
}

func (r *enhancementControlReader) ReadRuntimeRouteCatalog(ctx context.Context) (appservice.RuntimeCatalogCapture, error) {
	r.catalogReads++
	if err := ctx.Err(); err != nil {
		return appservice.RuntimeCatalogCapture{}, err
	}
	if r.badSource {
		return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
	}
	return r.catalog, nil
}
func (r *enhancementControlReader) ValidateRuntimeRouteCatalog(ctx context.Context, id string, pub appservice.RuntimeCatalogPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.badSource || id != r.catalog.CaptureID || pub != r.catalog.Publication {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}
func (r *enhancementControlReader) ReadRuntimeEnhancementCapture(ctx context.Context, id string, pub appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, error) {
	r.graphReads++
	if r.onGraphRead != nil {
		r.onGraphRead()
	}
	if err := r.ValidateRuntimeRouteCatalog(ctx, id, pub); err != nil {
		return appservice.RuntimeEnhancementCapture{}, err
	}
	if time.Now().UnixMilli() >= r.graph.ValidUntilUnixMS {
		return appservice.RuntimeEnhancementCapture{}, appservice.ErrRuntimeCatalogSource
	}
	return r.graph, nil
}
func (r *enhancementControlReader) ValidateRuntimeEnhancementCapture(ctx context.Context, id, parent string, pub appservice.RuntimeCatalogPublication) error {
	if err := r.ValidateRuntimeRouteCatalog(ctx, parent, pub); err != nil {
		return err
	}
	if id != r.graph.CaptureID || parent != r.graph.CatalogCaptureID || time.Now().UnixMilli() >= r.graph.ValidUntilUnixMS {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}
func (r *enhancementControlReader) ValidateRuntimeEnhancementCaptureBinding(ctx context.Context, capture appservice.RuntimeEnhancementCapture) error {
	if !reflect.DeepEqual(capture, r.graph) {
		return appservice.ErrRuntimeCatalogSource
	}
	return r.ValidateRuntimeEnhancementCapture(ctx, capture.CaptureID, capture.CatalogCaptureID, capture.Publication)
}
func (r *enhancementControlReader) ValidateRuntimeEnhancementExecutionSource(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
	if ref.IssuedAtUnixMS != r.graph.IssuedAtUnixMS || ref.ValidUntilUnixMS != r.graph.ValidUntilUnixMS {
		return appservice.ErrRuntimeCatalogSource
	}
	return r.ValidateRuntimeEnhancementCapture(ctx, ref.CaptureID, ref.CatalogCaptureID, ref.Publication)
}

type enhancementControlFixture struct {
	svc            *appservice.Service
	e              *Executor
	reader         *enhancementControlReader
	profile        string
	base           time.Time
	choices        *pb.ReadEnhancementGrantChoicesResponse
	choicesRequest *pb.ReadEnhancementGrantChoicesRequest
	dataDir        string
}

func newEnhancementControlFixture(t *testing.T, sqlite bool) *enhancementControlFixture {
	return newEnhancementControlFixtureWithAdmission(t, sqlite, true)
}

// Tests may exercise the production cold-admission path without first forcing
// a native source failure or mutating a private accepted-catalog pointer.
func newEnhancementControlFixtureWithAdmission(t *testing.T, sqlite, admit bool) *enhancementControlFixture {
	t.Helper()
	svc := appservice.New()
	var dataDir string
	if sqlite {
		dataDir = t.TempDir()
		if err := appservice.ReplaceDefaultStore(dataDir); err != nil {
			t.Fatal(err)
		}
		svc = appservice.DefaultService()
	}
	t.Cleanup(func() { _ = svc.Close() })
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "enhancement-control.yaml", Content: strings.Replace(runtimeExecutorProfile, "  - MATCH,AUTO", "  - DOMAIN,direct.example,DIRECT\n  - DOMAIN,reject.example,REJECT\n  - MATCH,AUTO", 1)})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now()
	e := &Executor{Service: svc, Now: time.Now}
	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	version, _ := stateVersionMessage(config.StateVersion)
	artifactEnvelope := coreReadEnvelopeForTest(base, "grant-artifact", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PrepareTunnelArtifact{PrepareTunnelArtifact: &pb.PrepareTunnelArtifactRequest{ProfileId: profile.ID, MinimumStateVersion: version, Target: pb.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO, HostExecutionCapability: tunnelArtifactHostExecutionCapabilityForTest(), SmartRouting: proto.Bool(false)}}})
	artifactResult := executeEnvelopeForTest(t, e, artifactEnvelope)
	artifact := artifactResult.GetExecute().GetPrepareTunnelArtifact()
	if artifact == nil {
		t.Fatal(artifactResult)
	}
	config, _ = svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	version, _ = stateVersionMessage(config.StateVersion)
	h := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	pub := appservice.RuntimeCatalogPublication{OwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":1", ArtifactSHA256: "sha256:" + artifact.ConfigHash, NativeEpoch: 1, RuleRevision: h("b"), ProxyRevision: h("c")}
	r := &enhancementControlReader{catalog: appservice.RuntimeCatalogCapture{CaptureID: strings.Repeat("1", 32), Publication: pub, Complete: true, RuleObjectCount: 3,
		Rules: []appservice.RuntimeCatalogNativeRule{
			{BindingOrdinal: 0, RuleSpace: "main", RuleIndex: 0, RuleFingerprint: h("d"), RuleKind: "Domain", RuleValue: "direct.example", RuleDescriptorKnown: true, ResolutionKind: routing.RuleResolutionConcreteRule, OriginalAdapter: "DIRECT", AdapterKind: "Direct", Disposition: routing.RouteCatalogRoute},
			{BindingOrdinal: 1, RuleSpace: "main", RuleIndex: 1, RuleFingerprint: h("e"), RuleKind: "Domain", RuleValue: "reject.example", RuleDescriptorKnown: true, ResolutionKind: routing.RuleResolutionConcreteRule, OriginalAdapter: "REJECT", AdapterKind: "Reject", Disposition: routing.RouteCatalogReject},
			{BindingOrdinal: 2, RuleSpace: "main", RuleIndex: 2, RuleFingerprint: h("f"), RuleKind: "Match", RuleDescriptorKnown: true, ResolutionKind: routing.RuleResolutionProfileFallback, OriginalAdapter: "AUTO", AdapterKind: "Selector", AdapterIsGroup: true, Disposition: routing.RouteCatalogRoute},
		}}}
	issued := time.Now().UnixMilli()
	r.graph = appservice.RuntimeEnhancementCapture{SchemaVersion: 1, CaptureID: strings.Repeat("2", 32), CatalogCaptureID: r.catalog.CaptureID, Publication: pub,
		IssuedAtUnixMS: issued, ValidUntilUnixMS: issued + 30_000, Complete: true, ObjectCount: 4, SemanticSHA256: h("a"),
		Roots: []appservice.RuntimeEnhancementRoot{{Name: "AUTO", ObjectID: "n0"}, {Name: "DIRECT", ObjectID: "n1"}, {Name: "demo", ObjectID: "n2"}, {Name: "REJECT", ObjectID: "n3"}},
		Objects: []appservice.RuntimeEnhancementObject{
			{ObjectID: "n0", RuntimeIdentity: "rn1:" + strings.Repeat("a", 32), Name: "AUTO", Kind: "Selector", IsGroup: true, Complete: true, SemanticSHA256: h("a"), MemberSetSHA256: h("a"), SelectionMode: "selector", RawSelected: "DIRECT", EffectiveMembers: []string{"n1", "n2"}},
			{ObjectID: "n1", RuntimeIdentity: "rn1:" + strings.Repeat("b", 32), Name: "DIRECT", Kind: "Direct", Complete: true, Direction: "direct", TCP: true, UDP: true, SemanticSHA256: h("b")},
			{ObjectID: "n2", RuntimeIdentity: "rn1:" + strings.Repeat("c", 32), Name: "demo", Kind: "Shadowsocks", Complete: true, Direction: "proxy", TCP: true, UDP: true, SemanticSHA256: h("c")},
			{ObjectID: "n3", RuntimeIdentity: "rn1:" + strings.Repeat("d", 32), Name: "REJECT", Kind: "Reject", Complete: true, SemanticSHA256: h("d")},
		}}
	e.RuntimeCatalogReader = r
	for i := range r.graph.Objects {
		r.graph.Objects[i].EffectiveMembers = append([]string{}, r.graph.Objects[i].EffectiveMembers...)
		r.graph.Objects[i].Providers = append([]appservice.RuntimeEnhancementProvider{}, r.graph.Objects[i].Providers...)
	}
	f := &enhancementControlFixture{svc: svc, e: e, reader: r, profile: profile.ID, base: base, dataDir: dataDir}
	f.choicesRequest = &pb.ReadEnhancementGrantChoicesRequest{ProfileId: profile.ID, ExpectedStateVersion: version, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedArtifactSha256: pub.ArtifactSHA256, ExpectedOwnerEpoch: pub.OwnerEpoch, Kind: pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_RULE, Limit: 3}
	if !admit {
		return f
	}
	result := executeEnvelopeForTest(t, e, coreReadEnvelopeForTest(base, "grant-choices", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: f.choicesRequest}}))
	f.choices = result.GetExecute().GetReadEnhancementGrantChoices()
	if f.choices == nil || len(f.choices.Rules) != 3 {
		t.Fatal(result)
	}
	return f
}

func (f *enhancementControlFixture) read(t *testing.T) *pb.ReadEnhancementGrantsResponse {
	t.Helper()
	r := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "grant-read", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrants{ReadEnhancementGrants: &pb.ReadEnhancementGrantsRequest{ProfileId: f.profile}}}))
	if r.GetError() != nil || r.GetExecute().GetReadEnhancementGrants() == nil {
		t.Fatal(r)
	}
	return r.GetExecute().GetReadEnhancementGrants()
}
func (f *enhancementControlFixture) previewRequest(group bool) *pb.PreviewEnhancementGrantRequest {
	q := &pb.PreviewEnhancementGrantRequest{ProfileId: f.profile, ExpectedStateVersion: proto.Clone(f.choices.SourceStateVersion).(*pb.StateVersion), ExpectedConfigurationRevision: f.choices.ConfigurationRevision,
		CatalogIdentitySha256: f.choices.CatalogIdentitySha256, Permissions: &pb.EnhancementGrantPermissionIntent{WithinOriginalGroup: proto.Bool(true), DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(false), ActiveProbe: proto.Bool(false), Hedge: proto.Bool(false)}}
	if group {
		q.Scope = &pb.PreviewEnhancementGrantRequest_Group{Group: &pb.EnhancementGrantGroupReference{GroupName: "AUTO"}}
	} else {
		q.Scope = &pb.PreviewEnhancementGrantRequest_Rule{Rule: &pb.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(2)}}
	}
	return q
}
func (f *enhancementControlFixture) preview(t *testing.T, q *pb.PreviewEnhancementGrantRequest) *pb.EnhancementGrantReview {
	t.Helper()
	r := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "grant-preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: q}}))
	if r.GetError() != nil || r.GetExecute().GetPreviewEnhancementGrant().GetReview() == nil {
		t.Fatal(r)
	}
	return r.GetExecute().GetPreviewEnhancementGrant().Review
}
func enhancementControlMutation(t *testing.T, q proto.Message, operation pb.Operation, nonce int) *pb.RequestEnvelope {
	t.Helper()
	now := time.Now()
	var execute *pb.ExecuteRequest
	switch v := q.(type) {
	case *pb.ConfirmEnhancementGrantRequest:
		execute = &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ConfirmEnhancementGrant{ConfirmEnhancementGrant: v}}
	case *pb.RevokeEnhancementGrantRequest:
		execute = &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_RevokeEnhancementGrant{RevokeEnhancementGrant: v}}
	default:
		t.Fatal("not a current grant mutation")
	}
	canonical, err := CanonicalMutationPayload(q)
	if err != nil {
		t.Fatal(err)
	}
	created, expires := now.Add(-time.Minute).UnixMilli(), now.Add(time.Hour).UnixMilli()
	r := coreReadEnvelopeForTest(now, "grant-mutation", execute)
	r.MutationRef = &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce), Operation: operation, PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)), CreatedUnixMs: created, ExpiresUnixMs: expires}
	return r
}
func enhancementControlConfirm(t *testing.T, review *pb.EnhancementGrantReview, nonce int) *pb.RequestEnvelope {
	return enhancementControlMutation(t, &pb.ConfirmEnhancementGrantRequest{ProfileId: review.ProfileId, ReviewId: review.ReviewId, ReviewSha256: review.ReviewSha256,
		ExpectedSlotRevision: review.SlotRevision, ExpectedCollectionRevision: review.CollectionRevision}, pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT, nonce)
}
func (f *enhancementControlFixture) issue(t *testing.T, record string) (*appservice.RuntimeEnhancementExecutionLease, error) {
	t.Helper()
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		return nil, err
	}
	return f.svc.IssueRuntimeEnhancementExecution(context.Background(), appservice.RuntimeEnhancementBindingRequest{ProfileID: f.profile, RecordID: record,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.choices.CatalogIdentitySha256})
}

func TestBackgroundHandshakeConsentSurvivesBinaryReviewAndRead(t *testing.T) {
	for _, group := range []bool{false, true} {
		for _, fresh := range []bool{false, true} {
			t.Run(fmt.Sprintf("group=%t/fresh=%t", group, fresh), func(t *testing.T) {
				f := newEnhancementControlFixture(t, true)
				req := f.previewRequest(group)
				req.Permissions.ActiveProbe = proto.Bool(true)
				req.Permissions.ProxyToDirect = proto.Bool(true)
				req.Permissions.BackgroundHandshake = fresh
				review := f.preview(t, req)
				if review.Permissions.BackgroundHandshake != fresh || !review.Permissions.GetActiveProbe() || review.Permissions.GetHedge() || len(f.read(t).Slots) != 0 {
					t.Fatal("review changed consent")
				}
				response := executeEnvelopeForTest(t, f.e, enhancementControlConfirm(t, review, 97142))
				res := response.GetExecute().GetConfirmEnhancementGrant()
				if res == nil || res.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
					t.Fatal("grant not confirmed")
				}
				after := f.read(t)
				if len(after.Slots) != 1 || !proto.Equal(after.Slots[0].Record.Permissions, review.Permissions) {
					t.Fatal("saved permissions changed")
				}
				lease, err := f.issue(t, res.Result.RecordId)
				if err != nil || !lease.Current() || lease.Binding().Permissions.AllowsBackgroundHandshake() != fresh {
					t.Fatal("lease differs from confirmed review", err)
				}
			})
		}
	}
}

func TestBackgroundHandshakeRequiresAnAttestedPair(t *testing.T) {
	for _, tc := range []string{"missing_active", "denied", "no_crossing", "unrelated_rule"} {
		t.Run(tc, func(t *testing.T) {
			f := newEnhancementControlFixture(t, false)
			q := f.previewRequest(false)
			q.Permissions.ProxyToDirect = proto.Bool(true)
			q.Permissions.ActiveProbe = proto.Bool(true)
			q.Permissions.BackgroundHandshake = true
			switch tc {
			case "missing_active":
				q.Permissions.ActiveProbe = nil
			case "denied":
				q.Permissions.ActiveProbe = proto.Bool(false)
			case "no_crossing":
				q.Permissions.ProxyToDirect = proto.Bool(false)
			case "unrelated_rule":
				q.Scope = &pb.PreviewEnhancementGrantRequest_Rule{Rule: &pb.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(0)}}
				q.Permissions.WithinOriginalGroup = proto.Bool(false)
				q.Permissions.ProxyToDirect = proto.Bool(false)
				q.Permissions.DirectToProxy = proto.Bool(true)
				q.Permissions.OtherGroupNames = []string{"AUTO"}
			}
			r := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "invalid-preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: q}}))
			if r.GetError() == nil || len(f.read(t).Slots) != 0 {
				t.Fatal("unsupported review acquired authority")
			}
		})
	}
}

func TestEnhancementGrantControlBinaryNormalConfirmReadReplayAndExactRevoke(t *testing.T) {
	for _, group := range []bool{true, false} {
		t.Run(fmt.Sprintf("group=%t", group), func(t *testing.T) {
			f := newEnhancementControlFixture(t, false)
			if empty := f.read(t); len(empty.Slots) != 0 || empty.CollectionRevision == "" || f.reader.graphReads != 0 {
				t.Fatal("choice read minted consent", empty)
			}
			if _, err := f.issue(t, "egr1:"+strings.Repeat("a", 32)); err == nil {
				t.Fatal("unconfirmed reference executed")
			}
			q := f.previewRequest(group)
			baselineConfig, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil {
				t.Fatal(err)
			}
			review := f.preview(t, q)
			if review.Permissions.GetDirectToProxy() || review.Permissions.GetProxyToDirect() || review.Permissions.GetActiveProbe() || review.Permissions.GetHedge() || len(f.read(t).Slots) != 0 {
				t.Fatal("Preview inferred authority")
			}
			command := enhancementControlConfirm(t, review, 97001)
			response := executeEnvelopeForTest(t, f.e, command)
			result := response.GetExecute().GetConfirmEnhancementGrant()
			if result == nil || result.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED || result.Result.DesiredState != model.EnhancementGrantActive {
				t.Fatal(response)
			}
			afterConfig, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil || !reflect.DeepEqual(baselineConfig.RuntimePolicy, afterConfig.RuntimePolicy) || len(afterConfig.DecisionCache) != 0 || len(afterConfig.RuleOverlays) != len(baselineConfig.RuleOverlays) {
				t.Fatal("scoped consent rewrote global policy/cache/overlay", err)
			}
			lease, err := f.issue(t, result.Result.RecordId)
			if err != nil || !lease.Current() {
				t.Fatal("normal confirm failed private custody", err)
			}
			stored := f.read(t)
			if len(stored.Slots) != 1 || stored.Slots[0].Record.RecordId != result.Result.RecordId || stored.Slots[0].Record.Origin != "explicit_review_confirm" {
				t.Fatal(stored)
			}
			choicePage := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
			choicePage.ExpectedStateVersion = stored.SourceStateVersion
			choicePage.Offset, choicePage.Limit = 2, 1
			page := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "current-page", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: choicePage}}))
			if page.GetError() != nil || !lease.Current() || page.GetExecute().GetReadEnhancementGrantChoices().Rules[0].BindingOrdinal != 2 {
				t.Fatal("choices unnecessarily retired current custody", page)
			}
			replayed := executeEnvelopeForTest(t, f.e, command).GetExecute().GetConfirmEnhancementGrant()
			if replayed == nil || !proto.Equal(result, replayed) || len(f.read(t).Slots) != 1 {
				t.Fatal("replay changed desired state")
			}
			query := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "grant-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: command.MutationRef}}}))
			if query.GetError() != nil || query.GetExecute().GetQueryMutation().GetReceipt().GetRef().GetOperation() != pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT {
				t.Fatal(query)
			}
			s := stored.Slots[0]
			revoke := &pb.RevokeEnhancementGrantRequest{ProfileId: f.profile, RecordId: s.Record.RecordId, ExpectedRecordRevision: s.Record.Revision,
				ExpectedRecordSha256: s.Record.IdentitySha256, ExpectedSlotRevision: s.SlotRevision, ExpectedCollectionRevision: stored.CollectionRevision}
			bad := proto.Clone(revoke).(*pb.RevokeEnhancementGrantRequest)
			bad.ExpectedRecordRevision++
			if got := executeEnvelopeForTest(t, f.e, enhancementControlMutation(t, bad, pb.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT, 97002)); got.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT || !lease.Current() {
				t.Fatal("stale record CAS revoked current authority", got)
			}
			revoked := executeEnvelopeForTest(t, f.e, enhancementControlMutation(t, revoke, pb.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT, 97003))
			if revoked.GetExecute().GetRevokeEnhancementGrant().GetResult().GetDesiredState() != model.EnhancementGrantRevoked || lease.Current() {
				t.Fatal(revoked)
			}
			if again := executeEnvelopeForTest(t, f.e, command); again.GetExecute().GetConfirmEnhancementGrant() == nil || f.read(t).Slots[0].DesiredState != model.EnhancementGrantRevoked {
				t.Fatal("historical receipt renewed consent", again)
			}
			if revived, err := f.issue(t, result.Result.RecordId); err == nil || revived != nil {
				t.Fatal("replay reconstructed execution anchor")
			}
		})
	}
}

func TestEnhancementGrantControlChoicesDisplayAndAdmissionHookOrdering(t *testing.T) {
	f := newEnhancementControlFixture(t, false)
	q := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
	q.ExpectedStateVersion = f.choices.SourceStateVersion
	q.Kind, q.Limit = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP, 1
	beforeReads, hookCalls := f.reader.catalogReads, 0
	f.e.BeforeScopedEnhancementCatalogAdmission = func(context.Context, *appservice.Service) error {
		hookCalls++
		if f.reader.catalogReads != beforeReads {
			t.Fatal("trusted catalog replaced before old-outcome flush")
		}
		return nil
	}
	env := coreReadEnvelopeForTest(time.Now(), "group-choice", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q}})
	got := executeEnvelopeForTest(t, f.e, env).GetExecute().GetReadEnhancementGrantChoices()
	if got == nil || got.TargetReviewSupported || len(got.Groups) != 1 || got.Groups[0].Name != "AUTO" || len(got.Rules) != 0 || hookCalls != 0 || len(f.read(t).Slots) != 0 {
		t.Fatal(got)
	}
	f.reader.badSource = true
	if fail := executeEnvelopeForTest(t, f.e, env); fail.GetError() == nil || hookCalls != 0 {
		t.Fatal(fail)
	}
	f.reader.badSource = false
	if cold := executeEnvelopeForTest(t, f.e, env); cold.GetError() != nil || hookCalls != 1 {
		t.Fatal("cold admission omitted pre-read hook", cold)
	}
	q.ExpectedStateVersion = proto.Clone(q.ExpectedStateVersion).(*pb.StateVersion)
	q.ExpectedStateVersion.Generation++
	if fail := executeEnvelopeForTest(t, f.e, env); fail.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT || hookCalls != 1 {
		t.Fatal("invalid external source selected trusted hook", fail)
	}
}

func TestEnhancementGrantControlStrictBinaryUnknownPresenceAndForgedSources(t *testing.T) {
	for name, alter := range map[string]func(*pb.PreviewEnhancementGrantRequest){
		"missing explicit false": func(q *pb.PreviewEnhancementGrantRequest) { q.Permissions.Hedge = nil },
		"missing scope":          func(q *pb.PreviewEnhancementGrantRequest) { q.Scope = nil },
		"missing ordinal zero presence": func(q *pb.PreviewEnhancementGrantRequest) {
			q.Scope = &pb.PreviewEnhancementGrantRequest_Rule{Rule: &pb.EnhancementGrantRuleReference{}}
		},
		"stale catalog": func(q *pb.PreviewEnhancementGrantRequest) {
			q.CatalogIdentitySha256 = "sha256:" + strings.Repeat("0", 64)
		},
		"stale configuration": func(q *pb.PreviewEnhancementGrantRequest) {
			q.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("0", 64)
		},
		"stale state": func(q *pb.PreviewEnhancementGrantRequest) { q.ExpectedStateVersion.Generation++ },
		"hard reject rule": func(q *pb.PreviewEnhancementGrantRequest) {
			q.Scope = &pb.PreviewEnhancementGrantRequest_Rule{Rule: &pb.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(1)}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newEnhancementControlFixture(t, false)
			q := f.previewRequest(false)
			alter(q)
			got := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "bad-preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: q}}))
			if got.GetError() == nil || len(f.read(t).Slots) != 0 {
				t.Fatal(got)
			}
		})
	}
	f := newEnhancementControlFixture(t, false)
	q := f.previewRequest(false)
	q.Permissions.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, 90, protowire.VarintType), 1))
	if got := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "unknown-metadata", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: q}})); got.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || f.reader.graphReads != 0 {
		t.Fatal("unknown graph metadata reached Core", got)
	}
	q = f.previewRequest(false)
	q.Permissions.WithinOriginalGroup = proto.Bool(false)
	q.Permissions.DirectToProxy = proto.Bool(true)
	q.Permissions.OtherGroupNames = []string{"AUTO"}
	q.Scope = &pb.PreviewEnhancementGrantRequest_Rule{Rule: &pb.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(0)}}
	review := f.preview(t, q)
	if review.Scope.GetRule().BindingOrdinal != 0 || review.Scope.GetRule().Value != "direct.example" || review.Scope.GetRule().OriginalAdapter != "DIRECT" || review.Permissions.GetWithinOriginalGroup() || !review.Permissions.GetDirectToProxy() {
		t.Fatal("first occurrence or independent permission changed", review)
	}
	command := enhancementControlConfirm(t, review, 97010)
	command.GetExecute().GetConfirmEnhancementGrant().ProtoReflect().SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, 90, protowire.BytesType), []byte("forged-native-graph")))
	if got := executeEnvelopeForTest(t, f.e, command); got.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || len(f.read(t).Slots) != 0 {
		t.Fatal("Confirm accepted non-reference metadata", got)
	}
	// Raw binary oneof conflict is detected before protobuf's last-one-wins.
	b, _ := proto.Marshal(&pb.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(0)})
	previewBytes, _ := proto.Marshal(f.previewRequest(true))
	previewBytes = append(previewBytes, protowire.AppendBytes(protowire.AppendTag(nil, 7, protowire.BytesType), b)...)
	executeBytes := protowire.AppendBytes(protowire.AppendTag(nil, 158, protowire.BytesType), previewBytes)
	env := coreReadEnvelopeForTest(time.Now(), "oneof-conflict", &pb.ExecuteRequest{})
	env.Request = nil
	raw, _ := proto.Marshal(env)
	raw = append(raw, protowire.AppendBytes(protowire.AppendTag(nil, 11, protowire.BytesType), executeBytes)...)
	got := &pb.ResponseEnvelope{}
	if err := proto.Unmarshal(f.e.Execute(context.Background(), raw), got); err != nil || got.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatal("conflicting scopes reached Core", got, err)
	}
}

func TestEnhancementGrantControlSourceABATerminalConfirmAndMutationReference(t *testing.T) {
	f := newEnhancementControlFixture(t, false)
	review := f.preview(t, f.previewRequest(false))
	command := enhancementControlConfirm(t, review, 97020)
	f.reader.badSource = true
	if got := executeEnvelopeForTest(t, f.e, command); got.GetError() == nil {
		t.Fatal("changed native source confirmed", got)
	}
	f.reader.badSource = false
	if got := executeEnvelopeForTest(t, f.e, command); got.GetError() == nil || len(f.read(t).Slots) != 0 {
		t.Fatal("source ABA restored failed terminal consent", got)
	}
	for _, bad := range []func(*pb.RequestEnvelope){
		func(e *pb.RequestEnvelope) { e.MutationRef = nil },
		func(e *pb.RequestEnvelope) {
			e.MutationRef.Operation = pb.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
		},
		func(e *pb.RequestEnvelope) { e.MutationRef.PayloadFingerprint = "sha256:" + strings.Repeat("0", 64) },
	} {
		q := proto.Clone(command).(*pb.RequestEnvelope)
		bad(q)
		if got := executeEnvelopeForTest(t, f.e, q); got.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatal("old or unmatched mutation reference accepted", got)
		}
	}
}

func TestEnhancementGrantControlCollectionCASReplacementAndExactIDABA(t *testing.T) {
	f := newEnhancementControlFixture(t, false)
	firstReview := f.preview(t, f.previewRequest(true))
	secondReview := f.preview(t, f.previewRequest(true))
	first := executeEnvelopeForTest(t, f.e, enhancementControlConfirm(t, firstReview, 97040)).GetExecute().GetConfirmEnhancementGrant()
	if first == nil {
		t.Fatal("first confirm failed")
	}
	lease, err := f.issue(t, first.Result.RecordId)
	if err != nil || !lease.Current() {
		t.Fatal(err)
	}
	if stale := executeEnvelopeForTest(t, f.e, enhancementControlConfirm(t, secondReview, 97041)); stale.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT || !lease.Current() {
		t.Fatal("collection/slot CAS was bypassed", stale)
	}
	stored := f.read(t)
	f.choices.SourceStateVersion = stored.SourceStateVersion
	replacement := f.preview(t, f.previewRequest(true))
	if replacement.ReplacesRecordId != first.Result.RecordId || replacement.ReplacesRecordRevision != first.Result.Revision {
		t.Fatal("review hid exact replacement", replacement)
	}
	second := executeEnvelopeForTest(t, f.e, enhancementControlConfirm(t, replacement, 97042)).GetExecute().GetConfirmEnhancementGrant()
	if second == nil || second.Result.RecordId == first.Result.RecordId || second.Result.Revision <= first.Result.Revision || lease.Current() {
		t.Fatal("replacement reused old identity/authority", second)
	}
	stored = f.read(t)
	oldReference := &pb.RevokeEnhancementGrantRequest{ProfileId: f.profile, RecordId: first.Result.RecordId, ExpectedRecordRevision: first.Result.Revision,
		ExpectedRecordSha256: first.Result.RecordSha256, ExpectedSlotRevision: stored.Slots[0].SlotRevision, ExpectedCollectionRevision: stored.CollectionRevision}
	if got := executeEnvelopeForTest(t, f.e, enhancementControlMutation(t, oldReference, pb.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT, 97043)); got.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT || f.read(t).Slots[0].Record.RecordId != second.Result.RecordId {
		t.Fatal("old exact ID acted on replacement", got)
	}
}

func TestEnhancementGrantControlPreviewExpiryDoesNotRenewNativeWindow(t *testing.T) {
	f := newEnhancementControlFixture(t, false)
	f.reader.graph.IssuedAtUnixMS = time.Now().UnixMilli()
	f.reader.graph.ValidUntilUnixMS = f.reader.graph.IssuedAtUnixMS + 100
	review := f.preview(t, f.previewRequest(true))
	if review.ValidUntilUnixMs != f.reader.graph.ValidUntilUnixMS {
		t.Fatal("Preview extended native fixture window")
	}
	// A short deterministic host metadata window, not a real Android 30s gate.
	time.Sleep(time.Until(time.UnixMilli(review.ValidUntilUnixMs).Add(time.Millisecond)))
	if got := executeEnvelopeForTest(t, f.e, enhancementControlConfirm(t, review, 97050)); got.GetError() == nil || len(f.read(t).Slots) != 0 {
		t.Fatal("expired review confirmed or renewed", got)
	}
}

func TestEnhancementGrantControlSQLiteRestartRequiresFreshSourceRatherThanReceiptReplay(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	review := f.preview(t, f.previewRequest(true))
	command := enhancementControlConfirm(t, review, 97030)
	result := executeEnvelopeForTest(t, f.e, command).GetExecute().GetConfirmEnhancementGrant()
	if result == nil {
		t.Fatal("normal SQLite confirm failed")
	}
	lease, err := f.issue(t, result.Result.RecordId)
	if err != nil || !lease.Current() {
		t.Fatal(err)
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	// Flush/close retires this store's opaque custody, never merely a JSON DTO.
	if lease.Current() {
		t.Fatal("closed store lease remains current")
	}
	// The actual SQLite default-store replacement preserves history but gives
	// the new process/service no review lease or private committed anchor.
	// Keep the data path from Initialize's persisted response, not a new fixture.
	// Read is performed through a freshly published default service below.
	if err := appservice.ReplaceDefaultStore(f.dataDir); err != nil {
		t.Fatal(err)
	}
	f.svc = appservice.DefaultService()
	f.e.Service = f.svc
	t.Cleanup(func() { _ = f.svc.Close() })
	stored := f.read(t)
	if len(stored.Slots) != 1 || stored.Slots[0].Record.RecordId != result.Result.RecordId {
		t.Fatal("SQLite history lost", stored)
	}
	if got := executeEnvelopeForTest(t, f.e, command); got.GetExecute().GetConfirmEnhancementGrant() == nil {
		t.Fatal("durable receipt replay failed", got)
	}
	if issued, err := f.issue(t, result.Result.RecordId); err == nil || issued != nil {
		t.Fatal("historical receipt alone reconstructed runtime permission before current source admission")
	}
	f.choicesRequest.ExpectedStateVersion = stored.SourceStateVersion
	f.choicesRequest.ExpectedConfigurationRevision = stored.ConfigurationRevision
	artifact := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "restart-artifact", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PrepareTunnelArtifact{PrepareTunnelArtifact: &pb.PrepareTunnelArtifactRequest{ProfileId: f.profile, MinimumStateVersion: stored.SourceStateVersion, Target: pb.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO, HostExecutionCapability: tunnelArtifactHostExecutionCapabilityForTest(), SmartRouting: proto.Bool(false)}}})).GetExecute().GetPrepareTunnelArtifact()
	if artifact == nil {
		t.Fatal("restart artifact not freshly compiled")
	}
	f.reader.catalog.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
	f.reader.graph.Publication = f.reader.catalog.Publication
	f.choicesRequest.ExpectedArtifactSha256 = f.reader.catalog.Publication.ArtifactSHA256
	r := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "restart-choices", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: f.choicesRequest}}))
	f.choices = r.GetExecute().GetReadEnhancementGrantChoices()
	// Restart also loses artifact issuance; the metadata source must be freshly
	// compiled before admission. Neither failed read nor receipt can mint it.
	if f.choices == nil {
		t.Fatal("fresh restart source not admitted", r)
	}
	if issued, err := f.issue(t, result.Result.RecordId); err != nil || issued == nil || !issued.Current() || lease.Current() {
		t.Fatal("unchanged saved user permission did not revalidate under freshly admitted source", err)
	}
	if current := f.read(t); len(current.Slots) != 1 || !proto.Equal(current.Slots[0], stored.Slots[0]) {
		t.Fatal("runtime revalidation changed the original user consent or expiry")
	}
}
