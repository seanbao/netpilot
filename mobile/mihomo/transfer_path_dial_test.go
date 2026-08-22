package mihomo

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// Simulate a group choosing a different member AFTER the normal Unwrap check.
// Use the real adapter.Proxy wrapper; the leaf sentinel must never be entered.
type transferGuardDialSentinel struct {
	C.ProxyAdapter
	name  string
	kind  C.AdapterType
	child C.Proxy
	calls *atomic.Int32
}

func (p *transferGuardDialSentinel) Name() string        { return p.name }
func (p *transferGuardDialSentinel) Type() C.AdapterType { return p.kind }
func (p *transferGuardDialSentinel) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	if p.child != nil {
		return p.child.DialContext(ctx, m)
	}
	p.calls.Add(1)
	return nil, errors.New("unexpected leaf dial")
}

func testNativeTransferPathGuardDialRace(t *testing.T, snapshot routing.RoutePlanSnapshot, resolution tunnel.RouteResolution) {
	t.Helper()
	s := selectInstalledRoutePlan(resolution)
	m := nativeTransferTestMetadata(resolution, s)
	m.RouteTransferPathAdmission = s.TransferPathAdmission
	if s.TransferPathAdmission == nil || !s.TransferPathAdmission.Allows(m) {
		t.Fatal("actual baseline failed initial identity check")
	}
	// A diagnostic-only selection cannot veto or refresh an original dial.
	observed := *installedRoutePlanSnapshot.Load()
	execution := *observed.snapshot.CatalogExecution
	execution.EnforcementMode = routing.RouteEnforcementObserve
	observed.snapshot.CatalogExecution = &execution
	selection := selectInstalledCatalogRoutePlan(&observed, resolution, time.Now().UnixMilli())
	if selection.Enforce || selection.TransferPathAdmission != nil || selection.TransferTrialAdmission != nil {
		t.Fatal("observe-only plan acquired a dial restriction")
	}
	source := ruleauthority.Read().Source()
	var leafCalls atomic.Int32
	leaf := adapter.NewProxy(&transferGuardDialSentinel{name: "new-leaf", kind: C.Shadowsocks, calls: &leafCalls})
	inner := adapter.NewProxy(&transferGuardDialSentinel{name: "new-nested-group", kind: C.URLTest, child: leaf})
	root := adapter.NewProxy(&transferGuardDialSentinel{name: "AUTO", kind: C.URLTest, child: inner})
	if _, err := root.DialContext(context.Background(), m); !errors.Is(err, C.ErrTransferPathChanged) || leafCalls.Load() != 0 {
		t.Fatal("changed member reached leaf adapter", err, leafCalls.Load())
	}
	if ruleauthority.Read().Source() != source {
		t.Fatal("path retirement reset structural authority")
	}
	if s.TransferPathAdmission.Allows(m) {
		t.Fatal("A-B-A restored old cohort")
	}
	if selected := selectInstalledRoutePlan(resolution); selected.DiagnosticReason != "catalog_cold_template" || selected.TransferTrialAdmission != nil || selected.TransferPathAdmission != nil {
		t.Fatal("next connection retained old trial", selected)
	}
	data, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(data), snapshot.CatalogExecution.Source.OwnerEpoch); err != nil {
		t.Fatal(err)
	}
	if selected := selectInstalledRoutePlan(resolution); selected.DiagnosticReason != "catalog_cold_template" {
		t.Fatal("old publication resurrected cohort")
	}
	raw, err := ReadRuntimeTransferPathRetirementsJSON()
	if err != nil || raw == "" {
		t.Fatal("no native retirement receipt", err)
	}
}
