package cachefile

import (
	"bytes"
	"errors"
	"net/netip"

	"github.com/metacubex/bbolt"
)

// Keep host keys, address keys and the allocator cursor in separate namespaces.
// A legacy bucket mixed raw DNS names, binary addresses and state strings.
type FakeIpStore struct {
	*CacheFile
	legacy, bucketName []byte
}

var fakeIPOffset = []byte{0}
var errFakeIPStore = errors.New("fake-ip cache unavailable")

func (c *CacheFile) FakeIpStore() *FakeIpStore {
	return &FakeIpStore{c, bucketFakeip, []byte("fakeip-v2")}
}

func (c *CacheFile) FakeIpStore6() *FakeIpStore {
	return &FakeIpStore{c, bucketFakeip6, []byte("fakeip6-v2")}
}

func hostKey(host []byte) []byte  { return append([]byte{1}, host...) }
func addressKey(ip []byte) []byte { return append([]byte{2}, ip...) }

// Both sides of a lookup must come from the same database snapshot. Older
// releases committed the two directions separately, so either can be stale.
func (c *FakeIpStore) GetByHost(host string) (ip netip.Addr, exist bool) {
	if host == "" || c.DB == nil {
		return
	}
	h := []byte(host)
	_ = c.DB.View(func(t *bbolt.Tx) error {
		var raw []byte
		if b := t.Bucket(c.bucketName); b != nil {
			raw = b.Get(hostKey(h))
			if !bytes.Equal(b.Get(addressKey(raw)), h) {
				return nil
			}
		} else if b := t.Bucket(c.legacy); b != nil {
			raw = b.Get(h)
			if !bytes.Equal(b.Get(raw), h) {
				return nil
			}
		}
		ip, exist = netip.AddrFromSlice(raw)
		return nil
	})
	return
}

func (c *FakeIpStore) GetByIP(ip netip.Addr) (host string, exist bool) {
	if !ip.IsValid() || c.DB == nil {
		return
	}
	addr := ip.AsSlice()
	_ = c.DB.View(func(t *bbolt.Tx) error {
		var raw []byte
		if b := t.Bucket(c.bucketName); b != nil {
			raw = b.Get(addressKey(addr))
			if !bytes.Equal(b.Get(hostKey(raw)), addr) {
				return nil
			}
		} else if b := t.Bucket(c.legacy); b != nil {
			raw = b.Get(addr)
			if !bytes.Equal(b.Get(raw), addr) {
				return nil
			}
		}
		if len(raw) != 0 {
			host, exist = string(raw), true
		}
		return nil
	})
	return
}

// No writes during configuration preview. An interrupted legacy shutdown
// may have saved pairs but no cursor; resume beyond the last joined address.
func (c *FakeIpStore) Offset(prefix netip.Prefix) (offset netip.Addr) {
	if c.DB == nil {
		return
	}
	_ = c.DB.View(func(t *bbolt.Tx) error {
		if b := t.Bucket(c.bucketName); b != nil {
			offset, _ = netip.AddrFromSlice(b.Get(fakeIPOffset))
		} else if b := t.Bucket(c.legacy); b != nil {
			offset, _ = netip.AddrFromSlice(b.Get([]byte("key-offset-fake-ip")))
			if !prefix.Contains(offset) {
				offset = netip.Addr{}
				return legacyPairs(b, prefix, func(addr, host []byte) error {
					ip, _ := netip.AddrFromSlice(addr)
					if !offset.IsValid() || offset.Less(ip) {
						offset = ip
					}
					return nil
				})
			}
		}
		return nil
	})
	return
}

func legacyPairs(b *bbolt.Bucket, prefix netip.Prefix, visit func(addr, host []byte) error) error {
	return b.ForEach(func(addr, host []byte) error {
		ip, ok := netip.AddrFromSlice(addr)
		if !ok || !prefix.Contains(ip) || len(host) == 0 || !bytes.Equal(b.Get(host), addr) {
			return nil
		}
		return visit(addr, host)
	})
}

func (c *FakeIpStore) writable(t *bbolt.Tx, prefix netip.Prefix) (*bbolt.Bucket, error) {
	if b := t.Bucket(c.bucketName); b != nil {
		return b, nil
	}
	b, err := t.CreateBucket(c.bucketName)
	if err != nil {
		return nil, err
	}
	if old := t.Bucket(c.legacy); old != nil {
		err = legacyPairs(old, prefix, func(addr, host []byte) error {
			if err := b.Put(addressKey(addr), host); err != nil {
				return err
			}
			return b.Put(hostKey(host), addr)
		})
		if err != nil {
			return nil, err
		}
		if err = t.DeleteBucket(c.legacy); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// DNS must never publish a synthetic address until both directions and the
// cursor have committed. Update runs once without Batch's timer. On failure
// bbolt also rolls back the legacy migration and any displaced association.
func (c *FakeIpStore) Bind(prefix netip.Prefix, host string, ip netip.Addr) error {
	if c.DB == nil || host == "" || !prefix.Contains(ip) {
		return errFakeIPStore
	}
	h, addr := []byte(host), ip.AsSlice()
	return c.DB.Update(func(t *bbolt.Tx) error {
		b, err := c.writable(t, prefix)
		if err != nil {
			return err
		}
		hk, ak := hostKey(h), addressKey(addr)
		if old := b.Get(ak); len(old) != 0 && !bytes.Equal(old, h) {
			k := hostKey(old)
			if bytes.Equal(b.Get(k), addr) {
				if err := b.Delete(k); err != nil {
					return err
				}
			}
		}
		if old := b.Get(hk); len(old) != 0 && !bytes.Equal(old, addr) {
			k := addressKey(old)
			if bytes.Equal(b.Get(k), h) {
				if err := b.Delete(k); err != nil {
					return err
				}
			}
		}
		if err := b.Put(ak, h); err != nil {
			return err
		}
		if err := b.Put(hk, addr); err != nil {
			return err
		}
		return b.Put(fakeIPOffset, addr)
	})
}

func (c *FakeIpStore) FlushFakeIP() error {
	if c.DB == nil {
		return errFakeIPStore
	}
	return c.DB.Update(func(t *bbolt.Tx) error {
		for _, name := range [][]byte{c.bucketName, c.legacy} {
			if t.Bucket(name) != nil {
				if err := t.DeleteBucket(name); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
