package tunnel

import (
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
)

func TestRouteResolutionClassifiesRealRuleBoundaryWithoutRawPayload(t *testing.T) {
	metadata := &C.Metadata{
		NetWork: C.TCP,
		Host:    "api.example.com",
		DstPort: 443,
	}
	tests := []struct {
		name    string
		mode    TunnelMode
		special string
		rule    C.Rule
		want    RouteResolutionKind
	}{
		{name: "concrete rule", mode: Rule, rule: routeResolutionTestRule{ruleType: C.Domain, payload: "api.example.com", adapter: "AUTO"}, want: RouteResolutionConcreteRule},
		{name: "final match", mode: Rule, rule: routeResolutionTestRule{ruleType: C.MATCH, adapter: "AUTO"}, want: RouteResolutionProfileFallback},
		{name: "provably unmatched", mode: Rule, want: RouteResolutionUnmatched},
		{name: "direct mode", mode: Direct, want: RouteResolutionEngineMode},
		{name: "global mode", mode: Global, want: RouteResolutionEngineMode},
		{name: "special proxy", mode: Rule, special: "SPECIAL", want: RouteResolutionSpecialProxy},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resolution := newRouteResolution(metadata, "AUTO", test.rule, test.mode, test.special)
			if resolution.SchemaVersion != RouteResolutionSchemaVersion || resolution.Kind != test.want ||
				resolution.OriginalAdapter != "AUTO" || resolution.Network != "tcp" ||
				resolution.Host != "api.example.com" || resolution.DestinationPort != 443 ||
				!strings.HasPrefix(resolution.RuleFingerprint, "sha256:") ||
				len(resolution.RuleFingerprint) != len("sha256:")+64 {
				t.Fatalf("resolution = %#v", resolution)
			}
			if strings.Contains(resolution.RuleFingerprint, "api.example.com") {
				t.Fatalf("raw rule payload leaked into fingerprint: %#v", resolution)
			}
		})
	}
}

func TestRouteResolutionFingerprintMatchesCoreGoldenVectors(t *testing.T) {
	tests := []struct {
		adapter string
		rule    C.Rule
		golden  string
	}{
		{
			adapter: "AUTO",
			rule:    routeResolutionTestRule{ruleType: C.MATCH, adapter: "AUTO"},
			golden:  "sha256:2d68620eee6f409a3ff64e639d03c55fb25ade3e6fd676575f2068b40bc1bcaa",
		},
		{
			adapter: "DIRECT",
			rule:    routeResolutionTestRule{ruleType: C.DomainSuffix, payload: "example.com", adapter: "DIRECT"},
			golden:  "sha256:54277e7daca91ffcae546d16b4eebfb3d2eb93d1f2b0db8999cc858b43ccf88c",
		},
	}
	for _, test := range tests {
		resolution := newRouteResolution(
			&C.Metadata{NetWork: C.TCP, Host: "example.com", DstPort: 443},
			test.adapter,
			test.rule,
			Rule,
			"",
		)
		if resolution.RuleFingerprint != test.golden {
			t.Fatalf("fingerprint = %q, want %q", resolution.RuleFingerprint, test.golden)
		}
	}
}

func TestResolveMetadataPublishesTypedResolutionBeforeDialAndObserverCannotBreakRouting(t *testing.T) {
	previousProxies := Proxies()
	previousProviders := Providers()
	previousRules := Rules()
	previousRuleProviders := RuleProviders()
	previousMode := Mode()
	ClearRouteResolutionObserver()
	t.Cleanup(func() {
		ClearRouteResolutionObserver()
		SetMode(previousMode)
		UpdateProxies(previousProxies, previousProviders)
		UpdateRules(previousRules, nil, previousRuleProviders)
	})

	direct := &routeResolutionTestProxy{name: "DIRECT", adapterType: C.Direct}
	auto := &routeResolutionTestProxy{name: "AUTO", adapterType: C.Selector}
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct, "AUTO": auto}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("AUTO")}, nil, nil)
	SetMode(Rule)

	observed := make(chan RouteResolution, 1)
	SetRouteResolutionObserver(func(value RouteResolution) {
		observed <- value
	})
	proxy, rule, err := resolveMetadata(&C.Metadata{NetWork: C.TCP, Host: "example.com", DstPort: 443})
	if err != nil || proxy == nil || proxy.Name() != "AUTO" || rule == nil {
		t.Fatalf("resolveMetadata proxy=%#v rule=%#v err=%v", proxy, rule, err)
	}
	select {
	case resolution := <-observed:
		if resolution.Kind != RouteResolutionProfileFallback || resolution.OriginalAdapter != "AUTO" {
			t.Fatalf("observed resolution = %#v", resolution)
		}
	default:
		t.Fatal("resolveMetadata returned without publishing route resolution")
	}

	SetRouteResolutionObserver(func(RouteResolution) { panic("observer failure") })
	proxy, rule, err = resolveMetadata(&C.Metadata{NetWork: C.TCP, Host: "example.com", DstPort: 443})
	if err != nil || proxy == nil || proxy.Name() != "AUTO" || rule == nil {
		t.Fatalf("observer failure affected base routing: proxy=%#v rule=%#v err=%v", proxy, rule, err)
	}

	ClearRouteResolutionObserver()
	metadata := &C.Metadata{NetWork: C.TCP, Host: "example.com", DstPort: 443}
	proxy, rule, err = resolveMetadata(metadata)
	if err != nil || proxy == nil || rule == nil ||
		metadata.RouteResolutionKind != string(RouteResolutionProfileFallback) ||
		metadata.RouteResolutionMode != Rule.String() ||
		metadata.RouteOriginalAdapter != "AUTO" ||
		!strings.HasPrefix(metadata.RouteRuleFingerprint, "sha256:") {
		t.Fatalf("tracker metadata omitted typed resolution: metadata=%#v proxy=%#v rule=%#v err=%v", metadata, proxy, rule, err)
	}
}

func TestRouteResolutionObserverConcurrentReplacementIsRaceFree(t *testing.T) {
	ClearRouteResolutionObserver()
	t.Cleanup(ClearRouteResolutionObserver)
	metadata := &C.Metadata{NetWork: C.TCP, Host: "example.com", DstPort: 443}
	var observed atomic.Uint64
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		for index := 0; index < 1_000; index++ {
			SetRouteResolutionObserver(func(RouteResolution) { observed.Add(1) })
			if index%3 == 0 {
				ClearRouteResolutionObserver()
			}
		}
	}()
	go func() {
		defer workers.Done()
		for index := 0; index < 1_000; index++ {
			publishRouteResolution(metadata, "DIRECT", nil, Rule, "")
		}
	}()
	workers.Wait()
	_ = observed.Load()
}

func TestRouteResolutionSelectorObservesThenEnforcesOnlyExistingAdapter(t *testing.T) {
	previousProxies := Proxies()
	previousProviders := Providers()
	ClearRouteResolutionSelector()
	t.Cleanup(func() {
		ClearRouteResolutionSelector()
		UpdateProxies(previousProxies, previousProviders)
	})
	original := &routeResolutionTestProxy{name: "AUTO", adapterType: C.Selector}
	direct := &routeResolutionTestProxy{name: "DIRECT", adapterType: C.Direct}
	backup := &routeResolutionTestProxy{name: "BACKUP", adapterType: C.Selector}
	UpdateProxies(map[string]C.Proxy{"AUTO": original, "DIRECT": direct, "BACKUP": backup}, nil)
	resolution := newRouteResolution(
		&C.Metadata{NetWork: C.TCP, Host: "example.com", DstPort: 443},
		"AUTO",
		routeResolutionTestRule{ruleType: C.MATCH, adapter: "AUTO"},
		Rule,
		"",
	)
	selection := RouteResolutionSelection{
		Adapter: "DIRECT", PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64),
		SecondaryAdapter: "AUTO", FallbackAdapters: []string{"BACKUP", "AUTO", "MISSING"},
		HedgeDelayMS: 150, SnapshotGeneration: 7,
	}
	metadata := &C.Metadata{NetWork: C.TCP}
	SetRouteResolutionSelector(func(RouteResolution) RouteResolutionSelection { return selection })
	if got := applyRouteResolutionSelection(metadata, original, resolution); got != original ||
		metadata.RoutePlanRecommendedAdapter != "DIRECT" || metadata.RoutePlanApplied {
		t.Fatalf("observe selection got=%#v metadata=%#v", got, metadata)
	}

	selection.Enforce = true
	metadata = &C.Metadata{NetWork: C.TCP}
	if got := applyRouteResolutionSelection(metadata, original, resolution); got != direct ||
		!metadata.RoutePlanApplied || metadata.RoutePlanGeneration != 7 ||
		metadata.RoutePlanSecondaryAdapter != "AUTO" || metadata.RoutePlanHedgeDelayMS != 150 ||
		!reflect.DeepEqual(metadata.RoutePlanFallbackAdapters, []string{"BACKUP"}) {
		t.Fatalf("enforced selection got=%#v metadata=%#v", got, metadata)
	}

	selection.Adapter = "AUTO"
	selection.SecondaryAdapter = "DIRECT"
	metadata = &C.Metadata{NetWork: C.TCP}
	if got := applyRouteResolutionSelection(metadata, original, resolution); got != original ||
		metadata.RoutePlanApplied || metadata.RoutePlanSecondaryAdapter != "DIRECT" {
		t.Fatalf("original primary hedge got=%#v metadata=%#v", got, metadata)
	}

	selection.Adapter = "DIRECT"
	selection.SecondaryAdapter = "AUTO"
	metadata = &C.Metadata{NetWork: C.UDP}
	if got := applyRouteResolutionSelection(metadata, original, resolution); got != direct ||
		metadata.RoutePlanSecondaryAdapter != "" || metadata.RoutePlanHedgeDelayMS != 0 {
		t.Fatalf("UDP association admitted a hedge: got=%#v metadata=%#v", got, metadata)
	}

	selection.Adapter = "MISSING"
	metadata = &C.Metadata{NetWork: C.TCP}
	if got := applyRouteResolutionSelection(metadata, original, resolution); got != original || metadata.RoutePlanApplied {
		t.Fatalf("missing adapter changed route: got=%#v metadata=%#v", got, metadata)
	}

	selection.Adapter = "DIRECT"
	selection.SecondaryAdapter = "AUTO"
	metadata = &C.Metadata{NetWork: C.TCP, Type: C.INNER}
	if got := applyRouteResolutionSelection(metadata, original, resolution); got != direct ||
		metadata.RoutePlanSecondaryAdapter != "" {
		t.Fatalf("internal DNS dial admitted a hedge: got=%#v metadata=%#v", got, metadata)
	}

	SetRouteResolutionSelector(func(RouteResolution) RouteResolutionSelection { panic("selector failure") })
	if got := applyRouteResolutionSelection(&C.Metadata{NetWork: C.TCP}, original, resolution); got != original {
		t.Fatalf("selector panic changed route: %#v", got)
	}
}

type routeResolutionTestRule struct {
	ruleType C.RuleType
	payload  string
	adapter  string
}

func (r routeResolutionTestRule) RuleType() C.RuleType { return r.ruleType }
func (r routeResolutionTestRule) Match(*C.Metadata, C.RuleMatchHelper) (bool, string) {
	return true, r.adapter
}
func (r routeResolutionTestRule) Adapter() string         { return r.adapter }
func (r routeResolutionTestRule) Payload() string         { return r.payload }
func (r routeResolutionTestRule) ProviderNames() []string { return nil }

type routeResolutionTestProxy struct {
	C.Proxy
	name        string
	adapterType C.AdapterType
}

func (p *routeResolutionTestProxy) Name() string                     { return p.name }
func (p *routeResolutionTestProxy) Type() C.AdapterType              { return p.adapterType }
func (p *routeResolutionTestProxy) SupportUDP() bool                 { return true }
func (p *routeResolutionTestProxy) Unwrap(*C.Metadata, bool) C.Proxy { return nil }
