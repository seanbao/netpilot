package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

type persistentCatalogFixture struct {
	*runtimeCatalogTestReader
	binding         string
	snapshot        *rulerepair.Snapshot
	err             error
	reads           int
	inspectionReads int
}

func (r *persistentCatalogFixture) ReadRuntimePersistentRepairInspection(ctx context.Context, id string, pub RuntimeCatalogPublication, profileID, revision string) (*rulerepair.Snapshot, error) {
	r.inspectionReads++
	if err := r.ValidateRuntimeRouteCatalog(ctx, id, pub); err != nil {
		return nil, err
	}
	if r.err != nil {
		return nil, r.err
	}
	return r.snapshot, nil
}

func (r *persistentCatalogFixture) ReadRuntimePersistentRepairBinding(ctx context.Context, id string, pub RuntimeCatalogPublication, profileID, revision string) (string, error) {
	r.reads++
	if err := r.ValidateRuntimeRouteCatalog(ctx, id, pub); err != nil {
		return "", err
	}
	if r.err != nil {
		return "", r.err
	}
	return r.binding, nil
}

func persistentProjectionFixture(t *testing.T, stores ...*stateStore) (temporaryTargetAuthorityFixture, *persistentCatalogFixture, *RuntimePersistentRepairMutationResult) {
	t.Helper()
	var store *stateStore
	if len(stores) > 1 {
		t.Fatal("one explicit fixture store required")
	}
	if len(stores) == 1 {
		store = stores[0]
	}
	f, r, req := persistentRepairFixture(t, store)
	p := persistentPreview(t, f, r, req)
	snapshot, err := rulerepair.ValidatePersistentRepairSource(r.source, r.proof)
	if err != nil {
		t.Fatal(err)
	}
	// Seed an already-existing V1 record for storage/retirement tests. This
	// is not a current public Apply or proof of executable named authority.
	stateStore := f.svc.stateStore()
	lease := stateStore.runtimePersistentRepairPreviews[p.PreviewID]
	id, err := freshRuntimeTemporaryTargetID("prr1:")
	if err != nil {
		t.Fatal(err)
	}
	historicalAuthority := rulerepair.RepairAuthority{Context: rulerepair.Context{SnapshotIdentity: snapshot.Identity(),
		OwnerEpoch: lease.Authority.Source.OwnerEpoch, NetworkContextID: r.native.DNSCapture.NetworkContextID, DNSContextID: r.native.DNSCapture.DNSContextID},
		CanOverrideConcreteRule: true, AllowedPaths: []string{runtimeTargetPathName(r.proof.SelectedPath)}}
	record, err := lease.Proposal.Commit(snapshot, historicalAuthority, p.Reviewed.IdentitySHA256, id, 2, false, f.now)
	if err != nil {
		t.Fatal(err)
	}
	stateStore.mu.Lock()
	candidate := cloneStateFile(stateStore.state)
	err = appendRuntimePersistentRepair(&candidate, record, stateStore.version.Lineage, p.CollectionRevision,
		RuntimePersistentRepairNativeBinding{OwnerEpoch: lease.Authority.Source.OwnerEpoch, RuleRevision: lease.Authority.Source.RuleRevision})
	if err == nil {
		err = stateStore.mutateAndSaveLocked(func() { stateStore.state = candidate })
	}
	stateStore.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	saved := &RuntimePersistentRepairMutationResult{ProfileID: record.Reviewed.ProfileID, RecordID: record.ID, RecordRevision: record.Revision,
		RecordSHA256: record.IdentitySHA256, CollectionRevision: runtimePersistentRepairRevision(stateStore.state.RuntimePersistentRepairs, stateStore.version.Lineage),
		Epoch: stateStore.state.RuntimePersistentRepairs.Epoch, State: RuntimePersistentRepairEnabled}
	reader := &persistentCatalogFixture{runtimeCatalogTestReader: f.catalog, binding: rulerepair.PersistentRepairSourceBinding(snapshot), snapshot: snapshot}
	f.svc.stateStore().runtimeCatalogAccepted.Reader = reader
	return f, reader, saved
}

func TestPersistentProjectionRefreshesExpiredExecutionWithoutRewritingReview(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20800)
	first := f.execution(t)
	l := first.Leases()[0]
	before := cloneRuntimePersistentRepairs(f.svc.stateStore().state.RuntimePersistentRepairs)
	until := l.ValidUntilUnixMS()
	if until-l.private.issued.UnixMilli() > routing.MaxPersistentTargetExecutionMS {
		t.Fatal("allocation exceeds bounded lease")
	}
	// The production factory already created the opaque actor; control only its
	// read clock to exercise exact expiry without waiting thirty seconds.
	l.private.clock = func() time.Time { return time.UnixMilli(until) }
	if l.Current() {
		t.Fatal("old allocation stayed current at its deadline")
	}
	second := f.execution(t)
	next := second.Leases()[0]
	if next == l || !next.Current() || next.Record().ID != l.Record().ID || next.Record().Revision != l.Record().Revision || next.Record().SavedAtUnixMS != l.Record().SavedAtUnixMS || f.port.bindingReads != 2 || !reflect.DeepEqual(before, f.svc.stateStore().state.RuntimePersistentRepairs) {
		t.Fatal("fresh source allocation reused actor/rewrote review")
	}
}
func TestPersistentPreparedProjectionMatchesOnlyReviewedConjunction(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20801)
	c := f.execution(t)
	l := c.Leases()[0]
	r := l.Record()
	rule, target, ip := r.Reviewed.Rule, r.Reviewed.Evidence.Target.Identity, r.Reviewed.Evidence.Target.Address
	if !l.Current() || !l.MatchesScope(rule, target, ip, false) {
		t.Fatal("valid actual anchor+conjunction refused")
	}
	for _, name := range []string{"shared IP other domain", "other IP", "local", "other port", "UDP", "other row", "other fingerprint", "other subrule", "fake actual address"} {
		t.Run(name, func(t *testing.T) {
			row, q, address, fake := rule, target, ip, false
			switch name {
			case "shared IP other domain":
				q.Value = "other.example"
			case "other IP":
				address = "8.8.8.8"
			case "local":
				address = "10.0.0.1"
			case "other port":
				q.Port++
			case "UDP":
				q.Protocol = routing.TargetUDP
			case "other row":
				row.RuleIndex++
			case "other fingerprint":
				row.RuleFingerprint = "sha256:" + strings.Repeat("f", 64)
			case "other subrule":
				row.RuleSpace = "foreign"
			case "fake actual address":
				fake = true
			}
			if l.MatchesScope(row, q, address, fake) {
				t.Fatal("unreviewed original occurrence or target admitted")
			}
		})
	}
	view := l.Record()
	view.Reviewed.Scope.Domains[0] = "caller-edited.example"
	if !l.MatchesScope(rule, target, ip, false) {
		t.Fatal("caller changed privately prepared scope")
	}
	for _, name := range []string{"denied", "forbidden", "owner", "expired", "rollback"} {
		t.Run(name, func(t *testing.T) {
			g := currentPersistent(t, nil)
			g.apply(t, 20802)
			x := g.execution(t).Leases()[0]
			switch name {
			case "denied", "forbidden":
				g.port.binding.current = false
			case "owner":
				g.readmit(t, func(p *RuntimeCatalogPublication) {
					p.OwnerEpoch = "rm1:" + strings.Repeat("9", 32) + ":1"
					p.NativeEpoch++
				})
			case "expired":
				x.private.clock = func() time.Time { return time.UnixMilli(x.ValidUntilUnixMS()) }
			case "rollback":
				x.private.clock = func() time.Time { return x.private.issued.Add(-time.Millisecond) }
			}
			if x.Current() {
				t.Fatal("lost independent actual authority remained current")
			}
		})
	}
	f.port.source.facts.ScopeSnapshot.Rules[0].Predicate.Value = "other.example"
	f.sourceChanged()
	if err := f.rebind(t); err != nil || f.read(t).Records[0].State != RuntimePersistentRepairNeedsReview {
		t.Fatal("changed source borrowed old review", err)
	}
}
func TestPersistentProjectionIssuesCommittedRuleAndEmptyRevocation(t *testing.T) {
	f := currentPersistent(t, nil)
	saved := f.apply(t, 20803).PersistentRepair
	c := f.execution(t)
	l := c.Leases()[0]
	if len(c.Leases()) != 1 || l.Record().ID != saved.RecordID || l.Record().IdentitySHA256 != saved.RecordSHA256 || l.Record().Reviewed.Scope.AddressPrefixes[0] != "93.184.216.34/32" {
		t.Fatal("committed reviewed rule not in current opaque cohort")
	}
	before := cloneRuntimePersistentRepairs(f.svc.stateStore().state.RuntimePersistentRepairs)
	f.clear(t)
	if !c.Current() || !reflect.DeepEqual(before, f.svc.stateStore().state.RuntimePersistentRepairs) {
		t.Fatal("learning clear changed independent persistent rule")
	}
	if _, o := f.change(t, 20804, nil); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
	empty := f.execution(t)
	if len(empty.Leases()) != 0 || empty.Binding().Epoch <= c.Binding().Epoch || empty.Binding().CollectionRevision == c.Binding().CollectionRevision || c.Current() {
		t.Fatal("actual empty native membership fence missing")
	}
}
func TestPersistentProjectionSourceContentChangeRetiresBeforeCache(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20805)
	c := f.execution(t)
	original := persistentScopedClone(f.port.source.facts)
	f.port.source.facts.ScopeSnapshot.Rules[0].Predicate.Value = "changed.example"
	f.sourceChanged()
	if err := f.rebind(t); err != nil || c.Current() || f.read(t).Records[0].State != RuntimePersistentRepairNeedsReview {
		t.Fatal("changed definitions reused old allocation", err)
	}
	f.port.source.facts = original
	if err := f.rebind(t); err != nil {
		t.Fatal(err)
	}
	if len(f.execution(t).Leases()) != 0 {
		t.Fatal("equal content revived retired directive")
	}
}
func TestPersistentProjectionUnavailableSourceCannotPublishUnverifiedMembership(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20806)
	c := f.execution(t)
	before := cloneStateFile(f.svc.stateStore().state)
	f.port.binding.current = false
	if c.Current() {
		t.Fatal("source outage kept allocation live")
	}
	f.port.bindingErr = errors.New("current definitions unavailable")
	if err := f.rebind(t); err == nil {
		t.Fatal("source outage reused permission")
	}
	if !reflect.DeepEqual(before, f.svc.stateStore().state) {
		t.Fatal("unknown outage rewrote durable desired state")
	}
}
func TestPersistentProjectionSameOwnerABARetiresEvenEqualContent(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20807)
	c := f.execution(t)
	f.readmit(t, func(p *RuntimeCatalogPublication) {
		p.NativeEpoch += 2
		p.RuleRevision = "sha256:" + strings.Repeat("9", 64)
	})
	if err := f.rebind(t); err != nil || c.Current() || f.read(t).Records[0].State != RuntimePersistentRepairNeedsReview {
		t.Fatal("same owner structural ABA reused old persistent permission", err)
	}
}
func TestPersistentProjectionNewOwnerRevalidatesUnchangedDefinitions(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20808)
	c := f.execution(t)
	original := f.read(t).Records[0]
	f.readmit(t, func(p *RuntimeCatalogPublication) {
		p.OwnerEpoch = "rm1:" + strings.Repeat("9", 32) + ":1"
		p.NativeEpoch += 2
		p.RuleRevision = "sha256:" + strings.Repeat("8", 64)
	})
	if err := f.rebind(t); err != nil {
		t.Fatal(err)
	}
	next := f.execution(t)
	stored := f.read(t).Records[0]
	if c.Current() || !next.Current() || !reflect.DeepEqual(original.Scoped, stored.Scoped) || next.Binding().Epoch != c.Binding().Epoch || stored.State != RuntimePersistentRepairEnabled || stored.NativeBinding.OwnerEpoch != next.Binding().Publication.OwnerEpoch || stored.NativeBinding.RuleRevision != next.Binding().Publication.RuleRevision {
		t.Fatal("fresh real owner failed unchanged durable rebind")
	}
}
func TestPersistentIssuanceSharesSourceAndDoesNotDuplicateCachedPublication(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20809)
	first := f.execution(t)
	original := f.read(t).Records[0].Scoped
	for i := 0; i < runtimePersistentRepairIssuedLimit+2; i++ {
		next := f.execution(t)
		if next == first || next.Leases()[0] == first.Leases()[0] || !next.Current() {
			t.Fatal("explicit refresh borrowed cached actor")
		}
	}
	book := f.svc.stateStore().runtimePersistentRepairIssued
	if len(book) != runtimePersistentRepairIssuedLimit || f.port.bindingReads != runtimePersistentRepairIssuedLimit+3 || !reflect.DeepEqual(original, f.read(t).Records[0].Scoped) {
		t.Fatal("unbounded issuance or refreshed durable consent")
	}
	if !first.Current() {
		t.Fatal("bounded metadata book eviction revoked established original cohort")
	}
}
