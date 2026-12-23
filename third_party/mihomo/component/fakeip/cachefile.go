package fakeip

import (
	"net/netip"

	"github.com/metacubex/mihomo/component/profile/cachefile"
)

type cachefileStore struct {
	cache  *cachefile.FakeIpStore
	prefix netip.Prefix
}

func (c *cachefileStore) GetByHost(host string) (netip.Addr, bool) {
	ip, ok := c.cache.GetByHost(host)
	return ip, ok && c.prefix.Contains(ip)
}
func (c *cachefileStore) GetByIP(ip netip.Addr) (string, bool) {
	if !c.prefix.Contains(ip) {
		return "", false
	}
	return c.cache.GetByIP(ip)
}
func (c *cachefileStore) Bind(host string, ip netip.Addr) error {
	return c.cache.Bind(c.prefix, host, ip)
}
func (c *cachefileStore) Exist(ip netip.Addr) bool {
	_, exist := c.GetByIP(ip)
	return exist
}
func (c *cachefileStore) CloneTo(store store) {} // Shared durable cache.
func (c *cachefileStore) FlushFakeIP() error  { return c.cache.FlushFakeIP() }

func newCachefileStore(cache *cachefile.CacheFile, prefix netip.Prefix) *cachefileStore {
	s := cache.FakeIpStore()
	if prefix.Addr().Is6() {
		s = cache.FakeIpStore6()
	}
	return &cachefileStore{s, prefix.Masked()}
}
