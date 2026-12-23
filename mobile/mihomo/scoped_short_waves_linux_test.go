//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"cmp"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Shared by both versions of the comparison. Work begins at one barrier,
// without feeding outcomes back to any request in that wave. Each hostname
// has its own origin count. A successful dial is not a delivery.
type shortWaveLab struct {
	fullGroup bool
	linkProof string
	counts    [6]atomic.Int32
	port      uint16
	addr      netip.Addr
	original  string
	ingest    func([]appservice.RuntimeEnhancementTargetOutcomeWitness)
}

func (*shortWaveLab) names() []string {
	return []string{"one.example", "two.example", "three.example", "four.example", "five.example", "six.example"}
}

func (l *shortWaveLab) serve(t *testing.T, wave int) [6]shortSiteResult {
	t.Helper()
	type result struct {
		body []byte
		m    *C.Metadata
		err  error
	}
	var r [6]result
	gate := make(chan struct{})
	var group sync.WaitGroup
	names := l.names()
	for i, name := range names {
		group.Go(func() {
			<-gate
			r[i].body, r[i].m, r[i].err = scopedTCPExchangeDestination(t, name, l.port, l.addr)
		})
	}
	close(gate)
	group.Wait()
	rows := DrainScopedEnhancementTCPOutcomes(128)
	var out [6]shortSiteResult
	for _, w := range rows {
		f := w.Facts()
		if f.Kind != "transport_closed" {
			continue
		}
		i := slices.Index(names, f.Query.Target.Identity.Value)
		if i < 0 || f.Query.Target.Identity.Port != l.port || f.Query.BindingOrdinal != 0 || len(f.AdapterChain) == 0 ||
			f.Selection == nil || f.Selection.ActualAttemptLane != "rank_selected" || out[i].leaf != "" {
			t.Fatalf("wave %d: ambiguous native terminal receipt for %d", wave, i)
		}
		timed, ok := w.(appservice.RuntimeEnhancementResponseStartTimingWitness)
		if !ok {
			t.Fatal("missing first reply witness")
		}
		timing, ok := timed.ResponseStartTiming()
		if !ok || timing.AttemptID != f.AttemptID || timing.CandidateIdentity != f.CandidateIdentity {
			t.Fatal("timing did not belong to actual attempt")
		}
		out[i] = shortSiteResult{leaf: f.AdapterChain[0], explored: f.Selection.RankBasis == "short_connection_exploration",
			firstMS: timing.Elapsed.Milliseconds(), totalMS: f.ObservedAtUnixMS - timing.StartedAtUnixMS}
	}
	for i, name := range names {
		v := r[i]
		s := out[i]
		if v.err != nil || v.m == nil || v.m.RouteScopedExecution == nil || v.m.RouteOriginalAdapter != l.original || v.m.RoutePlanHedged ||
			l.counts[i].Load() != int32(wave) || s.leaf == "" || string(v.body) != name+" via "+s.leaf {
			stats := make(map[string]int64)
			observedRoutes.addTo(stats)
			for k, v := range stats {
				if v == 0 {
					delete(stats, k)
				}
			}
			if v.m != nil {
				t.Logf("execution=%t original=%s candidates=%d", v.m.RouteScopedExecution != nil, v.m.RouteOriginalAdapter, v.m.RouteCandidateCount)
			}
			t.Fatalf("wave=%d site=%d: err=%v served=%d response=%q route=%s rows=%d stats=%v", wave, i, v.err, l.counts[i].Load(), v.body, s.leaf, len(rows), stats)
		}
		t.Logf("sample wave=%d site=%d exit=%s trial=%t first=%d total=%d", wave, i, s.leaf, s.explored, s.firstMS, s.totalMS)
	}
	// Make the fastest exit of the second wave arrive last at the
	// learner. Keep each connection's original progress / closure order.
	if wave == 2 && l.linkProof != "" {
		slices.SortStableFunc(rows, func(a, b appservice.RuntimeEnhancementTargetOutcomeWitness) int {
			ia := slices.Index(names, a.Facts().Query.Target.Identity.Value)
			ib := slices.Index(names, b.Facts().Query.Target.Identity.Value)
			return cmp.Compare(out[ib].totalMS, out[ia].totalMS)
		})
	}
	l.ingest(rows)
	return out
}

func runShortWaves(t *testing.T, proof string, evaluate func(t *testing.T, original string, slow, peer int, results [][6]shortSiteResult)) {
	t.Helper()
	for _, original := range []string{"DIRECT", "Review"} {
		for _, delays := range [][2]int{{230, 610}, {230, 24}, {820, 24}} {
			first, peer := delays[0], delays[1]
			t.Run(fmt.Sprintf("%s_%d_%d", original, first, peer), func(t *testing.T) {
				inScopedDirectNamespaceFor(t, 50*time.Second, func(t *testing.T) {
					lab := &shortWaveLab{linkProof: proof}
					f, _, _ := shortSitesForWaves(t, original, false, false, func(_ string, path string) time.Duration {
						if (original == "DIRECT") == (path == "DIRECT") {
							return time.Duration(first) * time.Millisecond
						}
						return time.Duration(peer) * time.Millisecond
					}, nil, lab)
					var results [][6]shortSiteResult
					for wave := 1; wave <= 6; wave++ {
						results = append(results, lab.serve(t, wave))
						if wave > 1 && wave < 6 {
							time.Sleep(650 * time.Millisecond)
						}
					}
					if f.outer.Now() != "US" {
						t.Fatal("comparison changed the user's selection")
					}
					counters := map[string]int64{}
					appservice.AppendLearningCounts(counters)
					t.Logf("cadence admitted=%d shadow=%d held=%d independent=%d resumed=%d", counters["tcpTrialAdmitted"], counters["tcpTrialShadow"], counters["tcpTrialDeferred"], counters["tcpTrialIndependent"], counters["tcpTrialResumed"])
					evaluate(t, original, first, peer, results)
				})
			})
		}
	}
}

// The same measurement can be compiled on the reference tree. Version-
// specific expectations live outside the measurement implementation.
func TestScopedShortWaveMeasurement(t *testing.T) {
	measureShortWaves(t, "")
}

// Repeat with a usable physical link identity. A short-lived crossover may
// not starve the comparison required after a restart.
func TestScopedShortWaveStableLink(t *testing.T) {
	measureShortWaves(t, "sha256:"+strings.Repeat("8", 64))
}

func measureShortWaves(t *testing.T, proof string) {
	t.Helper()
	runShortWaves(t, proof, func(t *testing.T, original string, first, peer int, r [][6]shortSiteResult) {
		counters := map[string]int64{}
		appservice.AppendLearningCounts(counters)
		if _, enabled := counters["tcpTrialDeferred"]; enabled && counters["tcpTrialShadow"] == 0 {
			var moves [6]int
			total := 0
			for i, wave := range r {
				for _, v := range wave {
					if (v.leaf == "DIRECT") != (original == "DIRECT") {
						moves[i]++
						total++
					}
				}
			}
			t.Logf("alternate exits across waves %v", moves)
			switch {
			case peer > first:
				if moves[1] < 1 || moves[1] > 2 || total > 5 || counters["tcpTrialDeferred"] == 0 {
					t.Errorf("expensive comparison burst remains: %v", moves)
				}
			case first >= 750:
				if total != 30 {
					t.Errorf("severe qualified waits lost independent priority: %v", moves)
				}
			default:
				if moves[1] < 1 || moves[1] > 2 || moves[3] != 6 || moves[4] != 6 || moves[5] != 6 || counters["tcpTrialResumed"] == 0 {
					t.Errorf("late or oscillating measured lead: %v", moves)
				}
			}
		}
		for _, v := range r[0] {
			if v.explored || (v.leaf == "DIRECT") != (original == "DIRECT") {
				t.Fatal("cold request left the authorized starting path")
			}
		}
	})
}

// A challenger can beat the incumbent by >25% and >100 ms without
// clearing the threshold for immediately ordering it first. The next
// authorized comparison should confirm it before charging another site
// visit to an unmeasured member. The fixture assigns delays by role.
func TestScopedShortIndependentModerateLead(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 45*time.Second, func(t *testing.T) {
				lab := &shortWaveLab{fullGroup: true}
				var lock sync.Mutex
				leader := ""
				hits := 0
				f, request, _ := shortSitesForWaves(t, original, true, false, func(_, path string) time.Duration {
					lock.Lock()
					defer lock.Unlock()
					if original == "DIRECT" && path == "DIRECT" || original == "Review" && path == "US" {
						return 592 * time.Millisecond
					}
					if leader == "" {
						leader = path
					}
					if path == leader {
						hits++
						if hits == 1 {
							return 391 * time.Millisecond
						}
						return 125 * time.Millisecond
					}
					return 765 * time.Millisecond
				}, nil, lab)
				first, second := -1, -1
				var steady int
				for i := 0; i < 10; i++ {
					v := request("one.example")
					lock.Lock()
					peer := leader
					lock.Unlock()
					if v.leaf == peer {
						if first < 0 {
							first = i
						} else if second < 0 {
							second = i
						}
						if i >= 6 && !v.explored {
							steady++
						}
					}
					t.Logf("moderate i=%d exit=%s trial=%t first=%d", i, v.leaf, v.explored, v.firstMS)
				}
				t.Logf("trial=%d confirmation=%d steady=%d", first+1, second+1, steady)
				stats := map[string]int64{}
				appservice.AppendLearningCounts(stats)
				if _, newPolicy := stats["tcpTrialDeferred"]; newPolicy && stats["tcpTrialShadow"] == 0 &&
					(second <= first || second-first > 4 || steady < 3) {
					t.Errorf("measured advantage stranded: first=%d, second=%d, steady=%d", first, second, steady)
				}
				if f.outer.Now() != "US" || lab.counts[0].Load() != 10 || first < 1 {
					t.Fatal("invalid initial choice, selector mutation or duplicate delivery")
				}
			})
		})
	}
}

// A successful but slow reply can wait for a peer FIN. The wait to
// first byte alone has already qualified each target's one paid visit.
// None may be lost because its terminal arrives after the short-close
// observation interval. Exercise both directions through real sockets.
func TestScopedShortWaveDelayedClose(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 45*time.Second, func(t *testing.T) {
				lab := &shortWaveLab{}
				isOriginal := func(path string) bool { return (path == "DIRECT") == (original == "DIRECT") }
				shortSitesForWaves(t, original, false, false, func(_ string, path string) time.Duration {
					if isOriginal(path) {
						return 850 * time.Millisecond
					}
					return 24 * time.Millisecond
				}, func(_ string, path string) time.Duration {
					if isOriginal(path) {
						return 330 * time.Millisecond
					}
					return 0
				}, lab)
				first := lab.serve(t, 1)
				second := lab.serve(t, 2)
				var moved int
				for i := range first {
					if !isOriginal(first[i].leaf) || first[i].explored || first[i].firstMS < 750 || first[i].totalMS-first[i].firstMS < 250 {
						t.Fatal("fixture did not observe independent slow replies with a delayed close", i, first)
					}
					if !isOriginal(second[i].leaf) && second[i].explored {
						moved++
					}
				}
				t.Logf("authorized second wave: %d/%d", moved, len(second))
				if moved != len(second) {
					t.Error("a delayed FIN stranded an authorized first sample")
				}
			})
		})
	}
}
