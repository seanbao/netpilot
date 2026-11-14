package mihomo

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

type bulkCloseTracker struct {
	statistic.Tracker
	id    string
	close func() error
}

func TestSlowCloseReportsPendingAndDoesNotBlockReplacementOwner(t *testing.T) {
	catalogReadFixture(t, 0)
	prior := currentRouteAuthorityOwner.Load()
	t.Cleanup(func() { currentRouteAuthorityOwner.Store(prior) })
	epoch := "rm1:" + strings.Repeat("c", 32) + ":1"
	bind := func(epoch string) {
		t.Helper()
		if _, err := BindRouteAuthorityOwnerJSON(epoch, dnsLoadedArtifactSHA256); err != nil {
			t.Fatal(err)
		}
	}
	bind(epoch)
	release := make(chan struct{})
	slow := &bulkCloseTracker{id: "slow"}
	slow.close = func() error {
		statistic.DefaultManager.Leave(slow)
		<-release
		return nil
	}
	fast := &bulkCloseTracker{id: "fast", close: func() error { return nil }}
	statistic.DefaultManager.Join(slow)
	statistic.DefaultManager.Join(fast)
	defer statistic.DefaultManager.Leave(fast)
	batch := closeBatchForOwner(epoch)
	defer func() { close(release); <-batch.Done() }()
	raw, err := CloseActiveConnectionsJSON(epoch)
	var result closeConnectionsResult
	if err != nil || json.Unmarshal([]byte(raw), &result) != nil ||
		result != (closeConnectionsResult{Status: "partial", ClosedCount: 1, PendingCount: 1}) {
		t.Fatalf("slow close result = %s, %v", raw, err)
	}
	if closeBatchForOwner(epoch) != batch {
		t.Fatal("retry started a second batch while a tracker was still closing")
	}
	next := "rm1:" + strings.Repeat("d", 32) + ":1"
	bind(next)
	if closed, failed, pending := closeBatchForOwner(next).Wait(time.Second); closed != 1 || failed != 0 || pending != 0 {
		t.Fatalf("successor close = %d closed, %d failed, %d pending", closed, failed, pending)
	}
}

func (c *bulkCloseTracker) ID() string                   { return c.id }
func (c *bulkCloseTracker) Info() *statistic.TrackerInfo { return nil }
func (c *bulkCloseTracker) Close() error                 { return c.close() }

func TestCloseActiveConnectionsUsesExactOwnerSnapshot(t *testing.T) {
	catalogReadFixture(t, 0)
	prior := currentRouteAuthorityOwner.Load()
	t.Cleanup(func() { currentRouteAuthorityOwner.Store(prior) })
	epoch := "rm1:" + strings.Repeat("a", 32) + ":1"
	next := "rm1:" + strings.Repeat("b", 32) + ":1"
	bind := func(epoch string) {
		t.Helper()
		if _, err := BindRouteAuthorityOwnerJSON(epoch, dnsLoadedArtifactSHA256); err != nil {
			t.Fatal(err)
		}
	}
	check := func(epoch, status string, closed, failed int) {
		t.Helper()
		raw, err := CloseActiveConnectionsJSON(epoch)
		var got closeConnectionsResult
		if err != nil || json.Unmarshal([]byte(raw), &got) != nil || got != (closeConnectionsResult{Status: status, ClosedCount: closed, FailedCount: failed}) {
			t.Fatalf("close result %s, %v; want %s %d/%d", raw, err, status, closed, failed)
		}
	}
	join := func(id string, close func() error) *bulkCloseTracker {
		tracker := &bulkCloseTracker{id: id, close: close}
		statistic.DefaultManager.Join(tracker)
		t.Cleanup(func() { statistic.DefaultManager.Leave(tracker) })
		return tracker
	}
	bind(epoch)
	check(epoch, "closed", 0, 0)
	fail := join("old-failed", func() error { return errors.New("close failed") })
	check(next, "error", 0, 0)
	check("", "error", 0, 0)
	check(epoch, "error", 0, 1)

	var successorCloses int
	old := join("old-success", func() error {
		// Replacement is allowed during Close. Its trackers are outside the captured set.
		bind(next)
		join("new", func() error { successorCloses++; return nil })
		return nil
	})
	check(epoch, "partial", 1, 1)
	check(epoch, "error", 0, 0)
	if successorCloses != 0 {
		t.Fatal("closed a replacement session tracker")
	}
	statistic.DefaultManager.Leave(old)
	statistic.DefaultManager.Leave(fail)
	check(next, "closed", 1, 0)
	if successorCloses != 1 {
		t.Fatal("current owner did not close its tracker")
	}
}
