package outboundgroup

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	stdatomic "sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/callback"
	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/singledo"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

type URLTestOption struct {
	Tolerance uint16 `group:"tolerance,omitempty"`
}

type URLTest struct {
	*GroupBase
	selected       atomic.TypedValue[string]
	testUrl        string
	expectedStatus string
	tolerance      uint16
	disableUDP     bool
	fastNode       C.Proxy
	fastCache      stdatomic.Pointer[urlTestMemberCache]
	selectionMutex sync.Mutex
	choiceTracker  nativeAutoChoiceTracker
}

type urlTestMemberCache struct {
	members []C.Proxy
	single  *singledo.Single[C.Proxy]
}

// GetProxies publishes a new immutable slice on a provider version change.
// Share latency decisions for ten seconds only within the same membership.
func (u *URLTest) cacheFor(members []C.Proxy) *singledo.Single[C.Proxy] {
	prior := u.fastCache.Load()
	if prior != nil && len(prior.members) == len(members) &&
		(&prior.members[0] == &members[0] || len(members) == 1 && prior.members[0] == members[0]) {
		return prior.single
	}
	next := &urlTestMemberCache{members: members, single: singledo.NewSingle[C.Proxy](10 * time.Second)}
	// A concurrent publication or reset wins. This caller can still compute
	// against its own snapshot without contaminating the shared cache.
	u.fastCache.CompareAndSwap(prior, next)
	return next.single
}

func (u *URLTest) Now() string {
	return u.fast(false).Name()
}

func (u *URLTest) Set(name string) error {
	var p C.Proxy
	for _, proxy := range u.GetProxies(false) {
		if proxy.Name() == name {
			p = proxy
			break
		}
	}
	if p == nil {
		return errors.New("proxy not exist")
	}
	u.ForceSet(name)
	return nil
}

func (u *URLTest) ForceSet(name string) {
	endAuthorityChange := ruleauthority.Begin(ruleauthority.Proxies)
	defer endAuthorityChange()
	u.selected.Store(name)
	u.fastCache.Store(nil)
}

// DialContext implements C.ProxyAdapter
func (u *URLTest) DialContext(ctx context.Context, metadata *C.Metadata) (c C.Conn, err error) {
	proxy, scoped, err := C.GuardScopedAutomaticGroupChild(ctx, metadata, u)
	if err != nil {
		return nil, err
	}
	speculative := scoped && scopedTLSHelloAttempt(ctx, metadata)
	if !scoped {
		proxy = u.fast(true)
	} else if !speculative {
		u.Touch()
	}
	c, err = proxy.DialContext(ctx, metadata)
	if err == nil {
		c.AppendToChains(u)
	} else if !speculative {
		u.onDialFailed(proxy.Type(), err, u.healthCheck)
	}

	if !speculative && N.NeedHandshake(c) {
		c = callback.NewFirstWriteCallBackConn(c, func(err error) {
			if err == nil {
				u.onDialSuccess()
			} else {
				u.onDialFailed(proxy.Type(), err, u.healthCheck)
			}
		})
	} else if !speculative && err == nil {
		u.onDialSuccess()
	}

	return c, err
}

// ListenPacketContext implements C.ProxyAdapter
func (u *URLTest) ListenPacketContext(ctx context.Context, metadata *C.Metadata) (C.PacketConn, error) {
	proxy := u.fast(true)
	pc, err := proxy.ListenPacketContext(ctx, metadata)
	if err == nil {
		pc.AppendToChains(u)
	} else {
		u.onDialFailed(proxy.Type(), err, u.healthCheck)
	}

	return pc, err
}

// Unwrap implements C.ProxyAdapter
func (u *URLTest) Unwrap(metadata *C.Metadata, touch bool) C.Proxy {
	return u.fast(touch)
}

func (u *URLTest) healthCheck() {
	u.fastCache.Store(nil)
	u.GroupBase.healthCheck()
	u.fastCache.Store(nil)
}

func (u *URLTest) fast(touch bool) C.Proxy {
	proxies := u.GetProxies(touch)
	elm, _, _ := u.cacheFor(proxies).Do(func() (C.Proxy, error) {
		u.selectionMutex.Lock()
		defer u.selectionMutex.Unlock()
		selected := u.selected.Load()
		u.fastNode = nativeSelectFast(proxies, selected, u.fastNode, u.tolerance, func(p C.Proxy) bool { return p.AliveForTestUrl(u.testUrl) }, func(p C.Proxy) uint16 { return p.LastDelayForTestUrl(u.testUrl) })
		return u.fastNode, nil
	})
	_, _ = u.choiceTracker.record(elm, false)

	return elm
}

func (u *URLTest) ManualProbeChild(*C.Metadata) C.Proxy {
	members := u.GetProxies(false)
	u.selectionMutex.Lock()
	defer u.selectionMutex.Unlock()
	return nativeSelectFast(members, u.selected.Load(), u.fastNode, u.tolerance,
		func(p C.Proxy) bool { return p.AliveForTestUrl(u.testUrl) },
		func(p C.Proxy) uint16 { return p.LastDelayForTestUrl(u.testUrl) })
}

// SupportUDP implements C.ProxyAdapter
func (u *URLTest) SupportUDP() bool {
	if u.disableUDP {
		return false
	}
	return u.fast(false).SupportUDP()
}

// IsL3Protocol implements C.ProxyAdapter
func (u *URLTest) IsL3Protocol(metadata *C.Metadata) bool {
	return u.fast(false).IsL3Protocol(metadata)
}

// MarshalJSON implements C.ProxyAdapter
func (u *URLTest) MarshalJSON() ([]byte, error) {
	all := []string{}
	for _, proxy := range u.GetProxies(false) {
		all = append(all, proxy.Name())
	}
	return json.Marshal(map[string]any{
		"type":           u.Type().String(),
		"now":            u.Now(),
		"all":            all,
		"testUrl":        u.testUrl,
		"expectedStatus": u.expectedStatus,
		"fixed":          u.selected.Load(),
		"hidden":         u.Hidden(),
		"icon":           u.Icon(),
		"emptyFallback":  u.EmptyFallback().Name(),
	})
}

func (u *URLTest) Providers() []P.ProxyProvider {
	return u.providers
}

func (u *URLTest) Proxies() []C.Proxy {
	return u.GetProxies(false)
}

func (u *URLTest) URLTest(ctx context.Context, url string, expectedStatus utils.IntRanges[uint16]) (map[string]uint16, error) {
	return u.GroupBase.URLTest(ctx, u.testUrl, expectedStatus)
}

func NewURLTest(option GroupCommonOption, urlTestOption URLTestOption, emptyFallback C.Proxy, providers []P.ProxyProvider) (*URLTest, error) {
	if emptyFallback == nil {
		return nil, errors.New("empty fallback proxy not exist")
	}
	urlTest := &URLTest{
		GroupBase: NewGroupBase(GroupBaseOption{
			Name:           option.Name,
			Type:           C.URLTest,
			Hidden:         option.Hidden,
			Icon:           option.Icon,
			Filter:         option.Filter,
			ExcludeFilter:  option.ExcludeFilter,
			ExcludeType:    option.ExcludeType,
			TestTimeout:    option.TestTimeout,
			MaxFailedTimes: option.MaxFailedTimes,
			EmptyFallback:  emptyFallback,
			Providers:      providers,
			Interval:       option.Interval,
			Lazy:           option.Lazy,
		}),
		disableUDP:     option.DisableUDP,
		testUrl:        option.URL,
		expectedStatus: option.ExpectedStatus,
		tolerance:      urlTestOption.Tolerance,
	}

	return urlTest, nil
}
