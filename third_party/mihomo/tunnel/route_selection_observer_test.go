package tunnel

import (
	"sync"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
)

func TestRouteSelectionObserverConcurrentRetirementRestoresExactLivePredecessor(t *testing.T) {
	before := installedSelectionDiagnosticObserver.Load()
	// Observer-registration unit stress only, not route authority/traffic proof.
	for cycle := 0; cycle < 256; cycle++ {
		var ends [4]func()
		for i := range ends {
			ends[i] = SetRouteSelectionDiagnosticObserver(func(RouteSelectionDiagnosticResult) {})
		}
		start := make(chan struct{})
		var done sync.WaitGroup
		for _, end := range ends {
			done.Add(1)
			go func(cleanup func()) { defer done.Done(); <-start; cleanup() }(end)
		}
		close(start)
		done.Wait()
		if got := installedSelectionDiagnosticObserver.Load(); got != before {
			t.Fatal("concurrent cleanup retained/resurrected a retired observer")
		}
	}
}

func TestRouteSelectionObserverReadsActualReturnWithoutChangingRoute(t *testing.T) {
	previousLevel := log.Level()
	log.SetLevel(log.ERROR)
	t.Cleanup(func() { log.SetLevel(previousLevel); ClearRouteResolutionSelector() })
	original := &routeResolutionTestProxy{name: "original", adapterType: C.Direct}
	resolution := RouteResolution{OriginalAdapter: "original", Network: "tcp", RuleIndex: 3, RuleFingerprint: "captured-rule", DestinationPort: 80}
	calls, observed := 0, 0
	SetRouteResolutionSelector(func(RouteResolution) RouteResolutionSelection {
		calls++
		return RouteResolutionSelection{DiagnosticReason: "snapshot_missing", DiagnosticStage: "scoped_target_prepare_declined"}
	})
	restore := SetRouteSelectionDiagnosticObserver(func(value RouteSelectionDiagnosticResult) {
		observed++
		if value.Reason != "snapshot_missing" || value.PlanReason != "snapshot_missing" || value.PlanStage != "scoped_target_prepare_declined" || value.SelectorScoped || value.MetadataScoped ||
			!value.OriginalRetained || value.RuleIndex != 3 || value.RuleFingerprint != resolution.RuleFingerprint ||
			value.DestinationPort != 80 || value.SourcePort != 41504 || value.Network != "tcp" || value.StartedUnixNS <= 0 || value.FinishedUnixNS < value.StartedUnixNS {
			t.Errorf("post-apply result did not reflect actual return: %+v", value)
		}
	})
	defer restore()
	if got := applyRouteResolutionSelection(&C.Metadata{SrcPort: 41504}, original, resolution); got != original || calls != 1 || observed != 1 || log.Level() != log.ERROR {
		t.Fatal("observer changed/repeated selector or route/log level", got, calls, observed)
	}
	restorePanic := SetRouteSelectionDiagnosticObserver(func(RouteSelectionDiagnosticResult) { panic("diagnostic-only failure") })
	if got := applyRouteResolutionSelection(&C.Metadata{}, original, resolution); got != original || calls != 2 {
		t.Fatal("diagnostic panic changed original selector/route")
	}
	restorePanic()
}

func TestRouteSelectionObserverNilMetadataCopiesZeroSourcePort(t *testing.T) {
	t.Cleanup(ClearRouteResolutionSelector)
	ClearRouteResolutionSelector()
	original := &routeResolutionTestProxy{name: "original", adapterType: C.Direct}
	calls := 0
	restore := SetRouteSelectionDiagnosticObserver(func(value RouteSelectionDiagnosticResult) {
		calls++
		if value.SourcePort != 0 || value.MetadataScoped {
			t.Fatal("nil metadata manufactured a source port or scoped lane")
		}
	})
	defer restore()
	if got := applyRouteResolutionSelection(nil, original, RouteResolution{}); got != original || calls != 1 {
		t.Fatal("nil metadata observer changed original return", got, calls)
	}
}

func TestRouteSelectionObserverStaleCleanupCannotRemoveNewRegistration(t *testing.T) {
	previousLevel := log.Level()
	log.SetLevel(log.ERROR)
	t.Cleanup(func() { log.SetLevel(previousLevel); ClearRouteResolutionSelector() })
	ClearRouteResolutionSelector()
	original := &routeResolutionTestProxy{name: "original", adapterType: C.Direct}
	first, second := 0, 0
	before := installedSelectionDiagnosticObserver.Load()
	restoreFirst := SetRouteSelectionDiagnosticObserver(func(RouteSelectionDiagnosticResult) { first++ })
	restoreSecond := SetRouteSelectionDiagnosticObserver(func(RouteSelectionDiagnosticResult) { second++ })
	restoreFirst()
	if got := applyRouteResolutionSelection(&C.Metadata{}, original, RouteResolution{}); got != original || first != 0 || second != 1 {
		t.Fatal("old cleanup removed current diagnostic observer", first, second)
	}
	restoreSecond()
	if installedSelectionDiagnosticObserver.Load() != before {
		t.Fatal("new cleanup resurrected an already retired older observer")
	}
	if got := applyRouteResolutionSelection(&C.Metadata{}, original, RouteResolution{}); got != original || first != 0 || second != 1 {
		t.Fatal("retired observer remained active after reverse cleanup", first, second)
	}
}
