package mihomo

import (
	"fmt"
	"maps"
	"testing"
	"time"
)

// The previous admission algorithm is the reference for expiration, scope
// replacement, same-time reference ties and repeated-reference semantics.
func retainNativeTargetByScan(rows map[string]*nativeObservedTargetMatch, incoming *nativeObservedTargetMatch, now time.Time) {
	for ref, old := range rows {
		if old == nil || !now.Before(old.deadline) || old.owner != incoming.owner || old.dns != incoming.dns || old.dns.revoked.Load() {
			delete(rows, ref)
		}
	}
	if len(rows) == maxNativeObservedTargetMatches {
		var oldest *nativeObservedTargetMatch
		for ref, old := range rows {
			if oldest == nil || old.seen.Before(oldest.seen) || old.seen.Equal(oldest.seen) && ref < oldest.reference {
				oldest = old
			}
		}
		delete(rows, oldest.reference)
	}
	rows[incoming.reference] = incoming
}

func TestNativeTargetCaptureEvictionMatchesExpiryAndOldestScan(t *testing.T) {
	table := newNativeTargetMatchTable()
	reference := make(map[string]*nativeObservedTargetMatch)
	owner, dns := &routeAuthorityOwner{}, &dnsCaptureState{}
	now := time.Unix(1_800_000_000, 0)
	retain := func(ref string, seen, deadline time.Time) {
		t.Helper()
		row := &nativeObservedTargetMatch{reference: ref, seen: seen, deadline: deadline, owner: owner, dns: dns}
		retainNativeTargetByScan(reference, row, now)
		table.retain(row, now)
		if !maps.Equal(reference, table.byReference) ||
			table.seen.Len() != len(reference) || table.deadline.Len() != len(reference) {
			t.Fatalf("eviction after %q has a different order or capacity", ref)
		}
		for ref, row := range table.byReference {
			if table.seen.rows[row.orderIndex[nativeTargetBySeen]] != row ||
				table.deadline.rows[row.orderIndex[nativeTargetByDeadline]] != row {
				t.Fatalf("heap index for %q lost its exact row", ref)
			}
		}
	}
	for i := range maxNativeObservedTargetMatches {
		// Concurrent publications need not arrive in observation order.
		seen := now.Add(-time.Duration(i%19) * time.Millisecond)
		deadline := now.Add(20 * time.Second)
		if i == 3 || i == 7 {
			deadline = now.Add(time.Millisecond)
		}
		retain(fmt.Sprintf("match:%03d", i), seen, deadline)
	}
	retain("match:800", now, now.Add(30*time.Second))
	retain("match:075", now, now.Add(30*time.Second)) // replace while saturated
	now = now.Add(time.Millisecond)
	retain("match:801", now, now.Add(30*time.Second)) // expire shorter DNS lifetimes
	for i := 900; i < 1000; i++ {
		retain(fmt.Sprintf("match:%03d", i), now, now.Add(30*time.Second))
	}
	dns.revoked.Store(true)
	dns = &dnsCaptureState{}
	retain("new-dns", now, now.Add(30*time.Second))
	if len(table.byReference) != 1 {
		t.Fatal("recapture retained rows from the revoked source")
	}
	owner = &routeAuthorityOwner{OwnerEpoch: "new"}
	retain("new-owner", now, now.Add(30*time.Second))
	if len(table.byReference) != 1 {
		t.Fatal("replacement retained rows from the retired owner")
	}
}

func BenchmarkNativeTargetCaptureEviction256(b *testing.B) {
	for _, ordered := range []bool{false, true} {
		name := "FullScan"
		if ordered {
			name = "Ordered"
		}
		b.Run(name, func(b *testing.B) {
			table := newNativeTargetMatchTable()
			rows := make(map[string]*nativeObservedTargetMatch, maxNativeObservedTargetMatches)
			var candidates [2 * maxNativeObservedTargetMatches]nativeObservedTargetMatch
			now := time.Unix(1_800_000_000, 0)
			owner, dns := &routeAuthorityOwner{}, &dnsCaptureState{}
			for i := range candidates {
				candidates[i] = nativeObservedTargetMatch{reference: fmt.Sprintf("match:%03d", i), owner: owner, dns: dns, deadline: now.Add(time.Hour)}
			}
			retain := func(i int) {
				row := &candidates[i%len(candidates)]
				row.seen = now.Add(time.Duration(i) * time.Nanosecond)
				if ordered {
					table.retain(row, now)
				} else {
					retainNativeTargetByScan(rows, row, now)
				}
			}
			for i := range maxNativeObservedTargetMatches {
				retain(i)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				retain(maxNativeObservedTargetMatches + i)
			}
		})
	}
}

// Direct index access is confined to tests holding the lifecycle writer lock.
var nativeObservedTargetMatches = nativeTargetMatchRetention.byReference
