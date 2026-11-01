package mihomo

import (
	"context"
	"net/netip"
	"time"

	"github.com/metacubex/mihomo/common/lru"
	C "github.com/metacubex/mihomo/constant"
)

const (
	udpOwnerTTL      = 350 * time.Millisecond
	udpOwnerCapacity = 256
)

// Android Binder calls cannot be cancelled in flight. Bound both the wait and
// the number of goroutines retained if the framework is slow or unresponsive.
var androidConnectionOwnerSlots = make(chan struct{}, 8)

type ownerTuple struct{ source, destination netip.AddrPort }

type cachedOwner struct {
	ConnectionOwner
	expires time.Time
}

type ownerLookup struct {
	done  chan struct{}
	owner ConnectionOwner
}

// state.mu protects the current generation and all its pending lookups.
type androidOwnerCache struct {
	positive *lru.LruCache[ownerTuple, cachedOwner]
	pending  map[ownerTuple]*ownerLookup
}

// ClearConnectionOwnerCache retires both cached and in-flight Android owner
// resolutions, including when Android reports a package change.
func ClearConnectionOwnerCache() {
	state.mu.Lock()
	state.owners = nil
	state.mu.Unlock()
}

func resolveAndroidConnectionOwner(ctx context.Context, network C.NetWork, source, destination netip.AddrPort) (uint32, string) {
	if (network != C.UDP && network != C.TCP) || ctx.Err() != nil {
		return 0, ""
	}
	state.mu.Lock()
	platform := state.platform
	if platform == nil || state.underlay == nil {
		state.mu.Unlock()
		return 0, ""
	}
	if state.owners == nil {
		state.owners = &androidOwnerCache{
			positive: lru.New(lru.WithSize[ownerTuple, cachedOwner](udpOwnerCapacity)),
			pending:  make(map[ownerTuple]*ownerLookup),
		}
	}
	cache := state.owners
	key := ownerTuple{source, destination}
	var lookup *ownerLookup
	protocol := int32(6)
	if network == C.UDP {
		protocol = 17
		if hit, ok := cache.positive.Get(key); ok && time.Now().Before(hit.expires) {
			state.mu.Unlock()
			return uint32(hit.UID), hit.PackageName
		}
		if pending := cache.pending[key]; pending != nil {
			state.mu.Unlock()
			select {
			case <-ctx.Done():
				return 0, ""
			case <-pending.done:
			}
			state.mu.RLock()
			defer state.mu.RUnlock()
			if state.owners != cache || ctx.Err() != nil {
				return 0, ""
			}
			return uint32(pending.owner.UID), pending.owner.PackageName
		}
	}
	select {
	case androidConnectionOwnerSlots <- struct{}{}:
	default:
		state.mu.Unlock()
		return 0, ""
	}
	if network == C.UDP {
		lookup = &ownerLookup{done: make(chan struct{})}
		cache.pending[key] = lookup
	}
	state.mu.Unlock()

	owner := queryAndroidConnectionOwner(ctx, platform, protocol, key)
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.owners != cache || ctx.Err() != nil {
		owner = ConnectionOwner{}
	}
	if lookup != nil {
		if owner.UID > 0 {
			cache.positive.Set(key, cachedOwner{owner, time.Now().Add(udpOwnerTTL)})
		}
		lookup.owner = owner
		delete(cache.pending, key)
		close(lookup.done)
	}
	return uint32(owner.UID), owner.PackageName
}

func queryAndroidConnectionOwner(ctx context.Context, platform Platform, protocol int32, key ownerTuple) ConnectionOwner {
	result := make(chan *ConnectionOwner, 1)
	go func() {
		defer func() {
			_ = recover()
			<-androidConnectionOwnerSlots
			close(result)
		}()
		result <- platform.ResolveConnectionOwner(protocol, key.source.Addr().String(), int32(key.source.Port()),
			key.destination.Addr().String(), int32(key.destination.Port()))
	}()
	timer := time.NewTimer(100 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	case owner := <-result:
		if owner != nil && owner.UID > 0 {
			return *owner
		}
	}
	return ConnectionOwner{}
}
