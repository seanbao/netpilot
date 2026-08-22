package mihomo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	R "github.com/metacubex/mihomo/rules"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/tunnel"
)

type catalogReadTestTun struct{ closed bool }

func (t *catalogReadTestTun) Close() error { t.closed = true; return nil }

func catalogReadFixture(t *testing.T, count int) *catalogReadTestTun {
	t.Helper()
	oldRules, oldRuleProviders, oldProxies, oldProviders, oldMode := tunnel.Rules(), tunnel.RuleProviders(), tunnel.Proxies(), tunnel.Providers(), tunnel.Mode()
	operations.Lock()
	state.mu.Lock()
	oldInitialized, oldLoaded, oldTun, oldPlatform := state.initialized, state.configLoaded, state.tun, state.platform
	tun := &catalogReadTestTun{}
	state.initialized, state.configLoaded, state.tun, state.platform = true, true, tun, testPlatform{}
	state.mu.Unlock()
	oldRead, oldArtifact, oldRuntime := currentRouteAuthorityRead, dnsLoadedArtifactSHA256, dnsRuntimeToken
	currentRouteAuthorityRead = nil
	noteDNSLoadedArtifact("actual fixture artifact bytes")
	dnsRuntimeToken = freshDNSRuntimeToken()
	operations.Unlock()
	t.Cleanup(func() {
		operations.Lock()
		state.mu.Lock()
		state.initialized, state.configLoaded, state.tun, state.platform = oldInitialized, oldLoaded, oldTun, oldPlatform
		state.mu.Unlock()
		currentRouteAuthorityRead, dnsLoadedArtifactSHA256, dnsRuntimeToken = oldRead, oldArtifact, oldRuntime
		operations.Unlock()
		tunnel.UpdateRules(oldRules, nil, oldRuleProviders)
		tunnel.UpdateProxies(oldProxies, oldProviders)
		tunnel.SetMode(oldMode)
	})
	tunnel.SetMode(tunnel.Rule)
	tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": adapter.NewProxy(outbound.NewDirect())}, nil)
	rows := make([]C.Rule, count)
	for i := range rows {
		rows[i] = RC.NewMatch("DIRECT")
	}
	tunnel.UpdateRules(rows, nil, nil)
	return tun
}

func TestCatalogReadFixtureRestoresExactPlatformAndProtectsLiveSockets(t *testing.T) {
	// A retained host TUN is a live lifecycle fixture even after an earlier
	// test has installed the process-stable hook and retired its platform.
	// Preserve the exact earlier platform; do not clear or replace that hook.
	priorPlatform := &testPlatform{}
	operations.Lock()
	state.mu.Lock()
	oldPlatform := state.platform
	state.platform = priorPlatform
	state.mu.Unlock()
	operations.Unlock()
	t.Cleanup(func() {
		operations.Lock()
		state.mu.Lock()
		state.platform = oldPlatform
		state.mu.Unlock()
		operations.Unlock()
	})
	t.Run("live_fixture", func(t *testing.T) {
		catalogReadFixture(t, 0)
		state.mu.RLock()
		_, livePlatform := state.platform.(testPlatform)
		state.mu.RUnlock()
		if !livePlatform {
			t.Fatal("retained live fixture did not install its host platform")
		}
		packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer packet.Close()
		raw, err := packet.(syscall.Conn).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		if err := protectSocket("udp4", packet.LocalAddr().String(), raw); err != nil {
			t.Fatalf("live fixture protection rejected actual host socket: %v", err)
		}
	})
	state.mu.RLock()
	restored := state.platform == priorPlatform
	state.mu.RUnlock()
	if !restored {
		t.Fatal("fixture cleanup did not restore the exact previous platform")
	}
}

func readCatalogHeader(t *testing.T) (string, routeAuthorityReadHeader) {
	t.Helper()
	raw, err := BeginRouteAuthorityCatalogReadJSON()
	if err != nil {
		t.Fatal(err)
	}
	var header routeAuthorityReadHeader
	if err := json.Unmarshal([]byte(raw), &header); err != nil {
		t.Fatal(err)
	}
	return raw, header
}

func TestCatalogTransportPagesHaveExactBytesAndSourceWithoutNativeWrites(t *testing.T) {
	tun := catalogReadFixture(t, 300)
	before := ruleauthority.Read()
	raw, header := readCatalogHeader(t)
	if header.BindingCount != 300 || header.RuleObjectCount != 300 || !header.Complete || header.OmittedRuleCount != 0 || len(header.Pages) < 3 {
		t.Fatalf("invalid complete catalog header: %+v", header)
	}
	if !ruleauthority.Current(before) || tun.closed {
		t.Fatal("capture changed native configuration or closed the TUN")
	}
	var rows, bytes uint32
	for _, descriptor := range header.Pages {
		page, err := ReadRouteAuthorityCatalogPageJSON(header.CaptureID, int32(descriptor.Offset))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256([]byte(page))
		if descriptor.Offset != rows || uint32(len(page)) != descriptor.SizeBytes || descriptor.SHA256 != "sha256:"+hex.EncodeToString(digest[:]) || len(page) > RouteAuthorityReadMaxPageBytes {
			t.Fatal("page bytes differ from the captured manifest")
		}
		var decoded routeAuthorityReadPage
		if err := json.Unmarshal([]byte(page), &decoded); err != nil {
			t.Fatal(err)
		}
		if uint32(len(decoded.Rows)) != descriptor.Count || decoded.CaptureID != header.CaptureID || decoded.Offset != rows {
			t.Fatal("page identity changed")
		}
		for _, row := range decoded.Rows {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(row, &fields); err != nil {
				t.Fatal(err)
			}
			if string(fields["dependencies"]) != "[]" {
				t.Fatal("complete empty dependency set must be an array for the strict Host decoder")
			}
		}
		again, err := ReadRouteAuthorityCatalogPageJSON(header.CaptureID, int32(descriptor.Offset))
		if err != nil || again != page {
			t.Fatal("read did not replay frozen bytes")
		}
		rows += descriptor.Count
		bytes += descriptor.SizeBytes
	}
	if rows != header.BindingCount || bytes != header.TotalPageBytes {
		t.Fatal("pagination omitted or duplicated rows")
	}
	if final, err := ValidateRouteAuthorityCatalogReadJSON(header.CaptureID); err != nil || final != raw {
		t.Fatal("final validation changed header")
	}
	if _, err := ReadRouteAuthorityCatalogPageJSON(header.CaptureID, 1); err == nil {
		t.Fatal("interior offset accepted")
	}
}

func TestCatalogTransportRejectsProviderPublicationWithoutAutoRecapture(t *testing.T) {
	catalogReadFixture(t, 2)
	_, header := readCatalogHeader(t)
	end := ruleauthority.Begin(ruleauthority.Rules)
	if _, err := ReadRouteAuthorityCatalogPageJSON(header.CaptureID, 0); !errors.Is(err, errRouteAuthorityReadStale) {
		t.Fatal("in-progress provider swap remained readable")
	}
	end()
	if _, err := ValidateRouteAuthorityCatalogReadJSON(header.CaptureID); !errors.Is(err, errRouteAuthorityReadStale) {
		t.Fatal("completed provider swap revived capture")
	}
	_, newer := readCatalogHeader(t)
	if newer.CaptureID == header.CaptureID || newer.Source == header.Source {
		t.Fatal("new capture reused stale identity")
	}
	if _, err := ReadRouteAuthorityCatalogPageJSON(header.CaptureID, 0); !errors.Is(err, errRouteAuthorityReadStale) {
		t.Fatal("old cursor implicitly started a new capture")
	}
}

func TestCatalogTransportFencesLoadedArtifactRuntimeAndActualTunInstance(t *testing.T) {
	for _, mutation := range []string{"artifact", "runtime", "tun", "stopped"} {
		t.Run(mutation, func(t *testing.T) {
			catalogReadFixture(t, 1)
			_, header := readCatalogHeader(t)
			operations.Lock()
			switch mutation {
			case "artifact":
				noteDNSLoadedArtifact("new actual artifact")
			case "runtime":
				dnsRuntimeToken = freshDNSRuntimeToken()
			case "tun":
				state.mu.Lock()
				state.tun = &catalogReadTestTun{}
				state.mu.Unlock()
			case "stopped":
				state.mu.Lock()
				state.tun = nil
				state.mu.Unlock()
			}
			operations.Unlock()
			if _, err := ValidateRouteAuthorityCatalogReadJSON(header.CaptureID); !errors.Is(err, errRouteAuthorityReadStale) {
				t.Fatalf("%s failed to invalidate capture: %v", mutation, err)
			}
		})
	}
}

func TestCatalogTransportCountsObjectsWithNoAdapterBindings(t *testing.T) {
	catalogReadFixture(t, 0)
	subs := map[string][]C.Rule{"empty": {}}
	outer, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "empty", nil, subs)
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateRules([]C.Rule{outer}, subs, nil)
	_, header := readCatalogHeader(t)
	if header.RuleObjectCount != 1 || header.BindingCount != 0 || len(header.Pages) != 0 || !header.Complete {
		t.Fatalf("invented rows or lost real object count: %+v", header)
	}
}

func TestCatalogTransportRejectsOverBudgetWholeReadAndInvalidIdentity(t *testing.T) {
	catalogReadFixture(t, 1)
	_, header := readCatalogHeader(t)
	for _, id := range []string{"", strings.Repeat("f", 31), strings.Repeat("F", 32), "../catalog"} {
		if _, err := ValidateRouteAuthorityCatalogReadJSON(id); err == nil {
			t.Fatal("invalid capture identity accepted")
		}
	}
	if _, err := ReadRouteAuthorityCatalogPageJSON(header.CaptureID, -1); err == nil {
		t.Fatal("negative page offset accepted")
	}
	// Stay within the native descriptor's adapter-name limit so this control
	// reaches the independent encoded transport budget, not native inspection.
	name := strings.Repeat("a", 256)
	tunnel.UpdateProxies(map[string]C.Proxy{name: adapter.NewProxy(outbound.NewDirectWithOption(outbound.DirectOption{Name: name}))}, nil)
	rows := make([]C.Rule, tunnel.MaxRouteAuthorityRules)
	for i := range rows {
		rows[i] = RC.NewMatch(name)
	}
	tunnel.UpdateRules(nil, map[string][]C.Rule{strings.Repeat("s", 508): rows}, nil)
	if _, err := BeginRouteAuthorityCatalogReadJSON(); !errors.Is(err, errRouteAuthorityReadCapacity) {
		t.Fatalf("oversized transport did not reject the whole capture: %v", err)
	}
	if _, err := ValidateRouteAuthorityCatalogReadJSON(header.CaptureID); !errors.Is(err, errRouteAuthorityReadStale) {
		t.Fatal("failed read revived old cursor")
	}
}

func TestCatalogTransportConcurrentNativePublicationNeverYieldsMixedCapture(t *testing.T) {
	catalogReadFixture(t, 130)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			end := ruleauthority.Begin(ruleauthority.Proxies)
			end()
		}
	}()
	for i := 0; i < 60; i++ {
		raw, err := BeginRouteAuthorityCatalogReadJSON()
		if err != nil {
			if !errors.Is(err, errRouteAuthorityReadStale) && !errors.Is(err, tunnel.ErrRouteAuthorityChanged) {
				t.Fatal(err)
			}
			continue
		}
		var header routeAuthorityReadHeader
		if err := json.Unmarshal([]byte(raw), &header); err != nil {
			t.Fatal(err)
		}
		if final, err := ValidateRouteAuthorityCatalogReadJSON(header.CaptureID); err == nil && final != raw {
			t.Fatal("mixed capture passed final validation")
		}
	}
	wg.Wait()
}
