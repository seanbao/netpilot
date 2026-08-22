package tunnel

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

type poisonNativeBindingProxy struct{ C.Proxy }

func (*poisonNativeBindingProxy) RouteNativeNodeInspection() (C.RouteNativeNodeInspection, error) {
	panic("caller object facts executed")
}
func (*poisonNativeBindingProxy) Adapter() C.ProxyAdapter { panic("caller adapter executed") }

func TestNativeBindingBoundsAndOpaqueRetainedFactsAreNotAuthority(t *testing.T) {
	v := routeNativeBranchValidator{}
	for i := 0; i < MaxRouteNativeDepth; i++ {
		if err := v.chargeGroupInspection(); err != nil {
			t.Fatal("exact bounded inspection count rejected", err)
		}
	}
	if v.work != MaxRouteNativeBindingInspectionSlots || !errors.Is(v.chargeGroupInspection(), ErrRouteAuthorityCapacity) {
		t.Fatal("cumulative worst-case inspection slots unbounded")
	}
	if MaxRouteNativeBindingInspectionCopySlots != 16842752 {
		t.Fatal("documented cumulative copy-slot upper bound drifted")
	}
	token := ruleauthority.Read()
	c := &RouteNativeInspection{token: token, source: token.Source(), retained: []C.Proxy{&poisonNativeBindingProxy{}},
		objects: []RouteNativeObject{{ObjectID: "n0", Complete: true, Kind: "Socks5", RuntimeIdentity: "caller-forged", Direction: "proxy", TCP: true, UDP: true, AddressFamily: "any"}}}
	v = routeNativeBranchValidator{capture: c, ctx: context.Background(), deadline: time.Now().Add(MaxRouteNativeCaptureDuration), checked: map[string]bool{}}
	if _, _, err := v.node("n0", 0); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
		t.Fatal("opaque caller proxy attested itself", err)
	}
	if _, _, err := v.node("n0", MaxRouteNativeDepth+1); !errors.Is(err, ErrRouteAuthorityCapacity) {
		t.Fatal("combined path/dependency depth unbounded", err)
	}
	v.deadline = time.Now().Add(-time.Second)
	if _, _, err := v.node("n0", 0); !errors.Is(err, ErrRouteAuthorityCapacity) {
		t.Fatal("elapsed guard not checked before inspection", err)
	}
	for _, id := range []string{"", "n", "n-1", "n+0", "n00", "n1", "n999999999999999999999"} {
		if _, err := v.index(id); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
			t.Fatal("noncanonical/foreign object identity accepted", id, err)
		}
	}
}
