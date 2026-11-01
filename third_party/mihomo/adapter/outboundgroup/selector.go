package outboundgroup

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

type SelectorOption struct {
	DefaultSelected string `group:"default-selected,omitempty"`
}

type Selector struct {
	*GroupBase
	disableUDP           bool
	selected             atomic.TypedValue[string]
	expectedStatus       utils.IntRanges[uint16]
	testUrl              string
	routeDefaultSelected string
	dynamicMembership    bool
	choiceTracker        nativeAutoChoiceTracker
}

// DialContext implements C.ProxyAdapter
func (s *Selector) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	c, err := s.selectedProxy(!scopedTLSHelloAttempt(ctx, metadata)).DialContext(ctx, metadata)
	if err == nil {
		c.AppendToChains(s)
	}
	return c, err
}

// ListenPacketContext implements C.ProxyAdapter
func (s *Selector) ListenPacketContext(ctx context.Context, metadata *C.Metadata) (C.PacketConn, error) {
	pc, err := s.selectedProxy(true).ListenPacketContext(ctx, metadata)
	if err == nil {
		pc.AppendToChains(s)
	}
	return pc, err
}

// SupportUDP implements C.ProxyAdapter
func (s *Selector) SupportUDP() bool {
	if s.disableUDP {
		return false
	}

	return s.selectedProxy(false).SupportUDP()
}

// IsL3Protocol implements C.ProxyAdapter
func (s *Selector) IsL3Protocol(metadata *C.Metadata) bool {
	return s.selectedProxy(false).IsL3Protocol(metadata)
}

// MarshalJSON implements C.ProxyAdapter
func (s *Selector) MarshalJSON() ([]byte, error) {
	all := []string{}
	for _, proxy := range s.GetProxies(false) {
		all = append(all, proxy.Name())
	}
	// When testurl is the default value
	// do not append a value to ensure that the web dashboard follows the settings of the dashboard
	var url string
	if s.testUrl != C.DefaultTestURL {
		url = s.testUrl
	}

	return json.Marshal(map[string]any{
		"type":          s.Type().String(),
		"now":           s.Now(),
		"all":           all,
		"testUrl":       url,
		"hidden":        s.Hidden(),
		"icon":          s.Icon(),
		"emptyFallback": s.EmptyFallback().Name(),
	})
}

func (s *Selector) Now() string {
	return s.selectedProxy(false).Name()
}

func (s *Selector) RouteDefaultSelected() string {
	return s.routeDefaultSelected
}

func (s *Selector) Set(name string) error {
	for _, proxy := range s.GetProxies(false) {
		if proxy.Name() == name {
			s.ForceSet(name)
			return nil
		}
	}

	return errors.New("proxy not exist")
}

// ResetToDefault restores the configured choice, including an empty selection
// that follows the first effective member as providers update.
func (s *Selector) ResetToDefault() {
	s.ForceSet(s.routeDefaultSelected)
}

func (s *Selector) ForceSet(name string) {
	endAuthorityChange := ruleauthority.Begin(ruleauthority.Proxies)
	defer endAuthorityChange()
	s.selected.Store(name)
}

// Unwrap implements C.ProxyAdapter
func (s *Selector) Unwrap(metadata *C.Metadata, touch bool) C.Proxy {
	return s.selectedProxy(touch)
}

func (s *Selector) selectedProxy(touch bool) C.Proxy {
	proxy := s.selectionFrom(s.GetProxies(touch))
	_, _ = s.choiceTracker.record(proxy, false)
	return proxy
}

func (s *Selector) selectionFrom(proxies []C.Proxy) C.Proxy {
	selected := s.selected.Load()
	for _, proxy := range proxies {
		if proxy.Name() == selected {
			return proxy
		}
	}
	return proxies[0]
}

// CurrentMember reads the choice over the caller's Proxies snapshot without
// publishing a choice or touching any providers.
func (s *Selector) CurrentMember(proxies []C.Proxy) string {
	return s.selectionFrom(proxies).Name()
}

func (s *Selector) ManualProbeChild(*C.Metadata) C.Proxy { return s.selectionFrom(s.Proxies()) }

func (s *Selector) HasDynamicMembership() bool {
	return s.dynamicMembership
}

func (s *Selector) Providers() []P.ProxyProvider {
	return s.providers
}

func (s *Selector) Proxies() []C.Proxy {
	return s.GetProxies(false)
}

const manualProbeConcurrency = 16

// Requests share the dial budget, including overlapping controller callers.
var manualProbeSlots = make(chan struct{}, manualProbeConcurrency)

var ErrSelectorDelayMemberLimit = errors.New("selector delay member limit exceeded")

// Test one captured provider roster so an update cannot expand the batch after admission.
func (s *Selector) BoundedURLTest(ctx context.Context, url string, expected utils.IntRanges[uint16], limit int, timeout time.Duration) (map[string]uint16, error) {
	var members []C.Proxy
	seen := make(map[string]struct{})
	for _, proxy := range s.Proxies() {
		name := proxy.Name()
		if _, exists := seen[name]; exists {
			continue
		}
		if len(members) >= limit {
			return nil, ErrSelectorDelayMemberLimit
		}
		seen[name] = struct{}{}
		members = append(members, proxy)
	}
	results := make(map[string]uint16)
	if len(members) == 0 || timeout <= 0 {
		return results, nil
	}
	const batchCap = 30 * time.Second
	waves := 1 + (len(members)-1)/manualProbeConcurrency
	budget := batchCap
	if timeout <= batchCap/time.Duration(waves) {
		budget = time.Duration(waves) * timeout
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	type result struct {
		name  string
		delay uint16
		err   error
	}
	// Every admitted worker can finish after the caller's deadline without
	// blocking on delivery. It retains its dial slot until the probe exits.
	finished := make(chan result, len(members))
	for active := 0; (len(members) > 0 || active > 0) && ctx.Err() == nil; {
		var slots chan struct{}
		if len(members) > 0 {
			slots = manualProbeSlots
		}
		select {
		case <-ctx.Done():
			return results, nil
		case slots <- struct{}{}:
			member := members[0]
			members = members[1:]
			active++
			go func() {
				defer func() { <-manualProbeSlots }()
				if ctx.Err() != nil {
					return
				}
				probe, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()
				delay, err := member.URLTestNoHistory(probe, url, expected, s.expectedStatus)
				if probe.Err() != nil {
					err = probe.Err()
				}
				finished <- result{member.Name(), delay, err}
			}()
		case r := <-finished:
			active--
			if r.err == nil {
				results[r.name] = r.delay
			}
		}
	}
	return results, nil
}

func NewSelector(option GroupCommonOption, selectorOption SelectorOption, emptyFallback C.Proxy, providers []P.ProxyProvider) (*Selector, error) {
	expected, err := utils.NewUnsignedRanges[uint16](option.ExpectedStatus)
	if err != nil {
		return nil, err
	}
	return &Selector{
		expectedStatus: expected,
		GroupBase: NewGroupBase(GroupBaseOption{
			Name:           option.Name,
			Type:           C.Selector,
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
		selected:             atomic.NewTypedValue(selectorOption.DefaultSelected),
		disableUDP:           option.DisableUDP,
		testUrl:              option.URL,
		routeDefaultSelected: selectorOption.DefaultSelected,
		dynamicMembership: len(option.Use) != 0 || option.IncludeAll || option.IncludeAllProxies ||
			option.IncludeAllProviders || option.Filter != "" || option.ExcludeFilter != "" || option.ExcludeType != "",
	}, nil
}
