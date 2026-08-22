package targetlab

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	mh "github.com/metacubex/http"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	mtls "github.com/metacubex/tls"
)

type ProtocolCalibrationAttempt struct {
	Target             string `json:"target"`
	Protocol           string `json:"protocol"`
	AddressFamily      string `json:"address_family"`
	RequestID          string `json:"request_id"`
	Path               string `json:"path"`
	ExpectedSuccess    bool   `json:"expected_success"`
	Success            bool   `json:"success"`
	ConditionConfirmed bool   `json:"condition_confirmed"`
	Outcome            string `json:"outcome"`
	BodySHA256         string `json:"body_sha256,omitempty"`
	BodyBytes          int    `json:"body_bytes,omitempty"`
	SessionID          string `json:"session_id,omitempty"`
	AssociationID      string `json:"association_id,omitempty"`
	FlowID             string `json:"flow_id,omitempty"`
	SentDatagrams      int    `json:"sent_datagrams"`
	MatchedWireSHA256  string `json:"matched_wire_sha256,omitempty"`
	ElapsedMS          int64  `json:"elapsed_ms"`
}
type ProtocolCalibrationReport struct {
	RunID            string                       `json:"run_id"`
	Scope            string                       `json:"scope"`
	Status           string                       `json:"status"`
	Passed           bool                         `json:"passed"`
	Attempts         []ProtocolCalibrationAttempt `json:"attempts"`
	Capabilities     []ProtocolCapability         `json:"capabilities"`
	DeviceValidation string                       `json:"device_validation"`
}
type packetTrace struct {
	mu                                    sync.Mutex
	controlLocal, controlRemote, udpLocal string
	hashes                                []string
	sent                                  int
}

func (t *packetTrace) record(payload []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sent++
	if len(t.hashes) < 256 {
		t.hashes = append(t.hashes, hash(payload))
	}
}
func (t *packetTrace) snapshot() (string, string, string, []string, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.controlLocal, t.controlRemote, t.udpLocal, append([]string(nil), t.hashes...), t.sent
}
func (t *packetTrace) control(conn net.Conn) {
	t.mu.Lock()
	t.controlLocal, t.controlRemote = conn.LocalAddr().String(), conn.RemoteAddr().String()
	t.mu.Unlock()
}
func (t *packetTrace) udp(conn net.Conn) {
	t.mu.Lock()
	t.udpLocal = conn.LocalAddr().String()
	t.mu.Unlock()
}

type socksReplyError struct{ code byte }

func (e socksReplyError) Error() string { return "controlled SOCKS request rejected" }
func openCalibrationSOCKS(ctx context.Context, address string, command byte, authority string, trace *packetTrace) (net.Conn, string, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, "", err
	}
	trace.control(conn)
	failed := true
	defer func() {
		if failed {
			conn.Close()
		}
	}()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	if _, err = conn.Write([]byte{5, 1, 0}); err != nil {
		return nil, "", err
	}
	var method [2]byte
	if _, err = io.ReadFull(conn, method[:]); err != nil {
		return nil, "", err
	}
	if method != [2]byte{5, 0} {
		return nil, "", errors.New("SOCKS method rejected")
	}
	encoded, err := encodeSOCKSAddress(authority)
	if err != nil {
		return nil, "", err
	}
	if _, err = conn.Write(append([]byte{5, command, 0}, encoded...)); err != nil {
		return nil, "", err
	}
	var header [4]byte
	if _, err = io.ReadFull(conn, header[:]); err != nil {
		return nil, "", err
	}
	if header[0] != 5 || header[2] != 0 {
		return nil, "", errors.New("SOCKS response invalid")
	}
	bound, err := readSOCKSAddress(conn, header[3])
	if err != nil {
		return nil, "", err
	}
	if header[1] != 0 {
		return nil, "", socksReplyError{header[1]}
	}
	failed = false
	return conn, bound, nil
}
func protocolCalibrationTargetAllowed(manifest Manifest, target ProtocolTarget) bool {
	if target.Scope != "calibration" {
		return false
	}
	for _, allowed := range manifest.ProtocolTargets {
		if allowed == target {
			return true
		}
	}
	return false
}
func protocolCalibrationDestination(ctx context.Context, manifest Manifest, target ProtocolTarget) (*net.UDPAddr, error) {
	if !protocolCalibrationTargetAllowed(manifest, target) {
		return nil, errors.New("protocol calibration target rejected")
	}
	host, portText, err := net.SplitHostPort(protocolAuthority(target))
	if err != nil {
		return nil, err
	}
	family := "ip4"
	if target.AddressFamily == "ipv6" {
		family = "ip6"
	}
	dnsAddress := manifest.DNSAddresses[target.AddressFamily]
	if dnsAddress == "" {
		dnsAddress = manifest.DNSAddress
	}
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", dnsAddress)
	}}
	ips, err := resolver.LookupNetIP(ctx, family, host)
	if err != nil || len(ips) != 1 {
		return nil, errors.New("controlled DNS family response missing")
	}
	if ips[0].String() != net.ParseIP(target.AdvertiseIP).String() {
		return nil, errors.New("controlled DNS returned wrong destination")
	}
	port, _ := strconv.Atoi(portText)
	return &net.UDPAddr{IP: net.IP(ips[0].AsSlice()), Port: port}, nil
}

type calibrationPacketConn struct {
	conn      *net.UDPConn
	control   net.Conn
	remote    *net.UDPAddr
	authority string
	proxy     bool
	trace     *packetTrace
	closeOnce sync.Once
}

func (c *calibrationPacketConn) ReadFrom(buffer []byte) (int, net.Addr, error) {
	if !c.proxy {
		n, err := c.conn.Read(buffer)
		return n, c.remote, err
	}
	wire := make([]byte, 65535)
	n, err := c.conn.Read(wire)
	if err != nil {
		return 0, nil, err
	}
	if n < 4 || wire[0] != 0 || wire[1] != 0 || wire[2] != 0 {
		return 0, nil, errors.New("fragmented SOCKS response rejected")
	}
	reader := &sliceReader{data: wire[4:n]}
	authority, err := readSOCKSAddress(reader, wire[3])
	if err != nil || (authority != c.authority && authority != c.remote.String()) {
		return 0, nil, errors.New("SOCKS response authority mismatch")
	}
	if len(reader.data) > len(buffer) {
		return 0, nil, errors.New("SOCKS response truncated")
	}
	return copy(buffer, reader.data), c.remote, nil
}
func (c *calibrationPacketConn) WriteTo(payload []byte, address net.Addr) (int, error) {
	if address.String() != c.remote.String() {
		return 0, errors.New("calibration target changed")
	}
	wire := payload
	if c.proxy {
		encoded, err := encodeSOCKSAddress(c.authority)
		if err != nil {
			return 0, err
		}
		wire = append(append([]byte{0, 0, 0}, encoded...), payload...)
	}
	n, err := c.conn.Write(wire)
	if err != nil {
		return 0, err
	}
	if n != len(wire) {
		return 0, io.ErrShortWrite
	}
	c.trace.record(payload)
	return len(payload), nil
}
func (c *calibrationPacketConn) Close() error {
	c.closeOnce.Do(func() {
		c.conn.Close()
		if c.control != nil {
			c.control.Close()
		}
	})
	return nil
}
func (c *calibrationPacketConn) LocalAddr() net.Addr               { return c.conn.LocalAddr() }
func (c *calibrationPacketConn) SetDeadline(t time.Time) error     { return c.conn.SetDeadline(t) }
func (c *calibrationPacketConn) SetReadDeadline(t time.Time) error { return c.conn.SetReadDeadline(t) }
func (c *calibrationPacketConn) SetWriteDeadline(t time.Time) error {
	return c.conn.SetWriteDeadline(t)
}
func newProtocolCalibrationPacket(ctx context.Context, manifest Manifest, target ProtocolTarget, proxy bool, trace *packetTrace) (*calibrationPacketConn, error) {
	remote, err := protocolCalibrationDestination(ctx, manifest, target)
	if err != nil {
		return nil, err
	}
	wireRemote := remote
	var control net.Conn
	if proxy {
		address := manifest.SOCKS5Addresses[target.AddressFamily]
		if address == "" {
			return nil, errors.New("SOCKS family unavailable")
		}
		bound := ""
		control, bound, err = openCalibrationSOCKS(ctx, address, 3, "0.0.0.0:0", trace)
		if err != nil {
			return nil, err
		}
		wireRemote, err = net.ResolveUDPAddr("udp", bound)
		if err != nil {
			control.Close()
			return nil, err
		}
	}
	network := "udp4"
	if wireRemote.IP.To4() == nil {
		network = "udp6"
	}
	conn, err := net.DialUDP(network, nil, wireRemote)
	if err != nil {
		if control != nil {
			control.Close()
		}
		return nil, err
	}
	trace.udp(conn)
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	return &calibrationPacketConn{conn: conn, control: control, remote: remote, authority: protocolAuthority(target), proxy: proxy, trace: trace}, nil
}
func calibrationRoots(manifest Manifest) (*x509.CertPool, error) {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(manifest.CA)) {
		return nil, errors.New("invalid protocol calibration CA")
	}
	return roots, nil
}
func exchangeProtocolCalibration(ctx context.Context, manifest Manifest, target ProtocolTarget, id string, proxy bool, trace *packetTrace) ([]byte, string, error) {
	if !protocolCalibrationTargetAllowed(manifest, target) || !strings.HasPrefix(id, "cal-") {
		return nil, "", errors.New("calibration scope rejected")
	}
	if target.Protocol == "udp_receipt" {
		packet, err := newProtocolCalibrationPacket(ctx, manifest, target, proxy, trace)
		if err != nil {
			return nil, "", err
		}
		defer packet.Close()
		request, _ := json.Marshal(udpRequest{RunID: manifest.RunID, RequestID: id})
		if _, err = packet.WriteTo(request, packet.remote); err != nil {
			return nil, "", err
		}
		buffer := make([]byte, 8192)
		n, _, err := packet.ReadFrom(buffer)
		return buffer[:n], "complete_udp_response", err
	}
	roots, err := calibrationRoots(manifest)
	if err != nil {
		return nil, "", err
	}
	host, _, _ := net.SplitHostPort(protocolAuthority(target))
	url := target.URL + "/v1/receipt/" + id
	if target.Protocol == "http3_quic" {
		packet, err := newProtocolCalibrationPacket(ctx, manifest, target, proxy, trace)
		if err != nil {
			return nil, "", err
		}
		defer packet.Close()
		var dialCalls atomic.Int32
		transport := &http3.Transport{TLSClientConfig: &mtls.Config{RootCAs: roots, ServerName: host, MinVersion: mtls.VersionTLS13}, QUICConfig: &quic.Config{Versions: []quic.Version{quic.Version1}, Allow0RTT: false, HandshakeIdleTimeout: 700 * time.Millisecond, MaxIdleTimeout: time.Second, DisablePathMTUDiscovery: true}, DisableCompression: true, Dial: func(ctx context.Context, authority string, tlsConfig *mtls.Config, config *quic.Config) (*quic.Conn, error) {
			if authority != protocolAuthority(target) || dialCalls.Add(1) != 1 {
				return nil, errors.New("calibration redial rejected")
			}
			return quic.Dial(ctx, packet, packet.remote, tlsConfig, config)
		}}
		defer transport.Close()
		request, err := mh.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, "", err
		}
		response, err := transport.RoundTrip(request)
		if err != nil {
			return nil, "", err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024+1))
		if err != nil || response.StatusCode != 200 || response.ProtoMajor != 3 || int64(len(body)) != response.ContentLength || len(body) > 64*1024 {
			return nil, "", errors.New("incomplete HTTP3 response")
		}
		return body, "complete_verified_http3_response", nil
	}
	if target.Protocol != "https_tcp" {
		return nil, "", errors.New("unsupported protocol")
	}
	destination, err := protocolCalibrationDestination(ctx, manifest, target)
	if err != nil {
		return nil, "", err
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, ForceAttemptHTTP2: false, DialContext: func(ctx context.Context, _, authority string) (net.Conn, error) {
		if authority != protocolAuthority(target) {
			return nil, errors.New("calibration authority changed")
		}
		if proxy {
			conn, _, err := openCalibrationSOCKS(ctx, manifest.SOCKS5Addresses[target.AddressFamily], 1, authority, trace)
			return conn, err
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp6", destination.String())
	}}
	defer transport.CloseIdleConnections()
	request, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, "", err
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024+1))
	if err != nil || response.StatusCode != 200 || int64(len(body)) != response.ContentLength || len(body) > 64*1024 {
		return nil, "", errors.New("incomplete HTTPS response")
	}
	return body, "complete_verified_https_response", nil
}
func CalibrateProtocols(ctx context.Context, lab *Lab) (ProtocolCalibrationReport, error) {
	manifest := lab.Manifest()
	report := ProtocolCalibrationReport{RunID: manifest.RunID, Scope: "isolated_protocol_calibration_only", Status: "not_run", Capabilities: manifest.Capabilities, DeviceValidation: "not_run"}
	if lab.extended == nil {
		return report, nil
	}
	report.Passed = true
	report.Status = "passed"
	for _, target := range manifest.ProtocolTargets {
		if target.Scope != "calibration" {
			continue
		}
		for _, proxy := range []bool{false, true} {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			attempt := ProtocolCalibrationAttempt{Target: target.Name, Protocol: target.Protocol, AddressFamily: target.AddressFamily, RequestID: "cal-" + randomIdentity(), Path: "DIRECT", ExpectedSuccess: target.Condition != "proxy_only"}
			if proxy {
				attempt.Path = "CONTROLLED_PROXY"
				attempt.ExpectedSuccess = target.Condition != "direct_only"
			}
			start := time.Now()
			attemptCtx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
			trace := &packetTrace{}
			body, outcome, err := exchangeProtocolCalibration(attemptCtx, manifest, target, attempt.RequestID, proxy, trace)
			cancel()
			attempt.ElapsedMS = time.Since(start).Milliseconds()
			_, _, _, _, attempt.SentDatagrams = trace.snapshot()
			if err == nil {
				var response ProtocolResponse
				attempt.Outcome = "response_contract_failed"
				if json.Unmarshal(body, &response) == nil && validateProtocolResponse(manifest, target, attempt.RequestID, attempt.Path, response) {
					attempt.BodyBytes, attempt.BodySHA256, attempt.SessionID, attempt.AssociationID, attempt.FlowID = len(body), hash(body), response.SessionID, response.AssociationID, response.FlowID
					attempt.Success = true
					attempt.Outcome = outcome
					attempt.ConditionConfirmed = attempt.ExpectedSuccess && correlateProtocolResponse(lab, target, response, body, trace)
					if target.Protocol == "udp_receipt" && attempt.SentDatagrams != 1 {
						attempt.ConditionConfirmed = false
					}
				}
			} else {
				attempt.Outcome = "transport_failed_unconfirmed"
				if !attempt.ExpectedSuccess {
					confirmProtocolFailure(lab, target, proxy, err, trace, &attempt)
				}
			}
			report.Attempts = append(report.Attempts, attempt)
			report.Passed = report.Passed && attempt.ConditionConfirmed
		}
	}
	if len(report.Attempts) == 0 {
		report.Status = "not_run"
		report.Passed = false
	} else if !report.Passed {
		report.Status = "failed"
	}
	return report, nil
}
func validateProtocolResponse(manifest Manifest, target ProtocolTarget, id, path string, response ProtocolResponse) bool {
	if response.SessionKind != protocolSessionKind(target.Protocol, path) {
		return false
	}
	return response.RunID == manifest.RunID && response.RequestID == id && response.Target == target.Name && response.Scope == "calibration" && response.Egress == path && response.Protocol == target.Protocol && response.AddressFamily == target.AddressFamily && response.Authority == protocolAuthority(target) && response.SessionID != "" && response.ObservedPeer != "" && response.ObservedLocal != "" && response.Payload == protocolPayload(manifest.RunID, id, target) && response.PayloadSHA256 == hash([]byte(response.Payload)) && (path != "DIRECT" || (response.AssociationID == "" && response.FlowID == "" && response.ConnectionID == ""))
}
func correlateProtocolResponse(lab *Lab, target ProtocolTarget, response ProtocolResponse, body []byte, trace *packetTrace) bool {
	evidence := lab.ProtocolEvidence()
	matched := 0
	for _, receipt := range evidence.Receipts {
		if receipt.Response == response && receipt.BodySHA256 == hash(body) && receipt.BodyBytes == len(body) {
			matched++
		}
	}
	if matched != 1 || evidence.Dropped != 0 {
		return false
	}
	controlLocal, _, udpLocal, _, _ := trace.snapshot()
	if response.Egress == "DIRECT" {
		return target.Protocol == "https_tcp" || response.ObservedPeer == udpLocal
	}
	flowMatched := false
	for _, flow := range evidence.Flows {
		if flow.FlowID == response.FlowID && flow.Authority == response.Authority && flow.OutboundLocal == response.ObservedPeer && flow.OutboundRemote == response.ObservedLocal && flow.Protocol == response.Protocol && flow.AddressFamily == response.AddressFamily && flow.Scope == "calibration" {
			flowMatched = true
		}
	}
	if !flowMatched {
		return false
	}
	if target.Protocol == "https_tcp" {
		for _, flow := range evidence.Flows {
			if flow.FlowID == response.FlowID && flow.ObservedClient == controlLocal {
				return true
			}
		}
		return false
	}
	for _, association := range evidence.Associations {
		if association.AssociationID == response.AssociationID && association.ObservedClient == controlLocal && association.Outcome == "opened" {
			return true
		}
	}
	return false
}
func confirmProtocolFailure(lab *Lab, target ProtocolTarget, proxy bool, err error, trace *packetTrace, attempt *ProtocolCalibrationAttempt) {
	evidence := lab.ProtocolEvidence()
	controlLocal, _, udpLocal, hashes, _ := trace.snapshot()
	authority := protocolAuthority(target)
	if target.Protocol == "https_tcp" {
		if !proxy && errors.Is(err, syscall.ECONNREFUSED) {
			attempt.Outcome = "tcp_refused"
			attempt.ConditionConfirmed = true
		}
		var rejection socksReplyError
		if proxy && errors.As(err, &rejection) && rejection.code == 2 {
			for _, flow := range evidence.Flows {
				if flow.Authority == authority && flow.ObservedClient == controlLocal && flow.Outcome == "denied_before_connect" {
					attempt.Outcome = "proxy_denied_before_connect"
					attempt.FlowID = flow.FlowID
					attempt.ConditionConfirmed = true
				}
			}
		}
		return
	}
	expectedStage := "controlled_blackhole"
	if proxy {
		expectedStage = "proxy_denied_before_forward"
	}
	for _, packet := range evidence.Datagrams {
		if packet.Stage != expectedStage || packet.Authority != authority || packet.Protocol != target.Protocol || packet.AddressFamily != target.AddressFamily || packet.ObservedPeer != udpLocal {
			continue
		}
		for _, sent := range hashes {
			if packet.PayloadSHA256 == sent {
				attempt.MatchedWireSHA256 = sent
				attempt.AssociationID, attempt.FlowID = packet.AssociationID, packet.FlowID
				attempt.Outcome = expectedStage + "_wire_confirmed"
				attempt.ConditionConfirmed = true
				if proxy {
					attempt.ConditionConfirmed = false
					for _, association := range evidence.Associations {
						if association.AssociationID == packet.AssociationID && association.ObservedClient == controlLocal && association.Outcome == "opened" {
							attempt.ConditionConfirmed = true
						}
					}
				}
				return
			}
		}
	}
}
