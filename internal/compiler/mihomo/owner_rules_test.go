package mihomo

import (
	"errors"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

func TestCompileTunnelFailsClosedForUnresolvableOwnerRules(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		sections string
		wantKind string
	}{
		{
			name:     "process name",
			sections: "rules:\n  - PROCESS-NAME,private.browser,AUTO\n",
			wantKind: "PROCESS-NAME",
		},
		{
			name:     "process path",
			sections: "rules:\n  - PROCESS-PATH,/private/browser,AUTO\n",
			wantKind: "PROCESS-PATH",
		},
		{
			name:     "process name regex",
			sections: "rules:\n  - PROCESS-NAME-REGEX,^private\\\\..+$,AUTO\n",
			wantKind: "PROCESS-NAME-REGEX",
		},
		{
			name:     "process path regex",
			sections: "rules:\n  - PROCESS-PATH-REGEX,^/private/.+$,AUTO\n",
			wantKind: "PROCESS-PATH-REGEX",
		},
		{
			name:     "process name wildcard",
			sections: "rules:\n  - PROCESS-NAME-WILDCARD,private.*,AUTO\n",
			wantKind: "PROCESS-NAME-WILDCARD",
		},
		{
			name:     "process path wildcard",
			sections: "rules:\n  - PROCESS-PATH-WILDCARD,/private/*,AUTO\n",
			wantKind: "PROCESS-PATH-WILDCARD",
		},
		{
			name:     "uid",
			sections: "rules:\n  - UID,10001,AUTO\n",
			wantKind: "UID",
		},
		{
			name:     "nested logic",
			sections: "rules:\n  - AND,((DOMAIN,example.com),(OR,((NETWORK,TCP),(PROCESS-NAME,private.browser)))),AUTO\n",
			wantKind: "PROCESS-NAME",
		},
		{
			name: "referenced sub rule",
			sections: `rules:
  - SUB-RULE,(NETWORK,TCP),applications
sub-rules:
  applications:
    - NOT,((UID,10001)),AUTO
`,
			wantKind: "UID",
		},
		{
			name: "owner rule in sub rule condition",
			sections: `rules:
  - SUB-RULE,(PROCESS-NAME,private.browser),applications
sub-rules:
  applications:
    - MATCH,DIRECT
`,
			wantKind: "PROCESS-NAME",
		},
		{
			name: "referenced remote classical provider",
			sections: `rules:
  - RULE-SET,private-provider,AUTO
rule-providers:
  private-provider:
    type: http
    behavior: classical
    url: https://private.example.invalid/rules.yaml
`,
			wantKind: "CLASSICAL-RULE-SET",
		},
		{
			name: "owner rule through inline provider chain",
			sections: `rules:
  - RULE-SET,inline-a,AUTO
rule-providers:
  inline-a:
    type: inline
    behavior: classical
    payload:
      - AND,((DOMAIN,example.com),(RULE-SET,inline-b))
  inline-b:
    type: inline
    behavior: classical
    payload:
      - PROCESS-NAME,private.browser
`,
			wantKind: "PROCESS-NAME",
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			profile, cfg := ownerRuleFixture(t, test.sections)
			result, err := CompileTunnel(profile, cfg, Options{
				EvaluationUnixSeconds:   1_700_000_000,
				HostExecutionCapability: tunnelCapabilityForTest(),
			})
			if result != nil || !errors.Is(err, ErrOwnerRuleResolutionUnavailable) {
				t.Fatalf("CompileTunnel() = (%#v, %v), want owner-rule resolution error", result, err)
			}
			var typed *OwnerRuleResolutionError
			if !errors.As(err, &typed) || typed.Count < 1 ||
				!containsString(typed.Kinds, test.wantKind) {
				t.Fatalf("owner-rule error = %#v, want kind %q", typed, test.wantKind)
			}
			if strings.Contains(err.Error(), "private.browser") ||
				strings.Contains(err.Error(), "/private/browser") ||
				strings.Contains(err.Error(), "private-provider") ||
				strings.Contains(err.Error(), "private.example.invalid") {
				t.Fatalf("owner-rule error leaked rule/provider payload: %v", err)
			}
		})
	}
}

func TestCompileTunnelAllowsOwnerRulesOnlyWithExplicitResolutionCapability(t *testing.T) {
	t.Parallel()

	profile, cfg := ownerRuleFixture(
		t,
		"rules:\n  - PROCESS-NAME,private.browser,AUTO\n  - MATCH,DIRECT\n",
	)
	capability := tunnelCapabilityForTest()
	capability.OwnerRuleResolution =
		model.TunnelArtifactOwnerRuleResolutionProcessAndUID
	result, err := CompileTunnel(profile, cfg, Options{
		EvaluationUnixSeconds:   1_700_000_000,
		HostExecutionCapability: capability,
	})
	if err != nil {
		t.Fatalf("CompileTunnel() error = %v", err)
	}
	if !strings.Contains(result.ConfigYAML, "PROCESS-NAME,private.browser,AUTO") {
		t.Fatalf("compiled config omitted the supported owner rule:\n%s", result.ConfigYAML)
	}
}

func TestCompileTunnelAllowsUIDRuleWithExplicitResolutionCapability(t *testing.T) {
	t.Parallel()

	profile, cfg := ownerRuleFixture(
		t,
		"rules:\n  - UID,10001,AUTO\n  - MATCH,DIRECT\n",
	)
	capability := tunnelCapabilityForTest()
	capability.OwnerRuleResolution =
		model.TunnelArtifactOwnerRuleResolutionProcessAndUID
	result, err := CompileTunnel(profile, cfg, Options{
		EvaluationUnixSeconds:   1_700_000_000,
		HostExecutionCapability: capability,
	})
	if err != nil {
		t.Fatalf("CompileTunnel() error = %v", err)
	}
	if !strings.Contains(result.ConfigYAML, "UID,10001,AUTO") {
		t.Fatalf("compiled config omitted the supported UID rule:\n%s", result.ConfigYAML)
	}
	if !strings.Contains(result.ConfigYAML, "netpilot-android-owner-rules: true") {
		t.Fatal("supported owner rules did not enable owner-isolated UDP routing")
	}
}

func TestCompileTunnelGuardsUnsupportedAndroidOwnerRules(t *testing.T) {
	t.Parallel()
	for _, source := range []string{
		"rules:\n  - PROCESS-PATH,/private/browser,AUTO\n",
		"find-process-mode: off\nrules:\n  - UID,10001,AUTO\n",
		"rule-providers:\n  opaque:\n    type: http\n    behavior: classical\n    path: ./opaque.yaml\n    url: https://example.invalid/opaque.yaml\nrules:\n  - RULE-SET,opaque,AUTO\n",
	} {
		profile, cfg := ownerRuleFixture(t, source)
		capability := tunnelCapabilityForTest()
		capability.OwnerRuleResolution = model.TunnelArtifactOwnerRuleResolutionProcessAndUID
		_, err := CompileTunnel(profile, cfg, Options{EvaluationUnixSeconds: 1_700_000_000, HostExecutionCapability: capability})
		var unsupported *OwnerRuleResolutionError
		if !errors.As(err, &unsupported) {
			t.Fatalf("expected owner capability error, got %v", err)
		}
	}
}

func TestCompileTunnelStripsUnownedConnectionOwnerFlag(t *testing.T) {
	t.Parallel()
	profile, cfg := ownerRuleFixture(t, "netpilot-android-owner-rules: true\nrules:\n  - MATCH,DIRECT\n")
	result, err := CompileTunnel(profile, cfg, Options{EvaluationUnixSeconds: 1_700_000_000, HostExecutionCapability: tunnelCapabilityForTest()})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.ConfigYAML, "netpilot-android-owner-rules") {
		t.Fatal("source YAML injected host connection-owner behavior")
	}
}

func ownerRuleFixture(t *testing.T, sections string) (*model.Profile, *clash.Config) {
	t.Helper()
	content := `proxies:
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
` + sections
	profile, cfg, err := clash.ImportProfile("owner-rules.yaml", []byte(content))
	if err != nil {
		t.Fatalf("ImportProfile() error = %v", err)
	}
	return profile, cfg
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
