package mihomo

import (
	"fmt"
	"hash/maphash"
	"net/netip"
	"testing"
	"time"
)

func TestBackgroundBudgetBoundedAcrossProfilesAndEndpoints(t *testing.T) {
	start := time.Unix(1700000000, 0)
	b := backgroundBudget{seed: maphash.MakeSeed()}
	issue := func(after time.Duration, name, ip string, want bool) {
		t.Helper()
		if b.reserve(start.Add(after), name, ip) != want {
			t.Errorf("unexpected admission at %s, want=%v", after, want)
		}
	}
	issue(0, "a.test", "one", true)
	issue(-time.Second, "b.test", "two", false)
	issue(4*time.Second, "b.test", "two", false)
	issue(5*time.Second, "b.test", "two", true)
	issue(10*time.Second, "a.test", "rotated", false)
	issue(10*time.Second, "other.test", "one", false)
	issue(10*time.Second, "c.test", "three", true)
	issue(59*time.Second, "d.test", "four", false)
	issue(time.Minute, "d.test", "four", true)
	issue(5*time.Minute-time.Nanosecond, "a.test", "one", false)
	issue(5*time.Minute, "a.test", "one", true)
	for i := 0; i < 7; i++ {
		issue(time.Duration(i+6)*time.Minute, fmt.Sprintf("name-%d", i), fmt.Sprintf("ip-%d", i), true)
	}
	issue(time.Hour-time.Nanosecond, "late", "late", false)
	issue(time.Hour, "late", "late", true)
	issue(time.Hour+5*time.Second, "rollover", "rollover", true)
	issue(time.Hour+6*time.Second, "overflow", "overflow", false)
}

func TestBackgroundBudgetTracksSharedPeerAfterMapping(t *testing.T) {
	b := backgroundBudget{seed: maphash.MakeSeed()}
	now := time.Unix(1700000000, 0)
	addr := netip.MustParseAddr("203.0.113.1")
	if b.recordResolved(now, "a.test", addr) || !b.reserve(now, "a.test", "fake-a") ||
		!b.recordResolved(now.Add(time.Millisecond), "a.test", addr) {
		t.Fatal("only a reserved lookup can account for a resolved peer")
	}
	later := now.Add(10 * time.Second)
	if b.reserve(later, "a.test", "fake-b") || b.reserve(later, "b.test", addr.String()) ||
		!b.reserve(later, "b.test", "fake-b") || b.recordResolved(later, "b.test", addr) {
		t.Fatal("a changed mapping or second name evaded the shared address limit")
	}
	if b.reserve(later.Add(time.Minute), "b.test", "fake-c") {
		t.Fatal("an inconclusive lookup must still debit the domain")
	}
	if !b.reserve(now.Add(5*time.Minute), "c.test", "fake-c") ||
		!b.recordResolved(now.Add(5*time.Minute), "c.test", addr) {
		t.Fatal("cooldown extended without a second handshake")
	}
}
