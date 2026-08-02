package controlv1

import (
	"fmt"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

func modelStateVersion(version *contractv1.StateVersion) (model.StateVersion, error) {
	if version == nil {
		return model.StateVersion{}, fmt.Errorf("state version is missing")
	}
	mapped := model.StateVersion{
		Lineage:    version.GetLineage(),
		Generation: version.GetGeneration(),
	}
	if err := mapped.Validate(); err != nil {
		return model.StateVersion{}, err
	}
	return mapped, nil
}

func stateVersionMessage(version model.StateVersion) (*contractv1.StateVersion, error) {
	if err := version.Validate(); err != nil {
		return nil, err
	}
	return &contractv1.StateVersion{
		Lineage:    version.Lineage,
		Generation: version.Generation,
	}, nil
}
