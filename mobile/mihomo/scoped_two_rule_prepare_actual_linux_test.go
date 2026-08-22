//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Reproduce the a068 permission/ordering shape, not its public TLS result:
// independently Confirm A and B DOMAIN/node->DIRECT scopes, install their one
// complete cohort, then A cold/warm and B cold/warm. Public-unicast addresses
// exist only inside this new user/network namespace. No host route, real DNS,
// selector, YAML, permission guard, ticket or outcome is patched to pass.
func TestScopedTwoRulePrepareActualNodeToDirectSequentialColdWarm(t *testing.T) {
	const childKey = "NETPILOT_TWO_RULE_PREPARE_CHILD"
	const parentKey = "NETPILOT_TWO_RULE_PREPARE_PARENT_NS"
	if os.Getenv(childKey) == "1" {
		current, err := os.Readlink("/proc/self/ns/net")
		if err != nil || os.Getenv(parentKey) == "" || current == os.Getenv(parentKey) {
			t.Fatal("actual isolated child network namespace required", err)
		}
		runScopedTwoRulePrepareActual(t)
		return
	}
	parent, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 8.8.8.8/32 dev lo
exec "$@"`, "two-rule-prepare-actual", executable, "-test.run=^TestScopedTwoRulePrepareActualNodeToDirectSequentialColdWarm$", "-test.v", "-test.timeout=60s")
	cmd.Env = append(os.Environ(), childKey+"=1", parentKey+"="+parent)
	output, err := cmd.CombinedOutput()
	t.Logf("isolated actual two-rule child:\n%s", output)
	if err != nil {
		t.Fatal("actual isolated two-rule child failed", err)
	}
}

func runScopedTwoRulePrepareActual(t *testing.T) {
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		t.Fatal("isolated child must expose only loopback", err)
	}
	drainScopedTCPQueueForTest()
	hosts := [2]string{"prepare-a.example", "prepare-b.example"}
	body := []byte("actual two independent DOMAIN grants complete body\n")
	var proxyCounts, originCounts [2]atomic.Int64
	hostIndex := func(host string) int {
		for i, allowed := range hosts {
			if host == allowed {
				return i
			}
		}
		return -1
	}
	dnsPacket, err := net.ListenPacket("udp4", "8.8.8.8:53")
	if err != nil {
		t.Fatal("actual isolated DNS bind", err)
	}
	dnsServer := &D.Server{PacketConn: dnsPacket, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		r := new(D.Msg)
		r.SetReply(q)
		for _, question := range q.Question {
			if question.Qtype == D.TypeA && hostIndex(strings.TrimSuffix(question.Name, ".")) >= 0 {
				r.Answer = append(r.Answer, &D.A{Hdr: D.RR_Header{Name: question.Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("8.8.8.8")})
			}
		}
		_ = w.WriteMsg(r)
	})}
	go func() { _ = dnsServer.ActivateAndServe() }()
	t.Cleanup(func() { _ = dnsServer.Shutdown() })
	originListener, err := net.Listen("tcp4", "8.8.8.8:0")
	if err != nil {
		t.Fatal("actual isolated public-unicast origin", err)
	}
	port := uint16(originListener.Addr().(*net.TCPAddr).Port)
	origin := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := hostIndex(r.Host)
		if r.Method != http.MethodGet || r.URL.Path != "/fixture" || index < 0 {
			http.Error(w, "undeclared business", http.StatusBadRequest)
			return
		}
		originCounts[index].Add(1)
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.Header().Set("Connection", "close")
		_, _ = w.Write(body)
	})}
	go func() { _ = origin.Serve(originListener) }()
	t.Cleanup(func() { _ = origin.Close() })
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, requestedPort, splitErr := net.SplitHostPort(r.Host)
		index := hostIndex(name)
		if r.Method != http.MethodConnect || splitErr != nil || index < 0 || requestedPort != fmt.Sprint(port) {
			http.Error(w, "undeclared CONNECT", http.StatusForbidden)
			return
		}
		proxyCounts[index].Add(1)
		w.Header().Set("Content-Length", "0")
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)
	address := netip.MustParseAddrPort(proxy.Listener.Addr().String())
	yaml := fmt.Sprintf(`mode: rule
dns:
  enable: true
  nameserver: [udp://8.8.8.8:53]
  default-nameserver: [8.8.8.8]
proxies:
  - {name: local-proxy, type: http, server: '%s', port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy]}
  - {name: Review, type: select, proxies: [Inner]}
rules:
  - DOMAIN,%s,local-proxy
  - DOMAIN,%s,local-proxy
  - MATCH,REJECT
`, address.Addr(), address.Port(), hosts[0], hosts[1])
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
		for _, p := range parsed.Proxies {
			_ = p.Close()
		}
	})
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	yes, no := true, false
	permissions := appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &no, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &no}
	for i := range hosts {
		config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		review, err := f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{ProfileID: f.profile.ID,
			ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
			BindingOrdinal: uint32(i), Permissions: permissions})
		if err != nil {
			t.Fatal("independent ordinary DOMAIN rule review", i, err)
		}
		_ = scopedEnhancementIssue(t, f, review, 61301+uint64(i))
	}
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(t.Context(), core)
	if err != nil {
		t.Fatal(err)
	}
	collection, err := PrepareScopedEnhancementExecutionCollection(t.Context(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil || collection == nil || collection.Len() != 2 {
		t.Fatal("complete two-confirmed-rule cohort", err)
	}
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), collection, nil); err != nil {
		t.Fatal(err)
	}
	set := installedScopedEnhancements.Load()
	if set == nil || len(set.sessions) != 2 {
		t.Fatal("both independently authorized native sessions required")
	}
	bindings := [2]appservice.RuntimeEnhancementBinding{set.sessions[0].lease.Binding(), set.sessions[1].lease.Binding()}
	if bindings[0].RecordID == bindings[1].RecordID || bindings[0].ScopeSHA256 == bindings[1].ScopeSHA256 {
		t.Fatal("two DOMAIN rules borrowed the same actual authority")
	}
	initial, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile.ID, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(initial.Entries) != 0 {
		t.Fatal("review/Confirm/installation itself manufactured target learning", err)
	}
	deadline := collection.ValidUntilUnixMS()
	source, dropped := ruleauthority.Read(), scopedTCPOutcomeQueue.dropped.Load()
	results := make(chan tunnel.RouteSelectionDiagnosticResult, 8)
	var diagnosticsDropped atomic.Int64
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if row.EventKind == "selection_return" {
			select {
			case results <- row:
			default:
				diagnosticsDropped.Add(1)
			}
		}
	})
	t.Cleanup(restore)
	unchanged := func() {
		t.Helper()
		if installedScopedEnhancements.Load() != set || !collection.Current() || collection.ValidUntilUnixMS() != deadline || ruleauthority.Read() != source ||
			f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" || scopedTCPOutcomeQueue.dropped.Load() != dropped || diagnosticsDropped.Load() != 0 {
			t.Fatal("request changed cohort/source/manual choice/deadline or lost observations")
		}
		for i, session := range set.sessions {
			if !reflect.DeepEqual(session.lease.Binding(), bindings[i]) {
				t.Fatal("another target renewed original immutable authority", i)
			}
		}
	}
	read := func(target appservice.RuntimeEnhancementTargetQuery) appservice.RuntimeEnhancementTargetCacheEntry {
		t.Helper()
		page, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile.ID, Target: &target.Target.Identity, NowUnixMS: time.Now().UnixMilli()})
		if err != nil || len(page.Entries) != 1 || page.Entries[0].Source.RuleFingerprint != target.RuleFingerprint ||
			page.Entries[0].Source.BindingOrdinal != target.BindingOrdinal || page.Entries[0].Source.OriginalAdapter != "local-proxy" || page.Entries[0].Transfer == nil {
			t.Fatal("exact independently owned target read/sidecar missing", err)
		}
		return page.Entries[0]
	}
	var learned [2]appservice.RuntimeEnhancementTargetCacheEntry
	var queries [2]appservice.RuntimeEnhancementTargetQuery
	for index, host := range hosts {
		if index == 1 {
			page, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile.ID, NowUnixMS: time.Now().UnixMilli()})
			if err != nil || len(page.Entries) != 1 || page.Entries[0].Target.Value != hosts[0] {
				t.Fatal("A learning leaked into B before B's first actual request", err)
			}
		}
		var cold appservice.RuntimeEnhancementTargetOutcome
		for phase := 0; phase < 2; phase++ {
			unchanged()
			got, metadata, err := scopedHTTP502DirectExchange(host, port)
			select {
			case row := <-results:
				if strings.HasPrefix(row.PlanStage, "scoped_target_prepare_") || !row.SelectorScoped || !row.MetadataScoped || row.ApplyStage != "scoped_apply_applied" || row.RuleIndex != uint32(index) {
					t.Fatalf("host=%s phase=%d original prepare/apply declined: %+v", host, phase, row)
				}
			default:
				t.Fatal("actual selection return missing", host, phase)
			}
			if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(got) != sha256.Sum256(body) || proxyCounts[index].Load() != 1 || originCounts[index].Load() != int64(phase+1) {
				t.Fatal("one cold proxy502 then exact-once DIRECT body; warm has zero new proxy calls", host, phase, err, len(got), proxyCounts[index].Load(), originCounts[index].Load())
			}
			rows := DrainScopedEnhancementTCPOutcomes(64)
			var rejected appservice.RuntimeEnhancementTargetOutcome
			var terminal appservice.RuntimeEnhancementTargetOutcome
			errors, terminals := 0, 0
			for _, witness := range rows {
				facts := witness.Facts()
				if facts.Query.Target.Identity.Value != host || facts.Query.BindingOrdinal != uint32(index) || facts.Query.OriginalAdapter != "local-proxy" {
					t.Fatal("actual ordinary socket borrowed another target/rule", host, facts.Query)
				}
				if facts.Kind == "adapter_error" {
					errors++
					rejected = facts
				}
				if facts.Kind == "transport_closed" {
					terminals++
					terminal = facts
				}
			}
			if terminals != 1 || terminal.Flow == nil || terminal.Selection == nil || terminal.UploadBytes == 0 || terminal.DownloadBytes < uint64(len(body)) || !containsHTTP502DirectChain(terminal.AdapterChain, "DIRECT") {
				t.Fatal("actual complete terminal/actor/byte custody required", host, phase, terminals)
			}
			if phase == 0 {
				if errors != 1 || rejected.ErrorKind != "proxy_connect_rejected" || rejected.Flow != nil || rejected.UploadBytes != 0 || rejected.DownloadBytes != 0 ||
					rejected.Selection == nil || rejected.Selection.RankBasis != "original_rule_preferred" || rejected.Selection.ActualAttemptLane != "rank_selected" ||
					terminal.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" || terminal.CandidateIdentity == rejected.CandidateIdentity || terminal.Selection.SelectedCandidateIdentity != rejected.CandidateIdentity {
					t.Fatal("cold original rejection/fallback actor mismatched", host)
				}
				cold = terminal
			} else if errors != 0 || terminal.AttemptID == cold.AttemptID || terminal.CandidateIdentity != cold.CandidateIdentity || terminal.Selection.ActualAttemptLane != "rank_selected" ||
				terminal.Selection.SelectedCandidateIdentity != terminal.CandidateIdentity || terminal.Selection.RankBasis == "original_rule_preferred" || terminal.Selection.TrialIdentitySHA256 != "" || terminal.Selection.ComparisonIdentitySHA256 != "" {
				t.Fatal("warm new actual terminal did not use own learned DIRECT", host)
			}
			result, err := learner.Ingest(t.Context(), rows)
			if err != nil || result.Accepted != len(rows) || result.Ignored != 0 || !terminal.Flow.TerminalSettled() {
				t.Fatal("actual exact failure ACK/terminal durable ingest", host, phase, result, err)
			}
			for _, witness := range rows {
				if native, ok := witness.(*ScopedEnhancementTCPOutcome); !ok || native.TargetObservationPending() {
					t.Fatal("original outcome remained pending after complete ACK", host, phase)
				}
			}
			queries[index] = terminal.Query
			entry := read(terminal.Query)
			bound := false
			for _, binding := range bindings {
				if entry.RecordID == binding.RecordID && entry.Source.RecordSHA256 == binding.RecordSHA256 && entry.Source.ScopeSHA256 == binding.ScopeSHA256 {
					bound = true
				}
			}
			if !bound {
				t.Fatal("real target read lost both confirmed record/scope identities", host)
			}
			foundTerminal, foundError := 0, 0
			for _, adoption := range entry.Transfer.Adoptions {
				if adoption.AttemptID == terminal.AttemptID && adoption.Stage == "transport_closed" {
					foundTerminal++
				}
				if adoption.AttemptID == rejected.AttemptID && adoption.Stage == "adapter_error" {
					foundError++
				}
			}
			if foundTerminal != 1 || phase == 0 && foundError != 1 {
				t.Fatal("exact real terminal/error not retained by own target", host, phase)
			}
			learned[index] = entry
			t.Logf("host=%s phase=%d actual prepare applied, full_body=%d proxy_total=%d origin_total=%d ACKs=%d deadline=%d", host, phase, len(got), proxyCounts[index].Load(), originCounts[index].Load(), result.Accepted, deadline)
		}
	}
	if learned[0].RecordID == learned[1].RecordID || learned[0].Source.ScopeSHA256 == learned[1].Source.ScopeSHA256 || learned[0].Source.RuleFingerprint == learned[1].Source.RuleFingerprint || learned[0].Target == learned[1].Target {
		t.Fatal("independently observed A/B evidence used shared target authority")
	}
	afterA := read(queries[0])
	// Current.ObservedAt and Evidence.ObservedAt are this read's evaluation
	// clock: runtimeEnhancementTargetEvidenceAt calls ReduceTargetEvidence with
	// NowUnixMS (even with no events), and readScopedTransferCurrentMode copies
	// that same NowUnixMS. controlv1 exports the unchanged outer entry's original
	// ObservedAt, not Evidence.ObservedAt. Prove those two evaluation clocks are
	// coherent/monotonic/current, then normalize only them. Every original event,
	// outer observed time, summary, source, adoption and deadline remains exact.
	if learned[0].Transfer.Current == nil || afterA.Transfer.Current == nil ||
		learned[0].Evidence.ObservedAtUnixMS != learned[0].Transfer.Current.ObservedAtUnixMS ||
		afterA.Evidence.ObservedAtUnixMS != afterA.Transfer.Current.ObservedAtUnixMS ||
		learned[0].Evidence.ObservedAtUnixMS <= 0 || afterA.Evidence.ObservedAtUnixMS < learned[0].Evidence.ObservedAtUnixMS ||
		afterA.Evidence.ObservedAtUnixMS > time.Now().UnixMilli() {
		t.Fatal("actual independently fresh current evaluation absent")
	}
	afterA.Evidence.ObservedAtUnixMS = learned[0].Evidence.ObservedAtUnixMS
	copyTransfer := *afterA.Transfer
	copyCurrent := *copyTransfer.Current
	copyCurrent.ObservedAtUnixMS = learned[0].Transfer.Current.ObservedAtUnixMS
	copyTransfer.Current = &copyCurrent
	afterA.Transfer = &copyTransfer
	if !reflect.DeepEqual(learned[0], afterA) {
		t.Fatal("B cold/warm changed A learning/authority/deadlines", scopedTwoRulePrepareDifferences(reflect.ValueOf(learned[0]), reflect.ValueOf(afterA), "A"))
	}
	unchanged()
	if len(results) != 0 {
		t.Fatal("more than one selector return per original request")
	}
	t.Log("two independent public RULE grants; one unchanged installed cohort; actual A cold/warm then B cold/warm, exact failure ACKs, per-target durable terminals, unchanged A facts/source/deadlines; isolated Linux HTTP only, not public TLS/Android acceptance")
}

// Bounded structural diagnostics of this closed fixture only. Keep the exact
// oracle unchanged while distinguishing exported fact changes from hidden
// request-local read custody; no private device/archive inputs reach this test.
func scopedTwoRulePrepareDifferences(before, after reflect.Value, path string) []string {
	if reflect.DeepEqual(before.Interface(), after.Interface()) {
		return nil
	}
	var result []string
	var visit func(reflect.Value, reflect.Value, string)
	visit = func(a, b reflect.Value, name string) {
		if len(result) >= 24 {
			return
		}
		if a.CanInterface() && b.CanInterface() && reflect.DeepEqual(a.Interface(), b.Interface()) {
			return
		}
		if a.Type() != b.Type() {
			result = append(result, name+": different type")
			return
		}
		switch a.Kind() {
		case reflect.Pointer:
			if a.IsNil() || b.IsNil() {
				if a.IsNil() != b.IsNil() {
					result = append(result, fmt.Sprintf("%s: nil %v -> %v", name, a.IsNil(), b.IsNil()))
				}
				return
			}
			visit(a.Elem(), b.Elem(), name)
		case reflect.Struct:
			for i := 0; i < a.NumField(); i++ {
				visit(a.Field(i), b.Field(i), name+"."+a.Type().Field(i).Name)
			}
		case reflect.Slice:
			if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
				result = append(result, fmt.Sprintf("%s: length %d -> %d nil %v -> %v", name, a.Len(), b.Len(), a.IsNil(), b.IsNil()))
				return
			}
			for i := 0; i < a.Len(); i++ {
				visit(a.Index(i), b.Index(i), fmt.Sprintf("%s[%d]", name, i))
			}
		default:
			if a.CanInterface() && b.CanInterface() {
				oldValue, newValue := fmt.Sprint(a.Interface()), fmt.Sprint(b.Interface())
				if len(oldValue) > 100 {
					oldValue = oldValue[:100] + "..."
				}
				if len(newValue) > 100 {
					newValue = newValue[:100] + "..."
				}
				result = append(result, fmt.Sprintf("%s: %s -> %s", name, oldValue, newValue))
			} else {
				result = append(result, name+": unexported read facet")
			}
		}
	}
	visit(before, after, path)
	return result
}
