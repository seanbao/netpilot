package sing_tun

import tun "github.com/metacubex/sing-tun"

type DataPlaneHealth = tun.DataPlaneHealth

// DataPlaneHealth observes this exact listener without probing a target or
// borrowing a descriptor. Other stack implementations return unsupported.
func (l *Listener) DataPlaneHealth() DataPlaneHealth {
	if l == nil {
		return DataPlaneHealth{}
	}
	if stack, ok := l.tunStack.(interface{ DataPlaneHealth() tun.DataPlaneHealth }); ok {
		h := stack.DataPlaneHealth()
		if l.closed.Load() {
			return DataPlaneHealth{Supported: h.Supported, Stopped: true, ReadBatches: h.ReadBatches}
		}
		return h
	}
	return DataPlaneHealth{Stopped: l.closed.Load()}
}
