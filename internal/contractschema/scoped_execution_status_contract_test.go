package contractschema

import (
	"strings"
	"testing"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestScopedExecutionStatusIsIndependentObservedMetadataNotAuthority(t *testing.T) {
	_, files := loadSchema(t)
	assertExactFields(t, messageDescriptor(t, files, "RouteAuthoritySource"), map[protoreflect.Name]protoreflect.FieldNumber{"owner_epoch": 1, "artifact_sha256": 2, "profile_id": 3})
	status := messageDescriptor(t, files, "ScopedEnhancementExecutionStatus")
	assertExactFields(t, status, map[protoreflect.Name]protoreflect.FieldNumber{
		"installed": 1, "current": 2, "scope_count": 3, "owner_epoch": 4,
		"loaded_artifact_sha256": 5, "valid_until_unix_ms": 6, "tcp_only": 7,
		"network_context_id": 8, "android_network_generation": 9,
		"network_generation": 10, "dns_epoch": 11, "route_epoch": 12,
		"native_epoch": 13, "rule_revision": 14, "proxy_revision": 15,
	})
	for _, name := range []protoreflect.Name{"installed", "current", "tcp_only"} {
		field := status.Fields().ByName(name)
		if field.Kind() != protoreflect.BoolKind || !field.HasOptionalKeyword() {
			t.Fatalf("%s must preserve unknown vs observed false", name)
		}
	}
	monitor := messageDescriptor(t, files, "RuntimeMonitorStatus")
	if messageName(monitor.Fields().ByName("scoped_enhancement")) != contractPackage+"ScopedEnhancementExecutionStatus" || messageName(monitor.Fields().ByName("route_authority_source")) != contractPackage+"RouteAuthoritySource" {
		t.Fatal("actual source/scoped status must be independent typed Host metadata")
	}
	for i := 0; i < status.Fields().Len(); i++ {
		name := string(status.Fields().Get(i).Name())
		for _, forbidden := range []string{"lease", "candidate", "permit", "success", "grant"} {
			if strings.Contains(name, forbidden) {
				t.Fatalf("detached status exported authority or request result: %s", name)
			}
		}
	}
}

func TestScopedExecutionStatusRoundTripKeepsFalseAndUnknownSeparate(t *testing.T) {
	unknown := &contractv1.RuntimeMonitorStatus{}
	observed := &contractv1.RuntimeMonitorStatus{ScopedEnhancement: &contractv1.ScopedEnhancementExecutionStatus{Installed: proto.Bool(false), Current: proto.Bool(false), TcpOnly: proto.Bool(true)}, RouteAuthoritySource: &contractv1.RouteAuthoritySource{ProfileId: "profile-active", OwnerEpoch: "rm1:" + strings.Repeat("1", 32) + ":1", ArtifactSha256: "sha256:" + strings.Repeat("a", 64)}}
	if unknown.GetScopedEnhancement() != nil {
		t.Fatal("missing status must not be interpreted as no installed grants")
	}
	wire, err := protojson.Marshal(observed)
	if err != nil {
		t.Fatal(err)
	}
	var decoded contractv1.RuntimeMonitorStatus
	if err := protojson.Unmarshal(wire, &decoded); err != nil || !proto.Equal(observed, &decoded) {
		t.Fatalf("typed observed false/actual-source roundtrip: %s %v", wire, err)
	}
	if decoded.GetScopedEnhancement().Installed == nil || decoded.GetScopedEnhancement().Current == nil || decoded.GetScopedEnhancement().GetInstalled() || decoded.GetScopedEnhancement().GetCurrent() {
		t.Fatal("observed false collapsed into unknown/current")
	}
	if err := protojson.Unmarshal([]byte(`{"scopedEnhancement":{"installed":false,"current":false,"lease":"forged"}}`), &decoded); err == nil {
		t.Fatal("typed status admitted an execution lease field")
	}
}
