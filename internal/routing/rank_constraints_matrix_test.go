package routing

import (
	"errors"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

// A preference, previous winner or hedge must never reintroduce an exit
// excluded for this particular connection. Compute the independently expected
// set for every combination, including a new deny overlapping an old allow.
func TestRankCandidateConstraintsMatrix(t *testing.T) {
	graph, _ := rankFixture(t, "balanced", 81)
	for _, strategy := range []string{"balanced", "latency_first", "bandwidth_first", "manual_order"} {
		t.Run(strategy, func(t *testing.T) {
			spec := compileRankPolicy(t, graph, strategy, []model.PathRef{
				{Type: "direct"}, {Type: "node", Name: "node-a"}, {Type: "node", Name: "standalone"},
			})
			spec.AdaptiveScope = AdaptiveScopeAllRules
			network := rankNetwork(t, graph, spec)
			base := rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID))
			previous, err := Rank(base)
			if err != nil {
				t.Fatal(err)
			}
			paths := spec.AllowedPaths
			if len(paths) != 3 {
				t.Fatal("fixture must have three routes")
			}
			// 3 bits each for allow, deny and circuit, 2 for the underlay,
			// one for the required address family and one for the preference.
			for mask := 0; mask < 1<<13; mask++ {
				in := base
				in.Network.IPv4Available = mask&512 != 0
				in.Network.IPv6Available = mask&1024 != 0
				in.Flow.RequireIPv6 = mask&2048 != 0
				in.Flow.RequireIPv4 = !in.Flow.RequireIPv6
				if mask&4096 == 0 {
					in.PreviousRoutePlan = &previous
				} else {
					in.Flow.MatchKey = RouteMatchKey{Kind: RouteMatchKindColdOriginal}
					in.ColdOriginalPath = &previous.Primary
				}
				want := map[BoundPathRef]bool{}
				for i, p := range paths {
					allowed, denied, open := mask&(1<<i) != 0, mask&(8<<i) != 0, mask&(64<<i) != 0
					if allowed {
						in.Flow.AllowedPaths = append(in.Flow.AllowedPaths, p)
					}
					if denied {
						in.Flow.ForbiddenPaths = append(in.Flow.ForbiddenPaths, p)
					}
					if open {
						h := healthyPath(9500, 1, 2, 100_000_000)
						h.Path, h.ContextID = p, network.OpaqueID
						h.CircuitOpenUntilUnixMS = in.NowUnixMS + 100
						in.Health.Paths = append(in.Health.Paths, h)
					}
					supported := in.Network.IPv4Available || in.Network.IPv6Available
					if p.Type == PathTypeDirect {
						supported = in.Network.IPv4Available && in.Flow.RequireIPv4 || in.Network.IPv6Available && in.Flow.RequireIPv6
					}
					if supported && !open && !denied && (mask&7 == 0 || allowed) {
						want[p] = true
					}
				}
				got, err := Rank(in)
				if len(want) == 0 {
					if !errors.Is(err, ErrNoEligiblePath) {
						t.Fatalf("case %04x: empty pool returned %v, %v", mask, got, err)
					}
					continue
				}
				if err != nil || len(got.OrderedCandidates) != len(want) || !want[got.Primary] ||
					got.Secondary != nil && !want[*got.Secondary] {
					t.Fatalf("case %04x: want %v, got %v, %v", mask, want, got, err)
				}
				for _, p := range got.OrderedCandidates {
					if !want[p] {
						t.Fatalf("case %04x: invalid or duplicate backup %v", mask, p)
					}
					delete(want, p)
				}
			}
		})
	}
}
