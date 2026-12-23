package dns

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	D "github.com/miekg/dns"
)

// Each family can unblock a dial before the other DNS exchange finishes.
// The ordered API continues to return IPv4 first and preserve both errors.
func TestDialLookupIndependentlyDeliversBothFamilies(t *testing.T) {
	for _, first := range []uint16{D.TypeA, D.TypeAAAA} {
		t.Run(D.TypeToString[first], func(t *testing.T) {
			barrier := make(chan struct{})
			var queries atomic.Int32
			r := NewResolverFromClient(&lookupTestClient{exchange: func(ctx context.Context, m *D.Msg) (*D.Msg, error) {
				queries.Add(1)
				q := m.Question[0]
				if q.Qtype != first {
					select {
					case <-barrier:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				a := new(D.Msg).SetReply(m)
				h := D.RR_Header{Name: q.Name, Rrtype: q.Qtype, Class: D.ClassINET}
				if q.Qtype == D.TypeA {
					a.Answer = []D.RR{&D.A{Hdr: h, A: net.IPv4(192, 0, 2, 8)}}
				} else {
					a.Answer = []D.RR{&D.AAAA{Hdr: h, AAAA: net.ParseIP("2001:db8::1")}}
				}
				return a, nil
			}})
			r.ipv6Timeout = time.Second
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			var answers []netip.Addr
			err := r.LookupIPForDial(ctx, "dual.test", func(ips []netip.Addr) {
				if len(answers) == 0 {
					close(barrier)
				}
				answers = append(answers, ips...)
			})
			if err != nil || queries.Load() != 2 || len(answers) != 2 || answers[0].Is4() != (first == D.TypeA) || answers[1].Is4() == answers[0].Is4() {
				t.Fatalf("queries=%d answers=%v err=%v", queries.Load(), answers, err)
			}
		})
	}
}
func TestDialLookupCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := new(Resolver).LookupIPForDial(ctx, "dual.test", func([]netip.Addr) { t.Fatal("answer after cancellation") })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
