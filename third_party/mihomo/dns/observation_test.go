package dns

import (
	"context"
	"errors"
	"net"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	D "github.com/miekg/dns"
)

type dnsObservationCapture struct {
	mu      sync.Mutex
	events  []resolver.DNSObservation
	changed chan struct{}
}

func captureDNSObservations(t *testing.T) *dnsObservationCapture {
	t.Helper()
	capture := &dnsObservationCapture{changed: make(chan struct{}, 1)}
	if err := resolver.SetDNSObserver(func(o resolver.DNSObservation) {
		capture.mu.Lock()
		capture.events = append(capture.events, o)
		capture.mu.Unlock()
		select {
		case capture.changed <- struct{}{}:
		default:
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resolver.ClearDNSObserver)
	return capture
}
func (c *dnsObservationCapture) snapshot() []resolver.DNSObservation {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]resolver.DNSObservation(nil), c.events...)
}
func (c *dnsObservationCapture) wait(t *testing.T, predicate func(resolver.DNSObservation) bool) resolver.DNSObservation {
	t.Helper()
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for {
		for _, o := range c.snapshot() {
			if predicate(o) {
				return o
			}
		}
		select {
		case <-c.changed:
		case <-timeout.C:
			t.Fatalf("missing observed native result: %+v", c.snapshot())
		}
	}
}
func controlledObservedDNS(t *testing.T, handler D.HandlerFunc) *Resolver {
	t.Helper()
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	done := make(chan error, 1)
	server := &D.Server{PacketConn: socket, Handler: handler, NotifyStartedFunc: func() { close(ready) }}
	go func() { done <- server.ActivateAndServe() }()
	<-ready
	t.Cleanup(func() {
		_ = server.Shutdown()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return NewResolverFromClient(newClient(socket.LocalAddr().String(), nil, "udp", nil, nil, ""))
}

func TestDNSObservationControlledFailureRecoveryAndCacheHaveNativeReceipts(t *testing.T) {
	capture := captureDNSObservations(t)
	var mode, received atomic.Int32
	r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		received.Add(1)
		reply := new(D.Msg)
		reply.SetReply(q)
		if mode.Load() == 0 {
			reply.Rcode = D.RcodeNameError
		} else {
			ttl := uint32(0)
			if mode.Load() == 2 {
				ttl = 60
			}
			reply.Answer = []D.RR{&D.CNAME{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeCNAME, Class: D.ClassINET, Ttl: ttl}, Target: "origin.controlled.test."}, &D.A{Hdr: D.RR_Header{Name: "origin.controlled.test.", Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 120}, A: net.ParseIP("192.0.2.80")}}
		}
		_ = w.WriteMsg(reply)
	})
	if _, err := r.LookupIPv4(context.Background(), "recover.controlled.test"); !errors.Is(err, resolver.ErrIPNotFound) {
		t.Fatalf("native NXDOMAIN result changed: %v", err)
	}
	failure := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "dns_exchange" && o.Stage == "completed" && o.FailureKind == "rcode_name_error"
	})
	upstream := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "dns_upstream" && o.Stage == "completed" && o.ParentOperationID == failure.OperationID
	})
	if upstream.ResolverKind != "udp" || upstream.ResponseCode != D.RcodeNameError || upstream.HostSource != "dns_question" {
		t.Fatalf("wrong actual client fact: %+v", upstream)
	}
	mode.Store(1)
	r.ClearCache()
	ips, err := r.LookupIPv4(context.Background(), "recover.controlled.test")
	if err != nil || len(ips) != 1 || ips[0].String() != "192.0.2.80" {
		t.Fatalf("native recovery failed: %v %v", ips, err)
	}
	recovery := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "dns_exchange" && o.Stage == "completed" && o.Outcome == "response"
	})
	if recovery.CorrelationKey != failure.CorrelationKey || recovery.OperationID == failure.OperationID || recovery.ResponseMinTTLSeconds != 0 || !recovery.ResponseTTLKnown || recovery.DNSValidUntilUnixMS != 0 || !reflect.DeepEqual(recovery.Addresses, []string{"192.0.2.80"}) {
		t.Fatalf("recovery invented TTL or lost question identity: %+v", recovery)
	}
	mode.Store(2)
	r.ClearCache()
	_, _ = r.LookupIPv4(context.Background(), "recover.controlled.test")
	before := received.Load()
	_, err = r.LookupIPv4(context.Background(), "recover.controlled.test")
	if err != nil {
		t.Fatal(err)
	}
	fresh := capture.wait(t, func(o resolver.DNSObservation) bool { return o.Stage == "completed" && o.CacheState == "fresh" })
	if received.Load() != before || fresh.CacheValidUntilUnixMS <= time.Now().UnixMilli() || fresh.CacheState != "fresh" {
		t.Fatalf("observing cache issued query or invented expiry: received=%d/%d %+v", before, received.Load(), fresh)
	}
	for _, o := range capture.snapshot() {
		if o.Stage == "completed" && (o.EndedUnixNS < o.StartedUnixNS || o.ElapsedNS < 0) {
			t.Fatalf("missing timing: %+v", o)
		}
	}
}

func TestDNSObservationStaleCacheBackgroundRefreshRetainsParentWithoutChangingReply(t *testing.T) {
	capture := captureDNSObservations(t)
	var received atomic.Int32
	r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		received.Add(1)
		reply := new(D.Msg)
		reply.SetReply(q)
		reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.82")}}
		_ = w.WriteMsg(reply)
	})
	query := new(D.Msg)
	query.SetQuestion("stale.controlled.test.", D.TypeA)
	old := new(D.Msg)
	old.SetReply(query)
	old.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: query.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.81")}}
	expired := time.Now().Add(-time.Second)
	r.cache.SetWithExpire(query.Question[0].String(), old, expired)
	_, storedExpiry, _ := r.cache.GetWithExpire(query.Question[0].String())
	result, err := r.ExchangeContext(context.Background(), query)
	if err != nil || msgToIP(result)[0].String() != "192.0.2.81" || result.Answer[0].Header().Ttl != 1 {
		t.Fatalf("native stale reply changed: %v %v", result, err)
	}
	stale := capture.wait(t, func(o resolver.DNSObservation) bool { return o.Stage == "completed" && o.CacheState == "stale" })
	if stale.CacheValidUntilUnixMS != storedExpiry.UnixMilli() {
		t.Fatalf("stale deadline replaced by adjusted TTL: %+v", stale)
	}
	refreshed := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "dns_upstream" && o.Stage == "completed" && o.Outcome == "response"
	})
	if refreshed.ParentOperationID != stale.OperationID || refreshed.CorrelationKey != stale.CorrelationKey || received.Load() != 1 {
		t.Fatalf("native refresh lost lineage or duplicated: %+v received=%d", refreshed, received.Load())
	}
}

func TestDNSObservationCancelledCallerDoesNotTurnLateNativeResponseIntoNodeFailure(t *testing.T) {
	capture := captureDNSObservations(t)
	arrived := make(chan struct{}, 4)
	release := make(chan struct{})
	r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		arrived <- struct{}{}
		<-release
		reply := new(D.Msg)
		reply.SetReply(q)
		reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.83")}}
		_ = w.WriteMsg(reply)
	})
	ctx, cancel := context.WithCancel(context.Background())
	query := new(D.Msg)
	query.SetQuestion("cancel.controlled.test.", D.TypeA)
	done := make(chan error, 1)
	go func() { _, err := r.ExchangeContext(ctx, query); done <- err }()
	select {
	case <-arrived:
	case <-time.After(time.Second):
		close(release)
		cancel()
		t.Fatal("native UDP query not received")
	}
	cancel()
	err := <-done
	close(release)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("native cancellation changed: %v", err)
	}
	cancelled := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "dns_exchange" && o.Stage == "completed" && o.Outcome == "cancelled"
	})
	recovered := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "dns_upstream" && o.Stage == "completed" && o.Outcome == "response"
	})
	if cancelled.FailureKind != "cancelled" || recovered.ParentOperationID != cancelled.OperationID || recovered.FailureKind != "" {
		t.Fatalf("late resolver response promoted to failure: cancelled=%+v late=%+v", cancelled, recovered)
	}
}

func TestDNSObservationControlledUDPDeadlineIsTypedWithoutClaimingNodeFailure(t *testing.T) {
	capture := captureDNSObservations(t)
	var received atomic.Int32
	r := controlledObservedDNS(t, func(D.ResponseWriter, *D.Msg) { received.Add(1) })
	query := new(D.Msg)
	query.SetQuestion("deadline.controlled.test.", D.TypeA)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := observeClientExchange(ctx, r.main[0], query)
	if !errors.Is(err, context.DeadlineExceeded) || received.Load() != 1 {
		t.Fatalf("controlled DNS deadline not exercised: wire=%d err=%v", received.Load(), err)
	}
	completion := capture.wait(t, func(o resolver.DNSObservation) bool { return o.Stage == "completed" })
	if completion.Outcome != "failed" || completion.FailureKind != "deadline_exceeded" || completion.ContextState != "deadline_exceeded" || completion.ResponseCode != -1 || len(completion.Addresses) != 0 {
		t.Fatalf("deadline classification invented response: %+v", completion)
	}
}

func TestDNSObservationUnrelatedOrOmittedAddressesDoNotBorrowVerifiedTTL(t *testing.T) {
	query := new(D.Msg)
	query.SetQuestion("owner.controlled.test.", D.TypeA)
	for _, count := range []int{2, 17} {
		response := new(D.Msg)
		response.SetReply(query)
		for i := 0; i < count; i++ {
			owner := query.Question[0].Name
			if count == 2 && i == 1 {
				owner = "unrelated.controlled.test."
			}
			response.Answer = append(response.Answer, &D.A{Hdr: D.RR_Header{Name: owner, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.IPv4(192, 0, 2, byte(i+1))})
		}
		original, _ := response.Pack()
		result := dnsQueryObservationResult(query, response, nil)
		after, _ := response.Pack()
		if result.ResponseTTLKnown || result.ResponseMinTTLSeconds != 0 || len(result.Addresses) > 16 || result.AddressesOmitted != (count > 16) || !reflect.DeepEqual(original, after) {
			t.Fatalf("incomplete address evidence borrowed TTL or changed reply: %+v", result)
		}
	}
}
