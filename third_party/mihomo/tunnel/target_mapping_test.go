package tunnel

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/sniffer"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	CS "github.com/metacubex/mihomo/constant/sniffer"
	RC "github.com/metacubex/mihomo/rules/common"
)

type targetLegacyMapper struct {
	resolver.Enhancer
	host string
	fake bool
}

func (m *targetLegacyMapper) FakeIPEnabled() bool                    { return m.fake }
func (m *targetLegacyMapper) MappingEnabled() bool                   { return true }
func (m *targetLegacyMapper) IsFakeIP(netip.Addr) bool               { return m.fake }
func (m *targetLegacyMapper) FindHostByIP(netip.Addr) (string, bool) { return m.host, m.host != "" }

type targetEvidenceMapper struct {
	*targetLegacyMapper
	evidence resolver.HostMappingEvidence
}

func (m *targetEvidenceMapper) FindHostMappingByIP(netip.Addr) resolver.HostMappingEvidence {
	return m.evidence
}

func installTargetMappingTestState(t *testing.T, mapper resolver.Enhancer) {
	t.Helper()
	oldMapper, oldHosts, oldUseSystemHosts := resolver.DefaultHostMapper, resolver.DefaultHosts, resolver.UseSystemHosts
	resolver.DefaultHostMapper = mapper
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	resolver.UseSystemHosts = false
	t.Cleanup(func() {
		resolver.DefaultHostMapper, resolver.DefaultHosts, resolver.UseSystemHosts = oldMapper, oldHosts, oldUseSystemHosts
	})
}

func TestTargetMappingPreservesSyntheticAddressAndNativePreprocessing(t *testing.T) {
	fake := netip.MustParseAddr("198.18.0.4")
	mapper := &targetEvidenceMapper{&targetLegacyMapper{host: "alpha.example", fake: true}, resolver.HostMappingEvidence{Host: "alpha.example", Source: "fake_ip", Confidence: "current_mapping", DestinationIsFakeIP: true}}
	installTargetMappingTestState(t, mapper)
	metadata := &C.Metadata{NetWork: C.TCP, Type: C.TUN, DstIP: fake, DstPort: 443}
	if err := preHandleMetadata(metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Host != "alpha.example" || metadata.DstIP.IsValid() || metadata.DNSMode != C.DNSFakeIP {
		t.Fatalf("native fake preprocessing changed: %+v", metadata)
	}
	if metadata.RouteTargetOriginalIP != fake.String() || !metadata.RouteTargetDestinationIsFakeIP || metadata.RouteTargetHostSource != "fake_ip" || metadata.RouteTargetHostConfidence != "current_mapping" || metadata.RouteTargetDNSValidUntilUnixMS != 0 {
		t.Fatalf("fake mapping evidence lost: %+v", metadata)
	}
}

func TestTargetMappingExpiredConflictedAndUnknownDoNotGainConfidence(t *testing.T) {
	for _, confidence := range []string{"expired", "conflicted", "unverified"} {
		t.Run(confidence, func(t *testing.T) {
			ip := netip.MustParseAddr("8.8.8.8")
			mapper := &targetEvidenceMapper{&targetLegacyMapper{host: "alpha.example"}, resolver.HostMappingEvidence{Host: "alpha.example", Source: "dns", Confidence: confidence, DNSValidUntilUnixMS: 1000}}
			installTargetMappingTestState(t, mapper)
			metadata := &C.Metadata{NetWork: C.TCP, DstIP: ip, DstPort: 443}
			if err := preHandleMetadata(metadata); err != nil {
				t.Fatal(err)
			}
			if metadata.Host != "alpha.example" || metadata.DstIP != ip || metadata.DNSMode != C.DNSMapping || metadata.RouteTargetHostConfidence != confidence || metadata.RouteTargetDNSValidUntilUnixMS != 1000 {
				t.Fatalf("native route or untrusted evidence changed: %+v", metadata)
			}
		})
	}
	t.Run("legacy-mapper", func(t *testing.T) {
		installTargetMappingTestState(t, &targetLegacyMapper{host: "legacy.example"})
		metadata := &C.Metadata{NetWork: C.TCP, DstIP: netip.MustParseAddr("192.0.2.13"), DstPort: 443}
		if err := preHandleMetadata(metadata); err != nil {
			t.Fatal(err)
		}
		if metadata.Host != "legacy.example" || metadata.RouteTargetHostConfidence != "unverified" || metadata.RouteTargetHostSource != "unknown" || metadata.RouteTargetDNSValidUntilUnixMS != 0 {
			t.Fatalf("legacy mapper invented proof: %+v", metadata)
		}
	})
}

func TestTargetMappingReassignmentBetweenLookupsIsConflicted(t *testing.T) {
	mapper := &targetEvidenceMapper{&targetLegacyMapper{host: "old.example", fake: true}, resolver.HostMappingEvidence{Host: "new.example", Source: "fake_ip", Confidence: "current_mapping", DestinationIsFakeIP: true}}
	installTargetMappingTestState(t, mapper)
	metadata := &C.Metadata{NetWork: C.TCP, DstIP: netip.MustParseAddr("198.18.0.4"), DstPort: 443}
	if err := preHandleMetadata(metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Host != "old.example" || metadata.RouteTargetHostConfidence != "conflicted" || !metadata.RouteTargetDestinationIsFakeIP {
		t.Fatalf("new owner evidence joined to old routed host: %+v", metadata)
	}
}

func TestTargetMappingMissingFakeRecordRetainsFailureEvidence(t *testing.T) {
	mapper := &targetEvidenceMapper{&targetLegacyMapper{fake: true}, resolver.HostMappingEvidence{Source: "fake_ip", Confidence: "missing", DestinationIsFakeIP: true}}
	installTargetMappingTestState(t, mapper)
	metadata := &C.Metadata{NetWork: C.TCP, DstIP: netip.MustParseAddr("198.18.0.4"), DstPort: 443}
	if err := preHandleMetadata(metadata); err == nil {
		t.Fatal("missing fake mapping no longer fails native preprocessing")
	}
	if metadata.Host != "" || metadata.RouteTargetOriginalIP != "198.18.0.4" || metadata.RouteTargetHostConfidence != "missing" || !metadata.RouteTargetDestinationIsFakeIP {
		t.Fatalf("pre-match failure evidence lost: %+v", metadata)
	}
}

func TestTargetMappingExplicitHostCannotBorrowDifferentFakeOwner(t *testing.T) {
	mapper := &targetEvidenceMapper{&targetLegacyMapper{host: "mapping.example", fake: true}, resolver.HostMappingEvidence{Host: "mapping.example", Source: "fake_ip", Confidence: "current_mapping", DestinationIsFakeIP: true}}
	installTargetMappingTestState(t, mapper)
	metadata := &C.Metadata{NetWork: C.TCP, Host: "explicit.example", DstIP: netip.MustParseAddr("198.18.0.4"), DstPort: 443}
	if err := preHandleMetadata(metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Host != "explicit.example" || metadata.RouteTargetHostConfidence != "conflicted" {
		t.Fatalf("explicit host borrowed fake lease: %+v", metadata)
	}
}

func TestTargetMappingExplicitAliasAndSniffedHostOrigins(t *testing.T) {
	installTargetMappingTestState(t, nil)
	explicit := &C.Metadata{NetWork: C.TCP, Host: "explicit.example", DstPort: 443}
	if err := preHandleMetadata(explicit); err != nil {
		t.Fatal(err)
	}
	if explicit.RouteTargetHostSource != "explicit" || explicit.RouteTargetHostConfidence != "observed" {
		t.Fatalf("explicit origin missing: %+v", explicit)
	}
	if err := resolver.DefaultHosts.Insert("alias.example", resolver.HostValue{IsDomain: true, Domain: "actual.example"}); err != nil {
		t.Fatal(err)
	}
	alias := &C.Metadata{NetWork: C.TCP, Host: "alias.example", DstPort: 443}
	if err := preHandleMetadata(alias); err != nil {
		t.Fatal(err)
	}
	if alias.Host != "actual.example" || alias.RouteTargetHostSource != "hosts" {
		t.Fatalf("hosts alias source wrong: %+v", alias)
	}
	sniffed := &C.Metadata{NetWork: C.TCP, Host: "sniffed.example", SniffHost: "sniffed.example", DstPort: 443, RouteTargetDNSValidUntilUnixMS: 99999}
	updateRouteTargetSniffedHostEvidence(sniffed, "old.example")
	if sniffed.RouteTargetHostSource != "sniffed" || sniffed.RouteTargetHostConfidence != "observed" || sniffed.RouteTargetDNSValidUntilUnixMS != 0 {
		t.Fatalf("sniffed replacement borrowed DNS expiry: %+v", sniffed)
	}
}

func TestTargetMappingOldSniffHelperCannotConfirmUnchangedName(t *testing.T) {
	for _, network := range []C.NetWork{C.TCP, C.UDP} {
		for _, pair := range [][2]string{{"beta.example", "beta.example"}, {"BeTa.Example.", "beta.example"},
			{"", "beta.example"}, {"beta.example", ""}, {"beta.example", "other.example"}} {
			m := &C.Metadata{NetWork: network, Host: pair[0], SniffHost: pair[1],
				RouteTargetHostSource: "dns", RouteTargetHostConfidence: "conflicted", RouteTargetDNSValidUntilUnixMS: 12345,
				DstIP: netip.MustParseAddr("192.0.2.12"), RouteTargetOriginalIP: "198.18.0.4", RouteTargetDestinationIsFakeIP: true}
			before := *m
			updateRouteTargetSniffedHostEvidence(m, m.Host)
			if !reflect.DeepEqual(*m, before) {
				t.Fatalf("old helper alone promoted an unobserved name: network=%v host=%q sniff=%q", network, pair[0], pair[1])
			}
		}
	}
}

type targetSniffForceDomain string

func (host targetSniffForceDomain) MatchDomain(value string) bool {
	return sameRouteTargetHost(string(host), value)
}

type targetSniffRejectProxy struct{ routeResolutionTestProxy }

func (*targetSniffRejectProxy) DialContext(context.Context, *C.Metadata) (C.Conn, error) {
	return nil, errors.New("owned sniff fixture stops after the actual native match")
}

func TestTargetMappingRealTCPClientHelloConfirmsLogicalTargetOnlyAfterNativeSniff(t *testing.T) {
	for _, tc := range []struct {
		name, mapped, serverName, preset string
		enabled, fake, confirm           bool
		network                          C.NetWork
	}{
		{name: "same-conflicted-name", mapped: "beta.example", serverName: "beta.example", enabled: true, confirm: true, network: C.TCP},
		{name: "case-and-trailing-dot", mapped: "BeTa.Example.", serverName: "beta.example", enabled: true, confirm: true, network: C.TCP},
		{name: "fake-marker-preserved", mapped: "beta.example", serverName: "beta.example", enabled: true, fake: true, confirm: true, network: C.TCP},
		{name: "disabled-caller-preset-is-not-proof", mapped: "beta.example", serverName: "beta.example", preset: "alpha.example", network: C.TCP},
		{name: "real-ClientHello-without-SNI", mapped: "beta.example", serverName: "192.0.2.12", preset: "alpha.example", enabled: true, network: C.TCP},
		{name: "pure-public-IP-with-explicit-parser", serverName: "alpha.example", enabled: true, confirm: true, network: C.TCP},
		{name: "missing-fake-IP-preprocessing-is-not-confirmed", serverName: "alpha.example", enabled: true, fake: true, network: C.TCP},
		{name: "different-decoded-name", mapped: "beta.example", serverName: "alpha.example", enabled: true, confirm: true, network: C.TCP},
		{name: "UDP-metadata-cannot-use-TCP-confirmation", mapped: "beta.example", serverName: "alpha.example", enabled: true, network: C.UDP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			targetMappingClientHello(t, tc.mapped, tc.serverName, tc.preset, tc.enabled, tc.fake, tc.confirm, tc.network)
		})
	}
}

// The ordinary Native ingress receives a real crypto/tls ClientHello over its
// original pipe. REJECT ends the handshake without a remote dial or a TLS
// verification bypass; this test claims identity parsing, not TLS completion.
func targetMappingClientHello(t *testing.T, mapped, serverName, preset string, enabled, fake, confirm bool, network C.NetWork) {
	t.Helper()
	preserveAuthorityConfig(t)
	oldDispatcher, oldEnabled, oldStatus := snifferDispatcher, IsSniffing(), Status()
	t.Cleanup(func() {
		UpdateSniffer(oldDispatcher)
		SetSniffing(oldEnabled)
		switch oldStatus {
		case Running:
			OnRunning()
		case Inner:
			OnInnerLoading()
		default:
			OnSuspend()
		}
	})
	OnInnerLoading()
	UpdateProxies(map[string]C.Proxy{"REJECT": &targetSniffRejectProxy{routeResolutionTestProxy{name: "REJECT", adapterType: C.Reject}}}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
	const port = uint16(34722)
	dispatcher, err := sniffer.NewDispatcher(&sniffer.Config{Enable: enabled, ForceDnsMapping: true, ParsePureIp: true,
		ForceDomain: []C.DomainMatcher{targetSniffForceDomain("beta.example")},
		Sniffers:    map[CS.Type]sniffer.SnifferConfig{CS.TLS: {Ports: utils.IntRanges[uint16]{utils.NewRange(port, port)}, OverrideDest: false}}})
	if err != nil {
		t.Fatal(err)
	}
	UpdateSniffer(dispatcher)
	ip := netip.MustParseAddr("8.8.8.8")
	if fake {
		ip = netip.MustParseAddr("198.18.0.4")
	}
	until := time.Now().Add(time.Minute).UnixMilli()
	evidence := resolver.HostMappingEvidence{Host: mapped, Source: "dns", Confidence: "conflicted", DNSValidUntilUnixMS: until, DestinationIsFakeIP: fake}
	mapper := &targetEvidenceMapper{&targetLegacyMapper{host: mapped, fake: fake}, evidence}
	installTargetMappingTestState(t, mapper)
	m := &C.Metadata{Type: C.INNER, NetWork: network, DstIP: ip, DstPort: port, SniffHost: preset,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32101}
	if preset != "" {
		// Even forged caller labels must be replaced by native mapping evidence.
		m.RouteTargetHostSource, m.RouteTargetHostConfidence = "sniffed", "observed"
	}
	observed := make(chan RouteResolution, 1)
	SetRouteResolutionObserver(func(r RouteResolution) { observed <- r })
	client, ingress := net.Pipe()
	defer client.Close()
	defer ingress.Close()
	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	done := make(chan struct{})
	go func() { Tunnel.HandleTCPConn(ingress, m); close(done) }()
	tlsClient := tls.Client(client, &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12})
	if err := tlsClient.Handshake(); err == nil {
		t.Fatal("REJECT unexpectedly completed TLS")
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("original native ingress did not terminate")
	}
	var resolution RouteResolution
	select {
	case resolution = <-observed:
	default:
		t.Fatal("actual native rule match was not observed")
	}
	wantDestination := ip
	if fake && mapped != "" {
		wantDestination = netip.Addr{} // Original native fake-IP preprocessing, before sniffing.
	}
	if m.RouteTargetOriginalIP != ip.String() || m.RouteTargetDestinationIsFakeIP != fake || m.Host != mapped || m.DstIP != wantDestination {
		t.Fatalf("confirmation changed original destination provenance: %+v", m)
	}
	if confirm {
		identity := m.RouteTargetIdentity()
		if identity.Host != serverName || resolution.Host != serverName {
			t.Fatalf("actual SNI logical target disagrees with Native rule identity: nativeHost=%q sniffHost=%q identity=%+v resolution=%+v", m.Host, m.SniffHost, identity, resolution)
		}
		if m.SniffHost != serverName || m.RouteTargetHostSource != "sniffed" || m.RouteTargetHostConfidence != "observed" ||
			m.RouteTargetDNSValidUntilUnixMS != 0 || resolution.HostSource != "sniffed" || resolution.HostConfidence != "observed" || resolution.DNSValidUntilUnixMS != 0 {
			t.Fatalf("real SNI did not confirm the logical target of the original connection: metadata=%+v resolution=%+v", m, resolution)
		}
	} else if m.RouteTargetHostSource != "dns" || m.RouteTargetHostConfidence != "conflicted" || m.RouteTargetDNSValidUntilUnixMS != until ||
		resolution.HostSource != "dns" || resolution.HostConfidence != "conflicted" {
		t.Fatalf("unconfirmed target gained domain confidence: metadata=%+v resolution=%+v", m, resolution)
	}
	if !confirm && m.RouteTargetIdentity().Host != mapped {
		t.Fatalf("unverified caller or non-TCP sniff host became a logical target: %+v", m.RouteTargetIdentity())
	}
	if mapper.FindHostMappingByIP(ip) != evidence {
		t.Fatal("per-connection SNI confirmation changed the original DNS conflict")
	}
}

// Test-only bridge lets the external-package CONNECT test use the actual DNS
// service (which itself imports tunnel) and restore private sniffer state.
func PreserveSharedConnectTestState(t *testing.T) {
	preserveAuthorityConfig(t)
	oldDispatcher, oldSniff, oldStatus, oldProcess := snifferDispatcher, IsSniffing(), Status(), FindProcessMode()
	t.Cleanup(func() {
		UpdateSniffer(oldDispatcher)
		SetSniffing(oldSniff)
		SetFindProcessMode(oldProcess)
		switch oldStatus {
		case Running:
			OnRunning()
		case Inner:
			OnInnerLoading()
		default:
			OnSuspend()
		}
	})
	OnInnerLoading()
	SetFindProcessMode(process.FindProcessOff)
}

func TestSpeedPriorResolutionRequiresActualMappingAndLiteralOutbound(t *testing.T) {
	source := resolver.DNSObservationSource{CaptureID: strings.Repeat("1", 32), OwnerEpoch: "rm1:" + strings.Repeat("2", 32) + ":1", ArtifactSHA256: "sha256:" + strings.Repeat("a", 64), AndroidNetworkGeneration: 1, NetworkGeneration: 2, DNSEpoch: 3, NetworkContextID: "dns-network-v1:1:2", DNSContextID: "dns-network-v1:1:2:dns:3"}
	if err := resolver.SetDNSObservationSource(source); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resolver.ClearDNSObservationSource)
	ip := netip.MustParseAddr("8.8.8.8")
	mapper := &targetEvidenceMapper{&targetLegacyMapper{host: "client.example"}, resolver.HostMappingEvidence{Host: "client.example", Source: "dns", Confidence: "corroborated", DNSValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli(), TerminalCNAME: "terminal.example", TerminalCaptureID: source.CaptureID}}
	installTargetMappingTestState(t, mapper)
	m := &C.Metadata{NetWork: C.TCP, Type: C.TUN, DstIP: ip, DstPort: 443}
	if err := preHandleMetadata(m); err != nil {
		t.Fatal(err)
	}
	r := newRouteResolution(m, "DIRECT", nil, Rule, "")
	if alias, origin, family := r.SpeedPriorDestination(source.DNSContextID); alias != "terminal.example" || origin != ip.String() || family != "ipv4" {
		t.Fatal(alias, origin, family)
	}
	if alias, _, _ := r.SpeedPriorDestination("another DNS context"); alias != "" {
		t.Fatal("crossed DNS context")
	}
	expired := r
	expired.DNSValidUntilUnixMS = time.Now().UnixMilli()
	if alias, _, _ := expired.SpeedPriorDestination(source.DNSContextID); alias != "" {
		t.Fatal("expired witness")
	}
	replacement := source
	replacement.CaptureID = strings.Repeat("3", 32)
	if err := resolver.SetDNSObservationSource(replacement); err != nil {
		t.Fatal(err)
	}
	if alias, _, _ := r.SpeedPriorDestination(source.DNSContextID); alias != "" {
		t.Fatal("previous resolver capture supplied alias")
	}
	if err := resolver.SetDNSObservationSource(source); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var copy RouteResolution
	if err := json.Unmarshal(raw, &copy); err != nil {
		t.Fatal(err)
	}
	if a, b, c := copy.SpeedPriorDestination(source.DNSContextID); a != "" || b != "" || c != "" {
		t.Fatal("serialized route recreated private witness")
	}
	for _, mutate := range []func(*C.Metadata){
		func(m *C.Metadata) { m.RouteTargetDestinationIsFakeIP = true },
		func(m *C.Metadata) { m.DNSMode = C.DNSNormal; m.RouteTargetHostSource = "explicit" },
		func(m *C.Metadata) { m.RouteTargetHostConfidence = "conflicted" },
	} {
		changed := *m
		mutate(&changed)
		if a, o, _ := newRouteResolution(&changed, "DIRECT", nil, Rule, "").SpeedPriorDestination(source.DNSContextID); a != "" || o != "" {
			t.Fatal("unproved alias/origin", a, o)
		}
	}
}
