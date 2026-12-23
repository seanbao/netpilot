package dns

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	icontext "github.com/metacubex/mihomo/context"
	D "github.com/miekg/dns"
)

func TestFakeIPMappingObservationExactMapperOwnerFence(t *testing.T) {
	old := resolver.DefaultHostMapper
	t.Cleanup(func() { resolver.DefaultHostMapper = old })
	pool, _ := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1})
	ip := pool.Lookup("a.example")
	a := NewEnhancer(EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	resolver.DefaultHostMapper = a
	observation, err := resolver.ObserveFakeIPMapping(ip)
	if err != nil || !observation.Current() {
		t.Fatal(err)
	}
	pin, err := observation.AcquirePin()
	if err != nil {
		t.Fatal(err)
	}
	defer pin.Release()
	b := NewEnhancer(EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	resolver.DefaultHostMapper = b
	if observation.Current() {
		t.Fatal("new mapper owner revived old observation")
	}
	if borrowed, err := observation.AcquirePin(); err == nil || borrowed != nil {
		t.Fatal("new owner borrowed old observation/pin authority")
	}
	if observation, err := resolver.ObserveFakeIPMapping(ip); err != nil || !observation.Current() {
		t.Fatal("new independent owner observation unavailable", err)
	}
}

func TestFakeIPMiddlewarePinnedSpaceExhaustionIsTypedErrorNotDNSAddress(t *testing.T) {
	for _, qtype := range []uint16{D.TypeA, D.TypeAAAA} {
		t.Run(D.TypeToString[qtype], func(t *testing.T) {
			prefix := "198.18.0.0/29"
			if qtype == D.TypeAAAA {
				prefix = "2001:db8::/125"
			}
			pool, _ := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix(prefix), Size: 16})
			for _, host := range []string{"one", "two", "three"} {
				ip := pool.Lookup(host)
				observation, _ := pool.ObserveMapping(ip)
				pin, err := observation.AcquirePin()
				if err != nil {
					t.Fatal(err)
				}
				defer pin.Release()
			}
			var v4, v6 *fakeip.Pool
			if qtype == D.TypeA {
				v4 = pool
			} else {
				v6 = pool
			}
			nextCalls := 0
			wrapped := withFakeIP(&fakeip.Skipper{}, v4, v6, 60)(func(_ *icontext.DNSContext, _ *D.Msg) (*D.Msg, error) {
				nextCalls++
				return nil, errors.New("unexpected fallback")
			})
			request := new(D.Msg)
			request.SetQuestion("Overflow.Example.", qtype)
			reply, err := wrapped(&icontext.DNSContext{}, request)
			if !errors.Is(err, fakeip.ErrFakeIPSpaceExhausted) || reply != nil || nextCalls != 0 {
				t.Fatal("invalid/pinned address became a successful DNS reply or changed fallback", reply, err, nextCalls)
			}
		})
	}
}

func TestFakeIPRootQuestionUsesResolverWithoutAllocating(t *testing.T) {
	for _, qtype := range []uint16{D.TypeA, D.TypeAAAA, D.TypeHTTPS, D.TypeSVCB} {
		t.Run(D.TypeToString[qtype], func(t *testing.T) {
			v4, _ := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 2})
			v6, _ := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("2001:db8::/125"), Size: 2})
			request := new(D.Msg)
			request.SetQuestion(".", qtype)
			answer := new(D.Msg).SetReply(request)
			calls := 0
			dispatch := withFakeIP(&fakeip.Skipper{}, v4, v6, 60)(func(_ *icontext.DNSContext, r *D.Msg) (*D.Msg, error) {
				calls++
				if r != request {
					t.Error("request replaced")
				}
				return answer, nil
			})
			got, err := dispatch(&icontext.DNSContext{}, request)
			if calls != 1 || err != nil || got != answer {
				t.Fatal("root synthesized an address or swallowed the upstream result")
			}
			if v4.Lookup("example.test") != netip.MustParseAddr("198.18.0.4") || v6.Lookup("example.test") != netip.MustParseAddr("2001:db8::4") {
				t.Fatal("root consumed an address")
			}
		})
	}
}
