package appservice

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

type speedTestChain struct {
	*scopedChainTestCustody
	stable bool
}

func (w *speedTestChain) StableSpeedPriorExit() bool { return w.stable }

func speedTestCollection(t *testing.T, f *selectionFixture, proof string) {
	t.Helper()
	req := enhancementCollectionRequest(t, f.svc, f.lease.Binding().ProfileID)
	req.NetworkContext.StableUnderlaySHA256 = proof
	collection, err := f.svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), req, func() time.Time { return time.UnixMilli(f.clock.Load()) })
	if err != nil {
		t.Fatal(err)
	}
	f.learner, err = f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal(err)
	}
	f.lease = collection.Leases()[0]
	f.admission = &selectionTestAdmission{lease: f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: f.query}}
	f.admission.current.Store(true)
	for _, c := range f.query.Candidates {
		f.admission.facts.CandidateChains = append(f.admission.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{c.Identity, &speedTestChain{scopedChainCustodyForTest(c.Identity, 1), true}})
	}
}

func openSpeedTestStream(t *testing.T, f *selectionFixture, i int, id string, trial *RuntimeEnhancementTransferTrial) *RuntimeEnhancementTargetFlow {
	t.Helper()
	chain := f.admission.facts.CandidateChains[i].NativeChain
	now := f.clock.Add(10)
	facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[i].Identity, AttemptID: id,
		Kind: "transport_opened", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, StartedUnixNS: now * 1000000, ObservedUnixNS: now * 1000000,
		AdapterChain: chain.Metadata().AdapterChain, RequestedAddress: f.query.SpeedDestination.OriginAddress, OriginAddress: f.query.SpeedDestination.OriginAddress, NativeChain: chain, Trial: trial}
	flow, err := f.learner.AdmitEstablishedFlow(&scopedTransferTestAdmission{lease: f.lease, live: true, facts: facts})
	if err != nil {
		t.Fatal(err)
	}
	return flow
}

func trainSpeedTestPair(t *testing.T, f *selectionFixture, baseRate, candidateRate int64) *RuntimeEnhancementTargetFlow {
	t.Helper()
	var trial *RuntimeEnhancementTransferTrial
	var last *RuntimeEnhancementTargetFlow
	for i := range f.query.Candidates {
		if i == 1 {
			h, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if !ok || h.Trial == nil {
				t.Fatal("missing authenticated baseline trial", h)
			}
			trial = h.Trial
		}
		for j := 0; j < 3; j++ {
			flow := openSpeedTestStream(t, f, i, fmt.Sprintf("speed-%d-%d", i, j), trial)
			last = flow
			rate := baseRate
			if i == 1 {
				rate = candidateRate
			}
			for seq := int64(1); seq <= 3; seq++ {
				scopedTransferWindow(t, f.learner, flow, f.clock, seq, time.Second, rate)
			}
			if i+j < 3 && len(f.learner.private.core.priors.view.Load().rows) != 0 {
				t.Fatal("unconfirmed samples published a prior")
			}
		}
	}
	return last
}

func newSpeedTestFixture(t *testing.T, dir string) selectionFixture {
	t.Helper()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := newSelectionFixtureWithStore(t, store)
	f.query.Target.Identity.Value = "download.customer.com"
	f.query.Target.Source = routing.TargetSourceDNS
	f.query.Target.Confidence = routing.TargetConfidenceCorroborated
	f.query.Target.DNSValidUntilUnixMS = f.clock.Load() + 7_200_000
	f.query.SpeedDestination = RuntimeSpeedPriorDestination{TerminalCNAME: "edge.delivery.net", OriginAddress: "8.8.8.12", Family: "ipv4"}
	for i := range f.query.Candidates {
		f.query.Candidates[i].SemanticSHA256 = speedPriorHash(i)
	}
	speedTestCollection(t, &f, speedPriorHash("same boot, network, and DNS"))
	return f
}

func TestSpeedPriorAuthenticatedComparisonHierarchyRestartAndClear(t *testing.T) {
	dir := t.TempDir()
	f := newSpeedTestFixture(t, dir)
	// Training with a freshly admitted source must work before wall time
	// catches up with an earlier speed-prior clock observation.
	f.svc.stateStore().coreState.speedPriorsAt(f.clock.Load() + 120_000)
	trainSpeedTestPair(t, &f, 64<<10, 512<<10)
	result, ticket := f.prepare(t)
	if result.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || !ticket.StrongL1() {
		t.Fatal("live exact comparison lost precedence", result)
	}
	core := f.svc.stateStore().coreState
	var count int
	if err := core.history.db.QueryRow("SELECT count(*) FROM core_speed_prior").Scan(&count); err != nil || count != 10 {
		t.Fatal("wanted both sides at all five tiers", count, err)
	}
	trained := f.query
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f.svc = newServiceWithStore(reopened)
	defer f.svc.Close()
	now := time.UnixMilli(f.clock.Add(100))
	f.reader = enhancementResumeAdmit(t, f.svc, f.lease.Binding().ProfileID, f.reader, now)
	f.query.Candidates = slices.Clone(f.query.Candidates)
	for i := range f.query.Candidates {
		f.query.Candidates[i].Identity = "recaptured/" + f.query.Candidates[i].Identity
	}
	f.query.OriginalCandidateIdentity = f.query.Candidates[0].Identity
	f.query.DNSContextID = "new-process verified DNS occurrence"
	proof := speedPriorHash("same boot, network, and DNS")
	speedTestCollection(t, &f, proof)
	reopened.coreState.speedPriorsAt(f.clock.Load() + 120_000)
	baseQuery := f.query
	for _, tc := range []struct {
		name, host, alias, ip string
		tier                  routing.SpeedPriorTier
	}{
		{"exact", trained.Target.Identity.Value, "edge.delivery.net", "8.8.8.12", routing.SpeedPriorTarget},
		{"cname", "new.other.org", "edge.delivery.net", "8.8.7.12", routing.SpeedPriorCNAME},
		{"registrable", "new.customer.com", "", "8.8.7.12", routing.SpeedPriorRegistrable},
		{"prefix", "elsewhere.org", "", "8.8.8.99", routing.SpeedPriorPrefix},
		{"exit", "elsewhere.org", "", "", routing.SpeedPriorExit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := baseQuery
			q.Target.Identity.Value = tc.host
			q.SpeedDestination.TerminalCNAME = tc.alias
			q.SpeedDestination.OriginAddress = tc.ip
			f.admission.facts.Query = q
			// Holding the sole SQLite connection makes an accidental dialing SQL query observable.
			conn, err := reopened.coreState.history.db.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			got, ticket, err := f.learner.PrepareSelection(ctx, f.admission)
			if err != nil || ticket == nil || len(ticket.private.speedKeys) != 2 || ticket.private.speedKeys[0].tier != tc.tier ||
				got.OrderedCandidateIdentities[0] != q.Candidates[1].Identity || ticket.StrongL1() != (tc.tier == routing.SpeedPriorTarget) {
				t.Fatal("revalidated tier selection", got, ticket, err)
			}
		})
	}
	for _, other := range []string{"", speedPriorHash("reboot")} {
		speedTestCollection(t, &f, other)
		r, ticket := f.prepare(t)
		if r.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred || ticket.StrongL1() {
			t.Fatal("unproven network reuse", other)
		}
	}
	speedTestCollection(t, &f, proof)
	for _, mismatch := range []string{"port", "protocol", "family", "unstable-branch"} {
		q := baseQuery
		switch mismatch {
		case "port":
			q.Target.Identity.Port++
		case "protocol":
			q.Target.Identity.Protocol = routing.TargetUDP
		case "family":
			q.SpeedDestination.Family = "ipv6"
		case "unstable-branch":
			q.Candidates = slices.Clone(q.Candidates)
			q.Candidates[1].SemanticSHA256 = speedPriorHash("replacement")
		}
		f.admission.facts.Query = q
		_, ticket, _ := f.learner.PrepareSelection(t.Context(), f.admission)
		if ticket != nil && (ticket.StrongL1() || len(ticket.private.speedKeys) != 0) {
			t.Fatal("mismatched target, network or branch inherited a prior", mismatch)
		}
	}
	f.admission.facts.Query = baseQuery
	f.admission.facts.Query.Target.Identity.Value = "sibling.customer.com"
	_, borrowed := f.prepare(t)
	if len(borrowed.private.speedKeys) == 0 {
		t.Fatal("missing sibling receipt")
	}
	f.clock.Add(2)
	target := trained.Target.Identity
	clear, err := f.svc.ClearRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.lease.Binding().ProfileID, Target: &target, NowUnixMS: f.clock.Load()})
	if err != nil || clear.SnapshotID == "" || borrowed.Current() {
		t.Fatal("source clear left borrowed ticket current", err, clear)
	}
	_, err = f.svc.RestoreRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.lease.Binding().ProfileID, SnapshotID: clear.SnapshotID, NowUnixMS: f.clock.Add(1)})
	if err != nil {
		t.Fatal(err)
	}
	r, ticket := f.prepare(t)
	if ticket.StrongL1() || len(ticket.private.speedKeys) != 0 || r.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred {
		t.Fatal("restore resurrected cleared priors", r)
	}
}

func TestSpeedPriorEarlierRankDoesNotDeleteLaterCompletedCohort(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	earlierRank := f.clock.Load()
	trainSpeedTestPair(t, &f, 64<<10, 512<<10)
	_, ticket := f.prepare(t)
	core := f.svc.stateStore().coreState
	published := core.priors.view.Load()
	if published == nil || len(published.rows) == 0 {
		t.Fatal("missing qualified speed samples")
	}
	// This request started ranking before another request completed the
	// comparison. It must not consume future evidence or erase it globally.
	match := f.learner.private.lookupSpeedPriors(f.lease, ticket.private.key, f.query, ticket.private.captures, earlierRank)
	if len(match.pairs) != 0 || core.priors.view.Load() != published || core.priors.pendingReset() != nil {
		t.Fatal("old rank timestamp used or retired a newer completed comparison")
	}
	if got := f.learner.private.lookupSpeedPriors(f.lease, ticket.private.key, f.query, ticket.private.captures, f.clock.Load()); len(got.pairs) == 0 {
		t.Fatal("later request lost the completed speed comparison")
	}
}

func TestSpeedPriorTicketRejectsClockRollback(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	trainSpeedTestPair(t, &f, 64<<10, 512<<10)
	f.admission.facts.Query.Target.Identity.Value = "sibling.customer.com"
	_, ticket := f.prepare(t)
	f.clock.Add(10)
	if len(ticket.private.speedKeys) == 0 || !ticket.Current() {
		t.Fatal("expected a current selection using the sibling's speed prior")
	}
	// Both times are inside the original ticket lifetime.
	f.clock.Add(-1)
	if ticket.Current() {
		t.Fatal("previously validated speed-prior ticket survived a clock rollback")
	}
	if _, next, err := f.learner.PrepareSelection(t.Context(), f.admission); next != nil || err == nil {
		t.Fatal("the pre-rollback grant issued a new speed-prior ticket", next, err)
	}
}

func TestSpeedPriorAdmissionUnknownAndDenied(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	trainSpeedTestPair(t, &f, 64<<10, 70<<10)
	core := f.svc.stateStore().coreState
	if v := core.priors.view.Load(); v != nil && len(v.rows) != 0 {
		t.Fatal("retained baseline persisted as a win")
	}
	q := f.query
	key, ok := f.learner.private.key(f.lease, q, f.clock.Load())
	if !ok {
		t.Fatal("fixture lease")
	}
	scope, _ := speedScope(key)
	keys := func(d RuntimeSpeedPriorDestination, until int64, stable bool) map[routing.SpeedPriorTier]speedPriorLookup {
		return speedLookupKeys(key, scope, d, until, f.clock.Load(), "branch", stable)
	}
	d := q.SpeedDestination
	for _, protocol := range []routing.TargetProtocol{routing.TargetTCP, routing.TargetUDP} {
		k := key
		k.Target.Protocol = protocol
		s, _ := speedScope(k)
		actual := speedLookupKeys(k, s, d, q.Target.DNSValidUntilUnixMS, f.clock.Load(), "branch", true)
		tier := routing.SpeedPriorTarget
		legacy := speedPriorHash([]string{string(tier), string(k.Target.Kind) + "/" + k.Target.Value, strconv.Itoa(int(k.Target.Port)), string(protocol), speedPriorFamily(k, d)})
		if len(actual) != 5 || actual[tier].hash == legacy {
			t.Fatal("unqualified speed history remained active", protocol)
		}
	}
	if _, ok := keys(d, f.clock.Load(), true)[routing.SpeedPriorCNAME]; ok {
		t.Fatal("expired CNAME used")
	}
	d.FakeIP = true
	k := keys(d, q.Target.DNSValidUntilUnixMS, true)
	if k[routing.SpeedPriorPrefix].hash != "" || k[routing.SpeedPriorCNAME].hash != "" {
		t.Fatal("FakeIP used")
	}
	d.FakeIP = false
	d.OriginAddress = ""
	k = keys(d, q.Target.DNSValidUntilUnixMS, false)
	if k[routing.SpeedPriorPrefix].hash != "" || k[routing.SpeedPriorExit].hash != "" {
		t.Fatal("unknown origin or rotating exit used")
	}
	for _, v := range []string{"localhost", "printer.local", "home.arpa", "co.uk", "github.io"} {
		if got := speedRegistrableDomain(v); got != "" {
			t.Fatal(v, got)
		}
	}
	if speedRegistrableDomain("x.tenant-a.github.io") == speedRegistrableDomain("y.tenant-b.github.io") {
		t.Fatal("private PSL tenant boundary lost")
	}
	d.TerminalCNAME = "a.tenant-a.github.io"
	if keys(d, q.Target.DNSValidUntilUnixMS, true)[routing.SpeedPriorRegistrable].hash != "" {
		t.Fatal("ambiguous tenant reused")
	}
	permissions := f.lease.Binding().Permissions
	no := false
	for _, directions := range [][2]string{{"direct", "proxy"}, {"proxy", "direct"}} {
		q.Candidates = slices.Clone(q.Candidates)
		q.Candidates[0].Direction, q.Candidates[1].Direction = directions[0], directions[1]
		permissions.DirectToProxy, permissions.ProxyToDirect = &no, &no
		if speedBranches(q, permissions) {
			t.Fatal("denied direction", directions)
		}
	}
	q = f.query
	q.Candidates = slices.Clone(q.Candidates)
	q.Candidates[1].SemanticSHA256 = q.Candidates[0].SemanticSHA256
	if speedBranches(q, permissions) {
		t.Fatal("ambiguous native remapping")
	}
	q.Candidates = q.Candidates[:1]
	if speedBranches(q, permissions) {
		t.Fatal("no second path")
	}
	if speedBranches(f.query, model.EnhancementGrantPermissions{}) {
		t.Fatal("within-group permission invented")
	}
	core.speedPriorsAt(f.clock.Load() + 1)
	if core.speedPriorsAt(f.clock.Load()) == nil {
		t.Fatal("unavailable after clock rollback")
	}
	ipv6 := key
	ipv6.Target.Family = routing.TargetFamilyIPv6
	ipv6.Scope.Network.IPv6Available = true
	scope6, _ := speedScope(ipv6)
	prefix := func(ip, branch string) string {
		destination := RuntimeSpeedPriorDestination{OriginAddress: ip, Family: "ipv6"}
		return speedLookupKeys(ipv6, scope6, destination, 0, f.clock.Load(), branch, true)[routing.SpeedPriorPrefix].hash
	}
	p6 := prefix("2606:4700:100::1", "branch")
	if p6 == "" || p6 != prefix("2606:4700:100:ffff::1", "branch") || p6 == prefix("2606:4700:101::1", "branch") ||
		p6 == prefix("2606:4700:100::1", "different") || prefix("fd00::1", "branch") != "" {
		t.Fatal("IPv6 /48 origin or branch binding")
	}
	for _, change := range []func(*runtimeEnhancementLearningKey){
		func(k *runtimeEnhancementLearningKey) { k.Scope.Network.Metered = !k.Scope.Network.Metered },
		func(k *runtimeEnhancementLearningKey) { k.Scope.Network.IPv6Available = !k.Scope.Network.IPv6Available },
		func(k *runtimeEnhancementLearningKey) {
			k.Scope.Network.StableUnderlaySHA256 = speedPriorHash("different DNS link proof")
		},
		func(k *runtimeEnhancementLearningKey) { k.Scope.ConfigurationRevision = speedPriorHash("new YAML") },
		func(k *runtimeEnhancementLearningKey) { k.Scope.Lineage = "s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" },
	} {
		changed := key
		change(&changed)
		if other, ok := speedScope(changed); ok && other == scope {
			t.Fatal("incompatible network/config shared a scope")
		}
	}
}

func TestSpeedPriorConsentConfigurationAndResetDeleteDurably(t *testing.T) {
	for _, action := range []string{"revoke", "replace", "delete", "reset", "clear-exact", "clear-all"} {
		t.Run(action, func(t *testing.T) {
			dir := t.TempDir()
			f := newSpeedTestFixture(t, dir)
			defer f.svc.Close()
			trainSpeedTestPair(t, &f, 512<<10, 64<<10)
			r, live := f.prepare(t)
			if !live.StrongL1() || r.Plan.Primary != live.private.health.TransferComparison.Baseline {
				t.Fatal("decisively faster original requires strong exact evidence", r)
			}
			b := f.lease.Binding()
			store := f.svc.stateStore()
			db := store.coreState.history.db
			opening := openingForTest(speedPriorHash(action), f.clock.Load()-200)
			opening.profile, opening.grant, opening.target = b.ProfileID, b.RecordSHA256, speedPriorTargetHash(f.query.Target.Identity)
			putOpeningForTest(t, store.coreState, opening)
			before := store.coreState.priors.view.Load()
			if len(before.rows) == 0 {
				t.Fatal("missing durable comparison")
			}
			now := time.UnixMilli(f.clock.Add(1))
			want := 0
			switch action {
			case "revoke":
				request := mutationRequestForTest(t, now, 945001, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{
					ProfileID: b.ProfileID, RecordID: b.RecordID, ExpectedRecordRevision: b.RecordRevision, ExpectedRecordSHA256: b.RecordSHA256,
					ExpectedCollectionRevision: b.CollectionRevision, ExpectedSlotRevision: b.SlotRevision})
				if out := executeMutationForTest(t, f.svc, request, now); out.State != MutationStateCommitted {
					t.Fatal(out)
				}
			case "replace":
				current := store.state.Profiles[b.ProfileID]
				_, err := f.svc.SaveProfile(t.Context(), model.ImportProfileRequest{ProfileID: &b.ProfileID, SourceName: current.Profile.SourceName,
					Content: current.Content + "\n# new configuration revision\n", ExpectedProfileContentSHA256: &current.ContentRef.ContentSHA256})
				if err != nil {
					t.Fatal(err)
				}
			case "delete":
				request := mutationRequestForTest(t, now, 945002, CoreMutationDeleteProfile, model.DeleteProfileRequest{
					ProfileID: b.ProfileID, Owner: profileCatalogMutationOwnerForTest(t, f.svc, b.ProfileID)})
				if out := executeMutationForTest(t, f.svc, request, now); out.State != MutationStateCommitted {
					t.Fatal(out)
				}
			case "reset":
				recovery, err := store.coreState.LoadRecovery()
				if err != nil {
					t.Fatal(err)
				}
				if err := store.hydrateProfileContentsLocked(&recovery.state); err != nil {
					t.Fatal(err)
				}
				migrateRuntimeEvidenceProvenanceEpoch(&recovery.state)
				if err := suspendEnhancementGrantsForRecovery(&recovery.state); err != nil {
					t.Fatal(err)
				}
				if err := store.coreState.ResetFromRecovery(recovery.state, recovery.checkpoint, recovery.currentVersion, mustNewStateVersion()); err != nil {
					t.Fatal(err)
				}
			case "clear-all":
				request := mutationRequestForTest(t, now, 945003, CoreMutationClearEnhancementTargetCache,
					ClearRuntimeEnhancementTargetCacheMutationRequest{All: &struct{}{}, ProfileID: b.ProfileID, ExpectedCacheRevision: runtimeEnhancementTargetCacheRevision(store.state.RuntimeScopedTargetCache)})
				if out := executeMutationForTest(t, f.svc, request, now); out.State != MutationStateCommitted {
					t.Fatal(out)
				}
			case "clear-exact":
				// A different source target can contribute to the same registrable
				// key. Its evidence must survive the first target's exact clear.
				var sibling []speedPriorRow
				otherTarget := f.query.Target.Identity
				otherTarget.Value = "sibling.customer.com"
				for key, rows := range before.rows {
					if key.tier == routing.SpeedPriorRegistrable {
						for _, row := range rows {
							row.target, row.cohort = speedPriorTargetHash(otherTarget), speedPriorHash("independent cohort")
							sibling = append(sibling, row)
						}
					}
				}
				if len(sibling) != 2 {
					t.Fatal("missing registrable pair")
				}
				if err := store.coreState.writeSpeedPriors(sibling, speedPriorTestClock(now.UnixMilli()), nil); err != nil {
					t.Fatal(err)
				}
				before = store.coreState.priors.view.Load()
				req := RuntimeEnhancementTargetCacheRequest{ProfileID: b.ProfileID, Target: &f.query.Target.Identity, NowUnixMS: now.UnixMilli()}
				if _, err := db.Exec("CREATE TRIGGER reject_prior_delete BEFORE DELETE ON core_speed_prior BEGIN SELECT raise(ABORT,'test rollback'); END"); err != nil {
					t.Fatal(err)
				}
				if _, err := f.svc.ClearRuntimeEnhancementTargetCache(t.Context(), req); err == nil || store.coreState.priors.view.Load() != before {
					t.Fatal("failed clear published authority")
				}
				if _, err := db.Exec("DROP TRIGGER reject_prior_delete"); err != nil {
					t.Fatal(err)
				}
				if _, err := f.svc.ClearRuntimeEnhancementTargetCache(t.Context(), req); err != nil {
					t.Fatal(err)
				}
				want = len(sibling)
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM core_opening_prior").Scan(&count); err != nil || count != 0 {
				t.Fatal("shadow history survived", count, err)
			}
			if err := db.QueryRow("SELECT count(*) FROM core_speed_prior").Scan(&count); err != nil || count != want || store.coreState.priors.view.Load() == before {
				t.Fatal("durable removal", count, want, err)
			}
			if err := f.svc.Close(); err != nil {
				t.Fatal(err)
			}
			opened, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer newServiceWithStore(opened).Close()
			if len(opened.coreState.interactions.Load().openings) != 0 {
				t.Fatal("restart restored shadow row")
			}
			total := 0
			for _, rows := range opened.coreState.priors.view.Load().rows {
				total += len(rows)
			}
			if total != want {
				t.Fatal("restart restored removed contributions", total)
			}
		})
	}
}

func TestSpeedPriorContradictedCohortRemovedAcrossAllTiersAndRestart(t *testing.T) {
	dir := t.TempDir()
	f := newSpeedTestFixture(t, dir)
	defer f.svc.Close()
	last := trainSpeedTestPair(t, &f, 64<<10, 512<<10)
	core := f.svc.stateStore().coreState
	var original []speedPriorRow
	for _, batch := range core.priors.view.Load().rows {
		original = append(original, batch...)
	}
	if len(original) != 10 {
		t.Fatalf("expected verified positive pair in all five tiers before contradiction, got %d", len(original))
	}
	f.admission.facts.Query.Target.Identity.Value = "sibling.customer.com"
	_, borrowed := f.prepare(t)
	if len(borrowed.private.speedKeys) != 2 || borrowed.private.speedKeys[0].cohort != original[0].cohort {
		t.Fatal("a new target must first be able to select using the subsequently contradicted prior")
	}
	sibling := slices.Clone(original)
	otherTarget := slices.Clone(original)
	for i := range sibling {
		sibling[i].cohort = speedPriorHash("different six streams")
		otherTarget[i].target = speedPriorHash("other source target")
	}
	if err := core.writeSpeedPriors(append(sibling, otherTarget...), speedPriorTestClock(f.clock.Load()), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := core.history.db.Exec("CREATE TRIGGER reject_contradiction BEFORE DELETE ON core_speed_prior BEGIN SELECT RAISE(ABORT,'test injected rollback'); END"); err != nil {
		t.Fatal(err)
	}
	retried := false
	for seq := int64(4); seq <= 12; seq++ {
		facts := scopedTransferNextFacts(last, f.clock, seq, time.Second, 16<<10)
		w := []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}}
		before := core.priors.view.Load()
		result, err := f.learner.Ingest(t.Context(), w)
		if err != nil {
			store := f.svc.stateStore()
			var count int
			if retried || result.Accepted != 0 || core.priors.view.Load() != before || store.state.RuntimeScopedTargetCache.Entries[0].Transfer.Decision.CohortInvalidatedBy != nil ||
				core.history.db.QueryRow("SELECT count(*) FROM core_speed_prior").Scan(&count) != nil || count != 30 {
				t.Fatal("failed delete partially committed the ledger or its priors", result, err)
			}
			if _, err := core.history.db.Exec("DROP TRIGGER reject_contradiction"); err != nil {
				t.Fatal(err)
			}
			retried = true
			result, err = f.learner.Ingest(t.Context(), w)
		}
		if err != nil || result.Accepted != 1 {
			t.Fatal("acknowledging the same admitted stream window", result, err)
		}
		if f.learner.private.cache.view.Load().entries[last.private.key].transfer.Decision.CohortInvalidatedBy != nil {
			break
		}
	}
	if !retried {
		t.Fatal("SQL failure did not exercise the shared transaction")
	}
	entry := f.learner.private.cache.view.Load().entries[last.private.key]
	if entry.transfer.Decision.CohortInvalidatedBy == nil {
		t.Fatal("same live flow did not invalidate its optimistic first segment")
	}
	check := func(c *sqliteCoreStateStore) {
		t.Helper()
		var total int
		if err := c.history.db.QueryRow("SELECT count(*) FROM core_speed_prior").Scan(&total); err != nil || total != 20 {
			t.Fatalf("contradicted pair and both unrelated cohorts: got %d rows, want 20, err=%v", total, err)
		}
		var visible int
		for _, batch := range c.priors.view.Load().rows {
			for _, row := range batch {
				if row.target == original[0].target && row.cohort == original[0].cohort {
					t.Fatal("withdrawn speed prior still present in live lookup")
				}
				visible++
			}
		}
		if visible != 20 {
			t.Fatal("live lookup differs from committed database", visible)
		}
	}
	check(core)
	_, future := f.prepare(t)
	if len(future.private.speedKeys) == 0 {
		t.Fatal("an independently preserved cohort could no longer route a later connection")
	}
	for _, key := range future.private.speedKeys {
		if key.target == original[0].target && key.cohort == original[0].cohort {
			t.Fatal("a later connection borrowed the withdrawn speed evidence")
		}
	}
	// Recreate an older release's durable rows alongside its valid persisted
	// contradiction. Startup must repair those exact rows before publishing a view.
	if err := core.writeSpeedPriors(original, speedPriorTestClock(f.clock.Load()), nil); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(reopened)
	defer svc.Close()
	check(reopened.coreState)
}
