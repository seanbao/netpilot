//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
)

// Hold the original SOCKS acknowledgement open. Subsequent plain HTTP
// requests are independent payloads. Exactly one may measure DIRECT.
func TestScopedConcurrentOpeningHTTP(t *testing.T) {
	for _, gap := range []time.Duration{65 * time.Millisecond, 160 * time.Millisecond} {
		t.Run(gap.String(), func(t *testing.T) {
			checkConcurrentOpeningHTTP(t, gap, openingDialing)
		})
	}
}

// A relay may acknowledge the tunnel immediately, long before the origin
// answers. The same three independent requests should still have one
// opportunity to compare paths while the original read is outstanding.
func TestScopedConcurrentOpeningHTTPAfterProxyConnect(t *testing.T) {
	checkConcurrentOpeningHTTP(t, 120*time.Millisecond, openingConnected)
}

// The mobile worker normally publishes the adapter return before the
// next app socket arrives. That receipt proves a dial, not a first byte.
func TestScopedConcurrentOpeningHTTPAfterWorkerDrain(t *testing.T) {
	checkConcurrentOpeningHTTP(t, 175*time.Millisecond, openingRecorded)
}

// A second public GET can arrive well after the cold burst, before
// the prior socket closes. A current blocked read is still observable.
func TestScopedConcurrentOpeningHTTPWhileFetchBlocked(t *testing.T) {
	checkConcurrentOpeningHTTP(t, 6100*time.Millisecond, openingRecorded)
}

// Refreshing an unchanged grant replaces its allocation capability. The
// authenticated socket is only evidence, not authority for the next dial.
func TestScopedConcurrentOpeningHTTPAcrossRenewal(t *testing.T) {
	checkConcurrentOpeningHTTP(t, 6100*time.Millisecond, openingRenewed)
}

// Identical permissions saved again after an explicit revoke are a
// different grant. Even the same live endpoint cannot supply a shortcut.
func TestScopedConcurrentOpeningHTTPAfterRegrant(t *testing.T) {
	checkConcurrentOpeningHTTP(t, 6100*time.Millisecond, openingReissued)
}

type openingCheckpoint uint8

const (
	openingBurst openingCheckpoint = iota
	openingDialing
	openingConnected
	openingRecorded
	openingRenewed
	openingReissued
)

func checkConcurrentOpeningHTTP(t *testing.T, gap time.Duration, checkpoint openingCheckpoint) {
	afterConnect := checkpoint >= openingConnected
	inScopedDirectNamespace(t, func(t *testing.T) {
		drainScopedTCPQueueForTest()
		defer drainScopedTCPQueueForTest()
		const name = "one.example"
		addr := netip.MustParseAddr("8.8.8.8")
		listener, err := net.Listen("tcp4", net.JoinHostPort(addr.String(), "0"))
		if err != nil {
			t.Fatal(err)
		}
		port := uint16(listener.Addr().(*net.TCPAddr).Port)
		var direct atomic.Int32
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { direct.Add(1); fmt.Fprint(w, "direct") })}
		go server.Serve(listener)
		t.Cleanup(func() { _ = server.Close() })
		slow := newScopedSOCKSFixture(t)
		standby := newScopedSOCKSFixture(t)
		gate, release := make(chan struct{}, 1), make(chan struct{})
		defer close(release)
		slow.mu.Lock()
		slow.allowedTCP = map[string]bool{fmt.Sprintf("%s:%d", name, port): true, listener.Addr().String(): true}
		if afterConnect {
			slow.bodyChunkSize = len(slow.body)
			slow.bodyChunkInterval = max(700*time.Millisecond, gap+400*time.Millisecond)
		} else {
			slow.beforeTCPReply = func() {
				select {
				case gate <- struct{}{}:
				default:
				}
				select {
				case <-release:
				case <-time.After(1500 * time.Millisecond):
				}
			}
		}
		slow.mu.Unlock()
		f := shortRequestMatchFixture(t, "Review", uint16(standby.listener.Addr().(*net.TCPAddr).Port), uint16(slow.listener.Addr().(*net.TCPAddr).Port))
		planning := scopedEnhancementDNSPlanning(t, f)
		scopedMigrationIngress(t)
		old := resolver.DefaultHosts
		resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
		t.Cleanup(func() { resolver.DefaultHosts = old })
		if err := resolver.DefaultHosts.Insert(name, resolver.HostValue{IPs: []netip.Addr{addr}}); err != nil {
			t.Fatal(err)
		}
		issueProxyRulePermissions(t, f, 0, true, true, true)
		original, learner := scopedMigrationRefresh(t, f, planning, nil)
		type response struct {
			data []byte
			m    *C.Metadata
			err  error
		}
		replies := make(chan response, 3)
		call := func() {
			body, m, err := scopedTCPExchangeWithTimeout(t, context.Background(), name, port, addr, gap+3*time.Second)
			replies <- response{body, m, err}
		}
		go call()
		if afterConnect {
			deadline := time.Now().Add(2 * time.Second)
			for slow.httpRequests.Load() == 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if slow.httpRequests.Load() != 1 || slow.tcpConnects.Load() != 1 {
				t.Fatal("the first request did not reach the origin through its proxy")
			}
		} else {
			select {
			case <-gate:
			case <-time.After(3 * time.Second):
				t.Fatal("no original dial")
			}
		}
		if checkpoint >= openingRecorded {
			// The origin can observe the bytes just before the writer
			// publishes its acknowledgement. Require that precise record
			// while the origin is still blocked, without sleeping for a reply.
			limit := time.Now().Add(250 * time.Millisecond)
			rows := DrainScopedEnhancementTCPOutcomes(64)
			for len(rows) == 0 && time.Now().Before(limit) {
				time.Sleep(time.Millisecond)
				rows = DrainScopedEnhancementTCPOutcomes(64)
			}
			if len(rows) != 1 || rows[0].Facts().Kind != "adapter_return" {
				t.Fatal("missing independent original adapter receipt", len(rows))
			}
			scopedTransferIngestLiveOriginalRows(t, learner, rows)
		}
		if checkpoint == openingReissued {
			scopedUDPActualRevoke(t, f, original.private.core.Leases()[0])
			issueProxyRulePermissionsWithID(t, f, 0, true, true, true, 64111)
		}
		if checkpoint >= openingRenewed {
			replacement, _ := scopedMigrationRefresh(t, f, planning, original)
			if !replacement.Installed() || original.Installed() {
				t.Fatal("did not replace the original allocation authority")
			}
		}
		time.Sleep(gap)
		go call()
		if checkpoint == openingBurst {
			// The second request owns a distinct pending socket. Do not
			// let goroutine scheduling manufacture a second observation.
			select {
			case <-gate:
			case <-time.After(500 * time.Millisecond):
				t.Fatal("no second original dial")
			}
		}
		go call()
		for range 3 {
			r := <-replies
			if r.err != nil || r.m.RouteScopedExecution == nil || !bytes.Equal(r.data, slow.body) && string(r.data) != "direct" {
				t.Fatal("incomplete response", r.err, len(r.data))
			}
			t.Logf("direct=%t basis=%s detail=%s", string(r.data) == "direct", r.m.RouteSelectionBasis, r.m.RouteSelectionDetail)
			if checkpoint == openingBurst && string(r.data) == "direct" && r.m.RouteSelectionDetail != "early_review" && r.m.RouteSelectionDetail != "opening" {
				t.Error("missing observed comparison")
			}
		}
		wantDirect := int32(1)
		if checkpoint == openingReissued {
			wantDirect = 0
		}
		if direct.Load() != wantDirect || slow.httpRequests.Load() != 3-int64(wantDirect) || standby.httpRequests.Load() != 0 {
			t.Fatalf("unexpected HTTP requests direct=%d original=%d standby=%d", direct.Load(), slow.httpRequests.Load(), standby.httpRequests.Load())
		}
	})
}
