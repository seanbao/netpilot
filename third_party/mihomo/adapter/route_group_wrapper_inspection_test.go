package adapter_test

import (
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
)

func TestRouteNativeNodeInspectionGroupWrapperIdentity(t *testing.T) {
	empty := adapter.NewProxy(outbound.NewDirect())
	tests := []struct {
		name string
		kind C.AdapterType
		new  func(outboundgroup.GroupCommonOption) (C.ProxyAdapter, error)
	}{
		{"selector", C.Selector, func(option outboundgroup.GroupCommonOption) (C.ProxyAdapter, error) {
			return outboundgroup.NewSelector(option, outboundgroup.SelectorOption{}, empty, nil)
		}},
		{"url-test", C.URLTest, func(option outboundgroup.GroupCommonOption) (C.ProxyAdapter, error) {
			return outboundgroup.NewURLTest(option, outboundgroup.URLTestOption{}, empty, nil)
		}},
		{"fallback", C.Fallback, func(option outboundgroup.GroupCommonOption) (C.ProxyAdapter, error) {
			return outboundgroup.NewFallback(option, outboundgroup.FallbackOption{}, empty, nil)
		}},
		{"load-balance", C.LoadBalance, func(option outboundgroup.GroupCommonOption) (C.ProxyAdapter, error) {
			return outboundgroup.NewLoadBalance(option, outboundgroup.LoadBalanceOption{}, empty, nil)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			original, err := test.new(outboundgroup.GroupCommonOption{Name: "native-" + test.name})
			if err != nil {
				t.Fatal(err)
			}
			wrapper := adapter.NewProxy(original)
			facts, err := wrapper.RouteNativeNodeInspection()
			if err != nil {
				t.Fatal(err)
			}
			if facts.Name != "native-"+test.name || facts.Kind != test.kind || facts.RuntimeIdentity == "" {
				t.Fatalf("missing concrete group identity: %+v", facts)
			}
			if facts.Complete || facts.ConfigurationSHA256 != "" || facts.TCP || facts.UDP ||
				facts.Direction != "unknown" || facts.AddressFamily != "unknown" {
				t.Fatalf("group identity must not claim leaf facts: %+v", facts)
			}
			for i := 0; i < 3; i++ {
				repeated, err := wrapper.RouteNativeNodeInspection()
				if err != nil || repeated != facts {
					t.Fatalf("group identity changed: %+v, %v", repeated, err)
				}
			}
			rebuilt, err := adapter.NewProxy(original).RouteNativeNodeInspection()
			if err != nil || rebuilt.RuntimeIdentity == facts.RuntimeIdentity {
				t.Fatalf("new wrapper borrowed group object identity: %+v, %v", rebuilt, err)
			}
		})
	}
}

func TestRouteNativeNodeInspectionGroupWrapperRejectsInvalidConcreteBase(t *testing.T) {
	for name, original := range map[string]C.ProxyAdapter{
		"typed-nil":     (*outboundgroup.Selector)(nil),
		"nil-groupbase": &outboundgroup.Selector{},
		"nil-base":      &outboundgroup.Selector{GroupBase: &outboundgroup.GroupBase{}},
		"wrong-kind": &outboundgroup.Selector{GroupBase: outboundgroup.NewGroupBase(outboundgroup.GroupBaseOption{
			Name: "not-a-selector", Type: C.Direct,
		})},
	} {
		t.Run(name, func(t *testing.T) {
			facts, err := adapter.NewProxy(original).RouteNativeNodeInspection()
			if err != nil || facts.Name != "" || facts.Kind != C.AdapterType(-1) || facts.Complete || facts.RuntimeIdentity == "" {
				t.Fatalf("invalid concrete group received identity labels: %+v, %v", facts, err)
			}
		})
	}
}

// A matching typename is not a native package/type identity, and neither a
// custom Base getter nor virtual Name/Type may be invoked to infer identity.
type Selector struct {
	*outbound.Base
	calls int
}

func (p *Selector) Name() string {
	p.calls++
	panic("unknown group Name called")
}
func (p *Selector) Type() C.AdapterType {
	p.calls++
	panic("unknown group Type called")
}
func (p *Selector) RouteNativeBaseInspection() (outbound.BaseOption, bool) {
	p.calls++
	panic("unknown group pure getter called")
}

func TestRouteNativeNodeInspectionGroupWrapperNeverCallsUnknownGetter(t *testing.T) {
	original := &Selector{Base: outbound.NewBase(outbound.BaseOption{Name: "pretend-group", Type: C.Selector})}
	wrapper := adapter.NewProxy(original)
	for i := 0; i < 3; i++ {
		facts, err := wrapper.RouteNativeNodeInspection()
		if err != nil || facts.Name != "" || facts.Kind != C.AdapterType(-1) || facts.Complete || facts.RuntimeIdentity == "" {
			t.Fatalf("unknown group trusted: %+v, %v", facts, err)
		}
	}
	if original.calls != 0 {
		t.Fatalf("unknown virtual methods called %d times", original.calls)
	}
}

func TestRouteNativeNodeInspectionGroupWrapperLabelsStayFrozen(t *testing.T) {
	original, err := outboundgroup.NewSelector(outboundgroup.GroupCommonOption{Name: "original"}, outboundgroup.SelectorOption{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	wrapper := adapter.NewProxy(original)
	before, err := wrapper.RouteNativeNodeInspection()
	if err != nil {
		t.Fatal(err)
	}
	original.GroupBase.Base = outbound.NewBase(outbound.BaseOption{Name: "replaced", Type: C.Fallback})
	after, err := wrapper.RouteNativeNodeInspection()
	if err != nil || after != before || after.Complete {
		t.Fatalf("group labels followed mutable Base: before=%+v after=%+v err=%v", before, after, err)
	}
}
