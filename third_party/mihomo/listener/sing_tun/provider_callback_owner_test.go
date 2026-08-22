package sing_tun

import (
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	LC "github.com/metacubex/mihomo/listener/config"

	"go4.org/netipx"
)

// Actual Listener methods consume these unit provider/table/redirect facets.
// No native provider publication, kernel routing, TUN, socket, or device is
// asserted by these controls. Source Read/Current are never substituted.
type callbackProviderFacet struct {
	owner         ruleauthority.ProviderOwner
	name          string
	strategy      callbackStrategyFacet
	strategyReads atomic.Int32
}

func (p *callbackProviderFacet) RouteAuthorityOwner() *ruleauthority.ProviderOwner { return &p.owner }
func (p *callbackProviderFacet) Name() string                                      { return p.name }
func (*callbackProviderFacet) VehicleType() P.VehicleType                          { return P.Inline }
func (*callbackProviderFacet) Type() P.ProviderType                                { return P.Rule }
func (*callbackProviderFacet) Initial() error                                      { return nil }
func (*callbackProviderFacet) Update() error                                       { return nil }
func (*callbackProviderFacet) Behavior() P.RuleBehavior                            { return P.IPCIDR }
func (*callbackProviderFacet) Count() int                                          { return 1 }
func (*callbackProviderFacet) Match(*C.Metadata, C.RuleMatchHelper) bool           { return false }
func (p *callbackProviderFacet) Strategy() any {
	p.strategyReads.Add(1)
	return &p.strategy
}

type callbackProviderWrapper struct{ *callbackProviderFacet }

type callbackStrategyFacet struct{ set *netipx.IPSet }

func (s *callbackStrategyFacet) ToIpCidr() *netipx.IPSet { return s.set }

type callbackRedirectFacet struct {
	updates, closes atomic.Int32
	closed          atomic.Bool
	onUpdate        func()
	onClose         func()
}

func (*callbackRedirectFacet) Start() error { return nil }
func (r *callbackRedirectFacet) Close() error {
	if r.onClose != nil {
		r.onClose()
	}
	r.closed.Store(true)
	r.closes.Add(1)
	return nil
}
func (r *callbackRedirectFacet) UpdateRouteAddressSet() {
	r.updates.Add(1)
	if r.onUpdate != nil {
		r.onUpdate()
	}
}

func newCallbackProviderFacet(t *testing.T, prefix string) *callbackProviderFacet {
	t.Helper()
	var builder netipx.IPSetBuilder
	builder.AddPrefix(netip.MustParsePrefix(prefix))
	set, err := builder.IPSet()
	if err != nil {
		t.Fatal(err)
	}
	return &callbackProviderFacet{name: "same-rule-set", strategy: callbackStrategyFacet{set: set}}
}

func newCallbackListenerFacet(t *testing.T) (*Listener, *callbackRedirectFacet) {
	t.Helper()
	// This is explicitly a unit table facet, not tunnel.UpdateRules evidence.
	ruleauthority.ReplaceProviderOwners(ruleauthority.Rules, nil, func() {})
	t.Cleanup(func() { ruleauthority.ReplaceProviderOwners(ruleauthority.Rules, nil, func() {}) })
	redirect := &callbackRedirectFacet{}
	l := &Listener{startupGate: NewStartupDispatchGate(),
		options:         LC.Tun{RouteAddressSet: []string{"same-rule-set"}},
		routeAddressMap: map[string]*netipx.IPSet{}, routeExcludeAddressMap: map[string]*netipx.IPSet{},
		autoRedirect: redirect}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error("unit Listener cleanup", err)
		}
	})
	return l, redirect
}

func TestProviderCallbackActualListenerRejectsPrivateAndRetiredSameName(t *testing.T) {
	l, redirect := newCallbackListenerFacet(t)
	a := newCallbackProviderFacet(t, "192.0.2.0/24")
	b := newCallbackProviderFacet(t, "198.51.100.0/24")
	private := newCallbackProviderFacet(t, "203.0.113.0/24")
	wrapper := &callbackProviderWrapper{a}
	if ruleauthority.ProviderOwnerOf(wrapper) != ruleauthority.ProviderOwnerOf(a) {
		t.Fatal("promoted wrapper/inner identity was not canonical")
	}
	before := ruleauthority.Read()
	l.ruleUpdateCallback(private)
	if private.strategyReads.Load() != 0 || redirect.updates.Load() != 0 || len(l.routeAddressMap) != 0 || !ruleauthority.Current(before) {
		t.Fatal("private same-name callback changed actual Listener state or source")
	}
	var table atomic.Pointer[callbackProviderFacet]
	ruleauthority.ReplaceProviderOwners(ruleauthority.Rules, []*ruleauthority.ProviderOwner{&a.owner}, func() { table.Store(a) })
	activeA := ruleauthority.Read()
	l.ruleUpdateCallback(wrapper)
	if table.Load() != a || a.strategyReads.Load() != 1 || redirect.updates.Load() != 1 || !l.routeAddressMap[a.name].Contains(netip.MustParseAddr("192.0.2.10")) || !ruleauthority.Current(activeA) {
		t.Fatal("actual Listener denied canonical installed wrapper callback")
	}
	ruleauthority.ReplaceProviderOwners(ruleauthority.Rules, []*ruleauthority.ProviderOwner{&b.owner}, func() { table.Store(b) })
	activeB := ruleauthority.Read()
	l.ruleUpdateCallback(a)       // Delayed old event after same-name replacement.
	l.ruleUpdateCallback(private) // Unpublished third same-name identity.
	if a.strategyReads.Load() != 1 || private.strategyReads.Load() != 0 || redirect.updates.Load() != 1 || !l.routeAddressMap[a.name].Contains(netip.MustParseAddr("192.0.2.10")) || !ruleauthority.Current(activeB) || ruleauthority.Current(activeA) {
		t.Fatal("old/private same-name late callback borrowed replacement ownership")
	}
	l.ruleUpdateCallback(b)
	if b.strategyReads.Load() != 1 || redirect.updates.Load() != 2 || !l.routeAddressMap[b.name].Contains(netip.MustParseAddr("198.51.100.10")) || l.routeAddressMap[b.name].Contains(netip.MustParseAddr("192.0.2.10")) || !ruleauthority.Current(activeB) {
		t.Fatal("new exact owner's actual Listener callback was incorrect")
	}
}

func TestProviderCallbackListenerCloseDrainsAdmittedEffect(t *testing.T) {
	l, redirect := newCallbackListenerFacet(t)
	provider := newCallbackProviderFacet(t, "192.0.2.0/24")
	ruleauthority.ReplaceProviderOwners(ruleauthority.Rules, []*ruleauthority.ProviderOwner{&provider.owner}, func() {})
	entered, release, callbackDone, closeAttempted, closeDone := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	var inEffect atomic.Bool
	order := make(chan string, 3)
	redirect.onUpdate = func() {
		inEffect.Store(true)
		order <- "effect-enter"
		close(entered)
		<-release
		if redirect.closed.Load() {
			t.Error("platform facet was closed midway through an admitted Listener effect")
		}
		inEffect.Store(false)
		order <- "effect-complete"
	}
	redirect.onClose = func() {
		if inEffect.Load() || !l.closed.Load() {
			t.Error("actual Listener resource close preceded effect drain/closed state")
		}
		if l.ruleUpdateMutex.TryLock() {
			l.ruleUpdateMutex.Unlock()
		} else {
			t.Error("actual Listener held its effect mutex while closing resources")
		}
		order <- "resource-close"
	}
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		<-callbackDone
		<-closeDone
	})
	go func() { l.ruleUpdateCallback(provider); close(callbackDone) }()
	<-entered
	if l.ruleUpdateMutex.TryLock() {
		l.ruleUpdateMutex.Unlock()
		t.Error("actual route effect did not hold the Listener lifecycle mutex")
	}
	go func() {
		close(closeAttempted)
		if err := l.Close(); err != nil {
			t.Error("actual Listener Close", err)
		}
		close(closeDone)
	}()
	<-closeAttempted
	releaseOnce.Do(func() { close(release) })
	<-callbackDone
	<-closeDone
	if got := []string{<-order, <-order, <-order}; got[0] != "effect-enter" || got[1] != "effect-complete" || got[2] != "resource-close" || redirect.updates.Load() != 1 || redirect.closes.Load() != 1 || !l.closed.Load() {
		t.Fatal("actual effect/Close linearization order", got, redirect.updates.Load(), redirect.closes.Load())
	}
	mapBefore := l.routeAddressMap[provider.name]
	l.ruleUpdateCallback(provider)
	if redirect.updates.Load() != 1 || provider.strategyReads.Load() != 1 || l.routeAddressMap[provider.name] != mapBefore {
		t.Fatal("callback after Close changed Listener map/effect")
	}
}

func TestProviderCallbackClosedListenerInnerLockRejectsQueuedEffect(t *testing.T) {
	l, redirect := newCallbackListenerFacet(t)
	provider := newCallbackProviderFacet(t, "203.0.113.0/24")
	ruleauthority.ReplaceProviderOwners(ruleauthority.Rules, []*ruleauthority.ProviderOwner{&provider.owner}, func() {})
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	before := ruleauthority.Read()
	// Directly exercise the real locked helper that an event can reach after
	// passing an earlier outer atomic check. No synthetic Current is supplied.
	l.updateRule(provider, false, true)
	l.ruleUpdateCallback(provider)
	if provider.strategyReads.Load() != 0 || redirect.updates.Load() != 0 || redirect.closes.Load() != 1 || len(l.routeAddressMap) != 0 || len(l.routeExcludeAddressMap) != 0 || !ruleauthority.Current(before) {
		t.Fatal("locked closed fence permitted map/effect after resource retirement")
	}
}
