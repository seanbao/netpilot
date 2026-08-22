package mihomo

import (
	"crypto/sha256"
	"strings"
	"sync"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

func scopedReceiptExistingMatches() map[string]bool {
	operations.Lock()
	defer operations.Unlock()
	existing := make(map[string]bool, len(nativeObservedTargetMatches))
	for reference := range nativeObservedTargetMatches {
		existing[reference] = true
	}
	return existing
}

func scopedReceiptNewMatch(t *testing.T, existing map[string]bool) *nativeObservedTargetMatch {
	t.Helper()
	operations.Lock()
	defer operations.Unlock()
	var observed *nativeObservedTargetMatch
	for reference, row := range nativeObservedTargetMatches {
		if !existing[reference] && row.owner == currentRouteAuthorityOwner.Load() && row.target.Identity.Value == "scope.example" {
			if observed != nil {
				t.Fatal("one scoped business occurrence minted multiple observations")
			}
			observed = row
		}
	}
	if observed == nil {
		t.Fatal("real scoped native match was not observed")
	}
	return observed
}

func TestObservedScopedOriginalTCPReceiptPreparesFromRealParentActorBeforeBodyCompletion(t *testing.T) {
	started, resume := make(chan struct{}, 1), make(chan struct{})
	var releaseOnce sync.Once
	releaseBody := func() { releaseOnce.Do(func() { close(resume) }) }
	defer releaseBody()
	socks := newScopedSOCKSFixtureWithBodyGate(t, 0, started, resume)
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "proxies: [local-proxy, DIRECT]", "proxies: [healthy-alt, local-proxy]", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml, map[string]string{"Inner": "healthy-alt"})
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48911)
	if err := InstallScopedEnhancementExecution(t.Context(), lease, planning); err != nil {
		t.Fatal(err)
	}
	existing := scopedReceiptExistingMatches()
	type exchangeResult struct {
		body     []byte
		metadata *C.Metadata
		err      error
	}
	done := make(chan exchangeResult, 1)
	go func() {
		body, metadata, err := scopedTCPExchange(t, "scope.example")
		done <- exchangeResult{body, metadata, err}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		releaseBody()
		t.Fatal("real parent-scoped original body never started")
	}
	observed := scopedReceiptNewMatch(t, existing)
	operations.Lock()
	attempt, ok := nativeObservedTargetSettlementLocked(observed)
	operations.Unlock()
	if !ok || attempt == nil || !attempt.NativeCurrent() || !attempt.NativeChainCurrent() {
		releaseBody()
		t.Fatal("genuine parent-scoped original lost actual settled receipt")
	}
	facts, chain := attempt.Facts(), attempt.NativeChainMetadata()
	if facts.ObservationReference != observed.native.Facts().Reference || facts.AttemptReference == "" || facts.DialOutcome != "returned_connection" ||
		!facts.ReturnedConnection || facts.AdapterError || strings.Join(facts.AdapterChain, "/") != "healthy-alt/Inner/Review" ||
		strings.Join(chain.AdapterChain, "/") != "healthy-alt/Inner/Review" || len(chain.Generations) != 2 {
		releaseBody()
		t.Fatal("actual original scoped full chain settlement incorrect", facts, chain)
	}
	for _, edge := range chain.Generations {
		if edge.Generation == 0 || edge.ObjectIdentity == "" || edge.ChildIdentity == "" {
			releaseBody()
			t.Fatal("actual parent-scoped original lost positive native generation")
		}
	}
	select {
	case <-done:
		releaseBody()
		t.Fatal("adapter receipt invented business-body completion")
	default:
	}
	session := installedScopedEnhancements.Load().sessions[0]
	rows, err := session.native.inspection.Page(0, session.native.inspection.Len())
	if err != nil {
		releaseBody()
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
		releaseBody()
		t.Fatal("actual selected original parent could not prepare observed branch", err)
	}
	releaseBody()
	completed := <-done
	if completed.err != nil || sha256.Sum256(completed.body) != sha256.Sum256(socks.body) || completed.metadata.RouteScopedExecution == nil ||
		socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		t.Fatal("original receipt altered or replayed established body", completed.err, socks.tcpConnects.Load(), socks.httpRequests.Load())
	}
	if observed.native.SettledTCPAttempt() != attempt || attempt.Facts().AttemptReference != facts.AttemptReference || attempt.Facts().SettledAtUnixMS != facts.SettledAtUnixMS {
		t.Fatal("body completion/read replaced or renewed actual original adapter receipt")
	}
	f.inner.ForceSet("local-proxy")
	f.inner.ForceSet("healthy-alt")
	if attempt.NativeCurrent() || attempt.NativeSourceCurrent() || prepared.NativeCurrent() {
		t.Fatal("source ABA revived scoped original observation or prepared baseline")
	}
}

func TestObservedScopedAlternativeSameLeafDifferentChainCannotPublishOriginalReceipt(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "proxies: [local-proxy, DIRECT]", "proxies: [healthy-alt, local-proxy]", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml, map[string]string{"Inner": "healthy-alt"})
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48912)
	session, err := PrepareScopedEnhancementExecution(t.Context(), lease, planning)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := session.native.inspection.Page(0, session.native.inspection.Len())
	if err != nil {
		t.Fatal(err)
	}
	rootID, memberID := "", ""
	for _, row := range rows {
		if row.Name == "Review" {
			rootID = row.ObjectID
		}
		if row.Name == "healthy-alt" {
			memberID = row.ObjectID
		}
	}
	alternative, err := tunnel.PrepareRouteScopedExecution(t.Context(), session, session.native.inspection, tunnel.RouteScopedExecutionRequest{
		RootObjectID: rootID, RootMemberObjectID: memberID, Network: C.TCP, AddressFamily: "any"})
	if err != nil {
		t.Fatal(err)
	}
	tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		return tunnel.RouteResolutionSelection{ScopedExecution: alternative.Select(r)}
	})
	existing := scopedReceiptExistingMatches()
	body, metadata, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || metadata.RouteScopedExecution == nil || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		t.Fatal("actual admitted alternative did not complete once", err)
	}
	observed := scopedReceiptNewMatch(t, existing)
	operations.Lock()
	attempt, settled := nativeObservedTargetSettlementLocked(observed)
	operations.Unlock()
	if settled || attempt != nil || observed.native.SettledTCPAttempt() != nil || f.outer.Now() != "Inner" || f.inner.Now() != "healthy-alt" {
		t.Fatal("same leaf/name through an alternative chain became original settlement")
	}
	if prepared, err := observed.native.PrepareScopedExecution(t.Context(), session, session.native.inspection, tunnel.RouteScopedExecutionRequest{
		RootObjectID: rootID, Network: C.TCP, AddressFamily: "any"}); prepared != nil || err == nil {
		t.Fatal("enhanced alternative authorized original observed preparation")
	}
}
