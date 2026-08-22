// datagram-client is a bounded external workload, not a NetPilot probe. It uses
// ordinary OS UDP sockets and the supplied DNS endpoint; it never selects an
// adapter, protects a socket from VPN, or calls the product control plane.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mh "github.com/metacubex/http"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	mtls "github.com/metacubex/tls"
	"github.com/seanbao/netpilot/internal/acceptance/targetlab"
)

type tracedPacket struct {
	// Expose only PacketConn so QUIC's optimized WriteMsgUDP path cannot bypass
	// the workload's bounded trace. This client is not a throughput benchmark.
	net.PacketConn
	mu     sync.Mutex
	hashes []string
}

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func (p *tracedPacket) WriteTo(b []byte, a net.Addr) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n, err := p.PacketConn.WriteTo(b, a)
	if err == nil && n == len(b) {
		if len(p.hashes) < 256 {
			p.hashes = append(p.hashes, digest(b))
		}
	}
	return n, err
}

func (p *tracedPacket) closeAndSnapshot() ([]string, error) {
	// QUIC may retransmit CONNECTION_CLOSE after Transport.Close returns. Stop
	// the actual socket first, then wait for any successful in-flight write to
	// finish recording. Closing outside mu also unblocks a pending socket write.
	err := p.PacketConn.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.hashes...), err
}

func run(manifestPath, dnsAddress, name, protocol, family string) (report map[string]any, runErr error) {
	report = map[string]any{"passed": false, "socket_scope": "ordinary_OS_socket_no_VPN_bypass", "started_unix_ms": time.Now().UnixMilli(), "pid": os.Getpid(), "uid": os.Getuid()}
	defer func() {
		report["ended_unix_ms"] = time.Now().UnixMilli()
		if runErr != nil {
			report["error"] = runErr.Error()
		}
	}()
	data, err := os.ReadFile(manifestPath)
	if err != nil || len(data) > 256*1024 {
		return report, errors.New("bounded manifest unavailable")
	}
	var manifest targetlab.Manifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		return report, err
	}
	report["manifest_sha256"], report["run_id"] = digest(data), manifest.RunID
	var target *targetlab.ProtocolTarget
	for i := range manifest.ProtocolTargets {
		t := &manifest.ProtocolTargets[i]
		if t.Name == name && t.Protocol == protocol && t.AddressFamily == family && t.Scope == "business" {
			if target != nil {
				return report, errors.New("ambiguous target")
			}
			target = t
		}
	}
	if target == nil || len(manifest.RunID) != 16 || (protocol != "udp_receipt" && protocol != "http3_quic") || (family != "ipv4" && family != "ipv6") {
		return report, errors.New("target not in protocol manifest")
	}
	u, err := url.Parse(target.URL)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || !strings.HasSuffix(u.Hostname(), "."+manifest.RunID+".targetlab.test") {
		return report, errors.New("invalid controlled authority")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", dnsAddress)
	}}
	lookup, network := "ip4", "udp4"
	if family == "ipv6" {
		lookup, network = "ip6", "udp6"
	}
	ips, err := resolver.LookupNetIP(ctx, lookup, u.Hostname())
	if err != nil || len(ips) != 1 {
		return report, fmt.Errorf("controlled DNS resolution: %v, addresses=%v", err, ips)
	}
	remote, err := net.ResolveUDPAddr(network, net.JoinHostPort(ips[0].String(), u.Port()))
	if err != nil {
		return report, err
	}
	conn, err := net.ListenUDP(network, nil)
	if err != nil {
		return report, err
	}
	packet := &tracedPacket{PacketConn: conn}
	report["local_port"], report["destination"], report["hostname"] = conn.LocalAddr().(*net.UDPAddr).Port, remote.String(), u.Hostname()
	report["protocol"], report["address_family"] = protocol, family
	defer func() {
		hashes, err := packet.closeAndSnapshot()
		report["sent_datagram_sha256"] = hashes
		closed := err == nil || errors.Is(err, net.ErrClosed)
		report["write_trace_finalized"] = closed
		if !closed && runErr == nil {
			runErr = fmt.Errorf("close workload socket before final trace: %w", err)
			report["passed"] = false
		}
	}()
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(manifest.CA)) {
		return report, errors.New("run CA unavailable")
	}
	var dialCalls atomic.Int32
	transport := &http3.Transport{TLSClientConfig: &mtls.Config{RootCAs: roots, ServerName: u.Hostname(), MinVersion: mtls.VersionTLS13}, QUICConfig: &quic.Config{Versions: []quic.Version{quic.Version1}, Allow0RTT: false, HandshakeIdleTimeout: 5 * time.Second, MaxIdleTimeout: 10 * time.Second, DisablePathMTUDiscovery: true}, DisableCompression: true,
		Dial: func(ctx context.Context, authority string, tls *mtls.Config, config *quic.Config) (*quic.Conn, error) {
			if authority != u.Host || dialCalls.Add(1) != 1 {
				return nil, errors.New("unexpected authority or QUIC redial")
			}
			return quic.Dial(ctx, packet, remote, tls, config)
		}}
	defer transport.Close()
	rows := []map[string]any{}
	report["responses"] = rows
	var previousSession string
	for i := 0; i < 2; i++ {
		if i > 0 {
			time.Sleep(500 * time.Millisecond)
		}
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return report, err
		}
		id := "req-" + hex.EncodeToString(nonce[:])
		started := time.Now().UnixMilli()
		var body []byte
		verifiedTLS := false
		if protocol == "udp_receipt" {
			request, _ := json.Marshal(map[string]string{"run_id": manifest.RunID, "request_id": id})
			if err := packet.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				return report, err
			}
			if _, err := packet.WriteTo(request, remote); err != nil {
				return report, err
			}
			b := make([]byte, 8192)
			n, from, err := packet.ReadFrom(b)
			if err != nil {
				return report, err
			}
			if from.String() != remote.String() {
				return report, errors.New("UDP peer changed")
			}
			body = b[:n]
		} else {
			request, err := mh.NewRequestWithContext(ctx, "GET", target.URL+"/v1/receipt/"+id, nil)
			if err != nil {
				return report, err
			}
			response, err := transport.RoundTrip(request)
			if err != nil {
				return report, err
			}
			body, err = io.ReadAll(io.LimitReader(response.Body, 64*1024+1))
			response.Body.Close()
			if err != nil || len(body) > 64*1024 || response.StatusCode != 200 || response.ProtoMajor != 3 || int64(len(body)) != response.ContentLength || response.TLS == nil || len(response.TLS.VerifiedChains) == 0 {
				return report, errors.New("HTTP3 status, TLS or complete body contract failed")
			}
			verifiedTLS = true
		}
		var receipt targetlab.ProtocolResponse
		if err := json.Unmarshal(body, &receipt); err != nil {
			return report, err
		}
		count := 64
		if protocol == "udp_receipt" {
			count = 2
		}
		payload := strings.Repeat("targetlab-protocol-v1:"+manifest.RunID+":"+protocol+":"+name+":"+id+"\n", count)
		if receipt.RunID != manifest.RunID || receipt.RequestID != id || receipt.Target != name || receipt.Scope != "business" || receipt.Authority != u.Host || receipt.Protocol != protocol || receipt.AddressFamily != family || receipt.Payload != payload || receipt.PayloadSHA256 != digest([]byte(payload)) || receipt.SessionID == "" {
			return report, errors.New("controlled complete response identity failed")
		}
		expected := "DIRECT"
		if target.Condition == "proxy_only" {
			expected = "CONTROLLED_PROXY"
		}
		if receipt.Egress != expected {
			return report, errors.New("wrong server-observed egress")
		}
		if i > 0 && receipt.SessionID != previousSession {
			return report, errors.New("existing UDP/QUIC session changed")
		}
		previousSession = receipt.SessionID
		rows = append(rows, map[string]any{"request_id": id, "started_unix_ms": started, "ended_unix_ms": time.Now().UnixMilli(), "body_bytes": len(body), "body_sha256": digest(body), "verified_tls": verifiedTLS, "receipt": receipt})
		report["responses"] = rows
	}
	report["quic_dial_calls"], report["passed"] = dialCalls.Load(), true
	return report, nil
}

func main() {
	manifest := flag.String("manifest", "", "exact controlled targetlab manifest")
	dns := flag.String("dns", "", "DNS endpoint reached through ordinary OS sockets")
	name := flag.String("target", "", "declared business target name")
	protocol := flag.String("protocol", "", "udp_receipt or http3_quic")
	family := flag.String("family", "ipv4", "ipv4 or ipv6")
	flag.Parse()
	report, err := run(*manifest, *dns, *name, *protocol, *family)
	if encodeErr := json.NewEncoder(os.Stdout).Encode(report); encodeErr != nil {
		fmt.Fprintln(os.Stderr, encodeErr)
		os.Exit(1)
	}
	if err != nil {
		os.Exit(1)
	}
}
