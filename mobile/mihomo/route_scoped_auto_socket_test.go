package mihomo

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

func scopedAutoFixture(t *testing.T, kind string, nested bool, socks *scopedSOCKSFixture) (enhancementGrantNativeFixture, ScopedEnhancementPlanningContext) {
	t.Helper()
	yaml := scopedSOCKSYAML(t, socks)
	group := "Review"
	if nested {
		group = "Inner"
		yaml = strings.Replace(yaml, "proxies: [local-proxy, DIRECT]", "proxies: [healthy-alt, local-proxy]", 1)
	} else {
		yaml = strings.Replace(yaml, "proxies: [Inner, healthy-alt, DIRECT]", "proxies: [Inner, healthy-alt]", 1)
	}
	yaml = strings.Replace(yaml, "name: "+group+", type: select", "name: "+group+", type: "+kind+", url: http://scope.example:80/fixture, interval: 0, lazy: true", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	return f, planning
}

func TestScopedEnhancementActualAutomaticRootAndNestedFullBody(t *testing.T) {
	for _, kind := range []string{"fallback", "url-test"} {
		for _, nested := range []bool{false, true} {
			name := kind + "/root"
			if nested {
				name = kind + "/nested"
			}
			t.Run(name, func(t *testing.T) {
				drainScopedTCPQueueForTest()
				socks := newScopedSOCKSFixture(t)
				f, planning := scopedAutoFixture(t, kind, nested, socks)
				if !nested {
					planning.health = scopedSocketHealth{observed: time.Now().UnixMilli(), network: planning.Network.OpaqueID, tcp: true}
				}
				lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48801)
				if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
					t.Fatal(err)
				}
				source, before := ruleauthority.Read(), socks.tcpConnects.Load()
				body, m, err := scopedTCPExchange(t, "scope.example")
				if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil || socks.tcpConnects.Load() != before+1 || socks.httpRequests.Load() != 1 {
					t.Fatal("automatic chain full body/exactly once", err, socks.tcpConnects.Load(), socks.httpRequests.Load())
				}
				rows := DrainScopedEnhancementTCPOutcomes(64)
				if len(rows) == 0 {
					t.Fatal("automatic root emitted no actual outcome")
				}
				for _, row := range rows {
					f := row.Facts()
					if f.NativeChain == nil || !f.NativeChain.NativeCurrent() || len(f.NativeChain.Metadata().Generations) == 0 {
						t.Fatal("no actual automatic generation custody")
					}
					if len(f.AdapterChain) != 0 && strings.Join(f.AdapterChain, "/") != strings.Join(f.NativeChain.Metadata().AdapterChain, "/") {
						t.Fatal("returned native chain differs from retained chain", f.AdapterChain, f.NativeChain.Metadata())
					}
				}
				if ruleauthority.Read() != source {
					t.Fatal("automatic root bumped unrelated publication")
				}
			})
		}
	}
}

// A nested automatic group keeps the same outer candidate UUID while the
// selected leaf (and its semantic digest) changes under that UUID.
func TestScopedNestedAutomaticGroupLearnsEachMember(t *testing.T) {
	drainScopedTCPQueueForTest()
	a, b := newScopedSOCKSFixture(t), newScopedSOCKSFixture(t)
	yaml := scopedSOCKSYAMLForPrimary(b, a.listener.Addr())
	yaml = strings.Replace(yaml, "name: Inner, type: select, proxies: [local-proxy, DIRECT]", "name: Inner, type: fallback, url: http://scope.example:80/fixture, interval: 0, lazy: true, proxies: [local-proxy, healthy-alt]", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	_, learner := scopedMigrationInstall(t, f, planning, nil, 48804)
	source := ruleauthority.Read().Source()
	exchange := func(peer *scopedSOCKSFixture) appservice.RuntimeEnhancementTargetQuery {
		t.Helper()
		before := peer.httpRequests.Load()
		rows, _ := scopedMigrationBody(t, peer, "scope.example", 80, 2)
		r, err := learner.Ingest(t.Context(), rows)
		if err != nil || r.Accepted != len(rows) || peer.httpRequests.Load() != before+1 {
			t.Fatal("fresh nested member did not settle exactly once", r, err)
		}
		q := rows[0].Facts().Query
		if h, ok := learner.Read(rows[0].Lease(), q, time.Now().UnixMilli()); !ok || len(h.Health) == 0 || q.AutomaticGroupSHA256 == "" {
			t.Fatal("nested group lost actual target health", h, ok)
		}
		return q
	}
	first := exchange(a)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	_, _ = tunnel.Proxies()["local-proxy"].URLTest(cancelled, "http://scope.example:80/fixture", nil)
	if got := tunnel.Proxies()["Inner"].Adapter().(interface{ Now() string }).Now(); got != "healthy-alt" {
		t.Fatal("nested fallback did not change its genuine choice", got)
	}
	second := exchange(b)
	again := exchange(b)
	if first.OriginalCandidateIdentity != second.OriginalCandidateIdentity || first.AutomaticGroupSHA256 == second.AutomaticGroupSHA256 || second.AutomaticGroupSHA256 != again.AutomaticGroupSHA256 || ruleauthority.Read().Source() != source {
		t.Fatal("same outer candidate did not learn a distinct stable new generation", first, second, again)
	}
	if _, ok := learner.Read(installedScopedEnhancements.Load().sessions[0].lease, first, time.Now().UnixMilli()); ok {
		t.Fatal("stale nested group query retained live credit")
	}
}

func TestScopedEnhancementActualFallbackABAEstablishedBodyAndFutureBaseline(t *testing.T) {
	drainScopedTCPQueueForTest()
	started, resume := make(chan struct{}, 1), make(chan struct{})
	socks := newScopedSOCKSFixtureWithBodyGate(t, 0, started, resume)
	f, planning := scopedAutoFixture(t, "fallback", false, socks)
	// Both original and alternative reach this actual controlled origin. Their
	// health changes use canceled native URLTest receipts, never fake booleans.
	root := tunnel.Proxies()["Review"].Adapter().(interface{ Now() string })
	first := tunnel.Proxies()["Inner"]
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48802)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	// Inner's ordinary selected leaf is refused. First switch actual automatic
	// baseline to healthy-alt, then admit the established body on that branch.
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = first.URLTest(cancelled, "http://scope.example:80/fixture", nil)
	if root.Now() != "healthy-alt" {
		t.Fatal("real fallback did not advance")
	}
	type exchange struct {
		body     []byte
		metadata *C.Metadata
		err      error
	}
	done := make(chan exchange, 1)
	go func() { body, m, err := scopedTCPExchange(t, "scope.example"); done <- exchange{body, m, err} }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(resume)
		t.Fatal("actual established flow did not start")
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) == 0 || rows[0].Facts().NativeChain == nil {
		close(resume)
		t.Fatal("no original allocation custody")
	}
	old := rows[0].Facts().NativeChain
	source := ruleauthority.Read()
	// Make healthy-alt unavailable and let actual fallback choose Inner.
	alt := tunnel.Proxies()["healthy-alt"]
	_, _ = alt.URLTest(cancelled, "http://scope.example:80/fixture", nil)
	if root.Now() != "Inner" {
		close(resume)
		t.Fatal("fallback B missing")
	}
	close(resume)
	result := <-done
	if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(socks.body) || result.metadata.RouteScopedExecution == nil || old.NativeCurrent() || ruleauthority.Read() != source || socks.httpRequests.Load() != 1 {
		t.Fatal("established body closed or old generation revived", result.err, old.NativeCurrent(), socks.httpRequests.Load())
	}
	// Restore A through a real controlled native HEAD receipt. Same display
	// chain cannot restore old custody/credit because the real gen advanced.
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	_, err := alt.URLTest(ctx, "http://scope.example:80/fixture", nil)
	stop()
	if err != nil || root.Now() != "healthy-alt" || old.NativeCurrent() || ruleauthority.Read() != source {
		t.Fatal("actual A->B->A restored old custody", err)
	}
	body, m, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil || old.NativeCurrent() || socks.httpRequests.Load() != 3 {
		t.Fatal("future request did not use current original baseline exactly once", err, socks.httpRequests.Load())
	}
}

func TestScopedEnhancementActualFallbackReturnedSocketChangeNoBusinessReplay(t *testing.T) {
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	yaml := scopedSOCKSYAML(t, socks)
	yaml = strings.Replace(yaml, "name: Review, type: select", "name: Review, type: fallback, url: http://scope.example:80/fixture, interval: 0, lazy: true", 1)
	yaml = strings.Replace(yaml, "proxies: [Inner, healthy-alt, DIRECT]", "proxies: [healthy-alt, Inner]", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48803)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	root := tunnel.Proxies()["Review"].Adapter().(interface{ Now() string })
	source := ruleauthority.Read()
	socks.mu.Lock()
	socks.beforeTCPReply = func() {
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		_, _ = tunnel.Proxies()["healthy-alt"].URLTest(cancelled, "http://scope.example:80/fixture", nil)
		if root.Now() != "Inner" {
			t.Error("actual fallback generation did not change before socket return")
		}
	}
	socks.mu.Unlock()
	body, m, err := scopedTCPExchange(t, "scope.example")
	if err == nil || len(body) != 0 || m.RouteScopedExecution == nil || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 0 || ruleauthority.Read() != source {
		t.Fatal("returned changed socket caused replay/business/source mutation", err, socks.tcpConnects.Load(), socks.httpRequests.Load())
	}
}

func TestScopedEnhancementActualAutomaticComparisonChainRetirementAndSettledACK(t *testing.T) {
	directory := os.Getenv("NETPILOT_SCOPED_NATIVE_AUTO_FIXTURE_DIR")
	if directory != "" {
		if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory {
			t.Fatal("automatic producer requires a clean absolute fresh directory")
		}
		directory = filepath.Join(directory, "automatic")
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal("automatic producer never overwrites old evidence", err)
		}
	}
	l := newScopedTransferNativeLabWithAutomaticRoot(t, "fallback")
	for i := 0; i < 3; i++ {
		l.download(t)
	}
	trial := l.health(t).Trial
	if trial == nil {
		t.Fatal("real automatic baseline did not issue finite original trial")
	}
	metadata := trial.Metadata()
	scopedMigrationReadmit(t, &l.f)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	for i := 0; i < 3; i++ {
		l.download(t)
	}
	health := l.health(t)
	if health.TransferComparison == nil || health.ChainGuard == nil || health.ComparisonIdentitySHA256 == "" {
		t.Fatal("real automatic full bodies did not retain comparison chain guard")
	}
	exportScopedF8Read(t, l, directory, "automatic-qualified-comparison")
	// The next real Rank read retains that exact guard on its original target.
	l.download(t)
	before := installedScopedEnhancements.Load().sessions[0]
	oldGuard := before.chainGuards[l.query.Target.Identity]
	if oldGuard.guard == nil {
		t.Fatal("actual select did not retain exact Core guard")
	}
	// A same-source read-token recapture must retain the original guard/lease.
	scopedMigrationReadmit(t, &l.f)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	session := installedScopedEnhancements.Load().sessions[0]
	if session.chainGuards[l.query.Target.Identity] != oldGuard {
		t.Fatal("normal recapture replaced original guard/lease")
	}
	source := ruleauthority.Read()
	root := tunnel.Proxies()["Review"].Adapter().(interface{ Now() string })
	first := tunnel.Proxies()["Inner"]
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = first.URLTest(cancelled, "http://scope.example:80/fixture", nil)
	if root.Now() != "healthy-alt" {
		t.Fatal("actual automatic generation did not advance")
	}
	body, m, err := scopedTransferNativeExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(l.fast.body) || m.RouteScopedExecution == nil || ruleauthority.Read() != source {
		t.Fatal("changed automatic branch body failed", err)
	}
	retirements := DrainScopedEnhancementChainRetirements(64)
	if len(retirements) == 0 {
		t.Fatal("same native outcome queue emitted no exact retirement")
	}
	for _, w := range retirements {
		if !w.Current() || w.OriginalChainCustody().NativeCurrent() || w.Lease() != oldGuard.lease {
			t.Fatal("retirement used changed allocation.Current or renewed lease")
		}
	}
	result, err := l.learner.RetireTransferChains(context.Background(), retirements)
	if err != nil || result.Accepted != len(retirements) {
		t.Fatal("actual sealed retirement not accepted", result, err)
	}
	for _, settled := range result.Settled {
		if !settled {
			t.Fatal("nil write result treated as durable per-row ACK")
		}
	}
	AcknowledgeScopedEnhancementChainRetirements(retirements, result)
	if len(DrainScopedEnhancementChainRetirements(64)) != 0 {
		t.Fatal("durably settled original row was reissued")
	}
	exportScopedF8Read(t, l, directory, "automatic-retired-settled")
	if h, ok := l.learner.Read(session.lease, l.query, time.Now().UnixMilli()); ok && (h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil) {
		t.Fatal("retired original comparison/credit revived")
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	_, err = first.URLTest(ctx, "http://scope.example:80/fixture", nil)
	stop()
	if err != nil || root.Now() != "Inner" || ruleauthority.Read() != source {
		t.Fatal("real automatic comparison A->B->A did not return to A", err)
	}
	for _, w := range retirements {
		if !w.Current() || w.OriginalChainCustody().NativeCurrent() {
			t.Fatal("same display chain restored original sealed comparison custody")
		}
	}
	if h, ok := l.learner.Read(session.lease, l.query, time.Now().UnixMilli()); ok && (h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil) {
		t.Fatal("actual A->B->A restored old automatic comparison or quota")
	}
	exportScopedF8Read(t, l, directory, "automatic-returned-original-still-retired")
	exportScopedF8Proof(t, l, directory, metadata)
	registry := currentRouteAuthorityOwner.Load().transferTrials
	registry.mu.Lock()
	budget := registry.scopedEntries[metadata.IdentitySHA256]
	valid := budget != nil && budget.used == 3 && budget.active == 0
	registry.mu.Unlock()
	if !valid {
		t.Fatal("automatic retirement renewed original trial credits")
	}
}
