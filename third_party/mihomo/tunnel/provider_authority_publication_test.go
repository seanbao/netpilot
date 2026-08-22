package tunnel_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	RP "github.com/metacubex/mihomo/rules/provider"
	. "github.com/metacubex/mihomo/tunnel"
)

func TestCatalogInvalidatesOnActualProviderReplacementAndRacingRefresh(t *testing.T) {
	oldRules, oldProxies, oldProviders, oldRuleProviders, oldMode := Rules(), Proxies(), Providers(), RuleProviders(), Mode()
	t.Cleanup(func() {
		UpdateRules(oldRules, nil, oldRuleProviders)
		UpdateProxies(oldProxies, oldProviders)
		SetMode(oldMode)
	})
	RP.SetTunnel(Tunnel)

	dir := t.TempDir()
	sourcePath, vehiclePath := filepath.Join(dir, "source.yaml"), filepath.Join(dir, "domains.yaml")
	first := []byte("payload:\n  - 'first.example'\n  - 'always.example'\n")
	second := []byte("payload:\n  - 'second.example'\n  - 'always.example'\n")
	if err := os.WriteFile(sourcePath, first, 0o600); err != nil {
		t.Fatal(err)
	}
	// FileVehicle still reads the real source and Initial starts its real file
	// watcher. Writing the backing file, rather than the watched link name,
	// makes each explicit Update the sole publication driver in this test.
	if err := os.Symlink(sourcePath, vehiclePath); err != nil {
		t.Fatal(err)
	}
	p, ok := RP.NewRuleSetProvider("domains", P.Domain, P.YamlRule, 0, resource.NewFileVehicle(vehiclePath), nil, nil, nil).(*RP.RuleSetProvider)
	if !ok {
		t.Fatal("public rule provider constructor did not return a RuleSetProvider")
	}
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})
	beforeInitial := ruleauthority.Read()
	if err := p.Initial(); err != nil {
		t.Fatal(err)
	}
	if !ruleauthority.Current(beforeInitial) || beforeInitial.Source() != ruleauthority.Read().Source() || p.VehicleType() != P.File || p.InspectionGeneration() != 1 || p.Count() != 2 {
		t.Fatal("private Initial changed process authority or failed to load the real file-backed strategy")
	}
	firstInspection := p.InspectRules(4)
	refresh := func(payload []byte) error {
		if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
			return err
		}
		return p.Update()
	}
	rule, err := RP.NewRuleSet("domains", "DIRECT", false, true)
	if err != nil {
		t.Fatal(err)
	}
	direct := adapter.NewProxy(outbound.NewDirect())
	t.Cleanup(func() { _ = direct.Close() })
	SetMode(Rule)
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct}, nil)
	UpdateRules([]C.Rule{rule}, nil, map[string]P.RuleProvider{"domains": p})
	catalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	checkPage := func(capture *RouteAuthorityCatalog) ([]RouteAuthorityRule, error) {
		rows, err := capture.Page(0, 1)
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 || len(rows[0].Dependencies) != 1 {
			return nil, fmt.Errorf("actual provider binding missing: %+v", rows)
		}
		dep := rows[0].Dependencies[0]
		if !dep.Available || dep.Kind != "rule_provider" || dep.Name != "domains" || dep.Revision != capture.Source().RuleRevision {
			return nil, fmt.Errorf("dependency and captured source came from different publications: %+v / %+v", dep, capture.Source())
		}
		return rows, nil
	}
	if _, err := checkPage(catalog); err != nil {
		t.Fatal(err)
	}
	if err := refresh(second); err != nil {
		t.Fatal(err)
	}
	if p.InspectRules(4).ContentRevision == firstInspection.ContentRevision || p.Match(&C.Metadata{Host: "first.example"}, C.RuleMatchHelper{}) || !p.Match(&C.Metadata{Host: "second.example"}, C.RuleMatchHelper{}) {
		t.Fatal("Update did not replace the actual loaded strategy")
	}
	if catalog.Current() {
		t.Fatal("provider update left retained catalog current")
	}
	if _, err := catalog.Page(0, 1); !errors.Is(err, ErrRouteAuthorityChanged) {
		t.Fatal("provider replacement did not invalidate pagination")
	}
	if err := refresh(first); err != nil {
		t.Fatal(err)
	}
	if p.InspectRules(4).ContentRevision != firstInspection.ContentRevision || !p.Match(&C.Metadata{Host: "first.example"}, C.RuleMatchHelper{}) {
		t.Fatal("A -> B -> A did not restore actual provider content")
	}
	if catalog.Current() || catalog.Source().RuleRevision == ruleauthority.Read().Source().RuleRevision {
		t.Fatal("returning provider content resurrected old catalog authority")
	}
	if _, err := catalog.Page(0, 1); !errors.Is(err, ErrRouteAuthorityChanged) {
		t.Fatal("returning provider content resurrected old pagination")
	}
	// Begin on B so all 250 A/B pairs change the real file hash and publish.
	if err := refresh(second); err != nil {
		t.Fatal(err)
	}
	beforeRacing := p.InspectionGeneration()
	var wg sync.WaitGroup
	wg.Add(1)
	refreshErrors := make(chan error, 1)
	go func() {
		defer wg.Done()
		for i := 0; i < 250; i++ {
			for _, payload := range [][]byte{first, second} {
				if err := refresh(payload); err != nil {
					refreshErrors <- err
					return
				}
				runtime.Gosched()
			}
		}
	}()
	// Always join the writer before provider/config cleanup, even on failure.
	defer wg.Wait()
	for i := 0; i < 250; i++ {
		capture, err := CaptureRouteAuthorityCatalog()
		if err != nil {
			if !errors.Is(err, ErrRouteAuthorityChanged) {
				t.Fatal(err)
			}
			continue
		}
		rows, err := checkPage(capture)
		if err != nil {
			if !errors.Is(err, ErrRouteAuthorityChanged) {
				t.Fatal(err)
			}
			continue
		}
		metadata := &C.Metadata{NetWork: C.TCP, Host: "always.example", DstPort: 443, Type: C.INNER}
		matchToken := ruleauthority.Read()
		matched, matchedAdapter := rule.Match(metadata, C.RuleMatchHelper{})
		if !matched || matchedAdapter != "DIRECT" {
			t.Fatal("real racing provider strategy lost its common domain")
		}
		// Lookup accepts scalar source/key receipts. Bracket a real RuleSet
		// match with its authority token, then join that receipt to this capture.
		actual := RouteResolution{
			AuthoritySource: matchToken.Source(), RuleIndexKnown: true,
			RuleSpace: rows[0].RuleSpace, RuleIndex: rows[0].RuleIndex,
			RuleFingerprint: rows[0].RuleFingerprint, Kind: RouteResolutionConcreteRule,
			OriginalAdapter: matchedAdapter,
		}
		binding, bound := LookupRouteAuthorityBinding(actual)
		if bound && (actual.AuthoritySource != capture.Source() || binding != rows[0].RouteAuthorityRuleFacts) {
			t.Fatal("actual rule binding and captured source came from different publications")
		}
		if !bound && actual.AuthoritySource == capture.Source() && capture.Current() {
			t.Fatal("current actual provider match lost its captured binding")
		}
		runtime.Gosched()
	}
	wg.Wait()
	select {
	case err := <-refreshErrors:
		t.Fatal(err)
	default:
	}
	if got := p.InspectionGeneration() - beforeRacing; got != 500 {
		t.Fatalf("racing refresh published %d strategies; want 250 real A/B pairs", got)
	}
	finalCatalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkPage(finalCatalog); err != nil {
		t.Fatal(err)
	}
}

func TestActualRuleProviderWrapperAndInnerSharePublishedOwnerAcrossSameNameReplacement(t *testing.T) {
	oldRules, oldProxies, oldProviders, oldRuleProviders, oldMode := Rules(), Proxies(), Providers(), RuleProviders(), Mode()
	t.Cleanup(func() {
		UpdateRules(oldRules, nil, oldRuleProviders)
		UpdateProxies(oldProxies, oldProviders)
		SetMode(oldMode)
	})
	RP.SetTunnel(Tunnel)
	const name = "actual-shared-owner"
	makeFileProvider := func(label, domain string) (*RP.RuleSetProvider, string) {
		t.Helper()
		dir := t.TempDir()
		source, vehicle := filepath.Join(dir, "source.yaml"), filepath.Join(dir, "provider.yaml")
		if err := os.WriteFile(source, []byte("payload:\n  - '"+domain+"'\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(source, vehicle); err != nil {
			t.Fatal(err)
		}
		provider := RP.NewRuleSetProvider(name, P.Domain, P.YamlRule, 0, resource.NewFileVehicle(vehicle), nil, nil, nil).(*RP.RuleSetProvider)
		t.Cleanup(func() { _ = provider.Close() })
		before := ruleauthority.Read()
		if err := provider.Initial(); err != nil {
			t.Fatal("actual private file Initial", label, err)
		}
		if !ruleauthority.Current(before) || provider.Count() != 1 || provider.InspectionGeneration() != 1 || !provider.Match(&C.Metadata{Host: domain}, C.RuleMatchHelper{}) {
			t.Fatal("actual private Initial changed source or failed native rule content", label)
		}
		return provider, source
	}
	refresh := func(provider *RP.RuleSetProvider, source, domain string) {
		t.Helper()
		if err := os.WriteFile(source, []byte("payload:\n  - '"+domain+"'\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := provider.Update(); err != nil {
			t.Fatal("actual file provider Update", err)
		}
		if provider.Count() != 1 || !provider.Match(&C.Metadata{Host: domain}, C.RuleMatchHelper{}) {
			t.Fatal("actual provider Update did not replace its native content", domain)
		}
	}
	events := make(chan P.RuleProvider, 4)
	registration := Tunnel.RuleUpdateCallback().Register(func(provider P.RuleProvider) {
		if provider.Name() == name {
			events <- provider
		}
	})
	t.Cleanup(func() { _ = registration.Close() })
	awaitInner := func(wrapper *RP.RuleSetProvider) P.RuleProvider {
		t.Helper()
		select {
		case inner := <-events:
			wrapperOwner, innerOwner := ruleauthority.ProviderOwnerOf(wrapper), ruleauthority.ProviderOwnerOf(inner)
			if inner == wrapper || wrapperOwner == nil || wrapperOwner != innerOwner || RuleProviders()[name] != wrapper ||
				!wrapperOwner.WithPublished(ruleauthority.Rules, func() {}) || !innerOwner.WithPublished(ruleauthority.Rules, func() {}) {
				t.Fatal("real published callback inner did not share its installed wrapper's exact owner")
			}
			t.Logf("actual published wrapper/inner owner consensus wrapper=%T inner=%T owner=%p", wrapper, inner, wrapperOwner)
			return inner
		case <-time.After(3 * time.Second):
			t.Fatal("actual live rule provider Update emitted no inner callback")
		}
		return nil
	}
	first, firstSource := makeFileProvider("first", "first-owner.example")
	firstOwner := ruleauthority.ProviderOwnerOf(first)
	if firstOwner == nil || firstOwner.WithPublished(ruleauthority.Rules, func() {}) {
		t.Fatal("private wrapper acquired a published owner without an actual table")
	}
	direct := adapter.NewProxy(outbound.NewDirect())
	t.Cleanup(func() { _ = direct.Close() })
	rule, err := RP.NewRuleSet(name, "DIRECT", false, true)
	if err != nil {
		t.Fatal(err)
	}
	SetMode(Rule)
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct}, nil)
	UpdateRules([]C.Rule{rule}, nil, map[string]P.RuleProvider{name: first})
	beforeLiveUpdate := ruleauthority.Read()
	firstCatalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	refresh(first, firstSource, "first-owner-refreshed.example")
	firstInner := awaitInner(first)
	if ruleauthority.Current(beforeLiveUpdate) || firstCatalog.Current() || beforeLiveUpdate.Source().RuleRevision == ruleauthority.Read().Source().RuleRevision ||
		beforeLiveUpdate.Source().ProxyRevision != ruleauthority.Read().Source().ProxyRevision {
		t.Fatal("actual table activation failed to preserve live rule-only update invalidation")
	}
	second, secondSource := makeFileProvider("second-same-name", "second-owner.example")
	secondOwner := ruleauthority.ProviderOwnerOf(second)
	if firstOwner == secondOwner || secondOwner == nil || secondOwner.WithPublished(ruleauthority.Rules, func() {}) {
		t.Fatal("private same-name wrapper borrowed the old published owner")
	}
	UpdateRules([]C.Rule{rule}, nil, map[string]P.RuleProvider{name: second})
	newToken := ruleauthority.Read()
	newCatalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if firstOwner.WithPublished(ruleauthority.Rules, func() {}) || ruleauthority.ProviderOwnerOf(firstInner).WithPublished(ruleauthority.Rules, func() {}) ||
		!secondOwner.WithPublished(ruleauthority.Rules, func() {}) || RuleProviders()[name] != second {
		t.Fatal("actual table replacement did not retire both old wrapper and callback inner owners")
	}
	refresh(first, firstSource, "retired-owner-mutated.example")
	if first.InspectionGeneration() != 3 || !ruleauthority.Current(newToken) || !newCatalog.Current() || newToken.Source() != ruleauthority.Read().Source() || RuleProviders()[name] != second {
		t.Fatal("retired same-name actual content update polluted the newer owner's source/table")
	}
	if matched, adapter := rule.Match(&C.Metadata{Host: "second-owner.example"}, C.RuleMatchHelper{}); !matched || adapter != "DIRECT" {
		t.Fatal("retired owner update replaced the actual newer table's native rule predicate")
	}
	if matched, _ := rule.Match(&C.Metadata{Host: "retired-owner-mutated.example"}, C.RuleMatchHelper{}); matched {
		t.Fatal("retired same-name provider borrowed the newer table's native matcher")
	}
	refresh(second, secondSource, "second-owner-refreshed.example")
	_ = awaitInner(second)
	if ruleauthority.Current(newToken) || newCatalog.Current() || newToken.Source().RuleRevision == ruleauthority.Read().Source().RuleRevision ||
		newToken.Source().ProxyRevision != ruleauthority.Read().Source().ProxyRevision {
		t.Fatal("actual newer owner's live Update stopped retiring old rule authority")
	}
}

func TestActualProxyProviderTablePublicationKeepsPrivateAndRetiredOwnersSeparate(t *testing.T) {
	const childKey = "NETPILOT_PROXY_OWNER_PUBLICATION_CHILD"
	if os.Getenv(childKey) != t.Name() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		command.Env = append(os.Environ(), childKey+"="+t.Name())
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("isolated actual proxy provider publication test failed: %v\n%s", err, output)
		}
		t.Logf("isolated actual proxy provider publication proof:\n%s", output)
		return
	}
	home := t.TempDir()
	previousHome := C.Path.HomeDir()
	C.SetHomeDir(home)
	t.Cleanup(func() {
		if cached := cachefile.Cache(); cached.DB != nil {
			_ = cached.Close()
		}
		C.SetHomeDir(previousHome)
	})
	const name = "actual-same-proxy-owner"
	makeFileProvider := func(label, member string) (*AP.ProxySetProvider, string) {
		t.Helper()
		dir := filepath.Join(home, label)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		source, vehicle := filepath.Join(dir, "source.yaml"), filepath.Join(dir, "provider.yaml")
		if err := os.WriteFile(source, []byte("proxies:\n  - {name: "+member+", type: direct}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(source, vehicle); err != nil {
			t.Fatal(err)
		}
		parsed, err := AP.ParseProxyProvider(name, map[string]any{"type": "file", "path": vehicle, "interval": 0}, Tunnel)
		if err != nil {
			t.Fatal("actual native proxy provider parser", err)
		}
		provider := parsed.(*AP.ProxySetProvider)
		t.Cleanup(func() { _ = provider.Close() })
		before := ruleauthority.Read()
		if err := provider.Initial(); err != nil {
			t.Fatal("real file-backed private proxy Initial", err)
		}
		if !ruleauthority.Current(before) || before.Source() != ruleauthority.Read().Source() || provider.Version() != 1 || provider.Count() != 1 || provider.Proxies()[0].Name() != member {
			t.Fatal("private proxy Initial changed process source or lost real parsed membership")
		}
		return provider, source
	}
	refresh := func(provider *AP.ProxySetProvider, source, member string) {
		t.Helper()
		if err := os.WriteFile(source, []byte("proxies:\n  - {name: "+member+", type: direct}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := provider.Update(); err != nil {
			t.Fatal("real file-backed proxy Update", err)
		}
		if provider.Count() != 1 || provider.Proxies()[0].Name() != member {
			t.Fatal("actual proxy Update did not load its changed native member", member)
		}
	}
	first, firstSource := makeFileProvider("first", "first-member")
	firstOwner := ruleauthority.ProviderOwnerOf(first)
	if firstOwner == nil || firstOwner.WithPublished(ruleauthority.Proxies, func() {}) {
		t.Fatal("private proxy wrapper borrowed published authority without an actual table")
	}
	direct := adapter.NewProxy(outbound.NewDirect())
	t.Cleanup(func() { _ = direct.Close() })
	SetMode(Rule)
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct}, map[string]P.ProxyProvider{name: first})
	beforeFirstUpdate := ruleauthority.Read()
	firstNative, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	refresh(first, firstSource, "first-member-B")
	if ruleauthority.Current(beforeFirstUpdate) || firstNative.Current() || beforeFirstUpdate.Source().ProxyRevision == ruleauthority.Read().Source().ProxyRevision ||
		beforeFirstUpdate.Source().RuleRevision != ruleauthority.Read().Source().RuleRevision || !firstOwner.WithPublished(ruleauthority.Proxies, func() {}) {
		t.Fatal("real published proxy Update failed to join inner mutation to its installed wrapper owner")
	}
	refresh(first, firstSource, "first-member")
	if first.Version() != 3 || ruleauthority.Current(beforeFirstUpdate) || firstNative.Current() {
		t.Fatal("actual live proxy membership ABA revived old source or lost its real versions")
	}
	second, secondSource := makeFileProvider("second", "second-member")
	secondOwner := ruleauthority.ProviderOwnerOf(second)
	if secondOwner == nil || secondOwner == firstOwner || secondOwner.WithPublished(ruleauthority.Proxies, func() {}) {
		t.Fatal("private same-name proxy candidate borrowed original live ownership")
	}
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct}, map[string]P.ProxyProvider{name: second})
	newToken := ruleauthority.Read()
	newNative, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	if firstOwner.WithPublished(ruleauthority.Proxies, func() {}) || !secondOwner.WithPublished(ruleauthority.Proxies, func() {}) || Providers()[name] != second {
		t.Fatal("real proxy table replacement did not transfer exact same-name ownership")
	}
	refresh(first, firstSource, "retired-first-member")
	if first.Version() != 4 || !ruleauthority.Current(newToken) || !newNative.Current() || newToken.Source() != ruleauthority.Read().Source() ||
		Providers()[name] != second || second.Proxies()[0].Name() != "second-member" {
		t.Fatal("retired actual proxy owner changed the newer source/table instead of only private members")
	}
	refresh(second, secondSource, "second-member-B")
	if ruleauthority.Current(newToken) || newNative.Current() || newToken.Source().ProxyRevision == ruleauthority.Read().Source().ProxyRevision ||
		newToken.Source().RuleRevision != ruleauthority.Read().Source().RuleRevision || second.Version() != 2 {
		t.Fatal("real newer proxy owner stopped invalidating old native source on its Update")
	}
	t.Logf("actual proxy owner lifecycle first=%p second=%p retired_version=%d live_version=%d", firstOwner, secondOwner, first.Version(), second.Version())
}
