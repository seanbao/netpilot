package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// Current public scope/opaque flow/trial and real SQLite transactions over the
// existing trusted Native test port. Old ORIGINAL-rule diagnostic rows below
// are only data for the legacy page's frozen pagination contract: no named
// alternative, implicit all_rules execution, private grant or plan is revived.
type currentScopedTransferControlFixture struct {
	f   *legacyPositiveScopedTransfer
	req RuntimeCatalogPlanRequest
}

func newCurrentScopedTransferControl(t *testing.T, store *stateStore) *currentScopedTransferControlFixture {
	t.Helper()
	f := newLegacyPositiveScopedTransfer(t, store, false)
	f.query.Target.Identity.Value = "a.example"
	f.query.RuleFingerprint = f.reader.capture.Rules[0].RuleFingerprint
	f.query.BindingOrdinal = 0
	b := f.lease.Binding()
	req := RuntimeCatalogPlanRequest{ProfileID: b.ProfileID, CatalogIdentitySHA256: b.CatalogIdentitySHA256, NowUnixMS: f.clock.Load(),
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 1, RouteEpoch: 1}}
	c := &currentScopedTransferControlFixture{f: f, req: req}
	return c
}

func (c *currentScopedTransferControlFixture) page(t *testing.T) *RuntimeTargetEvidencePage {
	t.Helper()
	target := c.f.query.Target.Identity
	page := targetPageForTest(t, c.f.svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: c.req.ProfileID, Target: &target, PageSize: 1, NetworkContext: c.req.NetworkContext}}, c.f.clock.Load())
	if page.TransferControl == nil {
		t.Fatal("public exact target control header missing")
	}
	return page
}

func (c *currentScopedTransferControlFixture) diagnosticPageRows(t *testing.T) {
	t.Helper()
	cold := runtimeCatalogTestBuild(t, c.f.svc, c.req)
	for i := 0; i < 2; i++ {
		now := c.f.clock.Add(10)
		event := runtimeCatalogTestEvent(t, cold, 0, "a.example", "AUTO", "current-control-history-"+string(rune('a'+i)), "returned_connection", now-6)
		result := runtimeCatalogTestReport(t, c.f.svc, c.req, now, event)
		if result.AcceptedCount != 1 || result.RejectedCount != 0 {
			t.Fatal("original-rule diagnostic storage row missing", result)
		}
	}
	if page := c.page(t); len(page.Items) != 1 || page.NextPageToken == "" {
		t.Fatal("positive historical rows did not produce a genuine frozen continuation")
	}
}

func (c *currentScopedTransferControlFixture) command(t *testing.T, nonce int, paused bool) CoreMutationExecuteRequest {
	t.Helper()
	return mutationRequestForTest(t, time.UnixMilli(c.f.clock.Load()), nonce, CoreMutationSetRuntimeTargetTransferPaused,
		transferControlPayloadForTest(c.page(t), c.f.query.Target.Identity, paused))
}

func (c *currentScopedTransferControlFixture) mutate(t *testing.T, nonce int, paused bool) (CoreMutationExecuteRequest, *CoreMutationOutcome) {
	t.Helper()
	command := c.command(t, nonce, paused)
	outcome := executeMutationForTest(t, c.f.svc, command, time.UnixMilli(c.f.clock.Load()))
	if outcome.State != MutationStateCommitted || outcome.TargetTransferControl == nil || outcome.TargetTransferControl.Paused != paused || !outcome.TargetTransferControl.AppliesToNewConnections {
		t.Fatal("public current scoped control failed", outcome)
	}
	return command, outcome
}

func (c *currentScopedTransferControlFixture) decision(t *testing.T) runtimeTransferDecision {
	t.Helper()
	key, ok := c.f.learner.private.key(c.f.lease, c.f.query, c.f.clock.Load())
	entry := c.f.learner.private.cache.view.Load().entries[key]
	if !ok || entry.transfer == nil {
		t.Fatal("genuine current scoped transfer decision absent")
	}
	return cloneScopedTransferState(entry.transfer).Decision
}

func currentScopedTransferControlDurableReplayPauseResumeAndClear(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := newCurrentScopedTransferControl(t, store)
	c.diagnosticPageRows(t)
	initial := c.page(t)
	if *initial.TransferControl != (RuntimeTargetTransferControl{}) {
		t.Fatal("new target must use automatic selection")
	}
	for i := 0; i < 2; i++ {
		c.f.stream(t, "pre-pause-baseline-"+string(rune('a'+i)), 0, nil, "198.51.100.1", false, nil, 64<<10)
	}
	firstCommand, paused := c.mutate(t, 120001, true)
	replay := executeMutationForTest(t, c.f.svc, firstCommand, time.UnixMilli(c.f.clock.Load()))
	if !replay.Replayed || !reflect.DeepEqual(replay.TargetTransferControl, paused.TargetTransferControl) {
		t.Fatal("retry changed immutable current control receipt")
	}
	// The third real admitted stream still supplies data, but an explicit
	// committed pause must prevent automatic issuance of exploration credit.
	c.f.stream(t, "third-baseline-while-paused", 0, nil, "198.51.100.1", false, nil, 64<<10)
	before := c.decision(t)
	if len(before.Samples) != 3 || before.Trial != nil {
		t.Fatal("paused qualified baseline lost samples or issued trial")
	}
	frozen := c.page(t)
	if !frozen.TransferControl.Paused || len(frozen.Items) != 1 || !frozen.Items[0].TransferPaused || frozen.NextPageToken == "" {
		t.Fatal("public positive frozen page did not report current target pause")
	}
	if h, ok := c.f.learner.Read(c.f.lease, c.f.query, c.f.clock.Load()); ok && (h.Trial != nil || h.TransferTrialPreference != nil || h.TransferComparison != nil || h.TransferCollectionPreference != nil) {
		t.Fatal("paused current read published execution preference")
	}
	c.mutate(t, 120002, false)
	// A pure read/plan cannot manufacture a trial. A NEW independently
	// admitted ordinary stream re-evaluates the unchanged qualified baseline.
	c.f.stream(t, "post-resume-new-ordinary-stream", 0, nil, "198.51.100.1", false, nil, 64<<10)
	trial := c.f.health(t).Trial
	if trial == nil || !trial.Current() {
		t.Fatal("resume plus new actual evidence did not permit default finite trial")
	}
	metadata := trial.Metadata()
	if metadata.MaxNewConnections != 3 || metadata.MaxConcurrentConnections != 1 || metadata.DialTimeoutMS != 1000 || !reflect.DeepEqual(before.Samples, c.decision(t).Samples) {
		t.Fatal("resume changed original samples or finite allowance")
	}
	c.mutate(t, 120003, true)
	if trial.Current() {
		t.Fatal("pause republished original trial")
	}
	c.mutate(t, 120004, false)
	if !trial.Current() || trial.Metadata() != metadata || c.f.health(t).Trial != trial {
		t.Fatal("pause/resume renewed original opaque allowance/expiry")
	}
	stale := mutationRequestForTest(t, time.UnixMilli(c.f.clock.Load()), 120005, CoreMutationSetRuntimeTargetTransferPaused, transferControlPayloadForTest(initial, c.f.query.Target.Identity, true))
	rejected := executeMutationForTest(t, c.f.svc, stale, time.UnixMilli(c.f.clock.Load()))
	if rejected.State != MutationStateRejectedTerminal || rejected.TargetTransferControl != nil {
		t.Fatal("stale control revision undid resume")
	}
	query, err := c.f.svc.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: firstCommand.LogicalID}, time.UnixMilli(c.f.clock.Load()))
	if err != nil || !reflect.DeepEqual(query.TargetTransferControl, paused.TargetTransferControl) {
		t.Fatal("query returned current preference instead of immutable receipt", err)
	}
	frozen.TransferControl.Paused = false
	continuation := targetPageForTest(t, c.f.svc, RuntimeTargetPageRequest{PageToken: frozen.NextPageToken}, c.f.clock.Load())
	if !continuation.TransferControl.Paused || continuation.TransferControl.Revision != 1 || len(continuation.Items) != 1 || !continuation.Items[0].TransferPaused {
		t.Fatal("caller/current mutation changed frozen positive control rows/header")
	}
	_, finalPause := c.mutate(t, 120006, true)
	current := c.page(t)
	legacyClear := mutationRequestForTest(t, time.UnixMilli(c.f.clock.Load()), 120007, CoreMutationClearRuntimeTargetEvidence, targetClearPayloadForTest(current, current.Items[0]))
	if executeMutationForTest(t, c.f.svc, legacyClear, time.UnixMilli(c.f.clock.Load())).TargetClear == nil {
		t.Fatal("historical diagnostic clear failed")
	}
	cache, err := c.f.svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: c.req.ProfileID, Target: &c.f.query.Target.Identity, NowUnixMS: c.f.clock.Load()})
	if err != nil || len(cache.Entries) != 1 {
		t.Fatal("current scoped positive cache missing before real clear", err)
	}
	targetIdentity := c.f.query.Target.Identity
	clear := mutationRequestForTest(t, time.UnixMilli(c.f.clock.Load()), 120008, CoreMutationClearEnhancementTargetCache, map[string]any{
		"profile_id": c.req.ProfileID, "expected_cache_revision": cache.CacheRevision,
		"target": map[string]any{"family": targetIdentity.Family, "kind": targetIdentity.Kind, "port": targetIdentity.Port, "protocol": targetIdentity.Protocol, "value": targetIdentity.Value},
	})
	cleared := executeMutationForTest(t, c.f.svc, clear, time.UnixMilli(c.f.clock.Load()))
	receipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(cleared.Result)
	if err != nil || cleared.State != MutationStateCommitted || receipt.AffectedTargets != 1 || trial.Current() {
		t.Fatal("current scoped clear failed or left old opaque authority", err, cleared)
	}
	if !c.page(t).TransferControl.Paused {
		t.Fatal("learning clear silently resumed user optimization")
	}
	if err := c.f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	resumed := newServiceWithStore(reopened)
	defer resumed.Close()
	target := c.f.query.Target.Identity
	page := targetPageForTest(t, resumed, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: c.req.ProfileID, Target: &target, PageSize: 1}}, c.f.clock.Load())
	if !page.TransferControl.Paused || page.TransferControl.Revision != finalPause.TargetTransferControl.ControlRevision {
		t.Fatal("SQLite restart lost original user choice/revision")
	}
	query, err = resumed.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: firstCommand.LogicalID}, time.UnixMilli(c.f.clock.Load()))
	if err != nil || !reflect.DeepEqual(query.TargetTransferControl, paused.TargetTransferControl) {
		t.Fatal("restart changed immutable original receipt", err)
	}
	if len(reopened.enhancementGrantCommitted) != 0 || trial.Current() || c.f.lease.Current() {
		t.Fatal("restart reconstructed private execution from stored preference/grant metadata")
	}
}
