package mihomo

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestSelectorControlKeepsOrdinaryObservations(t *testing.T) {
	apply := func(t *testing.T, f enhancementGrantNativeFixture, member string) {
		t.Helper()
		receipt := selectGroupForTest(t, f.catalog.Catalog.Source.OwnerEpoch, "Inner", member, false, false, false)
		if f.inner.Now() != member || !slices.Equal(receipt.AppliedGroups, []string{"Inner"}) || receipt.ClosedConnections != 0 {
			t.Fatalf("unexpected live selector result: %+v current=%s", receipt, f.inner.Now())
		}
	}
	t.Run("yaml observation and retained owner", func(t *testing.T) {
		ordinarySelectorSourceActual(t, false, false, false, apply)
	})
	t.Run("capacity failure preserves selection", func(t *testing.T) {
		ordinarySelectorSourceActual(t, false, true, false, apply)
	})
}

func TestSelectorControlResetGroupAndAll(t *testing.T) {
	content := strings.Replace(enhancementGrantNativeYAML, "name: Review, type: select, proxies:", "name: Review, type: select, default-selected: DIRECT, proxies:", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, content)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	receipt := selectGroupForTest(t, owner, "Review", "ignored", true, false, false)
	if f.outer.Now() != "DIRECT" || f.inner.Now() != "local-proxy" || !slices.Equal(receipt.AppliedGroups, []string{"Review"}) {
		t.Fatalf("group reset did not restore YAML default: %+v Review=%s Inner=%s", receipt, f.outer.Now(), f.inner.Now())
	}
	selectGroupForTest(t, owner, "Review", "Inner", false, false, false)
	selectGroupForTest(t, owner, "Inner", "DIRECT", false, false, false)
	receipt = selectGroupForTest(t, owner, "", "", false, true, false)
	if f.outer.Now() != "DIRECT" || f.inner.Now() != "local-proxy" || !slices.IsSorted(receipt.AppliedGroups) ||
		!slices.Contains(receipt.AppliedGroups, "Inner") || !slices.Contains(receipt.AppliedGroups, "Review") || slices.Contains(receipt.AppliedGroups, "DIRECT") {
		t.Fatalf("reset all did not restore configured and first-member defaults: %+v Review=%s Inner=%s", receipt, f.outer.Now(), f.inner.Now())
	}
}

func TestSelectorControlClosesOnlyMatchingTrackers(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	manager := statistic.DefaultManager
	track := func(chain ...string) (statistic.Tracker, net.Conn) {
		t.Helper()
		client, peer := net.Pipe()
		proxies := tunnel.Proxies()
		conn := outbound.NewConn(client, proxies[chain[0]].Adapter())
		for _, name := range chain[1:] {
			conn.AppendToChains(proxies[name].Adapter())
		}
		tracker := statistic.NewTCPTracker(conn, manager, &C.Metadata{}, nil, 0, 0, false)
		t.Cleanup(func() {
			if manager.Get(tracker.ID()) != nil {
				_ = tracker.Close()
			}
			_ = peer.Close()
		})
		return tracker, peer
	}
	matching, matchingPeer := track("DIRECT", "Inner")
	nested, nestedPeer := track("DIRECT", "Inner", "Review")
	direct, _ := track("DIRECT")
	otherGroup, _ := track("DIRECT", "Review")

	receipt := selectGroupForTest(t, owner, "Inner", "DIRECT", false, false, false)
	if receipt.ClosedConnections != 0 || manager.Get(matching.ID()) == nil || manager.Get(nested.ID()) == nil {
		t.Fatal("a default switch closed existing connections", receipt)
	}
	receipt = selectGroupForTest(t, owner, "Inner", "", true, false, true)
	if receipt.ClosedConnections != 2 || manager.Get(direct.ID()) != direct || manager.Get(otherGroup.ID()) != otherGroup {
		t.Fatal("selector closure affected unrelated connections", receipt)
	}
	for _, pair := range []struct {
		tracker statistic.Tracker
		peer    net.Conn
	}{{matching, matchingPeer}, {nested, nestedPeer}} {
		if manager.Get(pair.tracker.ID()) != nil {
			t.Fatal("matching tracker remained live", pair.tracker.ID())
		}
		_ = pair.peer.SetWriteDeadline(time.Now().Add(time.Second))
		if _, err := pair.peer.Write([]byte{1}); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal("matching tracker socket was not closed", err)
		}
	}
}

func TestSelectorControlStaleOwnerFailsClosed(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	oldChoice := f.inner.Now()
	oldAuthority, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplySelectorGroupSelectionJSON(owner+"-stale", "Inner", "DIRECT", false, false, true); !errors.Is(err, errRouteAuthorityReadStale) {
		t.Fatalf("stale owner error = %v", err)
	}
	if _, err := ApplySelectorGroupSelectionJSON(owner, "DIRECT", "DIRECT", false, false, false); err == nil {
		t.Fatal("a non-selector proxy accepted a selection")
	}
	if _, err := ApplySelectorGroupSelectionJSON(owner, "Inner", "missing", false, false, false); err == nil {
		t.Fatal("an unavailable member accepted a selection")
	}
	current, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil || current != oldAuthority || f.inner.Now() != oldChoice {
		t.Fatal("rejected request changed the selection or catalog")
	}
}

func TestSelectorControlReplaysValidOverrides(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	ClearRouteAuthorityOwner(f.catalog.Catalog.Source.OwnerEpoch)
	encoded, err := ApplyInitialSelectorOverridesJSON(`{"Review":"DIRECT","Inner":"DIRECT","missing":"DIRECT","DIRECT":"missing"}`)
	if got := selectorTestReceipt(t, encoded, err); !slices.Equal(got.AppliedGroups, []string{"Inner", "Review"}) || got.ClosedConnections != 0 {
		t.Fatalf("replay receipt = %+v", got)
	}
	encoded, err = ApplyInitialSelectorOverridesJSON(`{"Inner":"missing"}`)
	if got := selectorTestReceipt(t, encoded, err); len(got.AppliedGroups) != 0 || f.inner.Now() != "DIRECT" || f.outer.Now() != "DIRECT" {
		t.Fatalf("invalid replay changed a valid choice: %+v", got)
	}
}

func selectGroupForTest(t *testing.T, owner, group, member string, reset, resetAll, closeExisting bool) selectorSelectionReceipt {
	t.Helper()
	encoded, err := ApplySelectorGroupSelectionJSON(owner, group, member, reset, resetAll, closeExisting)
	return selectorTestReceipt(t, encoded, err)
}

func selectorTestReceipt(t *testing.T, encoded string, err error) selectorSelectionReceipt {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	var receipt selectorSelectionReceipt
	if err := json.Unmarshal([]byte(encoded), &receipt); err != nil {
		t.Fatal(err)
	}
	return receipt
}
