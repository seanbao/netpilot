package mihomo

import (
	"strings"
	"testing"
)

func TestRouteCatalogOwnerBindsActualArtifactTunAndExactTeardown(t *testing.T) {
	catalogReadFixture(t, 1)
	old := currentRouteAuthorityOwner.Load()
	t.Cleanup(func() { currentRouteAuthorityOwner.Store(old) })
	owner := "rm1:" + strings.Repeat("a", 32) + ":1"
	if _, err := BindRouteAuthorityOwnerJSON(owner, "sha256:"+strings.Repeat("0", 64)); err == nil {
		t.Fatal("bound caller label instead of actual bytes")
	}
	raw, err := BindRouteAuthorityOwnerJSON(owner, dnsLoadedArtifactSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := RouteAuthorityOwnerJSON(); err != nil || got != raw {
		t.Fatalf("owner read %s %v", got, err)
	}
	ClearRouteAuthorityOwner("rm1:" + strings.Repeat("b", 32) + ":1")
	if _, err := RouteAuthorityOwnerJSON(); err != nil {
		t.Fatal("old monitor cleared current owner")
	}
	state.mu.Lock()
	state.tun = &catalogReadTestTun{}
	state.mu.Unlock()
	if _, err := RouteAuthorityOwnerJSON(); err == nil {
		t.Fatal("new TUN reused old owner")
	}
	if _, err := BindRouteAuthorityOwnerJSON(owner, dnsLoadedArtifactSHA256); err != nil {
		t.Fatal(err)
	}
	ClearRouteAuthorityOwner(owner)
	if _, err := RouteAuthorityOwnerJSON(); err == nil {
		t.Fatal("cleared owner remained current")
	}
}

func TestRouteCatalogOwnerRejectsStoppedAndChangedRuntime(t *testing.T) {
	catalogReadFixture(t, 1)
	old := currentRouteAuthorityOwner.Load()
	t.Cleanup(func() { currentRouteAuthorityOwner.Store(old) })
	owner := "rm1:" + strings.Repeat("a", 32) + ":1"
	if _, err := BindRouteAuthorityOwnerJSON(owner, dnsLoadedArtifactSHA256); err != nil {
		t.Fatal(err)
	}
	operations.Lock()
	dnsRuntimeToken = freshDNSRuntimeToken()
	operations.Unlock()
	if _, err := RouteAuthorityOwnerJSON(); err == nil {
		t.Fatal("restarted runtime reused old owner")
	}
	state.mu.Lock()
	state.configLoaded = false
	state.mu.Unlock()
	if _, err := BindRouteAuthorityOwnerJSON(owner, dnsLoadedArtifactSHA256); err == nil {
		t.Fatal("stopped runtime acquired owner")
	}
}
