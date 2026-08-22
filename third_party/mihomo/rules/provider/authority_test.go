package provider

import (
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func TestPrivateStrategyMutationPreservesAuthorityAndActualABAContent(t *testing.T) {
	p := &inlineProvider{baseProvider: baseProvider{behavior: P.Domain}, name: "stable-name"}
	strategy := loadedDomain("download.example")
	before := ruleauthority.Read()
	if p.publishStrategy(strategy) || !ruleauthority.Current(before) || before.Source() != ruleauthority.Read().Source() ||
		p.Count() != 1 || p.InspectionGeneration() != 1 || !p.Match(&C.Metadata{Host: "download.example"}, C.RuleMatchHelper{}) {
		t.Fatal("private actual strategy mutation changed process authority or failed to load its content")
	}
	first := p.InspectRules(4)
	if p.publishStrategy(loadedDomain("other.example")) || p.InspectRules(4).ContentRevision == first.ContentRevision ||
		p.InspectionGeneration() != 2 || p.Match(&C.Metadata{Host: "download.example"}, C.RuleMatchHelper{}) ||
		!p.Match(&C.Metadata{Host: "other.example"}, C.RuleMatchHelper{}) {
		t.Fatal("private A -> B update lost its actual replacement content or became published")
	}
	if p.publishStrategy(strategy) || p.InspectRules(4).ContentRevision != first.ContentRevision || p.InspectionGeneration() != 3 ||
		!p.Match(&C.Metadata{Host: "download.example"}, C.RuleMatchHelper{}) || !ruleauthority.Current(before) || before.Source() != ruleauthority.Read().Source() {
		t.Fatal("private A -> B -> A changed process authority or lost its actual local generation/content")
	}
}
