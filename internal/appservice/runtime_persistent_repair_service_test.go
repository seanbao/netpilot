package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Core transaction tests exercise the production owner with an explicit trusted
// native-port fixture. Actual socket/TLS/HTTP source transport is tested in
// mobile/mihomo; these tests do not claim physical-device or public-origin proof.
type persistentRepairTestReader struct {
	*temporaryComparisonTestReader
	source      rulerepair.PersistentRepairSource
	sourceErr   error
	sourceReads int
}

func (r *persistentRepairTestReader) ReadRuntimePersistentRepairSource(_ context.Context, native RuntimeTemporaryTargetRouteNativeAuthority, identity string) (rulerepair.PersistentRepairSource, error) {
	r.sourceReads++
	if r.sourceErr != nil {
		return rulerepair.PersistentRepairSource{}, r.sourceErr
	}
	if native != r.native || identity != r.source.ComparisonIdentitySHA256 {
		return rulerepair.PersistentRepairSource{}, rulerepair.ErrFence
	}
	return r.source, nil
}

func persistentRepairFixture(t *testing.T, store *stateStore) (temporaryTargetAuthorityFixture, *persistentRepairTestReader, RuntimePersistentRepairPreviewRequest) {
	t.Helper()
	f, comparison, temporary := temporaryComparisonFixtureWithStore(t, "failed", store)
	proof := comparison.proof
	snapshot, err := rulerepair.FreezeSnapshot(rulerepair.SnapshotInput{ProfileID: proof.Source.Profile.ID,
		ConfigurationRevision: proof.Source.ConfigurationRevision, ArtifactSHA256: proof.Source.ArtifactSHA256, CapturedRulesRevision: proof.Source.RuleRevision,
		Rules: []rulerepair.Rule{{Fingerprint: proof.Rule.RuleFingerprint, Source: "trusted-native-fixture", Path: proof.Original.Path, Disposition: "route",
			Predicate: rulerepair.Predicate{Kind: "domain", Value: proof.Target.Value}}}})
	if err != nil {
		t.Fatal(err)
	}
	source := rulerepair.PersistentRepairSource{ComparisonIdentitySHA256: proof.IdentitySHA256, SnapshotIdentitySHA256: snapshot.Identity(), ValidUntilUnixMS: proof.ValidUntilUnixMS, Snapshot: snapshot.Input()}
	reader := &persistentRepairTestReader{temporaryComparisonTestReader: comparison, source: source}
	read := f.readPersistent(t)
	request := RuntimePersistentRepairPreviewRequest{Context: f.request, ExpectedCollectionRevision: read.CollectionRevision,
		ComparisonIdentitySHA256: proof.IdentitySHA256, SelectedPath: *temporary.SelectedPath}
	return f, reader, request
}

func (f temporaryTargetAuthorityFixture) readPersistent(t *testing.T) RuntimePersistentRepairReadResult {
	t.Helper()
	r, err := f.svc.readRuntimePersistentRepairs(context.Background(), f.request.ProfileID, func() time.Time { return time.UnixMilli(f.now) })
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func persistentPreview(t *testing.T, f temporaryTargetAuthorityFixture, r *persistentRepairTestReader, req RuntimePersistentRepairPreviewRequest) RuntimePersistentRepairPreview {
	t.Helper()
	p, err := f.svc.previewRuntimePersistentRepair(context.Background(), req, r, func() time.Time { return time.UnixMilli(f.now) })
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func persistentApplyCommand(t *testing.T, f temporaryTargetAuthorityFixture, preview RuntimePersistentRepairPreview, nonce int, expanded, priority bool) CoreMutationExecuteRequest {
	t.Helper()
	return mutationRequestForTest(t, time.UnixMilli(f.now), nonce, CoreMutationApplyRuntimePersistentRepair,
		applyRuntimePersistentRepairPayload{AcknowledgeExpandedScope: expanded, AcknowledgePriority: priority, ExpectedCollectionRevision: preview.CollectionRevision,
			PreviewID: preview.PreviewID, PreviewSHA256: preview.PreviewSHA256, ProfileID: preview.ProfileID})
}

func TestPersistentRepairPreviewApplyReplayAndStoppedRevoke(t *testing.T) {
	f := currentPersistent(t, nil)
	before := cloneStateFile(f.svc.stateStore().state)
	p := f.preview(t)
	if p.Scoped.Evidence.ComparisonReference != f.req.ComparisonReference || p.Scoped.ScopeExpanded || p.Scoped.BusinessCompletion != "unconfirmed" || p.Scoped.Scope.Domains[0] != "a.example" || p.Scoped.Scope.AddressPrefixes[0] != "93.184.216.34/32" || !reflect.DeepEqual(before, f.svc.stateStore().state) {
		t.Fatal("lost genuine fixed-address review or preview wrote data")
	}
	q := f.command(t, p, 20100, false, false)
	p.Scoped.Scope.Domains[0] = "caller-edited.example"
	out := f.execute(t, q)
	if out.State != MutationStateCommitted || out.PersistentRepair == nil || f.port.reads != 1 {
		t.Fatal("independent persistent confirmation", out)
	}
	read := f.read(t)
	item := read.Records[0]
	if item.Scoped.Reviewed.Scope.Domains[0] != "a.example" || read.CollectionRevision != out.PersistentRepair.CollectionRevision {
		t.Fatal("caller changed retained exact review")
	}
	version := f.svc.stateStore().version
	replay := f.execute(t, q)
	if !replay.Replayed || !reflect.DeepEqual(out.PersistentRepair, replay.PersistentRepair) || version != f.svc.stateStore().version || f.port.reads != 1 {
		t.Fatal("replay re-applied or renewed diagnostic")
	}
	expired := mutationOutcome(q.LogicalID, f.svc.stateStore().state.MutationJournal[q.LogicalID], version, q.ExpiresUnixMS, true)
	if expired.State != MutationStateExpired || expired.PersistentRepair != nil || len(expired.Result) != 0 {
		t.Fatal("expired recovery reference claimed success")
	}
	if x := f.execute(t, f.command(t, p, 20101, false, false)); x.State != MutationStateRejectedTerminal {
		t.Fatal("consumed review reused", x)
	}
	f.port.source.current = false
	f.port.comparison.current = false
	if _, x := f.change(t, 20102, nil); x.State != MutationStateCommitted {
		t.Fatal("stopped Native blocked revoke", x)
	}
	after := f.read(t)
	state := f.svc.stateStore().state
	if after.Records[0].State != RuntimePersistentRepairRevoked || !reflect.DeepEqual(item.Scoped, after.Records[0].Scoped) || after.CollectionRevision == read.CollectionRevision || !reflect.DeepEqual(before.Profiles, state.Profiles) || !reflect.DeepEqual(before.RuleOverlays, state.RuleOverlays) || !reflect.DeepEqual(before.RuntimeTargetLearning, state.RuntimeTargetLearning) {
		t.Fatal("save/revoke rewrote immutable record/YAML/learning")
	}
}
func TestPersistentRepairCommitRejectsChangedEvidenceAndReview(t *testing.T) {
	for _, name := range []string{"lost_job", "lost_source", "provider_changed", "owner_changed", "preview_expired", "clock_reversed", "lost_lease", "changed_target", "changed_collection", "configuration_changed"} {
		t.Run(name, func(t *testing.T) {
			f := currentPersistent(t, nil)
			p := f.preview(t)
			q := f.command(t, p, 20200, false, false)
			now := time.Now()
			switch name {
			case "lost_job":
				f.port.comparison.current = false
			case "lost_source":
				f.port.source.current = false
			case "provider_changed":
				f.port.source.facts.ScopeSnapshot.Providers[0].ContentRevision = "sha256:" + strings.Repeat("e", 64)
				f.sourceChanged()
			case "owner_changed":
				f.readmit(t, func(p *RuntimeCatalogPublication) { p.NativeEpoch++ })
			case "preview_expired":
				now = time.UnixMilli(p.ValidUntilUnixMS)
			case "clock_reversed":
				now = time.UnixMilli(f.svc.stateStore().runtimePersistentRepairPreviews[p.PreviewID].CreatedAtUnixMS - 1)
			case "lost_lease":
				f.svc.stateStore().runtimePersistentRepairPreviews = nil
			case "changed_target":
				f.port.source.facts.AttemptReference = "different-actual-attempt"
			case "changed_collection":
				f.svc.stateStore().state.RuntimePersistentRepairs = &runtimePersistentRepairState{SchemaVersion: 1, Epoch: 2, ClockUnixMS: now.UnixMilli(), Records: []RuntimePersistentRepairStoredRecord{}}
			case "configuration_changed":
				f.overlay(t, model.RuleOverlay{Kind: "DOMAIN", Value: "changed.example", Enabled: true}, 20201)
			}
			o, err := f.svc.executeCoreMutationWithClock(t.Context(), q, func() time.Time { return now })
			if err != nil || o.State != MutationStateRejectedTerminal || o.PersistentRepair != nil {
				t.Fatal("stale original custody accepted", name, o, err)
			}
			if v := f.svc.stateStore().state.RuntimePersistentRepairs; v != nil && len(v.Records) != 0 {
				t.Fatal("rejection left durable rule")
			}
		})
	}
}
func TestPersistentRepairExpandedAndPriorityReviewsAreIndependent(t *testing.T) {
	f := currentPersistent(t, nil)
	original := f.apply(t, 20300).PersistentRepair
	exact := f.read(t).Records[0].Scoped.Reviewed.Scope
	exact.AddressPrefixes = []string{"93.184.216.0/24"}
	f.req.Scope = &exact
	for i, ack := range [][2]bool{{false, true}, {true, false}, {true, true}} {
		p := f.preview(t)
		if !p.Scoped.ScopeExpanded || len(p.PotentialPriorityChanges) != 1 || p.PotentialPriorityChanges[0].RecordID != original.RecordID {
			t.Fatal("independent expansion/priority review missing")
		}
		q := f.command(t, p, 20301+i, ack[0], ack[1])
		p.PotentialPriorityChanges[0].Scoped.Scope.AddressPrefixes[0] = "0.0.0.0/0"
		o := f.execute(t, q)
		if i < 2 && o.State != MutationStateRejectedTerminal || i == 2 && o.State != MutationStateCommitted {
			t.Fatal("independent acknowledgments lost", o)
		}
	}
	r := f.read(t)
	c := f.execution(t)
	if len(r.Records) != 2 || r.Records[0].Scoped.Reviewed.Scope.AddressPrefixes[0] != "93.184.216.0/24" || c.Leases()[0].Record().ID != r.Records[0].RecordID() {
		t.Fatal("scope/newest durable priority changed")
	}
	no := false
	if _, o := f.change(t, 20304, &no); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
	yes := true
	if _, o := f.change(t, 20305, &yes); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
	if c := f.execution(t); c.Leases()[0].Record().ID != r.Records[0].RecordID() {
		t.Fatal("toggle changed saved priority")
	}
}
func TestPersistentRepairSQLiteAtomicSaveRecoveryAndRestart(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(map[bool]string{false: "same_process_recovery", true: "restart_loses_review"}[restart], func(t *testing.T) {
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			f := currentPersistent(t, store)
			p := f.preview(t)
			q := f.command(t, p, 20400, false, false)
			db := store.coreState.history.db
			if _, err := db.Exec("CREATE TRIGGER fail_persistent_save BEFORE UPDATE ON core_business_state WHEN instr(NEW.payload, 'runtime_persistent_repairs') > 0 BEGIN SELECT RAISE(ABORT, 'controlled persistent write failure'); END"); err != nil {
				t.Fatal(err)
			}
			o, err := f.svc.ExecuteCoreMutation(t.Context(), q)
			if o != nil && (o.State == MutationStateCommitted || o.PersistentRepair != nil) || store.state.RuntimePersistentRepairs != nil {
				t.Fatal("failed save leaked rule", o, err)
			}
			var raw []byte
			if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&raw); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(raw, []byte("runtime_persistent_repairs")) {
				t.Fatal("failed save leaked into SQLite")
			}
			if _, err := db.Exec("DROP TRIGGER fail_persistent_save"); err != nil {
				t.Fatal(err)
			}
			if restart {
				if err := f.svc.Close(); err != nil {
					t.Fatal(err)
				}
				store, err = newFileStore(dir)
				if err != nil {
					t.Fatal(err)
				}
				f.svc = newServiceWithStore(store)
			}
			o = f.execute(t, q)
			if restart {
				if o.State != MutationStateRejectedTerminal || store.state.RuntimePersistentRepairs != nil {
					t.Fatal("restart invented private review", o)
				}
			} else if o.State != MutationStateCommitted || o.PersistentRepair == nil || len(store.state.RuntimePersistentRepairs.Records) != 1 {
				t.Fatal("same logical transaction recovery", o)
			}
			want, version := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs), store.version
			if err := f.svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			svc := newServiceWithStore(reopened)
			defer svc.Close()
			if !reflect.DeepEqual(want, reopened.state.RuntimePersistentRepairs) || version != reopened.version || len(reopened.runtimePersistentRepairPreviews) != 0 || len(reopened.runtimePersistentRepairIssued) != 0 {
				t.Fatal("restart lost durable data or revived actor")
			}
			replay, err := svc.ExecuteCoreMutation(t.Context(), q)
			if err != nil || !replay.Replayed || !reflect.DeepEqual(replay.PersistentRepair, o.PersistentRepair) || replay.State != o.State {
				t.Fatal("terminal journal outcome not durable", replay, err)
			}
		})
	}
}
func TestPersistentRepairFinalDeadlineAndReceiptBound(t *testing.T) {
	f := currentPersistent(t, nil)
	p := f.preview(t)
	q := f.command(t, p, 20500, false, false)
	calls := 0
	initial := time.Now()
	o, err := f.svc.executeCoreMutationWithClock(t.Context(), q, func() time.Time {
		calls++
		if calls >= 4 {
			return time.UnixMilli(p.ValidUntilUnixMS)
		}
		return initial
	})
	if err != nil || o.State != MutationStateRejectedTerminal || f.svc.stateStore().state.RuntimePersistentRepairs != nil {
		t.Fatal("final deadline ignored", o, err, calls)
	}
	receipt := runtimePersistentRepairMutationReceipt{RecordID: "prr1:" + strings.Repeat("a", 32), Revision: math.MaxUint64, Epoch: math.MaxUint64, RecordSHA256: "sha256:" + strings.Repeat("a", 64), CollectionRevision: "sha256:" + strings.Repeat("b", 64), State: RuntimePersistentRepairRevoked}
	b, err := json.Marshal(receipt)
	if err != nil || len(b) > maxMutationResultBytes {
		t.Fatal(len(b), err)
	}
	if _, err := decodeRuntimePersistentRepairMutationReceipt(b); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeRuntimePersistentRepairMutationReceipt(append(b, ' ')); err == nil {
		t.Fatal("noncanonical receipt accepted")
	}
}
func TestPersistentRepairConcurrentSaveHasOneDurableWinner(t *testing.T) {
	f := currentPersistent(t, nil)
	p := f.preview(t)
	commands := []CoreMutationExecuteRequest{f.command(t, p, 20600, false, false), f.command(t, p, 20601, false, false)}
	outcomes := make([]*CoreMutationOutcome, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range commands {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			outcomes[i], errs[i] = f.svc.ExecuteCoreMutation(t.Context(), commands[i])
		}(i)
	}
	wg.Wait()
	committed, rejected := 0, 0
	for i, o := range outcomes {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		switch o.State {
		case MutationStateCommitted:
			committed++
		case MutationStateRejectedTerminal:
			rejected++
		default:
			t.Fatal("unsettled command", o)
		}
	}
	if committed != 1 || rejected != 1 || len(f.read(t).Records) != 1 {
		t.Fatal("concurrent submits created duplicate durable instructions")
	}
	if !f.execution(t).Current() {
		t.Fatal("winning public consent cannot execute")
	}
}
func TestPersistentRepairReviewCannotSurviveNewLockOrClearedEvidence(t *testing.T) {
	for _, operation := range []string{"fixed_overlay", "clear_learning", "disable_undo"} {
		t.Run(operation, func(t *testing.T) {
			f := currentPersistent(t, nil)
			p := f.preview(t)
			q := f.command(t, p, 20700, false, false)
			switch operation {
			case "fixed_overlay":
				f.overlay(t, model.RuleOverlay{Kind: "DOMAIN", Value: "a.example", Enabled: true, FixedPath: &model.PathRef{Type: "proxy_group", Name: "AUTO"}}, 20701)
			case "clear_learning":
				f.clear(t)
				// The independent actual completed diagnostic custody must also remain
				// available at commit; a cleared/evicted Native ledger cannot be recreated
				// from a surviving public content reference.
				f.port.comparison.current = false
			case "disable_undo":
				original := runtimeConfigForMutationTest(t, f.svc, f.req.Context.ProfileID).RuntimePolicy
				disabled := original
				disabled.Enabled = false
				f.policy(t, disabled, 20702)
				f.policy(t, original, 20703)
			}
			if o := f.execute(t, q); o.State != MutationStateRejectedTerminal || f.svc.stateStore().state.RuntimePersistentRepairs != nil {
				t.Fatal("retired review revived", o)
			}
		})
	}
}
