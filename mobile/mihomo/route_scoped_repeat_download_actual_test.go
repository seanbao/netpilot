package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// This is a host TCP/HTTP/SOCKS reproduction boundary, not Android DNS, TLS,
// SNI or HTTP CONNECT proof. Both pre-resolved names have the same destination
// IP. The normally confirmed rule covers only main; other uses its plain
// original proxy. Each phase sends one business request without recapture,
// retry, renewed authority or a fabricated selection/observation outcome.
func TestScopedRepeatDownloadActualColdOtherThenBaselineTerminal(t *testing.T) {
	drainScopedTCPQueueForTest()
	proxy, alternate := newScopedSOCKSFixture(t), newScopedSOCKSFixture(t)
	proxy.mu.Lock()
	proxy.bodyChunkSize = (len(proxy.body) + 2) / 3
	proxy.bodyChunkInterval = 3 * time.Second
	proxy.allowedTCP = map[string]bool{"other.example:80": true}
	proxy.mu.Unlock()
	const otherBody = "ungranted target complete\n"
	originalHandler := proxy.origin.Config.Handler
	proxy.origin.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "other.example" {
			originalHandler.ServeHTTP(w, r)
			return
		}
		proxy.httpRequests.Add(1)
		w.Header().Set("Content-Length", fmt.Sprint(len(otherBody)))
		w.Header().Set("Connection", "close")
		_, _ = io.WriteString(w, otherBody)
	})
	_, proxyPort, _ := net.SplitHostPort(proxy.listener.Addr().String())
	_, alternatePort, _ := net.SplitHostPort(alternate.listener.Addr().String())
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: %s, udp: true}
  - {name: healthy-alt, type: socks5, server: 127.0.0.1, port: %s, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy, DIRECT]}
  - {name: Review, type: select, proxies: [Inner, healthy-alt, DIRECT]}
rules:
  - DOMAIN,scope.example,Review
  - DOMAIN,other.example,local-proxy
  - MATCH,REJECT
`, proxyPort, alternatePort)
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	_ = scopedMigrationBuildCatalog(t, f)
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	ordinal := uint32(0)
	_, learner := scopedMigrationInstall(t, f, planning, &ordinal, 63201)
	set := installedScopedEnhancements.Load()
	if set == nil || len(set.sessions) != 1 {
		t.Fatal("one actual rule-scoped execution required")
	}
	session, source := set.sessions[0], ruleauthority.Read()
	native := session.native
	grantsBefore, err := f.service.ReadEnhancementGrants(context.Background(), f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}

	// The existing observer copies only detached scalars to a bounded channel.
	// In particular it never calls Current, claims a row, performs IO, or locks
	// the native execution/flow registry while the original business runs.
	diagnostics := make(chan tunnel.RouteSelectionDiagnosticResult, 256)
	var dropped atomic.Uint32
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		select {
		case diagnostics <- row:
		default:
			dropped.Add(1)
		}
	})
	var observed []tunnel.RouteSelectionDiagnosticResult
	collect := func() {
		for len(diagnostics) != 0 {
			observed = append(observed, <-diagnostics)
		}
	}
	defer func() {
		restore()
		collect()
		for _, row := range observed {
			t.Logf("original sequence diagnostic: %+v", row)
		}
		if dropped.Load() != 0 {
			t.Errorf("original bounded diagnostics dropped %d rows", dropped.Load())
		}
	}()
	assertOriginal := func(label string) {
		t.Helper()
		if installedScopedEnhancements.Load() != set || currentRouteNativeInspection != native || session.retired.Load() ||
			ruleauthority.Read() != source || !time.Now().Before(session.deadline) || !time.Now().Before(native.deadline) ||
			f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
			t.Fatalf("%s changed/expired the original source; never a positive terminal result", label)
		}
	}
	readMain := func(label string) (appservice.RuntimeEnhancementTargetCacheEntry, string) {
		t.Helper()
		read, readErr := f.service.ReadRuntimeEnhancementTargetCache(context.Background(), appservice.RuntimeEnhancementTargetCacheRequest{
			ProfileID: f.profile.ID, NowUnixMS: time.Now().UnixMilli(),
		})
		if readErr != nil || read.CacheRevision == "" || len(read.Entries) != 1 || read.Entries[0].Target.Value != "scope.example" || read.Entries[0].Transfer == nil {
			t.Fatalf("%s missing the sole actual main cache entry: err=%v entries=%d", label, readErr, len(read.Entries))
		}
		entry := read.Entries[0]
		current := entry.Transfer.Current
		if current == nil || current.SourceCurrent == nil || !*current.SourceCurrent || current.PermissionCurrent == nil || !*current.PermissionCurrent ||
			current.ReceiptCustodyCurrent == nil || !*current.ReceiptCustodyCurrent {
			t.Fatalf("%s current source/permission/custody is unknown or false", label)
		}
		// Public evidence timestamps are projected at read time. The producer's
		// revision hashes the entire stored cache, including retained times.
		return entry, read.CacheRevision
	}
	var firstAttempt string
	main := func(label string, sourcePort uint16, wantSamples uint32) string {
		t.Helper()
		started := time.Now().UnixNano()
		body, metadata, exchangeErr := scopedRepeatDownloadExchange(t, "scope.example", sourcePort)
		finished := time.Now().UnixNano()
		collect()
		if exchangeErr != nil || sha256.Sum256(body) != sha256.Sum256(proxy.body) {
			t.Fatalf("%s original HTTP body/EOF failed: err=%v bytes=%d", label, exchangeErr, len(body))
		}
		if metadata.RouteScopedExecution == nil {
			t.Fatalf("%s complete body but scoped selection was not applied; inspect this source port's selection_return", label)
		}
		var selections, admittedNative, admittedCore int
		for _, row := range observed {
			if row.SourcePort != sourcePort {
				continue
			}
			if row.Source != session.facts.Source || row.RuleIndex != 0 || row.DestinationPort != 80 {
				t.Fatalf("%s diagnostic does not join its exact original exchange: %+v", label, row)
			}
			// Selection returns have measured clocks. Other diagnostic events
			// may deliberately retain a zero pair instead of sampling time.
			if row.EventKind == "selection_return" || row.StartedUnixNS != 0 || row.FinishedUnixNS != 0 {
				if row.StartedUnixNS < started || row.FinishedUnixNS < row.StartedUnixNS || row.FinishedUnixNS > finished {
					t.Fatalf("%s measured diagnostic is outside its original exchange: %+v", label, row)
				}
			}
			switch {
			case row.EventKind == "selection_return":
				selections++
				if !row.MetadataScoped || !row.SelectorScoped || row.OriginalRetained || row.Reason != "scoped_single_primary_selected" || row.ApplyStage != "scoped_apply_applied" {
					t.Fatalf("%s scoped apply declined: %+v", label, row)
				}
			case row.OutcomeStage == "native_flow_admitted":
				admittedNative++
			case row.OutcomeStage == "mobile_core_flow_admitted":
				admittedCore++
			}
		}
		if selections != 1 || admittedNative != 1 || admittedCore != 1 {
			t.Fatalf("%s missing original admission: selection=%d native=%d core=%d", label, selections, admittedNative, admittedCore)
		}
		rows := DrainScopedEnhancementTCPOutcomes(MaxScopedEnhancementTCPOutcomeDrain)
		var terminal appservice.RuntimeEnhancementTargetOutcome
		terminalCount := 0
		for _, row := range rows {
			facts := row.Facts()
			if facts.Query.Target.Identity.Value != "scope.example" || facts.Query.RuleFingerprint != metadata.RouteRuleFingerprint {
				t.Fatalf("%s drained another target/rule outcome", label)
			}
			if facts.Kind == "transport_closed" {
				terminal, terminalCount = facts, terminalCount+1
			}
		}
		if terminalCount != 1 || terminal.Flow == nil || terminal.NativeChain == nil || terminal.AttemptID == "" || terminal.AttemptID == firstAttempt ||
			terminal.UploadBytes == 0 || terminal.DownloadBytes < uint64(len(body)) {
			t.Fatalf("%s admitted full body lacks its distinct native terminal custody: terminals=%d rows=%d", label, terminalCount, len(rows))
		}
		result, ingestErr := learner.Ingest(context.Background(), rows)
		if ingestErr != nil || result.Accepted != len(rows) || result.Ignored != 0 || !terminal.Flow.TerminalSettled() {
			t.Fatalf("%s native terminal lacks durable Core ACK: result=%+v err=%v", label, result, ingestErr)
		}
		entry, cacheRevision := readMain(label)
		closed := 0
		for _, adoption := range entry.Transfer.Adoptions {
			if adoption.Stage == "transport_closed" {
				closed++
			}
		}
		if closed != int(wantSamples) || len(entry.Transfer.Paths) != 1 || entry.Transfer.Paths[0].SampleCount != wantSamples || entry.Transfer.Trial != nil {
			t.Fatalf("%s durable page lost/borrowed a completed baseline: closed=%d paths=%+v", label, closed, entry.Transfer.Paths)
		}
		if firstAttempt == "" {
			firstAttempt = terminal.AttemptID
		}
		assertOriginal(label)
		return cacheRevision
	}
	beforeOtherRevision := main("cold", 33301, 1)
	body, metadata, err := scopedRepeatDownloadExchange(t, "other.example", 33302)
	if err != nil || string(body) != otherBody || metadata.RouteScopedExecution != nil || len(DrainScopedEnhancementTCPOutcomes(MaxScopedEnhancementTCPOutcomeDrain)) != 0 {
		t.Fatalf("other did not complete exactly once on its ungranted original proxy: err=%v bytes=%d scoped=%t", err, len(body), metadata.RouteScopedExecution != nil)
	}
	collect()
	otherSelections := 0
	for _, row := range observed {
		if row.SourcePort == 33302 && row.EventKind == "selection_return" {
			otherSelections++
			if row.MetadataScoped || row.SelectorScoped || !row.OriginalRetained || row.RuleIndex != 1 || row.Source != session.facts.Source {
				t.Fatalf("ungranted other changed its ordinary original rule: %+v", row)
			}
		}
	}
	_, afterOtherRevision := readMain("after other")
	if otherSelections != 1 || beforeOtherRevision != afterOtherRevision {
		t.Fatalf("one ungranted other request changed main's stored cache or source: other_selections=%d before_cache_revision=%s after_cache_revision=%s",
			otherSelections, beforeOtherRevision, afterOtherRevision)
	}
	assertOriginal("after other")
	_ = main("baseline1", 33303, 2)
	grantsAfter, err := f.service.ReadEnhancementGrants(context.Background(), f.profile.ID)
	// Genuine cache persistence advances Core's generation. Consent metadata
	// and its exact collection/slot CAS revisions must remain unchanged.
	if err != nil || grantsBefore.SourceStateVersion.Lineage != grantsAfter.SourceStateVersion.Lineage ||
		grantsAfter.SourceStateVersion.Generation < grantsBefore.SourceStateVersion.Generation ||
		grantsBefore.ProfileID != grantsAfter.ProfileID || grantsBefore.ConfigurationRevision != grantsAfter.ConfigurationRevision ||
		grantsBefore.CollectionRevision != grantsAfter.CollectionRevision || !reflect.DeepEqual(grantsBefore.Slots, grantsAfter.Slots) ||
		!reflect.DeepEqual(grantsBefore.SlotRevisions, grantsAfter.SlotRevisions) || proxy.tcpConnects.Load() != 3 || proxy.httpRequests.Load() != 3 ||
		alternate.tcpConnects.Load() != 0 || alternate.httpRequests.Load() != 0 {
		t.Fatal("sequence changed permission, replayed a business request or dialed an unplanned candidate", err)
	}
}

func scopedRepeatDownloadExchange(t *testing.T, host string, sourcePort uint16) ([]byte, *C.Metadata, error) {
	t.Helper()
	client, ingress := net.Pipe()
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: host,
		DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: sourcePort}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, metadata); close(done) }()
	_ = client.SetDeadline(time.Now().Add(12 * time.Second))
	_, writeErr := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host)
	reader := bufio.NewReader(client)
	response, err := http.ReadResponse(reader, nil)
	var body []byte
	if err == nil {
		body, err = io.ReadAll(io.LimitReader(response.Body, 2<<20))
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			err = fmt.Errorf("HTTP status %d", response.StatusCode)
		}
		if err == nil {
			if _, eofErr := reader.ReadByte(); eofErr != io.EOF {
				err = fmt.Errorf("original HTTP transport did not reach EOF: %v", eofErr)
			}
		}
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("one original ingress did not terminate")
	}
	if err == nil {
		err = writeErr
	}
	return body, metadata, err
}
