package mihomo

import (
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

func TestObservedOriginalTCPActualSettlementCustodyAndSourceABA(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	yaml := scopedSOCKSYAML(t, socks)
	yaml = strings.Replace(yaml, "proxies: [local-proxy, DIRECT]", "proxies: [healthy-alt, local-proxy]", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml, map[string]string{"Inner": "healthy-alt"})
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	source := ruleauthority.Read()
	body, m, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		t.Fatal("original ordinary business changed", err, socks.tcpConnects.Load(), socks.httpRequests.Load())
	}
	operations.Lock()
	var observed *nativeObservedTargetMatch
	for _, row := range nativeObservedTargetMatches {
		if row.owner == currentRouteAuthorityOwner.Load() && row.target.Identity.Value == "scope.example" {
			observed = row
		}
	}
	attempt, ok := nativeObservedTargetSettlementLocked(observed)
	operations.Unlock()
	if !ok || attempt == nil {
		t.Fatal("real ordinary TCP returned no joined opaque settlement")
	}
	facts := attempt.Facts()
	chain := attempt.NativeChainMetadata()
	if !attempt.NativeChainCurrent() || strings.Join(chain.AdapterChain, "/") != "healthy-alt/Inner/Review" || len(chain.Generations) != 2 {
		t.Fatal("actual wrapper traversal did not retain full original chain", chain)
	}
	for _, edge := range chain.Generations {
		if edge.Generation == 0 || edge.ObjectIdentity == "" || edge.ChildIdentity == "" {
			t.Fatal("original actual traversal edge lost monotonic generation")
		}
	}
	if facts.ObservationReference != observed.native.Facts().Reference || facts.AttemptReference == "" || facts.DialOutcome != "returned_connection" ||
		!facts.ReturnedConnection || facts.AdapterError || facts.StartedAtUnixMS < observed.seen.UnixMilli() || facts.SettledAtUnixMS < facts.StartedAtUnixMS ||
		facts.OriginalDestinationIP != "198.51.100.10" || facts.DestinationIP != "198.51.100.10" || facts.DestinationAddressBasis != "actual_adapter_target_metadata" ||
		strings.Join(facts.AdapterChain, "/") != "healthy-alt/Inner/Review" || ruleauthority.Read() != source {
		t.Fatal("ordinary opaque settlement facts/source incorrect", facts)
	}
	if _, err := json.Marshal(attempt); err == nil {
		t.Fatal("serialized observation minted attempt authority")
	}
	if (&tunnel.RouteObservedTCPAttempt{}).NativeCurrent() || (&tunnel.RouteObservedTargetMatch{}).NativeCurrent() {
		t.Fatal("literal native observation minted source custody")
	}
	// Read the same original receipt without changing its time or identity.
	for i := 0; i < 4; i++ {
		if observed.native.SettledTCPAttempt() != attempt || !attempt.NativeCurrent() || attempt.Facts().AttemptReference != facts.AttemptReference || attempt.Facts().SettledAtUnixMS != facts.SettledAtUnixMS {
			t.Fatal("ordinary read renewed original settlement")
		}
	}
	// The normally confirmed Core lease prepares only from this actual opaque
	// occurrence. Public metadata/JSON never supplies replacement UID/rule facts.
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48901)
	session, err := PrepareScopedEnhancementExecution(t.Context(), lease, planning)
	if err != nil {
		t.Fatal("real observed preparation prerequisites", err)
	}
	rows, err := session.native.inspection.Page(0, session.native.inspection.Len())
	if err != nil {
		t.Fatal(err)
	}
	rootID := ""
	for _, row := range rows {
		if row.Name == "Review" {
			rootID = row.ObjectID
		}
	}
	prepared, err := observed.native.PrepareScopedExecution(t.Context(), session, session.native.inspection, tunnel.RouteScopedExecutionRequest{RootObjectID: rootID, Network: C.TCP, AddressFamily: "any"})
	if err != nil || prepared == nil || !prepared.NativeCurrent() {
		t.Fatal("actual ordinary observed-backed branch preparation", err)
	}
	f.inner.ForceSet("local-proxy")
	f.inner.ForceSet("healthy-alt")
	if attempt.NativeCurrent() || attempt.NativeSourceCurrent() {
		t.Fatal("source ABA restored original ordinary attempt")
	}
}

func TestObservedOriginalTCPAdapterReturnDoesNotAttestBodyCompletion(t *testing.T) {
	started, resume := make(chan struct{}, 1), make(chan struct{})
	socks := newScopedSOCKSFixtureWithBodyGate(t, 0, started, resume)
	yaml := scopedSOCKSYAML(t, socks)
	yaml = strings.Replace(yaml, "proxies: [local-proxy, DIRECT]", "proxies: [healthy-alt, local-proxy]", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml, map[string]string{"Inner": "healthy-alt"})
	_ = scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	type result struct {
		body []byte
		err  error
	}
	done := make(chan result, 1)
	go func() { body, _, err := scopedTCPExchange(t, "scope.example"); done <- result{body, err} }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(resume)
		t.Fatal("ordinary real body did not start")
	}
	operations.Lock()
	var attempt *tunnel.RouteObservedTCPAttempt
	for _, row := range nativeObservedTargetMatches {
		if row.owner == currentRouteAuthorityOwner.Load() && row.target.Identity.Value == "scope.example" {
			attempt, _ = nativeObservedTargetSettlementLocked(row)
		}
	}
	operations.Unlock()
	if attempt == nil || attempt.Facts().DialOutcome != "returned_connection" {
		close(resume)
		t.Fatal("adapter return waited on or fabricated business completion")
	}
	select {
	case <-done:
		close(resume)
		t.Fatal("gated business completed before release")
	default:
	}
	close(resume)
	completed := <-done
	if completed.err != nil || sha256.Sum256(completed.body) != sha256.Sum256(socks.body) || socks.httpRequests.Load() != 1 {
		t.Fatal("settlement hook changed ordinary established body", completed.err)
	}
}
