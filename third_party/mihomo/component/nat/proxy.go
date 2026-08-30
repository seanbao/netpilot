package nat

import (
	"net"

	"github.com/metacubex/mihomo/common/atomic"
	C "github.com/metacubex/mihomo/constant"
)

type writeBackProxy struct {
	wb  atomic.TypedValue[C.WriteBack]
	key string
}

func (w *writeBackProxy) WriteBack(b []byte, addr net.Addr) (n int, err error) {
	wb := w.wb.Load()
	if w.key != "" {
		if keyed, ok := wb.(C.NATKeyWriteBack); ok {
			return keyed.WriteBackForNATKey(b, addr, w.key)
		}
	}
	return wb.WriteBack(b, addr)
}

func (w *writeBackProxy) UpdateWriteBack(wb C.WriteBack) {
	w.wb.Store(wb)
}

func NewWriteBackProxy(wb C.WriteBack) C.WriteBackProxy {
	return NewWriteBackProxyForNATKey(wb, "")
}

func NewWriteBackProxyForNATKey(wb C.WriteBack, key string) C.WriteBackProxy {
	w := &writeBackProxy{key: key}
	w.UpdateWriteBack(wb)
	return w
}
