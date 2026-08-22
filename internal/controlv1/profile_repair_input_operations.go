package controlv1

import (
	"context"
	"fmt"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/rulerepair"
	"google.golang.org/protobuf/proto"
)

func profileRepairInputMessage(v rulerepair.PersistentRepairInput) *contractv1.ProfileRepairInput {
	return &contractv1.ProfileRepairInput{Target: runtimeTargetIdentityMessage(v.Target.Identity), Address: v.Target.Address,
		Scope: persistentRepairScopeMessage(v.Scope), SelectedPath: v.Path, PreviousState: v.PreviousState, IdentitySha256: v.IdentitySHA256}
}

func profileScopedRepairInputMessage(v rulerepair.ScopedPersistentRepairInput) *contractv1.ProfileRepairInput {
	return &contractv1.ProfileRepairInput{Target: runtimeTargetIdentityMessage(v.Target.Identity), Address: v.Target.Address,
		Scope: persistentRepairScopeMessage(v.Scope), ScopedRecipe: scopedPersistentRecipeMessage(v.Recipe), PreviousState: v.PreviousState, IdentitySha256: v.IdentitySHA256}
}

func (e *Executor) executeReadProfileRepairInputs(ctx context.Context, req *contractv1.ReadProfileRepairInputsRequest) (*contractv1.ExecuteResponse, error) {
	page, err := e.Service.ReadProfileRepairInputs(ctx, appservice.ReadProfileRepairInputsRequest{ProfileID: req.GetProfileId(), Offset: req.GetOffset(), Limit: req.GetLimit(),
		ExpectedConfigurationRevision: req.GetExpectedConfigurationRevision(), ExpectedInputsRevision: req.GetExpectedInputsRevision()})
	if err != nil {
		return nil, profileLifecycleError(err)
	}
	version, err := stateVersionMessage(page.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	result := &contractv1.ReadProfileRepairInputsResponse{ProfileId: page.ProfileID, SourceStateVersion: version, ConfigurationRevision: page.ConfigurationRevision,
		InputsRevision: page.InputsRevision, Offset: page.Offset, TotalCount: page.TotalCount, Complete: page.Complete}
	for _, input := range page.Inputs {
		result.Inputs = append(result.Inputs, profileRepairInputMessage(input))
	}
	for _, input := range page.ScopedInputs {
		result.Inputs = append(result.Inputs, profileScopedRepairInputMessage(input))
	}
	if proto.Size(result) > 320*1024 {
		return nil, fmt.Errorf("restored repair input page exceeds its bounded response")
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ReadProfileRepairInputs{ReadProfileRepairInputs: result}}, nil
}
