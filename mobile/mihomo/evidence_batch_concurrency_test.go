package mihomo

import (
	"reflect"
	"runtime"
	"sync"
	"testing"
)

func offerObservationBurst(offer func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		var workers sync.WaitGroup
		for range 4 {
			workers.Go(func() {
				for range 512 {
					offer()
				}
			})
		}
		workers.Wait()
		close(done)
	}()
	return done
}

func TestDNSConcurrentReadRetryAckAndRingReuse(t *testing.T) {
	b := testDNSBuffer(t, 64)
	observation := testDNSEvent("burst")
	observation.Addresses = []string{"192.0.2.1"}
	b.offer(observation)
	done := offerObservationBurst(func() { b.offer(observation) })
	var acknowledged uint64
	for {
		batch, err := b.read(32)
		if err != nil {
			t.Fatal(err)
		}
		if len(batch.Entries) == 0 {
			select {
			case <-done:
				if b.retained.Load() == 0 {
					if acknowledged == 0 || b.nextSequence != acknowledged {
						t.Fatalf("acknowledged %d of %d retained DNS sequences", acknowledged, b.nextSequence)
					}
					return
				}
			default:
			}
			runtime.Gosched()
			continue
		}
		original := cloneDNSBatch(batch)
		batch.Entries[0].Observation.Addresses[0] = "mutated detached read"
		retry, err := b.read(1)
		if err != nil || !reflect.DeepEqual(original, retry) || retry.FirstSequence != acknowledged+1 {
			t.Fatalf("DNS retry lost exact batch: %#v, %v", retry, err)
		}
		ack := testDNSAck(retry)
		wrong := ack
		wrong.LastSequence++
		if _, err := b.ack(wrong); err == nil {
			t.Fatal("DNS ACK accepted a different sequence")
		}
		if _, err := b.ack(ack); err != nil {
			t.Fatal(err)
		}
		if replay, err := b.ack(ack); err != nil || !replay.Replayed {
			t.Fatalf("DNS exact ACK replay = %#v, %v", replay, err)
		}
		if !reflect.DeepEqual(original, retry) {
			t.Fatal("DNS ring reuse mutated a returned batch")
		}
		acknowledged = ack.LastSequence
	}
}

func TestRouteAttemptConcurrentReadWitnessRetryAckAndRingReuse(t *testing.T) {
	b := testRouteAttemptBuffer(t, 64)
	observation := testRouteAttemptEvent("burst")
	observation.AdapterChain = []string{"original"}
	b.offer(observation)
	done := offerObservationBurst(func() { b.offer(observation) })
	var acknowledged uint64
	for {
		witness, err := b.readWitness(32)
		if err != nil {
			t.Fatal(err)
		}
		if witness == nil {
			select {
			case <-done:
				if b.retained.Load() == 0 {
					if acknowledged == 0 || b.nextSequence != acknowledged {
						t.Fatalf("acknowledged %d of %d retained route sequences", acknowledged, b.nextSequence)
					}
					return
				}
			default:
			}
			runtime.Gosched()
			continue
		}
		facts := witness.Facts()
		detached, err := b.read(1)
		if err != nil || !reflect.DeepEqual(facts, detached) || facts.FirstSequence != acknowledged+1 {
			t.Fatalf("route read lost exact witness: %#v, %v", detached, err)
		}
		detached.Entries[0].Observation.AdapterChain[0] = "mutated detached read"
		retry, err := b.readWitness(1)
		if err != nil || retry.pending != witness.pending || !reflect.DeepEqual(retry.Facts(), facts) {
			t.Fatalf("route retry lost exact batch: %#v, %v", retry, err)
		}
		ack := testRouteAttemptAck(facts)
		wrong := ack
		wrong.BatchToken += ":other"
		if _, err := b.ack(wrong); err == nil {
			t.Fatal("route ACK accepted a different token")
		}
		if _, err := b.ack(ack); err != nil {
			t.Fatal(err)
		}
		if replay, err := b.ack(ack); err != nil || !replay.Replayed {
			t.Fatalf("route exact ACK replay = %#v, %v", replay, err)
		}
		if !reflect.DeepEqual(facts, witness.Facts()) {
			t.Fatal("route ring reuse mutated an existing witness")
		}
		acknowledged = ack.LastSequence
	}
}
