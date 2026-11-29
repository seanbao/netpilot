package mihomo

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
	"gopkg.in/yaml.v3"
)

func TestCompileTunnelScopePreservesCanonicalBytes(t *testing.T) {
	t.Parallel()
	profile, cfg, err := clash.ImportProfile("profile.yaml", []byte(`tun:
  include-package: [org.example.app]
hosts: {date.example: '2020-01-01'}
rules: ['MATCH,DIRECT']
`))
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{EvaluationUnixSeconds: 1700000000, HostExecutionCapability: tunnelCapabilityForTest()}
	base, err := CompileTunnel(profile, cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := AppVpnScopeFromConfig(base.ConfigYAML)
	if err != nil || imported.Mode != model.AppVpnScopeInclude || !reflect.DeepEqual(base.AppVpnScope, imported) {
		t.Fatalf("imported scope = %+v, artifact scope = %+v, err = %v", base.AppVpnScope, imported, err)
	}
	// In-memory compiler callers can also supply a typed Go sequence.
	cfg.Raw["tun"].(map[string]any)["include-package"] = []string{"org.example.app"}
	typed, err := CompileTunnel(profile, cfg, opts)
	if err != nil || typed.ConfigYAML != base.ConfigYAML || !reflect.DeepEqual(typed.AppVpnScope, imported) {
		t.Fatalf("typed scope changed the compiled artifact: %v", err)
	}
	for _, scope := range []model.AppVpnScope{
		{Mode: model.AppVpnScopeAll},
		{Mode: model.AppVpnScopeExclude, PackageNames: []string{"org.example.z", "org.example.a"}},
	} {
		opts.AppVpnScopeOverride = &scope
		got, err := CompileTunnel(profile, cfg, opts)
		if err != nil {
			t.Fatal(err)
		}
		want, err := WithAppVpnScope(base.ConfigYAML, scope)
		if err != nil || got.ConfigYAML != want {
			t.Fatalf("%s override changed canonical artifact bytes: %v\ngot:\n%s\nwant:\n%s", scope.Mode, err, got.ConfigYAML, want)
		}
	}
}

func TestCompileRejectsMissingInputs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		profile *model.Profile
		cfg     *clash.Config
		wantErr string
	}{
		{name: "nil profile", cfg: &clash.Config{Raw: map[string]any{}}, wantErr: "profile is nil"},
		{name: "nil config", profile: &model.Profile{}, wantErr: "source config is nil"},
		{name: "nil raw config", profile: &model.Profile{}, cfg: &clash.Config{}, wantErr: "source config is nil"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := Compile(tt.profile, tt.cfg)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Compile() = (%#v, %v), want error containing %q", result, err, tt.wantErr)
			}
		})
	}
}

func TestCompiledMihomoDisablesSharedSelectorCache(t *testing.T) {
	for _, input := range []string{"rules: ['MATCH,DIRECT']\n", "profile: {store-selected: true, store-fake-ip: true}\n"} {
		profile, cfg, err := clash.ImportProfile("test.yaml", []byte(input))
		if err != nil {
			t.Fatal(err)
		}
		original := copyMap(cfg.Raw)
		for _, compileConfig := range []func() (*model.CompileResult, error){
			func() (*model.CompileResult, error) { return Compile(profile, cfg) },
			func() (*model.CompileResult, error) {
				return CompileTunnel(profile, cfg, Options{
					EvaluationUnixSeconds: 1_700_000_000, HostExecutionCapability: tunnelCapabilityForTest(),
				})
			},
		} {
			result, err := compileConfig()
			if err != nil {
				t.Fatal(err)
			}
			var compiled struct {
				Profile map[string]bool `yaml:"profile"`
			}
			if err := yaml.Unmarshal([]byte(result.ConfigYAML), &compiled); err != nil {
				t.Fatal(err)
			}
			if selected, exists := compiled.Profile["store-selected"]; !exists || selected {
				t.Fatalf("compiled profile permits or defaults to cached selectors: %v", compiled.Profile)
			}
			if strings.Contains(input, "store-fake-ip") && !compiled.Profile["store-fake-ip"] {
				t.Fatal("compiler dropped an independent profile option")
			}
			if !reflect.DeepEqual(cfg.Raw, original) {
				t.Fatal("compiler modified imported configuration")
			}
		}
	}
}

func TestCompileAppliesDefaultsWithoutOverridingPorts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		raw           map[string]any
		wantMixedPort bool
		wantMode      any
		wantLogLevel  any
		wantAllowLAN  any
	}{
		{
			name:          "all defaults",
			raw:           map[string]any{},
			wantMixedPort: true,
			wantMode:      "rule",
			wantLogLevel:  "info",
			wantAllowLAN:  false,
		},
		{
			name:          "http port suppresses mixed default",
			raw:           map[string]any{"port": 8080},
			wantMixedPort: false,
			wantMode:      "rule",
			wantLogLevel:  "info",
			wantAllowLAN:  false,
		},
		{
			name:          "socks port suppresses mixed default",
			raw:           map[string]any{"socks-port": 1080},
			wantMixedPort: false,
			wantMode:      "rule",
			wantLogLevel:  "info",
			wantAllowLAN:  false,
		},
		{
			name: "explicit settings are preserved",
			raw: map[string]any{
				"mixed-port": 9090,
				"mode":       "global",
				"log-level":  "debug",
				"allow-lan":  true,
			},
			wantMixedPort: true,
			wantMode:      "global",
			wantLogLevel:  "debug",
			wantAllowLAN:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			before := copyMap(tt.raw)
			result, err := Compile(&model.Profile{ID: "profile-test"}, &clash.Config{Raw: tt.raw})
			if err != nil {
				t.Fatalf("Compile() error = %v", err)
			}
			compiled := decodeYAMLMap(t, result.ConfigYAML)
			if got := compiled["mode"]; got != tt.wantMode {
				t.Fatalf("mode = %#v, want %#v", got, tt.wantMode)
			}
			if got := compiled["log-level"]; got != tt.wantLogLevel {
				t.Fatalf("log-level = %#v, want %#v", got, tt.wantLogLevel)
			}
			if got := compiled["allow-lan"]; got != tt.wantAllowLAN {
				t.Fatalf("allow-lan = %#v, want %#v", got, tt.wantAllowLAN)
			}
			_, hasMixedPort := compiled["mixed-port"]
			if hasMixedPort != tt.wantMixedPort {
				t.Fatalf("mixed-port presence = %v, want %v; config=%#v", hasMixedPort, tt.wantMixedPort, compiled)
			}
			if tt.wantMixedPort && tt.raw["mixed-port"] == nil && compiled["mixed-port"] != 7890 {
				t.Fatalf("default mixed-port = %#v, want 7890", compiled["mixed-port"])
			}
			if !reflect.DeepEqual(tt.raw, before) {
				t.Fatalf("Compile mutated source: got=%#v want=%#v", tt.raw, before)
			}
		})
	}
}

func TestCompileReturnsStableMetadataAndIndependentWarnings(t *testing.T) {
	t.Parallel()

	profile := &model.Profile{ID: "profile-123", Warnings: []string{"source warning"}}
	result, err := Compile(profile, &clash.Config{Raw: map[string]any{"mode": "rule"}})
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	wantDigest := sha256.Sum256([]byte(result.ConfigYAML))
	wantHash := hex.EncodeToString(wantDigest[:])[:16]
	if result.ProfileID != profile.ID || result.Target != "mihomo" || result.ConfigHash != wantHash {
		t.Fatalf("result metadata = %#v, want profile ID, target and content hash", result)
	}
	if result.GeneratedAt <= 0 {
		t.Fatalf("GeneratedAt = %d, want positive Unix timestamp", result.GeneratedAt)
	}
	if !reflect.DeepEqual(result.Warnings, profile.Warnings) {
		t.Fatalf("Warnings = %#v, want %#v", result.Warnings, profile.Warnings)
	}
}

func TestCompileTunnelPreservesMihomoSemanticsAndAppliesHostRuntimeOverlay(t *testing.T) {
	t.Parallel()

	profile, cfg, err := clash.ImportProfile("tunnel.yaml", []byte(`
dns:
  enable: true
  enhanced-mode: fake-ip
  nameserver:
    - https://dns.example/dns-query
rule-providers:
  private:
    type: http
    behavior: domain
    url: https://rules.example/private.yaml
    path: ./rules/private.yaml
    interval: 3600
proxy-providers:
  subscription:
    type: http
    url: https://proxy.example/subscription.yaml
    path: ./providers/subscription.yaml
    interval: 3600
proxies:
  - name: NodeA
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-128-gcm
    password: password
proxy-groups:
  - name: AUTO
    type: select
    proxies: [NodeA, DIRECT]
rules:
  - RULE-SET,private,AUTO
  - MATCH,DIRECT
tun:
  enable: true
  stack: gvisor
  auto-route: true
  auto-detect-interface: true
  file-descriptor: 42
external-controller: 0.0.0.0:9090
secret: imported-secret
`))
	if err != nil {
		t.Fatalf("ImportProfile() error = %v", err)
	}
	before := copyMap(cfg.Raw)
	result, err := CompileTunnel(profile, cfg, Options{
		SmartRouting:            true,
		EvaluationUnixSeconds:   1_700_000_000,
		HostExecutionCapability: tunnelCapabilityForTest(),
		Runtime: RuntimeOptions{
			RuntimePolicy: &model.RuntimePolicy{
				Enabled: true,
			},
			RuleOverlays: []model.RuleOverlay{
				{
					ID:        "fixed",
					Enabled:   true,
					Kind:      "DOMAIN-SUFFIX",
					Value:     "example.com",
					FixedPath: &model.PathRef{Type: "proxy_group", Name: "AUTO"},
				},
				{
					ID:             "candidate",
					Enabled:        true,
					Kind:           "DOMAIN-KEYWORD",
					Value:          "cdn",
					CandidatePaths: []model.PathRef{{Type: "direct"}},
				},
			},
			ClashAPI: &model.ClashAPI{
				Enabled:            true,
				ExternalController: "127.0.0.1:39090",
				Secret:             "runtime-secret",
			},
		},
	})
	if err != nil {
		t.Fatalf("CompileTunnel() error = %v", err)
	}
	if !reflect.DeepEqual(cfg.Raw, before) {
		t.Fatalf("CompileTunnel mutated source: got=%#v want=%#v", cfg.Raw, before)
	}
	if result.Target != "mihomo" || result.GeneratedAt != 1_700_000_000 {
		t.Fatalf("result metadata = %#v", result)
	}

	compiled := decodeYAMLMap(t, result.ConfigYAML)
	dns := compiled["dns"].(map[string]any)
	if dns["enable"] != true || dns["enhanced-mode"] != "fake-ip" ||
		!reflect.DeepEqual(dns["nameserver"], []any{"https://dns.example/dns-query"}) {
		t.Fatalf("imported DNS semantics changed: %#v", dns)
	}
	want := copyMap(before)
	want["rule-providers"].(map[string]any)["private"].(map[string]any)["path"] = "rules/private.yaml"
	want["proxy-providers"].(map[string]any)["subscription"].(map[string]any)["path"] = "providers/subscription.yaml"
	for _, field := range []string{"rule-providers", "proxy-providers", "proxies", "proxy-groups"} {
		if !reflect.DeepEqual(compiled[field], want[field]) {
			t.Fatalf("imported %s changed: got=%#v want=%#v", field, compiled[field], want[field])
		}
	}
	tun := compiled["tun"].(map[string]any)
	if tun["enable"] != false || tun["stack"] != "mixed" || tun["mtu"] != 9000 ||
		tun["auto-route"] != false || tun["strict-route"] != false ||
		tun["auto-detect-interface"] != false {
		t.Fatalf("external TUN overlay = %#v", tun)
	}
	if _, exists := tun["file-descriptor"]; exists {
		t.Fatalf("external TUN config retained engine-owned file descriptor: %#v", tun)
	}
	wantDNSHijack := []any{"any:53", "tcp://any:53"}
	if !reflect.DeepEqual(tun["dns-hijack"], wantDNSHijack) {
		t.Fatalf("dns-hijack = %#v, want %#v", tun["dns-hijack"], wantDNSHijack)
	}
	if compiled["external-controller"] != "127.0.0.1:39090" || compiled["secret"] != "runtime-secret" || compiled["allow-lan"] != false {
		t.Fatalf("runtime-owned controller overlay = %#v", compiled)
	}
	wantRules := []any{
		"RULE-SET,private,AUTO",
		"MATCH,DIRECT",
	}
	if !reflect.DeepEqual(compiled["rules"], wantRules) {
		t.Fatalf("rules = %#v, want %#v", compiled["rules"], wantRules)
	}
	if len(result.RuntimeRulesApplied) != 0 {
		t.Fatalf("runtime rule metadata = %#v", result.RuntimeRulesApplied)
	}
	summary := result.ExecutionSummary
	if summary == nil {
		t.Fatal("CompileTunnel omitted typed Mihomo execution summary")
	}
	if err := summary.Validate(); err != nil {
		t.Fatalf("typed Mihomo execution summary is invalid: %v", err)
	}
	if summary.TunExecutionMode != model.TunnelArtifactTunExecutionModeHostExternalFD ||
		!summary.HostAutoRouteEnabled || !summary.HostStrictRouteEnabled ||
		summary.ConfigTunEnabled || summary.ConfigAutoRouteEnabled ||
		summary.ConfigStrictRouteEnabled ||
		summary.ConfigRouteAutoDetectInterfaceEnabled ||
		!summary.DNSHijackEnabled || summary.TunStack != "mixed" ||
		summary.TunMTU != 9000 || summary.RouteRuleCount != 2 ||
		summary.ProxyCount != 1 || summary.ProxyGroupCount != 1 ||
		summary.FirstMatchRuleTarget != "DIRECT" {
		t.Fatalf("typed Mihomo execution summary = %#v", summary)
	}
}

func TestCompileTunnelFailsClosedForUnsafeProviderAndRuntimeProjection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		runtime RuntimeOptions
		wantErr string
	}{
		{
			name: "provider escapes home directory",
			content: `
rule-providers:
  unsafe:
    type: file
    path: ../outside.yaml
rules: [MATCH,DIRECT]
`,
			wantErr: "path must stay inside the Mihomo home directory",
		},
		{
			name: "runtime path does not exist",
			content: `
proxies:
  - name: NodeA
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-128-gcm
    password: password
rules: [MATCH,DIRECT]
`,
			runtime: RuntimeOptions{
				RuntimePolicy: &model.RuntimePolicy{Enabled: true},
				RuleOverlays: []model.RuleOverlay{{
					ID:        "unknown-path",
					Enabled:   true,
					Kind:      "DOMAIN",
					Value:     "example.com",
					FixedPath: &model.PathRef{Type: "node", Name: "Missing"},
				}},
			},
			wantErr: `unknown path "Missing"`,
		},
		{
			name: "source rules are not a sequence",
			content: `
rules:
  invalid: true
`,
			runtime: RuntimeOptions{
				RuntimePolicy: &model.RuntimePolicy{Enabled: true},
				RuleOverlays: []model.RuleOverlay{{
					ID:        "fixed",
					Enabled:   true,
					Kind:      "MATCH",
					FixedPath: &model.PathRef{Type: "direct"},
				}},
			},
			wantErr: "source rules must be a sequence",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profile, cfg, err := clash.ImportProfile("invalid.yaml", []byte(test.content))
			if err != nil {
				t.Fatalf("ImportProfile() error = %v", err)
			}
			result, err := CompileTunnel(profile, cfg, Options{
				SmartRouting:            true,
				EvaluationUnixSeconds:   1_700_000_000,
				HostExecutionCapability: tunnelCapabilityForTest(),
				Runtime:                 test.runtime,
			})
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("CompileTunnel() = (%#v, %v), want error containing %q", result, err, test.wantErr)
			}
		})
	}
}

func TestCompileTunnelDualStackCapturePreservesImportedIPv6ResolverPolicy(t *testing.T) {
	t.Parallel()
	for _, rootPolicy := range []string{"", "ipv6: false\n", "ipv6: true\n"} {
		for _, dnsPolicy := range []string{"", "  ipv6: false\n", "  ipv6: true\n"} {
			t.Run(strings.TrimSpace(rootPolicy)+"/dns:"+strings.TrimSpace(dnsPolicy), func(t *testing.T) {
				profile, cfg, err := clash.ImportProfile("dual-stack.yaml", []byte(rootPolicy+
					"dns:\n"+dnsPolicy+"  enable: true\n  nameserver: [https://dns.example/dns-query]\n"+
					"rules:\n  - MATCH,DIRECT\n"))
				if err != nil {
					t.Fatal(err)
				}
				before := copyMap(cfg.Raw)
				result, err := CompileTunnel(profile, cfg, Options{
					HostExecutionCapability: tunnelCapabilityForTest(),
					EvaluationUnixSeconds:   1_700_000_000,
				})
				if err != nil {
					t.Fatal(err)
				}
				compiled := decodeYAMLMap(t, result.ConfigYAML)
				if !reflect.DeepEqual(compiled["ipv6"], before["ipv6"]) ||
					!reflect.DeepEqual(compiled["dns"], before["dns"]) {
					t.Fatalf("dual-stack capture changed resolver policy: before=%#v compiled=%#v", before, compiled)
				}
				if !reflect.DeepEqual(cfg.Raw, before) {
					t.Fatal("dual-stack compilation mutated the original profile")
				}
			})
		}
	}
}

func TestCompileTunnelRedirPortFollowsHostIngressContract(t *testing.T) {
	profile, cfg, err := clash.ImportProfile("redirect.yaml", []byte("redir-port: 7892\nrules: ['MATCH,DIRECT']\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id       string
		platform model.HostPlatform
		want     any
	}{
		{"netpilot.android.mihomo.no-redir", model.HostPlatformAndroid, nil},
		{"netpilot.linux.mihomo", model.HostPlatformLinux, 7892},
		{"netpilot.test.no-redir", model.HostPlatformLinux, nil},
	} {
		capability := tunnelCapabilityForTest()
		capability.CapabilityID = tc.id
		capability.Platform = tc.platform
		result, err := CompileTunnel(profile, cfg, Options{HostExecutionCapability: capability, EvaluationUnixSeconds: 1700000000})
		if err != nil {
			t.Fatal(err)
		}
		port := decodeYAMLMap(t, result.ConfigYAML)["redir-port"]
		if port != tc.want {
			t.Fatalf("%s redir-port = %v, want %v", tc.id, port, tc.want)
		}
	}
}

func TestCompileReportsYAMLMarshalFailure(t *testing.T) {
	t.Parallel()

	result, err := Compile(
		&model.Profile{ID: "profile-invalid"},
		&clash.Config{Raw: map[string]any{"unsupported": failingYAMLValue{}}},
	)
	if err == nil || !strings.Contains(err.Error(), "marshal yaml") {
		t.Fatalf("Compile() = (%#v, %v), want marshal error", result, err)
	}
}

type failingYAMLValue struct{}

func (failingYAMLValue) MarshalYAML() (any, error) {
	return nil, errors.New("intentional marshal failure")
}

func tunnelCapabilityForTest() *model.TunnelArtifactHostExecutionCapability {
	autoRoute := true
	strictRoute := true
	autoDetect := true
	return &model.TunnelArtifactHostExecutionCapability{
		CapabilityID: "netpilot.test.mihomo",
		Revision:     1,
		Platform:     model.HostPlatformAndroid,
		IngressMode:  model.TunnelArtifactIngressModeTun,
		Tun: &model.TunnelArtifactTunExecutionCapability{
			Addresses:      []string{"10.77.0.1/30", "fd00::1/126"},
			MTU:            9000,
			DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack,
			DNSAddresses:   []string{"10.77.0.2", "fd00::2"},
			AutoRoute:      &autoRoute,
			StrictRoute:    &strictRoute,
			Stack:          "mixed",
		},
		RouteAutoDetectInterface: &autoDetect,
		RuleSetPolicy:            model.TunnelArtifactRuleSetPolicyEngineManagedRemote,
		OwnerRuleResolution:      model.TunnelArtifactOwnerRuleResolutionUnavailable,
	}
}

func TestCopyMapDeepCopiesNestedContainers(t *testing.T) {
	t.Parallel()

	source := map[string]any{
		"nested": map[string]any{"value": "original"},
		"list": []any{
			map[string]any{"value": "original"},
			[]any{"original"},
		},
	}
	copied := copyMap(source)
	copied["nested"].(map[string]any)["value"] = "changed"
	copied["list"].([]any)[0].(map[string]any)["value"] = "changed"
	copied["list"].([]any)[1].([]any)[0] = "changed"

	if got := source["nested"].(map[string]any)["value"]; got != "original" {
		t.Fatalf("nested map alias changed source to %#v", got)
	}
	if got := source["list"].([]any)[0].(map[string]any)["value"]; got != "original" {
		t.Fatalf("map in slice alias changed source to %#v", got)
	}
	if got := source["list"].([]any)[1].([]any)[0]; got != "original" {
		t.Fatalf("nested slice alias changed source to %#v", got)
	}
}

func FuzzCompile(f *testing.F) {
	seeds := []string{
		"{}\n",
		"0: 080\n",
		"port: 8080\n",
		"proxies:\n  - name: demo\n    type: ss\n    server: 127.0.0.1\n    port: 8388\n",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, content string) {
		profile, cfg, err := clash.ImportProfile("fuzz.yaml", []byte(content))
		if err != nil {
			return
		}
		before := copyMap(cfg.Raw)
		result, err := Compile(profile, cfg)
		if err != nil {
			return
		}
		if result == nil || result.Target != "mihomo" || len(result.ConfigHash) != 16 {
			t.Fatalf("invalid result metadata: %#v", result)
		}
		decodeYAMLMap(t, result.ConfigYAML)
		if !reflect.DeepEqual(cfg.Raw, before) {
			t.Fatalf("Compile mutated source: got=%#v want=%#v", cfg.Raw, before)
		}
	})
}

func decodeYAMLMap(t testing.TB, content string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := yaml.Unmarshal([]byte(content), &decoded); err != nil {
		t.Fatalf("decode compiled YAML: %v\n%s", err, content)
	}
	if decoded == nil {
		t.Fatalf("compiled YAML decoded to nil map: %q", content)
	}
	return decoded
}
