package ruleauthority

import (
	"sync"
	"sync/atomic"
)

// ProviderOwner is an exact process-local object identity shared by a provider
// wrapper and its inner implementation. It is not a routing permission.
type ProviderOwner struct {
	activation atomic.Uint64
	exhausted  atomic.Bool
}

// ControlWriter serializes actual resource publication with provider activation
// and retirement. It never belongs in the routing or bounded Mutate hot path.
// Callers holding it use the explicitly Locked publication entry points.
var ControlWriter sync.Mutex

func (owner *ProviderOwner) Activation() uint64 {
	if owner == nil {
		return 0
	}
	return owner.activation.Load()
}

func (owner *ProviderOwner) ActivationMatches(generation uint64) bool {
	return owner != nil && !owner.exhausted.Load() && owner.activation.Load() == generation
}

func (owner *ProviderOwner) Published(change Change) bool {
	providerPublication.RLock()
	defer providerPublication.RUnlock()
	return providerPublishedLocked(owner, change)
}

var providerPublication = struct {
	sync.RWMutex
	rules, proxies map[*ProviderOwner]struct{}
}{}

// ProviderOwnerOf never infers ownership from a provider's display name.
func ProviderOwnerOf(value any) (owner *ProviderOwner) {
	defer func() {
		if recover() != nil {
			owner = nil
		}
	}()
	if value, ok := value.(interface{ RouteAuthorityOwner() *ProviderOwner }); ok {
		return value.RouteAuthorityOwner()
	}
	return nil
}

func providerPublishedLocked(owner *ProviderOwner, change Change) bool {
	if owner == nil || owner.exhausted.Load() {
		return false
	}
	if change&Rules != 0 {
		if _, ok := providerPublication.rules[owner]; ok {
			return true
		}
	}
	if change&Proxies != 0 {
		if _, ok := providerPublication.proxies[owner]; ok {
			return true
		}
	}
	return false
}

// ReplaceProviderOwners encloses the actual table write and exact ownership
// replacement in one publication. Private mutations cannot cross activation
// without finishing before the new table becomes visible.
func ReplaceProviderOwners(change Change, owners []*ProviderOwner, apply func()) {
	ControlWriter.Lock()
	defer ControlWriter.Unlock()
	ReplaceProviderOwnersLocked(change, owners, apply)
}

// ReplaceProviderOwnersLocked requires ControlWriter. Activation generations
// change on both admission and retirement, including an exact owner reused later.
func ReplaceProviderOwnersLocked(change Change, owners []*ProviderOwner, apply func(), afterActivation ...func()) {
	providerPublication.Lock()
	defer providerPublication.Unlock()
	end := Begin(change)
	defer end()
	set := make(map[*ProviderOwner]struct{}, len(owners))
	for _, owner := range owners {
		if owner != nil {
			set[owner] = struct{}{}
		}
	}
	apply()
	if change&Rules != 0 {
		advanceProviderActivations(providerPublication.rules, set)
		providerPublication.rules = set
	}
	if change&Proxies != 0 {
		advanceProviderActivations(providerPublication.proxies, set)
		providerPublication.proxies = set
	}
	// Optional actual-table participants see the final activation while the same
	// clock/write gate is still retained. Only bounded memory work belongs here;
	// callbacks must not reacquire publication gates or perform native I/O/Close.
	for _, finalize := range afterActivation {
		if finalize != nil {
			finalize()
		}
	}
}

func advanceProviderActivations(old, next map[*ProviderOwner]struct{}) {
	for owner := range old {
		if _, exists := next[owner]; !exists {
			advanceProviderActivation(owner)
		}
	}
	for owner := range next {
		if _, exists := old[owner]; !exists {
			advanceProviderActivation(owner)
		}
	}
}

func advanceProviderActivation(owner *ProviderOwner) {
	value := owner.activation.Load()
	if value >= ^uint64(0)-1 {
		owner.exhausted.Store(true)
		owner.activation.Store(^uint64(0))
		return
	}
	owner.activation.Store(value + 1)
}

// Mutate protects private writes too. Only a currently installed exact owner
// advances the process clock; the caller's update is bounded memory work only.
func (owner *ProviderOwner) Mutate(change Change, apply func()) bool {
	providerPublication.RLock()
	defer providerPublication.RUnlock()
	published := providerPublishedLocked(owner, change)
	if published {
		end := Begin(change)
		defer end()
	}
	apply()
	return published
}

// WithPublished protects a delayed control-plane effect against table-owner
// retirement. It cannot authorize dials and must never wrap a Close/HTTP wait.
func (owner *ProviderOwner) WithPublished(change Change, apply func()) bool {
	ControlWriter.Lock()
	defer ControlWriter.Unlock()
	providerPublication.RLock()
	defer providerPublication.RUnlock()
	if !providerPublishedLocked(owner, change) {
		return false
	}
	apply()
	return true
}

// WithPublishedLocked requires ControlWriter and permits control-plane I/O.
// No providerPublication lock is held during that work; activation cannot change
// while the caller retains ControlWriter. Mutate remains bounded memory work.
func (owner *ProviderOwner) WithPublishedLocked(change Change, apply func()) bool {
	providerPublication.RLock()
	published := providerPublishedLocked(owner, change)
	providerPublication.RUnlock()
	if !published {
		return false
	}
	apply()
	return true
}
