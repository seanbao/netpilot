package targetlab

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	mh "github.com/metacubex/http"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	mtls "github.com/metacubex/tls"
	"golang.org/x/net/dns/dnsmessage"
)

const maxProtocolFlows = 1024

type ProtocolCapability struct {
	Protocol         string `json:"protocol"`
	AddressFamily    string `json:"address_family"`
	Status           string `json:"status"`
	Detail           string `json:"detail,omitempty"`
	DeviceValidation string `json:"device_validation"`
}
type ProtocolTarget struct {
	Target
	Protocol      string `json:"protocol"`
	AddressFamily string `json:"address_family"`
	AdvertiseIP   string `json:"advertise_ip"`
}
type ProtocolResponse struct {
	Response
	Protocol      string `json:"protocol"`
	AddressFamily string `json:"address_family"`
	Authority     string `json:"authority"`
	SessionID     string `json:"session_id"`
	SessionKind   string `json:"session_kind"`
	AssociationID string `json:"association_id,omitempty"`
	FlowID        string `json:"flow_id,omitempty"`
}
type ProtocolReceipt struct {
	Response   ProtocolResponse `json:"response"`
	BodySHA256 string           `json:"body_sha256"`
	BodyBytes  int              `json:"body_bytes"`
	Time       time.Time        `json:"time"`
}
type AssociationReceipt struct {
	AssociationID  string `json:"association_id"`
	AddressFamily  string `json:"address_family"`
	ObservedClient string `json:"observed_client"`
	ObservedLocal  string `json:"observed_local"`
	RelayAddress   string `json:"relay_address"`
	Outcome        string `json:"outcome"`
}
type ProtocolFlowReceipt struct {
	FlowID         string `json:"flow_id"`
	AssociationID  string `json:"association_id,omitempty"`
	Authority      string `json:"authority"`
	Scope          string `json:"scope"`
	Protocol       string `json:"protocol"`
	AddressFamily  string `json:"address_family"`
	ObservedClient string `json:"observed_client"`
	OutboundLocal  string `json:"outbound_local,omitempty"`
	OutboundRemote string `json:"outbound_remote,omitempty"`
	Outcome        string `json:"outcome"`
}
type DatagramReceipt struct {
	Sequence      uint64    `json:"sequence"`
	ObservedAt    time.Time `json:"observed_at"`
	Stage         string    `json:"stage"`
	Protocol      string    `json:"protocol"`
	AddressFamily string    `json:"address_family"`
	Authority     string    `json:"authority"`
	Scope         string    `json:"scope"`
	ObservedPeer  string    `json:"observed_peer"`
	ObservedLocal string    `json:"observed_local"`
	PayloadSHA256 string    `json:"payload_sha256"`
	PayloadBytes  int       `json:"payload_bytes"`
	AssociationID string    `json:"association_id,omitempty"`
	FlowID        string    `json:"flow_id,omitempty"`
}
type ProtocolEvidence struct {
	DatagramTraceVersion int                   `json:"datagram_trace_version"`
	Receipts             []ProtocolReceipt     `json:"receipts"`
	Associations         []AssociationReceipt  `json:"associations"`
	Flows                []ProtocolFlowReceipt `json:"flows"`
	Datagrams            []DatagramReceipt     `json:"datagrams"`
	Dropped              uint64                `json:"dropped_receipts"`
	RejectedFragments    uint64                `json:"rejected_socks_fragments"`
	RejectedPeers        uint64                `json:"rejected_association_peers"`
	RejectedAuthorities  uint64                `json:"rejected_unknown_authorities"`
}
type protocolDestination struct {
	target             ProtocolTarget
	authority, backend string
	private            bool
}
type protocolOwner struct{ association, flow, authority string }
type protocolLab struct {
	parent       *Lab
	destinations map[string]*protocolDestination
	dnsHosts     map[string]net.IP
	mu           sync.Mutex
	closed       bool
	resources    map[io.Closer]struct{}
	wg           sync.WaitGroup
	owners       map[string]protocolOwner
	sessions     map[string]string
	requests     map[string]bool
	evidence     ProtocolEvidence
	setup        ProxySetupEvidence
	slots        chan struct{}
}

func protocolHostnames(run string) []string {
	var hosts []string
	for _, family := range []string{"ipv4", "ipv6"} {
		for _, protocol := range []string{"https_tcp", "udp_receipt", "http3_quic"} {
			if family == "ipv4" && protocol == "https_tcp" {
				continue
			}
			for _, scope := range []string{"business", "calibration"} {
				for _, name := range []string{"alpha", "beta", "health"} {
					hosts = append(hosts, protocolHost(name, scope, protocol, family, run))
				}
			}
		}
	}
	return hosts
}
func protocolHost(name, scope, protocol, family, run string) string {
	return name + "." + scope + "." + strings.ReplaceAll(protocol, "_", "-") + "." + family + "." + run + ".targetlab.test"
}
func cloneStringMap(source map[string]string) map[string]string {
	if source == nil {
		return nil
	}
	result := map[string]string{}
	for key, value := range source {
		result[key] = value
	}
	return result
}
func randomIdentity() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("targetlab identity source unavailable")
	}
	return hex.EncodeToString(b[:])
}
func socketKey(protocol, peer, local string) string { return protocol + "|" + peer + "|" + local }
func (p *protocolLab) addResource(resource io.Closer) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		resource.Close()
		return false
	}
	p.resources[resource] = struct{}{}
	return true
}
func (p *protocolLab) releaseResource(resource io.Closer) {
	resource.Close()
	p.mu.Lock()
	delete(p.resources, resource)
	p.mu.Unlock()
}
func (p *protocolLab) run(fn func()) bool {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return false
	}
	p.wg.Add(1)
	p.mu.Unlock()
	go func() { defer p.wg.Done(); fn() }()
	return true
}
func (p *protocolLab) close() {
	p.mu.Lock()
	p.closed = true
	resources := make([]io.Closer, 0, len(p.resources))
	for resource := range p.resources {
		resources = append(resources, resource)
	}
	p.mu.Unlock()
	for _, resource := range resources {
		resource.Close()
	}
	p.wg.Wait()
}
func (l *Lab) ProtocolEvidence() ProtocolEvidence {
	if l.extended == nil {
		return ProtocolEvidence{}
	}
	p := l.extended
	p.mu.Lock()
	defer p.mu.Unlock()
	return ProtocolEvidence{DatagramTraceVersion: 2, Receipts: append([]ProtocolReceipt(nil), p.evidence.Receipts...), Associations: append([]AssociationReceipt(nil), p.evidence.Associations...), Flows: append([]ProtocolFlowReceipt(nil), p.evidence.Flows...), Datagrams: append([]DatagramReceipt(nil), p.evidence.Datagrams...), Dropped: p.evidence.Dropped, RejectedFragments: p.evidence.RejectedFragments, RejectedPeers: p.evidence.RejectedPeers, RejectedAuthorities: p.evidence.RejectedAuthorities}
}
func (p *protocolLab) datagram(stage string, d *protocolDestination, peer, local string, payload []byte, owner protocolOwner) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.evidence.Datagrams) >= maxReceipts {
		p.evidence.Dropped++
		return
	}
	p.evidence.Datagrams = append(p.evidence.Datagrams, DatagramReceipt{Sequence: uint64(len(p.evidence.Datagrams) + 1), ObservedAt: time.Now().UTC(), Stage: stage, Protocol: d.target.Protocol, AddressFamily: d.target.AddressFamily, Authority: d.authority, Scope: d.target.Scope, ObservedPeer: peer, ObservedLocal: local, PayloadSHA256: hash(payload), PayloadBytes: len(payload), AssociationID: owner.association, FlowID: owner.flow})
}
func (p *protocolLab) flow(receipt ProtocolFlowReceipt) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.evidence.Flows) >= maxReceipts {
		p.evidence.Dropped++
		return
	}
	p.evidence.Flows = append(p.evidence.Flows, receipt)
}

func (l *Lab) startProtocols(config Config, cert tls.Certificate) error {
	p := &protocolLab{parent: l, destinations: map[string]*protocolDestination{}, dnsHosts: map[string]net.IP{}, resources: map[io.Closer]struct{}{}, owners: map[string]protocolOwner{}, sessions: map[string]string{}, requests: map[string]bool{}, slots: make(chan struct{}, 32)}
	l.extended = p
	l.manifest.SOCKS5Addresses = map[string]string{}
	l.manifest.DNSAddresses = map[string]string{"ipv4": l.manifest.DNSAddress}
	if config.ListenIPv6 == "" {
		config.ListenIPv6 = "::1"
	}
	if config.AdvertiseIPv6 == "" {
		config.AdvertiseIPv6 = config.ListenIPv6
	}
	var startProxies []func()
	for _, family := range []string{"ipv4", "ipv6"} {
		listen, advertise, privateBind, network := config.ListenIP, config.AdvertiseIP, "127.0.0.1", "4"
		if family == "ipv6" {
			listen, advertise, network = config.ListenIPv6, config.AdvertiseIPv6, "6"
		}
		advertiseIP := net.ParseIP(advertise)
		listenIP := net.ParseIP(listen)
		if listenIP != nil && listenIP.IsUnspecified() && advertiseIP != nil {
			listen, listenIP = advertise, advertiseIP
		}
		if family == "ipv6" {
			// Keep IPv6 source sockets on the configured interface. Private
			// targets still expose a separate refused/blackhole authority port.
			privateBind = listen
		}
		available := listenIP != nil && advertiseIP != nil && !advertiseIP.IsUnspecified() && !advertiseIP.IsMulticast() && ((family == "ipv4") == (advertiseIP.To4() != nil))
		var proxy net.Listener
		var err error
		if available {
			proxy, err = net.Listen("tcp"+network, net.JoinHostPort(listen, "0"))
			available = err == nil
		}
		if !available {
			for _, protocol := range []string{"https_tcp", "udp_receipt", "http3_quic", "socks5_udp"} {
				if family == "ipv4" && protocol == "https_tcp" {
					continue
				}
				l.manifest.Capabilities = append(l.manifest.Capabilities, ProtocolCapability{protocol, family, "unsupported", "address_or_socket_unavailable", "not_run"})
			}
			continue
		}
		p.addResource(proxy)
		l.manifest.SOCKS5Addresses[family] = net.JoinHostPort(advertise, strconv.Itoa(proxy.Addr().(*net.TCPAddr).Port))
		l.manifest.Capabilities = append(l.manifest.Capabilities, ProtocolCapability{"socks5_udp", family, "available", "controlled_run_targets_only", "not_run"})
		for _, protocol := range []string{"https_tcp", "udp_receipt", "http3_quic"} {
			if family == "ipv4" && protocol == "https_tcp" {
				continue
			}
			for _, scope := range []string{"business", "calibration"} {
				for _, name := range []string{"alpha", "beta", "health"} {
					d := &protocolDestination{target: ProtocolTarget{Target: Target{Name: name, Scope: scope, Condition: "both"}, Protocol: protocol, AddressFamily: family, AdvertiseIP: advertise}}
					targetIP := advertiseIP
					if config.ProtocolProxyAliasIPv4 != "" && family == "ipv4" && scope == "business" && name == "beta" {
						d.target.AdvertiseIP = config.ProtocolProxyAliasIPv4
						targetIP = net.ParseIP(config.ProtocolProxyAliasIPv4)
					}
					if name == "alpha" {
						d.target.Condition = "direct_only"
					}
					if name == "beta" {
						d.target.Condition = "proxy_only"
						d.private = true
					}
					host := protocolHost(name, scope, protocol, family, l.manifest.RunID)
					var port int
					if protocol == "https_tcp" {
						bind := listen
						if d.private {
							bind = privateBind
						}
						listener, e := net.Listen("tcp"+network, net.JoinHostPort(bind, "0"))
						if e != nil {
							return e
						}
						p.addResource(listener)
						d.backend = listener.Addr().String()
						port = listener.Addr().(*net.TCPAddr).Port
						if d.private {
							guard, refused, e := reserveRefusedPort(listenIP)
							if e != nil {
								return e
							}
							p.addResource(guard)
							port = refused
						}
						d.authority = net.JoinHostPort(host, strconv.Itoa(port))
						d.target.URL = "https://" + d.authority
						p.register(d, targetIP)
						p.serveTCP(listener, cert, d)
					} else {
						var blackhole *net.UDPConn
						bind := listen
						if d.private {
							bind = privateBind
						}
						packet, e := net.ListenUDP("udp"+network, &net.UDPAddr{IP: net.ParseIP(bind)})
						if e != nil {
							return e
						}
						p.addResource(packet)
						d.backend = packet.LocalAddr().String()
						port = packet.LocalAddr().(*net.UDPAddr).Port
						if d.private {
							blackhole, e = net.ListenUDP("udp"+network, &net.UDPAddr{IP: listenIP})
							if e != nil {
								return e
							}
							p.addResource(blackhole)
							port = blackhole.LocalAddr().(*net.UDPAddr).Port
						}
						d.authority = net.JoinHostPort(host, strconv.Itoa(port))
						scheme := "udp"
						if protocol == "http3_quic" {
							scheme = "https"
						}
						d.target.URL = scheme + "://" + d.authority
						p.register(d, targetIP)
						if blackhole != nil {
							p.run(func() { p.blackhole(blackhole, d) })
						}
						if protocol == "http3_quic" {
							p.serveH3(packet, cert, d)
						} else {
							p.run(func() { p.serveUDP(packet, d) })
						}
					}
				}
			}
			detail := "configured_address_device_not_run"
			if advertiseIP.IsLoopback() {
				detail = "loopback_only_lan_not_run"
			}
			l.manifest.Capabilities = append(l.manifest.Capabilities, ProtocolCapability{protocol, family, "available", detail, "not_run"})
		}
		if family == "ipv6" {
			dns, e := net.ListenUDP("udp6", &net.UDPAddr{IP: listenIP})
			if e != nil {
				return e
			}
			p.addResource(dns)
			l.manifest.DNSAddresses[family] = net.JoinHostPort(advertise, strconv.Itoa(dns.LocalAddr().(*net.UDPAddr).Port))
			p.run(func() { p.serveDNS(dns) })
		}
		startProxies = append(startProxies, func() { p.serveSOCKS(proxy, family) })
	}
	for _, serve := range startProxies {
		p.run(serve)
	}
	l.manifest.Protocols = append(l.manifest.Protocols, "controlled UDP association", "HTTP/3 QUICv1", "optional IPv6")
	l.manifest.Unsupported = []string{"DNS over TCP", "DNS failure injection", "SOCKS5 UDP fragmentation", "QUIC migration not_run", "IPv6 LAN device validation not_run", "native fallback comparison not_run", "NetPilot/Android data plane not_run"}
	return nil
}
func (p *protocolLab) register(d *protocolDestination, ip net.IP) {
	p.destinations[d.authority] = d
	_, port, _ := net.SplitHostPort(d.authority)
	p.destinations[net.JoinHostPort(ip.String(), port)] = d
	host, _, _ := net.SplitHostPort(d.authority)
	p.dnsHosts[strings.ToLower(host+".")] = ip
	p.parent.manifest.ProtocolTargets = append(p.parent.manifest.ProtocolTargets, d.target)
}
func protocolDNSAnswer(q dnsmessage.Question, ip net.IP) []dnsmessage.Resource {
	if q.Class != dnsmessage.ClassINET {
		return nil
	}
	if q.Type == dnsmessage.TypeA && ip.To4() != nil {
		var addr [4]byte
		copy(addr[:], ip.To4())
		return []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 1}, Body: &dnsmessage.AResource{A: addr}}}
	}
	if q.Type == dnsmessage.TypeAAAA && ip.To4() == nil {
		var addr [16]byte
		copy(addr[:], ip.To16())
		return []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 1}, Body: &dnsmessage.AAAAResource{AAAA: addr}}}
	}
	return nil
}
func (p *protocolLab) serveDNS(conn *net.UDPConn) {
	buffer := make([]byte, 4096)
	for {
		n, peer, err := conn.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		var query dnsmessage.Message
		if query.Unpack(buffer[:n]) != nil || query.Response || len(query.Questions) != 1 {
			continue
		}
		q := query.Questions[0]
		reply := dnsmessage.Message{Header: dnsmessage.Header{ID: query.ID, Response: true, Authoritative: true}, Questions: query.Questions}
		ip := p.dnsHosts[strings.ToLower(q.Name.String())]
		if ip == nil {
			for authority := range p.parent.targets {
				host, _, _ := net.SplitHostPort(authority)
				if strings.EqualFold(q.Name.String(), host+".") {
					ip = p.parent.advertise
					break
				}
			}
		}
		if ip != nil {
			reply.Answers = protocolDNSAnswer(q, ip)
		} else {
			reply.RCode = dnsmessage.RCodeNameError
		}
		if wire, e := reply.Pack(); e == nil {
			conn.WriteToUDP(wire, peer)
		}
	}
}
func protocolPayload(run, id string, target ProtocolTarget) string {
	count := 64
	if target.Protocol == "udp_receipt" {
		count = 2
	}
	return strings.Repeat("targetlab-protocol-v1:"+run+":"+target.Protocol+":"+target.Name+":"+id+"\n", count)
}
func (p *protocolLab) response(d *protocolDestination, id, peer, local, session string) ([]byte, error) {
	if !requestID.MatchString(id) || (d.target.Scope == "calibration") != strings.HasPrefix(id, "cal-") {
		return nil, errors.New("request identity rejected")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	key := socketKey(d.target.Protocol, peer, local)
	owner, proxied := p.owners[key]
	if p.closed || len(p.evidence.Receipts) >= maxReceipts {
		return nil, errors.New("receipt capacity exhausted")
	}
	if d.private && !proxied || proxied && (owner.authority != d.authority || d.target.Condition == "direct_only") {
		return nil, errors.New("origin ownership rejected")
	}
	if session == "" {
		sessionKey := key + "|" + owner.flow
		session = p.sessions[sessionKey]
		if session == "" {
			if len(p.sessions) >= maxProtocolFlows {
				return nil, errors.New("session capacity exhausted")
			}
			session = randomIdentity()
			p.sessions[sessionKey] = session
		}
	}
	requestKey := d.authority + "|" + id
	if p.requests[requestKey] {
		return nil, errors.New("duplicate application request rejected")
	}
	p.requests[requestKey] = true
	egress := "DIRECT"
	if proxied {
		egress = "CONTROLLED_PROXY"
	}
	payload := protocolPayload(p.parent.manifest.RunID, id, d.target)
	response := ProtocolResponse{Response: Response{RunID: p.parent.manifest.RunID, RequestID: id, Target: d.target.Name, Scope: d.target.Scope, Egress: egress, ConnectionID: owner.flow, ObservedPeer: peer, ObservedLocal: local, Payload: payload, PayloadSHA256: hash([]byte(payload))}, Protocol: d.target.Protocol, AddressFamily: d.target.AddressFamily, Authority: d.authority, SessionID: session, AssociationID: owner.association, FlowID: owner.flow}
	response.SessionKind = protocolSessionKind(d.target.Protocol, egress)
	body, err := json.Marshal(response)
	if err != nil {
		return nil, err
	}
	p.evidence.Receipts = append(p.evidence.Receipts, ProtocolReceipt{response, hash(body), len(body), time.Now().UTC()})
	return body, nil
}
func httpReceiptID(method, host, path, query string, d *protocolDestination) (string, bool) {
	id := strings.TrimPrefix(path, "/v1/receipt/")
	return id, method == "GET" && host == d.authority && path == "/v1/receipt/"+id && query == ""
}

func protocolSessionKind(protocol, path string) string {
	if protocol == "https_tcp" {
		return "tcp_connection"
	}
	if protocol == "http3_quic" {
		return "quic_connection"
	}
	if path == "CONTROLLED_PROXY" {
		return "proxy_association_flow"
	}
	// Stateless direct UDP has no connection handshake. This ID represents
	// the observed peer/local tuple, not an inferred application session.
	return "udp_peer_tuple"
}
func (p *protocolLab) serveTCP(listener net.Listener, cert tls.Certificate, d *protocolDestination) {
	server := &http.Server{ReadHeaderTimeout: 2 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 2 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, valid := httpReceiptID(r.Method, r.Host, r.URL.Path, r.URL.RawQuery, d)
		local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
		connection, ok := r.Context().Value(protocolConnContextKey{}).(protocolConnContext)
		if !valid || local == nil || !ok {
			http.Error(w, "request rejected", 400)
			return
		}
		body, err := p.response(d, id, r.RemoteAddr, local.String(), connection.session)
		if err != nil {
			http.Error(w, "receipt rejected", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Write(body)
	})}
	server.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
		return context.WithValue(ctx, protocolConnContextKey{}, protocolConnContext{conn.LocalAddr().String(), randomIdentity()})
	}
	p.addResource(server)
	p.run(func() {
		server.Serve(tls.NewListener(listener, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}))
	})
}

type protocolConnContextKey struct{}
type protocolConnContext struct{ local, session string }

// Expose only PacketConn: QUIC's optimized ReadMsgUDP path would otherwise
// bypass ReadFrom and hide duplicate encrypted datagrams from the source trace.
// This bounded protocol fixture is not used as a throughput benchmark.
type tracedSourcePacketConn struct {
	net.PacketConn
	lab         *protocolLab
	destination *protocolDestination
}

func (p *tracedSourcePacketConn) ReadFrom(buffer []byte) (int, net.Addr, error) {
	n, peer, err := p.PacketConn.ReadFrom(buffer)
	if err == nil {
		p.lab.datagram("source_received", p.destination, peer.String(), p.LocalAddr().String(), buffer[:n], protocolOwner{})
	}
	return n, peer, err
}

func (p *protocolLab) serveH3(packet net.PacketConn, cert tls.Certificate, d *protocolDestination) {
	server := &http3.Server{TLSConfig: &mtls.Config{Certificates: []mtls.Certificate{{Certificate: cert.Certificate, PrivateKey: cert.PrivateKey}}, MinVersion: mtls.VersionTLS13}, QUICConfig: &quic.Config{Versions: []quic.Version{quic.Version1}, Allow0RTT: false, MaxIdleTimeout: 3 * time.Second, HandshakeIdleTimeout: 2 * time.Second, MaxIncomingStreams: 4, DisablePathMTUDiscovery: true}, IdleTimeout: 3 * time.Second, MaxHeaderBytes: 8192}
	server.ConnContext = func(ctx context.Context, conn *quic.Conn) context.Context {
		return context.WithValue(ctx, protocolConnContextKey{}, protocolConnContext{conn.LocalAddr().String(), randomIdentity()})
	}
	server.Handler = mh.HandlerFunc(func(w mh.ResponseWriter, r *mh.Request) {
		id, valid := httpReceiptID(r.Method, r.Host, r.URL.Path, r.URL.RawQuery, d)
		connection, ok := r.Context().Value(protocolConnContextKey{}).(protocolConnContext)
		if !valid || !ok || r.ProtoMajor != 3 {
			mh.Error(w, "request rejected", 400)
			return
		}
		body, err := p.response(d, id, r.RemoteAddr, connection.local, connection.session)
		if err != nil {
			mh.Error(w, "receipt rejected", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Write(body)
	})
	p.addResource(server)
	p.run(func() { server.Serve(&tracedSourcePacketConn{PacketConn: packet, lab: p, destination: d}) })
}

type udpRequest struct {
	RunID     string `json:"run_id"`
	RequestID string `json:"request_id"`
}

func (p *protocolLab) serveUDP(conn *net.UDPConn, d *protocolDestination) {
	buffer := make([]byte, 65535)
	for {
		n, peer, err := conn.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		p.datagram("source_received", d, peer.String(), conn.LocalAddr().String(), buffer[:n], protocolOwner{})
		if n > 2048 {
			continue
		}
		var request udpRequest
		decoder := json.NewDecoder(strings.NewReader(string(buffer[:n])))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || request.RunID != p.parent.manifest.RunID {
			continue
		}
		body, err := p.response(d, request.RequestID, peer.String(), conn.LocalAddr().String(), "")
		if err == nil {
			conn.WriteToUDP(body, peer)
		}
	}
}
func (p *protocolLab) blackhole(conn *net.UDPConn, d *protocolDestination) {
	buffer := make([]byte, 64*1024)
	for {
		n, peer, err := conn.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		p.datagram("controlled_blackhole", d, peer.String(), conn.LocalAddr().String(), buffer[:n], protocolOwner{})
	}
}
func protocolAuthority(target ProtocolTarget) string {
	parsed, _ := url.Parse(target.URL)
	return parsed.Host
}
