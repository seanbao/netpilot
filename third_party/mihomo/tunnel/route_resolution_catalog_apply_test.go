package tunnel

import (
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
)

type catalogApplyGroup struct {
	routeResolutionTestProxy
	selected C.Proxy
}

func (g *catalogApplyGroup) Unwrap(*C.Metadata, bool) C.Proxy { return g.selected }

func TestCatalogApplyRechecksPublishedSourceAndCurrentGroup(t *testing.T) {
	for _, scenario := range []string{"healthy", "original rejects", "primary rejects", "secondary rejects", "source changed"} {
		t.Run(scenario, func(t *testing.T) {
			preserveAuthorityConfig(t)
			direct := &routeResolutionTestProxy{name: "DIRECT", adapterType: C.Direct}
			reject := &routeResolutionTestProxy{name: "REJECT", adapterType: C.Reject}
			original := &catalogApplyGroup{routeResolutionTestProxy: routeResolutionTestProxy{name: "ORIGINAL", adapterType: C.Selector}, selected: direct}
			primary := &catalogApplyGroup{routeResolutionTestProxy: routeResolutionTestProxy{name: "PRIMARY", adapterType: C.Selector}, selected: direct}
			secondary := &catalogApplyGroup{routeResolutionTestProxy: routeResolutionTestProxy{name: "SECONDARY", adapterType: C.Selector}, selected: direct}
			UpdateProxies(map[string]C.Proxy{"DIRECT": direct, "REJECT": reject, "ORIGINAL": original, "PRIMARY": primary, "SECONDARY": secondary}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("ORIGINAL")}, nil, nil)
			resolution := authorityResolve(t, "download.example", "")
			if !resolution.RuleIndexKnown || resolution.AuthoritySource.NativeEpoch == 0 {
				t.Fatal("actual matcher did not publish source")
			}
			selection := RouteResolutionSelection{
				ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli(),
				Adapter:          "PRIMARY", SecondaryAdapter: "SECONDARY", Enforce: true, HedgeDelayMS: 100,
				PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64), CatalogIdentitySHA256: "sha256:" + strings.Repeat("b", 64), TemplateIdentitySHA256: "sha256:" + strings.Repeat("c", 64), SnapshotGeneration: 7,
				RuleSpace: resolution.RuleSpace, RuleIndex: resolution.RuleIndex, RuleIndexKnown: true,
				NativeEpoch: resolution.AuthoritySource.NativeEpoch, RuleRevision: resolution.AuthoritySource.RuleRevision, ProxyRevision: resolution.AuthoritySource.ProxyRevision,
			}
			SetRouteResolutionSelector(func(RouteResolution) RouteResolutionSelection {
				switch scenario {
				case "original rejects":
					original.selected = reject
				case "primary rejects":
					primary.selected = reject
				case "secondary rejects":
					secondary.selected = reject
				case "source changed":
					UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
				}
				return selection
			})
			metadata := &C.Metadata{NetWork: C.TCP, Host: "download.example", DstPort: 443}
			got := applyRouteResolutionSelection(metadata, original, resolution)
			if scenario == "healthy" {
				if got != primary || metadata.RoutePlanSecondaryAdapter != "SECONDARY" || metadata.RouteCatalogIdentitySHA256 != selection.CatalogIdentitySHA256 || !metadata.RoutePlanApplied {
					t.Fatalf("healthy named groups lost: got=%v metadata=%+v", got, metadata)
				}
			} else if got != original || metadata.RoutePlanGeneration != 0 || metadata.RouteCatalogIdentitySHA256 != "" || metadata.RoutePlanSecondaryAdapter != "" || metadata.RoutePlanApplied {
				t.Fatalf("stale/control route retained overlay: got=%v metadata=%+v", got, metadata)
			}
		})
	}
}
