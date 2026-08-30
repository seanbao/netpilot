package contractschema

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestSelectorLiveReadContractHasOnlyOwnerAndMembershipFacts(t *testing.T) {
	_, files := loadSchema(t)
	request := messageDescriptor(t, files, "ReadLiveSelectorGroupsRequest")
	assertExactFields(t, request, map[protoreflect.Name]protoreflect.FieldNumber{"profile_id": 1})
	if !request.Fields().ByNumber(1).HasOptionalKeyword() {
		t.Fatal("selector reads must allow the active profile to be inferred")
	}
	assertExactFields(t, messageDescriptor(t, files, "ReadLiveSelectorGroupsResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"tunnel_running": 1, "owner_epoch": 2, "proxy_revision": 3, "groups": 4,
	})
	group := messageDescriptor(t, files, "LiveSelectorGroupState")
	assertExactFields(t, group, map[protoreflect.Name]protoreflect.FieldNumber{
		"group_name": 1, "now": 2, "default_selected": 3, "effective_members": 4,
		"uses_provider": 5, "implicit_global": 6, "member_latency_ms": 7,
	})
	latency := group.Fields().ByNumber(7)
	if !latency.IsMap() || latency.MapKey().Kind() != protoreflect.StringKind || latency.MapValue().Kind() != protoreflect.Uint32Kind {
		t.Fatal("selector delays must be typed milliseconds for the exact member")
	}
}
