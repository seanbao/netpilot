package tunnel_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

// Actual parsed HTTP adapter/CONNECT502 and retained Native actor custody.
// scopedTestPermit is the existing trusted Native test port, not Core consent,
// Android VPN or proof of the historical phone queue failure.
func scopedDeliveryClaimActualHTTP502(t *testing.T) (*RouteScopedTCPOutcome, *scopedTestPermit) {
	t.Helper()
	scopedTestConfig(t)
	rejected, peer := scopedDiagnosticHTTP502(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	_, rootProxy := nativeInspectionSelector(t, "delivery-root", "DIRECT", direct, []C.Proxy{direct, rejected})
	UpdateProxies(map[string]C.Proxy{"delivery-root": rootProxy, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("delivery-root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, rows := nativeBindingCapture(t)
	root, member := nativeInspectionNamed(t, rows, "delivery-root"), nativeInspectionNamed(t, rows, "private-rejected-name")
	execution, permit := scopedTestPrepare(t, capture, root, member.ObjectID, C.TCP)
	outcomes := make(chan *RouteScopedTCPOutcome, 2)
	permit.observer = func(outcome *RouteScopedTCPOutcome) { outcomes <- outcome }
	SetRouteResolutionSelector(func(resolution RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: execution.Select(resolution)}
	})
	metadata := scopedTestMetadata(C.TCP)
	selected, err := ScopedExecutionTestResolve(metadata)
	if err != nil || selected == rootProxy || metadata.RouteScopedExecution == nil {
		t.Fatal("actual scoped occurrence unavailable", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	conn, err := ScopedExecutionTestTCP(ctx, selected, metadata)
	if conn != nil {
		_ = conn.Close()
		t.Fatal("typed CONNECT rejection returned business connection")
	}
	var typed *C.HTTPConnectError
	if !errors.As(err, &typed) || typed.StatusCode != 502 {
		t.Fatal("actual HTTP502 transport fact changed", err)
	}
	select {
	case err := <-peer:
		if err != nil {
			t.Fatal("actual CONNECT peer", err)
		}
	case <-time.After(time.Second):
		t.Fatal("actual HTTP502 reply not observed")
	}
	var outcome *RouteScopedTCPOutcome
	select {
	case outcome = <-outcomes:
	case <-time.After(time.Second):
		t.Fatal("actual original failed Native receipt missing")
	}
	if len(outcomes) != 0 || outcome == nil || outcome.Facts().Kind != "adapter_error" || outcome.Facts().ErrorKind != "proxy_connect_rejected" || outcome.EstablishedFlow() != nil {
		t.Fatal("actual original ordinary failed-attempt custody ambiguous")
	}
	return outcome, permit
}

func TestScopedDeliveryClaimActualPreparedTokenDoesNotConsumeAndIsExactSingleDelivery(t *testing.T) {
	outcome, _ := scopedDeliveryClaimActualHTTP502(t)
	if !outcome.Current() {
		t.Fatal("genuine failed receipt not current before preparation")
	}
	prepared := outcome.PrepareDeliveryClaim()
	if prepared == nil {
		t.Fatal("current actual failed receipt did not prepare opaque delivery token")
	}
	second := outcome.PrepareDeliveryClaim()
	if second == nil {
		t.Fatal("preparation consumed irreversible delivery claim")
	}
	if _, err := json.Marshal(prepared); err == nil {
		t.Fatal("opaque prepared delivery token serialized")
	}
	if _, err := json.Marshal(*prepared); err == nil {
		t.Fatal("opaque copied delivery token serialized")
	}
	var decoded RouteScopedTCPDeliveryClaim
	if err := json.Unmarshal([]byte(`{}`), &decoded); err == nil || decoded.ClaimQueuedFor(outcome) {
		t.Fatal("JSON reconstructed deliverable claim")
	}
	for _, literal := range []*RouteScopedTCPDeliveryClaim{nil, {}, &decoded} {
		if literal.ClaimQueuedFor(outcome) {
			t.Fatal("nil/literal token claimed a genuine receipt")
		}
	}
	if prepared.ClaimQueuedFor(nil) || prepared.ClaimQueuedFor(&RouteScopedTCPOutcome{}) {
		t.Fatal("prepared token accepted wrong/nil receipt")
	}
	clone := *prepared
	if !clone.ClaimQueuedFor(outcome) {
		t.Fatal("wrong/nil attempts consumed actual delivery token before queue acceptance")
	}
	if prepared.ClaimQueuedFor(outcome) || second.ClaimQueuedFor(outcome) || clone.ClaimQueuedFor(outcome) || outcome.Claim() {
		t.Fatal("shared original delivery CAS accepted replay or public second claim")
	}
}

func TestScopedDeliveryClaimActualPreparationLeavesPublicClaimUnconsumed(t *testing.T) {
	outcome, _ := scopedDeliveryClaimActualHTTP502(t)
	prepared := outcome.PrepareDeliveryClaim()
	if prepared == nil || !outcome.Claim() {
		t.Fatal("token preparation consumed original public claim")
	}
	if prepared.ClaimQueuedFor(outcome) || outcome.Claim() {
		t.Fatal("actual receipt claimed twice after public claim")
	}
}

func TestScopedDeliveryClaimActualKnownWithdrawalBeforePrepareGrantsNothing(t *testing.T) {
	outcome, permit := scopedDeliveryClaimActualHTTP502(t)
	permit.live.Store(false)
	if outcome.Current() || outcome.PrepareDeliveryClaim() != nil || outcome.Claim() {
		t.Fatal("actual withdrawn permit prepared or claimed failed receipt")
	}
}
