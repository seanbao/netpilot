package mihomo

import (
	"github.com/seanbao/netpilot/internal/model"
	"reflect"
	"testing"
)

func TestAppVpnScopeArtifactEncodingPreservesUnrelatedConfigAndRejectsConflicts(t *testing.T) {
	for _, mode := range []model.AppVpnScopeMode{model.AppVpnScopeAll, model.AppVpnScopeInclude, model.AppVpnScopeExclude} {
		scope := model.AppVpnScope{Mode: mode, PackageNames: []string{}}
		if mode != model.AppVpnScopeAll {
			scope.PackageNames = []string{"org.browser.app"}
		}
		config, err := WithAppVpnScope("rules: [MATCH,DIRECT]\ntun:\n  mtu: 1500\n  include-package: [org.old.app]\n", scope)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := AppVpnScopeFromConfig(config)
		if err != nil || !reflect.DeepEqual(scope, parsed) {
			t.Fatalf("scope %s: %#v, %v", mode, parsed, err)
		}
	}
	for _, config := range []string{
		"tun:\n  include-package: [org.a.app]\n  exclude-package: [org.b.app]\n",
		"tun:\n  include-package: org.a.app\n",
		"tun:\n  include-package: [123]\n",
	} {
		if _, err := AppVpnScopeFromConfig(config); err == nil {
			t.Fatalf("accepted malformed capture scope %q", config)
		}
	}
}
