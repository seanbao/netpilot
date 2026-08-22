package contractschema

import (
	"google.golang.org/protobuf/reflect/protoreflect"
	"testing"
)

func TestTargetVerificationContractPreservesTicketAndReadOnlyContext(t *testing.T) {
	_, files := loadSchema(t)
	for name, fields := range map[protoreflect.Name]map[protoreflect.Name]protoreflect.FieldNumber{
		"RuntimeTargetVerificationTicket":         {"verification_id": 1, "source": 2, "route_snapshot_sha256": 3, "route_snapshot_generation": 4},
		"VerifyRuntimeTargetRequest":              {"begin": 1, "query": 2, "cancel": 3, "context": 4},
		"RuntimeTargetVerificationContextRequest": {"profile_id": 1},
		"RuntimeTargetVerificationHTTPContract":   {"path": 1, "status_code": 2, "body_sha256": 3, "body_limit": 4},
	} {
		assertExactFields(t, messageDescriptor(t, files, name), fields)
	}
	request := messageDescriptor(t, files, "VerifyRuntimeTargetRequest")
	if request.Oneofs().Len() != 1 || request.Oneofs().Get(0).Name() != "action" {
		t.Fatal("verification action must be exclusive")
	}
	for _, name := range []protoreflect.Name{"RuntimeTargetVerificationBegin", "RuntimeTargetVerificationHTTPContract", "RuntimeTargetVerificationContextRequest"} {
		for _, forbidden := range []protoreflect.Name{"root_ca", "cookie", "authorization", "headers", "method", "body", "allow_direct", "ignore_rules"} {
			if messageDescriptor(t, files, name).Fields().ByName(forbidden) != nil {
				t.Fatalf("%s gained %s escape hatch", name, forbidden)
			}
		}
	}
}
