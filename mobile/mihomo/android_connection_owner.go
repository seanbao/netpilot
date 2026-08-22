package mihomo

import (
	"context"
	"net/netip"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// Android Binder calls cannot be cancelled in flight. Bound both the wait and
// the number of goroutines retained if the framework is slow or unresponsive.
var androidConnectionOwnerSlots = make(chan struct{}, 8)

func resolveAndroidConnectionOwner(ctx context.Context, network C.NetWork, source, destination netip.AddrPort) (uint32, string) {
	var protocol int32
	switch network {
	case C.TCP:
		protocol = 6
	case C.UDP:
		protocol = 17
	default:
		return 0, ""
	}
	if ctx.Err() != nil {
		return 0, ""
	}
	state.mu.RLock()
	platform := state.platform
	state.mu.RUnlock()
	if platform == nil {
		return 0, ""
	}
	select {
	case androidConnectionOwnerSlots <- struct{}{}:
	default:
		return 0, ""
	}
	result := make(chan *ConnectionOwner, 1)
	go func() {
		defer func() {
			_ = recover()
			<-androidConnectionOwnerSlots
			close(result)
		}()
		result <- platform.ResolveConnectionOwner(protocol, source.Addr().String(), int32(source.Port()),
			destination.Addr().String(), int32(destination.Port()))
	}()
	timer := time.NewTimer(100 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	case owner := <-result:
		if owner != nil && owner.UID > 0 && ctx.Err() == nil {
			return uint32(owner.UID), owner.PackageName
		}
	}
	return 0, ""
}
