//go:build linux && (netpilot_transfer_lab || netpilot_verification_lab)

package mihomo

import (
	"regexp"
	"strings"
	"testing"
)

// Go matches each slash-separated component of -test.run separately.
// Anchoring only the entire name can select sibling cases ending in the
// same suffix. Those cases would share process-global state (e.g. quotas).
func isolatedCasePattern(name string) string {
	parts := strings.Split(name, "/")
	for i, s := range parts {
		parts[i] = "^" + regexp.QuoteMeta(s) + "$"
	}
	return "-test.run=" + strings.Join(parts, "/")
}

func TestIsolatedCasePattern(t *testing.T) {
	if got := isolatedCasePattern("TestScope/review/group+1/untrusted"); got != `-test.run=^TestScope$/^review$/^group\+1$/^untrusted$` {
		t.Fatal(got)
	}
}
