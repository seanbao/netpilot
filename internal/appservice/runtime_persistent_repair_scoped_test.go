package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Trusted composition fixture exercises the real Core transactions/custody,
// not native actors, sockets, VPN, source authenticity or device acceptance.
type persistentScopedTestSource struct {
	prepared   RuntimeTemporaryTargetScopedPreparedWitness
	comparison RuntimeTemporaryTargetScopedComparisonWitness
	facts      rulerepair.ScopedPersistentRepairSourceFacts
	current    bool
}

func (w *persistentScopedTestSource) NativeCurrent() bool { return w.current }
func (w *persistentScopedTestSource) Preparation() RuntimeTemporaryTargetScopedPreparedWitness {
	return w.prepared
}
func (w *persistentScopedTestSource) Comparison() RuntimeTemporaryTargetScopedComparisonWitness {
	return w.comparison
}
func (w *persistentScopedTestSource) Facts() rulerepair.ScopedPersistentRepairSourceFacts {
	return persistentScopedClone(w.facts)
}

type persistentScopedTestBinding struct {
	facts   RuntimePersistentRepairScopedBindingFacts
	current bool
}

func (w *persistentScopedTestBinding) NativeCurrent() bool { return w.current }
func (w *persistentScopedTestBinding) Facts() RuntimePersistentRepairScopedBindingFacts {
	return persistentScopedClone(w.facts)
}

type persistentScopedTestPort struct {
	*temporaryScopedComparisonTestPort
	source     *persistentScopedTestSource
	binding    *persistentScopedTestBinding
	reads      int
	bindingErr error
}

func (p *persistentScopedTestPort) ReadRuntimeTemporaryTargetRouteAuthority(context.Context) (RuntimeTemporaryTargetRouteNativeAuthority, error) {
	return RuntimeTemporaryTargetRouteNativeAuthority{}, ErrRuntimeTemporaryTargetRouteSource
}
func (p *persistentScopedTestPort) ValidateRuntimeTemporaryTargetRouteAuthority(context.Context, RuntimeTemporaryTargetRouteNativeAuthority) error {
	return ErrRuntimeTemporaryTargetRouteSource
}
func (p *persistentScopedTestPort) ValidateRuntimeTemporaryTargetRouteDestination(context.Context, RuntimeTemporaryTargetRouteNativeAuthority, string) error {
	return ErrRuntimeTemporaryTargetRouteSource
}
func (p *persistentScopedTestPort) ReadRuntimePersistentRepairScopedSource(_ context.Context, r RuntimePersistentRepairScopedSourceRequest) (RuntimePersistentRepairScopedSourceWitness, error) {
	p.reads++
	if r.Preparation != p.temporaryScopedTestPort || r.Comparison != p.comparison || r.SelectedCandidateReference != p.source.facts.SelectedCandidateReference {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	p.source.prepared, p.source.comparison = r.Preparation, r.Comparison
	return p.source, nil
}
func (p *persistentScopedTestPort) PrepareRuntimePersistentRepairScopedBinding(_ context.Context, r RuntimePersistentRepairScopedBindingRequest) (RuntimePersistentRepairScopedBindingWitness, error) {
	if p.bindingErr != nil {
		return nil, p.bindingErr
	}
	if r.Record == nil || r.Record.Reviewed.SourceBindingSHA256 != p.source.facts.SourceBindingSHA256 {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	now := time.Now().UnixMilli()
	p.binding = &persistentScopedTestBinding{current: true, facts: RuntimePersistentRepairScopedBindingFacts{ProfileID: r.ProfileID, ConfigurationRevision: r.ConfigurationRevision, SourceBindingSHA256: p.source.facts.SourceBindingSHA256, RecipeIdentitySHA256: p.source.facts.Recipe.IdentitySHA256, Rule: p.source.facts.Rule, Publication: r.Publication, NetworkContextID: "actual-network:fixture", DNSContextID: "actual-dns:fixture", IssuedAtUnixMS: now, ValidUntilUnixMS: now + 30000, ScopeSnapshot: p.source.facts.ScopeSnapshot}}
	return p.binding, nil
}

func TestScopedPersistentSourceReconciliationIncludesDisabledAndCannotRevive(t *testing.T) {
	svc, req, port := persistentScopedFixture(t)
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	if out := persistentScopedApply(t, svc, preview, &yes, false, false, 91831); out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	read, _ := svc.ReadRuntimePersistentRepairs(t.Context(), req.Context.ProfileID)
	r := read.Records[0]
	enable := false
	disable := mutationRequestForTest(t, time.Now(), 91832, CoreMutationSetRuntimePersistentRepairEnabled, setRuntimePersistentRepairEnabledPayload{Enabled: &enable, ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.RecordSHA256(), ProfileID: read.ProfileID, RecordID: r.RecordID()})
	if out, err := svc.ExecuteCoreMutation(t.Context(), disable); err != nil || out.State != MutationStateCommitted {
		t.Fatal(err, out)
	}
	read, _ = svc.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	port.bindingErr = rulerepair.ErrPersistentRepairNeedsReview
	if err := svc.ReconcileRuntimePersistentRepairScopedBindings(t.Context(), RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: read.ProfileID, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision}, port); err != nil {
		t.Fatal(err)
	}
	after, _ := svc.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if after.Records[0].State != RuntimePersistentRepairNeedsReview || !reflect.DeepEqual(after.Records[0].Scoped, r.Scoped) {
		t.Fatal("source change erased record or allowed disabled bypass", after)
	}
	port.bindingErr = nil
	enable = true
	item := after.Records[0]
	resume := mutationRequestForTest(t, time.Now(), 91833, CoreMutationSetRuntimePersistentRepairEnabled, setRuntimePersistentRepairEnabledPayload{Enabled: &enable, ExpectedCollectionRevision: after.CollectionRevision, ExpectedConfigurationRevision: after.ConfigurationRevision, ExpectedRecordRevision: item.Revision, ExpectedRecordSHA256: item.RecordSHA256(), ProfileID: after.ProfileID, RecordID: item.RecordID()})
	if out, err := svc.ExecuteCoreMutation(t.Context(), resume); err != nil || out.State != MutationStateRejectedTerminal {
		t.Fatal("equal content/restored source revived old consent", err, out)
	}
}

func TestScopedPersistentStoredVariantPreservesLegacyRecordBytesAndHashes(t *testing.T) {
	svc, req, port := persistentScopedFixture(t)
	store := svc.stateStore()
	legacy := persistentStorageRecord(t, store, req.Context.ProfileID, 2)
	seedPersistentStorage(t, store, legacy)
	before, _ := json.Marshal(store.state.RuntimePersistentRepairs.Records[0].Record)
	read, _ := svc.ReadRuntimePersistentRepairs(t.Context(), req.Context.ProfileID)
	req.ExpectedCollectionRevision = read.CollectionRevision
	req.Context.Scoped.ExpectedStateVersion = read.SourceStateVersion
	p, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	if out := persistentScopedApply(t, svc, p, &yes, false, true, 91841); out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	read, _ = svc.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if len(read.Records) != 2 {
		t.Fatal("legacy record removed")
	}
	found := false
	for _, item := range read.Records {
		if item.Scoped == nil {
			after, _ := json.Marshal(item.Record)
			if string(after) != string(before) || item.RecordSHA256() != legacy.IdentitySHA256 || item.RecordID() != legacy.ID {
				t.Fatal("old payload/hash/id changed")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("old record variant lost")
	}
	encoded, _ := json.Marshal(store.state.RuntimePersistentRepairs)
	var round runtimePersistentRepairState
	if err := json.Unmarshal(encoded, &round); err != nil {
		t.Fatal(err)
	}
	copy := store.state
	copy.RuntimePersistentRepairs = &round
	if err := validateRuntimePersistentRepairs(&copy); err != nil {
		t.Fatal(err)
	}
}

func persistentScopedFixture(t *testing.T) (*Service, RuntimePersistentRepairPreviewRequest, *persistentScopedTestPort) {
	return persistentScopedFixtureWithStore(t, nil)
}

func persistentScopedFixtureWithStore(t *testing.T, store *stateStore) (*Service, RuntimePersistentRepairPreviewRequest, *persistentScopedTestPort) {
	t.Helper()
	svc, temporary, p := temporaryScopedComparisonFixtureWithStore(t, false, store)
	h := func(v string) string { return "sha256:" + strings.Repeat(v, 64) }
	root := rulerepair.ScopedPersistentRouteRole{SourceKind: "configured", Name: "AUTO", Kind: "Selector", SemanticSHA256: h("a"), MemberSetSHA256: h("b")}
	member := rulerepair.ScopedPersistentRouteRole{SourceKind: "configured", Name: "demo-ss-1", Kind: "Shadowsocks", ConfigurationSHA256: h("c"), SemanticSHA256: h("d")}
	recipe := rulerepair.ScopedPersistentPathRecipe{SchemaVersion: 1, Kind: rulerepair.ScopedPersistentOriginalGroupMember, OriginalRoot: root, SelectedRoot: root, FirstMember: &member, NestedBehavior: "native", OriginalDirection: "direct", SelectedDirection: "proxy"}
	recipe.IdentitySHA256 = rulerepair.ScopedPersistentPathRecipeIdentity(recipe)
	source := &persistentScopedTestSource{current: true}
	facts := p.facts
	profile := svc.stateStore().state.Profiles[temporary.Context.ProfileID].Profile
	source.facts = rulerepair.ScopedPersistentRepairSourceFacts{SchemaVersion: 1, CaptureReference: "actual-source:fixture", ProfileID: temporary.Context.ProfileID, ProfileContentSHA256: profile.ContentSHA256, ConfigurationRevision: temporary.Context.ExpectedConfigurationRevision, Rule: persistentScopedRule(facts.Rule), Recipe: recipe,
		ScopeSnapshot: rulerepair.SnapshotInput{ProfileID: temporary.Context.ProfileID, ConfigurationRevision: temporary.Context.ExpectedConfigurationRevision, ArtifactSHA256: facts.Publication.ArtifactSHA256, CapturedRulesRevision: facts.Publication.RuleRevision, Rules: []rulerepair.Rule{{Fingerprint: facts.Rule.RuleFingerprint, Source: "actual-rule-provider:fixture", Path: "AUTO", Disposition: "route", Predicate: rulerepair.Predicate{Kind: "domain", Value: temporary.Context.Scoped.Target.Value}}}, Providers: []rulerepair.Provider{{Name: "actual-address-set", ContentRevision: h("8"), Predicate: rulerepair.Predicate{Kind: "ip_cidr", Value: "93.184.216.0/24"}}}}, ObservationReference: facts.ObservationReference, AttemptReference: facts.Observation.AttemptReference, OriginalCandidateReference: facts.OriginalCandidateReference, SelectedCandidateReference: temporary.SelectedCandidateReference, IssuedAtUnixMS: facts.IssuedAtUnixMS, ValidUntilUnixMS: facts.ValidUntilUnixMS}
	source.facts.SourceBindingSHA256 = rulerepair.ScopedPersistentRepairSourceBinding(source.facts)
	port := &persistentScopedTestPort{temporaryScopedComparisonTestPort: p, source: source}
	read, err := svc.ReadRuntimePersistentRepairs(t.Context(), temporary.Context.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	return svc, RuntimePersistentRepairPreviewRequest{Context: temporary.Context, ExpectedCollectionRevision: read.CollectionRevision, ComparisonReference: temporary.ComparisonReference, SelectedCandidateReference: temporary.SelectedCandidateReference,
		PersistentPermissions: &RuntimePersistentRepairScopedPermissionIntent{WithinOriginalGroup: &yes, AllowSelectedOtherRoot: &no, DirectToProxy: &yes, ProxyToDirect: &no}}, port
}
func persistentScopedApply(t *testing.T, svc *Service, p RuntimePersistentRepairPreview, present *bool, expanded, priority bool, nonce int) *CoreMutationOutcome {
	t.Helper()
	now := time.Now()
	request := mutationRequestForTest(t, now, nonce, CoreMutationApplyRuntimePersistentRepair, applyRuntimePersistentRepairPayload{AcknowledgeExpandedScope: expanded, AcknowledgePersistent: present, AcknowledgePriority: priority, ExpectedCollectionRevision: p.CollectionRevision, PreviewID: p.PreviewID, PreviewSHA256: p.PreviewSHA256, ProfileID: p.ProfileID})
	out, err := svc.ExecuteCoreMutation(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestScopedPersistentPublicPreviewIndependentApplyAndOpaqueCurrentExecution(t *testing.T) {
	svc, req, port := persistentScopedFixture(t)
	before := cloneStateFile(svc.stateStore().state)
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Scoped == nil || preview.Reviewed.Path != "" || preview.Scoped.Recipe.FirstMember.Name != "demo-ss-1" || preview.Scoped.BusinessCompletion != "unconfirmed" {
		t.Fatal("scoped recipe downconverted to legacy permission", preview)
	}
	if !reflect.DeepEqual(before, svc.stateStore().state) {
		t.Fatal("preview changed durable user data")
	}
	if out := persistentScopedApply(t, svc, preview, nil, false, false, 91801); out.State != MutationStateRejectedTerminal {
		t.Fatal("independent persistent presence missing", out)
	}
	yes := true
	out := persistentScopedApply(t, svc, preview, &yes, false, false, 91802)
	if out.State != MutationStateCommitted || out.PersistentRepair == nil {
		t.Fatal("independent durable apply", out)
	}
	read, err := svc.ReadRuntimePersistentRepairs(t.Context(), req.Context.ProfileID)
	if err != nil || len(read.Records) != 1 || read.Records[0].Scoped == nil || read.Records[0].Record.ID != "" {
		t.Fatal("record variant lost", err, read)
	}
	r := read.Records[0]
	if r.Scoped.Origin != "explicit_persistent_review_confirm" || r.Scoped.Reviewed.Evidence.ComparisonReference != req.ComparisonReference || r.Scoped.Reviewed.Permissions.ProxyToDirect {
		t.Fatal("old temporary permission broadened", r)
	}
	if !reflect.DeepEqual(before.Profiles, svc.stateStore().state.Profiles) || !reflect.DeepEqual(before.RuleOverlays, svc.stateStore().state.RuleOverlays) {
		t.Fatal("original YAML/overlays rewritten")
	}
	lease, err := svc.PrepareRuntimePersistentRepairScopedExecution(t.Context(), RuntimePersistentRepairScopedExecutionRequest{ProfileID: read.ProfileID, RecordID: r.RecordID(), ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.RecordSHA256(), ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256}, port)
	if err != nil || lease == nil || !lease.Current() {
		t.Fatal("opaque current binding", err)
	}
	collection, err := svc.PrepareRuntimePersistentRepairScopedCollection(t.Context(), RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: read.ProfileID, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision, PreparedLeases: []*RuntimePersistentRepairScopedExecutionLease{lease}})
	if err != nil || collection == nil || !collection.Current() {
		t.Fatal("complete opaque collection", err)
	}
	if _, err := json.Marshal(lease); err == nil {
		t.Fatal("opaque lease serialized")
	}
	if _, err := json.Marshal(collection); err == nil {
		t.Fatal("opaque cohort serialized")
	}
	if (&RuntimePersistentRepairScopedExecutionLease{}).Current() || (&RuntimePersistentRepairScopedExecutionCollection{}).Current() {
		t.Fatal("literal actor permission")
	}
	port.comparison.current = false
	port.source.current = false
	if !lease.Current() || !collection.Current() {
		t.Fatal("saved independent permission still depends on expired diagnostic/temporary witness")
	}
	port.binding.current = false
	if lease.Current() || collection.Current() {
		t.Fatal("lost actual current Native binding ignored")
	}
	if _, err := svc.PrepareRuntimePersistentRepairScopedCollection(t.Context(), RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: read.ProfileID, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision}); err == nil {
		t.Fatal("partial empty collection replaced active record")
	}
}

func TestScopedPersistentPublicPreviewRejectsLegacyBorrowingAndBroaderPermissions(t *testing.T) {
	for _, reason := range []string{"legacy-path", "legacy-proof-hash", "missing-presence", "extra-direction", "lost-source", "source-identity", "foreign-branch"} {
		t.Run(reason, func(t *testing.T) {
			svc, req, port := persistentScopedFixture(t)
			switch reason {
			case "legacy-path":
				req.SelectedPath = model.PathRef{Type: "PATH_TYPE_NODE", Name: "demo-ss-1"}
			case "legacy-proof-hash":
				req.ComparisonIdentitySHA256 = port.comparison.facts.IdentitySHA256
			case "missing-presence":
				req.PersistentPermissions.ProxyToDirect = nil
			case "extra-direction":
				yes := true
				req.PersistentPermissions.ProxyToDirect = &yes
			case "lost-source":
				port.source.current = false
			case "source-identity":
				port.source.facts.SourceBindingSHA256 = "sha256:" + strings.Repeat("f", 64)
			case "foreign-branch":
				req.SelectedCandidateReference = "global-node:demo-ss-1"
			}
			if _, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port); err == nil {
				t.Fatal("untrusted scoped authority accepted")
			}
			if svc.stateStore().state.RuntimePersistentRepairs != nil {
				t.Fatal("reject mutated data")
			}
		})
	}
}

func TestScopedPersistentSourceChangeAfterReviewCannotCommit(t *testing.T) {
	svc, req, port := persistentScopedFixture(t)
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	port.source.current = false
	yes := true
	if out := persistentScopedApply(t, svc, preview, &yes, false, false, 91811); out.State != MutationStateRejectedTerminal {
		t.Fatal(out)
	}
	if svc.stateStore().state.RuntimePersistentRepairs != nil {
		t.Fatal("stale source applied")
	}
}

type persistentScopedTestInstallation struct {
	collection *RuntimePersistentRepairScopedExecutionCollection
	current    bool
}

func (w *persistentScopedTestInstallation) NativeCurrent() bool { return w.current }
func (w *persistentScopedTestInstallation) Facts() RuntimePersistentRepairScopedInstallationFacts {
	b := w.collection.Binding()
	return RuntimePersistentRepairScopedInstallationFacts{ProfileID: b.ProfileID, CollectionRevision: b.CollectionRevision, CatalogIdentitySHA256: b.CatalogIdentitySHA256, Epoch: b.Epoch, Publication: b.Publication, RecordIDs: b.RecordIDs, ObservedAtUnixMS: time.Now().Add(-time.Millisecond).UnixMilli(), ValidUntilUnixMS: b.ValidUntilUnixMS}
}
func (w *persistentScopedTestInstallation) Installed() []*RuntimePersistentRepairScopedExecutionLease {
	return w.collection.Leases()
}

type persistentScopedTestStatusPort struct {
	*persistentScopedTestPort
	installed *persistentScopedTestInstallation
}

func (p *persistentScopedTestStatusPort) ReadRuntimePersistentRepairScopedExecution(context.Context, string) (RuntimePersistentRepairScopedInstallationWitness, error) {
	return p.installed, nil
}

type persistentScopedTestUse struct {
	lease      *RuntimePersistentRepairScopedExecutionLease
	collection *RuntimePersistentRepairScopedExecutionCollection
	facts      RuntimePersistentRepairScopedUseFacts
	current    bool
}

func (w *persistentScopedTestUse) ScopedUseCollection() *RuntimePersistentRepairScopedExecutionCollection {
	return w.collection
}

func (w *persistentScopedTestUse) NativeCurrent() bool { return w.current }
func (w *persistentScopedTestUse) Execution() *RuntimePersistentRepairScopedExecutionLease {
	return w.lease
}
func (w *persistentScopedTestUse) Facts() RuntimePersistentRepairScopedUseFacts {
	return persistentScopedClone(w.facts)
}

func TestScopedPersistentActualIssuanceStatusUseToggleAndRevocationStaySeparate(t *testing.T) {
	svc, req, port := persistentScopedFixture(t)
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	if out := persistentScopedApply(t, svc, preview, &yes, false, false, 91821); out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	read, _ := svc.ReadRuntimePersistentRepairs(t.Context(), req.Context.ProfileID)
	r := read.Records[0]
	l, err := svc.PrepareRuntimePersistentRepairScopedExecution(t.Context(), RuntimePersistentRepairScopedExecutionRequest{ProfileID: read.ProfileID, RecordID: r.RecordID(), ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.RecordSHA256(), ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256}, port)
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.PrepareRuntimePersistentRepairScopedCollection(t.Context(), RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: read.ProfileID, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision, PreparedLeases: []*RuntimePersistentRepairScopedExecutionLease{l}})
	if err != nil {
		t.Fatal(err)
	}
	status, err := svc.ReadRuntimePersistentRepairsWithScopedExecution(t.Context(), read.ProfileID, &persistentScopedTestStatusPort{port, &persistentScopedTestInstallation{c, true}})
	if err != nil || status.ExecutionStatuses[r.RecordID()].State != "confirmed_active" {
		t.Fatal("original opaque installation membership not joined", err, status.ExecutionStatuses)
	}
	now := time.Now().UnixMilli()
	u := &persistentScopedTestUse{lease: l, collection: c, current: true, facts: RuntimePersistentRepairScopedUseFacts{AttemptReference: "actual-allocated-use:fixture", RecordID: r.RecordID(), RecordRevision: r.SavedRevision(), ActivationRevision: r.Revision, CollectionEpoch: read.Epoch, RecordSHA256: r.RecordSHA256(), Publication: l.Publication(), Rule: r.Scoped.Reviewed.Rule, Target: r.Scoped.Reviewed.Evidence.Target.Identity, DestinationIP: r.Scoped.Reviewed.Evidence.Target.Address, AdapterChain: []string{"demo-ss-1", "AUTO"}, StartedAtUnixMS: now, EndedAtUnixMS: now, UploadBytes: 10, DownloadBytes: 20, Outcome: "stream_complete"}}
	// A genuine admitted flow retains its original private cohort even when
	// subsequent metadata publications evict the bounded issuance book.
	svc.stateStore().runtimePersistentRepairIssued = nil
	report, err := svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), read.ProfileID, []RuntimePersistentRepairScopedUseWitness{u})
	if err != nil || report.AcceptedCount != 1 {
		t.Fatal(err, report)
	}
	report, err = svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), read.ProfileID, []RuntimePersistentRepairScopedUseWitness{u})
	if err != nil || report.DuplicateCount != 1 {
		t.Fatal("duplicate original use", err, report)
	}
	for i, enable := range []bool{false, true} {
		current, _ := svc.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
		item := current.Records[0]
		command := mutationRequestForTest(t, time.Now(), 91822+i, CoreMutationSetRuntimePersistentRepairEnabled, setRuntimePersistentRepairEnabledPayload{Enabled: &enable, ExpectedCollectionRevision: current.CollectionRevision, ExpectedConfigurationRevision: current.ConfigurationRevision, ExpectedRecordRevision: item.Revision, ExpectedRecordSHA256: item.RecordSHA256(), ProfileID: read.ProfileID, RecordID: item.RecordID()})
		out, err := svc.ExecuteCoreMutation(t.Context(), command)
		if err != nil || out.State != MutationStateCommitted {
			t.Fatal(err, out)
		}
		after, _ := svc.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
		if !reflect.DeepEqual(after.Records[0].Scoped, r.Scoped) || after.Records[0].SavedRevision() != r.SavedRevision() {
			t.Fatal("toggle rewrote recipe/provenance/saved priority")
		}
	}
	if l.Current() || c.Current() {
		t.Fatal("old activation lease revived after toggle cycle")
	}
	current, _ := svc.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	item := current.Records[0]
	command := mutationRequestForTest(t, time.Now(), 91824, CoreMutationRevokeRuntimePersistentRepair, revokeRuntimePersistentRepairPayload{ExpectedCollectionRevision: current.CollectionRevision, ExpectedRecordRevision: item.Revision, ExpectedRecordSHA256: item.RecordSHA256(), ProfileID: read.ProfileID, RecordID: item.RecordID()})
	out, err := svc.ExecuteCoreMutation(t.Context(), command)
	if err != nil || out.State != MutationStateCommitted {
		t.Fatal(err, out)
	}
	after, _ := svc.ReadRuntimePersistentRepairs(t.Context(), read.ProfileID)
	if after.Records[0].State != RuntimePersistentRepairRevoked || !reflect.DeepEqual(after.Records[0].Scoped, r.Scoped) || len(after.Records[0].ScopedRecentUses) != 1 {
		t.Fatal("revoke erased original record/use")
	}
}
