package tunnel

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/rules/common"
)

func TestAndroidOwnerRulesUseOriginalTupleAndKnownUID(t *testing.T) {
	metadata := androidOwnerTestMetadata(C.TCP)
	metadata.DstIP = netip.MustParseAddr("192.0.2.55")
	metadata.RouteTargetOriginalIP = "198.18.0.8"
	var calls int
	var helper C.RuleMatchHelper
	installAndroidOwnerRuleHelpers(context.Background(), metadata,
		func(_ context.Context, network C.NetWork, from, to netip.AddrPort) (uint32, string) {
			calls++
			if network != C.TCP || from.String() != "172.19.0.1:49152" || to.String() != "198.18.0.8:443" {
				t.Fatalf("wrong owner lookup: %v %v %v", network, from, to)
			}
			return 12345, ""
		}, &helper)
	uid, err := common.NewUid("12345", "app-proxy")
	if err != nil {
		t.Skipf("UID rules unavailable on build platform: %v", err)
	}
	if matched, outbound := uid.Match(metadata, helper); !matched || outbound != "app-proxy" || helper.OwnerLookupError() != nil {
		t.Fatal("UID rule needs the UID even when the package is not unique")
	}
	if !metadata.AndroidOwnerVerified {
		t.Fatal("the exact native lookup did not mark the owner verified")
	}
	name, err := common.NewProcess("com.example.app", "app-proxy", C.ProcessName)
	if err != nil {
		t.Fatal(err)
	}
	if matched, _ := name.Match(metadata, helper); matched || !errors.Is(helper.OwnerLookupError(), errAndroidRuleOwnerUnknown) || calls != 1 {
		t.Fatalf("ambiguous package did not fail closed; matched=%v lookups=%d", matched, calls)
	}
}

func TestAndroidOwnerRulesAbortBeforeAnyFallbackEvenOnInvertedMatch(t *testing.T) {
	// The inner name matcher returning false can make a NOT rule true. The
	// outer routing pass still must not fall through or proceed with that match.
	configMux.Lock()
	previous := rules
	rules = []C.Rule{androidOwnerRequiredTestRule{}, androidOwnerUnexpectedFallbackTestRule{t: t}}
	configMux.Unlock()
	t.Cleanup(func() {
		configMux.Lock()
		rules = previous
		configMux.Unlock()
	})
	metadata := androidOwnerTestMetadata(C.TCP)
	var helper C.RuleMatchHelper
	installAndroidOwnerRuleHelpers(context.Background(), metadata, nil, &helper)
	if proxy, _, err := match(metadata, helper); proxy != nil || !errors.Is(err, errAndroidRuleOwnerUnknown) {
		t.Fatalf("expected failed owner lookup to abort routing, got proxy %v, err %v", proxy, err)
	}
}

func TestAndroidOwnerRulesMatchOnlyTheAttributablePackage(t *testing.T) {
	metadata := androidOwnerTestMetadata(C.TCP)
	var helper C.RuleMatchHelper
	installAndroidOwnerRuleHelpers(context.Background(), metadata,
		func(context.Context, C.NetWork, netip.AddrPort, netip.AddrPort) (uint32, string) {
			return 12345, "com.example.browser"
		}, &helper)
	for _, test := range []struct {
		name string
		want bool
	}{{"com.example.browser", true}, {"com.example.other", false}} {
		rule, err := common.NewProcess(test.name, "browser-outlet", C.ProcessName)
		if err != nil {
			t.Fatal(err)
		}
		if matched, outbound := rule.Match(metadata, helper); matched != test.want || outbound != "browser-outlet" || helper.OwnerLookupError() != nil {
			t.Fatalf("package %q: matched %v, outbound %q, failure %v", test.name, matched, outbound, helper.OwnerLookupError())
		}
	}
}

func TestAndroidOwnerUDPKeyBindsEachPacketToAppAndOriginalTarget(t *testing.T) {
	SetAndroidOwnerRulesEnabled(true)
	t.Cleanup(func() { SetAndroidOwnerRulesEnabled(false); SetAndroidConnectionOwnerResolver(nil) })
	var uid uint32 = 12345
	var calls int
	SetAndroidConnectionOwnerResolver(func(_ context.Context, network C.NetWork, from, to netip.AddrPort) (uint32, string) {
		if network != C.UDP || from.String() != "172.19.0.1:49152" || (to.Port() != 443 && to.Port() != 444) {
			t.Fatalf("unexpected UDP owner key lookup: %v %v %v", network, from, to)
		}
		calls++
		return uid, "com.example.app"
	})
	packet := func(port uint16) (androidOwnerPacket, bool) {
		metadata := androidOwnerTestMetadata(C.UDP)
		metadata.DstPort = port
		return bindAndroidOwnerPacket(C.NewPacketAdapter(androidOwnerTestPacket{}, metadata))
	}
	first, ok := packet(443)
	if !ok || !first.Metadata().AndroidOwnerVerified || first.Metadata().Uid != uid {
		t.Fatal("verified UDP attribution was not retained for the rule engine")
	}
	same, _ := packet(443)
	otherTarget, _ := packet(444)
	uid++
	otherApp, _ := packet(443)
	if first.Key() != same.Key() || first.Key() == otherTarget.Key() || first.Key() == otherApp.Key() || calls != 4 {
		t.Fatal("UDP association can cross a re-used app socket or a different destination")
	}
	uid = 0
	if _, admitted := packet(443); admitted {
		t.Fatal("UDP packet without an exact UID joined an older association")
	}
}

func TestAndroidUDPQueuedPacketKeepsItsIngressOwner(t *testing.T) {
	var uid uint32 = 42
	pkg := "app.first"
	SetAndroidConnectionOwnerResolver(func(context.Context, C.NetWork, netip.AddrPort, netip.AddrPort) (uint32, string) {
		return uid, pkg
	})
	defer SetAndroidConnectionOwnerResolver(nil)

	// Leave both packets in the worker queue across the socket reassignment.
	queue := make(chan androidOwnerPacket, 2)
	admit := func() bool {
		packet, ok := bindAndroidOwnerPacket(C.NewPacketAdapter(androidOwnerTestPacket{}, androidOwnerTestMetadata(C.UDP)))
		if ok {
			queue <- packet
		}
		return ok
	}
	if !admit() {
		t.Fatal("first owner was not admitted")
	}
	uid, pkg = 73, ""
	if admit() {
		t.Fatal("ambiguous app ownership was admitted")
	}
	pkg = "app.second"
	if !admit() {
		t.Fatal("second owner was not admitted")
	}
	first, second := <-queue, <-queue
	if first.Metadata().Uid != 42 || first.Metadata().Process != "app.first" ||
		second.Metadata().Uid != 73 || second.Metadata().Process != pkg || first.Key() == second.Key() {
		t.Fatal("a queued packet inherited a later socket owner")
	}
}

func TestAndroidUDPOverlappingIngressDropsAmbiguousSample(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	SetAndroidConnectionOwnerResolver(func(context.Context, C.NetWork, netip.AddrPort, netip.AddrPort) (uint32, string) {
		close(entered)
		<-release
		return 73, "app.second" // Binder observed the reassigned socket.
	})
	defer SetAndroidConnectionOwnerResolver(nil)
	admit := func() bool {
		_, ok := bindAndroidOwnerPacket(C.NewPacketAdapter(androidOwnerTestPacket{}, androidOwnerTestMetadata(C.UDP)))
		return ok
	}
	first := make(chan bool, 1)
	go func() { first <- admit() }()
	<-entered
	second := admit()
	close(release)
	if admitted := <-first; admitted || second {
		t.Fatal("a tuple reassigned during Binder lookup was admitted")
	}
}

func androidOwnerTestMetadata(network C.NetWork) *C.Metadata {
	return &C.Metadata{NetWork: network, Type: C.TUN, SrcIP: netip.MustParseAddr("172.19.0.1"), SrcPort: 49152,
		DstIP: netip.MustParseAddr("198.18.0.8"), RouteTargetOriginalIP: "198.18.0.8", DstPort: 443}
}

type androidOwnerRequiredTestRule struct{ C.Rule }

func (androidOwnerRequiredTestRule) Match(_ *C.Metadata, helper C.RuleMatchHelper) (bool, string) {
	helper.FindProcess()
	return true, "inverted-match"
}

type androidOwnerUnexpectedFallbackTestRule struct {
	C.Rule
	t *testing.T
}

func (rule androidOwnerUnexpectedFallbackTestRule) Match(*C.Metadata, C.RuleMatchHelper) (bool, string) {
	rule.t.Fatal("evaluated fallback after failed owner attribution")
	return false, ""
}

type androidOwnerTestPacket struct {
	C.UDPPacket
	drop func()
}

func (p androidOwnerTestPacket) Drop() { p.drop() }

func (androidOwnerTestPacket) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.ParseIP("172.19.0.1"), Port: 49152}
}
