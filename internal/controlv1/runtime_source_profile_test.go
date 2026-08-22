package controlv1

import (
	"testing"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestRuntimeConfigProjectsSourceProfileHashFromSameFrozenRead(t *testing.T) {
	service, profileID, now, executor := runtimeHostExecutorForTest(t)
	config, err := service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil || config.Profile == nil {
		t.Fatal(err)
	}
	response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(now, "runtime-source-profile", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_GetRuntimeConfig{GetRuntimeConfig: &pb.RuntimeConfigRequest{ProfileId: profileID}}}))
	if response.GetError() != nil {
		t.Fatal(response.GetError())
	}
	value := response.GetExecute().GetGetRuntimeConfig()
	if value.GetProfileContentSha256() != config.Profile.ContentSHA256 || value.ConfigurationRevision != config.ConfigurationRevision ||
		value.StateVersion.Lineage != config.StateVersion.Lineage || value.StateVersion.Generation != config.StateVersion.Generation {
		t.Fatal("source not from same Core read", value)
	}
	encoded, err := proto.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	copy := new(pb.RuntimeConfigResponse)
	if err := proto.Unmarshal(encoded, copy); err != nil || copy.ProfileContentSha256 != config.Profile.ContentSHA256 {
		t.Fatal("binary projection lost source SHA", err)
	}
}
