package controlv1

import (
	"fmt"
	"math"
	"strings"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

func validateSelectorGroupSelection(command *pb.SetSelectorGroupSelectionRequest) error {
	const field = "set_selector_group_selection"
	if command == nil || !enhancementGrantProfileReference(command.ProfileId) ||
		!contentSHA256Pattern.MatchString(command.ExpectedConfigurationRevision) || command.ExpectedControlRevision == nil {
		return invalidRuntimeHostArgument("profile, configuration and explicit control revisions are required", field)
	}
	switch command.GetAction().(type) {
	case *pb.SetSelectorGroupSelectionRequest_Select:
		if strings.TrimSpace(command.GetSelect().GetGroupName()) != "" && strings.TrimSpace(command.GetSelect().GetMemberName()) != "" {
			return nil
		}
	case *pb.SetSelectorGroupSelectionRequest_ResetGroup:
		if strings.TrimSpace(command.GetResetGroup().GetGroupName()) != "" {
			return nil
		}
	case *pb.SetSelectorGroupSelectionRequest_ResetAll:
		if command.GetResetAll() != nil {
			return nil
		}
	}
	return invalidRuntimeHostArgument("exactly one selection or reset action with nonblank names is required", field+".action")
}

func selectorGroupSelectionMutationResponse(ref *pb.MutationRef, outcome *appservice.CoreMutationOutcome, command *pb.SetSelectorGroupSelectionRequest) (*pb.ExecuteResponse, error) {
	result := outcome.SelectorGroupSelection
	expected := command.GetExpectedControlRevision()
	if result == nil || expected == math.MaxUint64 || result.ControlRevision != expected+1 ||
		result.CloseExistingConnections != command.GetCloseExistingConnections() {
		return nil, fmt.Errorf("Core committed selector result differs from request")
	}
	profileID, err := compactMutationProfileID(outcome.Result)
	if err != nil || profileID != command.GetProfileId() {
		return nil, fmt.Errorf("Core selector override profile differs from request")
	}
	receipt, err := mutationReceipt(ref, outcome)
	if err != nil {
		return nil, err
	}
	return &pb.ExecuteResponse{Result: &pb.ExecuteResponse_SetSelectorGroupSelection{
		SetSelectorGroupSelection: &pb.SetSelectorGroupSelectionResponse{
			ProfileId: profileID, Mutation: receipt, ControlRevision: result.ControlRevision,
			AppliesToNewConnections: true, CloseExistingConnections: result.CloseExistingConnections,
		},
	}}, nil
}
