package routing

import (
	"slices"
	"testing"
)

func TestDeliveryWeightsStayWithinStrategy(t *testing.T) {
	for _, mode := range []string{"balanced", "latency_first", "stability_first", "bandwidth_first", "manual_order"} {
		w := tuningForStrategy(mode).weights
		for _, d := range []deliveryAssessment{{}, {burst: true}, {measured: true, phase: shortExchange}, {measured: true, phase: initialBlock}, {measured: true, phase: initialPayload}} {
			got := d.weights(w)
			if mode != "balanced" && got != w && w != tuningForStrategy("balanced").weights {
				t.Fatal(mode, got)
			}
			if got.Availability != w.Availability || got.MeteredCost != w.MeteredCost || got.JitterLoss != w.JitterLoss || got.Throughput+got.ConnectLatency+got.Stability != w.Throughput+w.ConnectLatency+w.Stability {
				t.Fatal("unsafe weights", got)
			}
			if mode == "balanced" && (d.burst && got.ConnectLatency <= w.ConnectLatency || d.measured && d.phase == initialPayload && got.Throughput <= w.Throughput || !d.burst && !d.measured && got != w) {
				t.Fatal(mode, d, got)
			}
		}
	}
}

func TestBurstLatencyOnlyReordersComparablePaths(t *testing.T) {
	paths := []BoundPathRef{{Type: PathTypeNode, Name: "fast-hello"}, {Type: PathTypeNode, Name: "fast-delivery"}, {Type: PathTypeDirect}, {Type: PathTypeNode, Name: "new"}}
	early, full, first := paths[0], paths[1], paths[2]
	for _, mode := range []string{"comparable", "one observed", "one stale", "complete exchange", "all comparable"} {
		t.Run(mode, func(t *testing.T) {
			h := rankHealthIndex{}
			for p, ms := range map[BoundPathRef]uint32{early: 15, full: 125, first: 95} {
				v := mixedPhaseHealth(ms, 0, 0)
				h[pathIdentityOf(p)] = &v
			}
			arrival := map[BoundPathRef]uint32{early: 480, full: 130}
			switch mode {
			case "one observed":
				delete(arrival, full)
			case "one stale":
				h[pathIdentityOf(full)].ResponseStartSampleCount = 2
			case "complete exchange":
				for _, p := range []BoundPathRef{full, early} {
					v := h[pathIdentityOf(p)]
					v.ShortExchangeSampleCount = 3
					v.ShortExchangeWaitingP50MS = v.ResponseStartWaitingP50MS + 30
				}
			case "all comparable":
				arrival[first] = 100
			}
			for range 2 {
				slices.Reverse(paths)
				var d deliveryAssessment
				before := normalizeWithArrival(paths, h, true, scopedRankOptions{})
				after := normalizeWithArrival(paths, h, true, scopedRankOptions{arrival: arrival, assessment: &d})
				if d.burst != (mode == "all comparable") || d.partialBurst != (mode == "comparable") {
					t.Fatal("wrong coverage", d)
				}
				if mode == "comparable" {
					i, j := slices.Index(paths, early), slices.Index(paths, full)
					if after[i].connectLatency >= after[j].connectLatency {
						t.Fatal("unrelated first read vetoed measured pair", before, after)
					}
					before[i].connectLatency, before[j].connectLatency = after[i].connectLatency, after[j].connectLatency
					w := tuningForStrategy("balanced").weights
					if d.weights(w) != w {
						t.Fatal("partial comparison changed weights")
					}
				}
				if !d.burst && !slices.Equal(before, after) {
					t.Fatal("changed unrelated scores", before, after)
				}
			}
		})
	}
}
