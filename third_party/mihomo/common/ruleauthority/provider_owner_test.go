package ruleauthority

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// These unit facets model an installed table and wrapper promotion only. They
// are not a Mihomo provider, Android runtime, callback, socket, or disk proof.
type unitProviderFacet struct {
	owner ProviderOwner
	name  string
}

func (p *unitProviderFacet) RouteAuthorityOwner() *ProviderOwner { return &p.owner }

type unitProviderWrapper struct{ *unitProviderFacet }

type unitPanicOwner struct{}

func (unitPanicOwner) RouteAuthorityOwner() *ProviderOwner { panic("unit getter panic") }

func providerOwnerUnitIsolation(t *testing.T) {
	t.Helper()
	// Package tests are serial. Use the real process Clock and its unmodified
	// Current/Read implementations; do not reset or resurrect a captured clock.
	ReplaceProviderOwners(Configuration, nil, func() {})
	t.Cleanup(func() { ReplaceProviderOwners(Configuration, nil, func() {}) })
}

func waitProviderOwnerUnitSignal(t *testing.T, signal <-chan struct{}, label string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(2 * time.Second):
		t.Fatal("bounded provider owner unit wait", label)
	}
}

func TestProviderOwnerCanonicalWrapperIdentityAndPrivateMutation(t *testing.T) {
	providerOwnerUnitIsolation(t)
	inner := &unitProviderFacet{name: "same-name"}
	wrapper := &unitProviderWrapper{inner}
	other := &unitProviderFacet{name: "same-name"}
	if ProviderOwnerOf(inner) != ProviderOwnerOf(wrapper) || ProviderOwnerOf(inner) == ProviderOwnerOf(other) {
		t.Fatal("wrapper/inner lost canonical identity or borrowed a same-name owner")
	}
	if ProviderOwnerOf(nil) != nil || ProviderOwnerOf(struct{}{}) != nil || ProviderOwnerOf(unitPanicOwner{}) != nil {
		t.Fatal("absent/panicking owner getter invented publication identity")
	}
	before := Read()
	var writes atomic.Int32
	if inner.owner.Mutate(Rules, func() { writes.Add(1) }) || writes.Load() != 1 || !Current(before) {
		t.Fatal("private candidate mutation published or skipped its private write")
	}
	if inner.owner.WithPublished(Rules, func() { writes.Add(100) }) || writes.Load() != 1 || !Current(before) {
		t.Fatal("private candidate acquired a delayed live effect")
	}
}

func TestProviderOwnerPrivateMutationCannotCrossActivation(t *testing.T) {
	providerOwnerUnitIsolation(t)
	owner := &ProviderOwner{}
	var left, right atomic.Int32
	var table atomic.Pointer[ProviderOwner]
	entered, release, privateDone, activated := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		waitProviderOwnerUnitSignal(t, privateDone, "private cleanup")
		waitProviderOwnerUnitSignal(t, activated, "activation cleanup")
	})
	before := Read()
	var wasPublished atomic.Bool
	go func() {
		wasPublished.Store(owner.Mutate(Rules, func() {
			left.Store(1)
			close(entered)
			<-release
			right.Store(1)
		}))
		close(privateDone)
	}()
	waitProviderOwnerUnitSignal(t, entered, "private mutation admission")
	if providerPublication.TryLock() {
		providerPublication.Unlock()
		t.Error("private mutation did not retain the real activation gate")
	}
	go func() {
		ReplaceProviderOwners(Rules, []*ProviderOwner{owner}, func() {
			if left.Load() != 1 || right.Load() != 1 {
				t.Error("table activation observed a half-complete private write")
			}
			if Read().Source() != (Source{}) || Current(before) {
				t.Error("actual activation became stable before table publication completed")
			}
			table.Store(owner)
		})
		close(activated)
	}()
	if table.Load() != nil || !Current(before) {
		t.Error("blocked activation changed the table or private candidate changed source")
	}
	releaseOnce.Do(func() { close(release) })
	waitProviderOwnerUnitSignal(t, privateDone, "private mutation completion")
	waitProviderOwnerUnitSignal(t, activated, "table activation completion")
	if wasPublished.Load() || table.Load() != owner || Current(before) || !Current(Read()) {
		t.Fatal("private-to-live ordering or real process publication fence was incorrect")
	}
}

func TestProviderOwnerMutationAfterTableActivationIsLive(t *testing.T) {
	providerOwnerUnitIsolation(t)
	owner := &ProviderOwner{}
	var table atomic.Pointer[ProviderOwner]
	written, release, activated, mutated := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		waitProviderOwnerUnitSignal(t, activated, "activation cleanup")
		waitProviderOwnerUnitSignal(t, mutated, "mutation cleanup")
	})
	before := Read()
	go func() {
		ReplaceProviderOwners(Rules, []*ProviderOwner{owner}, func() {
			table.Store(owner)
			close(written)
			<-release
		})
		close(activated)
	}()
	waitProviderOwnerUnitSignal(t, written, "table write inside activation")
	if providerPublication.TryRLock() {
		providerPublication.RUnlock()
		t.Error("activation did not retain its gate across the visible table write")
	}
	if Current(before) || Read().Source() != (Source{}) {
		t.Error("partially activated table retained or issued a stable source")
	}
	var wasPublished atomic.Bool
	go func() {
		wasPublished.Store(owner.Mutate(Rules, func() {
			if table.Load() != owner || Read().Source() != (Source{}) {
				t.Error("post-activation mutation ran without the installed owner/live fence")
			}
		}))
		close(mutated)
	}()
	releaseOnce.Do(func() { close(release) })
	waitProviderOwnerUnitSignal(t, activated, "activation completion")
	waitProviderOwnerUnitSignal(t, mutated, "post-activation live mutation")
	if !wasPublished.Load() || Current(before) || !Current(Read()) {
		t.Fatal("mutation crossing the completed activation was misclassified private")
	}
}

func TestProviderOwnerLiveRetirementReuseDomainsAndABA(t *testing.T) {
	providerOwnerUnitIsolation(t)
	a, b, proxy := &ProviderOwner{}, &ProviderOwner{}, &ProviderOwner{}
	var table atomic.Pointer[ProviderOwner]
	ReplaceProviderOwners(Rules, []*ProviderOwner{a, a}, func() { table.Store(a) })
	ReplaceProviderOwners(Proxies, []*ProviderOwner{proxy}, func() {})
	original := Read()
	if a.Mutate(Proxies, func() {}) || !Current(original) {
		t.Fatal("a rule-only owner borrowed an unrelated proxy-table registration")
	}
	if !a.Mutate(Rules, func() {
		if Current(original) || Read().Source() != (Source{}) {
			t.Error("live member write preceded the actual unstable clock publication")
		}
	}) || Current(original) || !Current(Read()) || Read().Source().ProxyRevision != original.Source().ProxyRevision {
		t.Fatal("live rule update failed to retire old source or changed proxy revision")
	}
	// Reusing/aliasing the exact owner leaves it installed; a real equivalent
	// table publication still retires the earlier token, as the Clock requires.
	priorReuse := Read()
	ReplaceProviderOwners(Rules, []*ProviderOwner{a, a}, func() { table.Store(a) })
	if Current(priorReuse) || !a.WithPublished(Rules, func() {}) || !proxy.WithPublished(Proxies, func() {}) {
		t.Fatal("reused owner lost activation or rule swap altered proxy ownership")
	}
	beforeB := Read()
	ReplaceProviderOwners(Rules, []*ProviderOwner{b}, func() { table.Store(b) })
	afterB := Read()
	if a.Mutate(Rules, func() {}) || a.WithPublished(Rules, func() {}) || !Current(afterB) || Current(beforeB) {
		t.Fatal("retired owner's private write/effect changed the new live source")
	}
	ReplaceProviderOwners(Rules, []*ProviderOwner{a}, func() { table.Store(a) })
	if table.Load() != a || Current(original) || Current(priorReuse) || Current(beforeB) || Current(afterB) || !Current(Read()) || !a.WithPublished(Rules, func() {}) {
		t.Fatal("A-B-A provider-table replacement revived a historical token")
	}
}

func TestProviderOwnerPublishedEffectExcludesRetirementAndLateSameName(t *testing.T) {
	providerOwnerUnitIsolation(t)
	a, b := &unitProviderFacet{name: "same-name"}, &unitProviderFacet{name: "same-name"}
	var table atomic.Pointer[unitProviderFacet]
	ReplaceProviderOwners(Rules, []*ProviderOwner{&a.owner}, func() { table.Store(a) })
	before := Read()
	entered, release, effectDone, retired := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		waitProviderOwnerUnitSignal(t, effectDone, "effect cleanup")
		waitProviderOwnerUnitSignal(t, retired, "retirement cleanup")
	})
	var effects atomic.Int32
	go func() {
		if !a.owner.WithPublished(Rules, func() {
			close(entered)
			<-release
			if table.Load() != a {
				t.Error("installed owner retired midway through its protected effect")
			}
			effects.Add(1)
		}) {
			t.Error("actually installed owner was denied its effect")
		}
		close(effectDone)
	}()
	waitProviderOwnerUnitSignal(t, entered, "published effect admission")
	if providerPublication.TryLock() {
		providerPublication.Unlock()
		t.Error("published effect did not retain its actual retirement gate")
	}
	go func() {
		ReplaceProviderOwners(Rules, []*ProviderOwner{&b.owner}, func() {
			if effects.Load() != 1 {
				t.Error("owner retirement crossed a protected active effect")
			}
			table.Store(b)
		})
		close(retired)
	}()
	if !Current(before) || table.Load() != a {
		t.Error("effect itself issued a source or waiting retirement partially published")
	}
	releaseOnce.Do(func() { close(release) })
	waitProviderOwnerUnitSignal(t, effectDone, "published effect completion")
	waitProviderOwnerUnitSignal(t, retired, "owner retirement completion")
	current := Read()
	if a.owner.WithPublished(Rules, func() { effects.Add(100) }) || effects.Load() != 1 || !Current(current) || Current(before) {
		t.Fatal("old same-name late effect mutated the new owner's state")
	}
	if !b.owner.WithPublished(Rules, func() { effects.Add(1) }) || effects.Load() != 2 || !Current(current) {
		t.Fatal("new exact owner was denied or effect invented structural source")
	}
}
