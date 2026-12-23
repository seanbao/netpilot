//go:build linux && netpilot_verification_lab

package mihomo

import (
	"context"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"testing"
	"time"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

// The public-address form required by the comparison is bound to loopback in
// this test's own network namespace. Both the proxy and the TLS origin are local.
func TestPersistentProxyToDirectSaveUseAndReturnToOriginalRule(t *testing.T) {
	const parentNS = "NETPILOT_PERSISTENT_PARENT_NET_NS"
	ns, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv(parentNS) == "" {
		binary, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		child := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 8.8.8.8/32 dev lo
exec "$@"`, "persistent-direct", binary, isolatedCasePattern(t.Name()), "-test.v")
		child.Env = append(os.Environ(), parentNS+"="+ns)
		output, err := child.CombinedOutput()
		if err != nil {
			t.Fatalf("isolated persistent repair: %v\n%s", err, output)
		}
		t.Logf("%s", output)
		return
	}
	interfaces, err := net.Interfaces()
	if err != nil || ns == os.Getenv(parentNS) || len(interfaces) != 1 || interfaces[0].Flags&net.FlagLoopback == 0 {
		t.Fatal("persistent direct test requires an isolated loopback network", err)
	}
	addr := netip.MustParseAddr("8.8.8.8")
	origin, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(addr, 443)))
	if err != nil {
		t.Fatal(err)
	}
	f := scopedComparisonNativeConfiguredFixture(t, "tls", nil, addr, scopedComparisonNativeOptions{
		directOrigin: origin, selectedRoot: "DIRECT", ruleSuffix: "rules:\n  - DOMAIN,{{HOST}},local-proxy\n  - MATCH,REJECT\n",
	})
	completePersistentScopedComparison(t, f)
	record := persistentScopedPublicCycle(t, f, &pb.RuntimeScopedPersistentPermissionIntent{
		WithinOriginalGroup: proto.Bool(false), AllowSelectedOtherRoot: proto.Bool(true),
		DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(true),
	}, "DIRECT", "")
	uses := record.GetScopedRecentUses()
	if len(uses) != 1 || uses[0].GetRecordId() != record.RecordId || len(uses[0].AdapterChain) != 1 || uses[0].AdapterChain[0] != "DIRECT" || uses[0].DownloadBytes == 0 {
		t.Fatalf("revoked record lost its one direct connection: %+v", uses)
	}
	proxyCalls := f.bad.Load()
	body, m, err := scopedComparisonFutureTLS(t, f, addr)
	if err == nil || len(body) != 0 || m.RouteScopedExecution != nil || m.RouteMatchedAdapter != "local-proxy" || m.RouteRuleFingerprint != f.p.facts.Rule.RuleFingerprint {
		t.Fatalf("next connection did not return to the original failing proxy: %v %+v", err, m)
	}
	if f.bad.Load() != proxyCalls+1 || f.originCalls.Load() != 2 || f.good.Load() != 0 || len(DrainRuntimePersistentRepairScopedUses(128)) != 0 {
		t.Fatal("unexpected proxy, TLS origin or repair use after revocation", f.bad.Load(), f.originCalls.Load(), f.good.Load())
	}
}
