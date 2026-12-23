package fakeip

import (
	"container/list"
	"net/netip"
)

// Pool owns synchronization. One recency list makes eviction indivisible
// across the host and address indexes, including on a reverse-only hit.
type memoryStore struct {
	size   int
	order  list.List
	byHost map[string]*list.Element
	byIP   map[netip.Addr]*list.Element
}
type memoryPair struct {
	host string
	ip   netip.Addr
}

func newMemoryStore(size int) *memoryStore {
	return &memoryStore{size: size, byHost: make(map[string]*list.Element), byIP: make(map[netip.Addr]*list.Element)}
}
func (m *memoryStore) GetByHost(host string) (netip.Addr, bool) {
	e := m.byHost[host]
	if e == nil {
		return netip.Addr{}, false
	}
	m.order.MoveToFront(e)
	return e.Value.(memoryPair).ip, true
}
func (m *memoryStore) GetByIP(ip netip.Addr) (string, bool) {
	e := m.byIP[ip]
	if e == nil {
		return "", false
	}
	m.order.MoveToFront(e)
	return e.Value.(memoryPair).host, true
}
func (m *memoryStore) remove(e *list.Element) {
	if e == nil {
		return
	}
	pair := m.order.Remove(e).(memoryPair)
	delete(m.byHost, pair.host)
	delete(m.byIP, pair.ip)
}
func (m *memoryStore) Bind(host string, ip netip.Addr) error {
	m.remove(m.byHost[host])
	m.remove(m.byIP[ip])
	if m.size > 0 && m.order.Len() >= m.size {
		m.remove(m.order.Back())
	}
	e := m.order.PushFront(memoryPair{host, ip})
	m.byHost[host], m.byIP[ip] = e, e
	return nil
}
func (m *memoryStore) Exist(ip netip.Addr) bool { return m.byIP[ip] != nil }
func (m *memoryStore) CloneTo(dst store) {
	if next, ok := dst.(*memoryStore); ok {
		for e := m.order.Back(); e != nil; e = e.Prev() {
			v := e.Value.(memoryPair)
			_ = next.Bind(v.host, v.ip)
		}
	}
}
func (m *memoryStore) FlushFakeIP() error {
	m.order.Init()
	m.byHost = make(map[string]*list.Element)
	m.byIP = make(map[netip.Addr]*list.Element)
	return nil
}
