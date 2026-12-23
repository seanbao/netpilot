package appservice

import (
	"context"
	"testing"
	"time"
)

// Core timing-model regression, not a native/VPN reproduction. The existing
// trusted reader delegates its original Read once and retains all original
// catalog/capture/source validators. No Current return or opaque lease is forged.
func TestTemporaryScopedColdCaptureUsesPostReadIssuanceClock(t *testing.T) {
	for _, name := range []string{"fresh_after_call_start", "future_issued", "expired_at_post_read", "clock_rollback", "cancelled_read"} {
		t.Run(name, func(t *testing.T) {
			service, request, _, reader := temporaryScopedFixture(t, nil)
			t.Cleanup(func() { _ = service.Close() })
			q := temporaryScopedCollectionRequest(t, service, request)
			store := service.stateStore()
			baseMS := max(time.Now().UnixMilli(), store.enhancementRuntimeClockUnixMS,
				store.runtimeTemporaryTargetClockUnixMS.Load(), store.state.EnhancementGrants.ClockUnixMS) + 10
			base := time.UnixMilli(baseMS)
			clockNow := base
			clockCalls, readCalls := 0, 0
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			beforeSourceChecks := reader.sourceCalls.Load()
			reader.onMetadataRead = func() {
				readCalls++
				// This is this trusted producer's NEW metadata issuance, not an old
				// capture/lease renewal. Its ordinary Read below returns the graph.
				reader.graph.IssuedAtUnixMS = baseMS + 1
				reader.graph.ValidUntilUnixMS = baseMS + 100
				clockNow = base.Add(2 * time.Millisecond)
				switch name {
				case "future_issued":
					reader.graph.IssuedAtUnixMS = baseMS + 3
				case "expired_at_post_read":
					reader.graph.ValidUntilUnixMS = baseMS + 2
				case "clock_rollback":
					reader.graph.IssuedAtUnixMS = baseMS - 1
					clockNow = base.Add(-2 * time.Millisecond)
				case "cancelled_read":
					cancel()
				}
			}
			collection, err := service.prepareRuntimeTemporaryTargetScopedStateCollection(ctx, q, func() time.Time {
				clockCalls++
				return clockNow
			})
			t.Logf("Core once-clock model: first_ms=%d issued_ms=%d post_read_ms=%d valid_until_ms=%d clock_calls=%d read_calls=%d original_source_checks=%d error=%v",
				baseMS, reader.graph.IssuedAtUnixMS, clockNow.UnixMilli(), reader.graph.ValidUntilUnixMS, clockCalls, readCalls,
				reader.sourceCalls.Load()-beforeSourceChecks, err)
			if readCalls != 1 {
				t.Fatal("original capture read was skipped or retried", readCalls)
			}
			if name == "fresh_after_call_start" {
				if err != nil || collection == nil {
					t.Fatal("legally fresh capture issued during one original Read must be admitted using post-read clock", err)
				}
				if collection.private == nil || collection.private.binding.IssuedAtUnixMS < reader.graph.IssuedAtUnixMS ||
					collection.private.binding.IssuedAtUnixMS > clockNow.UnixMilli() || len(collection.private.leases) != 0 ||
					reader.sourceCalls.Load() == beforeSourceChecks {
					t.Fatal("fresh issuance omitted source validation or claimed pre-capture empty custody")
				}
			} else if err == nil || collection != nil {
				t.Fatal("future/expired/rollback/cancelled capture acquired opaque collection", name)
			}
		})
	}
}
