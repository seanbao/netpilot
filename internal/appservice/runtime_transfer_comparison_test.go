package appservice

import "testing"

func TestDefaultTransferTrialResultsPromoteFasterPathInBothDirections(t *testing.T) {
	currentScopedLegacyTransferPromotesBothDirections(t)
}

func TestTransferComparisonRejectsMixedAndUnattributedSamples(t *testing.T) {
	currentScopedLegacyTransferMixedSamples(t)
}
