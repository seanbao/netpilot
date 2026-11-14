package mihomo

import (
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

func TestCompileNormalizesPathsInExportedProviderMaps(t *testing.T) {
	source := []byte("proxy-providers:\n  remote: {type: http, path: null}\nrule-providers:\n  local: {type: file, Path: 'providers\\rules.yaml'}\n")
	p, cfg, err := clash.ImportProfile("export.yaml", source)
	if err != nil {
		t.Fatal(err)
	}
	before := copyMap(cfg.Raw)
	result, err := Compile(p, cfg)
	if err != nil {
		t.Fatal(err)
	}
	out := decodeYAMLMap(t, result.ConfigYAML)
	remote := out["proxy-providers"].(map[string]any)["remote"].(map[string]any)
	local := out["rule-providers"].(map[string]any)["local"].(map[string]any)
	if _, ok := remote["path"]; ok || !reflect.DeepEqual(local, map[string]any{"type": "file", "path": "providers/rules.yaml"}) ||
		!reflect.DeepEqual(before, cfg.Raw) {
		t.Fatal("export did not preserve the source and normalize the provider paths")
	}
	cfg.RuleProviders["local"]["Path"] = "..\\outside"
	if _, err := Compile(p, cfg); err == nil {
		t.Fatal("export accepted a provider path outside the home directory")
	}
}

func TestCompileTunnelManagedProviderPaths(t *testing.T) {
	for _, field := range []string{"proxy-providers", "rule-providers"} {
		for _, tc := range []struct {
			name, kind string
			path       any
			want       string
			reject     bool
		}{
			{"http null", "http", nil, "", false},
			{"http empty", "http", "", "", false},
			{"inline null", "inline", nil, "", false},
			{"inline empty", "inline", "", "", false},
			{"inline blank", "inline", " \t", "", false},
			{"file null", "file", nil, "", true},
			{"file empty", "file", "", "", true},
			{"file missing", "file", nil, "", true},
			{"file relative", "file", "  providers\\list.yaml  ", "providers/list.yaml", false},
			{"clean relative", "http", "a\\..\\providers/./list.yaml", "providers/list.yaml", false},
			{"backslash escape", "file", "..\\secret.yaml", "", true},
			{"nested escape", "inline", "a/../../secret.yaml", "", true},
			{"absolute", "http", "/rules/list.yaml", "", true},
			{"drive absolute", "file", "C:\\foo.yaml", "", true},
			{"drive relative", "http", "c:foo.yaml", "", true},
			{"drive after clean", "file", "dir/../C:foo.yaml", "", true},
			{"unc", "inline", "\\\\server\\share", "", true},
			{"nul", "http", "prefix\x00/../file", "", true},
			{"dot", "file", "unused/..", "", true},
			{"parent", "file", "..", "", true},
			{"map", "inline", map[string]any{"key": "value"}, "", true},
			{"sequence", "http", []any{"a"}, "", true},
		} {
			t.Run(field+"/"+tc.name, func(t *testing.T) {
				provider := map[string]any{"type": tc.kind, "url": "https://feed.example/list.yaml"}
				if tc.name != "file missing" {
					provider["path"] = tc.path
				}
				cfg := &clash.Config{Raw: map[string]any{field: map[string]any{"feed": provider}}}
				source := copyMap(cfg.Raw)
				result, err := CompileTunnel(&model.Profile{ID: "source"}, cfg, Options{
					EvaluationUnixSeconds: 1, HostExecutionCapability: tunnelCapabilityForTest(),
				})
				if !reflect.DeepEqual(cfg.Raw, source) {
					t.Fatal("compiler changed the caller's provider")
				}
				if tc.reject {
					if err == nil || !strings.Contains(err.Error(), "path") {
						t.Fatalf("expected provider path error, got %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				out := decodeYAMLMap(t, result.ConfigYAML)
				got, present := out[field].(map[string]any)["feed"].(map[string]any)["path"]
				if present != (tc.want != "") || present && got != tc.want {
					t.Fatalf("compiled path = %v (present %t), want %q", got, present, tc.want)
				}
			})
		}
	}
}

func TestCompileTunnelRejectsInvalidExecutionOptions(t *testing.T) {
	t.Parallel()

	validCapability := tunnelCapabilityForTest()
	selfContainedCapability := tunnelCapabilityForTest()
	selfContainedCapability.RuleSetPolicy = model.TunnelArtifactRuleSetPolicySelfContained

	tests := []struct {
		name    string
		options Options
		wantErr string
	}{
		{
			name: "non-positive evaluation time",
			options: Options{
				HostExecutionCapability: validCapability,
			},
			wantErr: "evaluation time must be positive",
		},
		{
			name: "missing Host capability",
			options: Options{
				EvaluationUnixSeconds: 1,
			},
			wantErr: "host execution capability: is required",
		},
		{
			name: "unsupported rule set ownership",
			options: Options{
				EvaluationUnixSeconds:   1,
				HostExecutionCapability: selfContainedCapability,
			},
			wantErr: "Host rule-set policy must be engine-managed-remote",
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			result, err := CompileTunnel(
				&model.Profile{ID: "profile"},
				&clash.Config{Raw: map[string]any{}},
				test.options,
			)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("CompileTunnel() = (%#v, %v), want error containing %q", result, err, test.wantErr)
			}
		})
	}
}

func TestApplyHostTunnelOverlayRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		out        map[string]any
		capability *model.TunnelArtifactHostExecutionCapability
		wantErr    string
	}{
		{
			name:    "missing capability",
			out:     map[string]any{},
			wantErr: "Host TUN execution capability is required",
		},
		{
			name:       "tun is not mapping",
			out:        map[string]any{"tun": "invalid"},
			capability: tunnelCapabilityForTest(),
			wantErr:    "source tun must be a mapping",
		},
		{
			name:       "dns is not mapping",
			out:        map[string]any{"dns": []any{"invalid"}},
			capability: tunnelCapabilityForTest(),
			wantErr:    "source dns must be a mapping",
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if err := applyHostTunnelOverlay(test.out, test.capability); err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("applyHostTunnelOverlay() error = %v, want error containing %q", err, test.wantErr)
			}
		})
	}
}

func TestApplyClashAPIOverlayValidationAndDisablement(t *testing.T) {
	t.Parallel()

	t.Run("disabled removes imported controller credentials", func(t *testing.T) {
		t.Parallel()
		out := map[string]any{
			"external-controller":     "0.0.0.0:9090",
			"external-controller-tls": "0.0.0.0:9443",
			"secret":                  "imported-secret",
		}
		if err := applyClashAPIOverlay(out, &model.ClashAPI{}); err != nil {
			t.Fatalf("applyClashAPIOverlay() error = %v", err)
		}
		if len(out) != 0 {
			t.Fatalf("disabled API retained imported fields: %#v", out)
		}
	})

	tests := []struct {
		name       string
		controller string
		wantErr    string
	}{
		{name: "empty", controller: "  ", wantErr: "external controller is required"},
		{name: "missing port", controller: "127.0.0.1", wantErr: "must be a host:port"},
		{name: "LAN address", controller: "192.0.2.10:9090", wantErr: "must be loopback-only"},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := applyClashAPIOverlay(map[string]any{}, &model.ClashAPI{
				Enabled:            true,
				ExternalController: test.controller,
			})
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("applyClashAPIOverlay() error = %v, want error containing %q", err, test.wantErr)
			}
		})
	}

	t.Run("localhost is accepted", func(t *testing.T) {
		t.Parallel()
		out := map[string]any{}
		api := &model.ClashAPI{Enabled: true, ExternalController: "localhost:9090", Secret: "secret"}
		if err := applyClashAPIOverlay(out, api); err != nil {
			t.Fatalf("applyClashAPIOverlay() error = %v", err)
		}
		if out["external-controller"] != api.ExternalController || out["secret"] != api.Secret {
			t.Fatalf("API overlay = %#v, want controller and secret", out)
		}
	})
}

func TestPrependRuntimeRulesControlFlowAndErrors(t *testing.T) {
	t.Parallel()

	t.Run("disabled learning keeps fixed instructions and does not grant retained candidates", func(t *testing.T) {
		t.Parallel()
		out := map[string]any{"rules": []any{"MATCH,DIRECT"}}
		fixedPath := model.PathRef{Type: "direct"}
		applied, err := prependRuntimeRules(out, &clash.Config{}, RuntimeOptions{
			RuntimePolicy: &model.RuntimePolicy{Enabled: false},
			RuleOverlays: []model.RuleOverlay{
				{
					ID:        "fixed",
					Enabled:   true,
					Kind:      "DOMAIN",
					Value:     "fixed.example",
					FixedPath: &fixedPath,
				},
				{
					ID:             "candidate",
					Enabled:        true,
					Kind:           "DOMAIN-SUFFIX",
					Value:          "candidate.example",
					CandidatePaths: []model.PathRef{{Type: "direct"}},
				},
			},
		}, 100)
		if err != nil {
			t.Fatalf("prependRuntimeRules() error = %v", err)
		}
		wantRules := []any{
			"MATCH,DIRECT",
		}
		if !reflect.DeepEqual(out["rules"], wantRules) {
			t.Fatalf("rules = %#v, want %#v", out["rules"], wantRules)
		}
		if len(applied) != 0 {
			t.Fatalf("applied = %#v, fixed instructions belong to independent native post-match collection", applied)
		}
	})

	t.Run("empty source path name fails closed", func(t *testing.T) {
		t.Parallel()
		_, err := prependRuntimeRules(map[string]any{}, &clash.Config{
			Proxies: []map[string]any{{"name": "  "}},
		}, RuntimeOptions{}, 100)
		if err == nil || !strings.Contains(err.Error(), "proxy or group has an empty name") {
			t.Fatalf("prependRuntimeRules() error = %v, want empty name error", err)
		}
	})

	t.Run("invalid fixed overlay rule is attributed", func(t *testing.T) {
		t.Parallel()
		path := model.PathRef{Type: "direct"}
		_, err := prependRuntimeRules(map[string]any{}, &clash.Config{}, RuntimeOptions{
			RuleOverlays: []model.RuleOverlay{{
				ID:        "broken-fixed",
				Enabled:   true,
				Kind:      "PROCESS-NAME",
				Value:     "browser",
				FixedPath: &path,
			}},
		}, 100)
		if err == nil || !strings.Contains(err.Error(), `runtime rule fixed_overlay "broken-fixed"`) {
			t.Fatalf("prependRuntimeRules() error = %v, want attributed rule error", err)
		}
	})

	t.Run("no runtime rules is a no-op", func(t *testing.T) {
		t.Parallel()
		out := map[string]any{}
		applied, err := prependRuntimeRules(out, &clash.Config{}, RuntimeOptions{}, 100)
		if err != nil || applied != nil || len(out) != 0 {
			t.Fatalf("prependRuntimeRules() = (%#v, %v), out=%#v want no-op", applied, err, out)
		}
	})

	t.Run("retained invalid candidate does not become an executable primary", func(t *testing.T) {
		t.Parallel()
		out := map[string]any{"rules": []any{"MATCH,DIRECT"}}
		applied, err := prependRuntimeRules(out, &clash.Config{}, RuntimeOptions{
			RuleOverlays: []model.RuleOverlay{{
				ID:             "broken-primary",
				Enabled:        true,
				Kind:           "MATCH",
				CandidatePaths: []model.PathRef{{Type: "unsupported"}},
			}},
		}, 100)
		if err != nil || len(applied) != 0 || !reflect.DeepEqual(out["rules"], []any{"MATCH,DIRECT"}) {
			t.Fatalf("pending candidate changed native rules: %+v %v %+v", applied, err, out)
		}
	})

	t.Run("fixed MATCH does not fabricate absent original rules", func(t *testing.T) {
		t.Parallel()
		out := map[string]any{}
		path := model.PathRef{Type: "direct"}
		applied, err := prependRuntimeRules(out, &clash.Config{}, RuntimeOptions{
			RuleOverlays: []model.RuleOverlay{{
				ID:        "fixed",
				Enabled:   true,
				Kind:      "MATCH",
				FixedPath: &path,
			}},
		}, 100)
		if err != nil {
			t.Fatalf("prependRuntimeRules() error = %v", err)
		}
		if len(out) != 0 || len(applied) != 0 {
			t.Fatalf("prependRuntimeRules() applied=%#v out=%#v", applied, out)
		}
	})
}

func TestMihomoExecutionSummaryValidatesCompiledArtifact(t *testing.T) {
	t.Parallel()

	validOut := func() map[string]any {
		return map[string]any{
			"tun": map[string]any{
				"enable":                false,
				"auto-route":            false,
				"strict-route":          false,
				"auto-detect-interface": false,
				"dns-hijack":            []any{"any:53"},
			},
			"rules": []any{"MATCH,DIRECT"},
		}
	}
	validConfig := &clash.Config{}

	tests := []struct {
		name       string
		out        func() map[string]any
		capability func() *model.TunnelArtifactHostExecutionCapability
		wantErr    string
	}{
		{
			name: "complete Host capability is required",
			out:  validOut,
			capability: func() *model.TunnelArtifactHostExecutionCapability {
				return nil
			},
			wantErr: "complete Host TUN execution capability is required",
		},
		{
			name: "compiled tun mapping is required",
			out: func() map[string]any {
				return map[string]any{"rules": []any{"MATCH,DIRECT"}}
			},
			capability: tunnelCapabilityForTest,
			wantErr:    "compiled tun mapping is required",
		},
		{
			name: "compiled tun must be a mapping",
			out: func() map[string]any {
				return map[string]any{
					"tun":   "invalid",
					"rules": []any{"MATCH,DIRECT"},
				}
			},
			capability: tunnelCapabilityForTest,
			wantErr:    "tun must be a mapping",
		},
		{
			name: "compiled TUN booleans are required",
			out: func() map[string]any {
				out := validOut()
				delete(out["tun"].(map[string]any), "enable")
				return out
			},
			capability: tunnelCapabilityForTest,
			wantErr:    "compiled tun.enable must be a boolean",
		},
		{
			name: "DNS hijack sequence cannot be empty",
			out: func() map[string]any {
				out := validOut()
				out["tun"].(map[string]any)["dns-hijack"] = []any{}
				return out
			},
			capability: tunnelCapabilityForTest,
			wantErr:    "compiled tun.dns-hijack must be a non-empty sequence",
		},
		{
			name: "compiled rules must be a sequence",
			out: func() map[string]any {
				out := validOut()
				out["rules"] = map[string]any{"invalid": true}
				return out
			},
			capability: tunnelCapabilityForTest,
			wantErr:    "compiled rules must be a sequence",
		},
		{
			name: "summary model validation remains authoritative",
			out:  validOut,
			capability: func() *model.TunnelArtifactHostExecutionCapability {
				capability := tunnelCapabilityForTest()
				capability.Tun.Stack = "invalid"
				return capability
			},
			wantErr: "TUN stack is unsupported",
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			summary, err := mihomoExecutionSummary(
				test.out(),
				validConfig,
				test.capability(),
			)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf(
					"mihomoExecutionSummary() = (%#v, %v), want error containing %q",
					summary,
					err,
					test.wantErr,
				)
			}
		})
	}
}

func TestMihomoExecutionSummaryHelpers(t *testing.T) {
	t.Parallel()

	sequence, err := sequenceValue(nil, "rules")
	if err != nil || sequence != nil {
		t.Fatalf("sequenceValue(nil) = (%#v, %v), want nil, nil", sequence, err)
	}
	rules := []any{
		42,
		"DOMAIN,example.com,DIRECT",
		" match , AUTO ",
	}
	if target := firstMihomoMatchRuleTarget(rules); target != "AUTO" {
		t.Fatalf("firstMihomoMatchRuleTarget() = %q, want AUTO", target)
	}
	if target := firstMihomoMatchRuleTarget([]any{"DOMAIN,example.com,DIRECT"}); target != "" {
		t.Fatalf("firstMihomoMatchRuleTarget(no match) = %q, want empty", target)
	}
}

func TestMihomoPathTargetValidation(t *testing.T) {
	t.Parallel()

	known := map[string]struct{}{"DIRECT": {}, "NodeA": {}}
	tests := []struct {
		name    string
		path    model.PathRef
		want    string
		wantErr string
	}{
		{name: "direct", path: model.PathRef{Type: "DIRECT"}, want: "DIRECT"},
		{name: "proxy alias", path: model.PathRef{Type: " proxy ", Name: " NodeA "}, want: "NodeA"},
		{name: "unsupported type", path: model.PathRef{Type: "url-test"}, wantErr: "unsupported path type"},
		{name: "empty target", path: model.PathRef{Type: "node"}, wantErr: "path target is invalid"},
		{name: "delimiter injection", path: model.PathRef{Type: "node", Name: "NodeA,REJECT"}, wantErr: "path target is invalid"},
		{name: "unknown target", path: model.PathRef{Type: "node", Name: "Missing"}, wantErr: `unknown path "Missing"`},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := mihomoPathTarget(test.path, known)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("mihomoPathTarget() = (%q, %v), want error containing %q", got, err, test.wantErr)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("mihomoPathTarget() = (%q, %v), want (%q, nil)", got, err, test.want)
			}
		})
	}
}

func TestMihomoRuntimeRuleValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		kind      string
		value     string
		wantRule  string
		wantKind  string
		wantValue string
		wantErr   string
	}{
		{name: "match", kind: " match ", wantRule: "MATCH,DIRECT", wantKind: "MATCH"},
		{name: "domain", kind: "domain", value: " example.com ", wantRule: "DOMAIN,example.com,DIRECT", wantKind: "DOMAIN", wantValue: "example.com"},
		{name: "IPv6 CIDR normalization", kind: "IP-CIDR6", value: "2001:db8::1/64", wantRule: "IP-CIDR6,2001:db8::/64,DIRECT", wantKind: "IP-CIDR6", wantValue: "2001:db8::/64"},
		{name: "delimiter injection", kind: "DOMAIN", value: "example.com,REJECT", wantErr: "match value is invalid"},
		{name: "MATCH with value", kind: "MATCH", value: "unexpected", wantErr: "MATCH value must be empty"},
		{name: "empty domain", kind: "DOMAIN-SUFFIX", wantErr: "match value is required"},
		{name: "invalid CIDR", kind: "IP-CIDR", value: "not-a-prefix", wantErr: "match CIDR is invalid"},
		{name: "wrong address family", kind: "IP-CIDR6", value: "192.0.2.1/24", wantErr: "match CIDR is invalid"},
		{name: "unsupported kind", kind: "PROCESS-NAME", value: "browser", wantErr: "is unsupported"},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			rule, kind, value, err := mihomoRuntimeRule(test.kind, test.value, "DIRECT")
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("mihomoRuntimeRule() = (%q, %q, %q, %v), want error containing %q", rule, kind, value, err, test.wantErr)
				}
				return
			}
			if err != nil || rule != test.wantRule || kind != test.wantKind || value != test.wantValue {
				t.Fatalf("mihomoRuntimeRule() = (%q, %q, %q, %v), want (%q, %q, %q, nil)", rule, kind, value, err, test.wantRule, test.wantKind, test.wantValue)
			}
		})
	}
}

func TestValidateManagedProvidersRejectsUnsafeShapes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		out     map[string]any
		wantErr string
	}{
		{
			name:    "provider collection is not mapping",
			out:     map[string]any{"rule-providers": []any{}},
			wantErr: "rule-providers must be a mapping",
		},
		{
			name: "provider entry is not mapping",
			out: map[string]any{"proxy-providers": map[string]any{
				"subscription": "invalid",
			}},
			wantErr: `proxy-providers "subscription" must be a mapping`,
		},
		{
			name: "missing type",
			out: map[string]any{"rule-providers": map[string]any{
				"rules": map[string]any{},
			}},
			wantErr: `unsupported type ""`,
		},
		{
			name: "invalid remote URL",
			out: map[string]any{"rule-providers": map[string]any{
				"rules": map[string]any{"type": "http", "url": "file:///tmp/rules.yaml"},
			}},
			wantErr: "invalid remote URL",
		},
		{
			name: "unsupported provider type",
			out: map[string]any{"proxy-providers": map[string]any{
				"subscription": map[string]any{"type": "exec"},
			}},
			wantErr: `unsupported type "exec"`,
		},
		{
			name: "absolute provider path",
			out: map[string]any{"rule-providers": map[string]any{
				"rules": map[string]any{"type": "file", "path": "/tmp/rules.yaml"},
			}},
			wantErr: "path must stay inside the Mihomo home directory",
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := validateManagedProviders(test.out)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("validateManagedProviders() error = %v, want error containing %q", err, test.wantErr)
			}
		})
	}
}

func TestValidateManagedProviderAcceptsSafeLocalAndRemoteSources(t *testing.T) {
	t.Parallel()

	tests := []map[string]any{
		{"type": "http", "url": "https://rules.example/list.yaml", "path": "rules/list.yaml"},
		{"type": "file", "path": "providers/local.yaml"},
		{"type": "inline"},
	}
	for _, provider := range tests {
		provider := provider
		t.Run(reflect.ValueOf(provider["type"]).String(), func(t *testing.T) {
			t.Parallel()
			if err := validateManagedProvider("rule-providers", "safe", provider); err != nil {
				t.Fatalf("validateManagedProvider(%#v) error = %v", provider, err)
			}
		})
	}
}
