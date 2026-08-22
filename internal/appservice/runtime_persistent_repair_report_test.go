package appservice

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

func currentPersistentUse(t *testing.T, store *stateStore) (*currentPersistentFixture, *RuntimePersistentRepairScopedExecutionCollection, *persistentScopedTestUse) {
	t.Helper()
	f := currentPersistent(t, store)
	f.apply(t, 21700)
	c := f.execution(t)
	return f, c, f.use(c, "persistent-use:1")
}
func reportCurrentPersistentUse(t *testing.T, f *currentPersistentFixture, u *persistentScopedTestUse) RuntimePersistentRepairScopedUseReportResult {
	t.Helper()
	r, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, []RuntimePersistentRepairScopedUseWitness{u})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestPersistentUsesRetainExactDialFactWithoutLearningOrDirectiveChange(t *testing.T) {
	f, c, u := currentPersistentUse(t, nil)
	store := f.svc.stateStore()
	before := cloneStateFile(store.state)
	r := reportCurrentPersistentUse(t, f, u)
	if r.AcceptedCount != 1 || r.DuplicateCount != 0 || !reflect.DeepEqual(r.AcceptedAttemptReferences, []string{u.facts.AttemptReference}) {
		t.Fatal("exact independent transport receipt lost", r)
	}
	after := cloneStateFile(store.state)
	uses := after.RuntimePersistentRepairs.Records[0].ScopedRecentUses
	if len(uses) != 1 || !reflect.DeepEqual(uses[0], u.facts) {
		t.Fatal("owned exact facts not retained")
	}
	after.RuntimePersistentRepairs.Records[0].ScopedRecentUses = nil
	after.RuntimePersistentRepairs.ClockUnixMS = before.RuntimePersistentRepairs.ClockUnixMS
	if !reflect.DeepEqual(before, after) || !c.Current() {
		t.Fatal("use changed directive, automatic cache or permission")
	}
	if err := validateRuntimePersistentRepairs(&store.state); err != nil {
		t.Fatal(err)
	}
	if r := reportCurrentPersistentUse(t, f, u); r.DuplicateCount != 1 || r.AcceptedCount != 0 {
		t.Fatal("duplicate reapplied", r)
	}
	u.facts.UploadBytes++
	prior := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	if _, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, []RuntimePersistentRepairScopedUseWitness{u}); err == nil || !reflect.DeepEqual(prior, store.state.RuntimePersistentRepairs) {
		t.Fatal("conflicting duplicate accepted")
	}
	// A real allocated body's terminal joins its retained original opaque
	// cohort after metadata expiry, book eviction, and durable revocation.
	u = f.use(c, "late-actual-allocated-use")
	u.lease.private.clock = func() time.Time { return time.UnixMilli(u.lease.ValidUntilUnixMS()) }
	if u.lease.Current() {
		t.Fatal("expired allocation renewed")
	}
	if _, o := f.change(t, 21701, nil); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
	store.runtimePersistentRepairIssued = nil
	if r := reportCurrentPersistentUse(t, f, u); r.AcceptedCount != 1 {
		t.Fatal("retained original late terminal lost", r)
	}
	if len(f.read(t).Records[0].ScopedRecentUses) != 2 || f.read(t).Records[0].State != RuntimePersistentRepairRevoked {
		t.Fatal("late use reactivated rule or lost original receipt")
	}
}
func TestPersistentUseSQLiteWriteFailureRetryAndRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, _, u := currentPersistentUse(t, store)
	before, version := cloneStateFile(store.state), store.version
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_persistent_use BEFORE UPDATE ON core_business_state WHEN instr(NEW.payload, 'persistent-use:1') > 0 BEGIN SELECT RAISE(ABORT, 'controlled persistent-use write failure'); END"); err != nil {
		t.Fatal(err)
	}
	r, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, []RuntimePersistentRepairScopedUseWitness{u})
	if err == nil || r.AcceptedCount != 0 || version != store.version || !reflect.DeepEqual(before, store.state) {
		t.Fatal("failed history write acknowledged/changed state", r, err)
	}
	var raw []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("persistent-use:1")) {
		t.Fatal("failed receipt leaked into SQLite")
	}
	if _, err := db.Exec("DROP TRIGGER fail_persistent_use"); err != nil {
		t.Fatal(err)
	}
	if r := reportCurrentPersistentUse(t, f, u); r.AcceptedCount != 1 {
		t.Fatal(r)
	}
	want := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(reopened)
	defer svc.Close()
	if !reflect.DeepEqual(want, reopened.state.RuntimePersistentRepairs) || len(reopened.runtimePersistentRepairIssued) != 0 {
		t.Fatal("restart lost exact receipt or revived ephemeral actor")
	}
	if _, err := svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, []RuntimePersistentRepairScopedUseWitness{u}); err == nil {
		t.Fatal("prior store pointer authenticated restart actor")
	}
}
func TestPersistentUseRejectsForeignScopeExpiredAndMixedAuthority(t *testing.T) {
	for _, name := range []string{"other domain", "other address", "local", "other port", "UDP", "other original rule", "wrong plan", "wrong collection", "old record", "wrong activation", "unbound owner", "mixed temporary", "learning epoch", "missing kind", "expired report", "fake IP", "literal actor", "foreign actor", "missing cohort", "revoked Native use"} {
		t.Run(name, func(t *testing.T) {
			f, _, u := currentPersistentUse(t, nil)
			before := cloneRuntimePersistentRepairs(f.svc.stateStore().state.RuntimePersistentRepairs)
			switch name {
			case "other domain":
				u.facts.Target.Value = "other.example"
			case "other address":
				u.facts.DestinationIP = "8.8.8.8"
			case "local":
				u.facts.DestinationIP = "192.168.1.2"
			case "other port":
				u.facts.Target.Port++
			case "UDP":
				u.facts.Target.Protocol = routing.TargetUDP
			case "other original rule":
				u.facts.Rule.RuleIndex++
			case "wrong plan":
				u.facts.Publication.NativeEpoch++
			case "wrong collection":
				u.facts.CollectionEpoch++
			case "old record":
				u.facts.RecordRevision++
			case "wrong activation":
				u.facts.ActivationRevision++
			case "unbound owner":
				u.facts.Publication.OwnerEpoch = "other"
			case "mixed temporary":
				u.facts.RecordID = "ttr1:11111111111111111111111111111111"
			case "learning epoch":
				u.facts.CollectionEpoch = 0
			case "missing kind":
				u.facts.Outcome = ""
			case "expired report":
				u.facts.StartedAtUnixMS -= runtimePersistentRepairReportWindowMS + 1
				u.facts.EndedAtUnixMS -= runtimePersistentRepairReportWindowMS + 1
			case "fake IP":
				u.facts.DestinationIsFakeIP = true
			case "literal actor":
				u.lease = &RuntimePersistentRepairScopedExecutionLease{}
			case "foreign actor":
				other, foreign, _ := currentPersistentUse(t, nil)
				_ = other
				u.lease = foreign.Leases()[0]
			case "missing cohort":
				u.collection = nil
				f.svc.stateStore().runtimePersistentRepairIssued = nil
			case "revoked Native use":
				u.current = false
			}
			r, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, []RuntimePersistentRepairScopedUseWitness{u})
			if err == nil || r.AcceptedCount != 0 || !reflect.DeepEqual(before, f.svc.stateStore().state.RuntimePersistentRepairs) {
				t.Fatal("foreign source/scope became saved use", name, r, err)
			}
		})
	}
}
func TestPersistentUseHistoryBoundAndLearningClear(t *testing.T) {
	f, _, u := currentPersistentUse(t, nil)
	original := f.read(t).Records[0].Scoped
	f.clear(t)
	for i := 0; i < 12; i++ {
		u.facts.AttemptReference = fmt.Sprintf("persistent-use:%02d", i)
		if r := reportCurrentPersistentUse(t, f, u); r.AcceptedCount != 1 {
			t.Fatal(r)
		}
	}
	uses := f.read(t).Records[0].ScopedRecentUses
	if len(uses) != 8 || uses[0].AttemptReference != "persistent-use:11" || uses[7].AttemptReference != "persistent-use:04" || !reflect.DeepEqual(original, f.read(t).Records[0].Scoped) {
		t.Fatal("unbounded/wrong history or learning clear rewrote saved rule")
	}
	u.facts.AttemptReference = "persistent-use:00"
	r := reportCurrentPersistentUse(t, f, u)
	if r.AcceptedCount != 0 || len(r.AcceptedAttemptReferences) != 0 {
		t.Fatal("evicted replay claimed durable retention", r)
	}
}

func TestPersistentUseRejectsDifferentActivationInSameActualCohort(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 21750)
	p := f.preview(t)
	if o := f.execute(t, f.command(t, p, 21751, false, true)); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
	c := f.execution(t)
	if len(c.Leases()) != 2 {
		t.Fatal("two independently confirmed current records missing")
	}
	u := f.use(c, "wrong-activation-same-issued-cohort")
	u.lease = c.Leases()[1]
	r := u.lease.Record()
	u.facts.RecordID, u.facts.RecordSHA256, u.facts.RecordRevision = r.ID, r.IdentitySHA256, r.Revision
	u.facts.ActivationRevision = u.lease.ActivationRevision() + 1
	if u.facts.ActivationRevision > c.Binding().Epoch {
		t.Fatal("fixture did not isolate exact activation join")
	}
	before := cloneRuntimePersistentRepairs(f.svc.stateStore().state.RuntimePersistentRepairs)
	good := f.use(c, "valid-first-atomic-activation-batch")
	got, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, []RuntimePersistentRepairScopedUseWitness{good, u})
	if err == nil || got.AcceptedCount != 0 || !reflect.DeepEqual(before, f.svc.stateStore().state.RuntimePersistentRepairs) {
		t.Fatal("another record activation borrowed the actual older lease", got, err)
	}
	// The exact activation of that same older, genuinely issued member is
	// still valid: rejecting the forgery must not reject the real allocation.
	u.facts.ActivationRevision = u.lease.ActivationRevision()
	if got := reportCurrentPersistentUse(t, f, u); got.AcceptedCount != 1 {
		t.Fatal("exact original activation refused", got)
	}
	if got := reportCurrentPersistentUse(t, f, good); got.AcceptedCount != 1 {
		t.Fatal("rejected atomic batch falsely consumed its valid row", got)
	}
}

func TestPersistentUseBatchReceiptsConfirmOnlyRetainedExactRows(t *testing.T) {
	f, c, _ := currentPersistentUse(t, nil)
	rows := []RuntimePersistentRepairScopedUseWitness{}
	for i := 0; i < 10; i++ {
		rows = append(rows, f.use(c, fmt.Sprintf("batch-retained:%02d", i)))
	}
	got, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, rows)
	if err != nil || got.AcceptedCount != 8 || got.DuplicateCount != 0 || len(got.AcceptedAttemptReferences) != 8 {
		t.Fatal("batch claimed facts removed by bounded history", got, err)
	}
	for _, ref := range got.AcceptedAttemptReferences {
		if ref == "batch-retained:00" || ref == "batch-retained:01" {
			t.Fatal("pruned row acknowledged", ref)
		}
	}
	if len(f.read(t).Records[0].ScopedRecentUses) != 8 {
		t.Fatal("batch exceeded per-record history bound")
	}
	retained := rows[9]
	got, err = f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, []RuntimePersistentRepairScopedUseWitness{retained, retained})
	if err != nil || got.AcceptedCount != 0 || got.DuplicateCount != 2 || !reflect.DeepEqual(got.AcceptedAttemptReferences, []string{"batch-retained:09", "batch-retained:09"}) {
		t.Fatal("exact duplicate receipt semantics lost", got, err)
	}
	bounded := make([]RuntimePersistentRepairScopedUseWitness, 128)
	for i := range bounded {
		bounded[i] = retained
	}
	if got, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, bounded); err != nil || got.DuplicateCount != 128 {
		t.Fatal("bounded exact duplicate batch refused", got, err)
	}
	before := cloneRuntimePersistentRepairs(f.svc.stateStore().state.RuntimePersistentRepairs)
	if _, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, append(bounded, retained)); err == nil || !reflect.DeepEqual(before, f.svc.stateStore().state.RuntimePersistentRepairs) {
		t.Fatal("oversized report batch admitted")
	}
}
func TestPersistentUseChecksActualProviderConjunction(t *testing.T) {
	f := currentPersistent(t, nil)
	f.req.Scope = &rulerepair.PersistentRepairScope{Domains: []string{"a.example"}, AddressProviders: []string{"actual-address-set"}}
	p := f.preview(t)
	if !p.Scoped.ScopeExpanded {
		t.Fatal("provider scope expansion omitted")
	}
	if o := f.execute(t, f.command(t, p, 21800, true, false)); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
	c := f.execution(t)
	for i, tc := range []struct {
		host, ip string
		accepted bool
	}{{"a.example", "93.184.216.18", true}, {"a.example", "93.184.217.18", false}, {"other.example", "93.184.216.18", false}} {
		u := f.use(c, fmt.Sprintf("provider-use:%d", i))
		u.facts.Target.Value, u.facts.DestinationIP = tc.host, tc.ip
		r, err := f.svc.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.req.Context.ProfileID, []RuntimePersistentRepairScopedUseWitness{u})
		if (err == nil && r.AcceptedCount == 1) != tc.accepted {
			t.Fatal("provider/domain conjunction", tc, r, err)
		}
	}
	if len(f.read(t).Records[0].ScopedRecentUses) != 1 {
		t.Fatal("foreign provider conjunction admitted")
	}
	original := f.read(t).Records[0].Scoped
	f.port.source.facts.ScopeSnapshot.Providers[0].ContentRevision = "sha256:" + strings.Repeat("9", 64)
	f.sourceChanged()
	if err := f.rebind(t); err != nil {
		t.Fatal(err)
	}
	if f.read(t).Records[0].State != RuntimePersistentRepairNeedsReview || !reflect.DeepEqual(original, f.read(t).Records[0].Scoped) || c.Current() {
		t.Fatal("actual provider replacement reused consent")
	}
}
func TestPersistentTemporaryAndAutomaticFactsKeepIndependentReceipts(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 21810)
	c := f.execution(t)
	persistentRecord := f.read(t).Records[0].Scoped
	f.req.Context.Scoped.ExpectedStateVersion = f.svc.stateStore().versionLocked()
	read, err := f.svc.ReadRuntimeTemporaryTargetRoute(t.Context(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.req.Context.ProfileID, Target: &f.req.Context.Scoped.Target})
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), RuntimeTemporaryTargetRoutePreviewRequest{Context: f.req.Context, ExpectedSlotRevision: read.SlotRevision, SelectedCandidateReference: f.req.SelectedCandidateReference, ComparisonReference: f.req.ComparisonReference, DurationSeconds: 900}, f.port)
	if err != nil {
		t.Fatal(err)
	}
	_, applied := temporaryScopedApply(t, f.svc, p, 21811)
	if applied.State != MutationStateCommitted {
		t.Fatal(applied)
	}
	execution, err := f.svc.PrepareRuntimeScopedTemporaryTargetExecution(t.Context(), temporaryScopedExecutionRequest(f.svc, f.req.Context, applied), f.port)
	if err != nil || !execution.Current() {
		t.Fatal(err)
	}
	before := cloneStateFile(f.svc.stateStore().state)
	persistent := reportCurrentPersistentUse(t, f, f.use(c, "mixed-current-persistent"))
	if persistent.AcceptedCount != 1 {
		t.Fatal(persistent)
	}
	if !reflect.DeepEqual(before.RuntimeScopedTargetCache, f.svc.stateStore().state.RuntimeScopedTargetCache) || !reflect.DeepEqual(before.RuntimeTemporaryTargetRoutes, f.svc.stateStore().state.RuntimeTemporaryTargetRoutes) {
		t.Fatal("persistent use wrote automatic/temp state")
	}
	now := time.Now().UnixMilli()
	r := execution.Record()
	u := &temporaryScopedUseTestWitness{current: true, execution: execution, facts: RuntimeTemporaryTargetScopedUseFacts{SchemaVersion: 1, AttemptReference: "mixed-current-temporary", RecordID: r.RecordID, RecordRevision: r.Revision, RecordSHA256: r.IdentitySHA256, StartedAtUnixMS: now, SettledAtUnixMS: now, DialOutcome: "returned_connection", CandidateReference: r.Source.SelectedCandidate.CandidateReference, AdapterChain: append([]string(nil), r.Source.SelectedCandidate.NativeChain.AdapterChain...), OriginalDestinationIP: "93.184.216.34", DestinationIP: "93.184.216.34"}}
	temp, err := f.svc.ReportRuntimeScopedTemporaryTargetUses(t.Context(), f.req.Context.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{u})
	if err != nil || temp.AcceptedCount != 1 || len(temp.Receipts) != 1 || temp.Receipts[0].AttemptReference != u.facts.AttemptReference {
		t.Fatal("separate current temporary receipt lost", temp, err)
	}
	collection := enhancementCollectionPrepare(t, f.svc, f.req.Context.ProfileID, time.Now)
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal(err)
	}
	lease := collection.Leases()[0]
	native := f.svc.stateStore().runtimeCatalogAccepted.Reader.(*enhancementExecutionTestReader)
	row := native.capture.Rules[2]
	target := f.req.Context.Scoped.Target
	target.Value = "c.example"
	query := RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: target, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved}, DNSContextID: f.port.facts.DNSContextID, RuleSpace: row.RuleSpace, RuleFingerprint: row.RuleFingerprint, OriginalAdapter: "AUTO", BindingOrdinal: row.BindingOrdinal, OriginalCandidateIdentity: "current-native-direct", Candidates: []routing.ScopedNativeRankCandidate{{Identity: "current-native-direct", Direction: "direct"}}}
	now = time.Now().UnixMilli()
	automatic := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity, AttemptID: "mixed-current-automatic", Kind: "transport_closed", StartedAtUnixMS: now, ObservedAtUnixMS: now, UploadBytes: 7, DownloadBytes: 11}}
	learned, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{automatic})
	if err != nil || learned.Accepted != 1 || learned.Ignored != 0 {
		t.Fatal("independent current automatic native receipt lost", learned, err)
	}
	if _, ok := learner.Read(lease, query, time.Now().UnixMilli()); !ok || len(f.svc.stateStore().state.RuntimeScopedTargetCache.Entries) != 1 || len(f.read(t).Records[0].ScopedRecentUses) != 1 || len(f.svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records[0].ScopedRecentUses) != 1 || !reflect.DeepEqual(persistentRecord, f.read(t).Records[0].Scoped) || !reflect.DeepEqual(before.Profiles, f.svc.stateStore().state.Profiles) || !reflect.DeepEqual(before.RuntimeTemporaryTargetRoutes.Records[0].Scoped, f.svc.stateStore().state.RuntimeTemporaryTargetRoutes.Records[0].Scoped) {
		t.Fatal("three current APIs conflated receipts, ranking or user config")
	}
}
