package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Trusted Native-port unit evidence, not actual sockets or Android/QUIC.
type scopedDatagramTestWitness struct {
	*enhancementLearningTestWitness
	exchange  RuntimeEnhancementTargetDatagramExchange
	matched   bool
	reads     int
	stopAfter int
	ack       *RuntimeEnhancementTargetDatagramExchange
}

type scopedDatagramSetupFailureTestWitness struct {
	*enhancementLearningTestWitness
	settled bool
}

type scopedQUICInitialTimeoutTestWitness struct{ *scopedDatagramTestWitness }

func (w *scopedQUICInitialTimeoutTestWitness) TargetQUICInitialTimeout() (RuntimeEnhancementTargetDatagramExchange, bool) {
	return w.TargetDatagramExchange()
}

func (*scopedDatagramSetupFailureTestWitness) TargetDatagramSetupFailed() bool { return true }
func (w *scopedDatagramSetupFailureTestWitness) AcknowledgeCommittedTargetObservation() {
	w.settled = true
}

func (w *scopedDatagramTestWitness) SettleTargetDatagramExchange(exact RuntimeEnhancementTargetDatagramExchange) {
	w.ack = &exact
}

func (w *scopedDatagramTestWitness) TargetDatagramExchange() (RuntimeEnhancementTargetDatagramExchange, bool) {
	w.reads++
	return w.exchange, w.matched && (w.stopAfter == 0 || w.reads <= w.stopAfter)
}

func scopedDatagramTest(t *testing.T, ipv6 bool) (*defaultScopedTransferFixture, *scopedDatagramTestWitness) {
	return scopedDatagramTestWithStore(t, ipv6, nil)
}
func scopedDatagramTestWithStore(t *testing.T, ipv6 bool, store *stateStore) (*defaultScopedTransferFixture, *scopedDatagramTestWitness) {
	t.Helper()
	f := newDefaultScopedTransfer(t, store, 0, false)
	f.query.Target.Identity.Protocol = routing.TargetUDP
	peer := "183.2.172.177"
	if ipv6 {
		f.query.Target.Identity.Family = routing.TargetFamilyIPv6
		peer = "2001:db8::10"
	}
	q := cloneScopedTransferFacts(RuntimeEnhancementTargetOutcome{Query: f.query}).Query
	at := f.clock.Add(10)
	facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[1].Identity, AttemptID: "actual-udp-association:1", Kind: "datagram_bidirectional",
		StartedAtUnixMS: at - 5, ObservedAtUnixMS: at, UploadBytes: 7, DownloadBytes: 11, ElapsedMS: 70}
	w := &scopedDatagramTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}, matched: true,
		exchange: RuntimeEnhancementTargetDatagramExchange{AttemptID: facts.AttemptID, CandidateIdentity: facts.CandidateIdentity,
			StartedAtUnixMS: facts.StartedAtUnixMS, ObservedAtUnixMS: facts.ObservedAtUnixMS, SentBytes: 7, ReceivedBytes: 11, PeerIP: peer, PeerPort: q.Target.Identity.Port,
			FirstReplyElapsedMS: 4, QUICInitialState: "quic_v2_initial"}}
	return f, w
}

func TestScopedDatagramFailedDurableWriteCannotAckAndOriginalRetrySettlesOnce(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, w := scopedDatagramTestWithStore(t, false, store)
	w.exchange.QUICInitialFallbackUsed, w.exchange.QUICInitialAttemptCount = true, 2
	version := store.versionLocked()
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_udp_commit BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'injected UDP commit failure'); END"); err != nil {
		t.Fatal(err)
	}
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err == nil || got.Accepted != 0 || w.ack != nil || store.versionLocked() != version || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("failed UDP commit emitted settlement", got, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_udp_commit"); err != nil {
		t.Fatal(err)
	}
	original := w.facts
	got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 1 || w.ack == nil || *w.ack != w.exchange || !reflect.DeepEqual(original, w.facts) {
		t.Fatal("original UDP retry changed fact or lost durable ACK", got, err)
	}
	committed := store.versionLocked()
	w.ack = nil
	got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 0 || got.Ignored != 1 || store.versionLocked() != committed || w.ack == nil {
		t.Fatal("duplicate original reply lost ACK or rewrote durable state", got, err)
	}
}

func TestScopedDatagramQUICInitialTimeoutRequiresExactNativeProof(t *testing.T) {
	f, w := scopedDatagramTest(t, false)
	w.facts.Kind = routing.TargetFailureQUICInitialTimeout
	w.facts.DownloadBytes, w.facts.ElapsedMS = 0, 0
	w.facts.AdapterChain = []string{"original-udp"}
	w.exchange.ReceivedBytes, w.exchange.FirstReplyElapsedMS, w.exchange.QUICInitialAttemptCount = 0, 0, 1
	if got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || got.Accepted != 0 || got.Ignored != 1 {
		t.Fatal("a matched-exchange facet cannot attest a timeout", got, err)
	}
	timeout := &scopedQUICInitialTimeoutTestWitness{w}
	version := f.svc.stateStore().versionLocked()
	original := w.exchange
	for _, corrupt := range []func(){
		func() { w.facts.Kind = "association_closed" },
		func() { w.exchange.QUICInitialState = "non_quic" },
		func() { w.exchange.FirstReplyElapsedMS = 1 },
		func() { w.exchange.QUICInitialAttemptCount = 0 },
		func() { w.exchange.QUICInitialFallbackUsed = true },
		func() { w.exchange.SentBytes = 0 },
	} {
		corrupt()
		got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{timeout})
		if err != nil || got.Accepted != 0 || got.Ignored != 1 || w.ack != nil || f.svc.stateStore().versionLocked() != version {
			t.Fatal("an unverified failure gained scoped health", got, err)
		}
		w.exchange = original
		w.facts.Kind = routing.TargetFailureQUICInitialTimeout
	}
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{timeout})
	if err != nil || got.Accepted != 1 || w.ack == nil || *w.ack != original {
		t.Fatal("the exact closed Initial receipt was not committed", got, err)
	}
	row := datagramReceiptRead(t, f)
	if len(row.DatagramAttempts) != 1 || row.DatagramAttempts[0].Stage != routing.TargetFailureQUICInitialTimeout ||
		row.DatagramAttempts[0].QUICInitialAttemptCount != 1 || len(row.Evidence.Records) != 1 {
		t.Fatal("persisted Initial timeout diagnostics do not match the receipt", row)
	}
	record := row.Evidence.Records[0]
	if record.Key.Level != routing.TargetEvidenceDial || record.Summary.ConsecutiveFailures != 1 ||
		record.Summary.CooldownUntilUnixMS <= f.clock.Load() || record.Summary.LatencyP50MS != 0 {
		t.Fatal("the verified timeout did not immediately open a zero-latency scoped cooldown", record)
	}
	w.ack = nil
	version = f.svc.stateStore().versionLocked()
	if got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{timeout}); err != nil ||
		got.Accepted != 0 || got.Ignored != 1 || w.ack == nil || f.svc.stateStore().versionLocked() != version {
		t.Fatal("the exact duplicate did not settle without renewing the cooldown", got, err)
	}
}

func TestScopedDatagramMatchedPrivateExchangeFeedsOnlyUDPBidirectionalRank(t *testing.T) {
	for _, ipv6 := range []bool{false, true} {
		t.Run(map[bool]string{false: "ipv4", true: "ipv6"}[ipv6], func(t *testing.T) {
			f, w := scopedDatagramTest(t, ipv6)
			got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			if err != nil || got.Accepted != 1 || got.Ignored != 0 {
				t.Fatal("matched current datagram facet not admitted", got, err)
			}
			if w.ack == nil || *w.ack != w.exchange {
				t.Fatal("durable exact accepted datagram wasn't acknowledged")
			}
			attempt := datagramReceiptRead(t, f).DatagramAttempts[0]
			if attempt.FirstReplyElapsedMS != w.exchange.FirstReplyElapsedMS || attempt.QUICInitialState != w.exchange.QUICInitialState {
				t.Fatal("UDP timing or QUIC version was dropped from the persisted diagnostic", attempt)
			}
			entry := f.entry(t)
			if len(entry.snapshot.Records) != 1 || entry.snapshot.Records[0].Key.Level != routing.TargetEvidenceBidirectional || entry.snapshot.Records[0].Key.Target.Protocol != routing.TargetUDP ||
				entry.snapshot.Records[0].Summary.State != routing.TargetEvidenceAvailable || entry.snapshot.Records[0].Summary.LatencyP50MS != 0 || entry.transfer != nil || len(entry.adoptions) != 0 {
				t.Fatal("UDP was reclassified as TCP timing/transfer/application", entry)
			}
			h := f.health(t)
			rank := f.rank(t, h)
			if rank.OrderedCandidateIdentities[0] != w.facts.CandidateIdentity || h.Trial != nil || h.TransferComparison != nil {
				t.Fatal("UDP matched peer did not affect its own permitted next-association Rank", rank, h)
			}
			tcp := f.query
			tcp.Target.Identity.Protocol = routing.TargetTCP
			if _, hot := f.learner.Read(f.lease, tcp, f.clock.Load()); hot {
				t.Fatal("UDP443 evidence leaked into TCP443")
			}
			before := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
			w.ack = nil
			version := f.svc.stateStore().versionLocked()
			got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			if err != nil || got.Accepted != 0 || got.Ignored != 1 || f.svc.stateStore().versionLocked() != version || !reflect.DeepEqual(before, f.svc.stateStore().state.RuntimeScopedTargetCache) {
				t.Fatal("duplicate association reply renewed current learning", got, err)
			}
			if w.ack == nil || *w.ack != w.exchange {
				t.Fatal("exact durable duplicate lost original ACK")
			}
		})
	}
}

func TestScopedDatagramConcreteSetupFailureFeedsOnlyScopedDialCooldown(t *testing.T) {
	f, matched := scopedDatagramTest(t, false)
	facts := matched.facts
	facts.UploadBytes, facts.DownloadBytes, facts.ElapsedMS = 0, 0, 0
	facts.Kind, facts.ErrorKind = "adapter_error", "connection_refused"
	inert := &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}
	if result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{inert}); err != nil || result.Accepted != 0 || result.Ignored != 1 {
		t.Fatal("plain failure DTO recorded UDP health", result, err)
	}
	tlsOnly := &scopedDatagramSetupFailureTestWitness{enhancementLearningTestWitness: inert}
	tlsOnly.facts.ErrorKind = "hello_transport_error"
	if result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{tlsOnly}); err != nil || result.Accepted != 0 || result.Ignored != 1 || tlsOnly.settled {
		t.Fatal("TLS stream failure recorded as UDP setup health", result, err)
	}
	kinds := []string{"connection_refused", "dial_error", "dial_timeout", "network_unreachable", "connection_reset"}
	for i, kind := range kinds {
		facts.ObservedAtUnixMS = f.clock.Add(10)
		facts.StartedAtUnixMS = facts.ObservedAtUnixMS - 2
		facts.AttemptID, facts.ErrorKind = fmt.Sprintf("actual-udp-setup:%d", i), kind
		witness := &scopedDatagramSetupFailureTestWitness{
			enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts},
		}
		result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
		if err != nil || result.Accepted != 1 || result.Ignored != 0 || !witness.settled {
			t.Fatal("setup error was not recorded and settled", result, err)
		}
		witness.settled = false
		result, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
		if err != nil || result.Accepted != 0 || result.Ignored != 1 || !witness.settled {
			t.Fatal("setup retry duplicated evidence or did not settle", result, err)
		}
	}
	row := datagramReceiptRead(t, f)
	if len(row.DatagramAttempts) != len(kinds) || len(row.Evidence.Records) != 1 {
		t.Fatal("setup attempts were not retained with a single dial record", row)
	}
	for _, attempt := range row.DatagramAttempts {
		if attempt.Stage != "adapter_error" || attempt.FirstReplyElapsedMS != 0 || attempt.QUICInitialState != "" || attempt.PeerIP != "" {
			t.Fatal("setup failure fabricated an exchange", attempt)
		}
	}
	dial := row.Evidence.Records[0]
	if dial.Key.Level != routing.TargetEvidenceDial || int(dial.Summary.FailureCount) != len(kinds) || dial.Summary.CooldownUntilUnixMS <= f.clock.Load() || dial.Summary.LatencyP50MS != 0 {
		t.Fatal("setup failures did not yield scoped, zero-latency dial cooldown", dial)
	}
	health := f.health(t)
	if len(health.Health) != 1 || health.Health[0].Health.CircuitOpenUntilUnixMS != dial.Summary.CooldownUntilUnixMS ||
		health.Health[0].Health.ConnectLatencyP50MS != 0 {
		t.Fatal("datagram failure cooldown did not reach scoped rank", health)
	}
}

func TestScopedDatagramSerializedKindBytesAndUnmatchedPeersCannotMintHealth(t *testing.T) {
	for _, scenario := range []string{"DTO-only", "not-matched", "no-send", "no-reply", "wrong-attempt", "wrong-candidate", "wrong-time", "wrong-port", "wrong-family", "wrong-IP-target", "local-peer", "unknown-created", "silence-closed", "error", "tcp-labeled", "stale-source", "expired-dns"} {
		t.Run(scenario, func(t *testing.T) {
			f, w := scopedDatagramTest(t, false)
			var witness RuntimeEnhancementTargetOutcomeWitness = w
			switch scenario {
			case "DTO-only":
				wire, err := json.Marshal(w.facts)
				if err != nil {
					t.Fatal(err)
				}
				var decoded RuntimeEnhancementTargetOutcome
				if err := json.Unmarshal(wire, &decoded); err != nil {
					t.Fatal(err)
				}
				witness = &enhancementLearningTestWitness{lease: f.lease, current: true, facts: decoded}
			case "not-matched":
				w.matched = false
			case "no-send":
				w.exchange.SentBytes = 0
			case "no-reply":
				w.exchange.ReceivedBytes = 0
			case "wrong-attempt":
				w.exchange.AttemptID = "another-association"
			case "wrong-candidate":
				w.exchange.CandidateIdentity = f.query.Candidates[0].Identity
			case "wrong-time":
				w.exchange.ObservedAtUnixMS++
			case "wrong-port":
				w.exchange.PeerPort++
			case "wrong-family":
				w.facts.Query.Target.Identity.Family = routing.TargetFamilyIPv6
			case "wrong-IP-target":
				w.facts.Query.Target = routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetIPv4, Value: "183.2.172.178", Port: 443, Protocol: routing.TargetUDP, Family: routing.TargetFamilyIPv4}, Source: routing.TargetSourceIP, Confidence: routing.TargetConfidenceObserved}
			case "local-peer":
				w.exchange.PeerIP = "127.0.0.1"
			case "unknown-created":
				w.facts.Kind = "datagram_association_created"
			case "silence-closed":
				w.facts.Kind = "datagram_association_closed"
			case "error":
				w.facts.ErrorKind = "timeout"
			case "tcp-labeled":
				w.facts.Query.Target.Identity.Protocol = routing.TargetTCP
			case "stale-source":
				w.current = false
			case "expired-dns":
				w.facts.Query.Target.DNSValidUntilUnixMS = f.clock.Load()
			}
			before := f.svc.stateStore().versionLocked()
			got, err := f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
			view := f.learner.private.cache.view.Load()
			if err != nil || got.Accepted != 0 || got.Ignored != 1 || before != f.svc.stateStore().versionLocked() || view != nil && len(view.entries) != 0 || w.ack != nil {
				t.Fatal("unconfirmed datagram manufactured health/storage", got, err)
			}
		})
	}
}

func TestScopedDatagramFinalPrivateFacetLossCannotPublishPositiveHealth(t *testing.T) {
	f, w := scopedDatagramTest(t, false)
	w.stopAfter = 1 // First admission true, final pre-persistence guard false.
	version := f.svc.stateStore().versionLocked()
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	view := f.learner.private.cache.view.Load()
	if err == nil || got.Accepted != 0 || f.svc.stateStore().versionLocked() != version || view != nil && len(view.entries) != 0 || w.ack != nil {
		t.Fatal("lost private matched-exchange custody published success", got, err)
	}
}
