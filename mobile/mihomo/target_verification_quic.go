package mihomo

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	http "github.com/metacubex/http"
	C "github.com/metacubex/mihomo/constant"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	tls "github.com/metacubex/tls"
	"github.com/seanbao/netpilot/internal/targetverify"
)

func verifyTargetQUIC(parent context.Context, request targetverify.Request, result targetverify.Result, proxy C.Proxy,
	destination *C.Metadata, roots *x509.CertPool, packetReady func(), validAddress func(netip.Addr) bool, recordChain func(C.Chain)) (out targetverify.Result) {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	addError := func(layer string, err error) {
		code, outcome := targetQUICFailure(ctx, err), "failed"
		if code == "timeout" || code == "canceled" || code == "byte_budget_exhausted" {
			outcome = "unknown"
		}
		result.Layers = append(result.Layers, targetverify.Layer{Name: layer, Outcome: outcome, Failure: code})
	}
	if !proxy.SupportUDP() {
		addError("adapter", C.ErrNotSupport)
		return result
	}
	packet, err := proxy.ListenPacketContext(ctx, destination)
	if err != nil || packet == nil {
		if packet != nil {
			_ = packet.Close()
		}
		addError("adapter", err)
		return result
	}
	result.Layers = append(result.Layers, targetverify.Layer{Name: "adapter", Outcome: "returned_packet_connection"})
	recordChain(packet.Chains())
	socket := &targetQUICPacketConn{PacketConn: packet, ctx: ctx, exhaust: func() { cancel(targetverify.ErrBudget) }}
	closed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = socket.Close(); close(closed) })
	var transport *quic.Transport
	var conn *quic.Conn
	defer func() {
		if conn != nil {
			_ = conn.CloseWithError(0, "")
		}
		_ = socket.Close()
		if transport != nil {
			_ = transport.Close()
		}
		if !stop() {
			<-closed
		}
		out.ReadBytes, out.WrittenBytes = socket.counts()
	}()
	if destination.Host != "" {
		if err := packet.ResolveUDP(ctx, destination); err != nil {
			addError("quic_handshake", err)
			return result
		}
	}
	peer := destination.UDPAddr()
	if peer == nil || !validAddress(destination.DstIP) || ctx.Err() != nil {
		addError("quic_handshake", ctx.Err())
		return result
	}
	socket.peer = peer.AddrPort()
	packetReady()
	transport = &quic.Transport{Conn: socket}
	started := time.Now()
	conn, err = transport.Dial(ctx, peer, &tls.Config{
		ServerName: request.Target.Value, RootCAs: roots, MinVersion: tls.VersionTLS13, NextProtos: []string{"h3"},
	}, &quic.Config{
		DisablePathMTUDiscovery: true, MaxIncomingStreams: -1, MaxIncomingUniStreams: 8,
		InitialStreamReceiveWindow: targetverify.MaxReadBytes, MaxStreamReceiveWindow: targetverify.MaxReadBytes,
		InitialConnectionReceiveWindow: targetverify.MaxReadBytes, MaxConnectionReceiveWindow: targetverify.MaxReadBytes,
	})
	if err != nil || ctx.Err() != nil {
		addError("quic_handshake", err)
		return result
	}
	handshakeMS := targetQUICHandshakeMillis(time.Since(started))
	state := conn.ConnectionState().TLS
	if !state.HandshakeComplete || state.Version != tls.VersionTLS13 || state.NegotiatedProtocol != "h3" ||
		len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 {
		addError("quic_handshake", nil)
		return result
	}
	result.NegotiatedALPN = state.NegotiatedProtocol
	result.QUICHandshakeMS = handshakeMS
	result.CertificateSHA256 = quicVerificationHash(state.PeerCertificates[0].Raw)
	result.Layers = append(result.Layers, targetverify.Layer{Name: "quic_handshake", Outcome: "verified"})
	if request.HTTP != nil {
		if err := verifyTargetHTTP3(ctx, conn, *request.HTTP, &result); err != nil {
			addError("http3", err)
		}
	}
	return result
}

func targetQUICHandshakeMillis(elapsed time.Duration) uint32 {
	return uint32(min(max(elapsed.Milliseconds(), 1), targetverify.MaxDuration.Milliseconds()))
}

var errTargetHTTP3Contract = errors.New("HTTP/3 content contract mismatch")

func verifyTargetHTTP3(ctx context.Context, conn *quic.Conn, contract targetverify.HTTPContract, result *targetverify.Result) error {
	result.HTTPContractID = contract.ID
	endpoint := &url.URL{Scheme: "https", Host: net.JoinHostPort(result.Target.Value, strconv.Itoa(int(result.Target.Port))), Path: contract.Path}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("User-Agent", "NetPilot-Target-Verification/1")
	client := (&http3.Transport{DisableCompression: true, MaxResponseHeaderBytes: 16 << 10}).NewClientConn(conn)
	response, err := client.RoundTrip(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.ProtoMajor != 3 || response.StatusCode < 100 || response.StatusCode > 599 {
		return errTargetHTTP3Contract
	}
	result.HTTPStatus = response.StatusCode
	body, err := io.ReadAll(io.LimitReader(response.Body, contract.BodyLimit+1))
	result.BodyBytes = int64(len(body))
	result.BodyComplete = err == nil && result.BodyBytes <= contract.BodyLimit
	result.BodySHA256 = quicVerificationHash(body)
	if err != nil {
		return err
	}
	if !result.BodyComplete {
		return targetverify.ErrBudget
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	encoding := response.Header.Get("Content-Encoding")
	if response.StatusCode != contract.StatusCode || result.BodySHA256 != contract.BodySHA256 ||
		encoding != "" && !strings.EqualFold(encoding, "identity") || len(response.Header.Values("Content-Encoding")) > 1 {
		return errTargetHTTP3Contract
	}
	result.Layers = append(result.Layers, targetverify.Layer{Name: "http3", Outcome: "verified"})
	return nil
}

func quicVerificationHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func targetQUICFailure(ctx context.Context, err error) string {
	var cert *tls.CertificateVerificationError
	var network net.Error
	switch {
	case errors.Is(context.Cause(ctx), targetverify.ErrBudget), errors.Is(err, targetverify.ErrBudget):
		return "byte_budget_exhausted"
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return "timeout"
	case errors.Is(ctx.Err(), context.Canceled), errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, C.ErrNotSupport):
		return "udp_unsupported"
	case errors.As(err, &cert):
		return "certificate_invalid"
	case errors.Is(err, errTargetHTTP3Contract):
		return "contract_mismatch"
	default:
		return "transport_failed"
	}
}

// The dedicated transport has one reader. Its send queue and connection can
// write concurrently. Count UDP payload bytes at this adapter boundary.
type targetQUICPacketConn struct {
	net.PacketConn
	ctx                     context.Context
	peer                    netip.AddrPort
	exhaust                 func()
	readBytes, writtenBytes atomic.Int64
	writes                  sync.Mutex
	closeOnce               sync.Once
	closeErr                error
}

func (c *targetQUICPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	for {
		if c.ctx.Err() != nil {
			return 0, nil, net.ErrClosed
		}
		left := targetverify.MaxReadBytes - c.readBytes.Load()
		if left <= 0 {
			c.exhaust()
			return 0, nil, targetverify.ErrBudget
		}
		n, address, err := c.PacketConn.ReadFrom(p[:min(int64(len(p)), left)])
		c.readBytes.Add(int64(n))
		if c.ctx.Err() != nil {
			return 0, nil, net.ErrClosed
		}
		if err != nil {
			return n, address, err
		}
		// An exact fill may be a truncated datagram. Never hand it to QUIC.
		if int64(n) == left {
			c.exhaust()
			return 0, nil, targetverify.ErrBudget
		}
		if c.isPeer(address) {
			return n, address, nil
		}
	}
}

func (c *targetQUICPacketConn) WriteTo(p []byte, address net.Addr) (int, error) {
	c.writes.Lock()
	defer c.writes.Unlock()
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	if !c.isPeer(address) {
		return 0, errors.New("QUIC peer address changed")
	}
	if int64(len(p)) > targetverify.MaxWriteBytes-c.writtenBytes.Load() {
		c.exhaust()
		return 0, targetverify.ErrBudget
	}
	n, err := c.PacketConn.WriteTo(p, address)
	c.writtenBytes.Add(int64(n))
	return n, err
}

func (c *targetQUICPacketConn) isPeer(address net.Addr) bool {
	peer, ok := address.(interface{ AddrPort() netip.AddrPort })
	if !ok {
		return false
	}
	endpoint := peer.AddrPort()
	return endpoint.Port() == c.peer.Port() && endpoint.Addr().Unmap() == c.peer.Addr()
}

func (c *targetQUICPacketConn) Close() error {
	c.closeOnce.Do(func() { c.closeErr = c.PacketConn.Close() })
	return c.closeErr
}

func (c *targetQUICPacketConn) counts() (int64, int64) {
	return c.readBytes.Load(), c.writtenBytes.Load()
}
