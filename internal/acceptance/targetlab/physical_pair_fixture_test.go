package targetlab

import (
	"bytes"
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func physicalTestSpec() PhysicalPairSpec {
	return PhysicalPairSpec{PairID: "0123456789abcdef", ListenIP: "127.0.0.1", AdvertiseIP: "93.184.216.34", OriginIPv4: "127.0.0.1",
		Ports: PhysicalPairPorts{BusinessPublic: 18443, BusinessPrivate: 18444, BusinessRefusal: 18445,
			CalibrationPublic: 19443, CalibrationPrivate: 19444, CalibrationRefusal: 19445, Proxy: 13128, DNS: 11053}}
}

// All traffic remains on loopback. The public declaration is only the answer
// under test, never dialed or installed on an interface.
func physicalAvailablePorts(t *testing.T) PhysicalPairPorts {
	t.Helper()
	var listeners []net.Listener
	defer func() {
		for _, listener := range listeners {
			_ = listener.Close()
		}
	}()
	var ports [7]int
	for i := range ports {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners = append(listeners, listener)
		ports[i] = listener.Addr().(*net.TCPAddr).Port
	}
	dns, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	dnsPort := dns.LocalAddr().(*net.UDPAddr).Port
	_ = dns.Close()
	return PhysicalPairPorts{BusinessPublic: ports[0], BusinessPrivate: ports[1], BusinessRefusal: ports[2],
		CalibrationPublic: ports[3], CalibrationPrivate: ports[4], CalibrationRefusal: ports[5], Proxy: ports[6], DNS: dnsPort}
}

func physicalDNSAnswer(t *testing.T, address, host string) dnsmessage.Message {
	t.Helper()
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		t.Fatal(err)
	}
	query := dnsmessage.Message{Header: dnsmessage.Header{ID: 713, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}}
	raw, err := query.Pack()
	if err != nil {
		t.Fatal(err)
	}
	connection, err := net.DialTimeout("udp4", address, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Write(raw); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 2048)
	n, err := connection.Read(buffer)
	if err != nil {
		t.Fatal(err)
	}
	var response dnsmessage.Message
	if err := response.Unpack(buffer[:n]); err != nil || response.ID != query.ID || !response.Response || response.RCode != dnsmessage.RCodeSuccess {
		t.Fatal("actual DNS reply invalid", response, err)
	}
	return response
}

func TestPhysicalDNSAnswerTTLIsFrozenAndLegacyOneSecondRemains(t *testing.T) {
	for _, ttl := range []int{0, 1, 60} {
		t.Run(strconv.Itoa(ttl), func(t *testing.T) {
			spec := physicalTestSpec()
			spec.Ports = physicalAvailablePorts(t)
			spec.DNSAnswerTTLSeconds = ttl
			plan, err := NewPhysicalPairPlan(spec)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.MarshalIndent(plan, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			raw = append(raw, '\n')
			if bytes.Contains(raw, []byte(`"dns_answer_ttl_seconds"`)) != (ttl != 0) {
				t.Fatal("omitted legacy TTL bytes changed or explicit choice was not serialized")
			}
			restored, err := RestorePhysicalPairPlan(raw, []byte(plan.PrivateKeyPEM))
			if err != nil || restored.Spec.DNSAnswerTTLSeconds != ttl {
				t.Fatal("frozen DNS TTL changed on restore", err)
			}
			expected, err := restored.ExpectedManifest()
			if err != nil || expected.DNSAnswerTTLSeconds != ttl {
				t.Fatal("expected manifest lost DNS TTL", err)
			}
			lab, err := Start(Config{Physical: restored, ListenIP: spec.ListenIP, AdvertiseIP: spec.AdvertiseIP})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lab.Close() })
			before, _ := json.Marshal(expected)
			after, _ := json.Marshal(lab.Manifest())
			if !bytes.Equal(before, after) || bytes.Contains(after, []byte(`"dns_answer_ttl_seconds"`)) != (ttl != 0) {
				t.Fatal("actual manifest differs from frozen expected bytes or legacy omission")
			}
			// Start copied the plan. A caller cannot mutate a live DNS lease.
			restored.Spec.DNSAnswerTTLSeconds = 30
			target, err := url.Parse(expected.Targets[0].URL)
			if err != nil {
				t.Fatal(err)
			}
			answer := physicalDNSAnswer(t, net.JoinHostPort(spec.ListenIP, strconv.Itoa(spec.Ports.DNS)), target.Hostname())
			want := uint32(ttl)
			if want == 0 {
				want = 1
			}
			if len(answer.Answers) != 1 || answer.Answers[0].Header.TTL != want ||
				answer.Answers[0].Body.(*dnsmessage.AResource).A != [4]byte{93, 184, 216, 34} {
				t.Fatal("actual wire DNS answer differs from frozen physical TTL/address", answer)
			}
			if err := lab.Close(); err != nil {
				t.Fatal("exact physical close not complete", err)
			}
			resources := lab.ResourceSnapshot()
			if resources["active_connections"] != 0 || resources["close_completed"] != true {
				t.Fatal("physical workers/connections remain", resources)
			}
			for _, port := range []int{spec.Ports.BusinessPublic, spec.Ports.BusinessPrivate, spec.Ports.BusinessRefusal,
				spec.Ports.CalibrationPublic, spec.Ports.CalibrationPrivate, spec.Ports.CalibrationRefusal, spec.Ports.Proxy} {
				listener, err := net.Listen("tcp4", net.JoinHostPort(spec.ListenIP, strconv.Itoa(port)))
				if err != nil {
					t.Fatal("physical TCP port retained after exact close", err)
				}
				_ = listener.Close()
			}
			dns, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(spec.ListenIP), Port: spec.Ports.DNS})
			if err != nil {
				t.Fatal("physical DNS port retained after exact close", err)
			}
			_ = dns.Close()
		})
	}
	for _, ttl := range []int{-1, 61} {
		spec := physicalTestSpec()
		spec.DNSAnswerTTLSeconds = ttl
		if _, err := NewPhysicalPairPlan(spec); err == nil {
			t.Fatal("invalid physical TTL accepted", ttl)
		}
	}
}

func TestStandaloneAndProtocolDNSRetainOneSecondTTL(t *testing.T) {
	lab, err := Start(Config{EnableExtended: true})
	if err != nil {
		t.Fatal(err)
	}
	defer lab.Close()
	manifest := lab.Manifest()
	if manifest.DNSAnswerTTLSeconds != 0 || len(manifest.ProtocolTargets) == 0 {
		t.Fatal("legacy fixture gained a physical TTL option or lacks protocol controls")
	}
	ordinary, err := url.Parse(manifest.Targets[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	protocol, err := url.Parse(manifest.ProtocolTargets[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{ordinary.Hostname(), protocol.Hostname()} {
		answer := physicalDNSAnswer(t, manifest.DNSAddress, host)
		if len(answer.Answers) != 1 || answer.Answers[0].Header.TTL != 1 {
			t.Fatal("standalone ordinary/protocol DNS changed original one-second TTL", answer)
		}
	}
	if err := lab.Close(); err != nil || lab.ResourceSnapshot()["close_completed"] != true {
		t.Fatal("standalone protocol lab exact close incomplete", err)
	}
}

func TestPhysicalPairPreparedMaterialRetainsExactIdentityWithoutPublicPrivateKey(t *testing.T) {
	plan, err := NewPhysicalPairPlan(physicalTestSpec())
	if err != nil {
		t.Fatal(err)
	}
	cert, err := plan.validate()
	if err != nil || len(cert.Certificate) != 2 {
		t.Fatal("exact frozen leaf and CA unavailable", err)
	}
	manifest, err := plan.ExpectedManifest()
	if err != nil || manifest.RunID != plan.Spec.PairID || len(manifest.Targets) != 10 || manifest.CA != plan.CAPEM {
		t.Fatal("prepared manifest changed pair/material", err)
	}
	raw, err := json.MarshalIndent(plan, "", "  ")
	if err != nil || bytes.Contains(raw, []byte("PRIVATE KEY")) || bytes.Contains(raw, []byte("PrivateKeyPEM")) {
		t.Fatal("private material in public plan")
	}
	raw = append(raw, '\n')
	restored, err := RestorePhysicalPairPlan(raw, []byte(plan.PrivateKeyPEM))
	if err != nil || restored.CASHA256 != plan.CASHA256 || restored.LeafSHA256 != plan.LeafSHA256 {
		t.Fatal("prepared material regenerated", err)
	}
	restoredManifest, err := restored.ExpectedManifest()
	before, _ := json.Marshal(manifest)
	after, _ := json.Marshal(restoredManifest)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("prepared manifest changed on restore", err)
	}
	for _, bad := range [][]byte{append([]byte(" "), raw...), append(append([]byte(nil), raw...), []byte("{}")...), bytes.Replace(raw, []byte(`"schema_version": 1`), []byte(`"schema_version": 1, "schema_version": 1`), 1)} {
		if _, err := RestorePhysicalPairPlan(bad, []byte(plan.PrivateKeyPEM)); err == nil {
			t.Fatal("changed public plan bytes accepted")
		}
	}
	if _, err := RestorePhysicalPairPlan(raw, []byte("not a private key")); err == nil {
		t.Fatal("invalid private material accepted")
	}
}

func TestPhysicalPairRejectsLocalAliasesMixedContractsAndUnfrozenNAT(t *testing.T) {
	for _, address := range []string{"0.0.0.0", "127.0.0.1", "10.101.4.134", "172.19.0.1", "192.168.0.233", "169.254.1.2", "100.64.0.1", "192.0.2.5", "198.18.0.4", "198.51.100.20", "203.0.113.4", "224.0.0.1", "255.255.255.255"} {
		if PhysicalAdvertiseIPv4(address) == nil {
			t.Fatal("local/reserved positive endpoint accepted")
		}
	}
	for _, change := range []func(*PhysicalPairSpec){
		func(s *PhysicalPairSpec) { s.PairID = "0123456789abcdeG" },
		func(s *PhysicalPairSpec) { s.OriginIPv4 = "127.0.0.2" },
		func(s *PhysicalPairSpec) { s.Ports.BusinessPublic = 0 },
		func(s *PhysicalPairSpec) { s.Ports.CalibrationRefusal = 0 },
		func(s *PhysicalPairSpec) { s.Ports.CalibrationPublic = s.Ports.BusinessPublic },
		func(s *PhysicalPairSpec) { s.Ports.Proxy = -1 },
		func(s *PhysicalPairSpec) { s.ProxyAdvertiseIP = "127.0.0.1" },
	} {
		spec := physicalTestSpec()
		change(&spec)
		if _, err := NewPhysicalPairPlan(spec); err == nil {
			t.Fatal("invalid frozen endpoint specification accepted")
		}
	}
	plan, err := NewPhysicalPairPlan(physicalTestSpec())
	if err != nil {
		t.Fatal(err)
	}
	for _, config := range []Config{
		{Physical: plan, Stable: &StablePairPlan{}, ListenIP: plan.Spec.ListenIP, AdvertiseIP: plan.Spec.AdvertiseIP},
		{Physical: plan, EnableExtended: true, ListenIP: plan.Spec.ListenIP, AdvertiseIP: plan.Spec.AdvertiseIP},
		{Physical: plan, EnableDownloads: true, ListenIP: plan.Spec.ListenIP, AdvertiseIP: plan.Spec.AdvertiseIP},
		{Physical: plan, ListenIP: "0.0.0.0", AdvertiseIP: plan.Spec.AdvertiseIP},
	} {
		if validatePhysicalConfig(config) == nil {
			t.Fatal("physical contract silently changed or mixed")
		}
	}
	// Different fixture rules must not make the existing Stable alias physical.
	if _, err := NewPhysicalPairPlan(PhysicalPairSpec{PairID: plan.Spec.PairID, ListenIP: "198.51.100.20", AdvertiseIP: "198.51.100.20"}); err == nil {
		t.Fatal("Stable documentation alias reused as physical positive")
	}
}

func TestPhysicalEphemeralNoNATAndLANControlsRemainDistinctFromOfflinePreparation(t *testing.T) {
	plan, err := NewPhysicalPairPlan(PhysicalPairSpec{PairID: "0123456789abcdef", ListenIP: "93.184.216.34", AdvertiseIP: "93.184.216.34"})
	if err != nil {
		t.Fatal("explicit noNAT ephemeral declaration rejected", err)
	}
	if _, err := plan.ExpectedManifest(); err == nil {
		t.Fatal("unbound ephemeral ports became an offline frozen manifest")
	}
	spec := physicalTestSpec()
	spec.ListenIP, spec.OriginIPv4 = "192.168.0.233", "192.168.0.233"
	spec.ProxyAdvertiseIP, spec.DNSAdvertiseIP = spec.OriginIPv4, spec.OriginIPv4
	spec.Ports.Proxy, spec.Ports.DNS = 0, 0
	plan, err = NewPhysicalPairPlan(spec)
	if err != nil || plan.Spec.ProxyAdvertiseIP != spec.OriginIPv4 {
		t.Fatal("LAN control sockets unnecessarily required public NAT", err)
	}
}
