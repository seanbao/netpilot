//go:build foss && with_gvisor && cmfa && !no_tailscale

package dns_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel"
)

func tailscalePublicationRestoreTables(t *testing.T) {
	t.Helper()
	proxies, providers := tunnel.Proxies(), tunnel.Providers()
	rules, subRules, ruleProviders := tunnel.Rules(), map[string][]C.Rule{}, tunnel.RuleProviders()
	mode := tunnel.Mode()
	t.Cleanup(func() {
		tunnel.UpdateProxies(proxies, providers)
		tunnel.UpdateRules(rules, subRules, ruleProviders)
		tunnel.SetMode(mode)
	})
}

func tailscalePublicationConfig(t *testing.T, name, state string) (*config.Config, C.ProxyAdapter) {
	t.Helper()
	yaml := fmt.Sprintf("proxies:\n  - {name: %q, type: tailscale, state-dir: %q, control-url: 'http://127.0.0.1:9', udp: true}\nrules: ['MATCH,DIRECT']\n", name, state)
	cfg, err := config.Parse([]byte(yaml))
	if err != nil {
		t.Fatal("actual static Tailscale config Parse", err)
	}
	actor := cfg.Proxies[name].Adapter()
	if actor.Type() != C.Tailscale {
		t.Fatal("actual tagged static Tailscale adapter missing")
	}
	t.Cleanup(func() { _ = actor.Close() })
	return cfg, actor
}

func tailscalePublishedRegistration(t *testing.T, name string) dns.TailscaleRegistryTestSnapshot {
	t.Helper()
	snapshot := dns.ReadTailscaleRegistryForTest(name)
	if snapshot.Equal(dns.TailscaleRegistryTestSnapshot{}) || !strings.Contains(snapshot.String(), "client_type=outbound.tailscaleDNSTransport") {
		t.Fatalf("actual formal table did not publish its real Tailscale DNS client: name=%s snapshot={%s}", name, snapshot)
	}
	return snapshot
}

func tailscalePublicationOriginalDirect(t *testing.T) {
	t.Helper()
	// Formal Apply installs the normal inner dialer. A previous test's restored
	// empty tables are not a usable original engine for a real HTTP subscription.
	original, err := config.Parse([]byte("rules: ['MATCH,DIRECT']\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := executor.ApplyConfig(original, false); err != nil {
		t.Fatal("actual original DIRECT engine before private provider I/O", err)
	}
}

func TestTailscaleActualFormalApplyReplacementReuseAndRetirement(t *testing.T) {
	home := tailscaleCandidateTestHome(t)
	tailscalePublicationRestoreTables(t)
	tailscalePublicationOriginalDirect(t)
	const name = "actual-static-published-tailscale"
	before := dns.ReadTailscaleRegistryForTest(name)
	source := ruleauthority.Read()
	first, actorA := tailscalePublicationConfig(t, name, "static-A-state")
	if !before.Equal(dns.ReadTailscaleRegistryForTest(name)) || !ruleauthority.Current(source) {
		t.Fatal("valid private Parse published DNS or changed actual source")
	}
	if err := executor.ApplyConfig(first, false); err != nil {
		t.Fatal("actual formal static ApplyConfig", err)
	}
	publishedA := tailscalePublishedRegistration(t, name)
	if ruleauthority.Current(source) {
		t.Fatal("formal DNS/table admission kept old source current")
	}
	if err := executor.ApplyConfig(first, false); err != nil || !publishedA.Equal(dns.ReadTailscaleRegistryForTest(name)) {
		t.Fatal("same actual adapter reapply replaced its unchanged registration", err)
	}
	second, actorB := tailscalePublicationConfig(t, name, "static-B-state")
	if !publishedA.Equal(dns.ReadTailscaleRegistryForTest(name)) {
		t.Fatal("same-name valid private candidate replaced A")
	}
	if err := executor.ApplyConfig(second, false); err != nil {
		t.Fatal("actual formal same-name replacement ApplyConfig", err)
	}
	publishedB := tailscalePublishedRegistration(t, name)
	if publishedA.Equal(publishedB) {
		t.Fatal("new exact same-name adapter did not replace A's registration")
	}
	// Retiring A did not Close it: the SAME actual A can be admitted again.
	tunnel.UpdateProxies(map[string]C.Proxy{name: adapter.NewProxy(actorA)}, nil)
	reusedA := tailscalePublishedRegistration(t, name)
	if reusedA.Equal(publishedB) {
		t.Fatal("retired original adapter was not reusable by actual publication")
	}
	tunnel.UpdateProxies(second.Proxies, second.Providers)
	publishedB = tailscalePublishedRegistration(t, name)
	afterB := ruleauthority.Read()
	if err := actorA.Close(); err != nil || !publishedB.Equal(dns.ReadTailscaleRegistryForTest(name)) || !ruleauthority.Current(afterB) {
		t.Fatal("old explicit Close changed newer exact same-name registration/source", err)
	}
	tunnel.UpdateProxies(map[string]C.Proxy{}, nil)
	if !dns.ReadTailscaleRegistryForTest(name).Equal(dns.TailscaleRegistryTestSnapshot{}) {
		t.Fatal("actual table removal retained its retired named client")
	}
	// B also remains open after withdrawal; registration retirement is not Close.
	tunnel.UpdateProxies(map[string]C.Proxy{name: adapter.NewProxy(actorB)}, nil)
	_ = tailscalePublishedRegistration(t, name)
	tailscaleCandidateAssertNoBackendState(t, home, "static-A-state")
	tailscaleCandidateAssertNoBackendState(t, home, "static-B-state")
}

func TestTailscaleActualProviderUpdateRemovalReuseAndRetiredCallback(t *testing.T) {
	home := tailscaleCandidateTestHome(t)
	tailscalePublicationRestoreTables(t)
	tailscalePublicationOriginalDirect(t)
	const name, providerName = "actual-provider-published-tailscale", "actual-tailscale-provider"
	var phase atomic.Int32
	body := func(value int32) []byte {
		if value == 2 {
			return []byte("proxies: [{name: actual-provider-direct, type: direct}]\n")
		}
		return []byte(fmt.Sprintf("proxies: [{name: %q, type: tailscale, hostname: 'candidate-%d', state-dir: 'provider-%d-state', control-url: 'http://127.0.0.1:9', udp: true}]\n", name, value, value))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body(phase.Load())) }))
	t.Cleanup(server.Close)
	yaml := fmt.Sprintf("proxy-providers:\n  %s: {type: http, url: %q, path: %q, interval: 0}\nproxy-groups:\n  - {name: actual-provider-group, type: select, use: [%s]}\nrules: ['MATCH,DIRECT']\n", providerName, server.URL, filepath.Join(home, "provider.yaml"), providerName)
	cfg, err := config.Parse([]byte(yaml))
	if err != nil {
		t.Fatal("actual HTTP provider config Parse", err)
	}
	provider := cfg.Providers[providerName].(*AP.ProxySetProvider)
	t.Cleanup(func() { _ = provider.Close() })
	before := dns.ReadTailscaleRegistryForTest(name)
	if err := provider.Initial(); err != nil || !before.Equal(dns.ReadTailscaleRegistryForTest(name)) {
		t.Fatal("actual private HTTP provider Initial published its Tailscale member", err)
	}
	if err := executor.ApplyConfig(cfg, false); err != nil {
		t.Fatal("actual formal HTTP provider ApplyConfig", err)
	}
	publishedA := tailscalePublishedRegistration(t, name)
	source := ruleauthority.Read()
	phase.Store(1)
	if err := provider.Update(); err != nil {
		t.Fatal("actual live HTTP provider Update", err)
	}
	publishedB := tailscalePublishedRegistration(t, name)
	if publishedA.Equal(publishedB) || ruleauthority.Current(source) || provider.Proxies()[0].Name() != name {
		t.Fatal("real live member replacement failed actual DNS/source publication")
	}
	phase.Store(2)
	if err := provider.Update(); err != nil || !dns.ReadTailscaleRegistryForTest(name).Equal(dns.TailscaleRegistryTestSnapshot{}) {
		t.Fatal("actual provider member removal retained Tailscale registration", err)
	}
	phase.Store(3)
	if err := provider.Update(); err != nil {
		t.Fatal("actual same-provider membership reintroduction", err)
	}
	current := tailscalePublishedRegistration(t, name)
	if err := executor.ApplyConfig(cfg, false); err != nil || !current.Equal(dns.ReadTailscaleRegistryForTest(name)) {
		t.Fatal("actual reused provider activation changed its exact registration", err)
	}
	_, replacement := tailscalePublicationConfig(t, name, "provider-replacement-state")
	tunnel.UpdateProxies(map[string]C.Proxy{name: adapter.NewProxy(replacement)}, nil)
	newStatic := tailscalePublishedRegistration(t, name)
	afterRetirement := ruleauthority.Read()
	// The original provider is deliberately not Closed here: its actual exported
	// body-only callback remains callable, but its exact owner is now retired.
	_, same, err := provider.Fetcher.SideUpdate(body(4))
	if err != nil || same {
		t.Fatal("actual retired provider private SideUpdate did not settle", err, same)
	}
	if !newStatic.Equal(dns.ReadTailscaleRegistryForTest(name)) || !ruleauthority.Current(afterRetirement) {
		t.Fatal("retired same-name provider callback changed new actual DNS/source")
	}
	if err := provider.Close(); err != nil || !newStatic.Equal(dns.ReadTailscaleRegistryForTest(name)) {
		t.Fatal("retired provider Close changed current actual registration", err)
	}
	for _, state := range []string{"provider-0-state", "provider-1-state", "provider-3-state", "provider-4-state", "provider-replacement-state"} {
		tailscaleCandidateAssertNoBackendState(t, home, state)
	}
	// No Tailscale Start/Dial/DNS query occurred: the only sockets used by this
	// case serve real loopback HTTP subscription bytes. Registry controls are not
	// a claim of authenticated Tailscale peer or existing backend-flow acceptance.
}

func TestTailscaleActualSameNameStaticAndProviderPriorityIsDeterministic(t *testing.T) {
	home := tailscaleCandidateTestHome(t)
	tailscalePublicationRestoreTables(t)
	tailscalePublicationOriginalDirect(t)
	const name = "actual-conflicting-published-tailscale"
	inline := func(providerName string) *config.Config {
		t.Helper()
		text := fmt.Sprintf("proxy-providers:\n  %s:\n    type: inline\n    payload:\n      - {name: %q, type: tailscale, state-dir: %q, control-url: 'http://127.0.0.1:9'}\nproxy-groups:\n  - {name: 'published-group', type: select, use: [%s]}\nrules: ['MATCH,DIRECT']\n", providerName, name, providerName+"-state", providerName)
		cfg, err := config.Parse([]byte(text))
		if err != nil {
			t.Fatal("actual same-name inline provider config", err)
		}
		t.Cleanup(func() { _ = cfg.Providers[providerName].(interface{ Close() error }).Close() })
		return cfg
	}
	alpha := inline("alpha-owner")
	if err := executor.ApplyConfig(alpha, false); err != nil {
		t.Fatal(err)
	}
	alphaToken := tailscalePublishedRegistration(t, name)
	zulu := inline("zulu-owner")
	if !alphaToken.Equal(dns.ReadTailscaleRegistryForTest(name)) {
		t.Fatal("same-name private inline member displaced published alpha")
	}
	owners := map[string]P.ProxyProvider{"zulu-owner": zulu.Providers["zulu-owner"], "alpha-owner": alpha.Providers["alpha-owner"]}
	tunnel.UpdateProxies(alpha.Proxies, owners)
	if !alphaToken.Equal(dns.ReadTailscaleRegistryForTest(name)) {
		t.Fatal("actual provider map iteration displaced the deterministic alpha winner")
	}
	static, _ := tailscalePublicationConfig(t, name, "priority-static-state")
	tunnel.UpdateProxies(static.Proxies, owners)
	staticToken := tailscalePublishedRegistration(t, name)
	if staticToken.Equal(alphaToken) {
		t.Fatal("actual explicit static node did not take precedence over same-name provider")
	}
	tunnel.UpdateProxies(static.Proxies, owners)
	if !staticToken.Equal(dns.ReadTailscaleRegistryForTest(name)) {
		t.Fatal("same actual static winner changed registration across map reconciliation")
	}
	tunnel.UpdateProxies(alpha.Proxies, owners)
	if tailscalePublishedRegistration(t, name).Equal(staticToken) {
		t.Fatal("removing static winner did not publish actual remaining provider")
	}
	for _, state := range []string{"alpha-owner-state", "zulu-owner-state", "priority-static-state"} {
		tailscaleCandidateAssertNoBackendState(t, home, state)
	}
}

func TestTailscaleExplicitlyClosedActualParticipantDoesNotReregister(t *testing.T) {
	home := tailscaleCandidateTestHome(t)
	tailscalePublicationRestoreTables(t)
	tailscalePublicationOriginalDirect(t)
	const name = "actual-explicitly-closed-tailscale"
	cfg, actor := tailscalePublicationConfig(t, name, "explicitly-closed-state")
	if err := actor.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := executor.ApplyConfig(cfg, false); err != nil {
			t.Fatal("actual closed adapter table Apply", err)
		}
		if !dns.ReadTailscaleRegistryForTest(name).Equal(dns.TailscaleRegistryTestSnapshot{}) {
			t.Fatal("actual closed participant reacquired named DNS registration")
		}
	}
	tailscaleCandidateAssertNoBackendState(t, home, "explicitly-closed-state")
}
