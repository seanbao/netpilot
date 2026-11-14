package mihomo

import (
	"context"
	"net/netip"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// Android Binder calls cannot be cancelled in flight. Bound both the wait and
// the number of goroutines retained if the framework is slow or unresponsive.
var androidConnectionOwnerSlots = make(chan struct{}, 8)

type ownerTuple struct {
	protocol            int32
	source, destination netip.AddrPort
}

type ownerLookup struct {
	done     chan struct{}
	deadline time.Time
	timer    *time.Timer
	owner    ConnectionOwner
}

// state.mu protects the current generation and its in-flight lookups.
type androidOwnerCache struct {
	pending map[ownerTuple]*ownerLookup
}

// ClearConnectionOwnerCache retires in-flight Android owner resolutions,
// including when Android reports a package change.
func ClearConnectionOwnerCache() {
	state.mu.Lock()
	clearConnectionOwnerCacheLocked()
	state.mu.Unlock()
}

func clearConnectionOwnerCacheLocked() {
	state.owners = nil
	tunnel.InvalidateAndroidOwnerPackets()
}

func resolveAndroidConnectionOwner(ctx context.Context, network C.NetWork, source, destination netip.AddrPort) (uint32, string) {
	if (network != C.UDP && network != C.TCP) || ctx.Err() != nil {
		return 0, ""
	}
	key := ownerTuple{6, source, destination}
	if network == C.UDP {
		key.protocol = 17
	}
	state.mu.Lock()
	platform := state.platform
	if platform == nil || state.underlay == nil {
		state.mu.Unlock()
		return 0, ""
	}
	if state.owners == nil {
		state.owners = &androidOwnerCache{pending: make(map[ownerTuple]*ownerLookup)}
	}
	cache := state.owners
	lookup := cache.pending[key]
	if lookup != nil && !time.Now().Before(lookup.deadline) {
		cache.finishLocked(key, lookup)
		lookup = nil
	}
	if lookup == nil {
		select {
		case androidConnectionOwnerSlots <- struct{}{}:
		default:
			state.mu.Unlock()
			return 0, ""
		}
		lookup = &ownerLookup{done: make(chan struct{}), deadline: time.Now().Add(100 * time.Millisecond)}
		cache.pending[key] = lookup
		lookup.timer = time.AfterFunc(time.Until(lookup.deadline), func() {
			state.mu.Lock()
			defer state.mu.Unlock()
			cache.finishLocked(key, lookup)
		})
		go cache.query(platform, key, lookup)
	}
	state.mu.Unlock()

	select {
	case <-ctx.Done():
	case <-lookup.done:
		state.mu.RLock()
		defer state.mu.RUnlock()
		if state.owners == cache && ctx.Err() == nil {
			return uint32(lookup.owner.UID), lookup.owner.PackageName
		}
	}
	return 0, ""
}

// Caller holds state.mu. An expired Binder call may finish after a replacement starts.
func (cache *androidOwnerCache) finishLocked(key ownerTuple, lookup *ownerLookup) {
	if cache.pending[key] == lookup {
		lookup.timer.Stop()
		delete(cache.pending, key)
		close(lookup.done)
	}
}

func (cache *androidOwnerCache) query(platform Platform, key ownerTuple, lookup *ownerLookup) {
	var owner *ConnectionOwner
	defer func() {
		_ = recover() // Binder failures resolve to an unknown owner.
		state.mu.Lock()
		defer state.mu.Unlock()
		if cache.pending[key] == lookup && owner != nil && owner.UID > 0 && time.Now().Before(lookup.deadline) {
			lookup.owner = *owner
		}
		cache.finishLocked(key, lookup)
		<-androidConnectionOwnerSlots
	}()
	owner = platform.ResolveConnectionOwner(key.protocol, key.source.Addr().String(), int32(key.source.Port()),
		key.destination.Addr().String(), int32(key.destination.Port()))
}
