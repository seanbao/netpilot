//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bytes"
	"net"
	"net/netip"
	"testing"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
)

// Nothing listens at the direct address. Reject one standby in each
// position as well. Neither the order of tied members nor the manual
// selector is evidence of which connection delivered the request.
func TestScopedDirectRefusalUsesAuthorizedBackupOnFirstRequest(t *testing.T) {
	for _, refused := range []string{"none", "US", "HK"} {
		t.Run(refused, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) {
				drainScopedTCPQueueForTest()
				peer := netip.MustParseAddr("8.8.8.8")
				us, hk := newScopedSOCKSFixture(t), newScopedSOCKSFixture(t)
				for name, s := range map[string]*scopedSOCKSFixture{"US": us, "HK": hk} {
					s.mu.Lock()
					s.allowedTCP = map[string]bool{netip.AddrPortFrom(peer, 80).String(): true}
					s.mu.Unlock()
					s.refuseTCP.Store(name == refused)
				}
				port := func(s *scopedSOCKSFixture) uint16 { return s.listener.Addr().(*net.TCPAddr).AddrPort().Port() }
				f := shortRequestMatchFixture(t, "DIRECT", port(hk), port(us))
				planning := scopedEnhancementDNSPlanning(t, f)
				scopedMigrationIngress(t)
				saved := resolver.DefaultHosts
				resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
				t.Cleanup(func() { resolver.DefaultHosts = saved })
				const host = "scope.example"
				if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{peer}}); err != nil {
					t.Fatal(err)
				}
				issueShortBackupPermission(t, f, false)
				_, learner := scopedMigrationRefresh(t, f, planning, nil)
				for i := 1; i <= 8; i++ {
					body, m, err := scopedTCPExchangeDestination(t, host, 80, peer)
					if err != nil || m.RouteScopedExecution == nil || m.RouteOriginalAdapter != "DIRECT" || !bytes.Equal(body, us.body) ||
						us.httpRequests.Load()+hk.httpRequests.Load() != int64(i) || f.outer.Now() != "US" {
						t.Fatalf("visit %d: err=%v, original=%q, requests=%d/%d", i, err, m.RouteOriginalAdapter, us.httpRequests.Load(), hk.httpRequests.Load())
					}
					rows := DrainScopedEnhancementTCPOutcomes(64)
					direct, failed := 0, 0
					terminal := ""
					for _, w := range rows {
						a := w.Facts()
						if a.Kind == "adapter_error" {
							failed++
							if a.CandidateIdentity == a.Query.OriginalCandidateIdentity {
								direct++
							}
						}
						if a.Kind == "transport_closed" {
							if terminal != "" || len(a.AdapterChain) == 0 || a.Selection == nil || a.DownloadBytes == 0 || a.UploadBytes == 0 {
								t.Fatal("missing unique response")
							}
							terminal = a.AdapterChain[0]
							if i == 1 && a.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" {
								t.Fatal("first request did not fall back before sending data")
							}
							t.Logf("visit=%d leaf=%s failures=%d direct=%d lane=%s basis=%s", i, terminal, failed, direct, a.Selection.ActualAttemptLane, a.Selection.RankBasis)
						}
					}
					if terminal != "HK" && terminal != "US" || terminal == refused || direct > 1 || (direct == 1) != (i == 1) {
						t.Fatal("wrong backup or repeated direct failure", i, terminal, direct)
					}
					scopedTransferIngestLiveOriginalRows(t, learner, rows)
				}
			})
		})
	}
}
