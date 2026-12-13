package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/dnspublication"
	"github.com/metacubex/mihomo/common/queue"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/common/xsync"
	"github.com/metacubex/mihomo/component/ca"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"

	"github.com/metacubex/http"
)

var UnifiedDelay = atomic.NewBool(false)

const (
	defaultHistoriesNum = 10
)

type internalProxyState struct {
	alive   atomic.Bool
	history *queue.Queue[C.DelayHistory]
}

type Proxy struct {
	C.ProxyAdapter
	alive                  atomic.Bool
	history                *queue.Queue[C.DelayHistory]
	extra                  xsync.Map[string, *internalProxyState]
	routeNodeInspection    C.RouteNativeNodeInspection
	routeNodeAdapter       C.ProxyAdapter
	routeNodeValidator     func() bool
	routeAdapterComparable bool
	routeMemberValid       bool
}

// Adapter implements C.Proxy
func (p *Proxy) Adapter() C.ProxyAdapter {
	return p.ProxyAdapter
}

func (p *Proxy) DNSPublicationParticipant() *dnspublication.Participant {
	if p != nil {
		if adapter, ok := p.ProxyAdapter.(dnspublication.Adapter); ok {
			return adapter.DNSPublicationParticipant()
		}
	}
	return nil
}

// AliveForTestUrl implements C.Proxy
func (p *Proxy) AliveForTestUrl(url string) bool {
	if state, ok := p.extra.Load(url); ok {
		return state.alive.Load()
	}

	return p.alive.Load()
}

// DialContext implements C.ProxyAdapter
func (p *Proxy) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	var err error
	ctx, err = C.GuardScopedExecutionAdapterDial(ctx, metadata, p, C.TCP)
	if err != nil {
		return nil, err
	}
	ctx, err = C.GuardTransferAdapterDial(ctx, metadata, p)
	if err != nil {
		return nil, err
	}
	ctx = C.ObserveNativeRouteAdapter(ctx, metadata, p)
	if ctx.Value(manualURLTestKey{}) != nil {
		if group, ok := p.ProxyAdapter.(interface{ ManualProbeChild(*C.Metadata) C.Proxy }); ok {
			conn, err := group.ManualProbeChild(metadata).DialContext(ctx, metadata)
			if err == nil {
				conn.AppendToChains(p.ProxyAdapter)
			}
			return conn, err
		}
	}
	conn, err := p.ProxyAdapter.DialContext(ctx, metadata)
	return conn, err
}

// ListenPacketContext implements C.ProxyAdapter
func (p *Proxy) ListenPacketContext(ctx context.Context, metadata *C.Metadata) (C.PacketConn, error) {
	var err error
	ctx, err = C.GuardScopedExecutionAdapterDial(ctx, metadata, p, C.UDP)
	if err != nil {
		return nil, err
	}
	ctx, err = C.GuardTransferAdapterDial(ctx, metadata, p)
	if err != nil {
		return nil, err
	}
	pc, err := p.ProxyAdapter.ListenPacketContext(ctx, metadata)
	return pc, err
}

// DelayHistory implements C.Proxy
func (p *Proxy) DelayHistory() []C.DelayHistory {
	queueM := p.history.Copy()
	histories := []C.DelayHistory{}
	for _, item := range queueM {
		histories = append(histories, item)
	}
	return histories
}

// DelayHistoryForTestUrl implements C.Proxy
func (p *Proxy) DelayHistoryForTestUrl(url string) []C.DelayHistory {
	var queueM []C.DelayHistory

	if state, ok := p.extra.Load(url); ok {
		queueM = state.history.Copy()
	}
	histories := []C.DelayHistory{}
	for _, item := range queueM {
		histories = append(histories, item)
	}
	return histories
}

// ExtraDelayHistories return all delay histories for each test URL
// implements C.Proxy
func (p *Proxy) ExtraDelayHistories() map[string]C.ProxyState {
	histories := map[string]C.ProxyState{}

	p.extra.Range(func(k string, v *internalProxyState) bool {
		testUrl := k
		state := v

		queueM := state.history.Copy()
		var history []C.DelayHistory

		for _, item := range queueM {
			history = append(history, item)
		}

		histories[testUrl] = C.ProxyState{
			Alive:   state.alive.Load(),
			History: history,
		}
		return true
	})
	return histories
}

// LastDelayForTestUrl return last history record of the specified URL. if proxy is not alive, return the max value of uint16.
// implements C.Proxy
func (p *Proxy) LastDelayForTestUrl(url string) (delay uint16) {
	var maxDelay uint16 = 0xffff

	alive := false
	var history C.DelayHistory

	if state, ok := p.extra.Load(url); ok {
		alive = state.alive.Load()
		history = state.history.Last()
	}

	if !alive || history.Delay == 0 {
		return maxDelay
	}
	return history.Delay
}

// ReadNativeSelectionHealth uses the same alive/default/max-delay semantics
// as the ordinary group algorithm, but never waits on a history writer.
func (p *Proxy) ReadNativeSelectionHealth(url string) (alive bool, delay uint16, known bool) {
	if p == nil {
		return false, 0, false
	}
	delay = 0xffff
	if state, ok := p.extra.Load(url); ok {
		alive = state.alive.Load()
		history, read := state.history.TryLast()
		if !read {
			return false, 0, false
		}
		if alive && history.Delay != 0 {
			delay = history.Delay
		}
		return alive, delay, true
	}
	return p.alive.Load(), delay, true
}

// MarshalJSON implements C.ProxyAdapter
func (p *Proxy) MarshalJSON() ([]byte, error) {
	inner, err := p.ProxyAdapter.MarshalJSON()
	if err != nil {
		return inner, err
	}

	mapping := map[string]any{}
	_ = json.Unmarshal(inner, &mapping)
	mapping["history"] = p.DelayHistory()
	mapping["extra"] = p.ExtraDelayHistories()
	mapping["alive"] = p.alive.Load()
	mapping["name"] = p.Name()
	mapping["udp"] = p.SupportUDP()
	mapping["uot"] = p.SupportUOT()

	proxyInfo := p.ProxyInfo()
	mapping["xudp"] = proxyInfo.XUDP
	mapping["tfo"] = proxyInfo.TFO
	mapping["mptcp"] = proxyInfo.MPTCP
	mapping["smux"] = proxyInfo.SMUX
	mapping["interface"] = proxyInfo.Interface
	mapping["routing-mark"] = proxyInfo.RoutingMark
	mapping["provider-name"] = proxyInfo.ProviderName
	mapping["dialer-proxy"] = proxyInfo.DialerProxy

	return json.Marshal(mapping)
}

// URLTest get the delay for the specified URL
// implements C.Proxy
func (p *Proxy) URLTest(ctx context.Context, url string, expectedStatus utils.IntRanges[uint16]) (t uint16, err error) {
	delay, status, err := p.probeURL(ctx, url)
	p.recordURLTest(url, delay, err == nil, err == nil && expectedStatus.Check(status))
	return delay, err
}

func (p *Proxy) recordURLTest(url string, t uint16, alive, satisfied bool) {
	record := C.DelayHistory{Time: time.Now()}
	if alive {
		record.Delay = t
	}

	p.alive.Store(alive)
	p.history.Put(record)
	if p.history.Len() > defaultHistoriesNum {
		p.history.Pop()
	}

	state, _ := p.extra.LoadOrStoreFn(url, func() *internalProxyState {
		return &internalProxyState{
			history: queue.New[C.DelayHistory](defaultHistoriesNum),
			alive:   atomic.NewBool(true),
		}
	})

	if !satisfied {
		record.Delay = 0
		alive = false
	}

	state.alive.Store(alive)
	state.history.Put(record)
	if state.history.Len() > defaultHistoriesNum {
		state.history.Pop()
	}
}

type manualURLTestKey struct{}

// URLTestNoHistory measures a manual request without publishing health or activating group health checks.
func (p *Proxy) URLTestNoHistory(ctx context.Context, url string, expected ...utils.IntRanges[uint16]) (uint16, error) {
	delay, status, err := p.probeURL(context.WithValue(ctx, manualURLTestKey{}, true), url)
	if err != nil {
		return 0, err
	}
	for _, allowed := range expected {
		if !allowed.Check(status) {
			return 0, fmt.Errorf("unexpected probe HTTP status %d", status)
		}
	}
	if delay == 0 { // Zero is reserved for failed health readings by controller clients.
		delay = 1
	}
	return delay, nil
}

func (p *Proxy) probeURL(ctx context.Context, url string) (t, status uint16, err error) {
	unifiedDelay := UnifiedDelay.Load()

	addr, err := urlToMetadata(url)
	if err != nil {
		return
	}

	start := time.Now()
	instance, err := p.DialContext(ctx, &addr)
	if err != nil {
		return
	}
	defer func() {
		_ = instance.Close()
	}()

	req, err := http.NewRequest(http.MethodHead, url, nil)
	if err != nil {
		return
	}
	req = req.WithContext(ctx)

	tlsConfig, err := ca.GetTLSConfig(ca.Option{})
	if err != nil {
		return
	}

	transport := &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return instance, nil
		},
		// from http.DefaultTransport
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig:       tlsConfig,
	}

	client := http.Client{
		Timeout:   30 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	defer client.CloseIdleConnections()

	resp, err := client.Do(req)

	if err != nil {
		return
	}

	_ = resp.Body.Close()

	if unifiedDelay {
		second := time.Now()
		var ignoredErr error
		var secondResp *http.Response
		secondResp, ignoredErr = client.Do(req)
		if ignoredErr == nil {
			resp = secondResp
			_ = resp.Body.Close()
			start = second
		} else {
			if strings.HasPrefix(url, "http://") {
				log.Errorln("%s failed to get the second response from %s: %v", p.Name(), url, ignoredErr)
				log.Warnln("It is recommended to use HTTPS for provider.health-check.url and group.url to ensure better reliability. Due to some proxy providers hijacking test addresses and not being compatible with repeated HEAD requests, using HTTP may result in failed tests.")
			}
		}
	}

	status = uint16(resp.StatusCode)
	t = uint16(time.Since(start) / time.Millisecond)
	return
}

func NewProxy(adapter C.ProxyAdapter) *Proxy {
	p := &Proxy{
		ProxyAdapter: adapter,
		history:      queue.New[C.DelayHistory](defaultHistoriesNum),
		alive:        atomic.NewBool(true),
	}
	p.freezeRouteNativeNodeInspection(routeNativeBuiltinInspection(adapter))
	if p.routeNodeInspection.Complete {
		p.routeNodeValidator = routeNativeLeafValidator(adapter)
	}
	return p
}

func urlToMetadata(rawURL string) (addr C.Metadata, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return
	}

	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "https":
			port = "443"
		case "http":
			port = "80"
		default:
			err = fmt.Errorf("%s scheme not Support", rawURL)
			return
		}
	}

	err = addr.SetRemoteAddress(net.JoinHostPort(u.Hostname(), port))
	return
}
