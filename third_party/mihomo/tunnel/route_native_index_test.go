package tunnel

import (
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestRouteNativeIndexRequiresCanonicalCapturedIdentity(t *testing.T) {
	capture := &RouteNativeInspection{
		objects:  []RouteNativeObject{{ObjectID: "n0"}, {ObjectID: "n1"}},
		retained: make([]C.Proxy, 2),
	}
	v := routeNativeBranchValidator{capture: capture}
	for i, id := range []string{"n0", "n1"} {
		if got, err := v.index(id); got != i || err != nil {
			t.Fatalf("%q: index %d, error %v", id, got, err)
		}
	}
	for _, id := range []string{"", "n", "n00", "n01", "n+1", "n-0", "n/1", "n:", "N0", "n2", "n100000"} {
		if _, err := v.index(id); err == nil {
			t.Fatalf("accepted invalid index %q", id)
		}
	}
	capture.objects[1].ObjectID = "n0"
	if _, err := v.index("n1"); err == nil {
		t.Fatal("accepted a different captured object")
	}
	capture.retained = nil
	if _, err := v.index("n0"); err == nil {
		t.Fatal("accepted an object without a retained entry")
	}
}
