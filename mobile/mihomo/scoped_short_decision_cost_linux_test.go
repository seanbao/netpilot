//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"testing"
	"time"
)

// A change to the first visit can help both directions or just displace
// cost to the other one. Observe decisions at the origin, not only Rank.
// Each subtest has a separate loopback namespace, database and authorization.
func TestScopedShortDecisionCost(t *testing.T) {
	t.Run("overlap", func(t *testing.T) {
		t.Parallel()
		checkConcurrentOpeningHTTP(t, 15*time.Millisecond, openingBurst)
	})
	t.Run("responsive", func(t *testing.T) {
		t.Parallel()
		inScopedDirectNamespace(t, func(t *testing.T) {
			f, request := shortRequestSites(t, "DIRECT", false, func(_, leaf string) time.Duration {
				if leaf == "DIRECT" {
					return 115 * time.Millisecond
				}
				return 600 * time.Millisecond
			})
			for i := range 3 {
				r := request("one.example")
				t.Logf("visit=%d exit=%s trial=%v wait_ms=%d", i+1, r.leaf, r.explored, r.totalMS)
				if r.leaf != "DIRECT" || r.explored || f.outer.Now() != "US" {
					t.Error("normal timing variation bought a full relay visit")
				}
			}
		})
	})
	// A proxy that keeps its side open after a single small response
	// must not disable a fair comparison. Its first byte remains a lower
	// bound. Neither an idle second nor a large reply is fast delivery.
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run("tail-"+original, func(t *testing.T) {
			t.Parallel()
			inScopedDirectNamespaceFor(t, 110*time.Second, func(t *testing.T) {
				serving := func(path string) bool { return (path == "DIRECT") == (original == "DIRECT") }
				f, request, renew := shortSitesWithTail(t, original, original != "DIRECT", false, func(host, path string) time.Duration {
					if serving(path) && host == "two.example" {
						return 610 * time.Millisecond
					}
					if serving(path) {
						return 900 * time.Millisecond
					}
					return 40 * time.Millisecond
				}, func(_, path string) time.Duration {
					if serving(path) {
						return time.Second
					}
					return 0
				})
				// The first site's single severe wait remains usable after
				// 70 s. The other's original reservation expires. That exact
				// slot needs a second slow visit before it can be reused.
				for i := range 6 {
					if i == 1 {
						for range 7 {
							time.Sleep(10 * time.Second)
							renew()
						}
					}
					for idx, host := range []string{"one.example", "two.example"} {
						r := request(host)
						t.Logf("host=%s visit=%d exit=%s trial=%v first=%d total=%d", host, i+1, r.leaf, r.explored, r.firstMS, r.totalMS)
						// Both reviewed backups are fast. Permit their independent
						// comparison once, but never pay a second cold visit.
						trial := i == idx+1 || original == "DIRECT" && i == idx+3
						if serving(r.leaf) != (i <= idx) || r.explored != trial || f.outer.Now() != "US" {
							t.Error("late close lost a fair comparison or displaced a proven fast exchange")
						}
					}
				}
			})
		})
	}
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run("sparse-"+original, func(t *testing.T) {
			t.Parallel()
			inScopedDirectNamespaceFor(t, 100*time.Second, func(t *testing.T) {
				f, request, renew := shortSitesWithRenewal(t, original, false, false, func(_, leaf string) time.Duration {
					if (leaf == "DIRECT") == (original == "DIRECT") {
						return 850 * time.Millisecond
					}
					return 35 * time.Millisecond
				})
				for i := range 3 {
					if i == 1 {
						// Renew only the allocation leases as the live host does.
						// No user action, new grants or synthetic traffic.
						for range 7 {
							time.Sleep(10 * time.Second)
							renew()
						}
					}
					r := request("one.example")
					t.Logf("visit=%d exit=%s trial=%v wait_ms=%d", i+1, r.leaf, r.explored, r.totalMS)
					if (r.leaf == "DIRECT") == (original == "DIRECT") != (i == 0) || (i == 1 && !r.explored) || f.outer.Now() != "US" {
						t.Error("missed an authorized sparse visit or changed the selector")
					}
				}
			})
		})
	}
}
