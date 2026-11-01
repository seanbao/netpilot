package mihomo

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

type bulkCloseTracker struct {
	statistic.Tracker
	id    string
	close func() error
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
		if err != nil || json.Unmarshal([]byte(raw), &got) != nil || got != (closeConnectionsResult{status, closed, failed}) {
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
