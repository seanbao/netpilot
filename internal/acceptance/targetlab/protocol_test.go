//go:build linux

package targetlab

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	quic "github.com/metacubex/quic-go"
	mtls "github.com/metacubex/tls"
)

func startProtocolTestLab(t *testing.T) *Lab {
	t.Helper()
	lab, err := Start(Config{EnableExtended: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lab.Close() })
	return lab
}

func protocolTestTarget(t *testing.T, lab *Lab, protocol, family, name string) ProtocolTarget {
	t.Helper()
	for _, target := range lab.Manifest().ProtocolTargets {
		if target.Protocol == protocol && target.AddressFamily == family && target.Name == name && target.Scope == "calibration" {
			return target
		}
	}
	t.Fatalf("missing protocol target: %s/%s/%s", protocol, family, name)
	return ProtocolTarget{}
}

func awaitProtocolEvidence(t *testing.T, lab *Lab, predicate func(ProtocolEvidence) bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if predicate(lab.ProtocolEvidence()) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("protocol receipt did not arrive")
}

func TestSOCKSUDPAssociationsPinPeersAndForwardEachRequestOnce(t *testing.T) {
	lab := startProtocolTestLab(t)
	manifest := lab.Manifest()
	target := protocolTestTarget(t, lab, "udp_receipt", "ipv4", "health")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	first, err := newProtocolCalibrationPacket(ctx, manifest, target, true, &packetTrace{})
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := newProtocolCalibrationPacket(ctx, manifest, target, true, &packetTrace{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	send := func(packet *calibrationPacketConn) ProtocolResponse {
		id := "cal-" + randomIdentity()
		request, _ := json.Marshal(udpRequest{manifest.RunID, id})
		if _, err := packet.WriteTo(request, packet.remote); err != nil {
			t.Fatal(err)
		}
		wire := make([]byte, 8192)
		n, _, err := packet.ReadFrom(wire)
		if err != nil {
			t.Fatal(err)
		}
		var response ProtocolResponse
		if json.Unmarshal(wire[:n], &response) != nil || !validateProtocolResponse(manifest, target, id, "CONTROLLED_PROXY", response) {
			t.Fatal("invalid UDP response")
		}
		return response
	}
	one, two, again := send(first), send(second), send(second)
	if one.AssociationID == two.AssociationID || one.FlowID == two.FlowID || one.SessionID == two.SessionID || two.FlowID != again.FlowID || two.SessionID != again.SessionID {
		t.Fatal("associations merged or a stable UDP flow was split")
	}
	address, _ := encodeSOCKSAddress(protocolAuthority(target))
	payload, _ := json.Marshal(udpRequest{manifest.RunID, "cal-" + randomIdentity()})
	packet := append(append([]byte{0, 0, 0}, address...), payload...)
	foreign, err := net.DialUDP("udp4", nil, second.conn.RemoteAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer foreign.Close()
	if _, err = foreign.Write(packet); err != nil {
		t.Fatal(err)
	}
	fragment := append([]byte(nil), packet...)
	fragment[2] = 1
	if _, err = second.conn.Write(fragment); err != nil {
		t.Fatal(err)
	}
	unknown, _ := encodeSOCKSAddress("unknown.example:9")
	if _, err = second.conn.Write(append(append([]byte{0, 0, 0}, unknown...), payload...)); err != nil {
		t.Fatal(err)
	}
	awaitProtocolEvidence(t, lab, func(e ProtocolEvidence) bool {
		return e.RejectedPeers == 1 && e.RejectedFragments == 1 && e.RejectedAuthorities == 1
	})
	first.control.Close()
	awaitProtocolEvidence(t, lab, func(e ProtocolEvidence) bool {
		for _, a := range e.Associations {
			if a.AssociationID == one.AssociationID && a.Outcome == "closed" {
				return true
			}
		}
		return false
	})
	evidence := lab.ProtocolEvidence()
	forwarded, received := 0, 0
	for _, d := range evidence.Datagrams {
		if d.Stage == "proxy_forwarded" {
			forwarded++
		}
		if d.Stage == "source_received" {
			received++
		}
	}
	if len(evidence.Receipts) != 3 || forwarded != 3 || received != 3 {
		t.Fatalf("UDP was duplicated or a foreign packet escaped: replies=%d forwarded=%d received=%d", len(evidence.Receipts), forwarded, received)
	}
}

func TestHTTP3RejectsWrongCAAndHostnameWithoutApplicationReceipt(t *testing.T) {
	lab := startProtocolTestLab(t)
	target := protocolTestTarget(t, lab, "http3_quic", "ipv4", "health")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	other := startTestLab(t)
	wrongCA := lab.Manifest()
	wrongCA.CA = other.Manifest().CA
	if _, _, err := exchangeProtocolCalibration(ctx, wrongCA, target, "cal-"+randomIdentity(), false, &packetTrace{}); err == nil {
		t.Fatal("HTTP3 accepted unrelated CA")
	}
	packet, err := newProtocolCalibrationPacket(ctx, lab.Manifest(), target, false, &packetTrace{})
	if err != nil {
		t.Fatal(err)
	}
	defer packet.Close()
	roots, err := calibrationRoots(lab.Manifest())
	if err != nil {
		t.Fatal(err)
	}
	connection, err := quic.Dial(ctx, packet, packet.remote, &mtls.Config{RootCAs: roots, ServerName: "wrong.targetlab.test", NextProtos: []string{"h3"}, MinVersion: mtls.VersionTLS13}, &quic.Config{Versions: []quic.Version{quic.Version1}, DisablePathMTUDiscovery: true})
	if err == nil {
		connection.CloseWithError(0, "")
		t.Fatal("QUIC accepted wrong TLS hostname")
	}
	if len(lab.ProtocolEvidence().Receipts) != 0 {
		t.Fatal("TLS failure became application receipt")
	}
}

func TestHTTP3SourceTraceRetainsDuplicatePacketsBeforeParsing(t *testing.T) {
	lab := startProtocolTestLab(t)
	target := protocolTestTarget(t, lab, "http3_quic", "ipv4", "health")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	packet, err := newProtocolCalibrationPacket(ctx, lab.Manifest(), target, false, &packetTrace{})
	if err != nil {
		t.Fatal(err)
	}
	defer packet.Close()
	// Not a valid QUIC request. Both received datagrams must remain visible even
	// when the protocol stack rejects them before any application receipt.
	payload := []byte("duplicate-opaque-quic-packet")
	for i := 0; i < 2; i++ {
		if _, err := packet.WriteTo(payload, packet.remote); err != nil {
			t.Fatal(err)
		}
	}
	awaitProtocolEvidence(t, lab, func(e ProtocolEvidence) bool { return len(e.Datagrams) >= 2 })
	evidence := lab.ProtocolEvidence()
	if evidence.DatagramTraceVersion != 2 || evidence.Dropped != 0 || len(evidence.Datagrams) != 2 || len(evidence.Receipts) != 0 {
		t.Fatalf("source packet trace lost or hid a duplicate: %+v", evidence)
	}
	for i, receipt := range evidence.Datagrams {
		if receipt.Stage != "source_received" || receipt.Protocol != "http3_quic" ||
			receipt.Authority != protocolAuthority(target) || receipt.PayloadSHA256 != hash(payload) ||
			receipt.PayloadBytes != len(payload) || receipt.Sequence != uint64(i+1) || receipt.ObservedAt.IsZero() {
			t.Fatalf("source packet identity mismatch: %+v", receipt)
		}
	}
}

func TestProtocolCloseReleasesIPv6UDPAndAssociationResources(t *testing.T) {
	lab := startProtocolTestLab(t)
	target := protocolTestTarget(t, lab, "udp_receipt", "ipv6", "health")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, _, err := exchangeProtocolCalibration(ctx, lab.Manifest(), target, "cal-"+randomIdentity(), true, &packetTrace{}); err != nil {
		t.Fatal(err)
	}
	addresses := map[string]string{}
	lab.extended.mu.Lock()
	for resource := range lab.extended.resources {
		switch endpoint := resource.(type) {
		case net.Listener:
			addresses["tcp|"+endpoint.Addr().String()] = "tcp"
		case net.PacketConn:
			addresses["udp|"+endpoint.LocalAddr().String()] = "udp"
		}
	}
	lab.extended.mu.Unlock()
	if err := lab.Close(); err != nil {
		t.Fatal(err)
	}
	for key, transport := range addresses {
		address := strings.TrimPrefix(key, transport+"|")
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			t.Fatal(err)
		}
		family := "6"
		if net.ParseIP(host).To4() != nil {
			family = "4"
		}
		if transport == "tcp" {
			listener, err := net.Listen(transport+family, address)
			if err != nil {
				t.Fatalf("TCP resource retained %s: %v", address, err)
			}
			listener.Close()
		} else {
			listener, err := net.ListenPacket(transport+family, address)
			if err != nil {
				t.Fatalf("UDP resource retained %s: %v", address, err)
			}
			listener.Close()
		}
	}
}
func TestProtocolsDualStackMatrixPreservesTCPBaseline(t *testing.T) {
	lab := startProtocolTestLab(t)
	// The default IPv6 interface remains ::1. Private origins must retain
	// that exact bind while their advertised authority stays a distinct port.
	seenPrivate := map[*protocolDestination]bool{}
	for _, destination := range lab.extended.destinations {
		if !destination.private || seenPrivate[destination] {
			continue
		}
		seenPrivate[destination] = true
		host, backendPort, err := net.SplitHostPort(destination.backend)
		if err != nil {
			t.Fatal(err)
		}
		wanted := "127.0.0.1"
		if destination.target.AddressFamily == "ipv6" {
			wanted = "::1"
		}
		_, authorityPort, err := net.SplitHostPort(destination.authority)
		if err != nil || !net.ParseIP(host).Equal(net.ParseIP(wanted)) || backendPort == authorityPort {
			t.Fatalf("private backend bind or separate authority-port fence changed: family=%s backend=%s authority=%s", destination.target.AddressFamily, destination.backend, destination.authority)
		}
	}
	if len(seenPrivate) != 10 {
		t.Fatalf("expected all default private protocol origins, got %d", len(seenPrivate))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	baseline, err := Calibrate(ctx, lab)
	if err != nil || !baseline.Passed || len(baseline.Attempts) != 10 {
		t.Fatalf("TCP baseline regressed: %+v %v", baseline, err)
	}
	report, err := CalibrateProtocols(ctx, lab)
	if err != nil || !report.Passed {
		for _, attempt := range report.Attempts {
			if !attempt.ConditionConfirmed {
				t.Errorf("unconfirmed: %+v", attempt)
			}
		}
		t.Fatalf("protocol matrix failed: %v status=%s", err, report.Status)
	}
	if len(report.Attempts) != 30 {
		t.Fatalf("expected true IPv4+IPv6/UDP/HTTP3 matrix, attempts=%d capabilities=%+v", len(report.Attempts), report.Capabilities)
	}
	successes := 0
	for _, attempt := range report.Attempts {
		if attempt.Success {
			successes++
			if attempt.BodyBytes == 0 || attempt.SessionID == "" {
				t.Fatalf("missing full reply/session: %+v", attempt)
			}
			if attempt.Protocol != "udp_receipt" && attempt.BodyBytes < 4096 {
				t.Fatalf("HTTP response incomplete: %+v", attempt)
			}
		} else if attempt.Protocol != "https_tcp" && attempt.MatchedWireSHA256 == "" {
			t.Fatalf("timeout claimed without wire receipt: %+v", attempt)
		}
	}
	if successes != 20 {
		t.Fatalf("successful matrix cells=%d", successes)
	}
	evidence := lab.ProtocolEvidence()
	if len(evidence.Receipts) != 20 || evidence.Dropped != 0 {
		t.Fatalf("receipt count/loss wrong: %d/%d", len(evidence.Receipts), evidence.Dropped)
	}
	for _, receipt := range evidence.Receipts {
		if receipt.Response.Scope != "calibration" || !strings.HasPrefix(receipt.Response.RequestID, "cal-") {
			t.Fatal("calibration wrote business receipt")
		}
		if receipt.Response.AddressFamily == "ipv6" {
			host, _, err := net.SplitHostPort(receipt.Response.ObservedLocal)
			if err != nil || net.ParseIP(host).To4() != nil {
				t.Fatalf("IPv6 label used IPv4 socket: %+v", receipt)
			}
		}
	}
}
func TestProtocolsCalibrationNeverDialsBusinessTargets(t *testing.T) {
	lab := startProtocolTestLab(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, target := range lab.Manifest().ProtocolTargets {
		if target.Scope != "business" {
			continue
		}
		for _, proxy := range []bool{false, true} {
			_, _, err := exchangeProtocolCalibration(ctx, lab.Manifest(), target, "cal-"+strings.Repeat("a", 32), proxy, &packetTrace{})
			if err == nil {
				t.Fatal("protocol calibration entered business target")
			}
		}
	}
	if len(lab.ProtocolEvidence().Receipts) != 0 {
		t.Fatal("business receipt fabricated")
	}
}
func TestProtocolsDisabledReportNotRun(t *testing.T) {
	lab := startTestLab(t)
	report, err := CalibrateProtocols(context.Background(), lab)
	if err != nil || report.Status != "not_run" || report.Passed || report.DeviceValidation != "not_run" {
		t.Fatalf("disabled protocols claimed acceptance: %+v %v", report, err)
	}
}

func TestProtocolDNSKeepsAddressFamiliesAndNativeHealth(t *testing.T) {
	lab := startProtocolTestLab(t)
	manifest := lab.Manifest()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	v4 := protocolTestTarget(t, lab, "udp_receipt", "ipv4", "health")
	v6 := protocolTestTarget(t, lab, "http3_quic", "ipv6", "health")
	for _, dnsAddress := range manifest.DNSAddresses {
		resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "udp", dnsAddress)
		}}
		for _, check := range []struct{ url, network, want string }{{v4.URL, "ip4", "127.0.0.1"}, {v6.URL, "ip6", "::1"}, {manifest.HealthURL, "ip4", "127.0.0.1"}} {
			parsed, err := url.Parse(check.url)
			if err != nil {
				t.Fatal(err)
			}
			addresses, err := resolver.LookupNetIP(ctx, check.network, parsed.Hostname())
			if err != nil || len(addresses) != 1 || addresses[0].String() != check.want {
				t.Fatalf("DNS family/native health changed: %s %s addresses=%v err=%v", dnsAddress, check.network, addresses, err)
			}
		}
	}
}
func TestSOCKS5RetainsNativeTCPHealthEndpoint(t *testing.T) {
	lab := startProtocolTestLab(t)
	manifest := lab.Manifest()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	roots, err := calibrationRoots(manifest)
	if err != nil {
		t.Fatal(err)
	}
	transport, err := NewCalibrationTransport(manifest, false)
	if err != nil {
		t.Fatal(err)
	}
	defer transport.CloseIdleConnections()
	transport.Proxy = nil
	transport.TLSClientConfig.RootCAs = roots
	for _, family := range []string{"ipv4", "ipv6"} {
		transport.DialContext = func(ctx context.Context, _, authority string) (net.Conn, error) {
			conn, _, err := openCalibrationSOCKS(ctx, manifest.SOCKS5Addresses[family], 1, authority, &packetTrace{})
			return conn, err
		}
		request, err := http.NewRequestWithContext(ctx, "HEAD", manifest.HealthURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := transport.RoundTrip(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 200 {
			t.Fatalf("native health status=%d", response.StatusCode)
		}
		transport.CloseIdleConnections()
	}
	receipts, _ := lab.Receipts()
	if len(receipts) != 2 || receipts[0].Response.Scope != "health_check" || receipts[0].Response.Egress != "CONTROLLED_PROXY" || receipts[1].Response.Scope != "health_check" || receipts[1].Response.Egress != "CONTROLLED_PROXY" {
		t.Fatalf("native health evidence changed: %+v", receipts)
	}
}
