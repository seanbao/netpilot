package netpilot

import (
	"context"

	"github.com/seanbao/netpilot/internal/controlv1"
)

// ExecuteCoreControlV1 is the platform-neutral binary control-plane boundary.
// Android and future desktop hosts forward protobuf envelopes without rebuilding
// Core DTOs in platform code.
func ExecuteCoreControlV1(input []byte) []byte {
	return controlv1.DefaultExecutor().Execute(context.Background(), input)
}
