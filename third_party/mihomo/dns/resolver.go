package dns

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/arc"
	"github.com/metacubex/mihomo/common/lru"
	"github.com/metacubex/mihomo/common/singleflight"
	"github.com/metacubex/mihomo/component/proxydialer"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"

	D "github.com/miekg/dns"
	"github.com/samber/lo"
	"golang.org/x/exp/maps"
)

type dnsClient interface {
	ExchangeContext(ctx context.Context, m *D.Msg) (msg *D.Msg, err error)
	Address() string
	ResetConnection()
}

type dnsCache interface {
	GetWithExpire(key string) (*D.Msg, time.Time, bool)
	SetWithExpire(key string, value *D.Msg, expire time.Time)
	Clear()
}

type result struct {
	Msg   *D.Msg
	Error error
}

type Resolver struct {
	ipv6                  bool
	ipv6Timeout           time.Duration
	main                  []dnsClient
	fallback              []dnsClient
	fallbackDomainFilters []C.DomainMatcher
	fallbackIPFilters     []C.IpMatcher
	fallbackLazyQuery     bool
	group                 atomic.Pointer[singleflight.Group[*D.Msg]] // one per cache generation
	cache                 dnsCache
	cacheWriteMu          sync.Mutex
	cacheRevision         uint64
	policy                []dnsPolicy
	defaultResolver       *Resolver
}

func (r *Resolver) LookupIPPrimaryIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	return r.lookupBoth(ctx, host, true, nil)
}

func (r *Resolver) LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	return r.lookupBoth(ctx, host, false, nil)
}

// LookupIPForDial streams only completed, policy-filtered answers. A slow or
// absent family must not consume the other family's entire connection window.
// The caller can cancel the outstanding DNS work after a socket wins.
func (r *Resolver) LookupIPForDial(ctx context.Context, host string, ready func([]netip.Addr)) error {
	_, err := r.lookupBoth(ctx, host, false, ready)
	return err
}

// The IPv6 grace period applies only when we already have usable IPv4.
// If A failed, AAAA may be the only answer. Its normal DNS deadline and
// the caller's budget still apply. Never report a successful empty lookup.
func (r *Resolver) lookupBoth(ctx context.Context, host string, primaryV4 bool, ready func([]netip.Addr)) ([]netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return nil, resolver.LookupError(err)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		ips := []netip.Addr{addr.Unmap()}
		if ready != nil {
			ready(ips)
		}
		return ips, nil
	}
	type lookupResult struct {
		v6  bool
		ips []netip.Addr
		err error
	}
	answers := make(chan lookupResult, 2)
	go func() {
		ips, err := r.LookupIPv6(ctx, host)
		answers <- lookupResult{v6: true, ips: ips, err: err}
	}()
	lookup4 := func() {
		ips, err := r.LookupIPv4(ctx, host)
		answers <- lookupResult{ips: ips, err: err}
	}
	if ready == nil {
		lookup4()
	} else {
		go lookup4()
	}
	var v4 []netip.Addr
	var err4 error
	var v6 lookupResult
	var grace <-chan time.Time
	for count := 0; count < 2; count++ {
		select {
		case <-ctx.Done():
			return nil, resolver.LookupError(ctx.Err())
		case <-grace:
			return v4, nil
		case answer := <-answers:
			if ready != nil && answer.err == nil && ctx.Err() == nil {
				ready(answer.ips)
			}
			if answer.v6 {
				v6 = answer
				continue
			}
			v4, err4 = answer.ips, answer.err
			if err4 != nil {
				continue
			}
			if primaryV4 {
				return v4, nil
			}
			if count == 0 {
				timeout := r.ipv6Timeout
				if timeout <= 0 {
					timeout = 100 * time.Millisecond
				}
				timer := time.NewTimer(timeout)
				defer timer.Stop()
				grace = timer.C
			}
		}
	}
	if err4 == nil && ready != nil {
		return v4, nil
	}
	if err4 == nil {
		return append(v4, v6.ips...), nil
	}
	if v6.err == nil {
		return v6.ips, nil
	}
	// An empty family must not mask a failed query for the other one.
	if errors.Is(err4, resolver.ErrIPNotFound) {
		return nil, v6.err
	}
	if errors.Is(v6.err, resolver.ErrIPNotFound) {
		return nil, err4
	}
	return nil, resolver.LookupError(errors.Join(err4, v6.err))
}

// LookupIPv4 request with TypeA
func (r *Resolver) LookupIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	return r.lookupIP(ctx, host, D.TypeA)
}

// LookupIPv6 request with TypeAAAA
func (r *Resolver) LookupIPv6(ctx context.Context, host string) ([]netip.Addr, error) {
	return r.lookupIP(ctx, host, D.TypeAAAA)
}

func (r *Resolver) shouldIPFallback(ip netip.Addr) bool {
	for _, filter := range r.fallbackIPFilters {
		if filter.MatchIp(ip) {
			return true
		}
	}
	return false
}

func (r *Resolver) ResolveECH(ctx context.Context, host string) ([]byte, error) {
	query := &D.Msg{}
	query.SetQuestion(D.Fqdn(host), D.TypeHTTPS)

	msg, err := r.ExchangeContext(ctx, query)
	if err != nil {
		return nil, err
	}

	for _, rr := range msg.Answer {
		switch resource := rr.(type) {
		case *D.HTTPS:
			for _, value := range resource.Value {
				if echConfig, ok := value.(*D.SVCBECHConfig); ok {
					return echConfig.ECH, nil
				}
			}
		}
	}
	return nil, errors.New("no ECH config found in DNS records")
}

// ExchangeContext a batch of dns request with context.Context, and it use cache
func (r *Resolver) ExchangeContext(ctx context.Context, m *D.Msg) (msg *D.Msg, err error) {
	// Bootstrap queries belong exclusively to their candidate. Keep the caller's
	// cancellation, trust and hosts through the upstream exchange, including a
	// recursive default-nameserver lookup. No detached refresh or live telemetry.
	if resolver.BootstrapFromContext(ctx) != nil {
		if len(m.Question) == 0 {
			return nil, errors.New("should have one question at least")
		}
		ctx, cancel := context.WithTimeout(ctx, resolver.DefaultDNSTimeout)
		defer cancel()
		if isIPRequest(m.Question[0]) {
			return r.ipExchange(ctx, m)
		}
		clients := r.matchPolicy(m)
		if len(clients) == 0 {
			clients = r.main
		}
		msg, _, err := batchExchange(ctx, clients, m)
		return msg, err
	}
	observation, ctx := beginDNSQueryObservation(ctx, "dns_exchange", "configured_resolver", m)
	cacheState, cacheValidUntil := "not_checked", int64(0)
	defer func() {
		if observation == nil {
			return
		}
		result := dnsQueryObservationResult(m, msg, err)
		result.CacheState, result.CacheValidUntilUnixMS = cacheState, cacheValidUntil
		observation.Complete(ctx, result)
	}()
	if len(m.Question) == 0 {
		return nil, errors.New("should have one question at least")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q := m.Question[0]
	// ARC and LRU synchronize their own reads. Keep the publication lock
	// off the cache-hit path, including the private response copy.
	group := r.group.Load()
	if group == nil {
		group = new(singleflight.Group[*D.Msg])
		if !r.group.CompareAndSwap(nil, group) {
			group = r.group.Load()
		}
	}
	msg, expireTime, hit := getMsgFromCache(r.cache, q)
	if hit {
		cacheState, cacheValidUntil = "fresh", expireTime.UnixMilli()
		log.Debugln("[DNS] cache hit %s --> %s, expire at %s", msgToDomain(m), msgToLogString(msg), expireTime.Format("2006-01-02 15:04:05"))
		if expireTime.Before(time.Now()) {
			cacheState = "stale"
			setMsgTTL(msg, 1)
			// DoChan owns a single background exchange and a buffered result.
			// No waiter or retry goroutine is required for stale-while-refresh.
			r.startExchange(ctx, m, group, time.Time{})
		} else {
			updateMsgTTL(msg, uint32(time.Until(expireTime).Seconds()))
		}
		return msg, nil
	}
	cacheState = "miss"
	waitUntil, _ := ctx.Deadline()
	ch := r.startExchange(ctx, m, group, waitUntil)
	var res singleflight.Result[*D.Msg]
	select {
	case res = <-ch:
	case <-ctx.Done():
		select {
		case res = <-ch:
		default:
			// An existing shared exchange can still satisfy other callers
			// or populate its own generation. Do not start another query.
			return nil, ctx.Err()
		}
	}
	if res.Err != nil {
		return nil, res.Err
	}
	if res.Shared {
		return res.Val.Copy(), nil
	}
	return res.Val, nil
}

func (r *Resolver) startExchange(parent context.Context, query *D.Msg, group *singleflight.Group[*D.Msg], waitUntil time.Time) <-chan singleflight.Result[*D.Msg] {
	// The caller may cancel or reuse the message while work is in flight.
	m := query.Copy()
	q := m.Question[0]
	return group.DoChan(q.String(), func() (*D.Msg, error) {
		shared := resolver.CarryDNSObservationParent(context.Background(), parent)
		ctx, cancel := context.WithTimeout(proxydialer.WithDNSWaiterDeadline(shared, waitUntil), resolver.DefaultDNSTimeout)
		defer cancel()
		var msg *D.Msg
		var err error
		cache := true
		if isIPRequest(q) {
			msg, err = r.ipExchange(ctx, m)
		} else {
			clients := r.matchPolicy(m)
			if len(clients) == 0 {
				clients = r.main
			}
			msg, cache, err = batchExchange(ctx, clients, m)
		}
		if err != nil {
			return nil, err
		}
		if cache {
			r.cacheWriteMu.Lock()
			defer r.cacheWriteMu.Unlock()
			if r.group.Load() == group {
				putMsgToCache(r.cache, q, msg)
				if r.cacheRevision != ^uint64(0) {
					r.cacheRevision++
				}
			}
		}
		return msg, nil
	})
}

func (r *Resolver) matchPolicy(m *D.Msg) []dnsClient {
	if r.policy == nil {
		return nil
	}

	domain := msgToDomain(m)
	if domain == "" {
		return nil
	}

	for _, policy := range r.policy {
		if dnsClients := policy.Match(domain); len(dnsClients) > 0 {
			return dnsClients
		}
	}
	return nil
}

func (r *Resolver) shouldOnlyQueryFallback(m *D.Msg) bool {
	if r.fallback == nil || len(r.fallbackDomainFilters) == 0 {
		return false
	}

	domain := msgToDomain(m)

	if domain == "" {
		return false
	}

	for _, df := range r.fallbackDomainFilters {
		if df.MatchDomain(domain) {
			return true
		}
	}

	return false
}

func (r *Resolver) ipExchange(ctx context.Context, m *D.Msg) (msg *D.Msg, err error) {
	if matched := r.matchPolicy(m); len(matched) != 0 {
		res := <-r.asyncExchange(ctx, matched, m)
		return res.Msg, res.Error
	}

	onlyFallback := r.shouldOnlyQueryFallback(m)

	if onlyFallback {
		res := <-r.asyncExchange(ctx, r.fallback, m)
		return res.Msg, res.Error
	}

	msgCh := r.asyncExchange(ctx, r.main, m)

	if r.fallback == nil { // directly return if no fallback servers are available
		res := <-msgCh
		msg, err = res.Msg, res.Error
		return
	}

	var fallbackMsg <-chan *result
	if !r.fallbackLazyQuery {
		fallbackMsg = r.asyncExchange(ctx, r.fallback, m)
	}
	res := <-msgCh
	if res.Error == nil {
		if ips := msgToIP(res.Msg); len(ips) != 0 {
			shouldNotFallback := lo.EveryBy(ips, func(ip netip.Addr) bool {
				return !r.shouldIPFallback(ip)
			})
			if shouldNotFallback {
				msg, err = res.Msg, res.Error // no need to wait for fallback result
				return
			}
		}
	}

	if fallbackMsg == nil {
		fallbackMsg = r.asyncExchange(ctx, r.fallback, m)
	}
	res = <-fallbackMsg
	msg, err = res.Msg, res.Error
	return
}

func (r *Resolver) lookupIP(ctx context.Context, host string, dnsType uint16) (ips []netip.Addr, err error) {
	ip, err := netip.ParseAddr(host)
	if err == nil {
		ip = ip.Unmap()
		isIPv4 := ip.Is4()
		if dnsType == D.TypeAAAA && !isIPv4 {
			return []netip.Addr{ip}, nil
		} else if dnsType == D.TypeA && isIPv4 {
			return []netip.Addr{ip}, nil
		} else {
			return []netip.Addr{}, resolver.ErrIPVersion
		}
	}

	query := &D.Msg{}
	query.SetQuestion(D.Fqdn(host), dnsType)

	msg, err := r.ExchangeContext(ctx, query)
	if err != nil {
		return nil, resolver.LookupError(err)
	}
	if msg.Rcode != D.RcodeSuccess {
		return nil, resolver.ErrIPNotFound
	}
	ips = msgToIP(msg)
	filtered := ips[:0]
	for _, addr := range ips {
		if addr.Is4() == (dnsType == D.TypeA) {
			filtered = append(filtered, addr)
		}
	}
	if len(filtered) == 0 {
		return nil, resolver.ErrIPNotFound
	}
	return filtered, nil
}

func (r *Resolver) asyncExchange(ctx context.Context, client []dnsClient, msg *D.Msg) <-chan *result {
	ch := make(chan *result, 1)
	bounded, _ := ctx.Value(boundedRecoveryKey{}).(*boundedRecovery)
	if bounded != nil {
		bounded.work.Add(1)
	}
	go func() {
		if bounded != nil {
			defer bounded.work.Done()
		}
		res, _, err := batchExchange(ctx, client, msg)
		ch <- &result{Msg: res, Error: err}
	}()
	return ch
}

// Invalid return this resolver can or can't be used
func (r *Resolver) Invalid() bool {
	if r == nil {
		return false
	}
	return len(r.main) > 0
}

func (r *Resolver) ClearCache() {
	Resolvers{Resolver: r}.ClearCache()
}

func (r *Resolver) ResetConnection() {
	Resolvers{Resolver: r}.ResetConnection()
}

type NameServer struct {
	Net          string
	Addr         string
	ProxyAdapter C.ProxyAdapter
	ProxyName    string
	Params       map[string]string
	PreferH3     bool
}

func (ns NameServer) Equal(ns2 NameServer) bool {
	defer func() {
		// C.ProxyAdapter compare maybe panic, just ignore
		recover()
	}()
	if ns.Net == ns2.Net &&
		ns.Addr == ns2.Addr &&
		ns.ProxyAdapter == ns2.ProxyAdapter &&
		ns.ProxyName == ns2.ProxyName &&
		maps.Equal(ns.Params, ns2.Params) &&
		ns.PreferH3 == ns2.PreferH3 {
		return true
	}
	return false
}

type Policy struct {
	Domain      string
	Matcher     C.DomainMatcher
	NameServers []NameServer
}

type Config struct {
	Main, Fallback       []NameServer
	Default              []NameServer
	ProxyServer          []NameServer
	DirectServer         []NameServer
	DirectFollowPolicy   bool
	IPv6                 bool
	IPv6Timeout          uint
	FallbackIPFilter     []C.IpMatcher
	FallbackDomainFilter []C.DomainMatcher
	FallbackLazyQuery    bool
	Policy               []Policy
	ProxyServerPolicy    []Policy
	CacheAlgorithm       string
	CacheMaxSize         int
}

func (config Config) newCache() dnsCache {
	if config.CacheMaxSize == 0 {
		config.CacheMaxSize = 4096
	}
	switch config.CacheAlgorithm {
	case "arc":
		return arc.New(arc.WithSize[string, *D.Msg](config.CacheMaxSize))
	default:
		return lru.New(lru.WithSize[string, *D.Msg](config.CacheMaxSize), lru.WithStale[string, *D.Msg](true))
	}
}

type Resolvers struct {
	*Resolver
	ProxyResolver  *Resolver
	DirectResolver *Resolver
}

func (rs Resolvers) forEachResolver(visit func(*Resolver)) {
	seen := make(map[*Resolver]bool)
	var walk func(*Resolver)
	walk = func(r *Resolver) {
		if r == nil || seen[r] {
			return
		}
		seen[r] = true
		walk(r.defaultResolver)
		visit(r)
	}
	walk(rs.Resolver)
	walk(rs.ProxyResolver)
	walk(rs.DirectResolver)
}

func (rs Resolvers) ClearCache() {
	rs.forEachResolver(func(r *Resolver) {
		r.cacheWriteMu.Lock()
		defer r.cacheWriteMu.Unlock()
		if r.cache != nil {
			if r.cacheRevision != ^uint64(0) {
				r.cacheRevision++
			}
			r.cache.Clear()
		}
		// Store a fresh generation even when no exchange has run yet. Old
		// waiters may finish, but cannot refill or join this generation.
		r.group.Store(new(singleflight.Group[*D.Msg]))
	})
}

func (rs Resolvers) ResetConnection() {
	rs.resetConnections(dnsClient.ResetConnection)
}

// A candidate owns its configured transports. The Android system client
// delegates ResetConnection to the process-wide underlay and is only borrowed.
func (rs Resolvers) CloseBootstrap() {
	rs.resetConnections(closeBootstrapTransport)
}

func closeBootstrapTransport(c dnsClient) {
	switch c := c.(type) {
	case *systemClient:
	case *clientWithEdns0Subnet:
		closeBootstrapTransport(c.dnsClient)
	case *clientWithDisableTypes:
		closeBootstrapTransport(c.dnsClient)
	default:
		c.ResetConnection()
	}
}

func (rs Resolvers) resetConnections(closeClient func(dnsClient)) {
	seen := make(map[dnsClient]bool)
	reset := func(clients []dnsClient) {
		for _, c := range clients {
			value := reflect.ValueOf(c)
			if !value.IsValid() || value.Kind() == reflect.Pointer && value.IsNil() {
				continue
			}
			// Configured transports have stable identities. NewResolverFromClient
			// also accepts caller-provided values which need not be comparable.
			if value.Comparable() {
				if seen[c] {
					continue
				}
				seen[c] = true
			}
			closeClient(c)
		}
	}
	rs.forEachResolver(func(r *Resolver) {
		reset(r.main)
		reset(r.fallback)
		for _, policy := range r.policy {
			if policy != nil {
				policy.forEachClientList(reset)
			}
		}
	})
}

func NewResolverFromClient(client dnsClient) *Resolver {
	return &Resolver{
		ipv6:  true,
		main:  []dnsClient{client},
		cache: Config{}.newCache(),
	}
}

func NewResolver(config Config) (rs Resolvers) {
	defaultResolver := &Resolver{
		main:        transform(config.Default, nil),
		cache:       config.newCache(),
		ipv6Timeout: time.Duration(config.IPv6Timeout) * time.Millisecond,
	}

	var nameServerCache []struct {
		NameServer
		dnsClient
	}
	cacheTransform := func(nameserver []NameServer) (result []dnsClient) {
	LOOP:
		for _, ns := range nameserver {
			for _, nsc := range nameServerCache {
				if nsc.NameServer.Equal(ns) {
					result = append(result, nsc.dnsClient)
					continue LOOP
				}
			}
			// not in cache
			dc := transform([]NameServer{ns}, defaultResolver)
			if len(dc) > 0 {
				dc := dc[0]
				nameServerCache = append(nameServerCache, struct {
					NameServer
					dnsClient
				}{NameServer: ns, dnsClient: dc})
				result = append(result, dc)
			}
		}
		return
	}

	makePolicy := func(policies []Policy) (dnsPolicies []dnsPolicy) {
		var triePolicy *trie.DomainTrie[[]dnsClient]
		insertPolicy := func(policy dnsPolicy) {
			if triePolicy != nil {
				triePolicy.Optimize()
				dnsPolicies = append(dnsPolicies, domainTriePolicy{triePolicy})
				triePolicy = nil
			}
			if policy != nil {
				dnsPolicies = append(dnsPolicies, policy)
			}
		}

		for _, policy := range policies {
			if policy.Matcher != nil {
				insertPolicy(domainMatcherPolicy{matcher: policy.Matcher, dnsClients: cacheTransform(policy.NameServers)})
			} else {
				if triePolicy == nil {
					triePolicy = trie.New[[]dnsClient]()
				}
				_ = triePolicy.Insert(policy.Domain, cacheTransform(policy.NameServers))
			}
		}
		insertPolicy(nil)
		return
	}

	r := &Resolver{
		ipv6:        config.IPv6,
		main:        cacheTransform(config.Main),
		cache:       config.newCache(),
		ipv6Timeout: time.Duration(config.IPv6Timeout) * time.Millisecond,
		policy:      makePolicy(config.Policy),
	}
	r.defaultResolver = defaultResolver
	rs.Resolver = r

	if len(config.ProxyServer) != 0 {
		rs.ProxyResolver = &Resolver{
			ipv6:        config.IPv6,
			main:        cacheTransform(config.ProxyServer),
			cache:       config.newCache(),
			ipv6Timeout: time.Duration(config.IPv6Timeout) * time.Millisecond,
			policy:      makePolicy(config.ProxyServerPolicy),
		}
	}

	if len(config.DirectServer) != 0 {
		rs.DirectResolver = &Resolver{
			ipv6:        config.IPv6,
			main:        cacheTransform(config.DirectServer),
			cache:       config.newCache(),
			ipv6Timeout: time.Duration(config.IPv6Timeout) * time.Millisecond,
		}
		if config.DirectFollowPolicy {
			rs.DirectResolver.policy = r.policy
		}
	}

	if len(config.Fallback) != 0 {
		r.fallback = cacheTransform(config.Fallback)
		r.fallbackIPFilters = config.FallbackIPFilter
		r.fallbackDomainFilters = config.FallbackDomainFilter
		r.fallbackLazyQuery = config.FallbackLazyQuery
	}

	return
}

var ParseNameServer func(servers []string) ([]NameServer, error) // define in config/config.go
