package mihomo

import (
	"reflect"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
)

// The active TUN lifecycle is the existing host fixture; config parsing,
// original object catalog and public-confirmed Core lease are real. No socket,
// Android/JNI or full replacement recovery is claimed by this regression.
func TestNativeConfigValidationAndRejectedReloadKeepOriginalAuthority(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	lease := scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 970801)
	beforeBinding := lease.Binding()
	originalRule := tunnel.Rules()[0]
	originalProxy := tunnel.Proxies()["Review"]
	for _, scene := range []struct {
		name, mode                             string
		invalidRule, invalidController, reload bool
	}{
		{name: "valid-same-mode", mode: "rule"},
		{name: "valid-direct-draft", mode: "direct"},
		{name: "valid-global-draft", mode: "global"},
		{name: "rejected-rule", mode: "direct", invalidRule: true},
		{name: "rejected-controller", mode: "global", invalidController: true},
		{name: "failed-reload-rule", mode: "direct", invalidRule: true, reload: true},
		{name: "failed-reload-controller", mode: "global", invalidController: true, reload: true},
	} {
		t.Run(scene.name, func(t *testing.T) {
			catalog, err := tunnel.CaptureRouteAuthorityCatalog()
			if err != nil || !catalog.Current() || !lease.Current() {
				t.Fatal("original admitted source was unavailable before validation", err)
			}
			token := ruleauthority.Read()
			candidate := strings.Replace(enhancementGrantNativeYAML, "mode: rule", "mode: "+scene.mode, 1)
			controller := "127.0.0.1:44321"
			if scene.invalidController {
				controller = "0.0.0.0:44321"
			}
			candidate += "external-controller: " + controller + "\nsecret: local-validation-only\n"
			if scene.invalidRule {
				candidate = strings.Replace(candidate, "MATCH,Review", "MATCH,missing-validation-proxy", 1)
			}
			if scene.reload {
				err = ReloadConfig(candidate)
			} else {
				err = ValidateConfig(candidate)
			}
			if (scene.invalidRule || scene.invalidController) != (err != nil) {
				t.Fatal("did not exercise the expected native success/rejection path", err)
			}
			if tunnel.Mode() != tunnel.Rule || !ruleauthority.Current(token) || !catalog.Current() || !lease.Current() ||
				tunnel.Rules()[0] != originalRule || tunnel.Proxies()["Review"] != originalProxy || !reflect.DeepEqual(beforeBinding, lease.Binding()) {
				t.Fatal("candidate validation withdrew or renewed the original source/lease or replaced original objects", token.Source(), ruleauthority.Read().Source())
			}
		})
	}
}
