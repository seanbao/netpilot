package dns

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/contextutils"
	"github.com/metacubex/mihomo/common/pool"
	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"

	"github.com/metacubex/quic-go"
	"github.com/metacubex/tls"
	D "github.com/miekg/dns"
)

const NextProtoDQ = "doq"
const (
	// QUICCodeNoError is used when the connection or stream needs to be closed,
	// but there is no error to signal.
	QUICCodeNoError = quic.ApplicationErrorCode(0)
	// QUICCodeInternalError signals that the DoQ implementation encountered
	// an internal error and is incapable of pursuing the transaction or the
	// connection.
	QUICCodeInternalError = quic.ApplicationErrorCode(1)
	// QUICKeepAlivePeriod is the value that we pass to *quic.Config and that
	// controls the period with with keep-alive frames are being sent to the
	// connection. We set it to 20s as it would be in the quic-go@v0.27.1 with
	// KeepAlive field set to true This value is specified in
	// https://pkg.go.dev/github.com/metacubex/quic-go/internal/protocol#MaxKeepAliveInterval.
	//
	// TODO(ameshkov):  Consider making it configurable.
	QUICKeepAlivePeriod = time.Second * 20
	DefaultTimeout      = time.Second * 5
)

// dnsOverQUIC is a struct that implements the Upstream interface for the
// DNS-over-QUIC protocol (spec: https://www.rfc-editor.org/rfc/rfc9250.html).
type dnsOverQUIC struct {
	// quicConfig is the QUIC configuration that is used for establishing
	// connections to the upstream.  This configuration includes the TokenStore
	// that needs to be stored for the lifetime of dnsOverQUIC since we can
	// re-create the connection.
	quicConfig      *quic.Config
	quicConfigGuard sync.Mutex

	// conn is the current active QUIC connection.  It can be closed and
	// re-opened when needed.
	conn transportCache[quic.Conn]

	addr           string
	dialer         *dnsDialer
	skipCertVerify bool
}

// type check
var _ dnsClient = (*dnsOverQUIC)(nil)

// newDoQ returns the DNS-over-QUIC Upstream.
func newDoQ(addr string, resolver resolver.Resolver, params map[string]string, proxyAdapter C.ProxyAdapter, proxyName string) *dnsOverQUIC {
	doq := &dnsOverQUIC{
		addr:   addr,
		dialer: newDNSDialer(resolver, proxyAdapter, proxyName),
		quicConfig: &quic.Config{
			KeepAlivePeriod: QUICKeepAlivePeriod,
			TokenStore:      newQUICTokenStore(),
		},
	}

	if params["skip-cert-verify"] == "true" {
		doq.skipCertVerify = true
	}

	runtime.SetFinalizer(doq, (*dnsOverQUIC).Close)
	return doq
}

// Address implements the Upstream interface for *dnsOverQUIC.
func (doq *dnsOverQUIC) Address() string { return doq.addr }

func (doq *dnsOverQUIC) ExchangeContext(ctx context.Context, m *D.Msg) (msg *D.Msg, err error) {
	// When sending queries over a QUIC connection, the DNS Message ID MUST be
	// set to zero.
	m = m.Copy()
	id := m.Id
	m.Id = 0
	defer func() {
		// Restore the original ID to not break compatibility with proxies.
		m.Id = id
		if msg != nil {
			msg.Id = id
		}
	}()

	generation := doq.conn.generation.Load()
	// All DNS messages (queries and responses) sent over DoQ connections MUST
	// be encoded as a 2-octet length field followed by the message content as
	// specified in [RFC1035].
	// Note: we do not support receiving multiple messages over a single connection.
	buf := pool.Get(2 + MaxMsgSize)
	defer pool.Put(buf)

	// A stale cached connection can require a reconnect and a second
	// attempt after 0-RTT rejection. Retries stay on this network generation.
	var wasCached bool
	for attempt := 0; ; attempt++ {
		// The response overwrites buf, even if only part of it was read.
		b, err := m.PackBuffer(buf[2:])
		if err != nil {
			return nil, fmt.Errorf("failed to pack DNS message for DoQ: %w", err)
		}
		if len(b) > MaxMsgSize {
			return nil, fmt.Errorf("DNS message is too large: %d > %d", len(b), MaxMsgSize)
		}
		binary.BigEndian.PutUint16(buf, uint16(len(b)))

		conn, cached, openErr := doq.conn.get(ctx, generation, doq.openConnection, closeQUIC)
		if openErr != nil {
			return nil, openErr
		}
		if attempt == 0 {
			wasCached = cached
		}
		var stream *quic.Stream
		stream, err = conn.OpenStreamSync(ctx)
		if err == nil {
			msg, err = doq.exchangeQUIC(ctx, stream, buf, 2+len(b))
		}
		if err == nil || ctx.Err() != nil {
			return msg, err
		}
		doq.closeConnWithError(conn, err)
		retryOpen := attempt == 0 && stream == nil
		if !retryOpen && !(wasCached && attempt < 2 && isQUICRetryError(err)) {
			return nil, err
		}
	}
}

// Close implements the Upstream interface for *dnsOverQUIC.
func (doq *dnsOverQUIC) Close() error {
	runtime.SetFinalizer(doq, nil)
	if old := doq.conn.detach(true); old != nil {
		return closeQUIC(old)
	}
	return nil
}

func closeQUIC(conn *quic.Conn) error {
	return conn.CloseWithError(QUICCodeNoError, "")
}

func (doq *dnsOverQUIC) ResetConnection() {
	if old := doq.conn.detach(false); old != nil {
		go closeQUIC(old)
	}
}

func (doq *dnsOverQUIC) exchangeQUIC(ctx context.Context, stream *quic.Stream, buf []byte, n int) (resp *D.Msg, err error) {
	defer func() {
		if err != nil {
			// A canceled query owns this stream, not the shared connection.
			stream.CancelRead(0)
			stream.CancelWrite(0)
		}
	}()
	stop := contextutils.AfterFunc(ctx, func() {
		_ = stream.SetDeadline(time.Now()) // cancel any read or write operation on this stream
	})
	defer stop()

	_, err = stream.Write(buf[:n])
	if err != nil {
		return nil, fmt.Errorf("failed to write to a QUIC stream: %w", err)
	}

	// The client MUST send the DNS query over the selected stream, and MUST
	// indicate through the STREAM FIN mechanism that no further data will
	// be sent on that stream. Note, that stream.Close() closes the
	// write-direction of the stream, but does not prevent reading from it.
	_ = stream.Close()

	// -- reading the response ---
	var respLen uint16
	err = binary.Read(stream, binary.BigEndian, &respLen)
	if err != nil {
		return nil, fmt.Errorf("reading response length from %s: %w", doq.Address(), err)
	}
	if respLen == 0 {
		return nil, fmt.Errorf("received empty response from %s", doq.Address())
	}
	if respLen > MaxMsgSize {
		return nil, fmt.Errorf("received response that is too large: %d > %d", respLen, MaxMsgSize)
	}

	_, err = io.ReadFull(stream, buf[:respLen])
	if err != nil {
		return nil, fmt.Errorf("reading response from %s: %w", doq.Address(), err)
	}

	resp = new(D.Msg)
	err = resp.Unpack(buf[:respLen])
	if err != nil {
		return nil, fmt.Errorf("unpacking response from %s: %w", doq.Address(), err)
	}

	return resp, nil
}

// getQUICConfig returns the QUIC config in a thread-safe manner.  Note, that
// this method returns a pointer, it is forbidden to change its properties.
func (doq *dnsOverQUIC) getQUICConfig() (c *quic.Config) {
	doq.quicConfigGuard.Lock()
	defer doq.quicConfigGuard.Unlock()

	return doq.quicConfig
}

// resetQUICConfig re-creates the tokens store as we may need to use a new one
// if we failed to connect.
func (doq *dnsOverQUIC) resetQUICConfig() {
	doq.quicConfigGuard.Lock()
	defer doq.quicConfigGuard.Unlock()

	doq.quicConfig = doq.quicConfig.Clone()
	doq.quicConfig.TokenStore = newQUICTokenStore()
}

// openConnection opens a new QUIC connection.
func (doq *dnsOverQUIC) openConnection(ctx context.Context) (quicConn *quic.Conn, err error) {
	// we're using bootstrapped address instead of what's passed to the function
	// it does not create an actual connection, but it helps us determine
	// what IP is actually reachable (when there're v4/v6 addresses).
	rawConn, err := doq.dialer.DialContext(ctx, "udp", doq.addr)
	if err != nil {
		return nil, fmt.Errorf("failed to open a QUIC connection: %w", err)
	}
	addr := rawConn.RemoteAddr().String()
	// It's never actually used
	_ = rawConn.Close()

	ip, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}

	p, err := strconv.Atoi(port)
	if err != nil {
		return nil, err
	}
	udpAddr := net.UDPAddr{IP: net.ParseIP(ip), Port: p}
	host, _, err := net.SplitHostPort(doq.addr)
	if err != nil {
		return nil, err
	}

	tlsConfig, err := ca.GetTLSConfigForContext(ctx, ca.Option{
		TLSConfig: &tls.Config{
			ServerName:         host,
			InsecureSkipVerify: doq.skipCertVerify,
			NextProtos: []string{
				NextProtoDQ,
			},
			SessionTicketsDisabled: false,
		},
	})
	if err != nil {
		return nil, err
	}

	packetConn, err := doq.dialer.ListenPacket(ctx, "udp", addr)
	if err != nil {
		return nil, err
	}

	transport := quic.Transport{Conn: packetConn}
	transport.SetCreatedConn(true) // auto close conn
	transport.SetSingleUse(true)   // auto close transport
	quicConn, err = transport.Dial(ctx, &udpAddr, tlsConfig, doq.getQUICConfig())
	if err != nil {
		_ = packetConn.Close()
		return nil, fmt.Errorf("opening quic connection to %s: %w", doq.addr, err)
	}

	return quicConn, nil
}

func (doq *dnsOverQUIC) closeConnWithError(failed *quic.Conn, err error) {
	var reset func()
	if errors.Is(err, quic.Err0RTTRejected) {
		reset = doq.resetQUICConfig
	}
	if doq.conn.remove(failed, reset) {
		if closeErr := failed.CloseWithError(QUICCodeInternalError, ""); closeErr != nil {
			log.Errorln("failed to close the conn: %v", closeErr)
		}
	}
}

// newQUICTokenStore creates a new quic.TokenStore that is necessary to have
// in order to benefit from 0-RTT.
func newQUICTokenStore() (s quic.TokenStore) {
	// You can read more on address validation here:
	// https://datatracker.ietf.org/doc/html/rfc9000#section-8.1
	// Setting maxOrigins to 1 and tokensPerOrigin to 10 assuming that this is
	// more than enough for the way we use it (one connection per upstream).
	return quic.NewLRUTokenStore(1, 10)
}

// isQUICRetryError checks the error and determines whether it may signal that
// we should re-create the QUIC connection.  This requirement is caused by
// quic-go issues, see the comments inside this function.
// TODO(ameshkov): re-test when updating quic-go.
func isQUICRetryError(err error) (ok bool) {
	var qAppErr *quic.ApplicationError
	if errors.As(err, &qAppErr) && qAppErr.ErrorCode == 0 {
		// This error is often returned when the server has been restarted,
		// and we try to use the same connection on the client-side. It seems,
		// that the old connections aren't closed immediately on the server-side
		// and that's why one can run into this.
		// In addition to that, quic-go HTTP3 client implementation does not
		// clean up dead connections (this one is specific to DoH3 upstream):
		// https://github.com/metacubex/quic-go/issues/765
		return true
	}

	var qIdleErr *quic.IdleTimeoutError
	if errors.As(err, &qIdleErr) {
		// This error means that the connection was closed due to being idle.
		// In this case we should forcibly re-create the QUIC connection.
		// Reproducing is rather simple, stop the server and wait for 30 seconds
		// then try to send another request via the same upstream.
		return true
	}

	var resetErr *quic.StatelessResetError
	if errors.As(err, &resetErr) {
		// A stateless reset is sent when a server receives a QUIC packet that
		// it doesn't know how to decrypt.  For instance, it may happen when
		// the server was recently rebooted.  We should reconnect and try again
		// in this case.
		return true
	}

	var qTransportError *quic.TransportError
	if errors.As(err, &qTransportError) && qTransportError.ErrorCode == quic.NoError {
		// A transport error with the NO_ERROR error code could be sent by the
		// server when it considers that it's time to close the connection.
		// For example, Google DNS eventually closes an active connection with
		// the NO_ERROR code and "Connection max age expired" message:
		// https://github.com/AdguardTeam/dnsproxy/issues/283
		return true
	}

	if errors.Is(err, quic.Err0RTTRejected) {
		// This error happens when we try to establish a 0-RTT connection with
		// a token the server is no more aware of.  This can be reproduced by
		// restarting the QUIC server (it will clear its tokens cache).  The
		// next connection attempt will return this error until the client's
		// tokens cache is purged.
		return true
	}

	return false
}
