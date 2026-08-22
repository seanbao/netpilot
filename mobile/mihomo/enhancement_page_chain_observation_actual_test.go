package mihomo

import (
	"context"
	"crypto/sha256"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// The positive handles below come only from the real confirmed Native socket
// fixtures and production outcome queue. They are not Android or phone proof.
func scopedPageChainActualRequest(t *testing.T, session *ScopedEnhancementExecution, facts appservice.RuntimeEnhancementTargetOutcome) appservice.RuntimeEnhancementTargetTransferCurrentRequest {
	t.Helper()
	if session == nil || facts.NativeChain == nil {
		t.Fatal("genuine source-bound chain required")
	}
	b, q := session.binding, facts.Query
	return appservice.RuntimeEnhancementTargetTransferCurrentRequest{ProfileID: b.ProfileID, RecordID: b.RecordID, RecordSHA256: b.RecordSHA256,
		ScopeSHA256: b.ScopeSHA256, CatalogIdentitySHA256: b.CatalogIdentitySHA256, Target: q.Target.Identity,
		RuleSpace: q.RuleSpace, RuleFingerprint: q.RuleFingerprint, BindingOrdinal: q.BindingOrdinal, OriginalAdapter: q.OriginalAdapter,
		NetworkContextID: session.context.Network.OpaqueID, DNSContextID: q.DNSContextID, Publication: b.Publication,
		SampleChains: []appservice.RuntimeEnhancementTargetChainPageRequest{{Custody: facts.NativeChain, Metadata: facts.NativeChain.Metadata()}}}
}

func scopedPageChainActualTerminal(t *testing.T, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) appservice.RuntimeEnhancementTargetOutcome {
	t.Helper()
	var terminal appservice.RuntimeEnhancementTargetOutcome
	count := 0
	for _, row := range rows {
		facts := row.Facts()
		if facts.Kind == "transport_closed" {
			terminal, count = facts, count+1
		}
	}
	if count != 1 || terminal.NativeChain == nil || terminal.Flow == nil {
		t.Fatal("one authentic terminal chain required", count)
	}
	return terminal
}

func scopedPageChainAssertKnown(t *testing.T, req appservice.RuntimeEnhancementTargetTransferCurrentRequest) appservice.RuntimeEnhancementTargetChainPageObservation {
	t.Helper()
	observed, err := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), req)
	if err != nil || observed.SourceCurrent == nil || !*observed.SourceCurrent || len(observed.SampleChains) != 1 {
		t.Fatal("original bounded source callback did not observe exact chain", err, observed.SourceCurrent, len(observed.SampleChains))
	}
	chain := observed.SampleChains[0]
	if chain.Custody != req.SampleChains[0].Custody || !reflect.DeepEqual(chain.Metadata, req.SampleChains[0].Metadata) ||
		chain.Current == nil || !*chain.Current || chain.Fence == nil || !chain.Fence.PageCurrent() {
		t.Fatal("page callback replaced the original handle/metadata or failed its pure fence")
	}
	return chain
}

func TestScopedPageChainActualColdBodyPreservesOriginalSourceFencesAndStop(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61203)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil {
		t.Fatal(err)
	}
	collection, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), collection, nil); err != nil {
		t.Fatal(err)
	}
	body, m, err := scopedTCPExchange(t, "scope.example")
	if err != nil || m.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
		t.Fatal("genuine cold fallback body", err)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) != 3 {
		t.Fatal("original refused/returned/terminal facts", len(rows))
	}
	facts := scopedPageChainActualTerminal(t, rows)
	if result, err := learner.Ingest(context.Background(), rows); err != nil || result.Accepted != 3 || result.Ignored != 0 {
		t.Fatal("actual cold learning", result, err)
	}
	session := installedScopedEnhancements.Load().sessions[0]
	req := scopedPageChainActualRequest(t, session, facts)
	chain := scopedPageChainAssertKnown(t, req)
	custody, ok := req.SampleChains[0].Custody.(*scopedEnhancementNativeChainCustody)
	if !ok || custody == nil || custody.native == nil {
		t.Fatal("original private native custody required")
	}
	cancelled, cancelNative := context.WithCancel(context.Background())
	cancelNative()
	if custody.native.NativeCurrentContext(cancelled) || custody.native.NativeCurrentContext(nil) || !custody.native.NativeCurrent() {
		t.Fatal("bounded native try-read ignored cancellation or changed the original current read")
	}
	for _, lockName := range []string{"operations", "state"} {
		var observed appservice.RuntimeEnhancementTargetTransferCurrentObservation
		var readErr error
		pure := false
		func() {
			if lockName == "operations" {
				operations.Lock()
				defer operations.Unlock()
			} else {
				state.mu.Lock()
				defer state.mu.Unlock()
			}
			// A DENY-only post-return fence does not rejoin lifecycle or claim
			// that a busy shared source is currently usable for allocation.
			pure = chain.Fence.PageCurrent()
			observed, readErr = ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), req)
		}()
		if !pure || readErr != nil || observed.SourceCurrent != nil || len(observed.SampleChains) != 0 {
			t.Fatal("page fence repeated the shared lock or callback bypassed its original source fence", lockName, pure, readErr)
		}
	}
	page, err := f.service.ListRuntimeEnhancementTargetCachePage(context.Background(), appservice.RuntimeEnhancementTargetCachePageRequest{
		First: &appservice.RuntimeEnhancementTargetCachePageFirst{ProfileID: f.profile.ID, PageSize: 2},
	}, time.Now())
	if err != nil || len(page.Read.Entries) != 1 || len(page.Read.Entries[0].SetupPriors) != 1 {
		t.Fatal("actual cold page setup sidecar absent", err)
	}
	prior := page.Read.Entries[0].SetupPriors[0]
	if prior.SourceCurrent == nil || !*prior.SourceCurrent || prior.EligibleForRank == nil || *prior.EligibleForRank {
		t.Fatal("single original ACK became qualified waiting or lost source observation", prior)
	}
	before := facts
	StopTun() // Real lifecycle withdrawal, not a synthetic pointer/state mutation.
	if chain.Fence.PageCurrent() {
		t.Fatal("actual Stop left an observed chain fence positive")
	}
	stopped, err := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), req)
	after := scopedPageChainActualTerminal(t, rows)
	if err != nil || stopped.SourceCurrent != nil || len(stopped.SampleChains) != 0 || !reflect.DeepEqual(before, after) ||
		socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		t.Fatal("stopped source minted a page observation, changed facts or replayed business", err)
	}
}

func TestScopedPageChainActualThreePriorsAndSameSourceRecaptureStayPositive(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	var facts appservice.RuntimeEnhancementTargetOutcome
	for i := 0; i < 3; i++ {
		facts = scopedPageChainActualTerminal(t, l.download(t))
	}
	old := installedScopedEnhancements.Load().sessions[0]
	req := scopedPageChainActualRequest(t, old, facts)
	chain := scopedPageChainAssertKnown(t, req)
	page, err := l.f.service.ListRuntimeEnhancementTargetCachePage(context.Background(), appservice.RuntimeEnhancementTargetCachePageRequest{
		First: &appservice.RuntimeEnhancementTargetCachePageFirst{ProfileID: l.f.profile.ID, PageSize: 2},
	}, time.Now())
	if err != nil || len(page.Read.Entries) != 1 || len(page.Read.Entries[0].SetupPriors) != 1 || len(page.Read.Entries[0].ResponseStartPriors) != 1 {
		t.Fatal("actual three independent ACK/response-start page priors missing", err)
	}
	setup, response := page.Read.Entries[0].SetupPriors[0], page.Read.Entries[0].ResponseStartPriors[0]
	if setup.SampleCount != 3 || setup.SourceCurrent == nil || !*setup.SourceCurrent || setup.EligibleForRank == nil || !*setup.EligibleForRank ||
		response.SampleCount != 3 || response.SourceCurrent == nil || !*response.SourceCurrent || response.EligibleForRank == nil || !*response.EligibleForRank {
		t.Fatal("page correction removed genuine positive waiting evidence", setup, response)
	}
	scopedMigrationReadmit(t, &l.f)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	next := installedScopedEnhancements.Load().sessions[0]
	if next == old || next.owner != old.owner || next.dns != old.dns {
		t.Fatal("real metadata recapture did not preserve exact original source")
	}
	// The original opaque sample is NOT reassigned to the newly issued lease.
	refreshed := scopedPageChainActualRequest(t, next, facts)
	scopedPageChainAssertKnown(t, refreshed)
	if !chain.Fence.PageCurrent() || l.slow.tcpConnects.Load() != 3 || l.slow.httpRequests.Load() != 3 || l.fast.tcpConnects.Load() != 0 {
		t.Fatal("same-source recapture retired original observation or refilled traffic")
	}
}

// A foreign/literal interface is a negative model only. Its Current must not
// be asked by the private Native page join and cannot attest a positive source.
type scopedPageForeignChain struct{ calls atomic.Int32 }

func (c *scopedPageForeignChain) NativeCurrent() bool {
	c.calls.Add(1)
	panic("foreign Current must not execute")
}
func (*scopedPageForeignChain) Metadata() appservice.RuntimeEnhancementTargetNativeChainMetadata {
	return appservice.RuntimeEnhancementTargetNativeChainMetadata{}
}

func TestScopedPageChainActualForeignMismatchAndAutomaticABARemainUnknown(t *testing.T) {
	l := newScopedTransferNativeLabWithAutomaticRoot(t, "fallback")
	facts := scopedPageChainActualTerminal(t, l.download(t))
	session := installedScopedEnhancements.Load().sessions[0]
	req := scopedPageChainActualRequest(t, session, facts)
	chain := scopedPageChainAssertKnown(t, req)
	foreign := &scopedPageForeignChain{}
	for _, mode := range []string{"foreign", "literal", "metadata", "context", "over_bound"} {
		changed := req
		changed.SampleChains = append([]appservice.RuntimeEnhancementTargetChainPageRequest(nil), req.SampleChains...)
		ctx := context.Background()
		switch mode {
		case "foreign":
			changed.SampleChains[0].Custody = foreign
		case "literal":
			changed.SampleChains[0].Custody = &scopedEnhancementNativeChainCustody{}
		case "metadata":
			changed.SampleChains[0].Metadata = cloneScopedPageChainMetadata(req.SampleChains[0].Metadata)
			changed.SampleChains[0].Metadata.AdapterChain[0] = "not-original"
		case "context":
			cancelled, cancel := context.WithCancel(ctx)
			cancel()
			ctx = cancelled
		case "over_bound":
			changed.SampleChains = make([]appservice.RuntimeEnhancementTargetChainPageRequest, appservice.RuntimeEnhancementTargetChainPageLimit+1)
		}
		observed, err := ReadRuntimeEnhancementTargetTransferCurrent(ctx, changed)
		if mode == "context" && err != context.Canceled {
			t.Fatal("original parent cancellation was changed", err)
		}
		if mode != "context" && err != nil {
			t.Fatal("negative page observation unexpectedly failed the original callback", mode, err)
		}
		for _, sample := range observed.SampleChains {
			if sample.Current != nil || sample.Fence != nil {
				t.Fatal("foreign/mismatched/expired input minted page observation", mode)
			}
		}
	}
	if foreign.calls.Load() != 0 {
		t.Fatal("private page join invoked a literal interface")
	}
	source := ruleauthority.Read()
	first := tunnel.Proxies()["Inner"]
	root := tunnel.Proxies()["Review"].Adapter().(interface{ Now() string })
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = first.URLTest(cancelled, "http://scope.example:80/fixture", nil)
	if root.Now() != "healthy-alt" || ruleauthority.Read() != source || chain.Fence.PageCurrent() {
		t.Fatal("actual native-only generation withdrawal was not observed")
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	_, err := first.URLTest(ctx, "http://scope.example:80/fixture", nil)
	stop()
	if err != nil || root.Now() != "Inner" || ruleauthority.Read() != source || chain.Fence.PageCurrent() {
		t.Fatal("actual same-name automatic ABA revived original page chain", err)
	}
	observed, err := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), req)
	if err != nil || len(observed.SampleChains) != 1 || observed.SampleChains[0].Current != nil || observed.SampleChains[0].Fence != nil {
		t.Fatal("changed original chain was reported as current", err)
	}
}
