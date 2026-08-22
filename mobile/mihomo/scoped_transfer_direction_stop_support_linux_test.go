//go:build linux && netpilot_transfer_lab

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
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type scopedDirectionReceipt struct {
	ID, Path, SHA256 string
	Bytes            int
}

const scopedDirectionFirstSourcePort uint16 = 32701

type scopedDirectionSelectionDiagnostic struct {
	SourcePort     uint16 `json:"source_port"`
	Reason         string `json:"reason"`
	PlanReason     string `json:"plan_reason"`
	PlanStage      string `json:"plan_stage"`
	ApplyStage     string `json:"apply_stage"`
	SelectorScoped bool   `json:"selector_scoped"`
	MetadataScoped bool   `json:"metadata_scoped"`
}

type scopedDirectionNativeCandidateDiagnostic struct {
	SourcePort       uint16 `json:"source_port"`
	OutcomeStage     string `json:"outcome_stage"`
	GuardStage       string `json:"guard_stage"`
	GuardPermitStage string `json:"guard_permit_stage"`
	ErrorCode        string `json:"error_code"`
	StageAccepted    bool   `json:"stage_accepted"`
	CandidateSHA256  string `json:"candidate_sha256"`
}

func scopedDirectionSourcePort(id string) (uint16, bool) {
	for i, requestID := range [...]string{"denied-original", "held-original", "baseline-1", "baseline-2", "baseline-3", "candidate-stop", "after-stop-1", "after-stop-2", "unrelated-proxy-only"} {
		if id == requestID {
			return scopedDirectionFirstSourcePort + uint16(i), true
		}
	}
	return 0, false
}

type scopedDirectionStopLab struct {
	f                        enhancementGrantNativeFixture
	planning                 ScopedEnhancementPlanningContext
	collection               *ScopedEnhancementExecutionCollection
	learner                  *appservice.RuntimeEnhancementTargetLearner
	query                    appservice.RuntimeEnhancementTargetQuery
	baseline                 string
	directory                string
	port                     uint16
	body                     []byte
	held                     chan struct{}
	heldStarted              chan struct{}
	heldClientFirstByteReady chan struct{}
	stopBody                 chan struct{}
	candidateHeadersReady    chan struct{}
	mu                       sync.Mutex
	server                   []scopedDirectionReceipt
	client                   []scopedDirectionReceipt
	traces                   []appservice.RuntimeEnhancementTargetOutcome
	selection                [9]atomic.Pointer[scopedDirectionSelectionDiagnostic]
	nativeCandidates         [9][2]atomic.Pointer[scopedDirectionNativeCandidateDiagnostic]
	selectionWake            chan uint16
}

func newScopedDirectionStopLab(t *testing.T, direction string) *scopedDirectionStopLab {
	t.Helper()
	if direction != "proxy_to_direct" && direction != "direct_to_proxy" {
		t.Fatal("unknown direction")
	}
	l := &scopedDirectionStopLab{baseline: "Review", body: bytes.Repeat([]byte("whole-current-scoped-direction-body\n"), 8192), held: make(chan struct{}), heldStarted: make(chan struct{}), heldClientFirstByteReady: make(chan struct{}), stopBody: make(chan struct{}), candidateHeadersReady: make(chan struct{})}
	if direction == "direct_to_proxy" {
		l.baseline = "DIRECT"
	}
	dnsPacket, err := net.ListenPacket("udp4", "8.8.8.8:53")
	if err != nil {
		t.Fatal("actual isolated namespace DNS", err)
	}
	dnsServer := &D.Server{PacketConn: dnsPacket, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		r := new(D.Msg)
		r.SetReply(q)
		for _, question := range q.Question {
			if question.Qtype == D.TypeA {
				r.Answer = append(r.Answer, &D.A{Hdr: D.RR_Header{Name: question.Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("8.8.8.8")})
			}
		}
		_ = w.WriteMsg(r)
	})}
	go func() { _ = dnsServer.ActivateAndServe() }()
	t.Cleanup(func() { _ = dnsServer.Shutdown() })
	listener, err := net.Listen("tcp4", "8.8.8.8:0")
	if err != nil {
		t.Fatal("actual namespace public literal must bind locally", err)
	}
	l.port = uint16(listener.Addr().(*net.TCPAddr).Port)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, path := r.Header.Get("X-Request-ID"), r.Header.Get("X-Native-Path")
		if path == "" {
			path = "DIRECT"
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(l.body)))
		w.Header().Set("X-Actual-Path", path)
		if strings.HasPrefix(id, "candidate-stop") {
			// Real tiny I/O advances only the original native collector; the
			// fixture creates no window/time and stays below64KiB/12s.
			ticker := time.NewTicker(4 * time.Second)
			defer ticker.Stop()
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			sent := 0
		waiting:
			for {
				select {
				case <-l.stopBody:
					break waiting
				case <-r.Context().Done():
					return
				case <-ticker.C:
					if _, err := w.Write(l.body[sent : sent+1]); err != nil {
						return
					}
					sent++
					w.(http.Flusher).Flush()
				}
			}
			_, _ = w.Write(l.body[sent:])
		} else if strings.HasPrefix(id, "after-stop") || id == "unrelated-proxy-only" || id == "denied-original" {
			_, _ = w.Write(l.body)
		} else if strings.HasPrefix(id, "held") {
			_, _ = w.Write(l.body[:1])
			w.(http.Flusher).Flush()
			close(l.heldStarted)
			select {
			case <-l.held:
			case <-r.Context().Done():
				return
			}
			_, _ = w.Write(l.body[1:])
		} else {
			for offset := 0; offset < len(l.body); offset += 64 * 1024 {
				if offset != 0 {
					time.Sleep(1050 * time.Millisecond)
				}
				end := offset + 64*1024
				if end > len(l.body) {
					end = len(l.body)
				}
				if _, err := w.Write(l.body[offset:end]); err != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
		}
		l.mu.Lock()
		l.server = append(l.server, scopedDirectionReceipt{id, path, fmt.Sprintf("%x", sha256.Sum256(l.body)), len(l.body)})
		l.mu.Unlock()
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	proxy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close() })
	go func() {
		for {
			conn, e := proxy.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				r, e := http.ReadRequest(bufio.NewReader(conn))
				if e != nil || r.Method != http.MethodConnect {
					return
				}
				upstream, e := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
				if e != nil {
					return
				}
				defer upstream.Close()
				_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
				request, e := http.ReadRequest(bufio.NewReader(conn))
				if e != nil {
					return
				}
				request.Header.Set("X-Native-Path", "Review")
				_ = request.Write(upstream)
				_, _ = io.Copy(conn, upstream)
			}()
		}
	}()
	yaml := fmt.Sprintf(`mode: rule
dns:
  enable: true
  nameserver: [udp://8.8.8.8:53]
  default-nameserver: [8.8.8.8]
proxies:
  - {name: local-proxy, type: http, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy]}
  - {name: Review, type: select, proxies: [Inner]}
rules:
  - DOMAIN,direction.example,%s
  - DOMAIN,proxy-only.example,Review
  - MATCH,REJECT
`, proxy.Addr().(*net.TCPAddr).Port, l.baseline)
	parsed, err := nativeconfig.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
	oldResolver, oldDirect := resolver.DefaultResolver, resolver.DirectHostResolver
	resolver.DefaultResolver, resolver.DirectHostResolver = dns.Resolver, dns.Resolver
	t.Cleanup(func() {
		dns.ResetConnection()
		resolver.DefaultResolver, resolver.DirectHostResolver = oldResolver, oldDirect
	})
	l.f = newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	l.planning = scopedEnhancementDNSPlanning(t, l.f)
	scopedMigrationIngress(t)
	l.selectionWake = make(chan uint16, len(l.selection))
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if row.EventKind != "selection_return" && row.EventKind != "scoped_select_return" || row.Network != "tcp" || row.DestinationPort != l.port ||
			row.SourcePort < scopedDirectionFirstSourcePort || int(row.SourcePort-scopedDirectionFirstSourcePort) >= len(l.selection) {
			return
		}
		// Copy the original return's scalars only. No Current, routing callback,
		// mutex, I/O or retry runs inside this bounded memory-only observer.
		if row.EventKind == "scoped_select_return" {
			value := &scopedDirectionNativeCandidateDiagnostic{SourcePort: row.SourcePort, OutcomeStage: row.OutcomeStage,
				GuardStage: row.GuardStage, GuardPermitStage: row.GuardPermitStage, ErrorCode: row.ErrorCode,
				StageAccepted: row.StageAccepted, CandidateSHA256: row.CandidateSHA256}
			index := row.SourcePort - scopedDirectionFirstSourcePort
			for i := range l.nativeCandidates[index] {
				if l.nativeCandidates[index][i].CompareAndSwap(nil, value) {
					break
				}
			}
			return
		}
		value := &scopedDirectionSelectionDiagnostic{SourcePort: row.SourcePort, Reason: row.Reason, PlanReason: row.PlanReason,
			PlanStage: row.PlanStage, ApplyStage: row.ApplyStage, SelectorScoped: row.SelectorScoped, MetadataScoped: row.MetadataScoped}
		if l.selection[row.SourcePort-scopedDirectionFirstSourcePort].CompareAndSwap(nil, value) {
			select {
			case l.selectionWake <- row.SourcePort:
			default:
			}
		}
	})
	t.Cleanup(restore)
	return l
}

func (l *scopedDirectionStopLab) authorize(t *testing.T, direction string) {
	t.Helper()
	scopedMigrationReadmit(t, &l.f)
	c := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	yes, no := true, false
	p := appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &no, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &no}
	if direction == "direct_to_proxy" {
		p.ProxyToDirect, p.DirectToProxy, p.OtherGroupNames = &no, &yes, []string{"Review"}
	}
	review, err := l.f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{ProfileID: l.f.profile.ID, ExpectedStateVersion: c.StateVersion,
		ExpectedConfigurationRevision: c.ConfigurationRevision, CatalogIdentitySHA256: l.f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 0, Permissions: p})
	if err != nil {
		t.Fatal("actual independent original-rule direction review", err)
	}
	_ = scopedEnhancementIssue(t, l.f, review, 970701)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, nil)
}

func (l *scopedDirectionStopLab) exchange(t *testing.T, id, host string) scopedDirectionReceipt {
	t.Helper()
	client, ingress := net.Pipe()
	port, known := scopedDirectionSourcePort(id)
	if !known {
		t.Fatal("unknown bounded direction request", id)
	}
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: host, DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: l.port, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: port}
	done := make(chan struct{})
	go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(40 * time.Second))
	_, err := fmt.Fprintf(client, "GET /whole HTTP/1.1\r\nHost: %s\r\nX-Request-ID: %s\r\nConnection: close\r\n\r\n", host, id)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		t.Fatal("actual native response", id, err)
	}
	if id == "candidate-stop" {
		// Only the original response-header read establishes this boundary.
		// No body byte, observation, permit or timestamp is synthesized here.
		close(l.candidateHeadersReady)
	}
	var firstBodyByte []byte
	if id == "held-original" {
		firstBodyByte = make([]byte, 1)
		if _, err := io.ReadFull(response.Body, firstBodyByte); err != nil {
			t.Fatal("actual held client first body byte", err)
		}
		// This is the original client's actual received byte, not an origin
		// callback or a telemetry ACK. Keep it in the complete body below.
		close(l.heldClientFirstByteReady)
	}
	body, err := io.ReadAll(response.Body)
	if len(firstBodyByte) != 0 {
		body = append(firstBodyByte, body...)
	}
	if l.directory != "" {
		if writeErr := os.WriteFile(filepath.Join(l.directory, id+".actual-client-body"), body, 0600); writeErr != nil {
			t.Error("retain actual received body", id, writeErr)
		}
	}
	_ = response.Body.Close()
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("actual native stream did not settle")
	}
	if err != nil || response.StatusCode != 200 || sha256.Sum256(body) != sha256.Sum256(l.body) {
		t.Fatal("whole original body differs", id, err, len(body))
	}
	t.Logf("actual complete id=%s scoped=%t rule=%s body=%d requested=%s", id, m.RouteScopedExecution != nil, m.RouteRuleFingerprint, len(body), m.DstIP)
	r := scopedDirectionReceipt{id, response.Header.Get("X-Actual-Path"), fmt.Sprintf("%x", sha256.Sum256(body)), len(body)}
	l.mu.Lock()
	l.client = append(l.client, r)
	l.mu.Unlock()
	return r
}

func (l *scopedDirectionStopLab) pump(t *testing.T) {
	t.Helper()
	rows := DrainScopedEnhancementTCPOutcomes(64)
	for _, row := range rows {
		f := row.Facts()
		private := row.(*ScopedEnhancementTCPOutcome)
		s := private.session
		t.Logf("private stage kind=%s attempt=%s candidate=%s flow=%p started=%d observed=%d owner_match=%t dns_match=%t source_valid_until=%d chain=%v requested=%s error=%s query=%+v windows=%+v selection=%+v",
			f.Kind, f.AttemptID, f.CandidateIdentity, f.Flow, f.StartedAtUnixMS, f.ObservedAtUnixMS,
			currentRouteAuthorityOwner.Load() == s.owner, dnsCapture == s.dns, s.deadline.UnixMilli(), f.AdapterChain, f.RequestedAddress, f.ErrorKind, f.Query, f.Windows, f.Selection)
		if f.Query.Target.Identity.Value != "direction.example" || f.Query.OriginalAdapter != l.baseline || f.RequestedAddress != "" && f.RequestedAddress != "8.8.8.8" {
			t.Fatal("actual rule/source/requested address changed", f.Kind)
		}
		l.query = f.Query
		l.traces = append(l.traces, f)
	}
	if len(rows) != 0 {
		for _, row := range rows {
			deadline := time.Now().Add(500 * time.Millisecond)
			tries := 0
			for {
				tries++
				result, err := l.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{row})
				if tries == 1 || !time.Now().Before(deadline) {
					t.Logf("private ingest kind=%s attempt=%s tries=%d accepted=%d ignored=%d err=%v", row.Facts().Kind, row.Facts().AttemptID, tries, result.Accepted, result.Ignored, err)
				}
				if err == nil && result.Accepted == 1 && result.Ignored == 0 {
					break
				}
				if !time.Now().Before(deadline) {
					t.Fatal("same original private fact retry failed", row.Facts().Kind, result, err)
				}
				time.Sleep(time.Millisecond)
			}
		}
	}
}

func (l *scopedDirectionStopLab) nativeCandidateDiagnostics(port uint16) []scopedDirectionNativeCandidateDiagnostic {
	rows := make([]scopedDirectionNativeCandidateDiagnostic, 0, 2)
	if port < scopedDirectionFirstSourcePort || int(port-scopedDirectionFirstSourcePort) >= len(l.nativeCandidates) {
		return rows
	}
	for i := range l.nativeCandidates[port-scopedDirectionFirstSourcePort] {
		if row := l.nativeCandidates[port-scopedDirectionFirstSourcePort][i].Load(); row != nil {
			rows = append(rows, *row)
		}
	}
	return rows
}

func (l *scopedDirectionStopLab) failExchangeWorker(t *testing.T, id string) {
	t.Helper()
	if port, known := scopedDirectionSourcePort(id); known {
		if row := l.selection[port-scopedDirectionFirstSourcePort].Load(); row != nil {
			t.Fatalf("actual exchange worker exited without receipt id=%s source_port=%d reason=%q plan_reason=%q plan_stage=%q apply_stage=%q selector_scoped=%t metadata_scoped=%t native_candidates=%+v",
				id, port, row.Reason, row.PlanReason, row.PlanStage, row.ApplyStage, row.SelectorScoped, row.MetadataScoped, l.nativeCandidateDiagnostics(port))
		}
		t.Fatalf("actual exchange worker exited without receipt id=%s source_port=%d selection_return=missing native_candidates=%+v", id, port, l.nativeCandidateDiagnostics(port))
	}
	t.Fatalf("actual exchange worker exited without receipt id=%s selection_return=missing", id)
}

func (l *scopedDirectionStopLab) complete(t *testing.T, id, host string) scopedDirectionReceipt {
	t.Helper()
	port, known := scopedDirectionSourcePort(id)
	if !known {
		t.Fatal("unknown bounded direction request", id)
	}
	checkBaseline := func() {
		if strings.HasPrefix(id, "baseline-") {
			if row := l.selection[port-scopedDirectionFirstSourcePort].Load(); row != nil && !row.MetadataScoped {
				t.Fatalf("actual baseline selection was unscoped id=%s source_port=%d reason=%q plan_reason=%q plan_stage=%q apply_stage=%q selector_scoped=%t metadata_scoped=%t native_candidates=%+v",
					id, port, row.Reason, row.PlanReason, row.PlanStage, row.ApplyStage, row.SelectorScoped, row.MetadataScoped, l.nativeCandidateDiagnostics(port))
			}
		}
	}
	done := make(chan scopedDirectionReceipt, 1)
	go func() { defer close(done); done <- l.exchange(t, id, host) }()
	for {
		select {
		case observedPort := <-l.selectionWake:
			if observedPort == port {
				checkBaseline()
			}
		case <-ScopedEnhancementTCPOutcomeWake():
			l.pump(t)
		case r, ok := <-done:
			if !ok {
				l.failExchangeWorker(t, id)
			}
			checkBaseline()
			l.pump(t)
			return r
		}
	}
}

func (l *scopedDirectionStopLab) health(t *testing.T) appservice.RuntimeEnhancementTargetHealth {
	t.Helper()
	s := installedScopedEnhancements.Load().sessions[0]
	// A bounded pure read can legitimately report unknown under contention.
	// Keep the SAME query/lease and original source deadline; no pumping,
	// ingestion, recapture, credit renewal or synthesized Current is allowed.
	until := time.Now().Add(500 * time.Millisecond)
	if s.deadline.Before(until) {
		until = s.deadline
	}
	firstNow, tries := time.Now().UnixMilli(), 0
	for {
		tries++
		nativeNow := time.Now().UnixMilli()
		h, ok := l.learner.Read(s.lease, l.query, nativeNow)
		if ok {
			if tries > 1 {
				t.Logf("same original health recovered after unknown reads tries=%d first_now=%d actual_now=%d original_source_until=%d", tries, firstNow, nativeNow, s.deadline.UnixMilli())
			}
			return h
		}
		if tries == 1 {
			t.Logf("same original health first read unknown native_now=%d original_source_until=%d", nativeNow, s.deadline.UnixMilli())
		}
		if !time.Now().Before(until) {
			l.readFailureDiagnostics(t, nativeNow)
			t.Fatal("actual retained direction source missing after bounded same-source reads", tries, firstNow, nativeNow)
		}
		time.Sleep(time.Millisecond)
	}
}

// This observes only the original retained handles and inert read projections.
// It never retries Read, reconstructs custody, or changes the actual query.
func (l *scopedDirectionStopLab) readFailureDiagnostics(t *testing.T, nativeNow int64) {
	t.Helper()
	s := installedScopedEnhancements.Load().sessions[0]
	t.Logf("Read false actual native_now=%d diagnostic_now=%d learner_current=%t core_collection_current=%t lease_current=%t observation_current=%t native_observation_current=%t source_valid_until=%d binding=%+v query=%+v",
		nativeNow, time.Now().UnixMilli(), l.learner.Current(), l.collection.private.core.Current(), s.lease.Current(), s.lease.ObservationCurrent(), s.observationNativeCurrent(), s.deadline.UnixMilli(), s.lease.Binding(), l.query)
	seen := map[appservice.RuntimeEnhancementTargetNativeChainCustody]bool{}
	for _, f := range l.traces {
		if f.NativeChain != nil && !seen[f.NativeChain] {
			seen[f.NativeChain] = true
			t.Logf("Read false actual retained chain kind=%s attempt=%s candidate=%s custody=%p current=%t metadata=%+v", f.Kind, f.AttemptID, f.CandidateIdentity, f.NativeChain, f.NativeChain.NativeCurrent(), f.NativeChain.Metadata())
		}
	}
	now := time.Now().UnixMilli()
	cache, err := l.f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: l.f.profile.ID, Target: &l.query.Target.Identity, NowUnixMS: now})
	t.Logf("Read false actual public cache err=%v entries=%d observed_now=%d", err, len(cache.Entries), now)
	for _, entry := range cache.Entries {
		keyMatches := entry.Target == l.query.Target.Identity && entry.Source.DNSContextID == l.query.DNSContextID && entry.Source.RuleSpace == l.query.RuleSpace &&
			entry.Source.RuleFingerprint == l.query.RuleFingerprint && entry.Source.OriginalAdapter == l.query.OriginalAdapter && entry.Source.BindingOrdinal == l.query.BindingOrdinal
		reduced, reduceErr := routing.ReduceTargetEvidence(routing.ReduceTargetEvidenceInput{Previous: entry.Evidence, Scope: entry.Evidence.Scope, ScopeEpoch: entry.Evidence.ScopeEpoch, NowUnixMS: now})
		t.Logf("Read false actual public entry key_matches=%t source=%+v path_candidates=%+v evidence_reduce_err=%v records=%+v transfer=%+v", keyMatches, entry.Source, entry.PathCandidates, reduceErr, reduced.Records, entry.Transfer)
	}
	if l.directory != "" {
		data, marshalErr := json.MarshalIndent(cache, "", "  ")
		if marshalErr != nil || os.WriteFile(filepath.Join(l.directory, "read-false.actual-cache.json"), data, 0600) != nil {
			t.Error("retain actual public cache", marshalErr)
		}
	}
	response := l.cacheResponse(t, l.directory, "read-false")
	t.Logf("Read false whole OP162 actual error=%v page=%v", response.GetError(), response.GetExecute().GetReadRuntimeEnhancementTargetCache())
}

func (l *scopedDirectionStopLab) cacheResponse(t *testing.T, directory, label string) *pb.ResponseEnvelope {
	t.Helper()
	v, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "scoped-direction-stop-"+label, time.Now().Add(time.Minute).UnixMilli()
	q := l.query.Target.Identity
	request := &pb.RequestEnvelope{ProtocolVersion: &v, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
		Request: &pb.RequestEnvelope_Execute{Execute: &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{
			Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: l.f.profile.ID, PageSize: 2,
				Target: &pb.RuntimeTargetIdentity{Kind: string(q.Kind), Value: q.Value, Port: uint32(q.Port), Protocol: string(q.Protocol), Family: string(q.Family)}}}}}}}}
	wire, err := proto.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	output := controlv1.NewExecutor(l.f.service).Execute(t.Context(), wire)
	response := new(pb.ResponseEnvelope)
	if err := proto.Unmarshal(output, response); err != nil {
		t.Fatal("actual whole OP162 decode", err)
	}
	if directory != "" {
		for suffix, data := range map[string][]byte{"request.pb": wire, "response.pb": output} {
			if err := os.WriteFile(filepath.Join(directory, label+"."+suffix), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		data, err := protojson.MarshalOptions{UseProtoNames: true, Indent: "  "}.Marshal(response)
		if err != nil || os.WriteFile(filepath.Join(directory, label+".response.json"), data, 0600) != nil {
			t.Fatal("actual response JSON", err)
		}
	}
	return response
}

func (l *scopedDirectionStopLab) export(t *testing.T, directory, label string) *pb.RuntimeEnhancementTargetTransferEvidence {
	t.Helper()
	response := l.cacheResponse(t, directory, label)
	if response.GetError() != nil {
		t.Fatal("actual whole OP162", response.GetError())
	}
	page := response.GetExecute().GetReadRuntimeEnhancementTargetCache()
	if page == nil || len(page.Entries) != 1 || page.Entries[0].Transfer == nil {
		t.Fatal("current direction transfer omitted", page)
	}
	return page.Entries[0].Transfer
}

func (l *scopedDirectionStopLab) retainActualPartialProof(t *testing.T, direction string) {
	t.Helper()
	if l.directory == "" {
		return
	}
	traces := make([]map[string]any, 0, len(l.traces))
	for _, f := range l.traces {
		row := map[string]any{"kind": f.Kind, "attempt_id": f.AttemptID, "candidate_identity": f.CandidateIdentity,
			"query": f.Query, "requested_address": f.RequestedAddress, "adapter_chain": f.AdapterChain, "windows": f.Windows,
			"selection": f.Selection, "started_at_unix_ms": f.StartedAtUnixMS, "observed_at_unix_ms": f.ObservedAtUnixMS,
			"started_unix_ns": f.StartedUnixNS, "observed_unix_ns": f.ObservedUnixNS, "upload_bytes": f.UploadBytes, "download_bytes": f.DownloadBytes}
		if f.NativeChain != nil {
			row["actual_retained_native_chain_current"] = f.NativeChain.NativeCurrent()
			row["actual_retained_native_chain_metadata"] = f.NativeChain.Metadata()
		}
		traces = append(traces, row)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	selections := make([]scopedDirectionSelectionDiagnostic, 0, len(l.selection))
	nativeCandidates := make([]scopedDirectionNativeCandidateDiagnostic, 0, len(l.nativeCandidates)*2)
	for i := range l.selection {
		if row := l.selection[i].Load(); row != nil {
			selections = append(selections, *row)
		}
		nativeCandidates = append(nativeCandidates, l.nativeCandidateDiagnostics(scopedDirectionFirstSourcePort+uint16(i))...)
	}
	data, err := json.MarshalIndent(map[string]any{"direction": direction, "test_failed": t.Failed(), "server_receipts": l.server,
		"client_receipts": l.client, "actual_private_outcome_scalars": traces, "actual_selection_return_scalars": selections,
		"actual_native_candidate_return_scalars": nativeCandidates, "schema_fingerprint": pb.SchemaFingerprint,
		"proof_scope": "actual partial isolated namespace HTTP capture only; no serialized private custody or completed-direction claim"}, "", "  ")
	if err != nil || os.WriteFile(filepath.Join(l.directory, "actual-partial-private-and-body-proof.json"), data, 0600) != nil {
		t.Error("retain actual partial private/body facts", err)
	}
}

func runScopedDirectionStop(t *testing.T, direction string) {
	l := newScopedDirectionStopLab(t, direction)
	if base := os.Getenv("NETPILOT_SCOPED_DIRECTION_STOP_DIR"); base != "" {
		l.directory = filepath.Join(base, direction)
		if err := os.Mkdir(l.directory, 0700); err != nil {
			t.Fatal("fresh direction directory", err)
		}
		t.Cleanup(func() { l.retainActualPartialProof(t, direction) })
	}
	if r := l.exchange(t, "denied-original", "direction.example"); r.Path != l.baseline {
		t.Fatal("no consent changed original exit", r)
	}
	l.authorize(t, direction)
	held := make(chan scopedDirectionReceipt, 1)
	heldStartDeadline := time.NewTimer(3 * time.Second)
	defer heldStartDeadline.Stop()
	go func() { defer close(held); held <- l.exchange(t, "held-original", "direction.example") }()
	select {
	case <-l.heldStarted:
	case r, ok := <-held:
		if !ok {
			l.failExchangeWorker(t, "held-original")
		}
		t.Fatal("actual held exchange completed before origin start", r)
	case <-heldStartDeadline.C:
		t.Fatal("real held origin did not observe the original request")
	}
	select {
	case <-l.heldClientFirstByteReady:
	case r, ok := <-held:
		if !ok {
			l.failExchangeWorker(t, "held-original")
		}
		t.Fatal("actual held exchange completed before client first byte", r)
	case <-heldStartDeadline.C:
		t.Fatal("actual held client first byte did not arrive within original held-start budget")
	}
	// The old hold control is already established before opening baseline1.
	// Inspect only the actual retained map; never create/retry an allocator,
	// replace the original native/Core flow, or renew its captured deadline.
	admitted := false
	admissionUntil := time.Now().Add(500 * time.Millisecond)
	for !admitted && time.Now().Before(admissionUntil) {
		s := installedScopedEnhancements.Load().sessions[0]
		if s.flowMu.TryLock() {
			for _, original := range s.flows {
				if original.flow != nil && original.flow.Current() && original.native.NativeCurrent() && original.facts.Query.Target.Identity.Value == "direction.example" {
					admitted = true
					t.Logf("original held private flow already admitted native=%p core=%p attempt=%s original_start=%d", original.native, original.flow, original.facts.AttemptID, original.facts.StartedUnixNS)
				}
			}
			s.flowMu.Unlock()
		}
		if !admitted {
			time.Sleep(time.Millisecond)
		}
	}
	if !admitted {
		t.Fatal("same actual held flow was not privately admitted")
	}
	l.pump(t)
	for i := 1; i <= 3; i++ {
		if r := l.complete(t, fmt.Sprintf("baseline-%d", i), "direction.example"); r.Path != l.baseline {
			t.Fatal("real original baseline changed early", r)
		}
		l.pump(t)
	}
	health := l.health(t)
	trial := health.Trial
	if trial == nil {
		view := l.export(t, "", "trial-not-issued-diagnostic")
		t.Fatalf("three real streams did not issue actual scoped trial: transfer=%v health=%+v query_candidates=%+v private_outcome_count=%d", view, health, l.query.Candidates, len(l.traces))
	}
	original := trial.Metadata()
	if original.MaxNewConnections != 3 || original.MaxConcurrentConnections != 1 || original.DialTimeoutMS != 1000 {
		t.Fatal("original finite budget changed", original)
	}
	directory := l.directory
	l.export(t, directory, "before")
	candidate := make(chan scopedDirectionReceipt, 1)
	candidatePort, _ := scopedDirectionSourcePort("candidate-stop")
	go func() { defer close(candidate); candidate <- l.exchange(t, "candidate-stop", "direction.example") }()
	until := time.Now().Add(18 * time.Second)
	headersReady := l.candidateHeadersReady
	headersObserved := false
	for {
		newHeaders := false
		select {
		case r, ok := <-candidate:
			if !ok {
				l.failExchangeWorker(t, "candidate-stop")
			}
			t.Fatal("actual candidate completed before original stop body release", r)
		case <-headersReady:
			headersReady = nil
			headersObserved, newHeaders = true, true
		case <-l.selectionWake:
		case <-ScopedEnhancementTCPOutcomeWake():
			if headersObserved {
				l.pump(t)
			}
		case <-time.After(100 * time.Millisecond):
		}
		if row := l.selection[candidatePort-scopedDirectionFirstSourcePort].Load(); row != nil && !row.MetadataScoped {
			t.Fatalf("actual stop candidate selection was unscoped id=candidate-stop source_port=%d reason=%q plan_reason=%q plan_stage=%q apply_stage=%q selector_scoped=%t metadata_scoped=%t native_candidates=%+v",
				candidatePort, row.Reason, row.PlanReason, row.PlanStage, row.ApplyStage, row.SelectorScoped, row.MetadataScoped, l.nativeCandidateDiagnostics(candidatePort))
		}
		if !headersObserved {
			if time.Now().After(until) {
				t.Fatal("actual candidate response headers did not arrive within original stop budget")
			}
			continue // Original pending outcomes stay queued until first I/O returns.
		}
		if l.selection[candidatePort-scopedDirectionFirstSourcePort].Load() == nil {
			t.Fatalf("actual candidate response headers lacked original scoped selection source_port=%d native_candidates=%+v", candidatePort, l.nativeCandidateDiagnostics(candidatePort))
		}
		if newHeaders {
			l.pump(t) // Drain the original queued facts once after the actual boundary.
		}
		h := l.health(t)
		if !trial.Current() {
			if h.TransferCollectionPreference == nil || !h.TransferCollectionPreference.TrialEnded {
				t.Fatal("trial ended without actual progress-budget retirement")
			}
			break
		}
		if time.Now().After(until) {
			t.Fatal("actual unproductive candidate did not retire within progress budget")
		}
	}
	if trial.Metadata() != original || time.Now().UnixMilli() >= original.ValidUntilUnixMS {
		t.Fatal("stop renewed or merely expired original allowance")
	}
	stopped := l.export(t, directory, "stopped")
	if stopped.State != "trial_stopped" || stopped.Trial.IdentitySha256 != original.IdentitySHA256 || stopped.RequestedDestinationRelation != "" {
		t.Fatal("actual budget stop became comparison/success", stopped)
	}
	close(l.stopBody)
	r, ok := <-candidate
	if !ok {
		l.failExchangeWorker(t, "candidate-stop")
	}
	if r.Path == l.baseline {
		t.Fatal("candidate body did not retain independently selected actual exit", r)
	}
	l.pump(t)
	for i := 1; i <= 2; i++ {
		if r := l.complete(t, fmt.Sprintf("after-stop-%d", i), "direction.example"); r.Path != l.baseline {
			t.Fatal("spent trial resumed candidate", r)
		}
		l.pump(t)
	}
	if r := l.exchange(t, "unrelated-proxy-only", "proxy-only.example"); r.Path != "Review" {
		t.Fatal("stop changed unrelated original proxy rule", r)
	}
	close(l.held)
	r, ok = <-held
	if !ok {
		l.failExchangeWorker(t, "held-original")
	}
	if r.Path != l.baseline {
		t.Fatal("held original body migrated or replayed", r)
	}
	l.pump(t)
	l.export(t, directory, "held-complete")
	repeated := l.export(t, directory, "repeated-read")
	if !proto.Equal(repeated.Trial, stopped.Trial) || trial.Metadata() != original {
		t.Fatal("completion/read renewed stopped trial")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.server) != 9 || len(l.client) != 9 {
		t.Fatal("missing/replayed actual complete resources", len(l.server), len(l.client))
	}
	seen := map[string]bool{}
	for _, r := range l.server {
		if seen[r.ID] {
			t.Fatal("real request replay", r.ID)
		}
		seen[r.ID] = true
		found := false
		for _, c := range l.client {
			if reflect.DeepEqual(r, c) {
				found = true
			}
		}
		if !found {
			t.Fatal("server/client full body mismatch", r)
		}
	}
	if directory != "" {
		// Diagnostic scalars only. Sealed Flow/Trial/NativeChain custody must
		// never be serialized or reconstructed from this proof.
		traces := make([]map[string]any, 0, len(l.traces))
		for _, f := range l.traces {
			traces = append(traces, map[string]any{"kind": f.Kind, "attempt_id": f.AttemptID, "candidate_identity": f.CandidateIdentity,
				"requested_address": f.RequestedAddress, "adapter_chain": f.AdapterChain, "windows": f.Windows, "selection": f.Selection,
				"upload_bytes": f.UploadBytes, "download_bytes": f.DownloadBytes, "target": f.Query.Target.Identity,
				"rule_fingerprint": f.Query.RuleFingerprint, "binding_ordinal": f.Query.BindingOrdinal, "original_adapter": f.Query.OriginalAdapter})
		}
		data, err := json.MarshalIndent(map[string]any{"direction": direction, "original_trial": original, "server_receipts": l.server,
			"client_receipts": l.client, "actual_private_outcome_traces": traces, "schema_fingerprint": pb.SchemaFingerprint,
			"proof_scope": "actual isolated namespace current exact-rule independently authorized sockets/full bodies; no Android/causal-gain/repeated-review claim"}, "", "  ")
		if err != nil || os.WriteFile(filepath.Join(directory, "source-and-body-proof.json"), data, 0600) != nil {
			t.Fatal("whole direction proof", err)
		}
	}
}
