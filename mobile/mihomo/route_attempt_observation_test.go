package mihomo

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

func testRouteAttemptBuffer(t *testing.T, capacity int) *routeAttemptObservationBuffer {
	t.Helper()
	buffer, err := newRouteAttemptObservationBuffer(capacity)
	if err != nil {
		t.Fatal(err)
	}
	return buffer
}
func testRouteAttemptEvent(id string) tunnel.RouteAttemptObservation {
	return tunnel.RouteAttemptObservation{SchemaVersion: tunnel.RouteAttemptObservationSchemaVersion, AttemptID: id, Stage: "started", Host: "example.com", Transport: "tcp", CandidateAdapter: "GROUP", AdapterChain: []string{"LEAF", "GROUP"}, DialOutcome: "pending"}
}
func testRouteAttemptAck(batch routeAttemptBatch) routeAttemptAcknowledgement {
	return routeAttemptAcknowledgement{BufferEpoch: batch.BufferEpoch, BatchToken: batch.BatchToken, LastSequence: batch.LastSequence}
}

func TestRouteAttemptBufferPeekRetryDoesNotConsumeOrOverwrite(t *testing.T) {
	buffer := testRouteAttemptBuffer(t, 3)
	buffer.offer(testRouteAttemptEvent("a"))
	buffer.offer(testRouteAttemptEvent("b"))
	first, err := buffer.read(1)
	if err != nil {
		t.Fatal(err)
	}
	buffer.offer(testRouteAttemptEvent("c"))
	buffer.offer(testRouteAttemptEvent("d"))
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
	wrong := testRouteAttemptAck(first)
	wrong.BatchToken += "forged"
	if _, err = buffer.ack(wrong); err == nil {
		t.Fatal("foreign token consumed retained batch")
	}
	if result, err := buffer.ack(testRouteAttemptAck(first)); err != nil || result.Replayed {
		t.Fatalf("ack=%+v err=%v", result, err)
	}
	second, _ := buffer.read(128)
	if len(second.Entries) != 2 || second.Entries[0].Observation.AttemptID != "b" || second.Entries[1].Observation.AttemptID != "c" {
		t.Fatalf("overwritten retained facts: %+v", second)
	}
	if result, err := buffer.ack(testRouteAttemptAck(first)); err != nil || !result.Replayed {
		t.Fatalf("lost ack response could not retry: %+v %v", result, err)
	}
	unchanged, _ := buffer.read(1)
	if !reflect.DeepEqual(second, unchanged) {
		t.Fatal("old repeated ack cleared new pending batch")
	}
	wrong = testRouteAttemptAck(second)
	wrong.LastSequence++
	if _, err = buffer.ack(wrong); err == nil {
		t.Fatal("future cursor accepted")
	}
	if _, err = buffer.ack(testRouteAttemptAck(second)); err != nil {
		t.Fatal(err)
	}
	empty, _ := buffer.read(1)
	if len(empty.Entries) != 0 || empty.BatchToken != "" || empty.Status.AcknowledgedThrough != 3 {
		t.Fatalf("bad acknowledged cursor: %+v", empty)
	}
}

func TestRouteAttemptBufferContentionIsNonblockingAndNotDialFailure(t *testing.T) {
	buffer := testRouteAttemptBuffer(t, 2)
	buffer.mu.Lock()
	returned := make(chan struct{})
	go func() { buffer.offer(testRouteAttemptEvent("a")); close(returned) }()
	select {
	case <-returned:
	case <-time.After(time.Second):
		buffer.mu.Unlock()
		t.Fatal("dial observer waited for consumer lock")
	}
	buffer.mu.Unlock()
	invalid := testRouteAttemptEvent("bad")
	invalid.Host = strings.Repeat("x", 513)
	buffer.offer(invalid)
	buffer.mu.Lock()
	buffer.nextSequence = math.MaxUint64
	buffer.mu.Unlock()
	buffer.offer(testRouteAttemptEvent("overflow"))
	batch, err := buffer.read(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) != 0 || batch.Status.Dropped.Contended != 1 || batch.Status.Dropped.Invalid != 1 || batch.Status.Dropped.SequenceExhausted != 1 || batch.Status.Offered != 3 {
		t.Fatalf("telemetry loss became fabricated facts: %+v", batch)
	}
}

func TestRouteAttemptBufferCopiesProducerAndConsumerChains(t *testing.T) {
	buffer := testRouteAttemptBuffer(t, 2)
	event := testRouteAttemptEvent("a")
	buffer.offer(event)
	event.AdapterChain[0] = "producer-mutated"
	batch, _ := buffer.read(1)
	if batch.Entries[0].Observation.AdapterChain[0] != "LEAF" {
		t.Fatal("producer changed accepted fact")
	}
	batch.Entries[0].Observation.AdapterChain[0] = "consumer-mutated"
	retried, _ := buffer.read(1)
	if retried.Entries[0].Observation.AdapterChain[0] != "LEAF" {
		t.Fatal("consumer changed retry receipt")
	}
}

func TestRouteAttemptBufferConcurrentOffersRemainBoundedAndAckExact(t *testing.T) {
	buffer := testRouteAttemptBuffer(t, 512)
	var workers sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for n := 0; n < 128; n++ {
				buffer.offer(testRouteAttemptEvent("concurrent"))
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
		if _, err = buffer.ack(testRouteAttemptAck(batch)); err != nil {
			t.Fatal(err)
		}
	}
	if expected != status.LastSequence+1 {
		t.Fatal("ack lost retained records")
	}
}

func TestRouteAttemptBufferEpochRejectsOldConsumerReceipt(t *testing.T) {
	first := testRouteAttemptBuffer(t, 1)
	first.offer(testRouteAttemptEvent("old"))
	old, _ := first.read(1)
	second := testRouteAttemptBuffer(t, 1)
	second.offer(testRouteAttemptEvent("new"))
	current, _ := second.read(1)
	if old.BufferEpoch == current.BufferEpoch {
		t.Fatal("buffer epoch reused")
	}
	if _, err := second.ack(testRouteAttemptAck(old)); err == nil {
		t.Fatal("previous buffer ack cleared new evidence")
	}
	again, _ := second.read(1)
	if !reflect.DeepEqual(current, again) {
		t.Fatal("foreign ack changed current batch")
	}
}

func TestRouteAttemptObservationJSONBoundaryRejectsAmbiguousAcks(t *testing.T) {
	if _, err := ReadRouteAttemptObservationsJSON(0); err == nil {
		t.Fatal("invalid read limit accepted")
	}
	for _, input := range []string{"{} {}", `{"unknown":true}`, strings.Repeat("x", 1025), `{"buffer_epoch":"old","batch_token":"old:1:1","last_sequence":1}`} {
		if _, err := AckRouteAttemptObservationsJSON(input); err == nil {
			t.Fatalf("invalid ack accepted: %q", input)
		}
	}
	status, err := RouteAttemptObservationStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var parsed routeAttemptBufferStatus
	if err = json.Unmarshal([]byte(status), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.EvidenceKind != "adapter_transport_facts_only" {
		t.Fatal("boundary overclaimed evidence level")
	}
}

func TestRouteAttemptBufferBoundsJSONEvenWhenAdapterNamesExpand(t *testing.T) {
	buffer := testRouteAttemptBuffer(t, 128)
	event := testRouteAttemptEvent("escaped")
	event.CandidateAdapter = strings.Repeat("<", 512)
	event.OriginalAdapter = event.CandidateAdapter
	event.ActualAdapter = event.CandidateAdapter
	event.CatalogIdentitySHA256 = strings.Repeat("<", 512)
	event.TemplateIdentitySHA256 = strings.Repeat("<", 512)
	event.RuleSpace = strings.Repeat("<", 512)
	event.RuleRevision = strings.Repeat("<", 512)
	event.ProxyRevision = strings.Repeat("<", 512)
	event.RouteSelectionKind = "temporary"
	event.TemporaryRecordID = "ttr1:" + strings.Repeat("a", 32)
	event.TemporaryExecutionIdentitySHA256 = "sha256:" + strings.Repeat("b", 64)
	event.AdapterChain = make([]string, 6)
	for index := range event.AdapterChain {
		event.AdapterChain[index] = event.CandidateAdapter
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
	if len(batch.Entries) == 0 || len(batch.Entries) >= 100 || len(encoded) > routeAttemptBatchByteLimit || batch.Status.Retained != 100 {
		t.Fatalf("JSON batch unbounded: entries=%d bytes=%d status=%+v", len(batch.Entries), len(encoded), batch.Status)
	}
}

func TestRouteAttemptBufferPreservesAndBoundsMappingProvenance(t *testing.T) {
	buffer := testRouteAttemptBuffer(t, 4)
	event := testRouteAttemptEvent("mapping")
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

func TestRouteAttemptBufferPersistentIdentityIsLosslessAndBounded(t *testing.T) {
	buffer := testRouteAttemptBuffer(t, 3)
	event := testRouteAttemptEvent("persistent-buffer")
	event.RouteSelectionKind, event.PersistentRecordID = "persistent", "prr1:"+strings.Repeat("a", 32)
	event.PersistentRecordRevision, event.PersistentRoutesEpoch = math.MaxUint64-1, math.MaxUint64
	event.PersistentExecutionIdentitySHA256 = "sha256:" + strings.Repeat("b", 64)
	buffer.offer(event)
	invalid := event
	invalid.PersistentRecordID = strings.Repeat("a", 513)
	buffer.offer(invalid)
	batch, err := buffer.read(3)
	if err != nil || len(batch.Entries) != 1 || batch.Status.Dropped.Invalid != 1 {
		t.Fatal(batch, err)
	}
	raw, err := json.Marshal(batch)
	var decoded routeAttemptBatch
	if err != nil || json.Unmarshal(raw, &decoded) != nil || !reflect.DeepEqual(decoded.Entries[0].Observation, event) {
		t.Fatal("persistent native event identity changed")
	}
}
