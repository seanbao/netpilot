package appservice

import (
	"fmt"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Current public rule review/confirmation and opaque Core factories over the
// existing trusted Native port. These are Core/DNS provenance tests, not real
// resolver, Native socket, Android TUN or website-completion proof.
func scopedHostsFixture(t *testing.T) *defaultScopedTransferFixture {
	t.Helper()
	f := newDefaultScopedTransfer(t, nil, 0, false)
	f.query.Target.Source = routing.TargetSourceHosts
	f.query.Target.Confidence = routing.TargetConfidenceCorroborated
	f.query.Target.DNSValidUntilUnixMS = f.clock.Load() + 10_000
	return f
}

func scopedHostsIngest(t *testing.T, f *defaultScopedTransferFixture, id string, candidate int, kind string) RuntimeEnhancementTargetOutcome {
	t.Helper()
	at := f.clock.Add(10)
	facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[candidate].Identity,
		AttemptID: id, Kind: kind, StartedAtUnixMS: at - 5, ObservedAtUnixMS: at}
	if kind == "adapter_error" {
		facts.ErrorKind = "proxy_connect_rejected"
	}
	if kind == "transport_closed" {
		facts.UploadBytes, facts.DownloadBytes = 7, 11
	}
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts},
	})
	if err != nil || got.Accepted != 1 || got.Ignored != 0 {
		t.Fatal("current authenticated hosts fact did not enter scoped learning", got, err)
	}
	return facts
}

func currentScopedHostsDomainAndRank(t *testing.T) {
	t.Helper()
	f := scopedHostsFixture(t)
	deadline := f.query.Target.DNSValidUntilUnixMS
	scopedHostsIngest(t, f, "hosts:failed:1", 0, "adapter_error")
	scopedHostsIngest(t, f, "hosts:failed:2", 0, "adapter_error")
	scopedHostsIngest(t, f, "hosts:returned-unknown", 1, "adapter_return")
	// A returned object remains unknown. Actual bidirectional facts separately
	// establish path availability, never a TCP/TLS/HTTP or file success claim.
	scopedHostsIngest(t, f, "hosts:winner-two-way", 1, "transport_closed")
	entry := f.entry(t)
	for _, record := range entry.snapshot.Records {
		if record.Key.Target != f.query.Target.Identity || record.Summary.ValidUntilUnixMS > deadline {
			t.Fatal("hosts domain identity or original DNS deadline changed", record)
		}
		for _, event := range record.Events {
			if event.Target.Source != routing.TargetSourceHosts || event.Target.Confidence != routing.TargetConfidenceCorroborated || event.Target.DNSValidUntilUnixMS != deadline || event.ValidUntilUnixMS > deadline {
				t.Fatal("Core erased or renewed original hosts provenance", event)
			}
		}
	}
	admission := &selectionTestAdmission{lease: f.lease,
		facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: f.query}}
	admission.current.Store(true)
	for _, candidate := range f.query.Candidates {
		admission.facts.CandidateChains = append(admission.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{
			CandidateIdentity: candidate.Identity, NativeChain: scopedChainCustodyForTest(candidate.Identity, 1)})
	}
	rank, ticket, err := f.learner.PrepareSelection(t.Context(), admission)
	if err != nil || ticket == nil || !ticket.Current() {
		t.Fatal("current scoped single decision/ticket did not use hosts health", err)
	}
	if rank.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity || rank.Plan.ValidUntilUnixMS > deadline {
		t.Fatal("same scoped hosts target did not choose available permitted path within DNS expiry", rank)
	}
	f.clock.Store(deadline + 1)
	if ticket.Current() {
		t.Fatal("original DNS ticket remained current after its lease expired")
	}
	if _, ok := f.learner.Read(f.lease, f.query, f.clock.Load()); ok {
		t.Fatal("expired hosts deadline renewed current health")
	}
	version := f.svc.stateStore().versionLocked()
	facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[1].Identity, AttemptID: "hosts:late-old-source",
		Kind: "adapter_return", StartedAtUnixMS: deadline - 1, ObservedAtUnixMS: deadline + 1}
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}})
	if err != nil || got.Accepted != 0 || got.Ignored != 1 || f.svc.stateStore().versionLocked() != version {
		t.Fatal("late original hosts fact revived expired learning", got, err)
	}
}

func currentScopedHostsExpiredRealIP(t *testing.T) {
	t.Helper()
	for _, confidence := range []string{"corroborated", "expired", "conflicted"} {
		t.Run(confidence, func(t *testing.T) {
			f := scopedHostsFixture(t)
			const address = "183.2.172.177"
			input := routing.TargetInput{Hostname: f.query.Target.Identity.Value, DestinationIP: address, Port: f.query.Target.Identity.Port,
				Protocol: routing.TargetTCP, Source: routing.TargetSourceHosts, Confidence: routing.TargetConfidence(confidence),
				DNSValidUntilUnixMS: f.clock.Load(), NowUnixMS: f.clock.Load() + 1}
			// The actual current IP fallback is independently normalized; a
			// conflicted/untrusted host is omitted rather than guessed from its IP.
			if confidence != "corroborated" {
				if _, err := routing.NormalizeTarget(input); err == nil {
					t.Fatal("untrusted hosts spelling silently became domain authority")
				}
				input.Hostname, input.Source, input.Confidence, input.DNSValidUntilUnixMS = "", routing.TargetSourceIP, routing.TargetConfidenceObserved, 0
			}
			target, err := routing.NormalizeTarget(input)
			if err != nil || target.Identity.Kind != routing.TargetIPv4 || target.Identity.Value != address || target.Source != routing.TargetSourceIP || target.DNSValidUntilUnixMS != 0 {
				t.Fatal("expired/untrusted host acquired domain identity or lost real IP", target, err)
			}
			f.query.Target = target
			scopedHostsIngest(t, f, "expired-hosts:ip-only", 1, "adapter_return")
			for _, record := range f.entry(t).snapshot.Records {
				if record.Key.Target.Kind != routing.TargetIPv4 {
					t.Fatal("expired hosts mapping retained domain learning")
				}
				for _, event := range record.Events {
					if event.Target.Source != routing.TargetSourceIP || event.Target.DNSValidUntilUnixMS != 0 {
						t.Fatal("actual real-IP fact borrowed expired hosts lease")
					}
				}
			}
		})
	}
}

func currentScopedHostsInvalidFacts(t *testing.T) {
	t.Helper()
	kinds := []string{"expires-at-settlement", "expires-during-dial", "observed-cannot-invent-lease", "negative-deadline"}
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			f := scopedHostsFixture(t)
			at := f.clock.Add(10)
			q := f.query
			switch kind {
			case "expires-at-settlement":
				q.Target.DNSValidUntilUnixMS = at
			case "expires-during-dial":
				q.Target.DNSValidUntilUnixMS = at - 3
			case "observed-cannot-invent-lease":
				q.Target.Confidence = routing.TargetConfidenceObserved
			case "negative-deadline":
				q.Target.DNSValidUntilUnixMS = -1
			}
			facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[1].Identity, AttemptID: fmt.Sprint("hosts-invalid:", kind), Kind: "adapter_return", StartedAtUnixMS: at - 5, ObservedAtUnixMS: at}
			before := f.svc.stateStore().versionLocked()
			got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}})
			view := f.learner.private.cache.view.Load()
			if err != nil || got.Accepted != 0 || got.Ignored != 1 || f.svc.stateStore().versionLocked() != before || view != nil && len(view.entries) != 0 {
				t.Fatal("inadmissible hosts evidence learned target or changed storage", got, err)
			}
		})
	}
}
