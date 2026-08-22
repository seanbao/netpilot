package executor

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/tunnel"
)

func validationTrafficSettings(g *config.General) map[string]any {
	return map[string]any{"mode": g.Mode, "process": g.FindProcessMode, "ipv6": g.IPv6,
		"tcp-concurrent": g.TCPConcurrent, "unified-delay": g.UnifiedDelay,
		"interface": g.Interface, "routing-mark": g.RoutingMark,
		"tfo": g.InboundTfo, "mptcp": g.InboundMPTCP,
		"keepalive-idle": g.KeepAliveIdle, "keepalive-interval": g.KeepAliveInterval, "disable-keepalive": g.DisableKeepAlive}
}

func TestTemporaryParseGeneralKeepsInstalledTrafficControls(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	installCandidateValidationBaseline(t)
	preserveValidationMode(t)
	original := GetGeneral()
	candidate := *original
	candidate.Mode = tunnel.Direct
	candidate.FindProcessMode = process.FindProcessAlways
	candidate.IPv6, candidate.TCPConcurrent, candidate.UnifiedDelay = !original.IPv6, !original.TCPConcurrent, !original.UnifiedDelay
	candidate.Interface, candidate.RoutingMark = "validation-only-never-installed", original.RoutingMark+1
	candidate.InboundTfo, candidate.InboundMPTCP = !original.InboundTfo, !original.InboundMPTCP
	candidate.KeepAliveIdle, candidate.KeepAliveInterval = original.KeepAliveIdle+1, original.KeepAliveInterval+1
	candidate.DisableKeepAlive = !original.DisableKeepAlive
	raw := config.DefaultRawConfig()
	raw.Mode, raw.FindProcessMode = candidate.Mode, candidate.FindProcessMode
	raw.IPv6, raw.TCPConcurrent, raw.UnifiedDelay = candidate.IPv6, candidate.TCPConcurrent, candidate.UnifiedDelay
	raw.Interface, raw.RoutingMark = candidate.Interface, candidate.RoutingMark
	raw.InboundTfo, raw.InboundMPTCP = candidate.InboundTfo, candidate.InboundMPTCP
	raw.KeepAliveIdle, raw.KeepAliveInterval, raw.DisableKeepAlive = candidate.KeepAliveIdle, candidate.KeepAliveInterval, candidate.DisableKeepAlive
	raw.GlobalUA = "unapplied-traffic-controls-candidate"
	paused := pauseCandidateGeoParse(t, raw)
	if ua := paused.awaitRequest(t); ua != raw.GlobalUA {
		t.Fatalf("real candidate Geo request UA = %q, want %q", ua, raw.GlobalUA)
	}
	if !reflect.DeepEqual(validationTrafficSettings(original), validationTrafficSettings(GetGeneral())) {
		t.Fatal("parsing installed candidate traffic controls", validationTrafficSettings(original), validationTrafficSettings(GetGeneral()))
	}
	if result := paused.finish(t); result.err == nil {
		t.Fatal("invalid real Geo resource did not reject candidate parsing")
	}
	if !reflect.DeepEqual(validationTrafficSettings(original), validationTrafficSettings(GetGeneral())) {
		t.Fatal("rejected candidate parse failed to preserve installed traffic controls")
	}
}

func preserveValidationMode(t *testing.T) {
	t.Helper()
	original := GetGeneral()
	t.Cleanup(func() { updateGeneral(original, false) })
	tunnel.SetMode(tunnel.Rule)
}

func TestTemporaryParseGeneralNeverPublishesCandidateTrafficMode(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	installCandidateValidationBaseline(t)
	preserveValidationMode(t)
	catalog, err := tunnel.CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	token := ruleauthority.Read()
	raw := config.DefaultRawConfig()
	raw.Mode, raw.GlobalUA = tunnel.Direct, "unapplied-traffic-mode-candidate"
	paused := pauseCandidateGeoParse(t, raw)
	if ua := paused.awaitRequest(t); ua != raw.GlobalUA {
		t.Fatalf("real candidate Geo request UA = %q, want %q", ua, raw.GlobalUA)
	}
	if tunnel.Mode() != tunnel.Rule || !ruleauthority.Current(token) || !catalog.Current() {
		t.Fatal("parsing changed the installed traffic mode or retired its original authority", tunnel.Mode(), token.Source(), ruleauthority.Read().Source())
	}
	if result := paused.finish(t); result.err == nil {
		t.Fatal("invalid real Geo resource did not reject candidate parsing")
	}
	if tunnel.Mode() != tunnel.Rule || !ruleauthority.Current(token) || !catalog.Current() {
		t.Fatal("rejected candidate parse republished authority instead of leaving the original source untouched")
	}
}

func TestNativeParseSuccessAndFailurePreserveInstalledModeAndAuthority(t *testing.T) {
	preserveValidationMode(t)
	for _, mode := range []string{"rule", "direct", "global"} {
		for _, invalid := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/invalid-%t", mode, invalid), func(t *testing.T) {
				catalog, err := tunnel.CaptureRouteAuthorityCatalog()
				if err != nil {
					t.Fatal(err)
				}
				token := ruleauthority.Read()
				rule := "MATCH,DIRECT"
				if invalid {
					rule = "MATCH,missing-validation-proxy"
				}
				parsed, err := config.Parse([]byte(fmt.Sprintf("mode: %s\nrules:\n  - %s\n", mode, rule)))
				if invalid != (err != nil) {
					t.Fatal("candidate parse did not exercise the requested success/error path", err)
				}
				if !invalid && parsed.General.Mode.String() != mode {
					t.Fatal("candidate mode was overwritten with the installed mode", parsed.General.Mode)
				}
				if tunnel.Mode() != tunnel.Rule || !ruleauthority.Current(token) || !catalog.Current() {
					t.Fatal("validation applied or rolled back a live mode publication", tunnel.Mode(), token.Source(), ruleauthority.Read().Source())
				}
			})
		}
	}
}

func TestRealGeneralApplyAndRulePublicationStillRetireAuthority(t *testing.T) {
	preserveValidationMode(t)
	token := ruleauthority.Read()
	candidate := *GetGeneral()
	candidate.Mode = tunnel.Direct
	updateGeneral(&candidate, false)
	if tunnel.Mode() != tunnel.Direct || ruleauthority.Current(token) {
		t.Fatal("real general apply lost its traffic change/publication fence")
	}
	token = ruleauthority.Read()
	tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
	if ruleauthority.Current(token) {
		t.Fatal("actual rule publication stopped withdrawing old authority")
	}
}
