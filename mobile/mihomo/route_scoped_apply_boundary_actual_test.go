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
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// This exercises the real selector -> apply boundary with a normally confirmed
// Core learner and actual Native actors. The operations lock is an explicitly
// induced negative condition, not a claimed explanation of any device failure.
// No Current result, ticket, match occurrence or opaque authority is fabricated.
func TestScopedApplyActualTicketBoundaryContentionKeepsOriginalWithoutRetirement(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61191)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil || learner == nil {
		t.Fatal("genuine Core learner unavailable", err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal("genuine Native collection unavailable", err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
		t.Fatal("genuine collection installation failed", err)
	}
	set := installedScopedEnhancements.Load()
	if set == nil || len(set.sessions) != 1 {
		t.Fatal("expected one actually installed scoped session")
	}
	session := set.sessions[0]
	source := ruleauthority.Read()
	selected := make(chan tunnel.RouteResolutionSelection, 1)
	releaseSelector := make(chan struct{})
	selectionResult := make(chan tunnel.RouteSelectionDiagnosticResult, 1)
	tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		result := selectInstalledRoutePlan(r)
		selected <- result
		<-releaseSelector
		return result
	})
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(result tunnel.RouteSelectionDiagnosticResult) {
		if result.EventKind == "selection_return" {
			selectionResult <- result
		}
	})
	t.Cleanup(restore)
	finished := make(chan struct{})
	var body []byte
	var exchangeErr error
	var metadataScoped bool
	go func() {
		value, m, exchangeError := scopedApplyBoundaryExchange()
		body, exchangeErr, metadataScoped = value, exchangeError, m.RouteScopedExecution != nil
		close(finished)
	}()
	var returned tunnel.RouteResolutionSelection
	select {
	case returned = <-selected:
	case <-time.After(2 * time.Second):
		close(releaseSelector)
		t.Fatal("actual selector did not reach its return boundary")
	}
	if returned.ScopedExecution == nil || returned.DiagnosticReason != "confirmed_scoped_native_rank" {
		close(releaseSelector)
		t.Fatal("negative boundary did not retain a genuinely qualified selection", returned.DiagnosticReason, returned.DiagnosticStage)
	}
	operations.Lock()
	close(releaseSelector)
	var result tunnel.RouteSelectionDiagnosticResult
	select {
	case result = <-selectionResult:
		operations.Unlock()
	case <-time.After(2 * time.Second):
		operations.Unlock()
		t.Fatal("original bounded apply did not return while operations was held")
	}
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("ordinary baseline exchange did not finish")
	}
	if result.Reason != "scoped_selection_declined" || !result.SelectorScoped || result.MetadataScoped || !result.OriginalRetained ||
		result.PlanReason != "confirmed_scoped_native_rank" || result.RankBasis != "original_rule_preferred" ||
		result.ApplyStage != "scoped_apply_primary_execution" ||
		metadataScoped || exchangeErr == nil || len(body) != 0 || socks.tcpConnects.Load() != 0 || session.retired.Load() {
		t.Fatal("actual apply boundary was not failclosed/nonretiring", result, exchangeErr, len(body), socks.tcpConnects.Load(), session.retired.Load())
	}
	// A new legitimate occurrence remains possible after the original transient
	// fence disappears. This is not an apply retry, capability resurrection,
	// stale occurrence replay, TTL extension or baseline business-data replay.
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	if !session.Current() || !learner.Current() || ruleauthority.Read() != source {
		t.Fatal("boundary contention retired or changed genuine retained source")
	}
	body, m, err := scopedTCPExchange(t, "scope.example")
	if err != nil || m.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 {
		t.Fatal("independent new occurrence did not use the actual authorized fallback and complete body", err, len(body), socks.tcpConnects.Load())
	}
	select {
	case applied := <-selectionResult:
		if applied.ApplyStage != "scoped_apply_applied" || applied.Reason != "scoped_single_primary_selected" || !applied.MetadataScoped {
			t.Fatal("actual independent positive apply stage missing", applied)
		}
	default:
		t.Fatal("independent actual positive selection diagnostic missing")
	}
	if ruleauthority.Read() != source || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("apply test mutated original YAML/manual selection/source")
	}
}

// Only transport work runs in the worker; assertions and fatal exits belong to
// the test goroutine, so a failed fixture cannot silently strand its channels.
func scopedApplyBoundaryExchange() ([]byte, *C.Metadata, error) {
	client, ingress := net.Pipe()
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: "scope.example",
		DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32101}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, metadata); close(done) }()
	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	_, writeErr := fmt.Fprint(client, "GET /fixture HTTP/1.1\r\nHost: scope.example\r\nConnection: close\r\n\r\n")
	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	var body []byte
	if err == nil {
		body, err = io.ReadAll(io.LimitReader(response.Body, 200000))
		_ = response.Body.Close()
		if response.StatusCode != 200 {
			err = fmt.Errorf("controlled origin returned status %d", response.StatusCode)
		}
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		return body, metadata, fmt.Errorf("actual native baseline ingress did not settle")
	}
	if err == nil {
		err = writeErr
	}
	return body, metadata, err
}
