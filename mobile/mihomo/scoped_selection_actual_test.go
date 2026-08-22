package mihomo

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// A real loopback SOCKS front can reject only its next authentic handshake.
// Normal wire bytes are forwarded to the existing closed-origin fixture.
// This changes neither a rule/selector/source nor a Core outcome/previous DTO.
type selectionSOCKSFront struct {
	listener    net.Listener
	backend     *scopedSOCKSFixture
	bad         atomic.Int64
	mu          sync.Mutex
	connections map[net.Conn]bool
	wg          sync.WaitGroup
}

func (f *selectionSOCKSFront) rejectNextHandshake() bool {
	for {
		left := f.bad.Load()
		if left <= 0 {
			return false
		}
		if f.bad.CompareAndSwap(left, left-1) {
			return true
		}
	}
}

func newSelectionSOCKSFront(t *testing.T, backend *scopedSOCKSFixture) *selectionSOCKSFront {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &selectionSOCKSFront{listener: listener, backend: backend, connections: map[net.Conn]bool{}}
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.connections[conn] = true
			f.mu.Unlock()
			f.wg.Add(1)
			go func() {
				defer f.wg.Done()
				defer conn.Close()
				defer func() { f.mu.Lock(); delete(f.connections, conn); f.mu.Unlock() }()
				if f.rejectNextHandshake() {
					_ = conn.SetDeadline(time.Now().Add(time.Second))
					var greeting [2]byte
					if _, err := io.ReadFull(conn, greeting[:]); err == nil {
						_, _ = conn.Write([]byte{4, 0})
					}
					return
				}
				upstream, err := net.DialTimeout("tcp", backend.listener.Addr().String(), time.Second)
				if err != nil {
					return
				}
				defer upstream.Close()
				done := make(chan struct{})
				go func() { _, _ = io.Copy(upstream, conn); close(done) }()
				_, _ = io.Copy(conn, upstream)
				_ = conn.Close()
				<-done
			}()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		f.mu.Lock()
		for conn := range f.connections {
			_ = conn.Close()
		}
		f.mu.Unlock()
		f.wg.Wait()
	})
	return f
}

type actualSelectionLab struct {
	f              enhancementGrantNativeFixture
	a, b           *scopedSOCKSFixture
	frontA, frontB *selectionSOCKSFront
	collection     *ScopedEnhancementExecutionCollection
	learner        *appservice.RuntimeEnhancementTargetLearner
	planning       ScopedEnhancementPlanningContext
}

func newActualSelectionLab(t *testing.T) *actualSelectionLab {
	t.Helper()
	drainScopedTCPQueueForTest()
	a, b := newScopedSOCKSFixture(t), newScopedSOCKSFixture(t)
	frontA, frontB := newSelectionSOCKSFront(t, a), newSelectionSOCKSFront(t, b)
	_, pa, _ := net.SplitHostPort(frontA.listener.Addr().String())
	_, pb, _ := net.SplitHostPort(frontB.listener.Addr().String())
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: %s, udp: true}
  - {name: healthy-alt, type: socks5, server: 127.0.0.1, port: %s, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy]}
  - {name: Review, type: select, proxies: [Inner, healthy-alt]}
rules:
  - DOMAIN,scope.example,Review
  - DOMAIN,other.example,Review
  - DOMAIN,blocked.example,REJECT
  - MATCH,REJECT
`, pa, pb)
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_STICKY")
	_ = scopedMigrationBuildCatalog(t, f)
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	ordinal := uint32(0)
	collection, learner := scopedMigrationInstall(t, f, planning, &ordinal, 49701)
	return &actualSelectionLab{f: f, a: a, b: b, frontA: frontA, frontB: frontB, collection: collection, learner: learner, planning: planning}
}

func (l *actualSelectionLab) exchange(t *testing.T, host string, success bool) ([]appservice.RuntimeEnhancementTargetOutcomeWitness, *C.Metadata, appservice.RuntimeEnhancementTargetOutcome) {
	t.Helper()
	beforeA, beforeB := l.a.httpRequests.Load(), l.b.httpRequests.Load()
	body, m, err := scopedTCPExchange(t, host)
	if success && (err != nil || sha256.Sum256(body) != sha256.Sum256(l.a.body) || m.RouteScopedExecution == nil) {
		t.Fatal("actual complete normal socket body", err, len(body), m.RouteScopedExecution)
	}
	if !success && (err == nil || len(body) != 0) {
		t.Fatal("real failed handshake unexpectedly sent a business body", err, len(body))
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	var actual appservice.RuntimeEnhancementTargetOutcome
	for _, row := range rows {
		facts := row.Facts()
		if facts.Kind == "transport_closed" {
			actual = facts
		}
		t.Logf("actual outcome kind=%s error=%s candidate=%s chain=%v selection=%+v flow=%v", facts.Kind, facts.ErrorKind, facts.CandidateIdentity, facts.AdapterChain, facts.Selection, facts.Flow != nil)
	}
	if success && (actual.Flow == nil || actual.Selection == nil || actual.NativeChain == nil || !actual.NativeChain.NativeCurrent() ||
		l.a.httpRequests.Load()-beforeA+l.b.httpRequests.Load()-beforeB != 1) {
		t.Fatal("actual ticket/returned flow/normal chain or exactly-once origin missing", actual)
	}
	if len(rows) == 0 {
		t.Fatal("actual normal source emitted no independently owned outcomes")
	}
	scopedTransferIngestLiveOriginalRows(t, l.learner, rows)
	return rows, m, actual
}

func (l *actualSelectionLab) withoutPrior(t *testing.T, q appservice.RuntimeEnhancementTargetQuery) routing.ScopedNativeRankResult {
	t.Helper()
	session := installedScopedEnhancements.Load().sessions[0]
	now := time.Now().UnixMilli()
	// The health comes from genuine actual native wire facts under the public
	// opaque lease. Only this explicit counterfactual omits adopted history.
	h, ok := l.learner.Read(session.lease, q, now)
	if !ok || len(h.Health) != 2 {
		t.Fatal("two actual healthy qualified paths unavailable", h, ok)
	}
	for _, row := range h.Health {
		if row.Health.State != routing.PathHealthHealthy {
			t.Fatal("counterfactual requires two healthy real branches", h)
		}
	}
	ranker, err := routing.PrepareScopedNativeRank(session.context.Profile, session.context.Generation, session.context.Behavior, q.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, err := routing.RoutePlanTargetMatchKey(q.Target.Identity)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: session.lease.Binding().ValidUntilUnixMS, Network: session.context.Network, MatchKey: match,
		Health: h.Health, HealthObservedAtUnixMS: h.ObservedAtUnixMS, HealthValidUntilUnixMS: h.ValidUntilUnixMS})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestScopedSelectionActualReturnedFallbackKeepsHistoryAgainstCounterfactual(t *testing.T) {
	l, actual, without := actualSelectionCounterfactual(t)
	_, _, next := l.exchange(t, "scope.example", true)
	if next.CandidateIdentity != actual.CandidateIdentity || next.Selection.RankBasis != string(routing.RoutePlanReasonPreviousHysteresis) || next.Selection.ActualAttemptLane != "rank_selected" {
		t.Fatal("real next normal socket ignored actual adopted actor/history", without, actual, next)
	}
}

func actualSelectionCounterfactual(t *testing.T) (*actualSelectionLab, appservice.RuntimeEnhancementTargetOutcome, routing.ScopedNativeRankResult) {
	t.Helper()
	l := newActualSelectionLab(t)
	_, _, first := l.exchange(t, "scope.example", true)
	if !strings.Contains(strings.Join(first.AdapterChain, "/"), "local-proxy") {
		t.Fatal("native cold original not used", first)
	}
	l.frontA.bad.Store(1)
	_, _, actual := l.exchange(t, "scope.example", true)
	if actual.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" || actual.CandidateIdentity == actual.Selection.SelectedCandidateIdentity {
		t.Fatal("actual returned actor did not differ from rank intention", actual)
	}
	without := l.withoutPrior(t, actual.Query)
	if without.OrderedCandidateIdentities[0] == actual.CandidateIdentity {
		// Qualified keys are intentionally opaque and runtime-local. If stable
		// sorting favors B, produce one real UNKNOWN pre-business B handshake
		// and return A, keeping both independent healthy samples unchanged.
		l.frontB.bad.Store(1)
		_, _, actual = l.exchange(t, "scope.example", true)
		without = l.withoutPrior(t, actual.Query)
	}
	if without.OrderedCandidateIdentities[0] == actual.CandidateIdentity {
		t.Fatal("actual test failed to establish a distinct no-history counterfactual", without, actual)
	}
	return l, actual, without
}

func TestScopedSelectionActualUnknownAttemptsHaveNoAdoptionAndKeepOriginalPrior(t *testing.T) {
	l, actual, _ := actualSelectionCounterfactual(t)
	l.frontA.bad.Store(1)
	l.frontB.bad.Store(1)
	rows, _, _ := l.exchange(t, "scope.example", false)
	unknown := 0
	for _, row := range rows {
		f := row.Facts()
		if f.Kind == "adapter_error" && f.ErrorKind == "dial_error" {
			unknown++
		}
		if f.Flow != nil {
			t.Fatal("failed native handshake created adopted flow", f)
		}
	}
	if unknown != 2 {
		t.Fatal("expected one real unknown failure per qualified branch", unknown)
	}
	_, _, retained := l.exchange(t, "scope.example", true)
	if retained.CandidateIdentity != actual.CandidateIdentity || retained.Selection.RankBasis != string(routing.RoutePlanReasonPreviousHysteresis) {
		t.Fatal("unknown real failure displaced actual prior", retained, actual)
	}
}
