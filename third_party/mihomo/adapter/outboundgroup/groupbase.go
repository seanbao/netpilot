package outboundgroup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel/statistic"

	"github.com/dlclark/regexp2"
	"golang.org/x/exp/slices"
)

// The private tunnel actor identifies its own speculative metadata/context.
// Group choice and traversal guards still run; a race loser must never touch
// provider health or trigger first-write/failure accounting.
func scopedTLSHelloAttempt(ctx context.Context, m *C.Metadata) bool {
	if m == nil || m.RouteScopedExecution == nil {
		return false
	}
	actor, ok := m.RouteScopedExecution.(interface {
		IsScopedTLSHelloAttempt(context.Context, *C.Metadata) bool
	})
	return ok && actor.IsScopedTLSHelloAttempt(ctx, m)
}

type GroupBase struct {
	*outbound.Base
	hidden             bool
	icon               string
	filterRegs         []*regexp2.Regexp
	excludeFilterRegs  []*regexp2.Regexp
	excludeTypeArray   []string
	providers          []P.ProxyProvider
	failedTestMux      sync.Mutex
	failedTimes        int
	failedTime         time.Time
	lastDNSCheck       time.Time
	failedTesting      bool
	testTimeout        int
	maxFailedTimes     int
	emptyFallback      C.Proxy
	routeFilter        string
	routeExcludeFilter string
	routeExcludeType   string
	routeInterval      int
	routeLazy          bool

	routeSettingsDigest atomic.Pointer[routeSettingsDigest]

	// for GetProxies
	getProxiesMutex  sync.RWMutex
	providerVersions []uint32
	providerProxies  []C.Proxy
}

type GroupBaseOption struct {
	Name           string
	Type           C.AdapterType
	Hidden         bool
	Icon           string
	Filter         string
	ExcludeFilter  string
	ExcludeType    string
	TestTimeout    int
	MaxFailedTimes int
	EmptyFallback  C.Proxy
	Providers      []P.ProxyProvider
	Interval       int
	Lazy           bool
}

func NewGroupBase(opt GroupBaseOption) *GroupBase {
	var excludeTypeArray []string
	if opt.ExcludeType != "" {
		excludeTypeArray = strings.Split(opt.ExcludeType, "|")
	}

	var excludeFilterRegs []*regexp2.Regexp
	if opt.ExcludeFilter != "" {
		for _, excludeFilter := range strings.Split(opt.ExcludeFilter, "`") {
			excludeFilterReg := regexp2.MustCompile(excludeFilter, regexp2.None)
			excludeFilterRegs = append(excludeFilterRegs, excludeFilterReg)
		}
	}

	var filterRegs []*regexp2.Regexp
	if opt.Filter != "" {
		for _, filter := range strings.Split(opt.Filter, "`") {
			filterReg := regexp2.MustCompile(filter, regexp2.None)
			filterRegs = append(filterRegs, filterReg)
		}
	}

	gb := &GroupBase{
		Base:               outbound.NewBase(outbound.BaseOption{Name: opt.Name, Type: opt.Type}),
		hidden:             opt.Hidden,
		icon:               opt.Icon,
		filterRegs:         filterRegs,
		excludeFilterRegs:  excludeFilterRegs,
		excludeTypeArray:   excludeTypeArray,
		providers:          opt.Providers,
		testTimeout:        opt.TestTimeout,
		maxFailedTimes:     opt.MaxFailedTimes,
		emptyFallback:      opt.EmptyFallback,
		routeFilter:        opt.Filter,
		routeExcludeFilter: opt.ExcludeFilter,
		routeExcludeType:   opt.ExcludeType,
		routeInterval:      opt.Interval,
		routeLazy:          opt.Lazy,
	}

	if gb.testTimeout == 0 {
		gb.testTimeout = 5000
	}
	if gb.maxFailedTimes == 0 {
		gb.maxFailedTimes = 5
	}

	return gb
}

func (gb *GroupBase) Hidden() bool {
	return gb.hidden
}

func (gb *GroupBase) Icon() string {
	return gb.icon
}

func (gb *GroupBase) EmptyFallback() C.Proxy {
	return gb.emptyFallback
}

func (gb *GroupBase) Touch() {
	for _, pd := range gb.providers {
		pd.Touch()
	}
}

func (gb *GroupBase) GetProxies(touch bool) []C.Proxy {
	providerVersions := make([]uint32, len(gb.providers))
	for i, pd := range gb.providers {
		if touch { // touch first
			pd.Touch()
		}
		providerVersions[i] = pd.Version()
	}

	// Published slices are immutable. Cached reads, including ordinary
	// traffic, must not exclude concurrent scoped authority checks.
	gb.getProxiesMutex.RLock()
	cached := gb.providerProxies
	hit := len(cached) != 0 && slices.Equal(providerVersions, gb.providerVersions)
	gb.getProxiesMutex.RUnlock()
	if hit {
		return cached
	}

	gb.getProxiesMutex.Lock()
	defer gb.getProxiesMutex.Unlock()

	// A concurrent refresh may have won while we acquired publication.
	for i, pd := range gb.providers {
		providerVersions[i] = pd.Version()
	}
	if len(gb.providerProxies) != 0 && slices.Equal(providerVersions, gb.providerVersions) {
		return gb.providerProxies
	}

	proxies, _ := gb.filteredRouteMembers(len(gb.providers), func(i int) P.VehicleType {
		return gb.providers[i].VehicleType()
	}, func(i int) []C.Proxy { return gb.providers[i].Proxies() }, false, nil)
	if len(proxies) == 0 {
		return []C.Proxy{gb.EmptyFallback()}
	}

	// only cache when proxies not empty
	gb.providerVersions = providerVersions
	gb.providerProxies = proxies
	return proxies
}

// Filtering is shared with pure control-path inspection. The ordinary caller
// retains its existing provider reads, ignored regex errors, order and cache;
// inspection supplies frozen member copies and fails closed on regex errors.
func (gb *GroupBase) filteredRouteMembers(providerCount int, vehicle func(int) P.VehicleType, members func(int) []C.Proxy, strict bool, identity func(C.Proxy) (string, C.AdapterType, error)) ([]C.Proxy, error) {
	if strict && identity == nil {
		return nil, ErrRouteNativeGroupInspection
	}
	nameOf := func(p C.Proxy) (string, error) {
		if strict {
			name, _, err := identity(p)
			return name, err
		}
		return p.Name(), nil
	}
	kindOf := func(p C.Proxy) (C.AdapterType, error) {
		if strict {
			_, kind, err := identity(p)
			return kind, err
		}
		return p.Type(), nil
	}
	var deadline time.Time
	if strict {
		deadline = time.Now().Add(time.Second)
	}
	matchFilter := func(reg *regexp2.Regexp, name string) (bool, error) {
		if strict && time.Now().After(deadline) {
			return false, ErrRouteNativeGroupInspection
		}
		return reg.MatchString(name)
	}
	var proxies []C.Proxy
	if len(gb.filterRegs) == 0 {
		for i := 0; i < providerCount; i++ {
			proxies = append(proxies, members(i)...)
		}
	} else {
		for i := 0; i < providerCount; i++ {
			if vehicle(i) == P.Compatible { // compatible provider unneeded filter
				proxies = append(proxies, members(i)...)
				continue
			}

			var newProxies []C.Proxy
			proxiesSet := map[string]struct{}{}
			for _, filterReg := range gb.filterRegs {
				for _, p := range members(i) {
					name, err := nameOf(p)
					if err != nil {
						return nil, err
					}
					mat, err := matchFilter(filterReg, name)
					if strict && err != nil {
						return nil, err
					}
					if mat {
						if _, ok := proxiesSet[name]; !ok {
							proxiesSet[name] = struct{}{}
							newProxies = append(newProxies, p)
						}
					}
				}
			}
			proxies = append(proxies, newProxies...)
		}
	}

	// Multiple filers means that proxies are sorted in the order in which the filers appear.
	// Although the filter has been performed once in the previous process,
	// when there are multiple providers, the array needs to be reordered as a whole.
	if providerCount > 1 && len(gb.filterRegs) > 1 {
		var newProxies []C.Proxy
		proxiesSet := map[string]struct{}{}
		for _, filterReg := range gb.filterRegs {
			for _, p := range proxies {
				name, err := nameOf(p)
				if err != nil {
					return nil, err
				}
				mat, err := matchFilter(filterReg, name)
				if strict && err != nil {
					return nil, err
				}
				if mat {
					if _, ok := proxiesSet[name]; !ok {
						proxiesSet[name] = struct{}{}
						newProxies = append(newProxies, p)
					}
				}
			}
		}
		for _, p := range proxies { // add not matched proxies at the end
			name, err := nameOf(p)
			if err != nil {
				return nil, err
			}
			if _, ok := proxiesSet[name]; !ok {
				proxiesSet[name] = struct{}{}
				newProxies = append(newProxies, p)
			}
		}
		proxies = newProxies
	}

	if len(gb.excludeFilterRegs) > 0 {
		var newProxies []C.Proxy
	LOOP1:
		for _, p := range proxies {
			name, err := nameOf(p)
			if err != nil {
				return nil, err
			}
			for _, excludeFilterReg := range gb.excludeFilterRegs {
				mat, err := matchFilter(excludeFilterReg, name)
				if strict && err != nil {
					return nil, err
				}
				if mat {
					continue LOOP1
				}
			}
			newProxies = append(newProxies, p)
		}
		proxies = newProxies
	}

	if gb.excludeTypeArray != nil {
		var newProxies []C.Proxy
	LOOP2:
		for _, p := range proxies {
			kind, err := kindOf(p)
			if err != nil {
				return nil, err
			}
			mType := kind.String()
			for _, excludeType := range gb.excludeTypeArray {
				if strings.EqualFold(mType, excludeType) {
					continue LOOP2
				}
			}
			newProxies = append(newProxies, p)
		}
		proxies = newProxies
	}

	return proxies, nil
}

func (gb *GroupBase) URLTest(ctx context.Context, url string, expectedStatus utils.IntRanges[uint16]) (map[string]uint16, error) {
	return urlTestMembers(ctx, url, expectedStatus, gb.GetProxies(false))
}

func urlTestMembers(ctx context.Context, url string, expectedStatus utils.IntRanges[uint16], proxies []C.Proxy) (map[string]uint16, error) {
	var wg sync.WaitGroup
	var lock sync.Mutex
	mp := map[string]uint16{}
	for _, proxy := range proxies {
		proxy := proxy
		wg.Add(1)
		go func() {
			delay, err := proxy.URLTest(ctx, url, expectedStatus)
			if err == nil {
				lock.Lock()
				mp[proxy.Name()] = delay
				lock.Unlock()
			}

			wg.Done()
		}()
	}
	wg.Wait()

	if len(mp) == 0 {
		return mp, fmt.Errorf("get delay: all proxies timeout")
	} else {
		return mp, nil
	}
}

func (gb *GroupBase) onDialFailed(adapterType C.AdapterType, err error, fn func()) {
	if adapterType == C.Direct || adapterType == C.Compatible || adapterType == C.Reject || adapterType == C.Pass || adapterType == C.RejectDrop {
		return
	}

	if err == nil || errors.Is(err, C.ErrNotSupport) || errors.Is(err, C.ErrTransferPathChanged) ||
		errors.Is(err, context.Canceled) || errors.Is(err, C.ErrSocketProtection) || errors.Is(err, statistic.ErrUnderlayChanged) {
		return
	}

	dnsFailure := resolver.IsLookupError(err)
	refused := !dnsFailure && strings.Contains(err.Error(), "connection refused")
	gb.failedTestMux.Lock()
	if gb.failedTesting {
		gb.failedTestMux.Unlock()
		return
	}
	now := time.Now()
	window := time.Duration(gb.testTimeout) * time.Millisecond
	// A bad proxy hostname may warrant a check. While DNS is down the
	// entire sweep can fail immediately. Bound these to one per window,
	// independently of real connection failures and the in-flight guard.
	if dnsFailure && now.Sub(gb.lastDNSCheck) < window {
		gb.failedTestMux.Unlock()
		return
	}
	if gb.failedTimes == 0 || now.Sub(gb.failedTime) > window {
		gb.failedTime, gb.failedTimes = now, 0
	}
	gb.failedTimes++
	if !refused && gb.failedTimes < gb.maxFailedTimes {
		gb.failedTestMux.Unlock()
		return
	}
	if dnsFailure {
		gb.lastDNSCheck = now
	}
	gb.failedTesting = true
	gb.failedTestMux.Unlock()

	// Coalesce all failures during the probe. Never hold the counter lock
	// during network I/O or queue one goroutine per failed connection.
	go func() {
		if !refused {
			log.Warnln("ProxyGroup: %s reached the dial failure threshold, activate health check", gb.Name())
		}
		fn()
		gb.failedTestMux.Lock()
		gb.failedTimes, gb.failedTesting = 0, false
		gb.failedTestMux.Unlock()
	}()
}

func (gb *GroupBase) healthCheck() {
	wg := sync.WaitGroup{}
	for _, proxyProvider := range gb.providers {
		wg.Add(1)
		proxyProvider := proxyProvider
		go func() {
			defer wg.Done()
			proxyProvider.HealthCheck()
		}()
	}

	wg.Wait()
}

func (gb *GroupBase) onDialSuccess() {
	gb.failedTestMux.Lock()
	gb.failedTimes = 0
	gb.failedTestMux.Unlock()
}
