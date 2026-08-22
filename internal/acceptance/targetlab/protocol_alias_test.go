package targetlab

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"
)

func TestProtocolProxyAliasUsesOnlyDeclaredBusinessRelayTarget(t *testing.T) {
	lab, err := Start(Config{EnableExtended: true, ProtocolProxyAliasIPv4: "198.51.100.2"})
	if err != nil {
		t.Fatal(err)
	}
	defer lab.Close()
	manifest := lab.Manifest()
	var target ProtocolTarget
	for _, item := range manifest.ProtocolTargets {
		aliased := item.Scope == "business" && item.Name == "beta" && item.AddressFamily == "ipv4"
		if (item.AdvertiseIP == "198.51.100.2") != aliased {
			t.Fatal("alias escaped the declared relay-only scope")
		}
		if aliased && item.Protocol == "udp_receipt" {
			target = item
		}
	}
	if target.URL == "" {
		t.Fatal("missing alias target")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	host, port, _ := net.SplitHostPort(protocolAuthority(target))
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", manifest.DNSAddress)
	}}
	ips, err := resolver.LookupHost(ctx, host)
	if err != nil || len(ips) != 1 || ips[0] != target.AdvertiseIP {
		t.Fatalf("alias DNS: %v %v", ips, err)
	}
	trace := &packetTrace{}
	control, bound, err := openCalibrationSOCKS(ctx, manifest.SOCKS5Addresses["ipv4"], 3, "0.0.0.0:0", trace)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	relay, _ := net.ResolveUDPAddr("udp4", bound)
	conn, err := net.DialUDP("udp4", nil, relay)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second))
	numeric := net.JoinHostPort(target.AdvertiseIP, port)
	address, _ := encodeSOCKSAddress(numeric)
	id := "req-" + randomIdentity()
	payload, _ := json.Marshal(udpRequest{manifest.RunID, id})
	if _, err = conn.Write(append(append([]byte{0, 0, 0}, address...), payload...)); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 8192)
	n, err := conn.Read(buffer)
	if err != nil {
		t.Fatal(err)
	}
	if n < 4 || !bytes.Equal(buffer[:3], []byte{0, 0, 0}) {
		t.Fatal("invalid SOCKS UDP header")
	}
	wire := bytes.NewReader(buffer[4:n])
	peer, err := readSOCKSAddress(wire, buffer[3])
	if err != nil || peer != numeric {
		t.Fatalf("numeric alias peer not retained: %s %v", peer, err)
	}
	var response ProtocolResponse
	if err = json.Unmarshal(buffer[n-wire.Len():n], &response); err != nil {
		t.Fatal(err)
	}
	if response.RequestID != id || response.Authority != protocolAuthority(target) || response.Egress != "CONTROLLED_PROXY" || response.Scope != "business" || response.AssociationID == "" {
		t.Fatal("alias did not reach the declared backend")
	}
	ip, _, _ := net.SplitHostPort(response.ObservedLocal)
	if !net.ParseIP(ip).IsLoopback() {
		t.Fatal("relay dialed outside controlled backend")
	}
}

func TestProtocolProxyAliasRejectsNonDocumentationAddresses(t *testing.T) {
	for _, alias := range []string{"127.0.0.1", "10.0.0.1", "8.8.8.8", "::1", "invalid"} {
		lab, err := Start(Config{EnableExtended: true, ProtocolProxyAliasIPv4: alias})
		if lab != nil {
			lab.Close()
		}
		if err == nil {
			t.Fatalf("unbounded alias accepted: %s", alias)
		}
	}
}
