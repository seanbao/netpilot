package tunnel

import (
	"context"
	"net"
	"net/netip"
	"testing"

	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/sniffer"
	C "github.com/metacubex/mihomo/constant"
	CS "github.com/metacubex/mihomo/constant/sniffer"
)

type dnsObservedPoolMapper struct {
	*targetLegacyMapper
	pool *fakeip.Pool
}

func (m *dnsObservedPoolMapper) FindHostByIP(ip netip.Addr) (string, bool) {
	return m.pool.LookBack(ip)
}
func (m *dnsObservedPoolMapper) FindHostMappingByIP(ip netip.Addr) resolver.HostMappingEvidence {
	host, confidence := m.pool.LookBackVerified(ip)
	return resolver.HostMappingEvidence{Host: host, Source: "fake_ip", Confidence: confidence, DestinationIsFakeIP: true}
}

func TestPreMatchDNSObservationMissingFakeMappingRecoveryDoesNotInventHost(t *testing.T) {
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 10})
	if err != nil {
		t.Fatal(err)
	}
	mapper := &dnsObservedPoolMapper{targetLegacyMapper: &targetLegacyMapper{fake: true}, pool: pool}
	installTargetMappingTestState(t, mapper)
	var events []resolver.DNSObservation
	_ = resolver.SetDNSObserver(func(o resolver.DNSObservation) { events = append(events, o) })
	defer resolver.ClearDNSObserver()
	ip := pool.Lookup("original.controlled.test")
	if err := pool.FlushFakeIP(); err != nil {
		t.Fatal(err)
	}
	metadata := &C.Metadata{NetWork: C.TCP, Type: C.TUN, DstIP: ip, DstPort: 80}
	if err := preHandleMetadata(metadata); err == nil {
		t.Fatal("native missing mapping accepted")
	}
	failure := events[len(events)-1]
	if failure.Outcome != "failed" || failure.FailureKind != "fake_ip_mapping_missing" || failure.Host != "" || failure.HostConfidence != "missing" || !failure.DestinationIsFakeIP || failure.CorrelationKind != "original_address" {
		t.Fatalf("pre-match failure invented target or lost mapping: %+v", failure)
	}
	if next := pool.Lookup("new-owner.controlled.test"); next != ip {
		t.Fatalf("fixture did not reassign same address: %v vs %v", next, ip)
	}
	metadata = &C.Metadata{NetWork: C.TCP, Type: C.TUN, DstIP: ip, DstPort: 80}
	if err := preHandleMetadata(metadata); err != nil {
		t.Fatal(err)
	}
	recovery := events[len(events)-1]
	if recovery.Outcome != "prepared" || recovery.Host != "new-owner.controlled.test" || recovery.DNSValidUntilUnixMS != 0 || recovery.HostConfidence != "current_mapping" || recovery.CorrelationKey != failure.CorrelationKey || recovery.OperationID == failure.OperationID {
		t.Fatalf("current mapping recovery evidence lost: %+v", recovery)
	}
}

func TestPreMatchDNSObservationRealHTTPBytesRecoverMissingFakeMapping(t *testing.T) {
	mapper := &targetEvidenceMapper{&targetLegacyMapper{fake: true}, resolver.HostMappingEvidence{Source: "fake_ip", Confidence: "missing", DestinationIsFakeIP: true}}
	installTargetMappingTestState(t, mapper)
	var events []resolver.DNSObservation
	_ = resolver.SetDNSObserver(func(o resolver.DNSObservation) { events = append(events, o) })
	defer resolver.ClearDNSObserver()
	metadata := &C.Metadata{NetWork: C.TCP, Type: C.TUN, DstIP: netip.MustParseAddr("198.18.0.4"), DstPort: 80}
	err, ctx := preHandleMetadataObserved(metadata)
	if err == nil {
		t.Fatal("missing mapping did not fail")
	}
	failure := events[len(events)-1]
	dispatcher, err := sniffer.NewDispatcher(&sniffer.Config{Enable: true, ParsePureIp: true, Sniffers: map[CS.Type]sniffer.SnifferConfig{CS.HTTP: {OverrideDest: true}}})
	if err != nil {
		t.Fatal(err)
	}
	reader, writer := net.Pipe()
	defer reader.Close()
	defer writer.Close()
	writeDone := make(chan error, 1)
	go func() {
		_, err := writer.Write([]byte("GET /private?secret=not-recorded HTTP/1.1\r\nHost: recovered.controlled.test\r\n\r\n"))
		writeDone <- err
	}()
	buffered := N.NewBufferedConn(reader)
	if !observePreMatchSniff(ctx, metadata, func() bool { return dispatcher.TCPSniff(buffered, metadata) }) {
		t.Fatal("native HTTP sniffer did not recover")
	}
	if err := <-writeDone; err != nil {
		t.Fatal(err)
	}
	recovery := events[len(events)-1]
	if recovery.Outcome != "host_recovered" || recovery.ParentOperationID != failure.OperationID || recovery.CorrelationKey != failure.CorrelationKey || recovery.Host != "recovered.controlled.test" || recovery.HostSource != "sniffed" || recovery.HostConfidence != "observed" || !recovery.DestinationIsFakeIP || recovery.OriginalIP != "198.18.0.4" {
		t.Fatalf("native sniff recovery not linked: %+v", recovery)
	}
}

func TestPreMatchDNSObservationUnverifiedMappingKeepsNativeRoute(t *testing.T) {
	mapper := &targetEvidenceMapper{&targetLegacyMapper{host: "expired.test"}, resolver.HostMappingEvidence{Host: "expired.test", Source: "dns", Confidence: "expired", DNSValidUntilUnixMS: 10}}
	installTargetMappingTestState(t, mapper)
	var last resolver.DNSObservation
	_ = resolver.SetDNSObserver(func(o resolver.DNSObservation) { last = o })
	defer resolver.ClearDNSObserver()
	metadata := &C.Metadata{NetWork: C.UDP, DstIP: netip.MustParseAddr("192.0.2.80"), DstPort: 443}
	if err := preHandleMetadata(metadata); err != nil || metadata.Host != "expired.test" {
		t.Fatalf("native routing changed: %v %+v", err, metadata)
	}
	if last.Outcome != "identity_unverified" || last.FailureKind != "" || last.DNSValidUntilUnixMS != 10 {
		t.Fatalf("unverified mapping became node failure: %+v", last)
	}
	// A failed sniff exposes only the native boolean, not an invented DNS error.
	observePreMatchSniff(context.Background(), metadata, func() bool { return false })
	if last.Outcome != "unresolved" || last.FailureKind != "sniff_no_host" {
		t.Fatalf("wrong sniff API fact: %+v", last)
	}
}

func TestUDPAddressOnlyDoesNotProduceDNSHistory(t *testing.T) {
	mapper := &targetEvidenceMapper{&targetLegacyMapper{}, resolver.HostMappingEvidence{Source: "destination_ip", Confidence: "missing"}}
	installTargetMappingTestState(t, mapper)
	var rows []resolver.DNSObservation
	if err := resolver.SetDNSObserver(func(row resolver.DNSObservation) { rows = append(rows, row) }); err != nil {
		t.Fatal(err)
	}
	defer resolver.ClearDNSObserver()
	for _, address := range []string{"192.0.2.12", "2001:db8::4"} {
		for i := 0; i < 128; i++ {
			m := &C.Metadata{NetWork: C.UDP, DstIP: netip.MustParseAddr(address), DstPort: 32000 + uint16(i)}
			if err := preHandleMetadata(m); err != nil || m.DstIP.String() != address || m.RouteTargetHostSource != "destination_ip" || m.RouteTargetHostConfidence != "missing" {
				t.Fatal("literal route changed", err)
			}
		}
	}
	if len(rows) != 0 {
		t.Fatalf("bare IP created %d DNS events", len(rows))
	}
	checkPair := func() {
		t.Helper()
		if len(rows) != 2 || rows[0].Stage != "started" || rows[1].Stage != "completed" || rows[0].OperationID == "" || rows[0].OperationID != rows[1].OperationID || rows[0].StartedUnixNS != rows[1].StartedUnixNS {
			t.Fatal("lost mapping provenance", rows)
		}
		rows = nil
	}
	addr := netip.MustParseAddr("192.0.2.12")
	for _, conf := range []string{"expired", "conflicted", "corroborated"} {
		mapper.evidence = resolver.HostMappingEvidence{Source: "dns", Confidence: conf, Host: "mapped.example", DNSValidUntilUnixMS: 88}
		mapper.host = "mapped.example"
		m := &C.Metadata{NetWork: C.UDP, DstIP: addr, DstPort: 53}
		if err := preHandleMetadata(m); err != nil || m.Host != mapper.host || m.RouteTargetHostConfidence != conf {
			t.Fatal("mapped route changed", err)
		}
		checkPair()
	}
	mapper.host = ""
	mapper.fake = true
	mapper.evidence = resolver.HostMappingEvidence{Source: "fake_ip", Confidence: "missing", DestinationIsFakeIP: true}
	if err := preHandleMetadata(&C.Metadata{NetWork: C.UDP, DstIP: addr, DstPort: 53}); err == nil {
		t.Fatal("unexpectedly trusted fake IP")
	}
	if len(rows) != 2 || rows[1].FailureKind != "fake_ip_mapping_missing" {
		t.Fatal("lost actual failure")
	}
	checkPair()
}
