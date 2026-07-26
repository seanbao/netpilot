package mihomo

import (
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRuntimeRuleFingerprintGoldenVectors(t *testing.T) {
	tests := []struct {
		kind   string
		value  string
		path   model.PathRef
		golden string
	}{
		{kind: "MATCH", path: model.PathRef{Type: "proxy_group", Name: "AUTO"}, golden: "sha256:2d68620eee6f409a3ff64e639d03c55fb25ade3e6fd676575f2068b40bc1bcaa"},
		{kind: "DOMAIN-SUFFIX", value: "example.com", path: model.PathRef{Type: "direct"}, golden: "sha256:54277e7daca91ffcae546d16b4eebfb3d2eb93d1f2b0db8999cc858b43ccf88c"},
	}
	for _, test := range tests {
		got, err := RuntimeRuleFingerprint(test.kind, test.value, test.path)
		if err != nil {
			t.Fatal(err)
		}
		if got != test.golden {
			t.Fatalf("%s,%s fingerprint = %q, want %q", test.kind, test.value, got, test.golden)
		}
	}
}

func TestRuntimeRuleFingerprintRejectsNonCanonicalRuleAndPathInputs(t *testing.T) {
	tests := []struct {
		name    string
		kind    string
		value   string
		path    model.PathRef
		wantErr string
	}{
		{name: "match payload", kind: "MATCH", value: "unexpected", path: model.PathRef{Type: "direct"}, wantErr: "MATCH value"},
		{name: "empty concrete payload", kind: "DOMAIN", path: model.PathRef{Type: "direct"}, wantErr: "value is empty"},
		{name: "unsupported rule", kind: "PROCESS-NAME", value: "browser", path: model.PathRef{Type: "direct"}, wantErr: "unsupported kind"},
		{name: "named direct", kind: "DOMAIN", value: "example.com", path: model.PathRef{Type: "direct", Name: "DIRECT"}, wantErr: "direct path carries"},
		{name: "blank group", kind: "DOMAIN", value: "example.com", path: model.PathRef{Type: "proxy_group", Name: " "}, wantErr: "named path is invalid"},
		{name: "unsupported path", kind: "DOMAIN", value: "example.com", path: model.PathRef{Type: "reject"}, wantErr: "path type"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fingerprint, err := RuntimeRuleFingerprint(test.kind, test.value, test.path)
			if err == nil || fingerprint != "" || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("fingerprint=%q error=%v, want error containing %q", fingerprint, err, test.wantErr)
			}
		})
	}
}
