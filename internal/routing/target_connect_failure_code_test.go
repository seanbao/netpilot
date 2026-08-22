package routing

import "testing"

func TestProxyCONNECTRejectionIsOnlyDialLayerFailureCode(t *testing.T) {
	for _, level := range []TargetEvidenceLevel{TargetEvidenceDNS, TargetEvidenceDial, TargetEvidenceBidirectional, TargetEvidenceTLS, TargetEvidenceHTTP, TargetEvidenceApplication} {
		if got := validTargetFailureCode(level, "proxy_connect_rejected"); got != (level == TargetEvidenceDial) {
			t.Fatalf("CONNECT rejection at layer %s accepted=%t", level, got)
		}
	}
	for _, code := range []string{"HTTP need auth", "CONNECT method not allowed by proxy", "503 Service Unavailable", "proxy_connect_407", "cancelled", "deadline"} {
		if validTargetFailureCode(TargetEvidenceDial, code) {
			t.Fatal("ambiguous status/text/control code minted target failure", code)
		}
	}
}
