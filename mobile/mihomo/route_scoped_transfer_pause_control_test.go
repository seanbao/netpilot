package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// Actual loopback SOCKS/origin/Tunnel I/O, the real public Core review/Confirm
// and production selection/Native quota registry. This is not an Android/TUN
// interface, resolver/direction matrix or E4e causal throughput experiment.
type scopedPauseOriginReceipt struct {
	ID, Host, Peer, SHA256 string
	Bytes                  int
}

type scopedPauseOriginLedger struct {
	mu       sync.Mutex
	receipts []scopedPauseOriginReceipt
	started  chan string
	release  chan struct{}
	once     sync.Once
}

type scopedPauseResponseWriter struct {
	http.ResponseWriter
	digest hash.Hash
	bytes  int
}

func (w *scopedPauseResponseWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	_, _ = w.digest.Write(p[:n])
	w.bytes += n
	return n, err
}
func (w *scopedPauseResponseWriter) Flush() { w.ResponseWriter.(http.Flusher).Flush() }

func scopedPauseRecordOrigins(t *testing.T, l *scopedTransferNativeLab) *scopedPauseOriginLedger {
	t.Helper()
	ledger := &scopedPauseOriginLedger{started: make(chan string, 2), release: make(chan struct{})}
	t.Cleanup(func() { ledger.once.Do(func() { close(ledger.release) }) })
	for name, peer := range map[string]*scopedSOCKSFixture{"slow": l.slow, "fast": l.fast} {
		// Set before the first exchange. The reserved sibling target now reaches
		// this controlled origin through its unchanged ordinary imported rule.
		peer.mu.Lock()
		peer.allowedTCP = map[string]bool{"other.example:80": true}
		peer.streamTimeout = 30 * time.Second
		peer.mu.Unlock()
		original := peer.origin.Config.Handler
		peer.origin.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			recorder := &scopedPauseResponseWriter{ResponseWriter: w, digest: sha256.New()}
			id := r.Header.Get("X-Scoped-Pause-Receipt")
			if r.URL.Path == "/held" {
				peer.httpRequests.Add(1)
				recorder.Header().Set("Content-Length", strconv.Itoa(len(peer.body)))
				recorder.Header().Set("Connection", "close")
				_, _ = recorder.Write(peer.body[:64<<10])
				recorder.Flush()
				ledger.started <- id
				select {
				case <-ledger.release:
					_, _ = recorder.Write(peer.body[64<<10:])
				case <-r.Context().Done():
				}
			} else {
				original.ServeHTTP(recorder, r)
			}
			ledger.mu.Lock()
			ledger.receipts = append(ledger.receipts, scopedPauseOriginReceipt{ID: id, Host: r.Host, Peer: name, Bytes: recorder.bytes, SHA256: fmt.Sprintf("%x", recorder.digest.Sum(nil))})
			ledger.mu.Unlock()
		})
	}
	return ledger
}

func (l *scopedPauseOriginLedger) assert(t *testing.T, id, host, peer string, body []byte) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		l.mu.Lock()
		var matches []scopedPauseOriginReceipt
		for _, receipt := range l.receipts {
			if receipt.ID == id {
				matches = append(matches, receipt)
			}
		}
		l.mu.Unlock()
		if len(matches) > 0 || time.Now().After(deadline) {
			if len(matches) != 1 || matches[0].Host != host || matches[0].Peer != peer || matches[0].Bytes != len(body) || matches[0].SHA256 != fmt.Sprintf("%x", sha256.Sum256(body)) {
				t.Fatalf("actual server request/body receipt %q = %+v", id, matches)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func scopedPauseExchange(t *testing.T, host, path, id string) ([]byte, *C.Metadata, error) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: host, DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32701}
	done := make(chan struct{})
	go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
	_ = client.SetDeadline(time.Now().Add(25 * time.Second))
	_, writeErr := fmt.Fprintf(client, "GET %s HTTP/1.1\r\nHost: %s\r\nX-Scoped-Pause-Receipt: %s\r\nConnection: close\r\n\r\n", path, host, id)
	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	var body []byte
	if err == nil {
		body, err = io.ReadAll(io.LimitReader(response.Body, 2<<20))
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			err = fmt.Errorf("actual response status %d", response.StatusCode)
		}
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		return body, m, fmt.Errorf("actual native handler did not settle")
	}
	if err == nil {
		err = writeErr
	}
	return body, m, err
}

func scopedPauseIngest(t *testing.T, l *scopedTransferNativeLab) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	t.Helper()
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) == 0 {
		t.Fatal("actual scoped socket emitted no custody")
	}
	result, err := l.learner.Ingest(context.Background(), rows)
	if err != nil || result.Accepted != len(rows) || result.Ignored != 0 {
		t.Fatal("actual immutable socket custody ingestion", result, err)
	}
	for _, row := range rows {
		if row.Facts().Query.Target.Identity.Value == "scope.example" {
			l.query = row.Facts().Query
		}
	}
	return rows
}

func scopedPauseBaseline(t *testing.T, l *scopedTransferNativeLab, ledger *scopedPauseOriginLedger) *appservice.RuntimeEnhancementTransferTrial {
	t.Helper()
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("baseline-%d", i)
		body, m, err := scopedPauseExchange(t, "scope.example", "/fixture", id)
		if err != nil || m.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) {
			t.Fatal("actual baseline socket/full body", i, err)
		}
		ledger.assert(t, id, "scope.example", "slow", body)
		scopedPauseIngest(t, l)
		if i < 2 && l.health(t).Trial != nil {
			t.Fatal("partial actual baseline issued exploration credit")
		}
	}
	trial := l.health(t).Trial
	if trial == nil || !trial.Current() || l.slow.tcpConnects.Load() != 3 || l.fast.tcpConnects.Load() != 0 {
		t.Fatal("three actual baseline downloads did not produce genuine Core trial")
	}
	metadata := trial.Metadata()
	scopedMigrationReadmit(t, &l.f)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	if l.health(t).Trial != trial || trial.Metadata() != metadata {
		t.Fatal("same-source current opaque recapture refilled trial identity or deadline")
	}
	return trial
}

func scopedPausePublicControl(t *testing.T, l *scopedTransferNativeLab, paused bool, nonce uint64) error {
	target := l.query.Target.Identity
	page, err := l.f.service.ListRuntimeTargetEvidencePage(context.Background(), appservice.RuntimeTargetPageRequest{First: &appservice.RuntimeTargetPageFirst{ProfileID: l.f.profile.ID, Target: &target, PageSize: 1}}, time.Now())
	if err != nil || page.TransferControl == nil {
		return fmt.Errorf("public current target/control page: %v", err)
	}
	payload, err := json.Marshal(map[string]any{"profile_id": page.ProfileID, "expected_configuration_revision": page.ConfigurationRevision, "expected_control_revision": page.TransferControl.Revision, "paused": paused,
		"target": map[string]any{"kind": target.Kind, "value": target.Value, "port": target.Port, "protocol": target.Protocol, "family": target.Family}})
	if err != nil {
		return err
	}
	outcome, err := l.f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationSetRuntimeTargetTransferPaused, payload, nonce))
	if err != nil || outcome == nil || outcome.State != appservice.MutationStateCommitted || outcome.TargetTransferControl == nil || outcome.TargetTransferControl.Paused != paused {
		return fmt.Errorf("public independent target pause/resume: outcome=%+v error=%v", outcome, err)
	}
	return nil
}

func scopedPauseActualBudget(t *testing.T, admission *scopedEnhancementTransferTrialAdmission, metadata appservice.RuntimeEnhancementTransferTrialMetadata, used, active uint32) {
	t.Helper()
	if admission == nil || admission.budget == nil {
		t.Fatal("actual returned trial admission absent")
	}
	book, registry := admission.budget, admission.budget.registry
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.scopedEntries[metadata.IdentitySHA256] != book || book.metadata != metadata || book.used != used || book.active != active || book.retired || book.metadata.MaxNewConnections-book.used != 3-used {
		t.Fatalf("original native account changed: used=%d active=%d metadata=%+v", book.used, book.active, book.metadata)
	}
}

// Current fences intentionally fail closed on TryLock contention. Measuring
// a retained capability may retry the same read, but must not recapture,
// reserve, refresh, renew a deadline, or replay the held application request.
func scopedPauseAwaitCurrent(check func() bool) bool {
	until := time.Now().Add(100 * time.Millisecond)
	for {
		if check() {
			return true
		}
		if !time.Now().Before(until) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
}

func TestScopedTransferPublicPauseKeepsActualBodyAndNativeSpentQuota(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	ledger := scopedPauseRecordOrigins(t, l)
	trial := scopedPauseBaseline(t, l, ledger)
	metadata := trial.Metadata()
	type completion struct {
		body     []byte
		metadata *C.Metadata
		err      error
	}
	held, other := make(chan completion, 1), make(chan completion, 1)
	go func() {
		b, m, e := scopedPauseExchange(t, "scope.example", "/held", "candidate-held")
		held <- completion{b, m, e}
	}()
	// Establish the trial prerequisite before the independent sibling's
	// preallocation reads can correctly make it fall back under contention.
	// Both original bodies remain held concurrently throughout public pause.
	select {
	case id := <-ledger.started:
		if id != "candidate-held" {
			t.Fatal("unexpected first held application request", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("actual held candidate request never reached controlled origin")
	}
	go func() {
		b, m, e := scopedPauseExchange(t, "other.example", "/held", "other-held")
		other <- completion{b, m, e}
	}()
	select {
	case id := <-ledger.started:
		if id != "other-held" {
			t.Fatal("unexpected sibling held application request", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("actual held sibling request never reached controlled origin")
	}
	session := installedScopedEnhancements.Load().sessions[0]
	var native *tunnel.RouteScopedTCPFlow
	var flow *appservice.RuntimeEnhancementTargetFlow
	var admission *scopedEnhancementTransferTrialAdmission
	// Copy structural references only while holding the registry lock.
	// Current() checks may consult independent Core/native locks; keeping
	// flowMu held while measuring them would interfere with real admissions.
	retainedFlows := make(map[*tunnel.RouteScopedTCPFlow]scopedEnhancementEstablishedFlow)
	session.flowMu.Lock()
	for actual, retained := range session.flows {
		retainedFlows[actual] = retained
	}
	session.flowMu.Unlock()
	t.Logf("diagnostic original flow registry entries=%d", len(retainedFlows))
	for actual, retained := range retainedFlows {
		if permit, ok := actual.TrialPermit().(*scopedEnhancementTransferTrialAdmission); ok {
			// These are nonblocking read fences. A simultaneous ordinary
			// sibling's source read may transiently hold Core/native locks;
			// bounded observation retry does not repeat admission or business.
			nativeCurrent, coreCurrent, admissionCurrent := false, false, false
			current := scopedPauseAwaitCurrent(func() bool {
				nativeCurrent = actual.NativeCurrent()
				coreCurrent = nativeCurrent && retained.flow.Current()
				admissionCurrent = coreCurrent && permit.Current()
				return nativeCurrent && coreCurrent && admissionCurrent
			})
			t.Logf("diagnostic original trial flow: nativeCurrent=%t coreCurrent=%t admissionCurrent=%t terminalSettled=%t now=%d sessionDeadline=%d bindingUntil=%d trialUntil=%d retired=%t", nativeCurrent, coreCurrent, admissionCurrent, retained.flow.TerminalSettled(), time.Now().UnixMilli(), session.deadline.UnixMilli(), session.binding.ValidUntilUnixMS, metadata.ValidUntilUnixMS, session.retired.Load())
			if current {
				native, flow, admission = actual, retained.flow, permit
			}
		}
	}
	if native == nil || flow == nil || admission == nil {
		t.Fatal("actual returned candidate socket did not retain original Native admission/Core flow")
	}
	ticket, ok := native.SelectionTicket().(*appservice.RuntimeEnhancementTargetSelectionTicket)
	if !ok || ticket == nil || !scopedPauseAwaitCurrent(ticket.Current) || ticket.Health().Trial != trial {
		t.Fatal("original production selection ticket/opaque trial join missing")
	}
	scopedPauseActualBudget(t, admission, metadata, 1, 1)
	// Deterministically distinguish the same non-retiring busy result from
	// committed pause below. The production guard still rejects under the lock.
	operations.Lock()
	busyCurrent := admission.Current()
	retiredWhileBusy := session.retired.Load()
	operations.Unlock()
	if busyCurrent || retiredWhileBusy || !scopedPauseAwaitCurrent(admission.Current) || admission.trial != trial || trial.Metadata() != metadata {
		t.Fatal("temporary native read contention retired or renewed original admission")
	}
	scopedPauseActualBudget(t, admission, metadata, 1, 1)
	t.Log("controlled operations contention: original admission declined while busy and recovered without recapture/reserve/renewal")
	if err := scopedPausePublicControl(t, l, true, 50801); err != nil {
		t.Fatal(err)
	}
	if ticket.Current() || trial.Current() || admission.Current() {
		t.Fatal("committed target pause left original prepared refs executable")
	}
	if scopedPauseAwaitCurrent(admission.Current) || trial.Metadata() != metadata {
		t.Fatal("bounded read observation revived paused authority or renewed its deadline")
	}
	if release, ok := admission.Reserve(); ok || release != nil {
		t.Fatal("old native admission consumed more credit while paused")
	}
	scopedPauseActualBudget(t, admission, metadata, 1, 1)
	if !scopedPauseAwaitCurrent(func() bool { return flow.Current() && native.NativeCurrent() }) {
		t.Fatal("pause retired original established observation/body custody")
	}
	// Both real requests start before releasing the held bodies. Only the
	// paused target's transfer preference is removed; the sibling stays native.
	body, m, err := scopedPauseExchange(t, "scope.example", "/fixture", "scope-new-paused")
	if err != nil || m.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) {
		t.Fatalf("paused new baseline: error=%v fullbody=%t actor=%v session=%t lease=%t collection=%t flow=%t", err, sha256.Sum256(body) == sha256.Sum256(l.slow.body), m.RouteScopedExecution != nil, session.Current(), session.lease.Current(), l.collection.Current(), flow.Current())
	}
	ledger.assert(t, "scope-new-paused", "scope.example", "slow", body)
	rows := scopedPauseIngest(t, l)
	for _, row := range rows {
		facts := row.Facts()
		if facts.AttemptID == native.Facts().AttemptID {
			continue
		}
		if facts.Trial != nil || facts.Selection == nil || facts.Selection.ActualAttemptLane == "trial_candidate" || facts.Selection.RankBasis == string(routing.RoutePlanReasonTransferCollection) || facts.Selection.RankBasis == string(routing.RoutePlanReasonTransferTrial) || facts.Selection.RankBasis == string(routing.RoutePlanReasonTransferTrialEnded) || facts.Selection.RankBasis == string(routing.RoutePlanReasonTargetTransfer) {
			t.Fatal("actual paused new socket retained transfer Rank/credit", facts.Selection)
		}
	}
	otherBody, otherMetadata, otherErr := scopedPauseExchange(t, "other.example", "/fixture", "other-new-paused")
	if otherErr != nil || otherMetadata.RouteScopedExecution != nil || sha256.Sum256(otherBody) != sha256.Sum256(l.slow.body) {
		t.Fatal("pause granted/replayed/closed ordinary sibling flow", otherErr)
	}
	ledger.assert(t, "other-new-paused", "other.example", "slow", otherBody)
	if l.fast.tcpConnects.Load() != 1 || l.fast.httpRequests.Load() != 1 {
		t.Fatal("pause allocated another candidate or replayed held business")
	}
	ledger.once.Do(func() { close(ledger.release) })
	for _, pending := range []struct {
		ch             <-chan completion
		id, host, peer string
	}{{held, "candidate-held", "scope.example", "fast"}, {other, "other-held", "other.example", "slow"}} {
		select {
		case result := <-pending.ch:
			if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(l.slow.body) {
				t.Fatal("committed pause truncated/replayed actual held full body", pending.id, result.err)
			}
			if pending.id == "other-held" && result.metadata.RouteScopedExecution != nil {
				t.Fatal("sibling borrowed exact target grant")
			}
			ledger.assert(t, pending.id, pending.host, pending.peer, result.body)
		case <-time.After(2 * time.Second):
			t.Fatal("held native body did not finish after release", pending.id)
		}
	}
	scopedPauseIngest(t, l)
	scopedPauseActualBudget(t, admission, metadata, 1, 0)
	if err := scopedPausePublicControl(t, l, false, 50802); err != nil {
		t.Fatal(err)
	}
	if trial.Metadata() != metadata || !scopedPauseAwaitCurrent(admission.Current) {
		t.Fatal("resume renewed original trial or lost unspent current admission")
	}
	scopedPauseActualBudget(t, admission, metadata, 1, 0)
	for i := 2; i <= 3; i++ {
		id := fmt.Sprintf("resume-original-credit-%d", i)
		body, _, err := scopedPauseExchange(t, "scope.example", "/fixture", id)
		if err != nil || sha256.Sum256(body) != sha256.Sum256(l.fast.body) {
			t.Fatal("resume original remaining credit did not serve full candidate body", err)
		}
		ledger.assert(t, id, "scope.example", "fast", body)
		scopedPauseIngest(t, l)
		scopedPauseActualBudget(t, admission, metadata, uint32(i), 0)
	}
	if release, ok := admission.Reserve(); ok || release != nil {
		t.Fatal("exhausted original Native book regained a fourth credit")
	}
	beforeFast := l.fast.tcpConnects.Load()
	body, _, err = scopedPauseExchange(t, "scope.example", "/fixture", "exhausted-native-baseline")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) || l.fast.tcpConnects.Load() != beforeFast {
		t.Fatal("spent original quota allocated candidate instead of preserving baseline", err)
	}
	ledger.assert(t, "exhausted-native-baseline", "scope.example", "slow", body)
	scopedPauseIngest(t, l)
	scopedPauseActualBudget(t, admission, metadata, 3, 0)
	if trial.Metadata() != metadata || l.fast.tcpConnects.Load() != 3 || l.fast.httpRequests.Load() != 3 || l.slow.tcpConnects.Load() != 7 || l.slow.httpRequests.Load() != 7 || l.f.outer.Now() != "Inner" || l.f.inner.Now() != "local-proxy" {
		t.Fatal("pause/resume altered imported choices, replayed requests or refilled quota")
	}
	ledger.mu.Lock()
	count := len(ledger.receipts)
	ledger.mu.Unlock()
	if count != 10 {
		t.Fatal("unexpected extra server business requests", count)
	}
}

func TestScopedTransferPauseBetweenActualPrepareAndDialCannotConsumeOldTrial(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	ledger := scopedPauseRecordOrigins(t, l)
	trial := scopedPauseBaseline(t, l, ledger)
	metadata := trial.Metadata()
	var once atomic.Bool
	var prepared *tunnel.RouteScopedSelection
	var admission *scopedEnhancementTransferTrialAdmission
	var controlErr error
	tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		selected := selectInstalledRoutePlan(r) // Real synchronous qualified set + single Core Rank.
		if r.Host == "scope.example" && once.CompareAndSwap(false, true) {
			prepared = selected.ScopedExecution
			if prepared == nil || !prepared.NativeAdmissionCurrent() {
				controlErr = fmt.Errorf("actual unused preparation absent")
				return selected
			}
			session := installedScopedEnhancements.Load().sessions[0]
			admission = prepareScopedEnhancementTransferTrial(session, trial, l.query.Target.Identity)
			if admission == nil || !admission.Current() {
				controlErr = fmt.Errorf("original Native trial preparation absent")
				return selected
			}
			controlErr = scopedPausePublicControl(t, l, true, 50811)
		}
		return selected
	})
	t.Cleanup(func() { tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan) })
	body, m, err := scopedPauseExchange(t, "scope.example", "/fixture", "prepared-before-committed-pause")
	if controlErr != nil || err != nil || prepared == nil || admission == nil || m.RouteScopedExecution != nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) {
		t.Fatal("revoked unused native preparation did not fall back to untouched ordinary rule", controlErr, err)
	}
	ledger.assert(t, "prepared-before-committed-pause", "scope.example", "slow", body)
	if trial.Current() || admission.Current() {
		t.Fatal("pre-Dial pause retained original Native credit admission")
	}
	if release, ok := admission.Reserve(); ok || release != nil {
		t.Fatal("old prepared Native admission reserved after committed pause")
	}
	scopedPauseActualBudget(t, admission, metadata, 0, 0)
	if l.fast.tcpConnects.Load() != 0 || l.fast.httpRequests.Load() != 0 || l.slow.tcpConnects.Load() != 4 || l.slow.httpRequests.Load() != 4 {
		t.Fatal("unused old selection allocated candidate or replayed application")
	}
	if err := scopedPausePublicControl(t, l, false, 50812); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(trial.Metadata(), metadata) {
		t.Fatal("resume replaced unused original opaque trial")
	}
	scopedPauseActualBudget(t, admission, metadata, 0, 0)
}
