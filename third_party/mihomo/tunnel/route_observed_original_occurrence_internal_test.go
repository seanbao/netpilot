package tunnel

import (
	"net/netip"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestObservedOriginalOccurrenceRetainsUIDInboundAndSubruleFacts(t *testing.T) {
	metadata := &C.Metadata{NetWork: C.TCP, Type: C.INNER, Host: "original.example", DstIP: netip.MustParseAddr("192.0.2.10"), DstPort: 443,
		Uid: 10042, InName: "actual-inbound", InUser: "actual-user", InIP: netip.MustParseAddr("192.0.2.1"), InPort: 1234,
		SrcIP: netip.MustParseAddr("192.0.2.2"), SrcPort: 5678, SpecialRules: "actual-subrule", Process: "actual-process", ProcessPath: "/actual/process"}
	match := &RouteObservedTargetMatch{metadata: metadata.Clone()}
	if !match.matchesOriginalOccurrence(metadata.Clone()) || !match.matchesOriginalOccurrence(metadata.Pure()) {
		t.Fatal("actual clone/Pure lost retained ordinary metadata custody")
	}
	for name, edit := range map[string]func(*C.Metadata){
		"uid": func(m *C.Metadata) { m.Uid++ }, "inbound-name": func(m *C.Metadata) { m.InName = "other" },
		"inbound-user": func(m *C.Metadata) { m.InUser = "other" }, "inbound-ip": func(m *C.Metadata) { m.InIP = netip.MustParseAddr("192.0.2.99") },
		"inbound-port": func(m *C.Metadata) { m.InPort++ }, "subrule": func(m *C.Metadata) { m.SpecialRules = "other" },
		"destination-port": func(m *C.Metadata) { m.DstPort++ }, "network": func(m *C.Metadata) { m.NetWork = C.UDP },
		"source-port": func(m *C.Metadata) { m.SrcPort++ }, "process": func(m *C.Metadata) { m.Process = "other" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := metadata.Clone()
			edit(changed)
			if match.matchesOriginalOccurrence(changed) {
				t.Fatal("same-target metadata borrowed another original occurrence")
			}
		})
	}
}
