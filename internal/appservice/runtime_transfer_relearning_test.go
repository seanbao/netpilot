package appservice

import "testing"

// Controlled Core clock/opaque-flow tests, not physical downloads.
func TestTransferExpiredCohortNeedsFreshConnectionsBeforeNewTrial(t *testing.T) {
	currentScopedLegacyTransferRelearning(t)
	t.Run("current-assertion-reuse-matrix", currentScopedLegacyTransferReuseMatrix)
}
