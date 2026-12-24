package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/common/transportstats"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/transport/tuic/common"
	"github.com/metacubex/mihomo/tunnel/statistic"

	"github.com/metacubex/http"
	"github.com/metacubex/quic-go"
	qtls "github.com/metacubex/sing-quic"
	"github.com/metacubex/sing-quic/hysteria2"
	"github.com/metacubex/sing-quic/hysteria2/realm"
	M "github.com/metacubex/sing/common/metadata"
	"github.com/metacubex/tls"
)

const minHopInterval = 5
const defaultHopInterval = 30

type Hysteria2 struct {
	*Base

	option  *Hysteria2Option
	options hysteria2.ClientOptions
	mu      sync.Mutex
	session *hysteria2Session
	closed  bool
}

// TCP streams and UDP associations share one authenticated QUIC session.
// The gate belongs to this generation so a slow handshake on the old network
// cannot stall a new one. Hysteria2.mu protects the gate, never network I/O.
type hysteria2Session struct {
	link       *transportstats.Session // Written and bound only by the serialized opener.
	generation uint64
	client     *hysteria2.Client
	realm      *http.Client
	cancel     context.CancelFunc
	opening    chan struct{}
	cancelOpen context.CancelFunc
}

type Hysteria2Option struct {
	BasicOption
	Name              string     `proxy:"name"`
	Server            string     `proxy:"server"`
	Port              int        `proxy:"port,omitempty"`
	Ports             string     `proxy:"ports,omitempty"`
	HopInterval       string     `proxy:"hop-interval,omitempty"`
	Up                string     `proxy:"up,omitempty"`
	Down              string     `proxy:"down,omitempty"`
	Password          string     `proxy:"password,omitempty"`
	Obfs              string     `proxy:"obfs,omitempty"`
	ObfsPassword      string     `proxy:"obfs-password,omitempty"`
	ObfsMinPacketSize int        `proxy:"obfs-min-packet-size,omitempty"`
	ObfsMaxPacketSize int        `proxy:"obfs-max-packet-size,omitempty"`
	SNI               string     `proxy:"sni,omitempty"`
	ECHOpts           ECHOptions `proxy:"ech-opts,omitempty"`
	SkipCertVerify    bool       `proxy:"skip-cert-verify,omitempty"`
	Fingerprint       string     `proxy:"fingerprint,omitempty"`
	Certificate       string     `proxy:"certificate,omitempty"`
	PrivateKey        string     `proxy:"private-key,omitempty"`
	ALPN              []string   `proxy:"alpn,omitempty"`
	CWND              int        `proxy:"cwnd,omitempty"`
	BBRProfile        string     `proxy:"bbr-profile,omitempty"`
	UdpMTU            int        `proxy:"udp-mtu,omitempty"`

	RealmOpts Hysteria2RealmOption `proxy:"realm-opts,omitempty"`

	// quic-go special config
	InitialStreamReceiveWindow     uint64 `proxy:"initial-stream-receive-window,omitempty"`
	MaxStreamReceiveWindow         uint64 `proxy:"max-stream-receive-window,omitempty"`
	InitialConnectionReceiveWindow uint64 `proxy:"initial-connection-receive-window,omitempty"`
	MaxConnectionReceiveWindow     uint64 `proxy:"max-connection-receive-window,omitempty"`
}

type Hysteria2RealmOption struct {
	Enable      bool     `proxy:"enable,omitempty"`
	ServerURL   string   `proxy:"server-url,omitempty"`
	Token       string   `proxy:"token,omitempty"`
	RealmID     string   `proxy:"realm-id,omitempty"`
	STUNServers []string `proxy:"stun-servers,omitempty"`

	// for ServerURL
	SNI            string   `proxy:"sni,omitempty"`
	SkipCertVerify bool     `proxy:"skip-cert-verify,omitempty"`
	Fingerprint    string   `proxy:"fingerprint,omitempty"`
	Certificate    string   `proxy:"certificate,omitempty"`
	PrivateKey     string   `proxy:"private-key,omitempty"`
	ALPN           []string `proxy:"alpn,omitempty"`
}

func (h *Hysteria2) newSession(generation uint64) (*hysteria2Session, error) {
	opts := h.options
	// sing-quic initializes the transport config in place. Never share it
	// or a Realm HTTP connection pool with a retiring authentication.
	opts.TLSConfig = opts.TLSConfig.Clone()
	opts.QUICConfig = opts.QUICConfig.Clone()
	s := &hysteria2Session{generation: generation}
	if opts.RealmOptions != nil {
		ro := *opts.RealmOptions
		s.realm = &http.Client{Transport: ro.HTTPClient.Transport.(*http.Transport).Clone()}
		ro.HTTPClient = s.realm
		opts.RealmOptions = &ro
	}
	opts.Context, s.cancel = context.WithCancel(context.Background())
	// A new underlying connection can be dialed inside a live sing-quic
	// client. Pin the session returned by this exact open, including reconnects.
	if dial := opts.QuicDialer; dial != nil && opts.RealmOptions == nil {
		opts.QuicDialer = qtls.QuicDialerFunc(func(ctx context.Context, addr string, d qtls.PacketDialer, tc *tls.Config, qc *quic.Config, early bool) (net.PacketConn, *quic.Conn, error) {
			pc, q, err := dial.DialContext(ctx, addr, d, tc, qc, early)
			if err == nil {
				s.link = transportstats.QUIC(q)
			}
			return pc, q, err
		})
	}
	client, err := hysteria2.NewClient(opts)
	if err != nil {
		s.cancel()
		return nil, err
	}
	s.client = client
	return s, nil
}

func (s *hysteria2Session) close() error {
	if s == nil {
		return nil
	}
	if s.realm != nil {
		s.realm.CloseIdleConnections()
	}
	return s.client.CloseWithError(net.ErrClosed)
}

// Caller holds h.mu. The opener owns final cleanup when authentication is
// in progress: CloseWithError would otherwise wait on sing-quic's dial lock.
func (h *Hysteria2) detachLocked() *hysteria2Session {
	s := h.session
	h.session = nil
	if s != nil {
		s.cancel()
		if s.opening != nil {
			s.cancelOpen()
			close(s.opening)
			return nil
		}
	}
	return s
}

// RetireUnderlayBefore also releases an idle tunnel with no tracked streams.
// A delayed cleanup cannot retire a connection from the new network.
func (h *Hysteria2) RetireUnderlayBefore(cutoff uint64) {
	if release := h.DetachUnderlay(0, cutoff); release != nil {
		release()
	}
}

// DetachUnderlay captures only the outgoing listener's generation range.
// The returned function has no reference to the adapter or its next session.
func (h *Hysteria2) DetachUnderlay(first, cutoff uint64) func() {
	h.mu.Lock()
	var old *hysteria2Session
	if h.session != nil && h.session.generation >= first && h.session.generation < cutoff {
		old = h.detachLocked()
	}
	h.mu.Unlock()
	if old == nil {
		return nil
	}
	return func() { _ = old.close() }
}

func (h *Hysteria2) acquire(ctx context.Context, generation uint64) (*hysteria2Session, context.Context, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		h.mu.Lock()
		if h.closed {
			h.mu.Unlock()
			return nil, nil, net.ErrClosed
		}
		if generation != statistic.UnderlayGeneration() {
			h.mu.Unlock()
			return nil, nil, statistic.ErrUnderlayChanged
		}
		if h.session != nil && h.session.generation != generation {
			old := h.detachLocked()
			h.mu.Unlock()
			_ = old.close()
			continue
		}
		if h.session == nil {
			var err error
			h.session, err = h.newSession(generation)
			if err != nil {
				h.mu.Unlock()
				return nil, nil, err
			}
		}
		s := h.session
		if ready := s.opening; ready != nil {
			h.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-ready:
				continue
			}
		}
		openCtx, cancel := context.WithCancel(ctx)
		s.opening, s.cancelOpen = make(chan struct{}), cancel
		h.mu.Unlock()
		return s, openCtx, nil
	}
}

func (h *Hysteria2) release(s *hysteria2Session, err error) error {
	h.mu.Lock()
	if h.session == s {
		s.cancelOpen()
		close(s.opening)
		s.opening, s.cancelOpen = nil, nil
		if s.generation == statistic.UnderlayGeneration() {
			h.mu.Unlock()
			return err
		}
		h.detachLocked()
	}
	closed := h.closed
	h.mu.Unlock()
	_ = s.close()
	if closed {
		return net.ErrClosed
	}
	return statistic.ErrUnderlayChanged
}

func hysteria2Generation(metadata *C.Metadata) uint64 {
	if metadata.UnderlayGeneration != 0 {
		return metadata.UnderlayGeneration
	}
	return statistic.UnderlayGeneration()
}

func (h *Hysteria2) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	s, openCtx, err := h.acquire(ctx, hysteria2Generation(metadata))
	if err != nil {
		return nil, err
	}
	previous := s.link
	c, err := s.client.DialConn(openCtx, M.ParseSocksaddrHostPort(metadata.String(), metadata.DstPort))
	if err == nil {
		s.link.Bind(ctx, previous == s.link)
	}
	if err = h.release(s, err); err != nil {
		if c != nil {
			_ = c.Close()
		}
		return nil, err
	}
	if stream, ok := c.(hysteria2ResponseStream); ok && metadata.RouteScopedExecution != nil {
		observed := &scopedHysteria2Conn{hysteria2ResponseStream: stream}
		if owner, ok := metadata.RouteScopedExecution.(interface {
			PrepareScopedHysteria2(context.Context, *C.Metadata, net.Conn, func(context.Context, func() bool) error) error
		}); ok && actualHysteria2Owner(metadata.RouteScopedExecution) && C.ScopedProxySetupObservationEnabled(ctx, metadata) {
			if err = owner.PrepareScopedHysteria2(ctx, metadata, observed, observed.prepareConnect); err != nil {
				_ = observed.Close()
				return nil, err
			}
		}
		c = observed
	}
	return NewConn(c, h), nil
}

func (h *Hysteria2) ListenPacketContext(ctx context.Context, metadata *C.Metadata) (C.PacketConn, error) {
	generation := hysteria2Generation(metadata)
	if err := h.ResolveUDP(ctx, metadata); err != nil {
		return nil, err
	}
	s, openCtx, err := h.acquire(ctx, generation)
	if err != nil {
		return nil, err
	}
	previous := s.link
	pc, err := s.client.ListenPacket(openCtx)
	if err == nil {
		s.link.Bind(ctx, previous == s.link)
	}
	if err = h.release(s, err); err != nil {
		if pc != nil {
			_ = pc.Close()
		}
		return nil, err
	}
	if pc == nil {
		return nil, errors.New("packetConn is nil")
	}
	return NewPacketConn(N.NewThreadSafePacketConn(pc), h), nil
}

// Close implements C.ProxyAdapter
func (h *Hysteria2) Close() error {
	h.mu.Lock()
	h.closed = true
	old := h.detachLocked()
	h.mu.Unlock()
	return old.close()
}

// ProxyInfo implements C.ProxyAdapter
func (h *Hysteria2) ProxyInfo() C.ProxyInfo {
	info := h.Base.ProxyInfo()
	info.DialerProxy = h.option.DialerProxy
	return info
}

func NewHysteria2(option Hysteria2Option) (*Hysteria2, error) {
	addr := net.JoinHostPort(option.Server, strconv.Itoa(option.Port))
	outbound := &Hysteria2{
		Base: NewBase(BaseOption{
			Name:         option.Name,
			Addr:         addr,
			Type:         C.Hysteria2,
			ProviderName: option.ProviderName,
			UDP:          true,
			Interface:    option.Interface,
			RoutingMark:  option.RoutingMark,
			Prefer:       option.IPVersion,
		}),
		option: &option,
	}
	outbound.dialer = option.NewDialer(outbound.DialOptions())

	var salamanderPassword string
	var geckoPassword string
	var geckoMinPacketSize, geckoMaxPacketSize int
	if len(option.Obfs) > 0 {
		if option.ObfsPassword == "" {
			return nil, errors.New("missing obfs password")
		}
		switch option.Obfs {
		case hysteria2.ObfsTypeSalamander:
			salamanderPassword = option.ObfsPassword
		case hysteria2.ObfsTypeGecko:
			geckoPassword = option.ObfsPassword
			geckoMinPacketSize = option.ObfsMinPacketSize
			geckoMaxPacketSize = option.ObfsMaxPacketSize
		default:
			return nil, fmt.Errorf("unknown obfs type: %s", option.Obfs)
		}
	}

	serverName := option.Server
	if option.SNI != "" {
		serverName = option.SNI
	}

	tlsConfig, err := ca.GetTLSConfig(ca.Option{
		TLSConfig: &tls.Config{
			ServerName:         serverName,
			InsecureSkipVerify: option.SkipCertVerify,
			MinVersion:         tls.VersionTLS13,
		},
		Fingerprint: option.Fingerprint,
		Certificate: option.Certificate,
		PrivateKey:  option.PrivateKey,
	})
	if err != nil {
		return nil, err
	}

	if option.ALPN != nil { // structure's Decode will ensure value not nil when input has value even it was set an empty array
		tlsConfig.NextProtos = option.ALPN
	}

	tlsClientConfig := tlsConfig
	echConfig, err := option.ECHOpts.Parse()
	if err != nil {
		return nil, err
	}

	if option.UdpMTU == 0 {
		// "1200" from quic-go's MaxDatagramSize
		// "-3" from quic-go's DatagramFrame.MaxDataLen
		option.UdpMTU = 1200 - 3
	}

	quicConfig := &quic.Config{
		InitialStreamReceiveWindow:     option.InitialStreamReceiveWindow,
		MaxStreamReceiveWindow:         option.MaxStreamReceiveWindow,
		InitialConnectionReceiveWindow: option.InitialConnectionReceiveWindow,
		MaxConnectionReceiveWindow:     option.MaxConnectionReceiveWindow,
	}

	clientOptions := hysteria2.ClientOptions{
		Logger:             log.SingLogger,
		SendBPS:            utils.StringToBps(option.Up),
		ReceiveBPS:         utils.StringToBps(option.Down),
		SalamanderPassword: salamanderPassword,
		GeckoPassword:      geckoPassword,
		GeckoMinPacketSize: geckoMinPacketSize,
		GeckoMaxPacketSize: geckoMaxPacketSize,
		Password:           option.Password,
		TLSConfig:          tlsClientConfig,
		QUICConfig:         quicConfig,
		UDPDisabled:        false,
		UdpMTU:             option.UdpMTU,
		ServerAddress:      M.ParseSocksaddr(addr),
		PacketListener:     outbound.dialer,
		QuicDialer: qtls.QuicDialerFunc(func(ctx context.Context, addr string, dialer qtls.PacketDialer, tlsCfg *tls.Config, cfg *quic.Config, early bool) (net.PacketConn, *quic.Conn, error) {
			err := echConfig.ClientHandle(ctx, tlsCfg)
			if err != nil {
				return nil, nil, err
			}
			return common.DialQuic(ctx, addr, outbound.DialOptions(), dialer, tlsCfg, cfg, early)
		}),
		SetBBRCongestion: func(quicConn *quic.Conn) {
			common.SetCongestionController(quicConn, "bbr", option.CWND, option.BBRProfile)
		},
	}

	var serverPorts []uint16
	if option.Ports != "" {
		ranges, err := utils.NewUnsignedRanges[uint16](option.Ports)
		if err != nil {
			return nil, err
		}
		ranges.Range(func(port uint16) bool {
			serverPorts = append(serverPorts, port)
			return true
		})
		if len(serverPorts) > 0 {
			hopRange, err := utils.NewUnsignedRange[uint64](option.HopInterval)
			if err != nil {
				return nil, err
			}
			start, end := hopRange.Start(), hopRange.End()
			if start == 0 {
				start = defaultHopInterval
			} else if start < minHopInterval {
				start = minHopInterval
			}
			if end < start {
				end = start
			}
			clientOptions.HopInterval = time.Duration(start) * time.Second
			clientOptions.HopIntervalMax = time.Duration(end) * time.Second
			clientOptions.ServerPorts = serverPorts
		}
	}
	if option.Port == 0 && len(serverPorts) == 0 {
		return nil, errors.New("invalid port")
	}

	if option.RealmOpts.Enable {
		httpTLSClientConfig, err := ca.GetTLSConfig(ca.Option{
			TLSConfig: &tls.Config{
				ServerName:         option.RealmOpts.SNI,
				InsecureSkipVerify: option.RealmOpts.SkipCertVerify,
				NextProtos:         option.RealmOpts.ALPN,
			},
			Fingerprint: option.RealmOpts.Fingerprint,
			Certificate: option.RealmOpts.Certificate,
			PrivateKey:  option.RealmOpts.PrivateKey,
		})
		if err != nil {
			return nil, err
		}
		clientOptions.RealmOptions = &realm.Options{
			ServerURL:   option.RealmOpts.ServerURL,
			Token:       option.RealmOpts.Token,
			RealmID:     option.RealmOpts.RealmID,
			STUNServers: option.RealmOpts.STUNServers,
			HTTPClient: &http.Client{
				Transport: &http.Transport{
					DialContext:     outbound.dialer.DialContext,
					TLSClientConfig: httpTLSClientConfig,
					// from http.DefaultTransport
					ForceAttemptHTTP2:     true,
					MaxIdleConns:          100,
					IdleConnTimeout:       90 * time.Second,
					TLSHandshakeTimeout:   10 * time.Second,
					ExpectContinueTimeout: 1 * time.Second,
				},
			},
			Resolver: func(ctx context.Context, host string, ipv4, ipv6 bool) ([]netip.Addr, error) {
				if ipv4 && !ipv6 {
					return resolver.LookupIPv4WithResolver(ctx, host, resolver.ProxyResolverFor(ctx))
				} else if ipv6 && !ipv4 {
					return resolver.LookupIPv6WithResolver(ctx, host, resolver.ProxyResolverFor(ctx))
				}
				return resolver.LookupIPWithResolver(ctx, host, resolver.ProxyResolverFor(ctx))
			},
			Logger: log.SingLogger,
		}
	}

	outbound.options = clientOptions
	outbound.session, err = outbound.newSession(statistic.UnderlayGeneration())
	if err != nil {
		return nil, err
	}

	return outbound, nil
}
