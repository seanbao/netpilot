package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	G "github.com/metacubex/mihomo/adapter/outboundgroup"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
)

func TestPrivateEnhancementReviewSessionsDoNotPublishOrRenew(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	operations.Lock()
	catalogID := currentRouteAuthorityRead.header.CaptureID
	operations.Unlock()
	if _, err := BeginRouteNativeInspectionReadJSON(catalogID); err != nil {
		t.Fatal(err)
	}
	operations.Lock()
	global, oldHeader := currentRouteNativeInspection, currentRouteNativeInspection.header
	operations.Unlock()
	first, firstState := newEnhancementReviewNativePort()
	second, secondState := newEnhancementReviewNativePort()
	firstRaw, err := first.InspectionBegin(catalogID)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := second.InspectionBegin(catalogID)
	if err != nil || secondRaw == firstRaw {
		t.Fatal("new review reused old native issuance", err)
	}
	operations.Lock()
	firstHeader, secondHeader := firstState.session.Load().header, secondState.session.Load().header
	unchanged := currentRouteNativeInspection == global && currentRouteNativeInspection.header.IssuedAtUnixMS == oldHeader.IssuedAtUnixMS && currentRouteNativeInspection.header.ValidUntilUnixMS == oldHeader.ValidUntilUnixMS
	operations.Unlock()
	if !unchanged || firstHeader.CaptureID == secondHeader.CaptureID || firstHeader.ValidUntilUnixMS-firstHeader.IssuedAtUnixMS != 30_000 || secondHeader.ValidUntilUnixMS-secondHeader.IssuedAtUnixMS != 30_000 {
		t.Fatal("private review changed execution slot or fixed native lifetime")
	}
	if actual, err := first.InspectionValidate(firstHeader.CaptureID, catalogID); err != nil || actual != firstRaw {
		t.Fatal("independent new review changed the first fixed review", err)
	}
	if _, err := first.InspectionBegin(catalogID); err == nil {
		t.Fatal("same review factory renewed its native issuance")
	}
	if _, err := first.InspectionPage(global.header.CaptureID, 0); err == nil {
		t.Fatal("private read borrowed the global slot")
	}
	failed, failedState := newEnhancementReviewNativePort()
	if _, err := failed.InspectionBegin(strings.Repeat("9", 32)); err == nil {
		t.Fatal("foreign parent acquired a review")
	}
	if _, err := failed.InspectionBegin(catalogID); err == nil || failedState.session.Load() != nil {
		t.Fatal("failed acquisition was retried as a new native review")
	}
	f.inner.ForceSet("DIRECT")
	if _, err := first.InspectionValidate(firstHeader.CaptureID, catalogID); err == nil {
		t.Fatal("changed native source retained a private review")
	}
	f.inner.ForceSet("local-proxy")
	if _, err := first.InspectionValidate(firstHeader.CaptureID, catalogID); err == nil {
		t.Fatal("native source ABA revived an old review")
	}
}

func nativeInspectionReadFixture(t *testing.T, count int) routeAuthorityReadHeader {
	t.Helper()
	catalogReadFixture(t, 1)
	operations.Lock()
	oldSlot, oldOwner := currentRouteNativeInspection, currentRouteAuthorityOwner.Load()
	currentRouteNativeInspection = nil
	operations.Unlock()
	t.Cleanup(func() {
		operations.Lock()
		currentRouteNativeInspection = oldSlot
		currentRouteAuthorityOwner.Store(oldOwner)
		operations.Unlock()
	})
	if count > 1 {
		ps := map[string]C.Proxy{}
		for i := 0; i < count; i++ {
			ps[strings.Repeat("x", i+1)] = adapter.NewProxy(outbound.NewDirect())
		}
		tunnel.UpdateProxies(ps, nil)
	}
	if _, err := BindRouteAuthorityOwnerJSON("rm1:"+strings.Repeat("a", 32)+":1", dnsLoadedArtifactSHA256); err != nil {
		t.Fatal(err)
	}
	_, catalog := readCatalogHeader(t)
	return catalog
}

func nativeInspectionReadHeader(t *testing.T, catalogID string) (string, routeNativeInspectionHeader) {
	t.Helper()
	raw, err := BeginRouteNativeInspectionReadJSON(catalogID)
	if err != nil {
		t.Fatal(err)
	}
	var header routeNativeInspectionHeader
	if err := json.Unmarshal([]byte(raw), &header); err != nil {
		t.Fatal(err)
	}
	return raw, header
}

func TestNativeInspectionTransportPairsActualCatalogOwnerAndFrozenBytes(t *testing.T) {
	catalog := nativeInspectionReadFixture(t, 150)
	before := ruleauthority.Read()
	start := time.Now()
	raw, header := nativeInspectionReadHeader(t, catalog.CaptureID)
	finished := time.Now()
	if !header.Complete || header.IncompleteObjectCount != 0 || header.ObjectCount != 150 || len(header.Pages) < 2 ||
		header.CatalogCaptureID != catalog.CaptureID || header.Source != catalog.Source || header.OwnerEpoch != "rm1:"+strings.Repeat("a", 32)+":1" || !ruleauthority.Current(before) {
		t.Fatalf("unfaithful native header: %+v", header)
	}
	if header.IssuedAtUnixMS < start.UnixMilli() || header.IssuedAtUnixMS > finished.UnixMilli() ||
		header.ValidUntilUnixMS-header.IssuedAtUnixMS != routeNativeInspectionReadLifetime.Milliseconds() ||
		header.IssuedAtUnixMS != currentRouteNativeInspection.created.UnixMilli() || header.ValidUntilUnixMS != currentRouteNativeInspection.deadline.UnixMilli() {
		t.Fatal("native issuance/deadline was not frozen from the original session")
	}
	var count, size uint32
	for _, descriptor := range header.Pages {
		page, err := ReadRouteNativeInspectionPageJSON(header.CaptureID, int32(descriptor.Offset))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(page))
		if descriptor.Offset != count || descriptor.SizeBytes != uint32(len(page)) || descriptor.SHA256 != "sha256:"+hex.EncodeToString(sum[:]) {
			t.Fatal("page differs from manifest")
		}
		var parsed routeNativeInspectionPage
		if err := json.Unmarshal([]byte(page), &parsed); err != nil {
			t.Fatal(err)
		}
		if parsed.CaptureID != header.CaptureID || parsed.Offset != count || uint32(len(parsed.Rows)) != descriptor.Count {
			t.Fatal("page identity/count changed")
		}
		if again, err := ReadRouteNativeInspectionPageJSON(header.CaptureID, int32(descriptor.Offset)); err != nil || again != page {
			t.Fatal("page bytes not frozen")
		}
		count += descriptor.Count
		size += descriptor.SizeBytes
	}
	if count != header.ObjectCount || size != header.TotalPageBytes {
		t.Fatal("incomplete page assembly")
	}
	if got, err := ValidateRouteNativeInspectionReadJSON(header.CaptureID, catalog.CaptureID); err != nil || got != raw {
		t.Fatal("final validation changed header")
	}
	if _, err := ReadRouteNativeInspectionPageJSON(header.CaptureID, 1); err == nil {
		t.Fatal("accepted interior page offset")
	}
}

func TestNativeInspectionTransportExactOwnerCatalogSourceAndExpiryNeverRevive(t *testing.T) {
	for _, mutation := range []string{"source-aba", "owner-aba", "catalog", "artifact", "runtime", "tun", "expiry", "deadline-extension", "created-in-future"} {
		t.Run(mutation, func(t *testing.T) {
			catalog := nativeInspectionReadFixture(t, 1)
			_, header := nativeInspectionReadHeader(t, catalog.CaptureID)
			slot := currentRouteNativeInspection
			switch mutation {
			case "source-aba":
				end := ruleauthority.Begin(ruleauthority.Proxies)
				end()
			case "owner-aba":
				ClearRouteAuthorityOwner(header.OwnerEpoch)
				if _, err := BindRouteAuthorityOwnerJSON(header.OwnerEpoch, dnsLoadedArtifactSHA256); err != nil {
					t.Fatal(err)
				}
			case "catalog":
				readCatalogHeader(t)
			case "artifact":
				operations.Lock()
				noteDNSLoadedArtifact("different fixture artifact")
				operations.Unlock()
			case "runtime":
				operations.Lock()
				dnsRuntimeToken = freshDNSRuntimeToken()
				operations.Unlock()
			case "tun":
				state.mu.Lock()
				state.tun = &catalogReadTestTun{}
				state.mu.Unlock()
			case "expiry":
				operations.Lock()
				slot.deadline = time.Now().Add(-time.Second)
				operations.Unlock()
			case "deadline-extension":
				operations.Lock()
				slot.deadline = slot.deadline.Add(time.Hour)
				operations.Unlock()
			case "created-in-future":
				operations.Lock()
				slot.created = slot.created.Add(time.Hour)
				slot.deadline = slot.created.Add(routeNativeInspectionReadLifetime)
				slot.header.IssuedAtUnixMS = slot.created.UnixMilli()
				slot.header.ValidUntilUnixMS = slot.deadline.UnixMilli()
				operations.Unlock()
			}
			if _, err := ValidateRouteNativeInspectionReadJSON(header.CaptureID, catalog.CaptureID); !errors.Is(err, errRouteAuthorityReadStale) {
				t.Fatalf("%s remained current: %v", mutation, err)
			}
			if !slot.revoked.Load() {
				t.Fatal("invalid read slot was not permanently retired")
			}
			operations.Lock()
			slot.deadline = time.Now().Add(time.Hour)
			operations.Unlock()
			if _, err := ReadRouteNativeInspectionPageJSON(header.CaptureID, 0); !errors.Is(err, errRouteAuthorityReadStale) {
				t.Fatal("deadline rollback revived retired slot")
			}
		})
	}
}

type nativeInspectionOpaqueProxy struct{ C.Proxy }

func (*nativeInspectionOpaqueProxy) Name() string        { return "opaque" }
func (*nativeInspectionOpaqueProxy) Type() C.AdapterType { return C.Socks5 }

func TestNativeInspectionTransportUnknownIsExplicitAndCannotReplaceSlotByBadRequest(t *testing.T) {
	catalog := nativeInspectionReadFixture(t, 1)
	_, first := nativeInspectionReadHeader(t, catalog.CaptureID)
	for _, id := range []string{"", "caller-json", strings.Repeat("b", 32)} {
		if _, err := BeginRouteNativeInspectionReadJSON(id); err == nil {
			t.Fatal("bad catalog accepted")
		}
	}
	if _, err := ValidateRouteNativeInspectionReadJSON(first.CaptureID, catalog.CaptureID); err != nil {
		t.Fatal("failed Begin replaced current valid slot")
	}
	tunnel.UpdateProxies(map[string]C.Proxy{"opaque": &nativeInspectionOpaqueProxy{}}, nil)
	_, newCatalog := readCatalogHeader(t)
	_, unknown := nativeInspectionReadHeader(t, newCatalog.CaptureID)
	if unknown.Complete || unknown.IncompleteObjectCount != 1 || unknown.ObjectCount != 1 {
		t.Fatal("opaque name/type became trustworthy facts")
	}
	if _, err := ValidateRouteNativeInspectionReadJSON(first.CaptureID, catalog.CaptureID); !errors.Is(err, errRouteAuthorityReadStale) {
		t.Fatal("old capture silently refreshed")
	}
}

func TestNativeInspectionTrustedReaderUsesActualOrderedGroupAndOwner(t *testing.T) {
	nativeInspectionReadFixture(t, 1)
	direct, fallback := adapter.NewProxy(outbound.NewDirect()), adapter.NewProxy(outbound.NewCompatible())
	leaf, err := adapter.ParseProxy(map[string]any{"type": "socks5", "name": "local-proxy", "server": "127.0.0.1", "port": 12345, "udp": true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = leaf.Close() })
	members := []C.Proxy{leaf, direct}
	hc := AP.NewHealthCheck(members, "", 1000, 0, true, nil)
	pd, err := AP.NewCompatibleProvider("actual-members", members, hc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pd.Close() })
	selector, err := G.NewSelector(G.GroupCommonOption{Name: "actual-select"}, G.SelectorOption{DefaultSelected: "local-proxy"}, fallback, []P.ProxyProvider{pd})
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": direct, "actual-select": adapter.NewProxy(selector)}, nil)
	reader := runtimecatalog.NewReader(runtimecatalog.NativePort{Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON, Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
		InspectionBegin: BeginRouteNativeInspectionReadJSON, InspectionPage: ReadRouteNativeInspectionPageJSON, InspectionValidate: ValidateRouteNativeInspectionReadJSON})
	catalog, err := reader.ReadRuntimeRouteCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	trusted := reader.(appservice.RuntimeEnhancementCaptureReader)
	graph, err := trusted.ReadRuntimeEnhancementCapture(context.Background(), catalog.CaptureID, catalog.Publication)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]appservice.RuntimeEnhancementObject{}
	var group appservice.RuntimeEnhancementObject
	for _, row := range graph.Objects {
		rows[row.ObjectID] = row
		if row.Name == "actual-select" {
			group = row
		}
	}
	if !graph.Complete || graph.CatalogCaptureID != catalog.CaptureID || graph.Publication != catalog.Publication || group.RawSelected != "local-proxy" || group.SelectionMode != "selector" ||
		len(group.EffectiveMembers) != 2 || rows[group.EffectiveMembers[0]].Name != "local-proxy" || rows[group.EmptyFallbackID].Direction != "direct" {
		t.Fatal("trusted reader lost actual order/manual/chain direction")
	}
	if graph.IssuedAtUnixMS != currentRouteNativeInspection.header.IssuedAtUnixMS || graph.ValidUntilUnixMS != currentRouteNativeInspection.header.ValidUntilUnixMS ||
		graph.ValidUntilUnixMS-graph.IssuedAtUnixMS != routeNativeInspectionReadLifetime.Milliseconds() {
		t.Fatal("typed reader did not retain the actual native time bounds")
	}
	graph.Objects[0].Name = "caller-mutated"
	again, err := trusted.ReadRuntimeEnhancementCapture(context.Background(), catalog.CaptureID, catalog.Publication)
	if err != nil || again.Objects[0].Name == "caller-mutated" || again.IssuedAtUnixMS != graph.IssuedAtUnixMS || again.ValidUntilUnixMS != graph.ValidUntilUnixMS {
		t.Fatal("trusted graph aliases public result")
	}
	if err := trusted.ValidateRuntimeEnhancementCapture(context.Background(), again.CaptureID, catalog.CaptureID, catalog.Publication); err != nil {
		t.Fatal(err)
	}
	selector.ForceSet("DIRECT")
	selector.ForceSet("local-proxy")
	if err := trusted.ValidateRuntimeEnhancementCapture(context.Background(), again.CaptureID, catalog.CaptureID, catalog.Publication); err == nil {
		t.Fatal("reader credited manual A-B-A")
	}
}

func TestNativeInspectionActualConfigParserAndTrustedComposition(t *testing.T) {
	nativeInspectionReadFixture(t, 1)
	// Fixture-only credentials and loopback endpoints. Parse does not Initial,
	// probe, dial, start a TUN or use the user's private subscription/VPS.
	const source = `mode: rule
proxies:
  - {name: vless-fixture, type: vless, server: 127.0.0.1, port: 12345, uuid: 11111111-1111-4111-8111-111111111111, udp: true}
  - {name: anytls-fixture, type: anytls, server: 127.0.0.1, port: 12345, password: fixture-only, udp: true}
  - {name: hysteria2-fixture, type: hysteria2, server: 127.0.0.1, port: 12345, password: fixture-only}
  - {name: chained-fixture, type: socks5, server: 127.0.0.1, port: 12345, udp: true, dialer-proxy: DIRECT}
proxy-groups:
  - {name: Auto, type: url-test, proxies: [vless-fixture, anytls-fixture, hysteria2-fixture], url: 'http://127.0.0.1:9/check', interval: 300, lazy: true}
  - {name: Proxy, type: select, proxies: [Auto, vless-fixture, DIRECT]}
  - {name: Final, type: select, proxies: [Proxy]}
rules:
  - DOMAIN,direct.example,DIRECT
  - DOMAIN,blocked.example,REJECT
  - MATCH,Final
`
	parsed, err := nativeconfig.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, pd := range parsed.Providers {
			if closer, ok := pd.(interface{ Close() error }); ok {
				_ = closer.Close()
			}
		}
		for _, proxy := range parsed.Proxies {
			_ = proxy.Close()
		}
	})
	tunnel.SetMode(tunnel.Rule)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	operations.Lock()
	noteDNSLoadedArtifact(source)
	operations.Unlock()
	if _, err := BindRouteAuthorityOwnerJSON("rm1:"+strings.Repeat("b", 32)+":2", dnsLoadedArtifactSHA256); err != nil {
		t.Fatal(err)
	}
	reader := runtimecatalog.NewReader(runtimecatalog.NativePort{Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON, Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
		InspectionBegin: BeginRouteNativeInspectionReadJSON, InspectionPage: ReadRouteNativeInspectionPageJSON, InspectionValidate: ValidateRouteNativeInspectionReadJSON})
	catalog, err := reader.ReadRuntimeRouteCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	graph, err := reader.(appservice.RuntimeEnhancementCaptureReader).ReadRuntimeEnhancementCapture(context.Background(), catalog.CaptureID, catalog.Publication)
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]appservice.RuntimeEnhancementObject{}
	for _, row := range graph.Objects {
		nodes[row.Name] = row
	}
	for _, name := range []string{"vless-fixture", "anytls-fixture", "hysteria2-fixture", "chained-fixture"} {
		row := nodes[name]
		if !row.Complete || row.Direction != "proxy" || row.ConfigurationSHA256 == "" || row.RuntimeIdentity == "" {
			t.Fatalf("actual parser option falsely disabled ordinary proxy %s", name)
		}
	}
	if !graph.Complete || nodes["Auto"].SelectionMode != "native_auto" || nodes["Proxy"].SelectionMode != "selector" || nodes["Final"].SelectionMode != "selector" || nodes["COMPATIBLE"].Direction != "direct" {
		t.Fatal("actual config graph lost native-auto/manual/compatible facts")
	}
	if graph.IssuedAtUnixMS != currentRouteNativeInspection.header.IssuedAtUnixMS || graph.ValidUntilUnixMS != currentRouteNativeInspection.header.ValidUntilUnixMS ||
		graph.ValidUntilUnixMS-graph.IssuedAtUnixMS != routeNativeInspectionReadLifetime.Milliseconds() {
		t.Fatal("actual config parser composition lost native issuance/deadline")
	}
}
