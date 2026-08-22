//go:build linux && netpilot_datagram_lab

package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

const ordinaryUDPSourceCapacityEnv = "NETPILOT_ORDINARY_UDP_SOURCE_CAPACITY_DIR"

// Actual client sockets -> actual ingress socket -> native-only SOCKS UDP ->
// independent origin ACK. Each child has fresh native tables and only lo, so
// no private registry population or user network/configuration is involved.
func TestOrdinaryUDPSourceCapacityHardBoundaries(t *testing.T) {
	if mode := os.Getenv("NETPILOT_ORDINARY_UDP_SOURCE_CAPACITY_CHILD"); mode != "" {
		count := 1
		if mode == "saturated" {
			count = tunnel.MaxRouteScopedUDPAssociations + 1
		} else if mode != "baseline" {
			t.Fatal("unknown isolated capacity mode")
		}
		runOrdinaryUDPSourceCapacityBoundary(t, mode, count)
		return
	}
	for _, mode := range []string{"baseline", "saturated"} {
		t.Run(mode, func(t *testing.T) {
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
exec "$@"`, "native-only-udp-capacity", executable, "-test.run=^TestOrdinaryUDPSourceCapacityHardBoundaries$", "-test.v", "-test.timeout=65s")
			command.Env = append(os.Environ(), "NETPILOT_ORDINARY_UDP_SOURCE_CAPACITY_CHILD="+mode)
			output, err := command.CombinedOutput()
			if root := os.Getenv(ordinaryUDPSourceCapacityEnv); root != "" {
				if !filepath.IsAbs(root) || filepath.Clean(root) != root {
					t.Fatal("clean absolute fresh evidence root required")
				}
				ordinarySixWrite(t, root, mode+"-native.log", output)
			}
			if err != nil {
				t.Fatalf("actual %s native UDP source boundary: %v\n%s", mode, err, output)
			}
			t.Logf("%s", output)
		})
	}
}

type ordinaryUDPSourceCapacityReceipt struct {
	ID, ClientSource, ACKFrom, OriginSource string
	PayloadSHA256, ACKSHA256                string
}

func ordinaryUDPSourceCapacityFDCount(t *testing.T) int {
	t.Helper()
	files, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal("actual FD inventory", err)
	}
	return len(files)
}

func ordinaryUDPSourceCapacityPayload(mode, phase string, index int, client *net.UDPConn) []byte {
	return []byte(fmt.Sprintf("ordinary-source-capacity:%s:%s:%d:%s", mode, phase, index, client.LocalAddr()))
}

func ordinaryUDPSourceCapacityExchange(t *testing.T, client *net.UDPConn, front net.PacketConn, body []byte) ([]byte, net.Addr, error) {
	t.Helper()
	if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	n, err := client.WriteTo(body, front.LocalAddr())
	if err != nil || n != len(body) {
		t.Fatal("actual one original client send", n, len(body), err)
	}
	buffer := make([]byte, 1024)
	n, from, err := client.ReadFrom(buffer)
	return append([]byte(nil), buffer[:n]...), from, err
}

func ordinaryUDPSourceCapacityOriginPeer(t *testing.T, origin *scopedUDPEchoFixture, index int, body []byte) string {
	t.Helper()
	origin.mu.Lock()
	defer origin.mu.Unlock()
	if index < 0 || index >= len(origin.sha) || len(origin.sources) != len(origin.sha) || origin.sha[index] != sha256.Sum256(body) {
		t.Fatal("independent actual origin did not receive this complete unique payload", index, len(origin.sha))
	}
	return origin.sources[index]
}

func runOrdinaryUDPSourceCapacityBoundary(t *testing.T, mode string, count int) {
	var limits syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limits); err != nil {
		t.Fatal("actual FD limit", err)
	}
	needed := uint64(8*count + 128)
	if limits.Cur < needed {
		t.Fatalf("real socket capacity prerequisite unavailable: NOFILE=%d conservative_needed=%d", limits.Cur, needed)
	}
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		t.Fatal("isolated loopback-only namespace required", interfaces, err)
	}
	baseFD := ordinaryUDPSourceCapacityFDCount(t)
	started := time.Now()
	a, b := newScopedUDPRelayFixture(t), newScopedUDPRelayFixture(t)
	originA, originB := newScopedUDPEchoFixture(t, "udp4", "A:"), newScopedUDPEchoFixture(t, "udp4", "B:")
	peer := netip.MustParseAddrPort("198.51.100.10:80")
	a.allowed[peer.String()], b.allowed[peer.String()] = originA.pc.LocalAddr().(*net.UDPAddr), originB.pc.LocalAddr().(*net.UDPAddr)
	unused := newScopedSOCKSFixture(t)
	_, aPort, _ := net.SplitHostPort(a.tcp.Addr().String())
	_, bPort, _ := net.SplitHostPort(b.tcp.Addr().String())
	yaml := strings.Replace(scopedSOCKSYAML(t, unused), "proxy-groups:\n", fmt.Sprintf("  - {name: native-a, type: socks5, server: 127.0.0.1, port: %s, udp: true}\n  - {name: native-b, type: socks5, server: 127.0.0.1, port: %s, udp: true}\nproxy-groups:\n", aPort, bPort), 1)
	yaml = strings.Replace(yaml, "rules:\n  - DOMAIN,direct.example,DIRECT\n  - DOMAIN,blocked.example,REJECT\n  - MATCH,Review", "rules:\n  - DOMAIN,capacity-b.example,native-b\n  - DOMAIN,capacity-a.example,native-a\n  - DOMAIN,capacity-blocked.example,REJECT\n  - MATCH,REJECT", 1)
	if !strings.Contains(yaml, "DOMAIN,capacity-b.example,native-b") {
		t.Fatal("native-only source fixture template mismatch")
	}
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || len(grants.Slots) != 0 || !ScopedEnhancementExecutionRegistryEmpty() {
		t.Fatal("native-only prerequisite: no enhancement grant/actor", err)
	}
	scopedMigrationIngress(t)
	frontB := datagramIngress(t, "capacity-b.example", peer)
	frontA := datagramIngress(t, "capacity-a.example", peer)
	frontReject := datagramIngress(t, "capacity-blocked.example", peer)
	clients := make([]*net.UDPConn, 0, count)
	originalPeers := make([]string, 0, count)
	receipts := make([]ordinaryUDPSourceCapacityReceipt, 0, count)
	sources, originSources := map[string]bool{}, map[string]bool{}
	priorTrackers := map[string]bool{}
	statistic.DefaultManager.Range(func(tr statistic.Tracker) bool { priorTrackers[tr.ID()] = true; return true })
	defer func() {
		statistic.DefaultManager.Range(func(tr statistic.Tracker) bool {
			if !priorTrackers[tr.ID()] {
				_ = tr.Close()
			}
			return true
		})
		for _, client := range clients {
			_ = client.Close()
		}
		t.Logf("actual owned client/UDP trackers closed mode=%s count=%d elapsed=%s FD_after_client_close=%d", mode, len(clients), time.Since(started), ordinaryUDPSourceCapacityFDCount(t))
	}()
	for index := 0; index < count; index++ {
		if time.Since(started) >= 30*time.Second {
			t.Fatalf("real socket set did not fit unchanged helper TCP50s/nativeUDP60s window: established=%d elapsed=%s", len(receipts), time.Since(started))
		}
		client, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal("real distinct client source socket", index, err)
		}
		clients = append(clients, client)
		if sources[client.LocalAddr().String()] {
			t.Fatal("actual held source socket was reused", client.LocalAddr())
		}
		sources[client.LocalAddr().String()] = true
		body := ordinaryUDPSourceCapacityPayload(mode, "held", index, client)
		ack, from, err := ordinaryUDPSourceCapacityExchange(t, client, frontB, body)
		if err != nil || !bytes.Equal(ack, append([]byte("B:"), body...)) || from.String() != frontB.LocalAddr().String() {
			t.Fatal("real complete native-only B ACK", index, err, from, string(ack))
		}
		originPeer := ordinaryUDPSourceCapacityOriginPeer(t, originB, index, body)
		if originSources[originPeer] {
			t.Fatal("different actual native source borrowed an older origin socket", index, originPeer)
		}
		originSources[originPeer] = true
		originalPeers = append(originalPeers, originPeer)
		receipts = append(receipts, ordinaryUDPSourceCapacityReceipt{ID: fmt.Sprint(index), ClientSource: client.LocalAddr().String(), ACKFrom: from.String(), OriginSource: originPeer, PayloadSHA256: fmt.Sprintf("%x", sha256.Sum256(body)), ACKSHA256: fmt.Sprintf("%x", sha256.Sum256(ack))})
	}
	b.mu.Lock()
	heldControls := len(b.connections)
	b.mu.Unlock()
	if b.associations.Load() != int64(count) || b.forwarded.Load() != int64(count) || originB.requests.Load() != int64(count) || heldControls != count || len(sources) != count || len(originSources) != count {
		t.Fatal("count lacks actual association/TCP-custody/origin/source ACK support", count, b.associations.Load(), b.forwarded.Load(), originB.requests.Load(), heldControls)
	}
	fdHeld := ordinaryUDPSourceCapacityFDCount(t)
	t.Logf("actual native-only capacity established mode=%s clients=%d unique_origin_sockets=%d live_SOCKS_controls=%d SOCKS_associations=%d complete_ACKs=%d FD_base=%d FD_held=%d NOFILE=%d elapsed=%s grants=0 enhanced_actors=0", mode, count, len(originSources), heldControls, b.associations.Load(), len(receipts), baseFD, fdHeld, limits.Cur, time.Since(started))
	last := clients[len(clients)-1]
	beforeRejectA, beforeRejectB := originA.requests.Load(), originB.requests.Load()
	rejectBody := ordinaryUDPSourceCapacityPayload(mode, "new-REJECT", count-1, last)
	if err := last.SetDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if n, err := last.WriteTo(rejectBody, frontReject.LocalAddr()); err != nil || n != len(rejectBody) {
		t.Fatal("actual REJECT client send", n, err)
	}
	rejectBuffer := make([]byte, 1024)
	rejectN, rejectFrom, rejectErr := last.ReadFrom(rejectBuffer)
	rejectDeltaA, rejectDeltaB := originA.requests.Load()-beforeRejectA, originB.requests.Load()-beforeRejectB
	if rejectN != 0 || rejectErr == nil || rejectDeltaA != 0 || rejectDeltaB != 0 {
		t.Errorf("new REJECT bypassed original policy at actual source %d: reply=%q from=%v read_error=%v A_delta=%d B_delta=%d", count, rejectBuffer[:rejectN], rejectFrom, rejectErr, rejectDeltaA, rejectDeltaB)
	}
	beforeA, beforeB := originA.requests.Load(), originB.requests.Load()
	differentBody := ordinaryUDPSourceCapacityPayload(mode, "new-native-A", count-1, last)
	differentACK, differentFrom, differentErr := ordinaryUDPSourceCapacityExchange(t, last, frontA, differentBody)
	differentDeltaA, differentDeltaB := originA.requests.Load()-beforeA, originB.requests.Load()-beforeB
	if differentErr != nil || !bytes.Equal(differentACK, append([]byte("A:"), differentBody...)) || differentFrom.String() != frontA.LocalAddr().String() || differentDeltaA != 1 || differentDeltaB != 0 {
		t.Errorf("new different original proxy borrowed native B at actual source %d: reply=%q from=%v read_error=%v A_delta=%d B_delta=%d", count, differentACK, differentFrom, differentErr, differentDeltaA, differentDeltaB)
	}
	for _, index := range []int{0, count - 1} {
		body := ordinaryUDPSourceCapacityPayload(mode, "old-B-after-boundaries", index, clients[index])
		before := int(originB.requests.Load())
		ack, from, err := ordinaryUDPSourceCapacityExchange(t, clients[index], frontB, body)
		if err != nil || !bytes.Equal(ack, append([]byte("B:"), body...)) || from.String() != frontB.LocalAddr().String() || ordinaryUDPSourceCapacityOriginPeer(t, originB, before, body) != originalPeers[index] || b.associations.Load() != int64(count) {
			t.Error("held original B changed socket, duplicated/replayed or lost complete ACK", index, err)
		}
	}
	if time.Since(started) >= 30*time.Second {
		t.Fatal("boundary checks exceeded unchanged original resource lifetime margin")
	}
	grants, err = f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || len(grants.Slots) != 0 || !ScopedEnhancementExecutionRegistryEmpty() || unused.tcpConnects.Load() != 0 || unused.udpAssociations.Load() != 0 {
		t.Fatal("ordinary experiment created/used enhancement or fixture Review actors", err)
	}
	proof := map[string]any{"mode": mode, "namespace": "user+network loopback only", "source_count": count, "real_sources": receipts, "live_SOCKS_controls": heldControls, "SOCKS_B_associations": b.associations.Load(), "SOCKS_A_associations": a.associations.Load(), "FD_base": baseFD, "FD_held": fdHeld, "NOFILE": limits.Cur, "elapsed_ns": time.Since(started).Nanoseconds(), "grant_slots": len(grants.Slots), "enhanced_registry_empty": ScopedEnhancementExecutionRegistryEmpty(), "REJECT_reply": string(rejectBuffer[:rejectN]), "REJECT_origin_A_delta": rejectDeltaA, "REJECT_origin_B_delta": rejectDeltaB, "different_proxy_reply": string(differentACK), "different_proxy_read_error": fmt.Sprint(differentErr), "different_proxy_origin_A_delta": differentDeltaA, "different_proxy_origin_B_delta": differentDeltaB, "old_B_origin_sources": originalPeers}
	if root := os.Getenv(ordinaryUDPSourceCapacityEnv); root != "" {
		data, err := json.MarshalIndent(proof, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		ordinarySixWrite(t, root, mode+"-proof.json", data)
	}
	t.Logf("actual hard-boundary mode=%s source=%d REJECT_reply=%q different_original_reply=%q old_B_associations=%d elapsed=%s (host native ingress; not Android/VPN)", mode, count, rejectBuffer[:rejectN], differentACK, b.associations.Load(), time.Since(started))
}
