package resolver

import (
	"context"
	"strings"
	"sync"
	"testing"
)

func testDNSSource() DNSObservationSource {
	return DNSObservationSource{CaptureID: strings.Repeat("a", 32), OwnerEpoch: "rm1:" + strings.Repeat("b", 32) + ":1", ArtifactSHA256: "sha256:" + strings.Repeat("c", 64), AndroidNetworkGeneration: 3, NetworkGeneration: 4, DNSEpoch: 5, NetworkContextID: "dns-network-v1:3:4", DNSContextID: "dns-network-v1:3:4:dns:5"}
}

func TestDNSCapturePreservesOldAndUnboundParentsAcrossOwnerChange(t *testing.T) {
	ClearDNSObservationSource()
	defer ClearDNSObservationSource()
	var events []DNSObservation
	_ = SetDNSObserver(func(o DNSObservation) { events = append(events, o) })
	defer ClearDNSObserver()
	unbound, unboundContext := BeginDNSObservation(context.Background(), DNSObservation{Phase: "dns_exchange"})
	first := testDNSSource()
	if err := SetDNSObservationSource(first); err != nil {
		t.Fatal(err)
	}
	old, oldContext := BeginDNSObservation(context.Background(), DNSObservation{Phase: "dns_exchange"})
	second := first
	second.CaptureID, second.OwnerEpoch = strings.Repeat("d", 32), "rm1:"+strings.Repeat("e", 32)+":2"
	second.NetworkGeneration, second.DNSEpoch = 7, 8
	second.NetworkContextID, second.DNSContextID, _ = DNSObservationContextIDs(second.AndroidNetworkGeneration, second.NetworkGeneration, second.DNSEpoch)
	_ = SetDNSObservationSource(second)
	late, lateContext := BeginDNSObservation(CarryDNSObservationParent(context.Background(), oldContext), DNSObservation{Phase: "dns_upstream", DNSObservationSource: second})
	orphan, orphanContext := BeginDNSObservation(CarryDNSObservationParent(context.Background(), unboundContext), DNSObservation{Phase: "dns_upstream", DNSObservationSource: second})
	current, currentContext := BeginDNSObservation(context.Background(), DNSObservation{Phase: "dns_exchange", DNSObservationSource: first})
	ClearDNSObservationSource()
	for _, work := range []struct {
		recorder *DNSObservationRecorder
		ctx      context.Context
	}{{unbound, unboundContext}, {old, oldContext}, {late, lateContext}, {orphan, orphanContext}, {current, currentContext}} {
		work.recorder.Complete(work.ctx, DNSObservationResult{Outcome: "response"})
	}
	want := []DNSObservationSource{{}, first, first, {}, second, {}, first, first, {}, second}
	if len(events) != len(want) {
		t.Fatalf("events=%d", len(events))
	}
	for i, event := range events {
		if event.DNSObservationSource != want[i] {
			t.Fatalf("event %d adopted a reader/new owner: %+v", i, event)
		}
	}
}

func TestDNSCaptureRejectsPartialSecretAndNoncanonicalOwner(t *testing.T) {
	defer ClearDNSObservationSource()
	first := testDNSSource()
	if err := SetDNSObservationSource(first); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*DNSObservationSource){
		func(s *DNSObservationSource) { s.OwnerEpoch = "" },
		func(s *DNSObservationSource) {
			s.OwnerEpoch += "0"
			s.OwnerEpoch = strings.Replace(s.OwnerEpoch, ":10", ":01", 1)
		},
		func(s *DNSObservationSource) { s.NetworkContextID = "https://user:secret@host/path" },
		func(s *DNSObservationSource) { s.ArtifactSHA256 = "secret" },
		func(s *DNSObservationSource) { s.DNSEpoch = 0 },
	} {
		bad := first
		mutate(&bad)
		if SetDNSObservationSource(bad) == nil || captureDNSObservationSource(context.Background()) != first {
			t.Fatal("invalid publication accepted or changed previous fence")
		}
	}
}

func TestDNSCaptureConcurrentPublicationCopiesWholeFence(t *testing.T) {
	defer ClearDNSObservationSource()
	first, second := testDNSSource(), testDNSSource()
	second.CaptureID, second.DNSEpoch = strings.Repeat("d", 32), 99
	second.NetworkContextID, second.DNSContextID, _ = DNSObservationContextIDs(second.AndroidNetworkGeneration, second.NetworkGeneration, second.DNSEpoch)
	_ = SetDNSObservationSource(first)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_ = SetDNSObservationSource(second)
				source := captureDNSObservationSource(context.Background())
				if source != first && source != second {
					t.Error("torn source capture")
				}
				_ = SetDNSObservationSource(first)
			}
		}()
	}
	wg.Wait()
}
