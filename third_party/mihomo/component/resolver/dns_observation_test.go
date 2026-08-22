package resolver

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"syscall"
	"testing"
)

func TestDNSObservationBoundsIdentityAndPreservesUnknownCancellation(t *testing.T) {
	var events []DNSObservation
	if err := SetDNSObserver(func(o DNSObservation) { events = append(events, o) }); err != nil {
		t.Fatal(err)
	}
	defer ClearDNSObserver()
	for _, tc := range []struct {
		err           error
		kind, outcome string
	}{
		{context.Canceled, "cancelled", "cancelled"}, {context.DeadlineExceeded, "deadline_exceeded", "failed"},
		{&net.OpError{Op: "read", Err: syscall.ECONNREFUSED}, "connection_refused", "failed"},
		{errors.New("https://user:secret@upstream/private?token=secret"), "unknown", "unknown"},
	} {
		r, ctx := BeginDNSObservation(context.Background(), DNSObservation{Phase: "dns_exchange", DNSObservationTarget: DNSObservationTarget{Host: "https://user:secret@upstream/private"}})
		r.Complete(ctx, DNSObservationResult{Err: tc.err, ResponseCode: -1})
		r.Complete(ctx, DNSObservationResult{Outcome: "response"})
		o := events[len(events)-1]
		if o.FailureKind != tc.kind || o.Outcome != tc.outcome || !o.IdentityOmitted || o.Host != "" || o.CorrelationKey != "" {
			t.Fatalf("wrong safe classification: %+v", o)
		}
	}
	if len(events) != 8 {
		t.Fatalf("duplicate completion: %d", len(events))
	}
	encoded, _ := json.Marshal(events)
	if strings.Contains(string(encoded), "secret") || strings.Contains(string(encoded), "upstream/private") {
		t.Fatal("observation leaked raw error or URL")
	}
}

func TestDNSObservationParentDoesNotPropagateCancelledNativeContext(t *testing.T) {
	var events []DNSObservation
	_ = SetDNSObserver(func(o DNSObservation) { events = append(events, o) })
	defer ClearDNSObserver()
	cancelled, cancel := context.WithCancel(context.Background())
	r, parent := BeginDNSObservation(cancelled, DNSObservation{Phase: "dns_exchange", DNSObservationTarget: DNSObservationTarget{Host: "EXAMPLE.test."}, QueryType: 1, QueryClass: 1})
	cancel()
	background := CarryDNSObservationParent(context.Background(), parent)
	if background.Err() != nil {
		t.Fatal("telemetry changed existing background context semantics")
	}
	child, childContext := BeginDNSObservation(background, DNSObservation{Phase: "dns_upstream", DNSObservationTarget: DNSObservationTarget{Host: "example.test"}, QueryType: 1, QueryClass: 1})
	r.Complete(parent, DNSObservationResult{Err: parent.Err(), ResponseCode: -1})
	child.Complete(childContext, DNSObservationResult{Outcome: "response", ResponseCode: 0})
	if events[1].ParentOperationID != events[0].OperationID || events[1].CorrelationKey != events[0].CorrelationKey {
		t.Fatalf("parent/canonical question association missing: %+v", events)
	}
}

func TestDNSObservationHookPanicDoesNotChangeNativeCaller(t *testing.T) {
	_ = SetDNSObserver(func(DNSObservation) { panic("observer") })
	defer ClearDNSObserver()
	r, ctx := BeginDNSObservation(context.Background(), DNSObservation{Phase: "pre_match_mapping"})
	r.Complete(ctx, DNSObservationResult{Outcome: "prepared", ResponseCode: -1})
}
