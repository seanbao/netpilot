package controlv1

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestOP109OriginalIdentityBinaryPreservesPublicDisabledPreparedSnapshot(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	t.Cleanup(func() { _ = service.Close() })
	initial := executeRuntimeReadForTest(t, executor, profileID, base, "identity-read-before-disable")
	policy := initial.GetRuntimePolicy()
	if policy.CacheTtlSeconds <= 0 || policy.BandwidthBytes <= 0 {
		t.Fatal("real source policy has invalid unsigned command values")
	}
	disable := &pb.UpsertRuntimePolicyRequest{ProfileId: profileID, Policy: &pb.RuntimePolicyCommand{Enabled: boolPointer(false), CandidatePaths: policy.CandidatePaths, Strategy: policy.Strategy,
		LogLevel: policy.LogLevel, CacheTtlSeconds: uint64(policy.CacheTtlSeconds), SuspectThreshold: policy.SuspectThreshold, ProbeTimeoutMs: policy.ProbeTimeoutMs, ProbeExpected: policy.ProbeExpected, BandwidthBytes: uint64(policy.BandwidthBytes)}}
	response := executeEnvelopeForTest(t, executor, runtimeMutationEnvelopeForTest(t, base, "identity-disable", pb.Operation_OPERATION_UPSERT_RUNTIME_POLICY, disable, 996701))
	if response.GetError() != nil || response.GetExecute().GetUpsertRuntimePolicy().GetMutation().State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("real public disable failed", response)
	}
	config, err := service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil || config.RuntimePolicy.Enabled {
		t.Fatal(config, err)
	}
	request := prepareTunnelArtifactEnvelopeForTest(profileID, config.StateVersion, base, "original-identity-prepare")
	request.GetExecute().GetPrepareTunnelArtifact().SmartRouting = boolPointer(false)
	response = executeEnvelopeForTest(t, executor, request)
	if response.GetError() != nil {
		t.Fatal(response.GetError())
	}
	artifact := response.GetExecute().GetPrepareTunnelArtifact()
	digest := sha256.Sum256([]byte(artifact.ConfigYaml))
	if artifact.ProfileContentSha256 != config.Profile.ContentSHA256 || artifact.ConfigurationRevision != config.ConfigurationRevision ||
		artifact.SourceStateVersion.Lineage != config.StateVersion.Lineage || artifact.SourceStateVersion.Generation != config.StateVersion.Generation || artifact.ConfigHash != hex.EncodeToString(digest[:]) ||
		artifact.ProfileContentSha256 == "sha256:"+artifact.ConfigHash {
		t.Fatal("OP109 conflated or lost original frozen identity", artifact)
	}
	wire, err := proto.Marshal(artifact)
	if err != nil {
		t.Fatal(err)
	}
	copy := new(pb.PrepareTunnelArtifactResponse)
	if proto.Unmarshal(wire, copy) != nil || !proto.Equal(artifact, copy) {
		t.Fatal("binary response lost source identity")
	}
	// A subsequent real edit changes current subject, not the bytes/source of
	// the already-returned prepared artifact. No re-read can relabel that pair.
	id, expected := profileID, config.Profile.ContentSHA256
	_, err = service.SaveProfile(t.Context(), model.ImportProfileRequest{ProfileID: &id, ExpectedProfileContentSHA256: &expected, SourceName: "later-profile.yaml", Content: strings.Replace(runtimeExecutorProfile, "example.com", "later.example", 1) + "\n# new original subject\n"})
	if err != nil {
		t.Fatal(err)
	}
	current, err := service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil || current.Profile.ContentSHA256 == config.Profile.ContentSHA256 || current.ConfigurationRevision == config.ConfigurationRevision {
		t.Fatal("real edit did not change current subject", current, err)
	}
	again, err := proto.Marshal(artifact)
	if err != nil || string(again) != string(wire) || copy.ProfileContentSha256 != config.Profile.ContentSHA256 || copy.ConfigurationRevision != config.ConfigurationRevision {
		t.Fatal("current state relabeled returned binary artifact")
	}
}

func TestOP109OriginalIdentityDoesNotProjectArtifactForInvalidInputs(t *testing.T) {
	for _, scenario := range []string{"missing-profile", "foreign-minimum", "missing-capability"} {
		t.Run(scenario, func(t *testing.T) {
			service, profile, base, executor := runtimeHostExecutorForTest(t)
			t.Cleanup(func() { _ = service.Close() })
			config, err := service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile})
			if err != nil {
				t.Fatal(err)
			}
			request := prepareTunnelArtifactEnvelopeForTest(profile, config.StateVersion, base, "invalid-original-identity")
			expected := pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
			switch scenario {
			case "missing-profile":
				request.GetExecute().GetPrepareTunnelArtifact().ProfileId = "absent-profile"
				expected = pb.ErrorCode_ERROR_CODE_NOT_FOUND
			case "foreign-minimum":
				request.GetExecute().GetPrepareTunnelArtifact().MinimumStateVersion.Lineage = "s1:" + strings.Repeat("e", 32)
				expected = pb.ErrorCode_ERROR_CODE_FAILED_PRECONDITION
			case "missing-capability":
				request.GetExecute().GetPrepareTunnelArtifact().HostExecutionCapability = nil
			}
			response := executeEnvelopeForTest(t, executor, request)
			if response.GetError() == nil || response.GetError().Code != expected || response.GetExecute().GetPrepareTunnelArtifact() != nil {
				t.Fatal("invalid source produced an artifact identity", response)
			}
		})
	}
}
