package appservice

import (
	"fmt"
	"testing"
)

func TestMappedDeliveryConfidence(t *testing.T) {
	// Each pair is its own original first byte and the alternative's
	// entire exchange. The slowest pair shares a common upward shift.
	type pair struct{ lower, upper uint32 }
	a, b, c := pair{1023, 199}, pair{1009, 182}, pair{1585, 323}
	for _, tc := range []struct {
		name string
		rows [3]pair
		want bool
	}{
		{"correlated", [3]pair{a, b, c}, true},
		{"reversed", [3]pair{c, b, a}, true},
		{"unpaired extrema", [3]pair{{1585, 199}, b, {1023, 323}}, false},
		{"absolute lead", [3]pair{{400, 51}, {400, 51}, {400, 51}}, false},
		{"relative lead", [3]pair{a, b, {1291, 323}}, false},
		{"wide spread", [3]pair{a, {1009, 140}, c}, false},
		{"all slow", [3]pair{{2600, 510}, {2400, 501}, {2390, 502}}, false},
		{"consistent shift", [3]pair{{1310, 310}, {1290, 305}, {1300, 300}}, true},
		{"no first byte", [3]pair{{0, 15}, b, c}, false},
		{"no delivery", [3]pair{a, b, {990, 0}}, false},
		{"reservation exactly one half", [3]pair{{1000, 180}, {1000, 190}, {1400, 340}}, true},
		{"reservation leaves too little", [3]pair{{999, 180}, {1000, 190}, {1400, 340}}, false},
		{"full response ceiling", [3]pair{{1300, 179}, {1280, 190}, {1400, 340}}, false},
		{"tail erases gain", [3]pair{{710, 45}, {1200, 210}, {710, 45}}, false},
		{"independent loss", [3]pair{a, {1009, 1200}, c}, false},
		{"out of range", [3]pair{a, b, {^uint32(0), ^uint32(0)}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var bounds mappedDeliveryBounds
			valid := true
			for _, p := range tc.rows {
				d := firstDelivery{upper: p.upper, lower: p.lower}
				if !d.supportsSibling(true) {
					valid = false
					break
				}
				bounds.include(&d)
			}
			if got := valid && bounds.decisive(); got != tc.want {
				t.Fatalf("got %v want %v, bounds %+v", got, tc.want, bounds)
			}
		})
	}
	// The mapped-only exception cannot influence normal endpoint
	// evidence, durable history or the exact target's first trial.
	if (&firstDelivery{lower: c.lower, upper: c.upper}).supportsSibling(false) ||
		clearInteractionLead(int64(c.upper), int64(c.lower)) ||
		bridgeFirstDelivery(true, 3, c.upper, c.lower, nil) {
		t.Fatal("name-only quorum leaked into a single-target decision")
	}
}

func TestMappedDeliveryRevalidation(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, mode := range []string{"qualified", "delivery lost", "unpaired outlier", "duplicate proof", "new conflict", "late conflict", "fewer votes"} {
			t.Run(fmt.Sprintf("direct=%t/%s", direct, mode), func(t *testing.T) {
				f, keys := mappedNameFixture(t, direct, "static.customer.com")
				st := f.ticket.private
				q := &st.facts.Query
				peer := q.Candidates[len(q.Candidates)-1]
				v := st.learner.cache.view.Load()
				alt := v.baseline.lookup(trialPath{trialScopeFor(st.key, *q), peer})
				for i, k := range keys {
					d := v.entries[k].recentDelivery
					d.quorumOnly = true
					d.lower = []uint32{1023, 1009, 1585}[i]
					d.upper = []uint32{199, 182, 323}[i]
					alt.samples[i].whole = d.upper
				}
				switch mode {
				case "delivery lost":
					alt.samples[1].whole++
				case "unpaired outlier":
					k := keys[1]
					k.Target.Value = "past.static.customer.com"
					e := v.entries[keys[1]]
					e.recentDelivery = nil
					v.entries[k] = e
					v.baseline.add(alt.key, trialDelivery{target: k.Target.Value, whole: 450, end: st.issued - 1, until: st.issued + 5000})
				case "duplicate proof":
					alt.samples[1] = alt.samples[0]
				case "new conflict":
					v.entries[keys[2]].recentDelivery.lower = 1023
				case "fewer votes":
					alt.n--
				}
				in := f.in
				st.applyInteraction(&in, st.issued+5000)
				if mode != "qualified" && mode != "late conflict" {
					if st.endpoint != nil || in.InteractionWinner != "" {
						t.Fatal("incomplete or contradictory evidence used")
					}
					return
				}
				if st.endpoint == nil || in.InteractionWinner != peer.Identity || !st.historyCurrent() {
					t.Fatal("qualified paired delivery not admitted")
				}
				if mode == "late conflict" {
					alt.samples[2].whole = 420
					if st.historyCurrent() {
						t.Fatal("claimed a stale prediction")
					}
				}
			})
		}
	}
}

// Older Android networks have current route and DNS generations but no
// durable link proof. Never mix votes across an epoch or load a saved path.
func TestMappedNameLiveSession(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, mode := range []string{"paired", "dns", "underlay", "route", "incomplete", "reload", "veto"} {
			t.Run(fmt.Sprintf("direct=%t/%s", direct, mode), func(t *testing.T) {
				f, keys := mappedNameFixture(t, direct, "static.customer.com")
				st := f.ticket.private
				q := st.facts.Query
				v := st.learner.cache.view.Load()
				n := st.key.Scope.Network
				n.StableUnderlaySHA256 = ""
				n.Generation, n.AndroidNetworkGeneration, n.RouteEpoch = 3, 7, 4
				n.OpaqueID = "network:observed"
				if mode == "incomplete" {
					n.AndroidNetworkGeneration = 0
				}
				st.learner.network = n
				st.key.Scope.Network = n
				v.baseline = new(trialBaseline)
				for i, k := range keys {
					e := v.entries[k]
					delete(v.entries, k)
					k.Scope.Network = n
					if i == 1 {
						switch mode {
						case "dns":
							k.Scope.Network.DNSEpoch++
						case "route":
							k.Scope.Network.RouteEpoch++
						case "underlay":
							k.Scope.Network.AndroidNetworkGeneration++
						case "veto":
							e.recentDelivery.upper = 700
						}
					}
					for _, r := range e.completedPassive.responseStarts {
						c := q.Candidates[e.candidateIndex(r.CandidateIdentity)]
						v.baseline.add(trialPath{trialScopeFor(k, q), c}, trialDelivery{target: k.Target.Value, attempt: r.AttemptID, end: r.interactionEnd, until: e.recentDelivery.until, first: 40, whole: uint32(r.interactionEnd - r.StartedAtUnixMS)})
					}
					v.entries[k] = e
				}
				if mode == "reload" {
					st.learner.network.Generation++
				}
				st.learner.core.interactions.Store(emptyInteractionView())
				in := f.in
				in.Network = n
				st.applyInteraction(&in, st.issued+5000)
				if mode != "paired" {
					if in.InteractionWinner != "" || st.endpoint != nil {
						t.Fatal("unqualified session used")
					}
					return
				}
				if in.InteractionWinner != q.Candidates[len(q.Candidates)-1].Identity || st.endpoint == nil || !st.historyCurrent() || st.relatedHint == nil {
					t.Fatal("missing live session prediction")
				}
				if st.claimNamePrediction(st.relatedHint.keys.service) {
					t.Fatal("second debit")
				}
				if _, ok := st.learner.interactionLookup(st.key, q, st.issued, true); ok {
					t.Fatal("durable key created")
				}
				st.learner.network.RouteEpoch++
				if st.historyCurrent() {
					t.Fatal("session prediction survived route change")
				}
			})
		}
	}
}
