//go:build netpilot_native_composition

package netpilot

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

type compositionUDPPacket struct {
	payload []byte
	local   net.Addr
	reply   chan []byte
	dropped chan struct{}
	once    sync.Once
}

func (p *compositionUDPPacket) Data() []byte        { return p.payload }
func (p *compositionUDPPacket) LocalAddr() net.Addr { return p.local }
func (p *compositionUDPPacket) Drop()               { p.once.Do(func() { close(p.dropped) }) }
func (p *compositionUDPPacket) WriteBack(data []byte, _ net.Addr) (int, error) {
	select {
	case p.reply <- append([]byte(nil), data...):
	default:
	}
	return len(data), nil
}

// Actual loopback SOCKS control and UDP relay; the documentation destination
// is carried on the real SOCKS wire and never installed on an interface.
func compositionUDPRelay(t *testing.T) (net.Listener, *atomic.Int64, *atomic.Int64) {
	t.Helper()
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var associations, requests atomic.Int64
	var mu sync.Mutex
	connections := map[net.Conn]bool{}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := tcp.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			connections[conn] = true
			mu.Unlock()
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				defer c.Close()
				defer func() { mu.Lock(); delete(connections, c); mu.Unlock() }()
				_ = c.SetDeadline(time.Now().Add(10 * time.Second))
				var head [3]byte
				if _, err := io.ReadFull(c, head[:2]); err != nil || head[0] != 5 {
					return
				}
				methods := make([]byte, int(head[1]))
				if _, err := io.ReadFull(c, methods); err != nil {
					return
				}
				if _, err := c.Write([]byte{5, 0}); err != nil {
					return
				}
				if _, err := io.ReadFull(c, head[:]); err != nil || head != [3]byte{5, socks5.CmdUDPAssociate, 0} {
					return
				}
				if _, err := socks5.ReadAddr0(c); err != nil {
					return
				}
				pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
				if err != nil {
					return
				}
				defer pc.Close()
				if _, err := c.Write(append([]byte{5, 0, 0}, socks5.ParseAddrToSocksAddr(pc.LocalAddr())...)); err != nil {
					return
				}
				associations.Add(1)
				done := make(chan struct{})
				go func() {
					defer close(done)
					for {
						wire := make([]byte, 8192)
						n, peer, err := pc.ReadFromUDP(wire)
						if err != nil {
							return
						}
						target, payload, err := socks5.DecodeUDPPacket(wire[:n])
						if err != nil || target.String() != "198.51.100.10:80" {
							continue
						}
						requests.Add(1)
						reply, err := socks5.EncodeUDPPacket(target, append([]byte("matched:"), payload...))
						if err == nil {
							_, _ = pc.WriteToUDP(reply, peer)
						}
					}
				}()
				_, _ = io.Copy(io.Discard, c)
				_ = pc.Close()
				<-done
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = tcp.Close()
		mu.Lock()
		for c := range connections {
			_ = c.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	return tcp, &associations, &requests
}

func tunnelArtifactHostCapabilityForControllerTest() *model.TunnelArtifactHostExecutionCapability {
	yes := true
	return &model.TunnelArtifactHostExecutionCapability{CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid,
		IngressMode: model.TunnelArtifactIngressModeTun,
		Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack,
			DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &yes, StrictRoute: &yes, Stack: "system"},
		RouteAutoDetectInterface: &yes, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}
}

func TestNativeCompositionScopedUDPProductionWorkerIngestsActualReplyOnce(t *testing.T) {
	relay, associations, requests := compositionUDPRelay(t)
	addr := relay.Addr().(*net.TCPAddr)
	yaml := fmt.Sprintf("mode: rule\nproxies:\n  - {name: actual-udp, type: socks5, server: 127.0.0.1, port: %d, udp: true}\nproxy-groups:\n  - {name: Review, type: select, proxies: [actual-udp]}\nrules:\n  - DOMAIN,scope.example,Review\n  - MATCH,REJECT\n", addr.Port)
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	profile, err := svc.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "udp-controller-native.yaml", Content: yaml})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	no := false
	artifact, err := svc.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: profile.ID, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &no, HostExecutionCapability: tunnelArtifactHostCapabilityForControllerTest()})
	if err != nil {
		t.Fatal(err)
	}
	owner := "rm1:" + strings.Repeat("e", 32) + ":1"
	cleanup, err := native.BeginNativeCompositionLab(artifact.ConfigYAML, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	prior := map[string]bool{}
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool { prior[c.ID()] = true; return true })
	t.Cleanup(func() {
		statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
			if !prior[c.ID()] {
				_ = c.Close()
			}
			return true
		})
	})
	catalog, err := svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: owner, ExpectedArtifactSHA256: "sha256:" + artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli()}, newNativeRuntimeCatalogReader())
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	review, err := svc.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{ProfileID: profile.ID, ExpectedStateVersion: catalog.SourceStateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, BindingOrdinal: 0, Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_collection_revision": review.CollectionRevision, "expected_slot_revision": review.SlotRevision, "profile_id": profile.ID, "review_id": review.ReviewID, "review_sha256": review.ReviewSHA256})
	_ = compositionMutation(t, svc, appservice.CoreMutationConfirmEnhancementGrant, payload, 944501)
	config, err = svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	network := &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 2, RouteEpoch: 1}
	plans, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), appservice.RuntimeCatalogPlanRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, NetworkContext: network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := native.InstallRoutePlanSnapshotForOwnerJSON(string(canonical), owner); err != nil {
		t.Fatal(err)
	}
	request := appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: profile.ID, ExpectedStateVersion: plans.SourceStateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, NetworkContext: network}
	result := appservice.RuntimeRoutePlanSnapshotResult{CanonicalPayload: canonical, ProfileID: profile.ID, SourceStateVersion: plans.SourceStateVersion, Snapshot: plans.BaselineSnapshot}
	if err := productionScopedEnhancements.refresh(t.Context(), svc, request, result); err != nil {
		t.Fatal("production actual private refresh", err)
	}
	t.Cleanup(func() {
		productionScopedEnhancements.mu.Lock()
		productionScopedEnhancements.owned = nil
		productionScopedEnhancements.learner = nil
		productionScopedEnhancements.service = nil
		productionScopedEnhancements.clearPending()
		productionScopedEnhancements.mu.Unlock()
	})
	local, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	body := []byte("one actual production-worker UDP payload")
	send := func() {
		p := &compositionUDPPacket{payload: append([]byte(nil), body...), local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
		tunnel.Tunnel.HandleUDPPacket(p, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "scope.example", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80})
		select {
		case reply := <-p.reply:
			if !bytes.Equal(reply, append([]byte("matched:"), body...)) {
				t.Fatal("actual full payload/hash", sha256.Sum256(reply))
			}
		case <-time.After(3 * time.Second):
			t.Fatal("actual UDP response missing")
		}
	}
	send()
	// Do not make diagnostic cache polling itself contend with the first
	// actual Native -> Core notification; this sleep is fixture-only.
	time.Sleep(30 * time.Millisecond)
	var read appservice.RuntimeEnhancementTargetCacheReadResult
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		read, err = svc.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: profile.ID, NowUnixMS: time.Now().UnixMilli()})
		if err == nil && len(read.Entries) == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err != nil || len(read.Entries) != 1 || len(read.Entries[0].Evidence.Records) != 1 {
		t.Fatal("actual wake/worker did not publish matched UDP into Core", read, err)
	}
	record := read.Entries[0].Evidence.Records[0]
	if record.Key.Target.Protocol != routing.TargetUDP || record.Key.Level != routing.TargetEvidenceBidirectional || record.Summary.SuccessCount != 1 || record.Summary.LatencyP50MS != 0 || read.Entries[0].Transfer != nil {
		t.Fatal("worker mislabeled UDP evidence", record)
	}
	before := read.SourceStateVersion
	send()
	time.Sleep(20 * time.Millisecond)
	read, err = svc.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: profile.ID, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || read.SourceStateVersion != before || associations.Load() != 1 || requests.Load() != 2 {
		t.Fatal("same actual association produced new credit/state or replay", read, err, associations.Load(), requests.Load())
	}
	t.Logf("actual public grant -> Native UDP -> shared wake -> production worker -> Core bidirectional only; associations=1 requests=2 bodySHA=%x; not Android/TLS/QUIC/value", sha256.Sum256(body))
}
