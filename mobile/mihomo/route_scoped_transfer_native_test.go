package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

type scopedTransferNativeLab struct {
	f          enhancementGrantNativeFixture
	slow, fast *scopedSOCKSFixture
	collection *ScopedEnhancementExecutionCollection
	learner    *appservice.RuntimeEnhancementTargetLearner
	planning   ScopedEnhancementPlanningContext
	query      appservice.RuntimeEnhancementTargetQuery
}

func newScopedTransferNativeLab(t *testing.T) *scopedTransferNativeLab {
	return newScopedTransferNativeLabWithAutomaticRoot(t, "")
}

func newScopedTransferNativeLabWithAutomaticRoot(t *testing.T, auto string) *scopedTransferNativeLab {
	t.Helper()
	drainScopedTCPQueueForTest()
	slow, fast := newScopedSOCKSFixture(t), newScopedSOCKSFixture(t)
	for _, peer := range []*scopedSOCKSFixture{slow, fast} {
		peer.mu.Lock()
		peer.body = bytes.Repeat([]byte("actual-scoped-transfer-body\n"), 4096)
		peer.bodyChunkSize = (len(peer.body) + 2) / 3
		peer.mu.Unlock()
	}
	slow.mu.Lock()
	slow.bodyChunkInterval = 2 * time.Second
	slow.mu.Unlock()
	fast.mu.Lock()
	fast.bodyChunkInterval = 1050 * time.Millisecond
	fast.mu.Unlock()
	_, slowPort, _ := net.SplitHostPort(slow.listener.Addr().String())
	_, fastPort, _ := net.SplitHostPort(fast.listener.Addr().String())
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: %s, udp: true}
  - {name: healthy-alt, type: socks5, server: 127.0.0.1, port: %s, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy, DIRECT]}
  - {name: Review, type: select, proxies: [Inner, healthy-alt, DIRECT]}
rules:
  - DOMAIN,scope.example,Review
  - DOMAIN,other.example,Review
  - DOMAIN,blocked.example,REJECT
  - MATCH,REJECT
`, slowPort, fastPort)
	if auto != "" {
		yaml = strings.Replace(yaml, "name: Review, type: select", "name: Review, type: "+auto+", url: http://scope.example:80/fixture, interval: 0, lazy: true", 1)
		yaml = strings.Replace(yaml, "proxies: [Inner, healthy-alt, DIRECT]", "proxies: [Inner, healthy-alt]", 1)
	}
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	if config := enhancementGrantNativeConfig(t, f.service, f.profile.ID); config.RuntimePolicy.Strategy != "balanced" {
		t.Fatal("transfer fixture is not the actual default balanced strategy")
	}
	_ = scopedMigrationBuildCatalog(t, f) // The real binary producer, no plan edits.
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	ordinal := uint32(0)
	collection, learner := scopedMigrationInstall(t, f, planning, &ordinal, 47901)
	session := installedScopedEnhancements.Load().sessions[0]
	t.Logf("actual opened prerequisites: execution=%v observation-source=%v native-observation=%v learner=%v", session.Current(), session.lease.ObservationCurrent(), session.observationNativeCurrent(), learner.Current())
	return &scopedTransferNativeLab{f: f, slow: slow, fast: fast, collection: collection, learner: learner, planning: planning}
}

func scopedTransferNativeExchange(t *testing.T, host string) ([]byte, *C.Metadata, error) {
	return scopedTransferNativeExchangeBudget(t, host, 12*time.Second)
}

func scopedTransferNativeExchangeBudget(t *testing.T, host string, budget time.Duration) ([]byte, *C.Metadata, error) {
	return scopedTransferNativeExchangeBudgetDestination(t, host, budget, netip.MustParseAddr("198.51.100.10"))
}

func scopedTransferNativeExchangeBudgetDestination(t *testing.T, host string, budget time.Duration, destination netip.Addr) ([]byte, *C.Metadata, error) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: host, DstIP: destination, DstPort: 80,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32701}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	_ = client.SetDeadline(time.Now().Add(budget))
	_, writeErr := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host)
	r, err := http.ReadResponse(bufio.NewReader(client), nil)
	var body []byte
	if err == nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, 2<<20))
		_ = r.Body.Close()
		if r.StatusCode != http.StatusOK {
			err = fmt.Errorf("status %d", r.StatusCode)
		}
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("real native long stream did not settle")
	}
	if err == nil {
		err = writeErr
	}
	return body, m, err
}

func TestScopedTransferRealLongSocketPastCaptureDeadlineAndRenewalKeepsOriginalCustody(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	l.slow.mu.Lock()
	l.slow.body = bytes.Repeat([]byte("long-native-socket-body\n"), 49152)
	l.slow.bodyChunkSize = (len(l.slow.body) + 31) / 32
	l.slow.bodyChunkInterval = 1050 * time.Millisecond
	l.slow.mu.Unlock()
	type completion struct {
		body []byte
		err  error
	}
	done := make(chan completion, 1)
	go func() {
		body, _, err := scopedTransferNativeExchangeBudget(t, "scope.example", 40*time.Second)
		done <- completion{body, err}
	}()
	var flow *appservice.RuntimeEnhancementTargetFlow
	var originalNative *tunnel.RouteScopedTCPFlow
	var originalLease *appservice.RuntimeEnhancementExecutionLease
	var originalAttempt string
	windows := 0
	renewed := false
	for {
		select {
		case <-ScopedEnhancementTCPOutcomeWake():
			rows := DrainScopedEnhancementTCPOutcomes(64)
			for _, w := range rows {
				facts := w.Facts()
				if facts.Flow != nil {
					if flow == nil {
						flow, originalLease, originalAttempt = facts.Flow, w.Lease(), facts.AttemptID
						originalNative = w.(*ScopedEnhancementTCPOutcome).native.EstablishedFlow()
					}
					if facts.Flow != flow || w.Lease() != originalLease || facts.AttemptID != originalAttempt {
						t.Fatal("actual long stream custody changed")
					}
					windows += len(facts.Windows)
				}
			}
			scopedTransferIngestLiveOriginalRows(t, l.learner, rows)
			if !renewed && windows >= 16 {
				scopedMigrationReadmit(t, &l.f)
				l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
				renewed = true
				if originalLease.Current() || !flow.Current() {
					t.Fatal("routine real recapture renewed old execution or discarded long-flow custody")
				}
			}
		case result := <-done:
			rows := DrainScopedEnhancementTCPOutcomes(64)
			if len(rows) > 0 {
				scopedTransferIngestLiveOriginalRows(t, l.learner, rows)
			}
			if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(l.slow.body) || !renewed || windows < 30 || originalLease.Current() || !flow.TerminalSettled() || flow.Current() {
				leaseCurrent, settled, observationCurrent := originalLease.Current(), flow.TerminalSettled(), flow.Current()
				closedAt := originalNative.ClosedAtUnixMS()
				var pendingKind string
				if terminal := originalNative.TerminalOutcome(); terminal != nil {
					pendingKind = terminal.Facts().Kind
				}
				nativeClosed := closedAt > 0
				t.Fatal("capture/DNS-independent long socket was truncated or lost original facts", result.err, "windows", windows, "body_bytes", len(result.body), "hash_equal", sha256.Sum256(result.body) == sha256.Sum256(l.slow.body), "renewed", renewed, "lease_current", leaseCurrent, "terminal_settled", settled, "observation_current", observationCurrent, "native_closed", nativeClosed, "closed_at", closedAt, "retained_kind", pendingKind)
			}
			if l.slow.tcpConnects.Load() != 1 || l.slow.httpRequests.Load() != 1 || l.fast.tcpConnects.Load() != 0 {
				t.Fatal("long source renewal replayed the original business")
			}
			return
		case <-time.After(5 * time.Second):
			t.Fatal("actual long stream stopped producing event-driven windows")
		}
	}
}

func scopedTransferIngestLiveOriginalRows(t *testing.T, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) {
	t.Helper()
	for _, w := range rows {
		// Current is a nonblocking fence: the producer's next I/O/Close can
		// briefly own the same source-check mutex. Retry only this original
		// private fact, within the existing 500ms control retry budget; never
		// forge a new window, time, identity, lease or authority on contention.
		deadline := time.Now().Add(500 * time.Millisecond)
		for {
			result, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{w})
			if err == nil && result.Accepted == 1 && result.Ignored == 0 {
				break
			}
			if !time.Now().Before(deadline) {
				t.Fatal("original actual-window bounded control retry failed", result, err, w.Facts().Kind, w.Facts().Windows)
			}
			time.Sleep(time.Millisecond)
		}
	}
}

func (l *scopedTransferNativeLab) download(t *testing.T) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	t.Helper()
	body, m, err := scopedTransferNativeExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) || m.RouteScopedExecution == nil {
		t.Fatalf("actual complete scoped transfer: error=%v bytes=%d hash_equal=%t scoped_execution=%t slow_connections=%d fast_connections=%d slow_requests=%d fast_requests=%d", err, len(body), sha256.Sum256(body) == sha256.Sum256(l.slow.body), m.RouteScopedExecution != nil, l.slow.tcpConnects.Load(), l.fast.tcpConnects.Load(), l.slow.httpRequests.Load(), l.fast.httpRequests.Load())
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	// This is the consumer, after the socket has closed. Match the learner:
	// one bounded source check budget for the original batch. Current alone
	// is the producer's one-shot check and also denies a busy source lock.
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	checks, stopChecks := context.WithTimeout(ctx, 25*time.Millisecond)
	defer stopChecks()
	windows := 0
	for _, w := range rows {
		f := w.Facts()
		if f.Query.Target.Identity.Value != "scope.example" || f.Query.Target.Identity.Protocol != "tcp" || f.Query.Target.Identity.Port != 80 {
			t.Fatal("unexpected transfer target", f.Kind)
		}
		original, ok := w.(*ScopedEnhancementTCPOutcome)
		if !ok || !original.CurrentForLearning(checks, w) {
			t.Fatal("real source custody lost", f.Kind, "native", ok, "deadline", checks.Err())
		}
		if f.Flow != nil {
			windows += len(f.Windows)
			if len(f.AdapterChain) == 0 || f.RequestedAddress != "198.51.100.10" {
				t.Fatal("actual chain/requested address omitted", f)
			}
		}
		l.query = f.Query
	}
	if windows < 3 {
		t.Fatal("genuine event-driven qualified windows missing", windows, len(rows))
	}
	stopChecks()
	result, err := l.learner.Ingest(ctx, rows)
	if err != nil || result.Accepted != len(rows) || result.Ignored != 0 {
		t.Fatal("actual transfer ingestion", result, err)
	}
	return rows
}

// The established socket and its native windows remain the original witness.
// Drop every ordinary progress notification, then hand only the authentic
// Close tail to Core. Whole-body success alone never creates sample credit.
func TestScopedTransferActualTerminalTailRecoversDroppedProgressWithoutRefillingTrial(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	var terminals []appservice.RuntimeEnhancementTargetOutcomeWitness
	var issued *appservice.RuntimeEnhancementTransferTrial
	for request := 0; request < 3; request++ {
		body, metadata, err := scopedTransferNativeExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) || metadata.RouteScopedExecution == nil {
			t.Fatal("original actual download failed", err)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		var terminal appservice.RuntimeEnhancementTargetOutcomeWitness
		progressDropped := 0
		for _, row := range rows {
			facts := row.Facts()
			if facts.Flow == nil {
				continue
			}
			if facts.Kind == "transport_closed" {
				if terminal != nil {
					t.Fatal("duplicate original terminal")
				}
				terminal = row
				l.query = facts.Query
			} else if facts.Kind == "transport_progress" {
				progressDropped++
			}
		}
		if terminal == nil || progressDropped < 3 || len(terminal.Facts().Windows) < 4 || len(terminal.Facts().Windows) > 8 {
			t.Fatal("original guarded progress was not retained by Close", progressDropped, terminal)
		}
		scopedTransferIngestLiveOriginalRows(t, l.learner, []appservice.RuntimeEnhancementTargetOutcomeWitness{terminal})
		if !terminal.Facts().Flow.TerminalSettled() {
			t.Fatal("terminal tail did not receive the original durable acknowledgment")
		}
		terminals = append(terminals, terminal)
		health := l.health(t)
		if request < 2 && health.Trial != nil {
			t.Fatal("terminal tail minted a trial before three distinct streams")
		}
		if request == 2 {
			issued = health.Trial
			if issued == nil || issued.Metadata().MaxNewConnections != 3 || issued.Metadata().MaxConcurrentConnections != 1 {
				t.Fatal("three actual recovered streams lost the original finite trial")
			}
		}
	}
	if l.slow.tcpConnects.Load() != 3 || l.slow.httpRequests.Load() != 3 || l.fast.tcpConnects.Load() != 0 {
		t.Fatal("recovering progress replayed business or opened a candidate")
	}
	original := issued.Metadata()
	// These original baseline sockets issued Core's ceiling but have not
	// selected a new trial connection. A readonly query cannot create a native
	// account or turn that ceiling into a known remaining balance.
	assertUnpublishedBudget := func() {
		unknown, err := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), l.currentTransferRequest(issued))
		if err != nil || unknown.SourceCurrent == nil || !*unknown.SourceCurrent || unknown.Trial != nil {
			t.Fatal("Core ceiling invented a native balance before a new trial selection", err, unknown)
		}
	}
	assertUnpublishedBudget()
	for _, terminal := range terminals {
		result, err := l.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{terminal})
		if err != nil || result.Accepted != 0 || result.Ignored != 1 {
			t.Fatal("repeated authentic Close tail was credited twice", result, err)
		}
	}
	if health := l.health(t); health.Trial != issued || health.Trial.Metadata() != original {
		t.Fatal("repeated terminal replaced or renewed the original trial")
	}
	assertUnpublishedBudget()
}

func (l *scopedTransferNativeLab) health(t *testing.T) appservice.RuntimeEnhancementTargetHealth {
	t.Helper()
	session := installedScopedEnhancements.Load().sessions[0]
	health, ok := l.learner.Read(session.lease, l.query, time.Now().UnixMilli())
	if !ok {
		t.Fatal("actual target learning not projected")
	}
	return health
}

func (l *scopedTransferNativeLab) currentTransferRequest(trial *appservice.RuntimeEnhancementTransferTrial) appservice.RuntimeEnhancementTargetTransferCurrentRequest {
	b := installedScopedEnhancements.Load().sessions[0].binding
	q := l.query
	return appservice.RuntimeEnhancementTargetTransferCurrentRequest{ProfileID: b.ProfileID, RecordID: b.RecordID, RecordSHA256: b.RecordSHA256, ScopeSHA256: b.ScopeSHA256,
		CatalogIdentitySHA256: b.CatalogIdentitySHA256, Target: q.Target.Identity, RuleSpace: q.RuleSpace, RuleFingerprint: q.RuleFingerprint, OriginalAdapter: q.OriginalAdapter,
		NetworkContextID: installedScopedEnhancements.Load().sessions[0].context.Network.OpaqueID, DNSContextID: q.DNSContextID, BindingOrdinal: q.BindingOrdinal, Publication: b.Publication, TrialIdentitySHA256: trial.Metadata().IdentitySHA256, Trial: trial}
}

func (l *scopedTransferNativeLab) assertActualBudgetRead(t *testing.T, trial *appservice.RuntimeEnhancementTransferTrial, used, active, remaining uint32) {
	t.Helper()
	req := l.currentTransferRequest(trial)
	obs, err := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), req)
	if err != nil || obs.SourceCurrent == nil || !*obs.SourceCurrent || obs.Trial == nil || obs.Trial.UsedConnections == nil || obs.Trial.ActiveConnections == nil || obs.Trial.RemainingConnections == nil ||
		*obs.Trial.UsedConnections != used || *obs.Trial.ActiveConnections != active || *obs.Trial.RemainingConnections != remaining {
		t.Fatal("actual readonly native account unknown/incorrect", err, obs, obs.Trial)
	}
	r := currentRouteAuthorityOwner.Load().transferTrials
	r.mu.Lock()
	clock, entries := r.clock, len(r.scopedEntries)
	r.mu.Unlock()
	// Returned pointer fields are detached snapshots, never aliases to accounts.
	*obs.Trial.UsedConnections = 123456
	r.mu.Lock()
	detached := r.scopedEntries[trial.Metadata().IdentitySHA256] != nil && r.scopedEntries[trial.Metadata().IdentitySHA256].used == used
	r.mu.Unlock()
	if !detached {
		t.Fatal("returned budget snapshot aliases the actual native account")
	}
	for _, boundary := range []string{"normal", "source-busy", "budget-busy", "literal-trial", "copied-trial", "wrong-target"} {
		changed := req
		switch boundary {
		case "source-busy":
			operations.Lock()
		case "budget-busy":
			r.mu.Lock()
		case "literal-trial":
			changed.Trial = &appservice.RuntimeEnhancementTransferTrial{}
		case "copied-trial":
			copy := *trial
			changed.Trial = &copy
		case "wrong-target":
			changed.Target.Value = "other.example"
		}
		read, err := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), changed)
		switch boundary {
		case "source-busy":
			operations.Unlock()
		case "budget-busy":
			r.mu.Unlock()
		}
		if err != nil {
			t.Fatal("pure status read introduced I/O/current error", boundary, err)
		}
		if boundary == "normal" {
			// This is a bounded tri-state read during real I/O, not a promise
			// that every source/account check is available. The known original
			// read plus the locked account above independently prove detachment.
			if read.SourceCurrent != nil && !*read.SourceCurrent {
				t.Fatal("unchanged fixture reported a changed native source")
			}
			if read.Trial != nil && (read.Trial.UsedConnections == nil || *read.Trial.UsedConnections != used) {
				t.Fatal("detached read edited account", read.Trial)
			}
		} else if read.Trial != nil {
			t.Fatal("unknown/literal/cross-target acquired original account", boundary, read.Trial)
		}
		if boundary == "source-busy" && read.SourceCurrent != nil {
			t.Fatal("source contention became known source/zero budget")
		}
	}
	r.mu.Lock()
	changed := r.clock != clock || len(r.scopedEntries) != entries || r.scopedEntries[trial.Metadata().IdentitySHA256].used != used || r.scopedEntries[trial.Metadata().IdentitySHA256].active != active
	r.mu.Unlock()
	if changed {
		t.Fatal("readonly budget status changed clock/quota/registry")
	}
}

// Three independent real baseline streams, real normally confirmed rule and
// actual byte windows mint Core's private trial. No helper edits a serialized
// plan, constructs a Health reader, supplies synthetic windows or calls Begin.
func testScopedCatalogDefaultTransferNativeTrial(t *testing.T, mode string) {
	l := newScopedTransferNativeLab(t)
	scopedTransferTraceOriginalSelection(t)
	for i := 0; i < 3; i++ {
		l.download(t)
		health := l.health(t)
		if i < 2 && (health.Trial != nil || health.TransferCollectionPreference == nil) {
			t.Fatal("baseline was not stable before independently qualified trial", i, health)
		}
		if l.slow.tcpConnects.Load() != int64(i+1) || l.fast.tcpConnects.Load() != 0 {
			t.Fatal("collection switched from real original baseline")
		}
	}
	health := l.health(t)
	trial := health.Trial
	if trial == nil || !trial.Current() || health.TransferTrialPreference == nil {
		t.Fatal("three real streams did not issue an opaque trial", health)
	}
	m := trial.Metadata()
	if m.MaxNewConnections != 3 || m.MaxConcurrentConnections != 1 || m.DialTimeoutMS != 1000 || m.BaselineIdentity == m.CandidateIdentity || !strings.HasPrefix(m.IdentitySHA256, "sha256:") {
		t.Fatal("Core default independent stream budget changed", m)
	}
	// Refresh the actual read slot/opaque execution cohort, not trial credit.
	// Its original issuance and identity must survive unchanged.
	scopedMigrationReadmit(t, &l.f)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	if fresh := l.health(t).Trial; fresh == nil || fresh.Metadata() != m {
		t.Fatal("same-source recapture replaced or renewed original trial")
	}
	unknown, err := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), l.currentTransferRequest(trial))
	if err != nil || unknown.SourceCurrent == nil || !*unknown.SourceCurrent || unknown.Trial != nil {
		t.Fatal("issued ceiling invented native remaining before real account", err, unknown)
	}
	firstTrial, baselineConnections := 0, int64(3)
	if mode == "persistent-budget" {
		type completion struct {
			body []byte
			err  error
		}
		done := make(chan completion, 1)
		go func() {
			body, _, err := scopedTransferNativeExchange(t, "scope.example")
			done <- completion{body, err}
		}()
		until := time.Now().Add(2 * time.Second)
		for l.fast.httpRequests.Load() == 0 && time.Now().Before(until) {
			time.Sleep(5 * time.Millisecond)
		}
		if l.fast.httpRequests.Load() != 1 {
			t.Fatal("actual candidate did not enter business relay")
		}
		r := currentRouteAuthorityOwner.Load().transferTrials
		r.mu.Lock()
		budget := r.scopedEntries[m.IdentitySHA256]
		clock, entries := r.clock, len(r.scopedEntries)
		live := budget != nil && budget.trial == trial && budget.metadata == m &&
			budget.target == l.query.Target.Identity && budget.session != nil &&
			budget.session.owner == currentRouteAuthorityOwner.Load() && !budget.retired &&
			budget.used == 1 && budget.active == 1 && budget.metadata.MaxNewConnections-budget.used == 2
		r.mu.Unlock()
		if !live {
			t.Fatal("actual candidate did not retain its native Close reservation")
		}
		// The locked original account above proves the live reservation. A
		// status read during real I/O is one bounded tri-state observation,
		// so contention remains unknown, never zero credit. Do not retry it
		// or invoke Current to obtain a known answer.
		liveObservation, liveReadErr := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), l.currentTransferRequest(trial))
		if liveReadErr != nil || len(liveObservation.SampleChains) != 0 ||
			liveObservation.SourceCurrent != nil && (!*liveObservation.SourceCurrent || liveObservation.ObservedAtUnixMS <= 0) ||
			liveObservation.SourceCurrent == nil && (liveObservation.ObservedAtUnixMS != 0 || liveObservation.Trial != nil) {
			t.Fatal("live original account status changed source or returned inconsistent facets", liveReadErr, liveObservation)
		}
		if observed := liveObservation.Trial; observed != nil {
			if observed.IdentitySHA256 != m.IdentitySHA256 || observed.ObservedAtUnixMS <= 0 ||
				observed.UsedConnections == nil || *observed.UsedConnections != 1 ||
				observed.ActiveConnections == nil || *observed.ActiveConnections != 1 ||
				observed.RemainingConnections == nil || *observed.RemainingConnections != 2 ||
				observed.Retired == nil || *observed.Retired {
				t.Fatal("known live status differs from the original finite native account", liveObservation, observed)
			}
		}
		r.mu.Lock()
		unchanged := r.clock == clock && len(r.scopedEntries) == entries && r.scopedEntries[m.IdentitySHA256] == budget &&
			budget.trial == trial && budget.metadata == m && !budget.retired && budget.used == 1 && budget.active == 1
		r.mu.Unlock()
		if !unchanged {
			t.Fatal("single live status read changed the actual original native account")
		}
		// A second ordinary application flow while trial concurrency is full
		// must use the healthy baseline, not another exploration or a proxy name.
		body, _, err := scopedTransferNativeExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) {
			t.Fatal("bounded trial concurrency harmed baseline body", err)
		}
		select {
		case result := <-done:
			if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(l.fast.body) {
				t.Fatal("first actual candidate body", result.err)
			}
		case <-time.After(time.Second):
			t.Fatal("candidate did not close its reservation")
		}
		if l.fast.tcpConnects.Load() != 1 || l.slow.tcpConnects.Load() != 4 {
			t.Fatal("active trial reserve limit did not choose baseline")
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		if result, err := l.learner.Ingest(context.Background(), rows); err != nil || result.Accepted != len(rows) || result.Ignored != 0 {
			t.Fatal("real concurrent streams lost custody", result, err)
		}
		// Both actual streams and their original facts are now settled. This
		// quiet positive read stays strict (including detached counters and
		// forced-contention controls), so an always-unknown reader cannot pass.
		l.assertActualBudgetRead(t, trial, 1, 0, 2)
		firstTrial, baselineConnections = 1, 4
	}
	for i := firstTrial; i < 3; i++ {
		rows := l.download(t)
		for _, w := range rows {
			facts := w.Facts()
			if facts.Selection == nil || facts.Selection.ActualAttemptLane != "trial_candidate" || facts.Selection.TrialIdentitySHA256 != m.IdentitySHA256 ||
				facts.Selection.SelectedCandidateIdentity != m.BaselineIdentity || facts.CandidateIdentity != m.CandidateIdentity {
				t.Fatal("actual finite trial was only Rank intent or wrong actor", facts.Selection, facts.CandidateIdentity)
			}
		}
		l.assertActualBudgetRead(t, trial, uint32(i+1), 0, uint32(2-i))
		if l.fast.tcpConnects.Load() != int64(i+1) || l.slow.tcpConnects.Load() != baselineConnections {
			t.Fatal("opaque trial did not own actual candidate body", i, l.fast.tcpConnects.Load(), l.slow.tcpConnects.Load())
		}
	}
	health = l.health(t)
	if health.TransferComparison == nil || health.TransferComparison.BaselineSamples != 3 || health.TransferComparison.CandidateSamples != 3 {
		t.Fatal("independent actual streams did not form retained comparison", health)
	}
	if health.ComparisonIdentitySHA256 == "" {
		t.Fatal("qualified Core comparison has no readonly stable identity")
	}
	hotRows := l.download(t)
	for _, w := range hotRows {
		if w.Facts().Trial != nil {
			t.Fatal("completed comparison consumed extra exploration credit")
		}
		selection := w.Facts().Selection
		if selection == nil || selection.RankBasis != "target_transfer_preferred" || selection.ActualAttemptLane != "rank_selected" || selection.SelectedCandidateIdentity != w.Facts().CandidateIdentity || selection.ComparisonIdentitySHA256 != health.ComparisonIdentitySHA256 {
			t.Fatal("hot actual leaf did not carry original qualified comparison", selection, w.Facts().CandidateIdentity)
		}
	}
	r := currentRouteAuthorityOwner.Load().transferTrials
	r.mu.Lock()
	budget := r.scopedEntries[m.IdentitySHA256]
	if budget == nil || budget.used != 3 || budget.active != 0 {
		r.mu.Unlock()
		t.Fatal("actual persistent native trial budget did not settle exactly three streams")
	}
	r.mu.Unlock()
	if l.fast.tcpConnects.Load() != 4 || l.slow.tcpConnects.Load() != baselineConnections {
		t.Fatal("single Rank did not choose genuinely better transfer path", mode)
	}
	target := l.query.Target.Identity
	cache, err := l.f.service.ReadRuntimeEnhancementTargetCache(context.Background(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: l.f.profile.ID, Target: &target, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(cache.Entries) != 1 || cache.Entries[0].Transfer == nil {
		t.Fatal("actual transfer missing from public detached cache read", err, cache)
	}
	view := cache.Entries[0].Transfer
	if view.ComparisonIdentitySHA256 == "" || view.Trial == nil || view.Trial.IdentitySHA256 != m.IdentitySHA256 || view.Current == nil || view.Current.SourceCurrent == nil || !*view.Current.SourceCurrent ||
		view.Current.PermissionCurrent == nil || !*view.Current.PermissionCurrent || view.Current.Trial == nil || view.Current.Trial.UsedConnections == nil || *view.Current.Trial.UsedConnections != 3 ||
		view.Current.Trial.RemainingConnections == nil || *view.Current.Trial.RemainingConnections != 0 {
		source := cache.Entries[0].Source
		req := l.currentTransferRequest(trial)
		req.ProfileID, req.RecordID, req.RecordSHA256, req.ScopeSHA256, req.CatalogIdentitySHA256 = cache.Entries[0].ProfileID, cache.Entries[0].RecordID, source.RecordSHA256, source.ScopeSHA256, source.CatalogIdentitySHA256
		req.Target, req.RuleSpace, req.RuleFingerprint, req.OriginalAdapter, req.BindingOrdinal = cache.Entries[0].Target, source.RuleSpace, source.RuleFingerprint, source.OriginalAdapter, source.BindingOrdinal
		req.NetworkContextID, req.DNSContextID, req.Publication = source.NetworkContextID, source.DNSContextID, source.Publication
		direct, readErr := ReadRuntimeEnhancementTargetTransferCurrent(context.Background(), req)
		original := l.currentTransferRequest(trial)
		t.Logf("public/source key equals original: profile=%v record=%v recordSHA=%v scopeSHA=%v catalog=%v publication=%v", req.ProfileID == original.ProfileID, req.RecordID == original.RecordID, req.RecordSHA256 == original.RecordSHA256, req.ScopeSHA256 == original.ScopeSHA256, req.CatalogIdentitySHA256 == original.CatalogIdentitySHA256, req.Publication == original.Publication)
		t.Logf("public/source target/rule equals original: target=%v ruleSpace=%v fingerprint=%v adapter=%v ordinal=%v network=%q wanted=%q DNS=%v", req.Target == original.Target, req.RuleSpace == original.RuleSpace, req.RuleFingerprint == original.RuleFingerprint, req.OriginalAdapter == original.OriginalAdapter, req.BindingOrdinal == original.BindingOrdinal, req.NetworkContextID, original.NetworkContextID, req.DNSContextID == original.DNSContextID)
		t.Fatalf("public missing status current=%+v direct=%+v error=%v", view.Current, direct, readErr)
	}
	actualComparison := false
	for _, adoption := range view.Adoptions {
		if adoption.Selection.ComparisonIdentitySHA256 != "" {
			if adoption.Selection.RankBasis != "target_transfer_preferred" || adoption.Selection.ActualAttemptLane != "rank_selected" || adoption.CandidateIdentity != adoption.Selection.SelectedCandidateIdentity ||
				len(adoption.AdapterChain) == 0 || adoption.UploadBytes == 0 || adoption.DownloadBytes == 0 || adoption.Stage != "transport_closed" {
				t.Fatal("public actual adoption conflated plan/leaf/body stages", adoption)
			}
			actualComparison = true
		}
	}
	if !actualComparison {
		t.Fatal("real hot actor comparison adoption not retained in public read", view.Adoptions)
	}
	if l.f.outer.Now() != "Inner" || l.f.inner.Now() != "local-proxy" || l.slow.httpRequests.Load()+l.fast.httpRequests.Load() != baselineConnections+4 {
		t.Fatal("learning changed native manual choice or replayed a business request")
	}
	if _, _, err := scopedTransferNativeExchange(t, "other.example"); err == nil {
		t.Fatal("ungranted sibling target borrowed transfer trial")
	}
	if l.fast.tcpConnects.Load() != 4 {
		t.Fatal("ungranted target allocated candidate")
	}
}

func TestScopedTransferRealEstablishedWindowsSurviveNormalCaptureRenewal(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	type completion struct {
		body []byte
		err  error
	}
	done := make(chan completion, 1)
	go func() {
		body, _, err := scopedTransferNativeExchange(t, "scope.example")
		done <- completion{body, err}
	}()
	var rows []appservice.RuntimeEnhancementTargetOutcomeWitness
	for {
		select {
		case <-ScopedEnhancementTCPOutcomeWake():
		case <-time.After(4 * time.Second):
			t.Fatal("actual stream emitted no passive I/O event")
		}
		rows = append(rows, DrainScopedEnhancementTCPOutcomes(64)...)
		if len(rows) > 1 && rows[len(rows)-1].Facts().Flow != nil {
			break
		}
	}
	oldFlow := rows[len(rows)-1]
	oldFacts := oldFlow.Facts()
	if oldFacts.Kind != "transport_progress" || len(oldFacts.Windows) != 1 || oldFacts.Windows[0].ElapsedNS < int64(time.Second) {
		t.Fatal("first real window custody missing")
	}
	if result, err := l.learner.Ingest(context.Background(), rows); err != nil || result.Accepted != len(rows) {
		t.Fatal("initial actual I/O admission", result, err)
	}
	scopedMigrationReadmit(t, &l.f)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	if oldFlow.Lease().Current() || !oldFlow.Facts().Flow.Current() || !oldFlow.Current() {
		t.Fatal("capture replacement revived execution or lost independent observation")
	}
	select {
	case result := <-done:
		if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(l.slow.body) {
			t.Fatal("capture renewal truncated/replayed body", result.err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("old actual stream did not complete")
	}
	remaining := DrainScopedEnhancementTCPOutcomes(64)
	if len(remaining) < 3 {
		t.Fatal("renewal discarded genuine later windows", len(remaining))
	}
	for _, w := range remaining {
		if !w.Current() || w.Facts().Flow != oldFacts.Flow || w.Lease() != oldFlow.Lease() || w.Facts().AttemptID != oldFacts.AttemptID {
			t.Fatal("renewed read reassigned an original established flow")
		}
	}
	if result, err := l.learner.Ingest(context.Background(), remaining); err != nil || result.Accepted != len(remaining) || result.Ignored != 0 {
		t.Fatal("new asynchronous owner did not preserve original flow sample custody", result, err)
	}
	if l.slow.tcpConnects.Load() != 1 || l.fast.tcpConnects.Load() != 0 || l.slow.httpRequests.Load() != 1 {
		t.Fatal("normal capture renewal replayed business or allocated candidate")
	}
}

func TestScopedTransferRealEstablishedCustodyRejectsChangedAuthorityWithoutClosingBody(t *testing.T) {
	for _, scenario := range []string{"network-aba", "dns-aba", "member-aba", "normal-revoke", "tun-stop"} {
		t.Run(scenario, func(t *testing.T) {
			l := newScopedTransferNativeLab(t)
			type completion struct {
				body []byte
				err  error
			}
			done := make(chan completion, 1)
			go func() {
				body, _, err := scopedTransferNativeExchange(t, "scope.example")
				done <- completion{body, err}
			}()
			var rows []appservice.RuntimeEnhancementTargetOutcomeWitness
			for {
				select {
				case <-ScopedEnhancementTCPOutcomeWake():
				case <-time.After(4 * time.Second):
					t.Fatal("real stream had no actual I/O window")
				}
				rows = append(rows, DrainScopedEnhancementTCPOutcomes(64)...)
				if len(rows) > 1 && rows[len(rows)-1].Facts().Flow != nil {
					break
				}
			}
			w := rows[len(rows)-1]
			if !w.Current() || !w.Facts().Flow.Current() {
				t.Fatal("positive actual flow custody was never current")
			}
			opened, ok := w.(*ScopedEnhancementTCPOutcome)
			if !ok || opened.native == nil || opened.native.EstablishedFlow() == nil {
				t.Fatal("original actual native flow custody missing")
			}
			originalFlow, originalFacts := opened.native.EstablishedFlow(), w.Facts()
			originalNative := opened.native.Facts()
			switch scenario {
			case "network-aba", "dns-aba":
				operations.Lock()
				original := dnsCapture.source
				runtimeToken, publication := dnsRuntimeToken, dnsSystemDNSPublicationToken
				operations.Unlock()
				install := func(source dnsCaptureInstall) {
					encoded, err := json.Marshal(source)
					if err != nil {
						t.Fatal(err)
					}
					if _, err = InstallDNSCaptureContextJSON(string(encoded)); err != nil {
						t.Fatal(err)
					}
				}
				changed := original
				changed.CaptureID = ""
				if scenario == "network-aba" {
					changed.AndroidNetworkGeneration++
					changed.NetworkContextID = fmt.Sprintf("dns-network-v1:%d:%d", changed.AndroidNetworkGeneration, changed.NetworkGeneration)
					changed.DNSContextID = fmt.Sprintf("%s:dns:%d", changed.NetworkContextID, changed.DNSEpoch)
				} else {
					changed.DNSEpoch++
					changed.DNSContextID = fmt.Sprintf("%s:dns:%d", changed.NetworkContextID, changed.DNSEpoch)
				}
				install(dnsCaptureInstall{ExpectedRuntimeToken: runtimeToken, ExpectedSystemDNSPublicationToken: publication, Source: changed})
				original.CaptureID = ""
				install(dnsCaptureInstall{ExpectedRuntimeToken: runtimeToken, ExpectedSystemDNSPublicationToken: publication, Source: original})
			case "member-aba":
				l.f.inner.ForceSet("DIRECT")
				l.f.inner.ForceSet("local-proxy")
			case "normal-revoke":
				b := w.Lease().Binding()
				payload, _ := json.Marshal(map[string]any{"profile_id": b.ProfileID, "record_id": b.RecordID, "expected_record_revision": b.RecordRevision, "expected_record_sha256": b.RecordSHA256, "expected_collection_revision": b.CollectionRevision, "expected_slot_revision": b.SlotRevision})
				out, err := l.f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeEnhancementGrant, payload, 47902))
				if err != nil || out == nil || out.State != appservice.MutationStateCommitted {
					t.Fatal("real durable revoke", err, out)
				}
			case "tun-stop":
				StopTun()
			}
			checks, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
			live := opened.CurrentForLearning(checks, w)
			checkErr := checks.Err()
			cancel()
			if live || checkErr != nil {
				t.Fatal("bounded learning did not reject the changed source", live, checkErr)
			}
			if w.Current() || w.Facts().Flow.Current() || w.Lease().ObservationCurrent() && scenario != "network-aba" && scenario != "dns-aba" {
				t.Fatal("changed exact authority revived established observation")
			}
			select {
			case result := <-done:
				if scenario == "tun-stop" {
					// Explicit VPN Stop intentionally closes its tracked streams.
					// It must revoke observation and cannot replay their remainder.
					if result.err == nil || len(result.body) >= len(l.slow.body) {
						t.Fatal("explicit native Stop left tracked business stream running")
					}
				} else if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(l.slow.body) {
					t.Fatal("authority change closed/replayed established business", result.err)
				}
			case <-time.After(8 * time.Second):
				t.Fatal("established body failed to finish")
			}
			remaining := DrainScopedEnhancementTCPOutcomes(64)
			if len(remaining) > 1 {
				t.Fatal("changed authority emitted nonterminal or duplicate facts", len(remaining))
			}
			for _, raw := range remaining {
				f := raw.Facts()
				terminal, ok := raw.(*ScopedEnhancementTCPOutcome)
				if !ok || terminal.native == nil || terminal.native.EstablishedFlow() != originalFlow || originalFlow.TerminalOutcome() != terminal.native ||
					f.Kind != "transport_closed" || f.Flow != originalFacts.Flow || raw.Lease() != w.Lease() || f.AttemptID != originalFacts.AttemptID ||
					f.CandidateIdentity != originalFacts.CandidateIdentity || !reflect.DeepEqual(f.Query, originalFacts.Query) ||
					f.NativeChain != originalFacts.NativeChain || f.Trial != originalFacts.Trial ||
					len(f.Windows) < 1 || len(f.Windows) > 8 || raw.Current() || f.Flow.Current() || f.Flow.TerminalSettled() {
					t.Fatal("historical Close acquired new source/health/ACK or changed original custody", f)
				}
				native := terminal.native.Facts()
				if native.Permit != originalNative.Permit || native.AttemptID != originalNative.AttemptID || native.CandidateIdentity != originalNative.CandidateIdentity ||
					native.Kind != "transport_closed" || len(native.Windows) != len(f.Windows) {
					t.Fatal("historical Close no longer matches the exact native terminal", f)
				}
				// Close keeps a bounded tail of genuine original windows, including
				// those whose ordinary notifications were already consumed. Raw
				// history grants no currentness, health, trial or durable ACK.
				for i, window := range f.Windows {
					actual := native.Windows[i]
					want := appservice.RuntimeEnhancementTransferWindow{Sequence: actual.Sequence,
						StartedUnixNS: actual.StartedUnixNS, ObservedUnixNS: actual.ObservedUnixNS, ElapsedNS: actual.ElapsedNS,
						UploadStartBytes: actual.UploadStartBytes, UploadEndBytes: actual.UploadEndBytes,
						DownloadStartBytes: actual.DownloadStartBytes, DownloadEndBytes: actual.DownloadEndBytes, Terminal: actual.Terminal}
					if window != want || window.Terminal != (i == len(f.Windows)-1) {
						t.Fatal("historical window was fabricated, changed or detached from the original native tail", i, window, actual)
					}
				}
			}
			// Source changes/revoke above are separate legitimate state changes.
			// Freeze the actual cache CAS after them and prove rejected old/raw
			// observations cannot add health, comparison, trial or current plan.
			cacheReq := appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: l.f.profile.ID, NowUnixMS: time.Now().UnixMilli()}
			before, err := l.f.service.ReadRuntimeEnhancementTargetCache(context.Background(), cacheReq)
			if err != nil {
				t.Fatal("actual detached cache before rejection", err)
			}
			if result, err := l.learner.Ingest(context.Background(), append(rows, remaining...)); result.Accepted != 0 {
				t.Fatal("old authentic facts revived after authority change", result, err)
			}
			after, err := l.f.service.ReadRuntimeEnhancementTargetCache(context.Background(), cacheReq)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("rejected old/raw facts changed actual cache CAS/evidence", err)
			}
			if health, current := l.learner.Read(w.Lease(), w.Facts().Query, cacheReq.NowUnixMS); current || len(health.Health) != 0 || health.TransferComparison != nil || health.TransferTrialPreference != nil || health.Trial != nil || l.collection.Current() {
				t.Fatal("changed source/raw terminal revived current health/comparison/trial/native plan", current, health)
			}
			if l.slow.tcpConnects.Load() != 1 || l.fast.tcpConnects.Load() != 0 || l.slow.httpRequests.Load() != 1 {
				t.Fatal("authority change replayed or expanded business")
			}
		})
	}
}

func TestScopedTransferOpaqueTrialRealPrebusinessFailureStopsRemainingCredit(t *testing.T) {
	for _, scenario := range []string{"connection-refused", "own-budget-timeout"} {
		t.Run(scenario, func(t *testing.T) {
			l := newScopedTransferNativeLab(t)
			for i := 0; i < 3; i++ {
				l.download(t)
			}
			trial := l.health(t).Trial
			if trial == nil || !trial.Current() {
				t.Fatal("real qualified baseline did not mint trial")
			}
			m := trial.Metadata()
			if scenario == "connection-refused" {
				_ = l.fast.listener.Close()
			} else {
				l.fast.mu.Lock()
				l.fast.beforeTCPReply = func() { time.Sleep(1500 * time.Millisecond) }
				l.fast.mu.Unlock()
			}
			rows := l.download(t)
			found := false
			for _, w := range rows {
				f := w.Facts()
				if f.Trial == trial && f.Kind == "adapter_error" {
					found = true
					want := "connection_refused"
					if scenario == "own-budget-timeout" {
						want = "dial_timeout"
					}
					if f.ErrorKind != want || f.UploadBytes != 0 || f.DownloadBytes != 0 {
						t.Fatal("real prebusiness trial cause/data were conflated", f)
					}
				}
			}
			if !found || trial.Current() || l.health(t).TransferCollectionPreference == nil || !l.health(t).TransferCollectionPreference.TrialEnded {
				t.Fatal("real failed trial did not persist stop and restore baseline", found)
			}
			registry := currentRouteAuthorityOwner.Load().transferTrials
			registry.mu.Lock()
			budget := registry.scopedEntries[m.IdentitySHA256]
			stopped := budget != nil && budget.retired && budget.used == 1 && budget.active == 0
			registry.mu.Unlock()
			if !stopped {
				t.Fatal("native owner did not retain immediate one-attempt tombstone")
			}
			scopedMigrationReadmit(t, &l.f)
			l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
			if l.health(t).Trial != nil {
				t.Fatal("recapture replenished stopped Core allowance")
			}
			l.download(t)
			if l.slow.httpRequests.Load() != 5 || l.fast.httpRequests.Load() != 0 || l.slow.tcpConnects.Load() != 5 {
				t.Fatal("failed trial replayed business or repeated failed exploration", l.slow.httpRequests.Load(), l.fast.httpRequests.Load())
			}
			registry.mu.Lock()
			used := budget.used
			registry.mu.Unlock()
			if used != 1 {
				t.Fatal("stopped trial spent another credit", used)
			}
		})
	}
}
