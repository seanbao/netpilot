package controlv1

import (
	"fmt"
	"math"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/routing"
)

func validateTargetTransferControl(q *pb.SetRuntimeTargetTransferPausedRequest) error {
	const field = "set_runtime_target_transfer_paused"
	if q == nil || !enhancementGrantProfileReference(q.ProfileId) || !contentSHA256Pattern.MatchString(q.ExpectedConfigurationRevision) ||
		q.ExpectedControlRevision == nil || q.Paused == nil {
		return invalidRuntimeHostArgument("exact profile/configuration and explicit revision/paused are required", field)
	}
	target, err := modelRuntimeTargetIdentity(q.Target)
	if err != nil || target.Protocol != routing.TargetTCP && target.Protocol != routing.TargetUDP {
		return invalidRuntimeHostArgument("one exact TCP target is required", field+".target")
	}
	return nil
}

func targetTransferControlResultMessage(v *appservice.RuntimeTargetTransferControlMutationResult) (*pb.RuntimeTargetTransferControlMutationResult, error) {
	if v == nil {
		return nil, nil
	}
	if !contentSHA256Pattern.MatchString(v.ConfigurationRevision) || v.PreviousControlRevision == math.MaxUint64 ||
		v.ControlRevision != v.PreviousControlRevision+1 || !v.AppliesToNewConnections ||
		routing.ValidateTargetIdentity(v.Target) != nil || v.Target.Protocol != routing.TargetTCP && v.Target.Protocol != routing.TargetUDP {
		return nil, fmt.Errorf("Core transfer-control receipt is inconsistent")
	}
	paused := v.Paused
	return &pb.RuntimeTargetTransferControlMutationResult{ConfigurationRevision: v.ConfigurationRevision,
		PreviousControlRevision: v.PreviousControlRevision, ControlRevision: v.ControlRevision, Target: runtimeTargetIdentityMessage(v.Target),
		Paused: &paused, AppliesToNewConnections: true}, nil
}

func targetTransferControlMutationResponse(ref *pb.MutationRef, outcome *appservice.CoreMutationOutcome, profile string) (*pb.ExecuteResponse, error) {
	result, err := targetTransferControlResultMessage(outcome.TargetTransferControl)
	if err != nil || result == nil {
		return nil, fmt.Errorf("Core committed transfer control omitted exact result: %v", err)
	}
	committed, err := compactMutationProfileID(outcome.Result)
	if err != nil || committed != profile {
		return nil, fmt.Errorf("Core transfer-control profile differs from request")
	}
	receipt, err := mutationReceipt(ref, outcome)
	if err != nil {
		return nil, err
	}
	return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_SetRuntimeTargetTransferPaused{SetRuntimeTargetTransferPaused: &pb.RuntimeTargetTransferControlMutationResponse{ProfileId: profile, Mutation: receipt, Result: result}}}, nil
}
