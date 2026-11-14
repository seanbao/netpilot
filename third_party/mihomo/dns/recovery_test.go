package dns

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	D "github.com/miekg/dns"
)

func boundedQuery(t *testing.T, r *Resolver, host string) *BoundedDNSAnswer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	q := new(D.Msg)
	q.SetQuestion(D.Fqdn(host), D.TypeA)
	answer, err := r.ExchangeContextBounded(ctx, q, 2)
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func TestDNSBoundedRecoveryRepairsCachedFailureForNextOrdinaryRequest(t *testing.T) {
	var recovered, received atomic.Int32
	r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		received.Add(1)
		reply := new(D.Msg)
		reply.SetReply(q)
		if recovered.Load() == 0 {
			reply.Rcode = D.RcodeNameError
			reply.Ns = []D.RR{&D.SOA{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeSOA, Class: D.ClassINET, Ttl: 120}, Ns: "ns.controlled.test.", Mbox: "admin.controlled.test.", Minttl: 120}}
		} else {
			reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.90")}}
		}
		_ = w.WriteMsg(reply)
	})
	if _, err := r.LookupIPv4(context.Background(), "cache-repair.controlled.test"); !errors.Is(err, resolver.ErrIPNotFound) {
		t.Fatalf("failure=%v", err)
	}
	recovered.Store(1)
	if _, err := r.LookupIPv4(context.Background(), "cache-repair.controlled.test"); !errors.Is(err, resolver.ErrIPNotFound) || received.Load() != 1 {
		t.Fatalf("failed cache not established: %v %d", err, received.Load())
	}
	answer := boundedQuery(t, r, "cache-repair.controlled.test")
	if received.Load() != 2 || answer.ExchangeAttempts != 1 {
		t.Fatalf("unexpected extra recovery activity %d", received.Load())
	}
	if _, err := r.LookupIPv4(context.Background(), "cache-repair.controlled.test"); !errors.Is(err, resolver.ErrIPNotFound) {
		t.Fatal("unapplied recovery changed cache")
	}
	if err := r.ApplyBoundedRecovery(answer); err != nil {
		t.Fatal(err)
	}
	ips, err := r.LookupIPv4(context.Background(), "cache-repair.controlled.test")
	if err != nil || len(ips) != 1 || ips[0].String() != "192.0.2.90" || received.Load() != 2 {
		t.Fatalf("subsequent native request was not recovered: %v %v calls=%d", ips, err, received.Load())
	}
	if err := r.ApplyBoundedRecovery(answer); !errors.Is(err, ErrDNSRecoveryAnswer) {
		t.Fatal("replayed cache application")
	}
}

func TestDNSBoundedRecoveryCacheCASAndTTLRejectStaleAnswer(t *testing.T) {
	var address atomic.Int32
	address.Store(91)
	r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		reply := new(D.Msg)
		reply.SetReply(q)
		reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.IPv4(192, 0, 2, byte(address.Load()))}}
		_ = w.WriteMsg(reply)
	})
	answer := boundedQuery(t, r, "cache-cas.controlled.test")
	address.Store(92)
	_, _ = r.LookupIPv4(context.Background(), "cache-cas.controlled.test")
	if err := r.ApplyBoundedRecovery(answer); !errors.Is(err, ErrDNSRecoveryCacheChanged) {
		t.Fatalf("overwrote newer ordinary response: %v", err)
	}
	ips, _ := r.LookupIPv4(context.Background(), "cache-cas.controlled.test")
	if ips[0].String() != "192.0.2.92" {
		t.Fatal("newer response changed")
	}
	for _, kind := range []string{"expired", "zero", "truncated", "foreign"} {
		answer = boundedQuery(t, r, "ttl.controlled.test")
		switch kind {
		case "expired":
			answer.received = time.Now().Add(-time.Minute)
		case "zero":
			answer.message.Answer[0].Header().Ttl = 0
		case "truncated":
			answer.message.Truncated = true
		case "foreign":
			answer.owner = &Resolver{}
		}
		if err := r.ApplyBoundedRecovery(answer); !errors.Is(err, ErrDNSRecoveryAnswer) {
			t.Fatalf("%s answer applied: %v", kind, err)
		}
	}
}

func TestDNSBoundedRecoveryCancellationClosesWireAndDoesNotRetry(t *testing.T) {
	arrived := make(chan struct{}, 8)
	var received atomic.Int32
	r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) { received.Add(1); arrived <- struct{}{} })
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	q := new(D.Msg)
	q.SetQuestion("cancel.controlled.test.", D.TypeA)
	done := make(chan error, 1)
	go func() { _, err := r.ExchangeContextBounded(ctx, q, 2); done <- err }()
	<-arrived
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("recovery left admitted wire work running")
	}
	time.Sleep(30 * time.Millisecond)
	if received.Load() != 1 {
		t.Fatalf("cancel started a background retry: %d", received.Load())
	}
}

func TestDNSBoundedRecoveryRejectsWrongAnswerTypeClassAndQuestion(t *testing.T) {
	for _, mismatch := range []string{"type", "class", "question", "cname_class"} {
		t.Run(mismatch, func(t *testing.T) {
			r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
				reply := new(D.Msg)
				reply.SetReply(q)
				header := D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}
				reply.Answer = []D.RR{&D.A{Hdr: header, A: net.ParseIP("192.0.2.96")}}
				switch mismatch {
				case "type":
					header.Rrtype = D.TypeAAAA
					reply.Answer = []D.RR{&D.AAAA{Hdr: header, AAAA: net.ParseIP("2001:db8::96")}}
				case "class":
					reply.Answer[0].Header().Class = D.ClassCHAOS
				case "question":
					reply.Question[0].Qtype = D.TypeAAAA
				case "cname_class":
					reply.Answer[0].Header().Name = "alias.controlled.test."
					header.Rrtype, header.Class = D.TypeCNAME, D.ClassCHAOS
					reply.Answer = append(reply.Answer, &D.CNAME{Hdr: header, Target: "alias.controlled.test."})
				}
				_ = w.WriteMsg(reply)
			})
			answer := boundedQuery(t, r, "shape.controlled.test")
			if err := r.ApplyBoundedRecovery(answer); !errors.Is(err, ErrDNSRecoveryAnswer) {
				t.Fatalf("invalid answer entered normal resolver cache: %v", err)
			}
		})
	}
}

func TestDNSBoundedRecoveryBudgetAndConfiguredUnsupportedNeverUseOtherResolver(t *testing.T) {
	var received atomic.Int32
	r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		received.Add(1)
		reply := new(D.Msg)
		reply.SetReply(q)
		reply.Truncated = true
		_ = w.WriteMsg(reply)
	})
	q := new(D.Msg)
	q.SetQuestion("budget.controlled.test.", D.TypeA)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := r.ExchangeContextBounded(ctx, q, 1); !errors.Is(err, ErrDNSRecoveryBudget) || received.Load() != 1 {
		t.Fatalf("truncated response exceeded budget: %v %d", err, received.Load())
	}
	r.main = []dnsClient{newClient("resolver.controlled.test:53", nil, "udp", nil, nil, "")}
	if _, err := r.ExchangeContextBounded(ctx, q, 2); !errors.Is(err, ErrDNSRecoveryUnsupported) || received.Load() != 1 {
		t.Fatalf("unsupported bootstrap fell back: %v %d", err, received.Load())
	}
}

type recoveryTestPolicy struct {
	host    string
	clients []dnsClient
}

func (p recoveryTestPolicy) forEachClientList(visit func([]dnsClient)) { visit(p.clients) }

func (p recoveryTestPolicy) Match(host string) []dnsClient {
	if host == p.host {
		return p.clients
	}
	return nil
}

func TestDNSBoundedRecoveryKeepsConfiguredPolicyAndFallbackSelection(t *testing.T) {
	var primaryCalls, chosenCalls atomic.Int32
	primary := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		primaryCalls.Add(1)
		reply := new(D.Msg)
		reply.SetReply(q)
		reply.Rcode = D.RcodeNameError
		_ = w.WriteMsg(reply)
	})
	chosen := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		chosenCalls.Add(1)
		reply := new(D.Msg)
		reply.SetReply(q)
		reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.97")}}
		_ = w.WriteMsg(reply)
	})
	primary.policy = []dnsPolicy{recoveryTestPolicy{host: "policy.controlled.test", clients: chosen.main}}
	answer := boundedQuery(t, primary, "policy.controlled.test")
	if primaryCalls.Load() != 0 || chosenCalls.Load() != 1 || msgToIP(answer.message)[0].String() != "192.0.2.97" {
		t.Fatal("configured nameserver policy not preserved")
	}
	primary.fallback = chosen.main
	primary.fallbackLazyQuery = true
	answer = boundedQuery(t, primary, "fallback.controlled.test")
	if primaryCalls.Load() != 1 || chosenCalls.Load() != 2 || answer.ExchangeAttempts != 2 || msgToIP(answer.message)[0].String() != "192.0.2.97" {
		t.Fatal("configured fallback not preserved")
	}
}

func TestDNSBoundedRecoveryTCPAndCNAMEExpiryUseActualMinimumTTL(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	ready := make(chan struct{})
	server := &D.Server{Listener: listener, NotifyStartedFunc: func() { close(ready) }, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		reply := new(D.Msg)
		reply.SetReply(q)
		reply.Answer = []D.RR{
			&D.CNAME{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeCNAME, Class: D.ClassINET, Ttl: 15}, Target: "origin.controlled.test."},
			&D.A{Hdr: D.RR_Header{Name: "origin.controlled.test.", Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 300}, A: net.ParseIP("192.0.2.98")},
		}
		_ = w.WriteMsg(reply)
	})}
	go func() { done <- server.ActivateAndServe() }()
	<-ready
	t.Cleanup(func() {
		_ = server.Shutdown()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	r := NewResolverFromClient(newClient(listener.Addr().String(), nil, "tcp", nil, nil, ""))
	answer := boundedQuery(t, r, "cname.controlled.test")
	answer.received = time.Now().Add(-5 * time.Second)
	if err := r.ApplyBoundedRecovery(answer); err != nil {
		t.Fatal(err)
	}
	_, expiry, hit := r.cache.GetWithExpire(answer.query.Question[0].String())
	if !hit || time.Until(expiry) > 10*time.Second || time.Until(expiry) < 8*time.Second {
		t.Fatalf("CNAME TTL or elapsed time inflated: %v", expiry)
	}
}
