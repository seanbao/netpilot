//go:build (linux && !android) || windows

package controlv1

import (
	"errors"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

// DecodeDesktopRequest shares Core's strict wire checks with the Host before
// either side dispatches a oneof. A second, conflicting operation is invalid.
func DecodeDesktopRequest(input []byte) (*pb.RequestEnvelope, error) {
	r := new(pb.RequestEnvelope)
	if len(input) == 0 || len(input) > maxRequestBytes || hasConflictingOneofWire(input, r.ProtoReflect().Descriptor()) {
		return nil, errors.New("invalid control frame")
	}
	if err := proto.Unmarshal(input, r); err != nil || containsUnknownFields(r.ProtoReflect()) {
		return nil, errors.New("invalid control envelope")
	}
	return r, nil
}

func EncodeDesktopResponse(r *pb.ResponseEnvelope) []byte { return marshalBounded(r) }
