package dns

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	D "github.com/miekg/dns"
)

type lookupTestClient struct {
	systemResolverStoreTestClient
	exchange func(context.Context, *D.Msg) (*D.Msg, error)
}

func (c *lookupTestClient) ExchangeContext(ctx context.Context, m *D.Msg) (*D.Msg, error) {
	return c.exchange(ctx, m)
}

func TestLookupFailureRetainsUpstreamCauseAndDoesNotRepeat(t *testing.T) {
	for _, mode := range []string{"both", "primary", "v4", "v6"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			duplicate := make(chan struct{}, 1)
			want := int32(2)
			if mode == "v4" || mode == "v6" {
				want = 1
			}
			r := NewResolverFromClient(&lookupTestClient{exchange: func(_ context.Context, m *D.Msg) (*D.Msg, error) {
				if calls.Add(1) > want {
					select {
					case duplicate <- struct{}{}:
					default:
					}
				}
				if m.Question[0].Qtype == D.TypeAAAA {
					return nil, &net.OpError{Op: "read", Net: "udp", Source: &net.UDPAddr{IP: net.IPv4(192, 0, 2, 77)}, Err: syscall.ENETUNREACH}
				}
				return nil, syscall.ECONNREFUSED
			}})
			lookup := r.LookupIP
			switch mode {
			case "primary":
				lookup = r.LookupIPPrimaryIPv4
			case "v4":
				lookup = r.LookupIPv4
			case "v6":
				lookup = r.LookupIPv6
			}
			ips, err := lookup(context.Background(), "offline.test")
			if len(ips) != 0 || errors.Is(err, resolver.ErrIPNotFound) || (mode != "v6" && !errors.Is(err, syscall.ECONNREFUSED)) || (mode != "v4" && !errors.Is(err, syscall.ENETUNREACH)) {
				t.Errorf("upstream failure was hidden: %v %v", ips, err)
			}
			if err != nil && strings.Contains(err.Error(), "192.0.2.77") {
				t.Errorf("upstream details in error: %v", err)
			}
			select {
			case <-duplicate:
				t.Errorf("unexpected detached retry: %d > %d", calls.Load(), want)
			case <-time.After(35 * time.Millisecond):
			}
		})
	}
}

func TestLookupFailureWaitsForOnlyUsableFamily(t *testing.T) {
	r := NewResolverFromClient(&lookupTestClient{exchange: func(ctx context.Context, m *D.Msg) (*D.Msg, error) {
		reply := new(D.Msg).SetReply(m)
		if m.Question[0].Qtype == D.TypeAAAA {
			select {
			case <-time.After(35 * time.Millisecond):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			reply.Answer = []D.RR{&D.AAAA{Hdr: D.RR_Header{Name: m.Question[0].Name, Rrtype: D.TypeAAAA, Class: D.ClassINET}, AAAA: net.ParseIP("2001:db8::1")}}
		}
		return reply, nil
	}})
	r.ipv6Timeout = 2 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ips, err := r.LookupIP(ctx, "ipv6-only.test")
	if err != nil || len(ips) != 1 || ips[0].String() != "2001:db8::1" {
		t.Fatalf("only usable answer was discarded: %v %v", ips, err)
	}
}

func TestLookupFailureDoesNotReturnUnusableFamily(t *testing.T) {
	r := NewResolverFromClient(&lookupTestClient{exchange: func(_ context.Context, m *D.Msg) (*D.Msg, error) {
		reply := new(D.Msg).SetReply(m)
		if m.Question[0].Qtype == D.TypeAAAA {
			reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: m.Question[0].Name, Rrtype: D.TypeA}, A: net.IPv4(192, 0, 2, 12)}}
		} else {
			reply.Answer = []D.RR{&D.AAAA{Hdr: D.RR_Header{Name: m.Question[0].Name, Rrtype: D.TypeAAAA}, AAAA: net.ParseIP("2001:db8::1")}}
		}
		return reply, nil
	}})
	for _, lookup := range []func(context.Context, string) ([]netip.Addr, error){r.LookupIP, r.LookupIPv4, r.LookupIPv6, r.LookupIPPrimaryIPv4} {
		ips, err := lookup(context.Background(), "wrong-family.test")
		if len(ips) > 0 || !errors.Is(err, resolver.ErrIPNotFound) {
			t.Errorf("accepted wrong address family %v %v", ips, err)
		}
	}
}

func TestLookupFailureCallerAlreadyCancelledDoesNoWork(t *testing.T) {
	started := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := NewResolverFromClient(&lookupTestClient{exchange: func(_ context.Context, m *D.Msg) (*D.Msg, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		return new(D.Msg).SetReply(m), nil
	}})
	if ips, err := r.LookupIP(ctx, "cancelled.test"); !errors.Is(err, context.Canceled) || len(ips) > 0 {
		t.Errorf("%v %v", ips, err)
	}
	select {
	case <-started:
		t.Fatal("a cancelled lookup created background queries")
	case <-time.After(40 * time.Millisecond):
	}
}
