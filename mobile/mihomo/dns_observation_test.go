package mihomo

import (
	"context"
	"encoding/json"
	"math"
	"net"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/dns"
	D "github.com/miekg/dns"
)

func TestDNSObservationNativeUDPFailureRecoverySurvivesUnacknowledgedMobileRead(t *testing.T) {
	// The process-wide socket hook requires a live platform for loopback DNS too.
	if err := Init(t.TempDir(), t.TempDir(), testPlatform{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Shutdown() })
	buffer := testDNSBuffer(t, 32)
	previous, previousErr := dnsObservations, dnsObservationInitializationError
	dnsObservations, dnsObservationInitializationError = buffer, nil
	if err := resolver.SetDNSObserver(buffer.offer); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		dnsObservations, dnsObservationInitializationError = previous, previousErr
		_ = resolver.SetDNSObserver(previous.offer)
	})
	var recovered, received atomic.Int32
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	done := make(chan error, 1)
	server := &D.Server{PacketConn: pc, NotifyStartedFunc: func() { close(ready) }, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		received.Add(1)
		reply := new(D.Msg)
		reply.SetReply(q)
		if recovered.Load() == 0 {
			reply.Rcode = D.RcodeNameError
		} else {
			reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 0}, A: net.ParseIP("192.0.2.84")}}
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
	r := dns.NewResolver(dns.Config{Main: []dns.NameServer{{Net: "udp", Addr: pc.LocalAddr().String()}}})
	if _, err := r.LookupIPv4(context.Background(), "mobile-recover.controlled.test"); err == nil {
		t.Fatal("controlled failure did not occur")
	}
	firstJSON, err := ReadDNSObservationsJSON(128)
	if err != nil {
		t.Fatal(err)
	}
	var first dnsBatch
	if err = json.Unmarshal([]byte(firstJSON), &first); err != nil {
		t.Fatal(err)
	}
	recovered.Store(1)
	r.ClearCache()
	ips, err := r.LookupIPv4(context.Background(), "mobile-recover.controlled.test")
	if err != nil || len(ips) != 1 || ips[0].String() != "192.0.2.84" {
		t.Fatalf("native recovery failed: %v %v", ips, err)
	}
	if again, _ := ReadDNSObservationsJSON(1); again != firstJSON {
		t.Fatal("Host delivery retry lost or changed unacknowledged DNS facts")
	}
	ack, _ := json.Marshal(testDNSAck(first))
	if _, err = AckDNSObservationsJSON(string(ack)); err != nil {
		t.Fatal(err)
	}
	secondJSON, err := ReadDNSObservationsJSON(128)
	if err != nil {
		t.Fatal(err)
	}
	var second dnsBatch
	_ = json.Unmarshal([]byte(secondJSON), &second)
	var failure, recovery resolver.DNSObservation
	for _, entry := range first.Entries {
		if o := entry.Observation; o.Phase == "dns_exchange" && o.Stage == "completed" {
			failure = o
		}
	}
	for _, entry := range second.Entries {
		if o := entry.Observation; o.Phase == "dns_exchange" && o.Stage == "completed" {
			recovery = o
		}
	}
	if failure.FailureKind != "rcode_name_error" || recovery.Outcome != "response" || failure.CorrelationKey == "" || failure.CorrelationKey != recovery.CorrelationKey || received.Load() != 2 || second.Status.Dropped != (dnsLoss{}) {
		t.Fatalf("native failure/recovery receipt chain incomplete: failure=%+v recovery=%+v wire=%d status=%+v", failure, recovery, received.Load(), second.Status)
	}
	if strings.Contains(firstJSON, "bound_path") || strings.Contains(firstJSON, "adapter") {
		t.Fatal("DNS facts invented a node binding")
	}
}

func testDNSBuffer(t *testing.T, capacity int) *dnsObservationBuffer {
	t.Helper()
	buffer, err := newDNSObservationBuffer(capacity)
	if err != nil {
		t.Fatal(err)
	}
	return buffer
}
func testDNSEvent(id string) resolver.DNSObservation {
	return resolver.DNSObservation{SchemaVersion: resolver.DNSObservationSchemaVersion, OperationID: id, Stage: "started", Phase: "dns_exchange", DNSObservationTarget: resolver.DNSObservationTarget{Host: "example.com", HostSource: "dns_question", HostConfidence: "observed", Transport: "tcp"}, Addresses: []string{"192.0.2.1", "192.0.2.2"}, Outcome: "pending"}
}
func testDNSAck(batch dnsBatch) dnsAcknowledgement {
	return dnsAcknowledgement{BufferEpoch: batch.BufferEpoch, BatchToken: batch.BatchToken, LastSequence: batch.LastSequence}
}

func TestDNSBufferPeekRetryDoesNotConsumeOrOverwrite(t *testing.T) {
	buffer := testDNSBuffer(t, 3)
	buffer.offer(testDNSEvent("a"))
	buffer.offer(testDNSEvent("b"))
	first, err := buffer.read(1)
	if err != nil {
		t.Fatal(err)
	}
	buffer.offer(testDNSEvent("c"))
	buffer.offer(testDNSEvent("d"))
	again, err := buffer.read(128)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, again) {
		t.Fatal("unacknowledged retry changed batch content or counters")
	}
	buffer.mu.Lock()
	status := buffer.statusLocked()
	buffer.mu.Unlock()
	if status.Retained != 3 || status.Dropped.Capacity != 1 || status.Offered != 4 {
		t.Fatalf("loss counters absent: %+v", status)
	}
	wrong := testDNSAck(first)
	wrong.BatchToken += "forged"
	if _, err = buffer.ack(wrong); err == nil {
		t.Fatal("foreign token consumed retained batch")
	}
	if result, err := buffer.ack(testDNSAck(first)); err != nil || result.Replayed {
		t.Fatalf("ack=%+v err=%v", result, err)
	}
	second, _ := buffer.read(128)
	if len(second.Entries) != 2 || second.Entries[0].Observation.OperationID != "b" || second.Entries[1].Observation.OperationID != "c" {
		t.Fatalf("overwritten retained facts: %+v", second)
	}
	if result, err := buffer.ack(testDNSAck(first)); err != nil || !result.Replayed {
		t.Fatalf("lost ack response could not retry: %+v %v", result, err)
	}
	unchanged, _ := buffer.read(1)
	if !reflect.DeepEqual(second, unchanged) {
		t.Fatal("old repeated ack cleared new pending batch")
	}
	wrong = testDNSAck(second)
	wrong.LastSequence++
	if _, err = buffer.ack(wrong); err == nil {
		t.Fatal("future cursor accepted")
	}
	if _, err = buffer.ack(testDNSAck(second)); err != nil {
		t.Fatal(err)
	}
	empty, _ := buffer.read(1)
	if len(empty.Entries) != 0 || empty.BatchToken != "" || empty.Status.AcknowledgedThrough != 3 {
		t.Fatalf("bad acknowledged cursor: %+v", empty)
	}
}

func TestDNSBufferContentionIsNonblockingAndNotNodeFailure(t *testing.T) {
	buffer := testDNSBuffer(t, 2)
	buffer.mu.Lock()
	returned := make(chan struct{})
	go func() { buffer.offer(testDNSEvent("a")); close(returned) }()
	select {
	case <-returned:
	case <-time.After(time.Second):
		buffer.mu.Unlock()
		t.Fatal("dial observer waited for consumer lock")
	}
	buffer.mu.Unlock()
	invalid := testDNSEvent("bad")
	invalid.Host = strings.Repeat("x", 513)
	buffer.offer(invalid)
	buffer.mu.Lock()
	buffer.nextSequence = math.MaxUint64
	buffer.mu.Unlock()
	buffer.offer(testDNSEvent("overflow"))
	batch, err := buffer.read(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) != 0 || batch.Status.Dropped.Contended != 1 || batch.Status.Dropped.Invalid != 1 || batch.Status.Dropped.SequenceExhausted != 1 || batch.Status.Offered != 3 {
		t.Fatalf("telemetry loss became fabricated facts: %+v", batch)
	}
}

func TestDNSBufferCopiesProducerAndConsumerAddresses(t *testing.T) {
	buffer := testDNSBuffer(t, 2)
	event := testDNSEvent("a")
	buffer.offer(event)
	event.Addresses[0] = "producer-mutated"
	batch, _ := buffer.read(1)
	if batch.Entries[0].Observation.Addresses[0] != "192.0.2.1" {
		t.Fatal("producer changed accepted fact")
	}
	batch.Entries[0].Observation.Addresses[0] = "consumer-mutated"
	retried, _ := buffer.read(1)
	if retried.Entries[0].Observation.Addresses[0] != "192.0.2.1" {
		t.Fatal("consumer changed retry receipt")
	}
}

func TestDNSBufferConcurrentOffersRemainBoundedAndAckExact(t *testing.T) {
	buffer := testDNSBuffer(t, 512)
	var workers sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for n := 0; n < 128; n++ {
				buffer.offer(testDNSEvent("concurrent"))
			}
		}()
	}
	workers.Wait()
	buffer.mu.Lock()
	status := buffer.statusLocked()
	buffer.mu.Unlock()
	if status.Retained > 512 || uint64(status.Retained)+status.Dropped.Capacity+status.Dropped.Contended != 1024 || status.Offered != 1024 {
		t.Fatalf("unbounded or unaccounted offers: %+v", status)
	}
	var expected uint64 = 1
	for {
		batch, err := buffer.read(17)
		if err != nil {
			t.Fatal(err)
		}
		if len(batch.Entries) == 0 {
			break
		}
		for _, entry := range batch.Entries {
			if entry.Sequence != expected {
				t.Fatalf("reordered receipt sequence=%d want=%d", entry.Sequence, expected)
			}
			expected++
		}
		if _, err = buffer.ack(testDNSAck(batch)); err != nil {
			t.Fatal(err)
		}
	}
	if expected != status.LastSequence+1 {
		t.Fatal("ack lost retained records")
	}
}

func TestDNSBufferEpochRejectsOldConsumerReceipt(t *testing.T) {
	first := testDNSBuffer(t, 1)
	first.offer(testDNSEvent("old"))
	old, _ := first.read(1)
	second := testDNSBuffer(t, 1)
	second.offer(testDNSEvent("new"))
	current, _ := second.read(1)
	if old.BufferEpoch == current.BufferEpoch {
		t.Fatal("buffer epoch reused")
	}
	if _, err := second.ack(testDNSAck(old)); err == nil {
		t.Fatal("previous buffer ack cleared new evidence")
	}
	again, _ := second.read(1)
	if !reflect.DeepEqual(current, again) {
		t.Fatal("foreign ack changed current batch")
	}
}

func TestDNSObservationJSONBoundaryRejectsAmbiguousAcks(t *testing.T) {
	if _, err := ReadDNSObservationsJSON(0); err == nil {
		t.Fatal("invalid read limit accepted")
	}
	for _, input := range []string{"{} {}", `{"unknown":true}`, strings.Repeat("x", 1025), `{"buffer_epoch":"old","batch_token":"old:1:1","last_sequence":1}`} {
		if _, err := AckDNSObservationsJSON(input); err == nil {
			t.Fatalf("invalid ack accepted: %q", input)
		}
	}
	status, err := DNSObservationStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var parsed dnsBufferStatus
	if err = json.Unmarshal([]byte(status), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.EvidenceKind != "native_dns_and_pre_match_facts_only" {
		t.Fatal("boundary overclaimed evidence level")
	}
}

func TestDNSBufferBoundsJSONEvenWhenStringsExpand(t *testing.T) {
	buffer := testDNSBuffer(t, 128)
	event := testDNSEvent("escaped")
	event.Host = strings.Repeat("<", 253)
	event.Addresses = make([]string, 16)
	for index := range event.Addresses {
		event.Addresses[index] = strings.Repeat("<", 64)
	}
	for index := 0; index < 100; index++ {
		buffer.offer(event)
	}
	batch, err := buffer.read(128)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) == 0 || len(batch.Entries) >= 100 || len(encoded) > dnsBatchByteLimit || batch.Status.Retained != 100 {
		t.Fatalf("JSON batch unbounded: entries=%d bytes=%d status=%+v", len(batch.Entries), len(encoded), batch.Status)
	}
}

func TestDNSBufferPreservesAndBoundsMappingProvenance(t *testing.T) {
	buffer := testDNSBuffer(t, 4)
	event := testDNSEvent("mapping")
	event.HostSource, event.HostConfidence = "sniffed", "observed"
	event.OriginalIP, event.DestinationIsFakeIP = "198.18.0.4", true
	buffer.offer(event)
	for _, field := range []string{"source", "confidence", "original"} {
		invalid := event
		switch field {
		case "source":
			invalid.HostSource = strings.Repeat("s", 65)
		case "confidence":
			invalid.HostConfidence = strings.Repeat("c", 65)
		case "original":
			invalid.OriginalIP = strings.Repeat("i", 65)
		}
		buffer.offer(invalid)
	}
	batch, err := buffer.read(4)
	if err != nil || len(batch.Entries) != 1 || batch.Status.Dropped.Invalid != 3 {
		t.Fatalf("mapping field bounds absent: %+v %v", batch, err)
	}
	encoded, err := json.Marshal(batch.Entries[0].Observation)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err = json.Unmarshal(encoded, &wire); err != nil {
		t.Fatal(err)
	}
	if wire["host_source"] != "sniffed" || wire["host_confidence"] != "observed" || wire["original_ip"] != "198.18.0.4" || wire["destination_is_fake_ip"] != true {
		t.Fatalf("mapping JSON omitted provenance: %s", encoded)
	}
}
