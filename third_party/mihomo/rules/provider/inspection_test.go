package provider

import (
	"sync"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func loadedDomain(value string) ruleStrategy {
	s := NewDomainStrategy()
	s.Reset()
	s.Insert(value)
	s.FinishInsert()
	return s
}

func TestInspectionVersionsActualPublishedProviderContent(t *testing.T) {
	ip := &inlineProvider{baseProvider: baseProvider{behavior: P.Domain}, name: "same-name"}
	ip.publishStrategy(loadedDomain("download.example.test"))
	before := ip.InspectRules(100)
	if before.ContentRevision == "" || len(before.Rules) != 1 {
		t.Fatalf("missing effective content: %+v", before)
	}
	ip.publishStrategy(loadedDomain("other.example.test"))
	after := ip.InspectRules(100)
	if after.ContentRevision == before.ContentRevision {
		t.Fatal("same provider name hid a content update")
	}
	ip.publishStrategy(loadedDomain("download.example.test"))
	if ip.InspectRules(100).ContentRevision != before.ContentRevision {
		t.Fatal("same loaded content got arbitrary revision")
	}
	large := NewDomainStrategy()
	large.Reset()
	large.Insert("one.test")
	large.Insert("two.test")
	large.FinishInsert()
	ip.publishStrategy(large)
	bounded := ip.InspectRules(1)
	if bounded.ContentRevision == "" || bounded.UnknownReason != "provider_projection_budget" || len(bounded.Rules) != 0 {
		t.Fatalf("truncated provider presented as complete: %+v", bounded)
	}
}

func TestInspectionAndMatchingRaceWithProviderUpdate(t *testing.T) {
	ip := &inlineProvider{baseProvider: baseProvider{behavior: P.Domain}, name: "same-name"}
	first, second := loadedDomain("download.example.test"), loadedDomain("other.example.test")
	ip.publishStrategy(first)
	a := ip.InspectRules(100).ContentRevision
	ip.publishStrategy(second)
	b := ip.InspectRules(100).ContentRevision
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			if i%2 == 0 {
				ip.publishStrategy(first)
			} else {
				ip.publishStrategy(second)
			}
		}
	}()
	for i := 0; i < 300; i++ {
		view := ip.InspectRules(100)
		if view.ContentRevision != a && view.ContentRevision != b {
			t.Fatalf("torn strategy revision: %+v", view)
		}
		if view.Generation%2 == 1 && view.ContentRevision != a || view.Generation%2 == 0 && view.ContentRevision != b {
			t.Fatalf("generation was read from a different publication: %+v", view)
		}
		ip.Match(&C.Metadata{Host: "download.example.test", NetWork: C.TCP, DstPort: 443}, C.RuleMatchHelper{ResolveIP: func() { t.Error("inspection must not resolve") }})
		_ = ip.Count()
		_ = ip.Strategy()
	}
	wg.Wait()
}
