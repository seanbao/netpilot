package nat

import (
	"net"
	"sync"
	"sync/atomic"

	"github.com/metacubex/mihomo/common/xsync"
	C "github.com/metacubex/mihomo/constant"
)

type Table struct {
	mapping xsync.Map[string, *entry]
}

type entry struct {
	PacketSender    C.PacketSender
	nativeSource    atomic.Pointer[nativeSourceValue]
	LocalUDPConnMap xsync.Map[string, *net.UDPConn]
	LocalLockMap    xsync.Map[string, *sync.Cond]
}

// The opaque source belongs to this actual sender's lifetime, not a separate
// bounded index whose overflow could erase the need for routing checks.
type nativeSourceValue struct{ value any }

func (t *Table) GetOrCreate(key string, maker func() C.PacketSender) (C.PacketSender, bool) {
	return t.GetOrCreateWithNativeSource(key, func() (C.PacketSender, any) { return maker(), nil })
}

func (t *Table) GetOrCreateWithNativeSource(key string, maker func() (C.PacketSender, any)) (C.PacketSender, bool) {
	item, loaded := t.mapping.LoadOrStoreFn(key, func() *entry {
		sender, source := maker()
		item := &entry{PacketSender: sender}
		if source != nil {
			item.nativeSource.Store(&nativeSourceValue{value: source})
		}
		return item
	})
	return item.PacketSender, loaded
}

func (t *Table) LoadNativeSource(key string) (C.PacketSender, any, bool) {
	item, exists := t.getEntry(key)
	if !exists {
		return nil, nil, false
	}
	if source := item.nativeSource.Load(); source != nil {
		return item.PacketSender, source.value, true
	}
	return item.PacketSender, nil, true
}

func (t *Table) StoreNativeSource(key string, sender C.PacketSender, source any) bool {
	item, exists := t.getEntry(key)
	if !exists || item.PacketSender != sender {
		return false
	}
	if source == nil {
		item.nativeSource.Store(nil)
	} else {
		item.nativeSource.Store(&nativeSourceValue{value: source})
	}
	return true
}

func (t *Table) Delete(key string) {
	t.mapping.Delete(key)
}

func (t *Table) GetForLocalConn(lAddr, rAddr string) *net.UDPConn {
	entry, exist := t.getEntry(lAddr)
	if !exist {
		return nil
	}
	item, exist := entry.LocalUDPConnMap.Load(rAddr)
	if !exist {
		return nil
	}
	return item
}

func (t *Table) AddForLocalConn(lAddr, rAddr string, conn *net.UDPConn) bool {
	entry, exist := t.getEntry(lAddr)
	if !exist {
		return false
	}
	entry.LocalUDPConnMap.Store(rAddr, conn)
	return true
}

func (t *Table) RangeForLocalConn(lAddr string, f func(key string, value *net.UDPConn) bool) {
	entry, exist := t.getEntry(lAddr)
	if !exist {
		return
	}
	entry.LocalUDPConnMap.Range(f)
}

func (t *Table) GetOrCreateLockForLocalConn(lAddr, key string) (*sync.Cond, bool) {
	entry, loaded := t.getEntry(lAddr)
	if !loaded {
		return nil, false
	}
	item, loaded := entry.LocalLockMap.LoadOrStoreFn(key, makeLock)
	return item, loaded
}

func (t *Table) DeleteForLocalConn(lAddr, key string) {
	entry, loaded := t.getEntry(lAddr)
	if !loaded {
		return
	}
	entry.LocalUDPConnMap.Delete(key)
}

func (t *Table) DeleteLockForLocalConn(lAddr, key string) {
	entry, loaded := t.getEntry(lAddr)
	if !loaded {
		return
	}
	entry.LocalLockMap.Delete(key)
}

func (t *Table) getEntry(key string) (*entry, bool) {
	return t.mapping.Load(key)
}

func makeLock() *sync.Cond {
	return sync.NewCond(&sync.Mutex{})
}

// New return *Cache
func New() *Table {
	return &Table{}
}
