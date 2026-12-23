package dns

import (
	"context"
	"net/netip"
	"time"

	"github.com/metacubex/http"
	"github.com/metacubex/mihomo/component/resolver"
	D "github.com/miekg/dns"
)

// BackgroundAddresses resolves only the host of a native, pinned Fake-IP
// observation. Callers own the direct-resolver and network lifetime fences.
// Use at most one configured DoH request. Never fall through to a different
// policy, system resolver, cache refresh, DNS recovery or HTTP redirect.
func (r *Resolver) BackgroundAddresses(ctx context.Context, observation resolver.FakeIPMappingObservation) ([]netip.Addr, time.Time, error) {
	o, ok := observation.(*nativeFakeIPMappingObservation)
	if ctx == nil || ctx.Err() != nil || r == nil || !ok || o == nil || o.owner == nil || o.native == nil || !o.native.Current() || o.Host() == "" {
		return nil, time.Time{}, ErrDNSRecoveryUnsupported
	}
	deadline, bounded := ctx.Deadline()
	if !bounded || time.Until(deadline) > time.Second {
		return nil, time.Time{}, ErrDNSRecoveryUnsupported
	}
	kind := uint16(D.TypeA)
	if o.IP().Is6() {
		if !r.ipv6 {
			return nil, time.Time{}, resolver.ErrIPv6Disabled
		}
		kind = D.TypeAAAA
	}
	q := new(D.Msg)
	q.SetQuestion(D.Fqdn(o.Host()), kind)
	q.Id = 0
	clients := r.matchPolicy(q)
	if len(clients) == 0 {
		if len(r.fallback) > 0 {
			return nil, time.Time{}, ErrDNSRecoveryUnsupported
		}
		clients = r.main
	}
	if len(clients) == 0 {
		return nil, time.Time{}, ErrDNSRecoveryUnsupported
	}
	upstream, ok := clients[0].(*dnsOverHTTPS)
	if !ok || upstream == nil || upstream.url == nil || upstream.url.Scheme != "https" || upstream.url.User != nil ||
		upstream.skipCertVerify || upstream.supportsH3() || !upstream.dialer.SupportsBackgroundDNS() {
		return nil, time.Time{}, ErrDNSRecoveryUnsupported
	}
	generation := upstream.client.generation.Load()
	client, _, err := upstream.client.get(ctx, generation, upstream.createClient, upstream.closeClient)
	if err != nil || client == nil || client.Transport == nil || ctx.Err() != nil || !o.native.Current() {
		return nil, time.Time{}, ErrDNSRecoveryUnsupported
	}
	restricted := &http.Client{Transport: client.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	msg, err := upstream.exchangeHTTPSWithLimit(ctx, restricted, q, 16<<10)
	if err != nil || ctx.Err() != nil || generation != upstream.client.generation.Load() || !o.native.Current() {
		return nil, time.Time{}, ErrDNSRecoveryAnswer
	}
	reply := &BoundedDNSAnswer{query: q, message: msg, received: time.Now()}
	ips, expiry, err := reply.VerificationAddresses()
	if err != nil {
		return nil, time.Time{}, err
	}
	// Pool ranges are configurable and can look publicly routable.
	// Reject the entire answer, including gateway or broadcast entries.
	// Use the issuing mapper, never a newly installed global resolver.
	for _, ip := range ips {
		if o.owner.fakeIPPool != nil && o.owner.fakeIPPool.IPNet().Contains(ip) ||
			o.owner.fakeIPPool6 != nil && o.owner.fakeIPPool6.IPNet().Contains(ip) {
			return nil, time.Time{}, ErrDNSRecoveryAnswer
		}
	}
	return ips, expiry, nil
}
