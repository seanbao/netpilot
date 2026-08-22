package tunnel

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
)

func TestOrdinaryObservationWitnessSourceAndMatchedByteBoundaries(t *testing.T) {
	for _, mode := range []string{"matched", "read_before_write", "wrong_peer", "mixed_target", "failed_write", "short_write", "zero_receive", "missing_counts", "holder_replaced", "nil_context"} {
		t.Run(mode, func(t *testing.T) {
			preserveAuthorityConfig(t)
			oldMode := Mode()
			SetMode(Rule)
			t.Cleanup(func() { SetMode(oldMode); ClearRouteAttemptObserver(); SetRouteObservedTargetMatchObserver(nil) })
			UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			SetRouteObservedTargetMatchObserver(func(*RouteObservedTargetMatch) {})
			var published []*RouteAttemptObservationWitness
			if err := SetRouteAttemptWitnessObserver(func(w *RouteAttemptObservationWitness) { published = append(published, w) }); err != nil {
				t.Fatal(err)
			}
			m := &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "actual.example", DstIP: netip.MustParseAddr("192.0.2.10"), DstPort: 443, Uid: 177, InName: "original-inbound", SpecialRules: ""}
			root, _, match, err := resolveMetadataWithObservedTarget(m)
			if err != nil || match == nil {
				t.Fatal("actual original rule context", err)
			}
			ctx := context.WithValue(context.Background(), routeObservedTargetMatchContextKey{}, match)
			if mode == "nil_context" {
				ctx = context.Background()
			}
			r := beginRouteAttemptWithContext(ctx, m, root)
			r.observation.Transport = "udp"
			r.observation.DialOutcome = "returned_packet_connection"
			r.observation.ActualAdapter = "DIRECT"
			r.observation.AdapterChain = []string{"DIRECT"}
			o := newRoutePacketObservation(r, m, m)
			if o == nil {
				t.Fatal("observer disappeared")
			}
			peer := m.UDPAddr()
			o.beforeSend(m, peer)
			if mode == "read_before_write" {
				o.readFrom(peer, 9)
			}
			switch mode {
			case "failed_write":
				o.afterSend(io.ErrClosedPipe, 7, 7)
			case "short_write":
				o.afterSend(io.ErrShortWrite, 3, 7)
			case "missing_counts":
				o.afterSend(nil)
			default:
				o.afterSend(nil, 7, 7)
			}
			var from net.Addr = peer
			if mode == "wrong_peer" {
				from = net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.11:443"))
			}
			if mode == "mixed_target" {
				other := m.Clone()
				other.Host = "other.example"
				o.beforeSend(other, peer)
				o.afterSend(nil, 7, 7)
			}
			if mode == "zero_receive" {
				o.readFrom(from, 0)
			} else if mode == "missing_counts" {
				o.readFrom(from)
			} else {
				o.readFrom(from, 9)
			}
			o.close()
			w := published[len(published)-1]
			_, positive := w.MatchedDatagram()
			want := mode == "matched" || mode == "read_before_write" || mode == "holder_replaced"
			if positive != want {
				t.Fatalf("mode=%s matched=%t want=%t facts=%+v", mode, positive, want, w.Facts())
			}
			if mode == "nil_context" {
				if w.Authentic() || w.NativeCurrent() {
					t.Fatal("metadata alone minted source")
				}
				return
			}
			if !w.Authentic() {
				t.Fatal("actual original token not retained")
			}
			source := w.SourceFacts()
			if source.RuleType != C.MATCH.String() || source.RuleProviderName != "" {
				t.Fatalf("private witness lost real match type or inferred a provider: %+v", source)
			}
			source.RuleType, source.RuleProviderName = "forged", "forged"
			if w.SourceFacts().RuleType != C.MATCH.String() || w.SourceFacts().RuleProviderName != "" {
				t.Fatal("detached source mutation changed historical private facts")
			}
			if _, err := json.Marshal(w); err == nil {
				t.Fatal("witness serialized")
			}
			copyValue := *w
			var literal RouteAttemptObservationWitness
			if copyValue.Authentic() || literal.Authentic() || json.Unmarshal([]byte(`{}`), &literal) == nil {
				t.Fatal("copy/literal/JSON minted witness")
			}
			facts := w.Facts()
			facts.AdapterChain[0] = "forged"
			if w.Facts().AdapterChain[0] != "DIRECT" {
				t.Fatal("frozen fact aliases")
			}
			if mode == "holder_replaced" {
				_ = SetRouteAttemptWitnessObserver(func(*RouteAttemptObservationWitness) {})
				if w.NativeCurrent() {
					t.Fatal("old observer current revived")
				}
				if !w.Authentic() {
					t.Fatal("retirement discarded original history")
				}
			}
		})
	}
}
