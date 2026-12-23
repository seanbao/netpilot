package routing

import (
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
)

func TestRankUnmeasuredPathsMatchExplicitUnknownHealth(t *testing.T) {
	for _, strategy := range []string{"balanced", "latency_first", "bandwidth_first", "manual_order"} {
		graph, spec := rankFixture(t, strategy, 146)
		network := rankNetwork(t, graph, spec)
		base := rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID))
		for _, metered := range []bool{false, true} {
			base.Network.Metered = metered
			previous, err := Rank(base)
			if err != nil {
				t.Fatal(err)
			}
			for mask := 0; mask < 16; mask++ {
				cold := base
				paths := cold.Prepared.allowed
				cold.Prepared.scopedNative = mask&1 != 0
				if mask&2 != 0 {
					cold.Flow.ForbiddenPaths = paths[:1]
				}
				if mask&4 != 0 {
					cold.PreviousRoutePlan = &previous
				}
				if mask&8 != 0 {
					cold.Flow.AllowedPaths = paths[1:]
				}
				explicit := cold
				for _, p := range paths {
					explicit.Health.Paths = append(explicit.Health.Paths, PathHealth{Path: p, ContextID: network.OpaqueID, State: PathHealthUnknown})
				}
				want, err := Rank(explicit)
				if err != nil {
					t.Fatal(err)
				}
				got, err := Rank(cold)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("unmeasured paths diverged for %s metered=%t mask=%d: %v", strategy, metered, mask, err)
				}
				if err := ValidateRoutePlan(cold, got); err != nil {
					t.Fatal(err)
				}
				got.ConfidenceBPS = 1
				if !errors.Is(ValidateRoutePlan(cold, got), ErrInvalidRoutePlan) {
					t.Fatal("plan verification accepted an invented confidence")
				}
			}
		}
	}
}

func TestRankConcurrentColdInputsCannotMutatePreparedPaths(t *testing.T) {
	input := maxCandidateRankInput(t)
	input.Prepared.scopedNative = true
	before := slices.Clone(input.Prepared.allowed)
	want, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for i := range 16 {
		workers.Go(func() {
			in := input
			if i%2 != 0 {
				in.Flow.ForbiddenPaths = []BoundPathRef{want.Primary}
			}
			for range 12 {
				plan, err := Rank(in)
				if err != nil || len(plan.OrderedCandidates) == 0 || (i%2 == 0 && !reflect.DeepEqual(plan, want)) ||
					(i%2 != 0 && slices.Contains(plan.OrderedCandidates, want.Primary)) {
					t.Errorf("concurrent flow changed another decision: %v", err)
					return
				}
				plan.OrderedCandidates[0] = BoundPathRef{}
			}
		})
	}
	workers.Wait()
	if !slices.Equal(before, input.Prepared.allowed) {
		t.Fatal("a returned plan shared mutable storage with the input")
	}
}

func TestRankFlowIndexesRejectDuplicatesAndStaleGraph(t *testing.T) {
	in := maxCandidateRankInput(t)
	path := in.Prepared.allowed[0]
	stale := path
	stale.GraphGeneration++
	for _, allow := range []bool{false, true} {
		for _, tc := range []struct {
			other BoundPathRef
			want  error
		}{{path, ErrInvalidRankInput}, {stale, ErrRankFence}} {
			in.Flow.AllowedPaths, in.Flow.ForbiddenPaths = nil, nil
			list := []BoundPathRef{path, tc.other}
			if allow {
				in.Flow.AllowedPaths = list
			} else {
				in.Flow.ForbiddenPaths = list
			}
			if _, err := Rank(in); !errors.Is(err, tc.want) {
				t.Fatalf("allow=%t, got %v want %v", allow, err, tc.want)
			}
		}
	}
}

// Fixture maps in the feature tests describe values, not live custody.
func normalizeRankFeaturesWithHealth(paths []BoundPathRef, rows map[pathIdentity]PathHealth, metered bool) []normalizedFeatures {
	index := make(rankHealthIndex, len(rows))
	for k, v := range rows {
		index[k] = &v
	}
	return normalizeRankFeatures(paths, index, metered)
}

// Callers can rank the same snapshot on both sides of its expiry. Clearing
// an old measurement for one decision must not edit a concurrent caller's row.
func TestRankMeasuredSnapshotIsReadOnlyAcrossExpiry(t *testing.T) {
	graph, spec := rankFixture(t, "latency_first", 146)
	ctx := rankNetwork(t, graph, spec)
	paths := spec.AllowedPaths
	in := rankInput(graph, spec, ctx, unknownRankHealth(ctx.OpaqueID))
	for i, p := range paths {
		h := healthyPath(9800, uint32(300-i), uint32(360-i), 4000)
		h.Path, h.ContextID = p, ctx.OpaqueID
		in.Health.Paths = append(in.Health.Paths, h)
	}
	before := slices.Clone(in.Health.Paths)
	stale := in
	stale.NowUnixMS = before[0].LastObservedUnixMS + int64(spec.PlanTTLSeconds)*1000
	cold := stale
	cold.Health = unknownRankHealth(ctx.OpaqueID)
	fresh, err := Rank(in)
	if err != nil || fresh.ConfidenceBPS == 0 {
		t.Fatal("missing current evidence", err)
	}
	expired, err := Rank(cold)
	if err != nil || expired.ConfidenceBPS != 0 {
		t.Fatal("invalid control", err)
	}
	var group sync.WaitGroup
	for i := range 8 {
		group.Go(func() {
			input, want := in, fresh
			if i%2 != 0 {
				input, want = stale, expired
			}
			for range 24 {
				got, err := Rank(input)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Errorf("concurrent health snapshot changed: %v", err)
					return
				}
				got.OrderedCandidates[0] = BoundPathRef{}
			}
		})
	}
	group.Wait()
	if !slices.Equal(before, in.Health.Paths) {
		t.Fatal("ranking modified caller-owned health")
	}
}
