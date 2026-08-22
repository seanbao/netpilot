package appservice

import (
	"context"
	"testing"
	"time"
)

// These trusted-port Core tests use the normal public Review/journal Confirm.
// They prove independently retained roots, not real Direct sockets or Android.
func TestEnhancementRuntimeBindingRetainsDirectRootOnlyWithIndependentPermission(t *testing.T) {
	for _, allow := range []bool{false, true} {
		t.Run(map[bool]string{false: "group-membership-is-not-direction-consent", true: "explicit-direction-retains-exact-root"}[allow], func(t *testing.T) {
			svc, review, reader, now := enhancementRuntimeTestFixture(t, nil)
			reader.graph.Roots = append(reader.graph.Roots, RuntimeEnhancementRoot{Name: "DIRECT", ObjectID: "n1"})
			review.Permissions.ProxyToDirect = &allow
			_, committed := enhancementRuntimeTestConfirm(t, svc, review, now, 891001)
			binding, err := svc.prepareRuntimeEnhancementBinding(context.Background(), enhancementRuntimeTestRequest(t, svc, review, committed.EnhancementGrant.RecordID), func() time.Time { return now.Add(2 * time.Millisecond) })
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, root := range binding.Roots {
				if root.Name == "DIRECT" {
					found = true
					if root.Kind != "Direct" || root.RuntimeIdentity != reader.graph.Objects[1].RuntimeIdentity || root.SemanticSHA256 != reader.graph.Objects[1].SemanticSHA256 || root.ReachableIdentitySHA256 == "" {
						t.Fatalf("direct root lost retained actual identity: %+v", root)
					}
				}
			}
			if found != allow || len(binding.Roots) != 1+map[bool]int{false: 0, true: 1}[allow] {
				t.Fatalf("direction=%t roots=%+v; a DIRECT group member alone is not a separate root grant", allow, binding.Roots)
			}
		})
	}
}

func TestEnhancementRuntimeBindingDoesNotManufactureDirectRootFromPermission(t *testing.T) {
	svc, review, _, now := enhancementRuntimeTestFixture(t, nil)
	allow := true
	review.Permissions.ProxyToDirect = &allow
	_, committed := enhancementRuntimeTestConfirm(t, svc, review, now, 891002)
	if _, err := svc.prepareRuntimeEnhancementBinding(context.Background(), enhancementRuntimeTestRequest(t, svc, review, committed.EnhancementGrant.RecordID), func() time.Time { return now.Add(2 * time.Millisecond) }); err == nil {
		t.Fatal("permission manufactured DIRECT root absent from actual trusted capture")
	}
}
