package routing

import (
	"strings"
	"testing"
)

func TestTargetKeysStableContractAndIdentityIsolation(t *testing.T) {
	base, a, _ := targetEvidenceFixture(t)
	identityKey, err := TargetIdentityKey(a.Identity)
	if err != nil || identityKey != "sha256:837d901f03e032f5cf3b54dc643d376e3d193179d2a5b11717b10e781dbbf304" {
		t.Fatalf("target key contract changed: %s %v", identityKey, err)
	}
	scopeKey, err := TargetEvidenceScopeSHA256(base.Scope)
	if err != nil || scopeKey != "sha256:b953c57276f159849fb3b69e9b004d8d26e136aa55812b3254927da7880da48e" {
		t.Fatalf("scope key contract changed: %s %v", scopeKey, err)
	}
	for _, mutate := range []func(*TargetIdentity){
		func(value *TargetIdentity) { value.Value = "b.example" },
		func(value *TargetIdentity) { value.Port = 8443 },
		func(value *TargetIdentity) { value.Protocol = TargetUDP },
		func(value *TargetIdentity) { value.Family = TargetFamilyIPv6 },
		func(value *TargetIdentity) {
			value.Kind = TargetIPv4
			value.Value = "192.0.2.1"
			value.Family = TargetFamilyIPv4
		},
	} {
		identity := a.Identity
		mutate(&identity)
		if changed, err := TargetIdentityKey(identity); err != nil || changed == identityKey {
			t.Fatalf("identity dimension omitted: %+v %v", identity, err)
		}
	}
	for _, mutate := range []func(*TargetEvidenceScope){
		func(value *TargetEvidenceScope) { value.Profile.ID = "profile:another" },
		func(value *TargetEvidenceScope) { value.Profile.ContentSHA256 = "sha256:" + strings.Repeat("b", 64) },
		func(value *TargetEvidenceScope) { value.ConfigurationRevision = "sha256:" + strings.Repeat("b", 64) },
		func(value *TargetEvidenceScope) { value.PolicySHA256 = "sha256:" + strings.Repeat("b", 64) },
		func(value *TargetEvidenceScope) { value.PathGraphSHA256 = "sha256:" + strings.Repeat("b", 64) },
		func(value *TargetEvidenceScope) { value.NetworkContextID = "network:new" },
		func(value *TargetEvidenceScope) { value.DNSContextID = "dns:new" },
	} {
		scope := base.Scope
		mutate(&scope)
		if changed, err := TargetEvidenceScopeSHA256(scope); err != nil || changed == scopeKey {
			t.Fatalf("scope dimension omitted: %+v %v", scope, err)
		}
	}
	for _, revision := range []string{"", "7", strings.Repeat("a", 64), "sha256:" + strings.Repeat("A", 64)} {
		scope := base.Scope
		scope.ConfigurationRevision = revision
		if _, err := TargetEvidenceScopeSHA256(scope); err == nil {
			t.Fatalf("accepted noncanonical revision %q", revision)
		}
	}
	invalid := a.Identity
	invalid.Value = "A.example"
	if _, err := TargetIdentityKey(invalid); err == nil {
		t.Fatal("key accepted an unnormalized target")
	}
}
