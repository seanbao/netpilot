package netpilot

import (
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
	"testing"
)

func TestExtractArtifactAppVpnScopeDoesNotRequireInitializedCore(t *testing.T) {
	data, err := ExtractArtifactAppVpnScope("tun:\n  include-package: [org.browser.app]\n")
	if err != nil {
		t.Fatal(err)
	}
	var scope contractv1.AppVpnScope
	if err := proto.Unmarshal(data, &scope); err != nil {
		t.Fatal(err)
	}
	if scope.Mode != contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_INCLUDE || len(scope.PackageNames) != 1 || scope.PackageNames[0] != "org.browser.app" {
		t.Fatalf("artifact scope did not survive the typed mobile boundary: %v", &scope)
	}
	if _, err := ExtractArtifactAppVpnScope("tun:\n  include-package: [org.browser.app]\n  exclude-package: [org.other.app]\n"); err == nil {
		t.Fatal("ambiguous artifact selection was accepted")
	}
}
