package mihomo

import (
	"context"
	"crypto/sha256"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// Native routing still sees the DNS name, but the mapping owner can no
// longer attest it. This mirrors an expired redir-host reverse lookup.
type scopedStaleHostMapper struct {
	resolver.Enhancer
	host string
}

func (m *scopedStaleHostMapper) FakeIPEnabled() bool                    { return false }
func (m *scopedStaleHostMapper) MappingEnabled() bool                   { return true }
func (m *scopedStaleHostMapper) IsFakeIP(netip.Addr) bool               { return false }
func (m *scopedStaleHostMapper) FindHostByIP(netip.Addr) (string, bool) { return m.host, true }
func (m *scopedStaleHostMapper) FindHostMappingByIP(netip.Addr) resolver.HostMappingEvidence {
	return resolver.HostMappingEvidence{Host: m.host, Source: "dns", Confidence: "expired", DNSValidUntilUnixMS: time.Now().Add(-time.Second).UnixMilli()}
}

func assertStaleDeclaration(t *testing.T, actual tunnel.RouteResolution, selectRoute func(context.Context, tunnel.RouteResolution) (tunnel.RouteResolutionSelection, bool)) {
	t.Helper()
	for _, confidence := range []string{"expired", "conflicted", "missing", "unverified", "corroborated"} {
		r := actual
		r.Host, r.HostSource, r.HostConfidence = strings.ToUpper(r.Host)+".", "dns", confidence
		r.DNSValidUntilUnixMS = time.Now().Add(-time.Second).UnixMilli()
		if result, declared := selectRoute(t.Context(), r); !declared || result.ScopedExecution != nil {
			t.Errorf("%s DNS mapping lost declaration or granted execution", confidence)
		}
		r.Host = "unrelated.example.org"
		if _, declared := selectRoute(t.Context(), r); declared {
			t.Fatal("different domain borrowed denial")
		}
		r.Host, r.DestinationPort = actual.Host, actual.DestinationPort+1
		if _, declared := selectRoute(t.Context(), r); declared {
			t.Fatal("different port borrowed denial")
		}
	}
}

func TestScopedPersistentExpiredMappingBlocksBroaderGrant(t *testing.T) {
	f, p := persistentScopedActualFixture(t)
	read := persistentScopedActualApply(t, f, p, 91903)
	holder := persistentScopedActualInstall(t, f, read, nil)
	if !holder.Installed() {
		t.Fatal("missing saved directive")
	}
	assertStaleDeclaration(t, f.p.observed.native.Facts().Resolution, selectPersistentTargetScopedRoute)
}

func TestScopedTemporaryExpiredMappingKeepsOriginalInsteadOfGroup(t *testing.T) {
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	f, observed, grant := temporaryScopedRealFixture(t, socks)
	temporaryScopedRealApply(t, f, observed, grant, 49641)
	next, _ := temporaryScopedRealCollection(t, f, observed)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), next, nil); err != nil {
		t.Fatal(err)
	}
	n := observed.dns.source
	planning := ScopedEnhancementPlanningContext{Network: routing.NetworkContext{AndroidNetworkGeneration: n.AndroidNetworkGeneration, Generation: n.NetworkGeneration, DNSEpoch: n.DNSEpoch, RouteEpoch: 1, Transport: routing.NetworkTransportWiFi, IPv4Available: true}}
	scopedMigrationRefresh(t, f, planning, nil)
	if !next.private.allocationCurrent() {
		t.Fatal("temporary policy inactive before test")
	}
	assertStaleDeclaration(t, observed.native.Facts().Resolution, selectTemporaryTargetScopedRoute)
	old := resolver.DefaultHostMapper
	resolver.DefaultHostMapper = &scopedStaleHostMapper{host: observed.target.Identity.Value}
	t.Cleanup(func() { resolver.DefaultHostMapper = old })
	// The address is carried only by the local SOCKS proxy. It never dials
	// anything other than this fixture's own loopback HTTP server.
	body, m, err := scopedTCPExchangeDestination(t, "", 80, netip.MustParseAddr("8.8.8.8"))
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteTargetHostConfidence != "expired" || m.Host != observed.target.Identity.Value {
		t.Fatal("expired mapping did not preserve the original socket", m, err)
	}
	uses, observations := DrainRuntimeTemporaryTargetScopedUses(128), DrainScopedEnhancementTCPOutcomes(64)
	if m.RouteScopedExecution != nil || len(uses) != 0 || len(observations) != 0 {
		t.Fatalf("exact temporary directive fell through: scoped=%t temporary=%d group=%d", m.RouteScopedExecution != nil, len(uses), len(observations))
	}
	// Losing one mapping cannot revoke the directive or promote a group.
	// The next request carries its own explicit, trusted hostname.
	resolver.DefaultHostMapper = old
	body, m, err = temporaryScopedExchange(t)
	uses = DrainRuntimeTemporaryTargetScopedUses(128)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil ||
		len(uses) != 1 || strings.Join(uses[0].Facts().AdapterChain, "/") != "healthy-alt/Review" ||
		len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
		t.Fatal("fresh explicit host failed to reclaim only its own directive", err, len(uses))
	}
}

func TestScopedAuthorizedMatchLocalTargetOnlyKeepsOriginal(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	ordinal := uint32(2)
	scopedMigrationInstall(t, f, planning, &ordinal, 49642)
	// Both requests arrive with only a hostname. Match sees its actual
	// destination after hosts resolution, independent of the proxy endpoint.
	const host = "scope.example"
	originalHosts := resolver.DefaultHosts
	t.Cleanup(func() { resolver.DefaultHosts = originalHosts })
	mapHost := func(address netip.Addr) {
		t.Helper()
		resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
		if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{address}}); err != nil {
			t.Fatal(err)
		}
	}
	local := netip.MustParseAddr("127.0.0.1")
	mapHost(local)
	if body, m, err := scopedTCPExchangeDestination(t, host, 80, netip.Addr{}); err == nil || len(body) != 0 || m.DstIP != local || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != 0 || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
		t.Fatal("local destination received an authorized alternate", err)
	}
	documentation := netip.MustParseAddr("198.51.100.10")
	mapHost(documentation)
	body, m, err := scopedTCPExchangeDestination(t, host, 80, netip.Addr{})
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.DstIP != documentation || m.RouteScopedExecution == nil || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		t.Fatal("non-local test address failed to use the same rule's alternate", err)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) != 3 || rows[0].Facts().Kind != "adapter_error" || rows[0].Facts().ErrorKind != "connection_refused" || rows[0].Facts().Query.BindingOrdinal != ordinal {
		t.Fatal("missing exact MATCH refusal and fallback", len(rows))
	}
}
