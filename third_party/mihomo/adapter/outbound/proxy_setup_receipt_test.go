package outbound

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	stdtls "crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
)

// The observer is a producer composition port, not a Native actor or consent.
// Real TCP/TLS sockets prove the receipt's byte/parser/timing origin only.
type proxySetupTestObserver struct {
	mu             sync.Mutex
	receipts       []*ProxySetupReceipt
	conns          []net.Conn
	panicOnObserve bool
}

func (*proxySetupTestObserver) CheckAdapter(ctx context.Context, _ *C.Metadata, _ C.ProxyAdapter, _ C.NetWork) (context.Context, error) {
	return ctx, nil
}
func (*proxySetupTestObserver) CheckDirectDestination(context.Context, *C.Metadata, netip.Addr, C.NetWork) error {
	return nil
}
func (o *proxySetupTestObserver) ObserveScopedProxySetup(_ context.Context, _ *C.Metadata, conn net.Conn, receipt C.ScopedProxySetupReceipt) {
	if o.panicOnObserve {
		panic("observer unavailable")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	r, ok := receipt.(*ProxySetupReceipt)
	if ok {
		o.receipts = append(o.receipts, r)
		o.conns = append(o.conns, conn)
	}
}
func (o *proxySetupTestObserver) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.receipts)
}

type proxySetupPeerOptions struct {
	protocol                      string
	status                        int
	reply                         []byte
	auth, tls                     bool
	ackDelay, authDelay, tlsDelay time.Duration
}
type proxySetupPeer struct {
	address         string
	release         chan struct{}
	stop            chan struct{}
	done            chan error
	authFinished    atomic.Int64
	commandReceived atomic.Int64
}

func proxySetupTestTLS(t *testing.T) *stdtls.Config {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	return &stdtls.Config{Certificates: []stdtls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
}

func proxySetupStartPeer(t *testing.T, opts proxySetupPeerOptions) *proxySetupPeer {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &proxySetupPeer{address: listener.Addr().String(), release: make(chan struct{}), stop: make(chan struct{}), done: make(chan error, 1)}
	var tlsConfig *stdtls.Config
	if opts.tls {
		tlsConfig = proxySetupTestTLS(t)
	}
	t.Cleanup(func() { close(p.stop); listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			p.done <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		if opts.tls {
			time.Sleep(opts.tlsDelay)
			secure := stdtls.Server(conn, tlsConfig)
			if err := secure.Handshake(); err != nil {
				p.done <- err
				return
			}
			conn = secure
		}
		if opts.protocol == ProxySetupHTTPConnect {
			r := bufio.NewReader(conn)
			request, err := r.ReadString('\n')
			if err != nil {
				p.done <- err
				return
			}
			if request != "CONNECT target.test:443 HTTP/1.1\r\n" {
				p.done <- fmt.Errorf("unexpected actual CONNECT: %q", request)
				return
			}
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					p.done <- err
					return
				}
				if line == "\r\n" {
					break
				}
			}
			p.commandReceived.Store(time.Now().UnixMilli())
			time.Sleep(opts.ackDelay)
			wire := fmt.Sprintf("HTTP/1.1 %d fixture\r\n\r\n", opts.status)
			if opts.reply != nil {
				wire = string(opts.reply)
			}
			if _, err := io.WriteString(conn, wire); err != nil {
				p.done <- err
				return
			}
			if opts.status != 200 || opts.reply != nil {
				p.done <- nil
				return
			}
		} else {
			var greeting [2]byte
			if _, err := io.ReadFull(conn, greeting[:]); err != nil {
				p.done <- err
				return
			}
			methods := make([]byte, int(greeting[1]))
			if _, err := io.ReadFull(conn, methods); err != nil {
				p.done <- err
				return
			}
			method := byte(0)
			if opts.auth {
				method = 2
			}
			if _, err := conn.Write([]byte{5, method}); err != nil {
				p.done <- err
				return
			}
			if opts.auth {
				var auth [2]byte
				if _, err := io.ReadFull(conn, auth[:]); err != nil {
					p.done <- err
					return
				}
				user := make([]byte, int(auth[1]))
				if _, err := io.ReadFull(conn, user); err != nil {
					p.done <- err
					return
				}
				var passLen [1]byte
				if _, err := io.ReadFull(conn, passLen[:]); err != nil {
					p.done <- err
					return
				}
				pass := make([]byte, int(passLen[0]))
				if _, err := io.ReadFull(conn, pass); err != nil {
					p.done <- err
					return
				}
				if auth[0] != 1 || string(user) != "unit-user" || string(pass) != "unit-pass" {
					p.done <- errors.New("actual auth bytes changed")
					return
				}
				time.Sleep(opts.authDelay)
				p.authFinished.Store(time.Now().UnixMilli())
				if _, err := conn.Write([]byte{1, 0}); err != nil {
					p.done <- err
					return
				}
			}
			var request [3]byte
			if _, err := io.ReadFull(conn, request[:]); err != nil {
				p.done <- err
				return
			}
			address, err := socks5.ReadAddr(conn, make([]byte, socks5.MaxAddrLen))
			if err != nil {
				p.done <- err
				return
			}
			if request != [3]byte{5, socks5.CmdConnect, 0} || address.String() != "target.test:443" {
				p.done <- errors.New("actual SOCKS command/target changed")
				return
			}
			p.commandReceived.Store(time.Now().UnixMilli())
			time.Sleep(opts.ackDelay)
			reply := opts.reply
			if reply == nil {
				reply = []byte{5, 0, 0, socks5.AtypIPv4, 127, 0, 0, 1, 0, 80}
			}
			if _, err := conn.Write(reply); err != nil {
				p.done <- err
				return
			}
			if opts.reply != nil {
				p.done <- nil
				return
			}
		}
		select {
		case <-p.release:
		case <-p.stop:
			p.done <- nil
			return
		}
		if _, err := io.WriteString(conn, "untouched-server-business"); err != nil {
			p.done <- err
			return
		}
		business := make([]byte, len("exact-client-business"))
		if _, err := io.ReadFull(conn, business); err != nil {
			p.done <- err
			return
		}
		if string(business) != "exact-client-business" {
			p.done <- errors.New("business bytes copied or altered")
			return
		}
		p.done <- nil
	}()
	return p
}

func proxySetupAdapter(t *testing.T, p *proxySetupPeer, opts proxySetupPeerOptions, api C.Dialer) C.ProxyAdapter {
	t.Helper()
	host, port, err := net.SplitHostPort(p.address)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(port)
	basic := BasicOption{DialerForAPI: api}
	if opts.protocol == ProxySetupHTTPConnect {
		a, err := NewHttp(HttpOption{BasicOption: basic, Name: "local-producer-http", Server: host, Port: n, TLS: opts.tls, SkipCertVerify: opts.tls})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	option := Socks5Option{BasicOption: basic, Name: "local-producer-socks", Server: host, Port: n, TLS: opts.tls, SkipCertVerify: opts.tls}
	if opts.auth {
		option.UserName, option.Password = "unit-user", "unit-pass"
	}
	a, err := NewSocks5(option)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func proxySetupContext(t *testing.T, observer *proxySetupTestObserver) (context.Context, *C.Metadata, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	ctx = C.WithScopedExecutionGuard(ctx, observer)
	return ctx, &C.Metadata{NetWork: C.TCP, Host: "target.test", DstPort: 443, RouteScopedExecution: observer}, cancel
}

func proxySetupBusiness(t *testing.T, peer *proxySetupPeer, conn C.Conn) {
	t.Helper()
	close(peer.release)
	body := make([]byte, len("untouched-server-business"))
	if _, err := io.ReadFull(conn, body); err != nil || string(body) != "untouched-server-business" {
		t.Fatal("server bytes changed", string(body), err)
	}
	if _, err := io.WriteString(conn, "exact-client-business"); err != nil {
		t.Fatal(err)
	}
	if err := <-peer.done; err != nil {
		t.Fatal("actual peer", err)
	}
}

func TestProxySetupReceiptRealSocketDelayedACKAndExcludedTLSAuth(t *testing.T) {
	for _, opts := range []proxySetupPeerOptions{
		{protocol: ProxySetupHTTPConnect, status: 200, ackDelay: 35 * time.Millisecond},
		{protocol: ProxySetupHTTPConnect, status: 200, tls: true, tlsDelay: 65 * time.Millisecond, ackDelay: 35 * time.Millisecond},
		{protocol: ProxySetupSocks5Connect, ackDelay: 35 * time.Millisecond},
		{protocol: ProxySetupSocks5Connect, auth: true, authDelay: 65 * time.Millisecond, ackDelay: 35 * time.Millisecond},
		{protocol: ProxySetupSocks5Connect, tls: true, auth: true, tlsDelay: 65 * time.Millisecond, authDelay: 65 * time.Millisecond, ackDelay: 35 * time.Millisecond},
	} {
		opts := opts
		t.Run(fmt.Sprintf("%s-TLS%t-auth%t", opts.protocol, opts.tls, opts.auth), func(t *testing.T) {
			t.Parallel()
			peer := proxySetupStartPeer(t, opts)
			observer := &proxySetupTestObserver{}
			ctx, metadata, cancel := proxySetupContext(t, observer)
			defer cancel()
			started := time.Now()
			conn, err := proxySetupAdapter(t, peer, opts, nil).DialContext(ctx, metadata)
			whole := time.Since(started)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if observer.count() != 1 {
				t.Fatal("actual accepted socket did not issue one opaque stage receipt", observer.count())
			}
			r := observer.receipts[0]
			if !C.IsActualScopedProxySetupReceipt(r) || !r.Matches(observer.conns[0]) || r.Protocol() != opts.protocol || r.RequestedAddress() != "target.test:443" ||
				r.Elapsed() < opts.ackDelay-3*time.Millisecond || r.Elapsed() > whole || r.FinishedAtUnixMS() < r.StartedAtUnixMS() ||
				whole-r.Elapsed() < opts.tlsDelay+opts.authDelay-5*time.Millisecond || opts.auth && r.StartedAtUnixMS() < peer.authFinished.Load() {
				t.Fatal("original measured command wait replaced by relay/TLS/auth/DTO duration", r.Protocol(), r.Elapsed(), whole)
			}
			proxySetupBusiness(t, peer, conn)
		})
	}
}

func TestProxySetupReceiptRejectedTruncatedAndUnscopedRemainUnknown(t *testing.T) {
	tests := []struct {
		name                             string
		opts                             proxySetupPeerOptions
		unscoped, foreign, panicObserver bool
	}{
		{"http201-still-rejected", proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 201}, false, false, false},
		{"http204-still-rejected", proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 204}, false, false, false},
		{"http407", proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 407}, false, false, false},
		{"http502", proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 502}, false, false, false},
		{"http-malformed", proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 200, reply: []byte("not HTTP\r\n\r\n")}, false, false, false},
		{"http-truncated", proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 200, reply: []byte("HTTP/1.1 200 OK\r\n")}, false, false, false},
		{"socks-rejected", proxySetupPeerOptions{protocol: ProxySetupSocks5Connect, reply: []byte{5, 5, 0}}, false, false, false},
		{"socks-version", proxySetupPeerOptions{protocol: ProxySetupSocks5Connect, reply: []byte{4, 0, 0}}, false, false, false},
		{"socks-rsv", proxySetupPeerOptions{protocol: ProxySetupSocks5Connect, reply: []byte{5, 0, 1}}, false, false, false},
		{"socks-truncated-BND", proxySetupPeerOptions{protocol: ProxySetupSocks5Connect, reply: []byte{5, 0, 0, 1, 127}}, false, false, false},
		{"socks-invalid-BND", proxySetupPeerOptions{protocol: ProxySetupSocks5Connect, reply: []byte{5, 0, 0, 9}}, false, false, false},
		{"http-unscoped", proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 200}, true, false, false},
		{"socks-unscoped", proxySetupPeerOptions{protocol: ProxySetupSocks5Connect}, true, false, false},
		{"http-foreign-context", proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 200}, false, true, false},
		{"socks-observer-panic", proxySetupPeerOptions{protocol: ProxySetupSocks5Connect}, false, false, true},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			peer := proxySetupStartPeer(t, tc.opts)
			observer := &proxySetupTestObserver{panicOnObserve: tc.panicObserver}
			ctx, metadata, cancel := proxySetupContext(t, observer)
			defer cancel()
			if tc.unscoped {
				metadata.RouteScopedExecution = nil
			}
			if tc.foreign {
				metadata.RouteScopedExecution = &proxySetupTestObserver{}
			}
			conn, err := proxySetupAdapter(t, peer, tc.opts, nil).DialContext(ctx, metadata)
			if observer.count() != 0 {
				t.Fatal("negative condition invented setup receipt")
			}
			if tc.unscoped || tc.foreign || tc.panicObserver {
				if err != nil {
					t.Fatal("observation changed ordinary dial", err)
				}
				defer conn.Close()
				proxySetupBusiness(t, peer, conn)
			} else if err == nil || conn != nil {
				if conn != nil {
					conn.Close()
				}
				t.Fatal("existing rejected/truncated handshake accepted")
			}
		})
	}
}

type proxySetupCustomDialer struct{ dialer.Dialer }

func (proxySetupCustomDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, network, address)
}

func TestProxySetupReceiptCustomDialerPreservesBytesWithoutObservation(t *testing.T) {
	for _, protocol := range []string{ProxySetupHTTPConnect, ProxySetupSocks5Connect} {
		t.Run(protocol, func(t *testing.T) {
			peer := proxySetupStartPeer(t, proxySetupPeerOptions{protocol: protocol, status: 200})
			observer := &proxySetupTestObserver{}
			ctx, metadata, cancel := proxySetupContext(t, observer)
			defer cancel()
			conn, err := proxySetupAdapter(t, peer, proxySetupPeerOptions{protocol: protocol}, proxySetupCustomDialer{}).DialContext(ctx, metadata)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if observer.count() != 0 {
				t.Fatal("custom API dialer invented normal socket origin")
			}
			proxySetupBusiness(t, peer, conn)
		})
	}
}

func TestProxySetupReceiptLazyTFOAndCustomNetDialerRemainUnknown(t *testing.T) {
	for _, mode := range []string{"lazy-tfo", "custom-net-dialer"} {
		for _, protocol := range []string{ProxySetupHTTPConnect, ProxySetupSocks5Connect} {
			t.Run(mode+"-"+protocol, func(t *testing.T) {
				opts := proxySetupPeerOptions{protocol: protocol, status: 200}
				peer := proxySetupStartPeer(t, opts)
				observer := &proxySetupTestObserver{}
				ctx, metadata, cancel := proxySetupContext(t, observer)
				defer cancel()
				adapter := proxySetupAdapter(t, peer, opts, nil)
				var base *Base
				switch a := adapter.(type) {
				case *Http:
					base = a.Base
				case *Socks5:
					base = a.Base
				}
				if mode == "lazy-tfo" {
					if dialer.DisableTFO || dialer.DefaultSocketHook != nil {
						t.Fatal("lazy TFO control requires the unchanged default native path")
					}
					base.dialer = dialer.NewDialer(dialer.WithTFO(true))
				} else {
					base.dialer = dialer.NewDialer(dialer.WithNetDialer(dialer.NetDialerFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
						return (&net.Dialer{}).DialContext(ctx, network, address)
					})))
				}
				conn, err := adapter.DialContext(ctx, metadata)
				if err != nil {
					t.Fatal("observation changed the existing business handshake", err)
				}
				defer conn.Close()
				if observer.count() != 0 {
					t.Fatal("lazy/custom path forged a normal relay socket proof")
				}
				proxySetupBusiness(t, peer, conn)
			})
		}
	}
}

type proxySetupFakeReceipt struct{}

func (*proxySetupFakeReceipt) Matches(net.Conn) bool           { return true }
func (*proxySetupFakeReceipt) RequestedAddress() string        { return "target.test:443" }
func (*proxySetupFakeReceipt) Protocol() string                { return ProxySetupHTTPConnect }
func (*proxySetupFakeReceipt) Elapsed() time.Duration          { return time.Millisecond }
func (*proxySetupFakeReceipt) StartedAtUnixMS() int64          { return 1 }
func (*proxySetupFakeReceipt) FinishedAtUnixMS() int64         { return 2 }
func (*proxySetupFakeReceipt) Bind(any, uint64, net.Conn) bool { return true }
func (*proxySetupFakeReceipt) BoundTo(any, uint64) bool        { return true }

func TestProxySetupReceiptExactTypeCopyJSONAndOneBinding(t *testing.T) {
	opts := proxySetupPeerOptions{protocol: ProxySetupHTTPConnect, status: 200}
	peer := proxySetupStartPeer(t, opts)
	observer := &proxySetupTestObserver{}
	ctx, metadata, cancel := proxySetupContext(t, observer)
	defer cancel()
	conn, err := proxySetupAdapter(t, peer, opts, nil).DialContext(ctx, metadata)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if observer.count() != 1 {
		t.Fatal("real producer receipt missing")
	}
	r, stream := observer.receipts[0], observer.conns[0]
	fake := &proxySetupFakeReceipt{}
	for _, typ := range []reflect.Type{nil, reflect.TypeOf(fake), reflect.TypeOf(ProxySetupReceipt{}), reflect.TypeOf((*C.ScopedProxySetupReceipt)(nil)).Elem()} {
		if C.RegisterScopedProxySetupReceiptType(typ) {
			t.Fatal("wrong/nil/interface/value type overwrote cold registry", typ)
		}
	}
	if !C.IsActualScopedProxySetupReceipt(r) || C.IsActualScopedProxySetupReceipt(fake) || C.IsActualScopedProxySetupReceipt((*ProxySetupReceipt)(nil)) {
		t.Fatal("metadata interface became actual Go receipt type")
	}
	C.ObserveScopedProxySetup(ctx, metadata, stream, fake)
	C.ObserveScopedProxySetup(ctx, metadata, stream, &ProxySetupReceipt{})
	copy := *r
	C.ObserveScopedProxySetup(ctx, metadata, stream, &copy)
	if observer.count() != 1 || copy.Matches(stream) || copy.Protocol() != "" {
		t.Fatal("literal/copied/fake interface minted receipt")
	}
	if _, err := json.Marshal(r); err == nil {
		t.Fatal("JSON exported opaque source")
	}
	var literal ProxySetupReceipt
	if err := json.Unmarshal([]byte(`{"protocol":"http_connect","elapsed":1}`), &literal); err == nil || literal.Matches(stream) {
		t.Fatal("JSON reconstructed receipt")
	}
	foreign, other := net.Pipe()
	defer foreign.Close()
	defer other.Close()
	owner := &struct{ id int }{1}
	another := &struct{ id int }{2}
	if r.Bind(owner, 0, stream) || r.Bind(owner, 1, foreign) || copy.Bind(owner, 1, stream) || !r.Bind(owner, 1, stream) ||
		r.private.conn != nil || r.Matches(stream) || r.Bind(owner, 1, stream) || !r.BoundTo(owner, 1) || r.BoundTo(another, 1) || r.BoundTo(owner, 2) || copy.BoundTo(owner, 1) {
		t.Fatal("socket/owner/attempt binding copied, re-used, widened or retained")
	}
	proxySetupBusiness(t, peer, conn)
}

func TestProxySetupReceiptCancelledContextCannotPublishPrior(t *testing.T) {
	opts := proxySetupPeerOptions{protocol: ProxySetupSocks5Connect}
	peer := proxySetupStartPeer(t, opts)
	observer := &proxySetupTestObserver{}
	ctx, metadata, cancel := proxySetupContext(t, observer)
	conn, err := proxySetupAdapter(t, peer, opts, nil).DialContext(ctx, metadata)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if observer.count() != 1 {
		t.Fatal("actual ACK missing before independent cancellation")
	}
	r, stream := observer.receipts[0], observer.conns[0]
	cancel()
	C.ObserveScopedProxySetup(ctx, metadata, stream, r)
	if observer.count() != 1 {
		t.Fatal("late canceled context published stale original receipt")
	}
	proxySetupBusiness(t, peer, conn)
}

type proxySetupShortWriteConn struct{ net.Conn }

func (c proxySetupShortWriteConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		n--
	}
	return n, err
}

func TestProxySetupHTTPShortWriteHasNoObservationAndKeepsExistingAcceptance(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		r := bufio.NewReader(server)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if line == "\r\n" {
				break
			}
		}
		io.WriteString(server, "HTTP/1.1 200 OK\r\n\r\n")
	}()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	h := &Http{option: &HttpOption{}}
	observed := 0
	err := h.shakeHandContextObserved(ctx, proxySetupShortWriteConn{client}, &C.Metadata{Host: "target.test", DstPort: 443}, func(net.Conn, string, time.Time, time.Time) { observed++ })
	if err != nil || observed != 0 {
		t.Fatal("short command write changed legacy behavior or attested setup", observed, err)
	}
}
