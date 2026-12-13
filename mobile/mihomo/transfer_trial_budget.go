package mihomo

import (
	"errors"
	"sync"

	"github.com/seanbao/netpilot/internal/routing"
)

const maxNativeTransferTrialBudgets = 256

// Accessed on the native operations lane. Clearing/rebinding a textual owner
// within the same runtime cannot replenish a previously issued trial. A new
// runtime has a new catalog publication and must receive new Core authority.
var nativeTransferTrialOwners struct {
	runtime    string
	registries map[string]*nativeTransferTrialRegistry
}

func transferTrialRegistryForOwner(owner *routeAuthorityOwner) *nativeTransferTrialRegistry {
	if nativeTransferTrialOwners.runtime != owner.RuntimeToken {
		nativeTransferTrialOwners.runtime = owner.RuntimeToken
		nativeTransferTrialOwners.registries = make(map[string]*nativeTransferTrialRegistry)
	}
	key := owner.OwnerEpoch + "\x00" + owner.ArtifactSHA256
	if registry := nativeTransferTrialOwners.registries[key]; registry != nil {
		return registry
	}
	if len(nativeTransferTrialOwners.registries) >= 64 {
		return nil
	}
	registry := &nativeTransferTrialRegistry{}
	nativeTransferTrialOwners.registries[key] = registry
	return registry
}

// This registry belongs to the native owner, not to a replaceable snapshot.
// Expired active reservations retain their Close callback; existing streams
// are never interrupted to reclaim budget. Wall-clock regression fails closed.
type nativeTransferTrialRegistry struct {
	guards        map[string]*nativeTransferPathFence
	mu            sync.Mutex
	clock         int64
	entries       map[string]*nativeTransferTrialBudget
	scopedEntries map[string]*scopedEnhancementTransferTrialBudget
}

type nativeTransferTrialBudget struct {
	registry     *nativeTransferTrialRegistry
	trial        routing.RouteTransferTrial
	used, active uint32
	retired      bool
}

// Catalog and scoped trials share one owner limit. Either allocation path
// must reclaim expired slots even when the other stops publishing plans.
// A spent, closed account is still evidence for its own target until that
// exploration ends. A live dial or an outstanding socket always keeps its slot.
func (r *nativeTransferTrialRegistry) makeTrialRoomLocked(now int64) bool {
	for id, entry := range r.entries {
		if entry.active == 0 && now >= entry.trial.ValidUntilUnixMS {
			delete(r.entries, id)
		}
	}
	var oldest *scopedEnhancementTransferTrialBudget
	var oldestKey string
	for key, budget := range r.scopedEntries {
		m := budget.metadata
		if budget.active != 0 || now < m.ValidUntilUnixMS {
			continue
		}
		if budget.used == 0 || budget.retired || now >= m.ExplorationUntilUnixMS {
			delete(r.scopedEntries, key)
			continue
		}
		if oldest == nil || m.ExplorationUntilUnixMS < oldest.metadata.ExplorationUntilUnixMS ||
			m.ExplorationUntilUnixMS == oldest.metadata.ExplorationUntilUnixMS && key < oldestKey {
			oldest, oldestKey = budget, key
		}
	}
	if len(r.scopedEntries)+len(r.entries) < maxNativeTransferTrialBudgets {
		return true
	}
	if oldest != nil && len(r.scopedEntries)+len(r.entries) == maxNativeTransferTrialBudgets {
		delete(r.scopedEntries, oldestKey)
		return true
	}
	return false
}

func (r *nativeTransferTrialRegistry) register(trial routing.RouteTransferTrial, now int64) (*nativeTransferTrialBudget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if now < r.clock {
		return nil, nil
	}
	r.clock = now
	if now < trial.IssuedAtUnixMS || now >= trial.ValidUntilUnixMS {
		return nil, nil
	}
	if r.entries == nil {
		r.entries = make(map[string]*nativeTransferTrialBudget)
	}
	if old := r.entries[trial.IdentitySHA256]; old != nil {
		if old.trial != trial {
			return nil, errors.New("conflicting transfer trial identity")
		}
		return old, nil
	}
	if !r.makeTrialRoomLocked(now) {
		return nil, nil
	}
	budget := &nativeTransferTrialBudget{registry: r, trial: trial}
	r.entries[trial.IdentitySHA256] = budget
	return budget, nil
}

func (b *nativeTransferTrialBudget) reserve(now int64) (func(), bool) {
	r := b.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	if now < r.clock {
		return nil, false
	}
	r.clock = now
	if b.retired || now < b.trial.IssuedAtUnixMS || now >= b.trial.ValidUntilUnixMS ||
		r.entries[b.trial.IdentitySHA256] != b || b.used >= b.trial.MaxNewConnections || b.active >= b.trial.MaxConcurrentConnections {
		return nil, false
	}
	b.used++
	b.active++
	var once sync.Once
	return func() { once.Do(func() { r.mu.Lock(); b.active--; r.mu.Unlock() }) }, true
}

// A failed exploratory dial must not spend the remaining allowance on more
// user flows. Keep the tombstone in the owner's registry through expiry so
// publishing the same Core plan cannot revive it. Existing streams keep their
// independent Close/release ownership and are never interrupted here.
func (b *nativeTransferTrialBudget) retire() {
	b.registry.mu.Lock()
	defer b.registry.mu.Unlock()
	b.retired = true
}
