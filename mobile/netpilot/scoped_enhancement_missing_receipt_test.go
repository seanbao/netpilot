package netpilot

import "testing"

// Missing custody is a defensive unit boundary, not a simulated Native
// receipt or a claimed business result. It must never keep retry authority.
func TestScopedControllerMissingReceiptNeverRetainsObservationRetry(t *testing.T) {
	if scopedUnsettledNonFlowFailure(nil) {
		t.Fatal("missing receipt retained non-flow observation retry")
	}
	if scopedUnsettledTerminal(nil) {
		t.Fatal("missing receipt retained established terminal retry")
	}
}
