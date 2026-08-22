// Package targetlab provides a standalone controlled acceptance environment.
// It has no dependency on NetPilot configuration, ranking or runtime state.
package targetlab

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const maxReceipts = 4096

var requestID = regexp.MustCompile(`^(cal|req)-[0-9a-f]{32}$`)

type Config struct {
	// Stable fixes the complete identity of one closed-namespace comparison pair.
	// Nil retains the standalone launcher's independent random fixture behavior.
	Stable *StablePairPlan
	// Physical is a separate, explicitly addressed physical-peer contract.
	// It never relaxes Stable's closed-namespace restrictions.
	Physical        *PhysicalPairPlan
	ListenIP        string
	AdvertiseIP     string
	EnableExtended  bool
	EnableDownloads bool
	ListenIPv6      string
	AdvertiseIPv6   string
	// ProtocolProxyAliasIPv4 is an optional documentation address used only by
	// business beta UDP/QUIC targets behind the controlled SOCKS relay. It is
	// never dialed upstream and does not claim public Internet reachability.
	ProtocolProxyAliasIPv4 string
}

type Target struct {
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	Condition string `json:"condition"`
	URL       string `json:"url"`
}

type Manifest struct {
	SchemaVersion          int                  `json:"schema_version"`
	RunID                  string               `json:"run_id"`
	EvidenceLevel          string               `json:"evidence_level"`
	HostOS                 string               `json:"host_os"`
	Protocols              []string             `json:"protocols"`
	ProxyAddress           string               `json:"proxy_address"`
	DNSAddress             string               `json:"dns_address"`
	HealthURL              string               `json:"native_health_url"`
	CA                     string               `json:"ca_pem"`
	Targets                []Target             `json:"targets"`
	Unsupported            []string             `json:"unsupported"`
	Capabilities           []ProtocolCapability `json:"capabilities,omitempty"`
	ProtocolTargets        []ProtocolTarget     `json:"protocol_targets,omitempty"`
	SOCKS5Addresses        map[string]string    `json:"socks5_addresses,omitempty"`
	DNSAddresses           map[string]string    `json:"dns_addresses,omitempty"`
	DownloadTargets        []DownloadTarget     `json:"download_targets,omitempty"`
	ProtocolProxyAliasIPv4 string               `json:"protocol_proxy_alias_ipv4,omitempty"`
	DNSAnswerTTLSeconds    int                  `json:"dns_answer_ttl_seconds,omitempty"`
	DownloadScenario       string               `json:"download_scenario,omitempty"`
}

type Response struct {
	RunID         string `json:"run_id"`
	RequestID     string `json:"request_id"`
	Target        string `json:"target"`
	Scope         string `json:"scope"`
	Egress        string `json:"egress"`
	ConnectionID  string `json:"connection_id,omitempty"`
	ObservedPeer  string `json:"observed_peer"`
	ObservedLocal string `json:"observed_local"`
	Payload       string `json:"payload"`
	PayloadSHA256 string `json:"payload_sha256"`
}

type Receipt struct {
	Response   Response  `json:"response"`
	BodySHA256 string    `json:"body_sha256"`
	BodyBytes  int       `json:"body_bytes"`
	Method     string    `json:"method"`
	Time       time.Time `json:"time"`
}

type ProxyReceipt struct {
	ConnectionID   string `json:"connection_id"`
	Authority      string `json:"authority"`
	Scope          string `json:"scope"`
	Outcome        string `json:"outcome"`
	ObservedClient string `json:"observed_client"`
	OutboundLocal  string `json:"outbound_local,omitempty"`
	OutboundRemote string `json:"outbound_remote,omitempty"`
	// Rejected CONNECT diagnostics never establish a business/socket receipt.
	AuthoritySHA256      string `json:"authority_sha256,omitempty"`
	RejectionReason      string `json:"rejection_reason,omitempty"`
	HTTPStatus           int    `json:"http_status,omitempty"`
	UpstreamConnectState string `json:"upstream_connect_state,omitempty"`
	ObservedUnixMS       int64  `json:"observed_unix_ms,omitempty"`
}

type destination struct {
	target  Target
	backend string
}
type proxyOwner struct{ id, authority string }

type Lab struct {
	manifest                 Manifest
	advertise                net.IP
	targets                  map[string]destination
	servers                  []*http.Server
	listeners                []net.Listener
	guards                   []*os.File
	dns                      *net.UDPConn
	mu                       sync.Mutex
	receipts                 []Receipt
	proxyReceipts            []ProxyReceipt
	downloads                map[string]downloadDestination
	downloadReceipts         []DownloadReceipt
	proxyOwners              map[string]proxyOwner
	connections              map[net.Conn]struct{}
	closed                   bool
	closeCompleted           bool
	closeOnce                sync.Once
	wg                       sync.WaitGroup
	slots                    chan struct{}
	extended                 *protocolLab
	physicalPorts            *PhysicalPairPorts
	dnsAnswerTTL             uint32
	physicalDownloadScenario string
	physicalDownloadActive   int
	physicalHeldID           string
	physicalHeldState        string
	physicalHeldRelease      chan struct{}
}

// Start serves only generated target authorities, never an open Internet proxy.
// Calibration and business targets have different hostnames AND TCP endpoints.
func Start(config Config) (_ *Lab, err error) {
	if config.Stable != nil {
		// Do not retain a caller-mutable plan across validation and socket setup.
		copy := *config.Stable
		config.Stable = &copy
	}
	if config.Physical != nil {
		copy := *config.Physical
		config.Physical = &copy
	}
	if err := validateStableConfig(config); err != nil {
		return nil, err
	}
	if err := validatePhysicalConfig(config); err != nil {
		return nil, err
	}
	if config.ProtocolProxyAliasIPv4 != "" {
		address, parseErr := netip.ParseAddr(config.ProtocolProxyAliasIPv4)
		allowed := parseErr == nil && address.Is4() && (netip.MustParsePrefix("192.0.2.0/24").Contains(address) ||
			netip.MustParsePrefix("198.51.100.0/24").Contains(address) || netip.MustParsePrefix("203.0.113.0/24").Contains(address))
		if !config.EnableExtended || !allowed {
			return nil, errors.New("protocol proxy alias requires extended fixtures and an IPv4 documentation address")
		}
	}
	if config.ListenIP == "" {
		config.ListenIP = "127.0.0.1"
	}
	if config.AdvertiseIP == "" {
		config.AdvertiseIP = config.ListenIP
	}
	listenIP, advertised := net.ParseIP(config.ListenIP), net.ParseIP(config.AdvertiseIP)
	if listenIP.To4() == nil || advertised.To4() == nil || advertised.IsUnspecified() || advertised.IsMulticast() {
		return nil, errors.New("targetlab needs concrete IPv4 advertise address and IPv4 listen address")
	}
	l := &Lab{advertise: advertised, targets: map[string]destination{}, proxyOwners: map[string]proxyOwner{}, connections: map[net.Conn]struct{}{}, slots: make(chan struct{}, 32), dnsAnswerTTL: 1}
	l.downloads = map[string]downloadDestination{}
	if config.Physical != nil {
		l.physicalPorts = &PhysicalPairPorts{}
		l.physicalDownloadScenario = config.Physical.Spec.DownloadScenario
	}
	defer func() {
		if err != nil {
			l.Close()
		}
	}()
	run := make([]byte, 8)
	if _, err = rand.Read(run); err != nil {
		return nil, err
	}
	l.manifest = initialManifest(hex.EncodeToString(run))
	if config.Stable != nil {
		l.manifest.RunID = config.Stable.PairID
	}
	if config.Physical != nil {
		l.manifest.RunID = config.Physical.Spec.PairID
		l.manifest.EvidenceLevel = "controlled_physical_peer_not_reachability_or_android_acceptance"
		l.manifest.DNSAnswerTTLSeconds = config.Physical.Spec.DNSAnswerTTLSeconds
		l.manifest.DownloadScenario = config.Physical.Spec.DownloadScenario
		if config.Physical.Spec.DNSAnswerTTLSeconds != 0 {
			l.dnsAnswerTTL = uint32(config.Physical.Spec.DNSAnswerTTLSeconds)
		}
	}
	var hosts []string
	names := []string{"alpha", "beta", "health", "gamma", "delta"}
	if l.physicalDownloadScenario != "" {
		names = append(names, "download", "download-proxy-only")
	} else if config.EnableDownloads {
		names = append(names, "download", "download-control")
	}
	for _, scope := range []string{"business", "calibration"} {
		for _, name := range names {
			hosts = append(hosts, name+"."+scope+"."+l.manifest.RunID+".targetlab.test")
		}
	}
	if config.EnableExtended {
		hosts = append(hosts, protocolHostnames(l.manifest.RunID)...)
	}
	var cert tls.Certificate
	var ca []byte
	if config.Physical != nil {
		cert, err = config.Physical.validate()
		ca = []byte(config.Physical.CAPEM)
	} else if config.Stable == nil {
		cert, ca, err = certificate(hosts)
	} else {
		cert, err = config.Stable.validate()
		ca = []byte(config.Stable.CAPEM)
	}
	if err != nil {
		return nil, err
	}
	l.manifest.CA = string(ca)
	l.manifest.ProtocolProxyAliasIPv4 = config.ProtocolProxyAliasIPv4
	for _, scope := range []string{"business", "calibration"} {
		public, e := labListen(config, scope, "public", config.ListenIP)
		if e != nil {
			return nil, e
		}
		l.listeners = append(l.listeners, public)
		l.recordPhysicalPort(scope, "public", public.Addr().(*net.TCPAddr).Port)
		private, e := labListen(config, scope, "private", "127.0.0.1")
		if e != nil {
			return nil, e
		}
		l.listeners = append(l.listeners, private)
		l.recordPhysicalPort(scope, "private", private.Addr().(*net.TCPAddr).Port)
		guard, refusedPort, e := reserveRefusedPortAt(listenIP, labPort(config, scope, "refusal"))
		if e != nil {
			return nil, e
		}
		l.guards = append(l.guards, guard)
		l.recordPhysicalPort(scope, "refusal", refusedPort)
		for _, name := range names {
			port := public.Addr().(*net.TCPAddr).Port
			condition, backend := "both", public.Addr().String()
			if name == "alpha" {
				condition = "direct_only"
			}
			if name == "download" {
				condition = "proxy_stalls_body"
				if l.physicalDownloadScenario != "" {
					condition, _, _, _ = physicalDownloadScene(l.physicalDownloadScenario)
				}
			}
			if name == "beta" || name == "download-proxy-only" {
				port, condition, backend = refusedPort, "proxy_only", private.Addr().String()
			}
			if public.Addr().(*net.TCPAddr).IP.IsUnspecified() && condition != "proxy_only" {
				backend = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
			}
			host := name + "." + scope + "." + l.manifest.RunID + ".targetlab.test"
			target := Target{Name: name, Scope: scope, Condition: condition, URL: "https://" + net.JoinHostPort(host, strconv.Itoa(port))}
			l.targets[net.JoinHostPort(host, strconv.Itoa(port))] = destination{target, backend}
			if name == "download" || name == "download-control" || name == "download-proxy-only" {
				l.addDownloadTarget(target)
			} else {
				l.manifest.Targets = append(l.manifest.Targets, target)
			}
			if name == "health" && scope == "business" {
				l.manifest.HealthURL = target.URL + "/v1/health"
			}
		}
		l.serveTLS(public, cert, scope, false)
		l.serveTLS(private, cert, scope, true)
	}
	proxy, err := labListen(config, "", "proxy", config.ListenIP)
	if err != nil {
		return nil, err
	}
	l.listeners = append(l.listeners, proxy)
	l.recordPhysicalPort("", "proxy", proxy.Addr().(*net.TCPAddr).Port)
	proxyAdvertise, dnsAdvertise := config.AdvertiseIP, config.AdvertiseIP
	if config.Physical != nil {
		proxyAdvertise, dnsAdvertise = config.Physical.Spec.ProxyAdvertiseIP, config.Physical.Spec.DNSAdvertiseIP
	}
	l.manifest.ProxyAddress = net.JoinHostPort(proxyAdvertise, strconv.Itoa(proxy.Addr().(*net.TCPAddr).Port))
	server := &http.Server{Handler: http.HandlerFunc(l.connect), ReadHeaderTimeout: 3 * time.Second, IdleTimeout: 5 * time.Second}
	l.servers = append(l.servers, server)
	l.wg.Add(1)
	go func() { defer l.wg.Done(); _ = server.Serve(proxy) }()
	l.dns, err = net.ListenUDP("udp4", &net.UDPAddr{IP: listenIP, Port: labPort(config, "", "dns")})
	if err != nil {
		return nil, err
	}
	l.recordPhysicalPort("", "dns", l.dns.LocalAddr().(*net.UDPAddr).Port)
	l.manifest.DNSAddress = net.JoinHostPort(dnsAdvertise, strconv.Itoa(l.dns.LocalAddr().(*net.UDPAddr).Port))
	if config.EnableExtended {
		if err = l.startProtocols(config, cert); err != nil {
			return nil, err
		}
	}
	l.wg.Add(1)
	go l.serveDNS()
	return l, nil
}

func initialManifest(run string) Manifest {
	return Manifest{SchemaVersion: 1, RunID: run, HostOS: runtime.GOOS,
		Protocols:     []string{"HTTPS/TCP/IPv4", "HTTP CONNECT/TCP/IPv4", "DNS/UDP/IPv4"},
		EvidenceLevel: "controlled_host_fixture_not_android_acceptance",
		Unsupported:   []string{"IPv6", "UDP relay", "QUIC", "DNS over TCP", "DNS failure injection", "native fallback comparison", "NetPilot data plane"}}
}

func (l *Lab) Manifest() Manifest {
	result := l.manifest
	result.Targets = append([]Target(nil), result.Targets...)
	result.Unsupported = append([]string(nil), result.Unsupported...)
	result.Protocols = append([]string(nil), result.Protocols...)
	result.Capabilities = append([]ProtocolCapability(nil), result.Capabilities...)
	result.ProtocolTargets = append([]ProtocolTarget(nil), result.ProtocolTargets...)
	result.SOCKS5Addresses = cloneStringMap(result.SOCKS5Addresses)
	result.DNSAddresses = cloneStringMap(result.DNSAddresses)
	result.DownloadTargets = append([]DownloadTarget(nil), result.DownloadTargets...)
	return result
}

func (l *Lab) Receipts() ([]Receipt, []ProxyReceipt) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Receipt(nil), l.receipts...), append([]ProxyReceipt(nil), l.proxyReceipts...)
}

// ResourceSnapshot is a read-only owned-lab receipt, not host/device health.
// CloseComplete is published only after all server/DNS/proxy workers joined.
func (l *Lab) ResourceSnapshot() map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := map[string]any{"close_requested": l.closed, "close_completed": l.closeCompleted,
		"active_connections": len(l.connections)}
	if l.physicalDownloadScenario != "" {
		result["active_download_handlers"] = l.physicalDownloadActive
		result["held_request_id"] = l.physicalHeldID
		result["held_state"] = l.physicalHeldState
	}
	return result
}

func (l *Lab) serveTLS(listener net.Listener, cert tls.Certificate, scope string, private bool) {
	writeTimeout := 5 * time.Second
	if l.physicalDownloadScenario != "" {
		writeTimeout = physicalDownloadHeldMaxWait + 5*time.Second
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { l.respond(w, r, scope, private) }), ReadHeaderTimeout: 3 * time.Second, WriteTimeout: writeTimeout, IdleTimeout: 3 * time.Second}
	l.servers = append(l.servers, server)
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		_ = server.Serve(tls.NewListener(listener, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}))
	}()
}

func (l *Lab) respond(w http.ResponseWriter, r *http.Request, scope string, private bool) {
	if _, exists := l.downloads[r.Host]; exists {
		l.respondDownload(w, r, scope, private)
		return
	}
	d, exists := l.targets[r.Host]
	healthCheck := exists && d.target.Name == "health" && r.URL.Path == "/v1/health"
	if !exists || d.target.Scope != scope || (d.target.Name == "beta") != private || (r.Method != http.MethodGet && !(healthCheck && r.Method == http.MethodHead)) || r.URL.RawQuery != "" {
		http.Error(w, "target or method rejected", http.StatusBadRequest)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/receipt/")
	if healthCheck {
		identity := make([]byte, 16)
		if _, err := rand.Read(identity); err != nil {
			http.Error(w, "identity unavailable", 503)
			return
		}
		id, scope = "health-"+hex.EncodeToString(identity), "health_check"
	} else if r.URL.Path != "/v1/receipt/"+id || !requestID.MatchString(id) || (scope == "calibration") != strings.HasPrefix(id, "cal-") {
		http.Error(w, "request identity rejected", http.StatusBadRequest)
		return
	}
	l.mu.Lock()
	owner, proxied := l.proxyOwners[r.RemoteAddr]
	if l.closed || len(l.receipts) >= maxReceipts {
		l.mu.Unlock()
		http.Error(w, "receipt capacity exhausted", http.StatusServiceUnavailable)
		return
	}
	egress := "DIRECT"
	if proxied {
		egress = "CONTROLLED_PROXY"
	}
	if private && !proxied || proxied && (owner.authority != r.Host || d.target.Condition == "direct_only") {
		l.mu.Unlock()
		http.Error(w, "proxy ownership missing", http.StatusForbidden)
		return
	}
	payload := strings.Repeat("netpilot-targetlab-v1:"+l.manifest.RunID+":"+d.target.Name+":"+id+"\n", 64)
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if local == nil {
		l.mu.Unlock()
		http.Error(w, "source socket identity unavailable", http.StatusServiceUnavailable)
		return
	}
	response := Response{RunID: l.manifest.RunID, RequestID: id, Target: d.target.Name, Scope: scope, Egress: egress, ConnectionID: owner.id, ObservedPeer: r.RemoteAddr, ObservedLocal: local.String(), Payload: payload, PayloadSHA256: hash([]byte(payload))}
	body, _ := json.Marshal(response)
	l.receipts = append(l.receipts, Receipt{Response: response, BodySHA256: hash(body), BodyBytes: len(body), Method: r.Method, Time: time.Now().UTC()})
	l.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (l *Lab) connect(w http.ResponseWriter, r *http.Request) {
	d, exists := l.targets[r.Host]
	if r.Method != http.MethodConnect || !exists || r.URL.Host != r.Host || r.ContentLength > 0 {
		l.recordRejectedConnect(r)
		http.Error(w, "authority rejected", http.StatusForbidden)
		return
	}
	select {
	case l.slots <- struct{}{}:
		defer func() { <-l.slots }()
	default:
		http.Error(w, "capacity exhausted", 503)
		return
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		http.Error(w, "identity unavailable", 503)
		return
	}
	receipt := ProxyReceipt{ConnectionID: hex.EncodeToString(idBytes), Authority: r.Host, Scope: d.target.Scope, ObservedClient: r.RemoteAddr, Outcome: "denied_before_connect"}
	w.Header().Set("X-Targetlab-Connection-ID", receipt.ConnectionID)
	if d.target.Condition == "direct_only" {
		l.recordProxy(receipt)
		http.Error(w, "controlled path unavailable", 502)
		return
	}
	upstream, err := net.DialTimeout("tcp4", d.backend, 2*time.Second)
	if err != nil {
		receipt.Outcome = "backend_connect_failed"
		l.recordProxy(receipt)
		http.Error(w, "backend unavailable", 502)
		return
	}
	defer upstream.Close()
	client, buffered, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer client.Close()
	if !l.track(client, upstream) {
		return
	}
	defer l.untrack(client, upstream)
	receipt.Outcome, receipt.OutboundLocal = "connected", upstream.LocalAddr().String()
	receipt.OutboundRemote = upstream.RemoteAddr().String()
	l.mu.Lock()
	l.proxyOwners[receipt.OutboundLocal] = proxyOwner{receipt.ConnectionID, r.Host}
	l.mu.Unlock()
	defer func() { l.mu.Lock(); delete(l.proxyOwners, receipt.OutboundLocal); l.mu.Unlock() }()
	l.recordProxy(receipt)
	connectionBudget := 15 * time.Second
	if l.physicalDownloadScenario != "" {
		connectionBudget = physicalDownloadHeldMaxWait + 5*time.Second
	}
	_ = client.SetDeadline(time.Now().Add(connectionBudget))
	_ = upstream.SetDeadline(time.Now().Add(connectionBudget))
	if _, err = buffered.WriteString("HTTP/1.1 200 Connection Established\r\nX-Targetlab-Connection-ID: " + receipt.ConnectionID + "\r\n\r\n"); err != nil {
		return
	}
	if err = buffered.Flush(); err != nil {
		return
	}
	done := make(chan struct{})
	go func() { _, _ = io.Copy(upstream, buffered); _ = upstream.Close(); close(done) }()
	_, _ = io.Copy(client, upstream)
	_ = client.Close()
	_ = upstream.Close()
	<-done
}

// Observe only the existing 403 branch, before slots, identity or upstream dial.
// The case allowlist is unchanged. Unknown input is hashed, never echoed; no
// headers, URL userinfo or credentials enter the receipt. Even an owned host
// with a wrong port stays unattributed until the Native socket/lane is joined.
func (l *Lab) recordRejectedConnect(r *http.Request) {
	receipt := ProxyReceipt{Scope: "unattributed", Outcome: "denied_before_connect",
		AuthoritySHA256: hash([]byte(r.Host)), RejectionReason: "unknown_authority",
		HTTPStatus: http.StatusForbidden, UpstreamConnectState: "not_started", ObservedUnixMS: time.Now().UnixMilli(),
		ObservedClient: r.RemoteAddr}
	if _, exists := l.targets[r.Host]; exists {
		receipt.Authority, receipt.RejectionReason = r.Host, "invalid_connect_request"
	} else if host, port, err := net.SplitHostPort(r.Host); err == nil {
		if numeric, err := strconv.ParseUint(port, 10, 16); err == nil && numeric > 0 && strconv.FormatUint(numeric, 10) == port {
			for authority := range l.targets {
				ownedHost, _, err := net.SplitHostPort(authority)
				if err == nil && host == ownedHost {
					receipt.Authority, receipt.RejectionReason = r.Host, "owned_host_wrong_port"
					break
				}
			}
		}
	}
	l.recordProxy(receipt) // Existing mutex and maxReceipts bound, including denials.
}

func (l *Lab) recordProxy(receipt ProxyReceipt) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.proxyReceipts) < maxReceipts {
		l.proxyReceipts = append(l.proxyReceipts, receipt)
	}
}
func (l *Lab) track(connections ...net.Conn) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return false
	}
	for _, c := range connections {
		l.connections[c] = struct{}{}
	}
	l.wg.Add(1)
	return true
}
func (l *Lab) untrack(connections ...net.Conn) {
	l.mu.Lock()
	for _, c := range connections {
		delete(l.connections, c)
	}
	l.mu.Unlock()
	l.wg.Done()
}

func (l *Lab) Close() error {
	l.closeOnce.Do(func() {
		if l.extended != nil {
			l.extended.close()
		}
		l.mu.Lock()
		l.closed = true
		for c := range l.connections {
			_ = c.Close()
		}
		l.mu.Unlock()
		for _, s := range l.servers {
			_ = s.Close()
		}
		for _, listener := range l.listeners {
			_ = listener.Close()
		}
		for _, guard := range l.guards {
			_ = guard.Close()
		}
		if l.dns != nil {
			_ = l.dns.Close()
		}
		l.wg.Wait()
		l.mu.Lock()
		l.closeCompleted = true
		l.mu.Unlock()
	})
	return nil
}

func (l *Lab) serveDNS() {
	defer l.wg.Done()
	buffer := make([]byte, 4096)
	for {
		n, peer, err := l.dns.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		var query dnsmessage.Message
		if query.Unpack(buffer[:n]) != nil || query.Response || len(query.Questions) != 1 {
			continue
		}
		q := query.Questions[0]
		answer := dnsmessage.Message{Header: dnsmessage.Header{ID: query.ID, Response: true, Authoritative: true, RecursionDesired: query.RecursionDesired}, Questions: query.Questions}
		known := false
		var protocolIP net.IP
		if l.extended != nil {
			protocolIP = l.extended.dnsHosts[strings.ToLower(q.Name.String())]
			known = protocolIP != nil
		}
		for authority := range l.targets {
			host, _, _ := net.SplitHostPort(authority)
			if strings.EqualFold(q.Name.String(), host+".") {
				known = true
				break
			}
		}
		if !known {
			answer.RCode = dnsmessage.RCodeNameError
		} else if protocolIP != nil {
			answer.Answers = protocolDNSAnswer(q, protocolIP)
		} else if q.Type == dnsmessage.TypeA && q.Class == dnsmessage.ClassINET {
			var ip [4]byte
			copy(ip[:], l.advertise.To4())
			answer.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: l.dnsAnswerTTL}, Body: &dnsmessage.AResource{A: ip}}}
		}
		packed, err := answer.Pack()
		if err == nil {
			_, _ = l.dns.WriteToUDP(packed, peer)
		}
	}
}

func certificate(hosts []string) (tls.Certificate, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	now := time.Now()
	caTemplate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "NetPilot isolated targetlab CA"}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	ca, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: hosts, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, caTemplate, &leafKey.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return tls.Certificate{Certificate: [][]byte{der, ca}, PrivateKey: leafKey}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca}), nil
}

func hash(bytes []byte) string { result := sha256.Sum256(bytes); return hex.EncodeToString(result[:]) }

// NewCalibrationTransport deliberately selects paths ONLY for independent lab
// calibration. It is not an application/VPN driver and only accepts cal targets.
func NewCalibrationTransport(manifest Manifest, proxy bool) (*http.Transport, error) {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(manifest.CA)) {
		return nil, errors.New("invalid calibration CA")
	}
	allowed := map[string]bool{}
	downloads := map[string]bool{}
	for _, target := range manifest.Targets {
		if target.Scope == "calibration" {
			u, err := url.Parse(target.URL)
			if err != nil {
				return nil, err
			}
			allowed[u.Host] = true
		}
	}
	for _, target := range manifest.DownloadTargets {
		if target.Scope == "calibration" {
			u, err := url.Parse(target.URL)
			if err != nil {
				return nil, err
			}
			allowed[u.Host], downloads[u.Host] = true, true
		}
	}
	dialer := &net.Dialer{Timeout: 2 * time.Second, Resolver: &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp4", manifest.DNSAddress)
	}}}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, ForceAttemptHTTP2: false, TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 2 * time.Second}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if proxy && addr == manifest.ProxyAddress {
			return dialer.DialContext(ctx, "tcp4", addr)
		}
		if proxy || !allowed[addr] {
			return nil, errors.New("calibration authority rejected")
		}
		return dialer.DialContext(ctx, "tcp4", addr)
	}
	transport.Proxy = func(r *http.Request) (*url.URL, error) {
		prefix := "/v1/receipt/"
		if downloads[r.URL.Host] {
			prefix = "/v1/download/"
		}
		id := strings.TrimPrefix(r.URL.Path, prefix)
		if !allowed[r.URL.Host] || r.Method != http.MethodGet || r.URL.RawQuery != "" || r.URL.Path != prefix+id || !strings.HasPrefix(id, "cal-") || !requestID.MatchString(id) {
			return nil, errors.New("calibration cannot request business targets")
		}
		if proxy {
			return &url.URL{Scheme: "http", Host: manifest.ProxyAddress}, nil
		}
		return nil, nil
	}
	return transport, nil
}
