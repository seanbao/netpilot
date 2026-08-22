package appservice

import (
	"context"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Current public Core composition tests use trusted Native facts, not real
// sockets or device routing. Every execution pointer comes from the actual
// Core factories after a separate public persistent review/confirmation.
// The exact pre-migration five test bodies are archived under
// tmp/target-aware-goal-20260908T023455Z/persistent-test-migration-6OJJzO.
type currentPersistentFixture struct {
	svc  *Service
	req  RuntimePersistentRepairPreviewRequest
	port *currentPersistentNativePort
}

type currentPersistentNativePort struct {
	*persistentScopedTestPort
	bindingReads int
	bindingHook  func(*persistentScopedTestBinding)
}

func (p *currentPersistentNativePort) PrepareRuntimePersistentRepairScopedBinding(ctx context.Context, r RuntimePersistentRepairScopedBindingRequest) (RuntimePersistentRepairScopedBindingWitness, error) {
	p.bindingReads++
	if p.bindingErr == nil && r.Record != nil && r.Record.Reviewed.SourceBindingSHA256 != p.source.facts.SourceBindingSHA256 {
		return nil, rulerepair.ErrPersistentRepairNeedsReview
	}
	w, err := p.persistentScopedTestPort.PrepareRuntimePersistentRepairScopedBinding(ctx, r)
	if err == nil && p.bindingHook != nil {
		p.bindingHook(w.(*persistentScopedTestBinding))
	}
	return w, err
}

func currentPersistent(t *testing.T, store *stateStore) *currentPersistentFixture {
	t.Helper()
	s, q, p := persistentScopedFixtureWithStore(t, store)
	return &currentPersistentFixture{s, q, &currentPersistentNativePort{persistentScopedTestPort: p}}
}
func (f *currentPersistentFixture) read(t *testing.T) RuntimePersistentRepairReadResult {
	t.Helper()
	r, err := f.svc.ReadRuntimePersistentRepairs(t.Context(), f.req.Context.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func (f *currentPersistentFixture) preview(t *testing.T) RuntimePersistentRepairPreview {
	t.Helper()
	f.req.ExpectedCollectionRevision = f.read(t).CollectionRevision
	f.req.Context.Scoped.ExpectedStateVersion = f.svc.stateStore().versionLocked()
	p, err := f.svc.PreviewRuntimePersistentRepair(t.Context(), f.req, f.port)
	if err != nil {
		t.Fatal(err)
	}
	if p.Scoped == nil || p.Reviewed.Path != "" {
		t.Fatal("not a current scoped review", p)
	}
	return p
}
func (f *currentPersistentFixture) command(t *testing.T, p RuntimePersistentRepairPreview, nonce int, expanded, priority bool) CoreMutationExecuteRequest {
	t.Helper()
	yes := true
	return mutationRequestForTest(t, time.Now(), nonce, CoreMutationApplyRuntimePersistentRepair, applyRuntimePersistentRepairPayload{AcknowledgeExpandedScope: expanded, AcknowledgePersistent: &yes, AcknowledgePriority: priority, ExpectedCollectionRevision: p.CollectionRevision, PreviewID: p.PreviewID, PreviewSHA256: p.PreviewSHA256, ProfileID: p.ProfileID})
}
func (f *currentPersistentFixture) execute(t *testing.T, q CoreMutationExecuteRequest) *CoreMutationOutcome {
	t.Helper()
	o, err := f.svc.ExecuteCoreMutation(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
func (f *currentPersistentFixture) apply(t *testing.T, nonce int) *CoreMutationOutcome {
	t.Helper()
	o := f.execute(t, f.command(t, f.preview(t), nonce, false, false))
	if o.State != MutationStateCommitted || o.PersistentRepair == nil {
		t.Fatal("independent persistent Apply", o)
	}
	return o
}
func (f *currentPersistentFixture) change(t *testing.T, nonce int, enabled *bool) (CoreMutationExecuteRequest, *CoreMutationOutcome) {
	t.Helper()
	r := f.read(t)
	item := r.Records[0]
	var q CoreMutationExecuteRequest
	if enabled == nil {
		q = mutationRequestForTest(t, time.Now(), nonce, CoreMutationRevokeRuntimePersistentRepair, revokeRuntimePersistentRepairPayload{ExpectedCollectionRevision: r.CollectionRevision, ExpectedRecordRevision: item.Revision, ExpectedRecordSHA256: item.RecordSHA256(), ProfileID: r.ProfileID, RecordID: item.RecordID()})
	} else {
		q = mutationRequestForTest(t, time.Now(), nonce, CoreMutationSetRuntimePersistentRepairEnabled, setRuntimePersistentRepairEnabledPayload{Enabled: enabled, ExpectedCollectionRevision: r.CollectionRevision, ExpectedConfigurationRevision: r.ConfigurationRevision, ExpectedRecordRevision: item.Revision, ExpectedRecordSHA256: item.RecordSHA256(), ProfileID: r.ProfileID, RecordID: item.RecordID()})
	}
	return q, f.execute(t, q)
}
func (f *currentPersistentFixture) execution(t *testing.T) *RuntimePersistentRepairScopedExecutionCollection {
	t.Helper()
	r := f.read(t)
	leases := []*RuntimePersistentRepairScopedExecutionLease{}
	for _, item := range r.Records {
		if item.Scoped == nil || item.State != RuntimePersistentRepairEnabled {
			continue
		}
		l, err := f.svc.PrepareRuntimePersistentRepairScopedExecution(t.Context(), RuntimePersistentRepairScopedExecutionRequest{ProfileID: r.ProfileID, RecordID: item.RecordID(), ExpectedRecordRevision: item.Revision, ExpectedRecordSHA256: item.RecordSHA256(), ExpectedCollectionRevision: r.CollectionRevision, ExpectedConfigurationRevision: r.ConfigurationRevision, ExpectedStateVersion: r.SourceStateVersion, CatalogIdentitySHA256: f.req.Context.Scoped.CatalogIdentitySHA256}, f.port)
		if err != nil {
			t.Fatal(err)
		}
		leases = append(leases, l)
		r = f.read(t)
	}
	c, err := f.svc.PrepareRuntimePersistentRepairScopedCollection(t.Context(), RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: r.ProfileID, ExpectedConfigurationRevision: r.ConfigurationRevision, ExpectedStateVersion: r.SourceStateVersion, CatalogIdentitySHA256: f.req.Context.Scoped.CatalogIdentitySHA256, ExpectedCollectionRevision: r.CollectionRevision, PreparedLeases: leases})
	if err != nil || c == nil || !c.Current() {
		t.Fatal("actual factory current complete collection", err)
	}
	return c
}
func (f *currentPersistentFixture) rebind(t *testing.T) error {
	t.Helper()
	r := f.read(t)
	return f.svc.ReconcileRuntimePersistentRepairScopedBindings(t.Context(), RuntimePersistentRepairScopedExecutionCollectionRequest{ProfileID: r.ProfileID, ExpectedConfigurationRevision: r.ConfigurationRevision, ExpectedStateVersion: r.SourceStateVersion, CatalogIdentitySHA256: f.req.Context.Scoped.CatalogIdentitySHA256, ExpectedCollectionRevision: r.CollectionRevision}, f.port)
}
func (f *currentPersistentFixture) use(c *RuntimePersistentRepairScopedExecutionCollection, name string) *persistentScopedTestUse {
	l := c.Leases()[0]
	r := l.Record()
	now := time.Now().UnixMilli()
	return &persistentScopedTestUse{lease: l, collection: c, current: true, facts: RuntimePersistentRepairScopedUseFacts{AttemptReference: name, RecordID: r.ID, RecordRevision: r.Revision, ActivationRevision: l.ActivationRevision(), CollectionEpoch: c.Binding().Epoch, RecordSHA256: r.IdentitySHA256, Publication: l.Publication(), Rule: r.Reviewed.Rule, Target: r.Reviewed.Evidence.Target.Identity, DestinationIP: r.Reviewed.Evidence.Target.Address, AdapterChain: []string{"demo-ss-1", "AUTO"}, StartedAtUnixMS: now, EndedAtUnixMS: now, UploadBytes: 10, DownloadBytes: 20, Outcome: "stream_complete"}}
}
func (f *currentPersistentFixture) clear(t *testing.T) {
	t.Helper()
	target := f.req.Context.Scoped.Target
	if _, err := f.svc.ClearRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.req.Context.ProfileID, Target: &target, NowUnixMS: time.Now().UnixMilli()}); err != nil {
		t.Fatal(err)
	}
}
func (f *currentPersistentFixture) sourceChanged() {
	f.port.source.facts.SourceBindingSHA256 = rulerepair.ScopedPersistentRepairSourceBinding(f.port.source.facts)
}

func (f *currentPersistentFixture) overlay(t *testing.T, rule model.RuleOverlay, nonce int) {
	t.Helper()
	p := upsertRuleOverlayMutationPayload{ProfileID: f.req.Context.ProfileID, Create: runtimeRuleMutationCommandForTest(t, f.svc, f.req.Context.ProfileID, rule)}
	if o := f.execute(t, mutationRequestForTest(t, time.Now(), nonce, CoreMutationUpsertRuleOverlay, p)); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
}
func (f *currentPersistentFixture) policy(t *testing.T, policy model.RuntimePolicy, nonce int) {
	t.Helper()
	p := runtimePolicyMutationPayloadForTest(t, f.svc, f.req.Context.ProfileID, policy)
	if o := f.execute(t, mutationRequestForTest(t, time.Now(), nonce, CoreMutationUpsertRuntimePolicy, p)); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
}

func (f *currentPersistentFixture) readmit(t *testing.T, change func(*RuntimeCatalogPublication)) {
	t.Helper()
	reader := f.svc.stateStore().runtimeCatalogAccepted.Reader.(*enhancementExecutionTestReader)
	change(&reader.capture.Publication)
	reader.graph.Publication = reader.capture.Publication
	config := runtimeConfigForMutationTest(t, f.svc, f.req.Context.ProfileID)
	r, err := f.svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch,
		ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, reader)
	if err != nil {
		t.Fatal(err)
	}
	f.req.Context.Scoped.CatalogIdentitySHA256 = r.Catalog.IdentitySHA256
}

type currentPersistentInstallation struct {
	collection *RuntimePersistentRepairScopedExecutionCollection
	current    bool
	err        error
	facts      func(RuntimePersistentRepairScopedInstallationFacts) RuntimePersistentRepairScopedInstallationFacts
	installed  func([]*RuntimePersistentRepairScopedExecutionLease) []*RuntimePersistentRepairScopedExecutionLease
}

func (w *currentPersistentInstallation) NativeCurrent() bool { return w.current }
func (w *currentPersistentInstallation) Facts() RuntimePersistentRepairScopedInstallationFacts {
	b := w.collection.Binding()
	v := RuntimePersistentRepairScopedInstallationFacts{ProfileID: b.ProfileID, CollectionRevision: b.CollectionRevision, CatalogIdentitySHA256: b.CatalogIdentitySHA256, Epoch: b.Epoch, Publication: b.Publication, RecordIDs: b.RecordIDs, ObservedAtUnixMS: time.Now().UnixMilli(), ValidUntilUnixMS: b.ValidUntilUnixMS}
	if w.facts != nil {
		v = w.facts(v)
	}
	return v
}
func (w *currentPersistentInstallation) Installed() []*RuntimePersistentRepairScopedExecutionLease {
	v := w.collection.Leases()
	if w.installed != nil {
		v = w.installed(v)
	}
	return v
}
func (w *currentPersistentInstallation) ReadRuntimePersistentRepairScopedExecution(context.Context, string) (RuntimePersistentRepairScopedInstallationWitness, error) {
	return w, w.err
}
func (f *currentPersistentFixture) status(t *testing.T, w RuntimePersistentRepairScopedExecutionReader) RuntimePersistentRepairReadResult {
	t.Helper()
	r, err := f.svc.ReadRuntimePersistentRepairsWithScopedExecution(t.Context(), f.req.Context.ProfileID, w)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
