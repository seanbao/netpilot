package appservice

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func reissuePassiveLearningCaptureForTest(t *testing.T, svc *Service, profile string,
	reader *enhancementExecutionTestReader, clock *atomic.Int64) (*RuntimeEnhancementTargetLearner, *RuntimeEnhancementExecutionLease) {
	t.Helper()
	reader.graph.CaptureID = fmt.Sprintf("%032x", clock.Load())
	reader.graph.IssuedAtUnixMS, reader.graph.ValidUntilUnixMS = clock.Load(), clock.Load()+29_000
	collection := enhancementCollectionPrepare(t, svc, profile, func() time.Time { return time.UnixMilli(clock.Load()) })
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal("independent same-source passive learning capture", err)
	}
	return learner, collection.Leases()[0]
}

// Public rule confirmation and opaque Core constructors over the existing
// trusted Native test port. These are Core lifetime/ranking checks, not sockets.
func TestScopedPassiveLearningCrossesOldCaptureOnlyWithCurrentNewLease(t *testing.T) {
	for _, kind := range []string{"tcp_two_way", "tcp_dial_cooldown", "udp_matched_reply"} {
		t.Run(kind, func(t *testing.T) {
			f := newDefaultScopedTransfer(t, nil, 0, false)
			oldLease := f.lease
			originalBinding := oldLease.Binding()
			f.clock.Store(originalBinding.ValidUntilUnixMS - 5_000)
			f.query.Target.DNSValidUntilUnixMS = f.clock.Load() + 90_000
			if kind == "udp_matched_reply" {
				f.query.Target.Identity.Protocol = routing.TargetUDP
				now := f.clock.Add(10)
				facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[1].Identity,
					AttemptID: "lifetime-udp", Kind: "datagram_bidirectional", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now,
					UploadBytes: 7, DownloadBytes: 11}
				w := &scopedDatagramTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: oldLease, current: true, facts: facts}, matched: true,
					exchange: RuntimeEnhancementTargetDatagramExchange{AttemptID: facts.AttemptID, CandidateIdentity: facts.CandidateIdentity,
						StartedAtUnixMS: facts.StartedAtUnixMS, ObservedAtUnixMS: now, SentBytes: 7, ReceivedBytes: 11, PeerIP: "183.2.172.177", PeerPort: 443}}
				if got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || got.Accepted != 1 || w.ack == nil {
					t.Fatal("matched original UDP receipt did not settle", got, err)
				}
			} else if kind == "tcp_dial_cooldown" {
				for _, id := range []string{"refused-first", "refused-second"} {
					enhancementLearningIngest(t, f.learner, oldLease, f.query, f.clock, id, f.query.Candidates[0].Identity, "adapter_error", "connection_refused")
				}
			} else {
				enhancementLearningIngest(t, f.learner, oldLease, f.query, f.clock, "completed-original", f.query.Candidates[1].Identity, "two_way", "")
			}
			entry := f.entry(t)
			for _, record := range entry.snapshot.Records {
				for _, event := range record.Events {
					if event.ValidUntilUnixMS <= originalBinding.ValidUntilUnixMS || event.ValidUntilUnixMS != min(event.ObservedAtUnixMS+entry.snapshot.Limits.TTLMS, f.query.Target.DNSValidUntilUnixMS) {
						t.Fatal("authenticated fixed learning lifetime was clipped to the old execution window", event)
					}
				}
			}
			originalFacts, _ := json.Marshal(entry.snapshot)
			query := f.query
			f.clock.Store(originalBinding.ValidUntilUnixMS - 1_000)
			f.freshCapture(t)
			f.query = query // A new read capture cannot replace the original target/DNS facts.
			f.clock.Store(originalBinding.ValidUntilUnixMS + 1_000)
			if oldLease.Current() || !f.lease.Current() || !reflect.DeepEqual(originalBinding, oldLease.Binding()) {
				t.Fatal("old lease revived or the independently issued current lease was lost")
			}
			health, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if !ok || len(health.Health) != 1 {
				t.Fatal("new current cohort lost original still-live passive facts", health)
			}
			wantState := routing.PathHealthHealthy
			if kind == "tcp_dial_cooldown" {
				wantState = routing.PathHealthUnhealthy
			}
			if health.Health[0].Health.State != wantState || health.ValidUntilUnixMS <= f.clock.Load() {
				t.Fatal("expiry of the capture changed original availability/cooldown", health)
			}
			ranked := f.rank(t, health)
			if ranked.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity || ranked.Plan.ValidUntilUnixMS > f.lease.Binding().ValidUntilUnixMS || ranked.Plan.ValidUntilUnixMS > f.query.Target.DNSValidUntilUnixMS {
				t.Fatal("passive facts bypassed the new execution/DNS ceiling or lost the permitted winner", ranked)
			}
			if kind == "udp_matched_reply" {
				page := datagramReceiptRead(t, f)
				if page.Target.Protocol != "udp" || len(page.DatagramAttempts) != 1 || len(page.Evidence.Records) != 1 || page.Evidence.Records[0].Summary.State != routing.TargetEvidenceAvailable || page.Evidence.Records[0].Summary.ValidUntilUnixMS <= originalBinding.ValidUntilUnixMS {
					t.Fatal("actual UDP public observation lost its layer, fixed deadline or original receipt", page)
				}
				tcp := f.query
				tcp.Target.Identity.Protocol = routing.TargetTCP
				if _, borrowed := f.learner.Read(f.lease, tcp, f.clock.Load()); borrowed {
					t.Fatal("retained UDP availability leaked into TCP")
				}
			}
			gotFacts, _ := json.Marshal(f.entry(t).snapshot)
			if !bytes.Equal(originalFacts, gotFacts) {
				t.Fatal("new capture, clock passage or read rewrote original passive event times/deadlines")
			}
		})
	}
}

func TestScopedPassiveLearningSingleFailureExpiresBeforeLaterWinner(t *testing.T) {
	svc, learner, lease, query, reader, clock := enhancementLearningFixture(t)
	original, alternate := query.Candidates[0].Identity, query.Candidates[1].Identity
	query.OriginalCandidateIdentity = original
	ttl := routing.DefaultTargetEvidenceLimits().TTLMS
	enhancementLearningIngest(t, learner, lease, query, clock, "refused", original, "adapter_error", "connection_refused")
	failureUntil := clock.Load() + ttl
	enhancementLearningIngest(t, learner, lease, query, clock, "completed", alternate, "two_way", "")
	winnerAt := clock.Load()
	winnerUntil := winnerAt + ttl

	clock.Store(failureUntil - 1)
	learner, lease = reissuePassiveLearningCaptureForTest(t, svc, lease.Binding().ProfileID, reader, clock)
	mixed, ok := learner.Read(lease, query, clock.Load())
	if !ok || len(mixed.Health) != 2 || mixed.ValidUntilUnixMS != failureUntil {
		t.Fatal("expected both facts until the original refusal expires", mixed)
	}
	clock.Store(failureUntil)
	winner, ok := learner.Read(lease, query, clock.Load())
	if !ok || len(winner.Health) != 1 || winner.ValidUntilUnixMS != winnerUntil || winner.Health[0].Identity != alternate ||
		winner.Health[0].Health.State != routing.PathHealthHealthy || winner.Health[0].Health.LastObservedUnixMS != winnerAt {
		t.Fatal("expiry of the refusal changed the later winner", winner)
	}
	clock.Store(winnerUntil)
	if got, ok := learner.Read(lease, query, clock.Load()); !lease.Current() || ok {
		t.Fatal("expected cold health on the current lease at the winner's original deadline", got)
	}
}

func TestScopedPassiveLearningKeepsOriginalPolicyDNSAndRawHistoryBounds(t *testing.T) {
	for _, bound := range []string{"policy", "dns"} {
		t.Run(bound, func(t *testing.T) {
			f := newDefaultScopedTransfer(t, nil, 0, false)
			oldLease := f.lease
			if bound == "dns" {
				f.query.Target.DNSValidUntilUnixMS = oldLease.Binding().ValidUntilUnixMS + 2_000
			}
			enhancementLearningIngest(t, f.learner, oldLease, f.query, f.clock, "original-fixed-fact", f.query.Candidates[1].Identity, "two_way", "")
			before := f.entry(t)
			event := before.snapshot.Records[0].Events[0]
			deadline := event.ObservedAtUnixMS + before.snapshot.Limits.TTLMS
			if bound == "dns" {
				deadline = f.query.Target.DNSValidUntilUnixMS
			}
			if event.ValidUntilUnixMS != deadline {
				t.Fatal("new observation did not freeze its original policy/DNS ceiling", event)
			}
			query := f.query
			f.clock.Store(deadline - 1_000)
			f.freshCapture(t)
			f.query = query
			if _, ok := f.learner.Read(f.lease, query, f.clock.Load()); !ok {
				t.Fatal("current reissue lost still-valid fact before its original deadline")
			}
			state, version := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache), f.svc.stateStore().versionLocked()
			for i := 0; i < 3; i++ {
				if _, ok := f.learner.Read(f.lease, query, f.clock.Load()); !ok {
					t.Fatal("pure read lost original fact")
				}
			}
			if !reflect.DeepEqual(state, f.svc.stateStore().state.RuntimeScopedTargetCache) || version != f.svc.stateStore().versionLocked() {
				t.Fatal("reads rewrote persisted observations or their fixed deadlines")
			}
			f.clock.Store(deadline)
			if !f.lease.Current() {
				t.Fatal("the fresh permit should still be current at the independent fact expiry")
			}
			if _, live := f.learner.Read(f.lease, query, f.clock.Load()); live {
				t.Fatal("new capture renewed expired policy/DNS learning")
			}
			// Even a still-future stored event cannot supply private RAM custody.
			reloaded := newRuntimeEnhancementTargetLearningStore(state)
			for _, entry := range reloaded.view.Load().entries {
				if entry.nativeAuthenticated || entry.transferAuthenticated || len(entry.proxySetups) != 0 || len(entry.responseStarts) != 0 || len(entry.chainCaptures) != 0 {
					t.Fatal("raw learning history reconstructed live observation authority")
				}
			}
		})
	}
}
