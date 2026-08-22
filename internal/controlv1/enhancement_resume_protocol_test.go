package controlv1

import (
	"strings"
	"testing"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestEnhancementResumeProtocolCarriesOriginalRuleProviderContentsProof(t *testing.T) {
	want := "sha256:" + strings.Repeat("a", 64)
	message := enhancementGrantRuleMessage(model.EnhancementGrantRuleBinding{RuleSpace: "main", Kind: "RuleSet", Value: "rules", RuleProviderSemanticSHA256: want})
	raw, err := proto.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	var decoded pb.EnhancementGrantRuleBinding
	if err := proto.Unmarshal(raw, &decoded); err != nil || decoded.GetRuleProviderSemanticSha256() != want {
		t.Fatal("public grant read lost the saved actual provider identity", err)
	}
	legacy := enhancementGrantRuleMessage(model.EnhancementGrantRuleBinding{RuleSpace: "main", Kind: "RuleSet", Value: "rules"})
	if legacy.GetRuleProviderSemanticSha256() != "" {
		t.Fatal("legacy unknown provider proof was silently upgraded")
	}
}

func TestEnhancementResumeProtocolPreservesTrustedUnderlayAndRejectsMalformedProof(t *testing.T) {
	want := model.RuntimeNetworkContextObservation{StableUnderlaySHA256: "sha256:" + strings.Repeat("b", 64), AndroidNetworkGeneration: 3, Revision: 2,
		Transport: "wifi", IPv4Available: true, DNSEpoch: 1, RouteEpoch: 1}
	message := runtimeOrdinaryNetworkMessage(want)
	raw, err := proto.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	var decoded pb.RuntimeNetworkContextSnapshot
	if err := proto.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	actual, err := modelRuntimeNetworkContext(&decoded)
	if err != nil || actual == nil || *actual != want {
		t.Fatal("current network conversion lost underlay proof", actual, err)
	}
	for _, value := range []string{"same-wifi", "sha256:" + strings.Repeat("B", 64), strings.Repeat("b", 64)} {
		decoded.StableUnderlaySha256 = value
		if _, err := modelRuntimeNetworkContext(&decoded); err == nil {
			t.Fatal("malformed underlay proof accepted", value)
		}
	}
	decoded.StableUnderlaySha256 = ""
	if actual, err := modelRuntimeNetworkContext(&decoded); err != nil || actual.StableUnderlaySHA256 != "" {
		t.Fatal("legacy absence was not kept unknown", err)
	}
}
