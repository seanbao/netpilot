package controlv1

import (
	"github.com/seanbao/netpilot/internal/appservice"
	"google.golang.org/protobuf/proto"
)

// ExtractArtifactAppVpnScope is a typed, read-only decoder of immutable
// artifact bytes. It never reads the live Core state or admits a mutation.
func ExtractArtifactAppVpnScope(config string) ([]byte, error) {
	scope, err := appservice.ExtractArtifactAppVpnScope(config)
	if err != nil {
		return nil, err
	}
	message, err := appVpnScopeToProto(scope)
	if err != nil {
		return nil, err
	}
	return proto.Marshal(message)
}
