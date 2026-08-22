package netpilot

import "github.com/seanbao/netpilot/internal/controlv1"

// ExtractArtifactAppVpnScope is a pure typed decoder of exact persisted
// artifact bytes. It does not query or mutate the current Core configuration.
func ExtractArtifactAppVpnScope(config string) ([]byte, error) {
	return controlv1.ExtractArtifactAppVpnScope(config)
}
