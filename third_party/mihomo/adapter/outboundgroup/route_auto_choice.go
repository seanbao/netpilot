package outboundgroup

import (
	"context"
	"sync/atomic"

	"github.com/metacubex/mihomo/adapter"
	C "github.com/metacubex/mihomo/constant"
)

type nativeAutoChoiceState struct {
	child      C.Proxy
	generation uint64
}
type nativeAutoChoiceTracker struct {
	state atomic.Pointer[nativeAutoChoiceState]
}

func (t *nativeAutoChoiceTracker) record(child C.Proxy, bounded bool) (*nativeAutoChoiceState, bool) {
	if child == nil {
		return nil, false
	}
	for attempts := 0; !bounded || attempts < 8; attempts++ {
		old := t.state.Load()
		if old != nil && old.child == child {
			return old, true
		}
		generation := uint64(1)
		if old != nil {
			if old.generation == ^uint64(0) {
				return nil, false
			}
			generation = old.generation + 1
		}
		next := &nativeAutoChoiceState{child: child, generation: generation}
		if t.state.CompareAndSwap(old, next) {
			return next, true
		}
	}
	return nil, false
}

type nativeAutoHealth struct {
	alive bool
	delay uint16
}

// No filtering, cache warming, provider touches or URL tests happen here. The
// ordinary native matcher must first have made its real effective cache ready.
func (gb *GroupBase) tryCachedRouteMembers(ctx context.Context) ([]C.Proxy, error) {
	if gb == nil || ctx == nil || ctx.Err() != nil || len(gb.providers) == 0 || len(gb.providers) > 8 || !gb.getProxiesMutex.TryRLock() {
		return nil, ErrRouteNativeGroupInspection
	}
	defer gb.getProxiesMutex.RUnlock()
	if len(gb.providers) != len(gb.providerVersions) || len(gb.providerProxies) == 0 || len(gb.providerProxies) > 64 {
		return nil, ErrRouteNativeGroupInspection
	}
	for i, p := range gb.providers {
		if _, err := routeInspectionProviderVehicle(p); err != nil {
			return nil, err
		}
		if p.Version() != gb.providerVersions[i] {
			return nil, ErrRouteNativeGroupInspection
		}
	}
	// GetProxies replaces this snapshot on publication. Choice readers never
	// mutate it and URLTest uses its identity to fence the latency cache.
	return gb.providerProxies, nil
}

func nativeAutoHealthSnapshot(ctx context.Context, members []C.Proxy, url string) (map[C.Proxy]nativeAutoHealth, error) {
	values := make(map[C.Proxy]nativeAutoHealth, len(members))
	for _, p := range members {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		actual, ok := p.(*adapter.Proxy)
		if !ok || actual == nil {
			return nil, ErrRouteNativeGroupInspection
		}
		alive, delay, known := actual.ReadNativeSelectionHealth(url)
		if !known {
			return nil, ErrRouteNativeGroupInspection
		}
		values[p] = nativeAutoHealth{alive, delay}
	}
	return values, nil
}

// Ordinary and bounded URLTest selection use the same health and tolerance
// rules. A subscription refresh can replace a proxy while retaining its name.
func nativeSelectFast(proxies []C.Proxy, selected string, previous C.Proxy, tolerance uint16, alive func(C.Proxy) bool, delay func(C.Proxy) uint16) C.Proxy {
	var fastest C.Proxy
	var bestDelay, previousDelay uint16
	previousAlive := false
	for _, p := range proxies {
		if !alive(p) {
			continue
		}
		if selected != "" && p.Name() == selected {
			return p
		}
		d := delay(p)
		if fastest == nil || d < bestDelay {
			fastest, bestDelay = p, d
		}
		if p == previous {
			previousDelay, previousAlive = d, true
		}
	}
	if previousAlive && uint32(previousDelay) <= uint32(bestDelay)+uint32(tolerance) {
		return previous
	}
	if fastest != nil {
		return fastest
	}
	return proxies[0]
}

func nativeSelectFirstAlive(proxies []C.Proxy, selected string, alive func(C.Proxy) bool, clear func(string) string) C.Proxy {
	var first C.Proxy
	var failedPin bool
	for _, p := range proxies {
		if alive(p) {
			if selected == "" || p.Name() == selected {
				return p
			}
			if first == nil {
				first = p
			}
		} else if selected != "" && p.Name() == selected {
			failedPin = true
		}
	}
	if failedPin && clear != nil {
		// A concurrent manual selection may have replaced the failed pin.
		if current := clear(selected); current != "" && current != selected {
			return nativeSelectFirstAlive(proxies, current, alive, nil)
		}
	}
	if first != nil {
		return first
	}
	return proxies[0]
}

func (u *URLTest) TryNativeAutoChoice(ctx context.Context) (C.Proxy, uint64, error) {
	if u == nil || u.selected.Load() != "" {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	members, err := u.tryCachedRouteMembers(ctx)
	if err != nil {
		return nil, 0, err
	}
	choice, err, _, known := u.cacheFor(members).TryDoContext(ctx, func() (C.Proxy, error) {
		if !u.selectionMutex.TryLock() {
			return nil, ErrRouteNativeGroupInspection
		}
		defer u.selectionMutex.Unlock()
		values, err := nativeAutoHealthSnapshot(ctx, members, u.testUrl)
		if err != nil {
			return nil, err
		}
		u.fastNode = nativeSelectFast(members, "", u.fastNode, u.tolerance, func(p C.Proxy) bool { return values[p].alive }, func(p C.Proxy) uint16 { return values[p].delay })
		return u.fastNode, nil
	})
	if err != nil || !known {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	found := false
	for _, p := range members {
		found = found || p == choice
	}
	if !found {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	state, ok := u.choiceTracker.record(choice, true)
	if !ok {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	return state.child, state.generation, nil
}

func (f *Fallback) TryNativeAutoChoice(ctx context.Context) (C.Proxy, uint64, error) {
	if f == nil || f.selected.Load() != "" {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	members, err := f.tryCachedRouteMembers(ctx)
	if err != nil {
		return nil, 0, err
	}
	values, err := nativeAutoHealthSnapshot(ctx, members, f.testUrl)
	if err != nil {
		return nil, 0, err
	}
	choice := nativeSelectFirstAlive(members, "", func(p C.Proxy) bool { return values[p].alive }, nil)
	state, ok := f.choiceTracker.record(choice, true)
	if !ok {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	return state.child, state.generation, nil
}

func (u *URLTest) NativeAutoChoiceGeneration() uint64 {
	if u == nil {
		return 0
	}
	if s := u.choiceTracker.state.Load(); s != nil {
		return s.generation
	}
	return 0
}
func (f *Fallback) NativeAutoChoiceGeneration() uint64 {
	if f == nil {
		return 0
	}
	if s := f.choiceTracker.state.Load(); s != nil {
		return s.generation
	}
	return 0
}

// TryNativeAutoChoice on Selector reads only the already warmed effective
// cache and preserves its ordered unresolved-name fallback.
func (s *Selector) TryNativeAutoChoice(ctx context.Context) (C.Proxy, uint64, error) {
	if s == nil {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	if ctx == nil || ctx.Err() != nil || !s.RouteScopedExecutionSmallInputs() {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	inspection, err := s.RouteNativeGroupInspection()
	members := inspection.EffectiveMembers
	if err != nil || len(members) == 0 {
		return nil, 0, err
	}
	choice := s.selectionFrom(members)
	if s.selected.Load() != inspection.RawSelected || ctx.Err() != nil {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	state, ok := s.choiceTracker.record(choice, true)
	if !ok {
		return nil, 0, ErrRouteNativeGroupInspection
	}
	return state.child, state.generation, nil
}

// MatchesNativeSelectorChoice verifies just the live selection version.
// The binding validator has independently inspected and joined the original
// ordered provider members and calculated their actual default in this call.
// This method cannot select, refresh, install or return a proxy.
func (s *Selector) MatchesNativeSelectorChoice(raw string, child C.Proxy, generation uint64) bool {
	if s == nil || child == nil || generation == 0 {
		return false
	}
	state := s.choiceTracker.state.Load()
	return state != nil && state.child == child && state.generation == generation && s.selected.Load() == raw
}

// Pure readers are used while Core holds its store lock. They never refresh
// Single, Touch providers, mutate a generation, or call back into Core.
func (s *Selector) ReadNativeAutoChoice(ctx context.Context) (C.Proxy, uint64, bool) {
	if s == nil {
		return nil, 0, false
	}
	state := s.choiceTracker.state.Load()
	if ctx == nil || ctx.Err() != nil || !s.RouteScopedExecutionSmallInputs() {
		return nil, 0, false
	}
	inspection, err := s.RouteNativeGroupInspection()
	members := inspection.EffectiveMembers
	if state == nil || err != nil || len(members) == 0 {
		return nil, 0, false
	}
	choice := s.selectionFrom(members)
	if state.child != choice || state != s.choiceTracker.state.Load() || s.selected.Load() != inspection.RawSelected || ctx.Err() != nil {
		return nil, 0, false
	}
	return choice, state.generation, true
}

func (u *URLTest) ReadNativeAutoChoice(ctx context.Context) (C.Proxy, uint64, bool) {
	if u == nil || u.selected.Load() != "" || ctx == nil || ctx.Err() != nil {
		return nil, 0, false
	}
	state := u.choiceTracker.state.Load()
	if state == nil {
		return nil, 0, false
	}
	return state.child, state.generation, true
}

func (f *Fallback) ReadNativeAutoChoice(ctx context.Context) (C.Proxy, uint64, bool) {
	if f == nil || f.selected.Load() != "" {
		return nil, 0, false
	}
	state := f.choiceTracker.state.Load()
	members, err := f.tryCachedRouteMembers(ctx)
	if state == nil || err != nil {
		return nil, 0, false
	}
	values, err := nativeAutoHealthSnapshot(ctx, members, f.testUrl)
	if err != nil {
		return nil, 0, false
	}
	choice := nativeSelectFirstAlive(members, "", func(p C.Proxy) bool { return values[p].alive }, nil)
	return choice, state.generation, true
}
