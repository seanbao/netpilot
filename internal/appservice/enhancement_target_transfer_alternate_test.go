package appservice

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedBusyDownloadTerminalTailDoesNotRenewHold(t *testing.T) {
	c := newCurrentScopedCollection(t, true)
	flow := c.opened(t, "early-tail", 0, nil)
	facts := flow.private.facts
	chain, ok := scopedNativeChainCapture(facts.NativeChain)
	if !ok {
		t.Fatal("no current chain")
	}
	for seq := int64(1); seq <= 2; seq++ {
		scopedTransferWindow(t, c.f.learner, flow, c.f.clock, seq, time.Second, 3<<20)
	}
	s := cloneScopedTransferStream(&flow.private.stream)
	last := s.Last.Transfer.Windows[1]
	now := last.ObservedUnixNS / 1_000_000
	facts.ObservedAtUnixMS = now + 100
	s.Last.Transfer.Windows = append(s.Last.Transfer.Windows, model.RuntimeTransferWindow{
		Terminal: true, Sequence: 3, ElapsedNS: int64(100 * time.Millisecond), StartedUnixNS: last.ObservedUnixNS,
		ObservedUnixNS:     last.ObservedUnixNS + int64(100*time.Millisecond),
		DownloadStartBytes: last.DownloadEndBytes, DownloadEndBytes: last.DownloadEndBytes + 256})
	h := recentScopedBulk(s, facts, now+100, now+20000, chain, false)
	if h == nil || h.at != now || h.until != now+10000 || recentScopedBulk(s, facts, now+10000, now+20000, chain, false) != nil {
		t.Fatal("partial close shifted activity window")
	}
	if h = recentScopedBulk(s, facts, now+100, now+250, chain, false); h == nil || h.until != now+250 {
		t.Fatal("hold must respect original DNS lifetime")
	}
	facts.CloseFailed = true
	if recentScopedBulk(s, facts, now+100, now+250, chain, false) != nil {
		t.Fatal("failed close refreshed hint")
	}
}

func TestScopedBusyDownloadSlowStartNeedsNativeProgressAtEOF(t *testing.T) {
	c := newCurrentScopedCollection(t, true)
	flow := c.opened(t, "slow-start", 0, nil)
	facts := flow.private.facts
	chain, ok := scopedNativeChainCapture(facts.NativeChain)
	if !ok {
		t.Fatal("no current chain")
	}
	scopedTransferWindow(t, c.f.learner, flow, c.f.clock, 1, time.Second, 495746)
	scopedTransferWindow(t, c.f.learner, flow, c.f.clock, 2, time.Second, 8867840)
	s := cloneScopedTransferStream(&flow.private.stream)
	last := s.Last.Transfer.Windows[1]
	at := last.ObservedUnixNS / 1_000_000
	if recentScopedBulk(s, facts, at, at+20000, chain, false) != nil {
		t.Fatal("single burst held a route")
	}
	const tail = 658 * time.Millisecond
	now := at + tail.Milliseconds()
	s.Last.State = "closed"
	s.Progress.DownloadBytes += 4970960
	s.Progress.ElapsedNS += int64(tail)
	s.Progress.Windows++
	s.Progress.Terminal = true
	s.Last.Transfer.Windows = append(s.Last.Transfer.Windows, model.RuntimeTransferWindow{
		Terminal: true, Sequence: 3, ElapsedNS: int64(tail), StartedUnixNS: last.ObservedUnixNS,
		ObservedUnixNS: last.ObservedUnixNS + int64(tail), UploadStartBytes: last.UploadEndBytes, UploadEndBytes: last.UploadEndBytes,
		DownloadStartBytes: last.DownloadEndBytes, DownloadEndBytes: s.Progress.DownloadBytes})
	facts.Kind, facts.ObservedAtUnixMS = "transport_closed", now
	facts.UploadBytes, facts.DownloadBytes = uint64(s.Progress.UploadBytes), uint64(s.Progress.DownloadBytes)
	if recentScopedBulk(s, facts, now, now+20000, chain, false) != nil {
		t.Fatal("unverified tail replaced the full window")
	}
	facts.ClosedBulkProgress = true
	if h := recentScopedBulk(s, facts, now, now+20000, chain, false); h == nil || h.until != at+10000 {
		t.Fatal("native progress not retained from the last complete window")
	}
	if _, ok := qualifyScopedClosedBulk(s, facts); ok {
		t.Fatal("temporary preference promoted to speed sample")
	}
	facts.DownloadBytes--
	if recentScopedBulk(s, facts, now, now+20000, chain, false) != nil {
		t.Fatal("mismatched close counters accepted")
	}
}

func TestScopedBusyDownloadFasterThanTwoSeconds(t *testing.T) {
	c := newCurrentScopedCollection(t, true)
	flow := c.opened(t, "fast-body", 0, nil)
	facts := flow.private.facts
	chain, ok := scopedNativeChainCapture(facts.NativeChain)
	if !ok {
		t.Fatal("no current chain")
	}
	scopedTransferWindow(t, c.f.learner, flow, c.f.clock, 1, time.Second, 701637)
	s := cloneScopedTransferStream(&flow.private.stream)
	first := s.Last.Transfer.Windows[0]
	at := first.ObservedUnixNS / 1_000_000
	const tail = 920 * time.Millisecond
	now := at + tail.Milliseconds()
	s.Last.State = "closed"
	s.Progress.DownloadBytes += 7636800
	s.Progress.ElapsedNS += int64(tail)
	s.Progress.Windows++
	s.Progress.Terminal = true
	s.Last.Transfer.Windows = append(s.Last.Transfer.Windows, model.RuntimeTransferWindow{
		Terminal: true, Sequence: 2, ElapsedNS: int64(tail), StartedUnixNS: first.ObservedUnixNS,
		ObservedUnixNS: first.ObservedUnixNS + int64(tail), UploadStartBytes: first.UploadEndBytes, UploadEndBytes: first.UploadEndBytes,
		DownloadStartBytes: first.DownloadEndBytes, DownloadEndBytes: s.Progress.DownloadBytes})
	facts.Kind, facts.ObservedAtUnixMS = "transport_closed", now
	facts.UploadBytes, facts.DownloadBytes = uint64(s.Progress.UploadBytes), uint64(s.Progress.DownloadBytes)
	check := func(want bool) {
		t.Helper()
		h := recentScopedBulk(s, facts, now, now+20000, chain, false)
		if (h != nil) != want || h != nil && h.until != at+10000 {
			t.Fatal("unexpected fast download hold", want)
		}
	}
	check(false)
	facts.ClosedDownloadActivity = true
	check(true)
	if _, ok := qualifyScopedClosedBulk(s, facts); ok {
		t.Fatal("fast transfer changed throughput sample criteria")
	}
	s.Progress.MissingWindows = true
	check(false)
	s.Progress.MissingWindows = false
	facts.CloseFailed = true
	check(false)
	facts.CloseFailed = false
	s.Progress.ElapsedNS = defaultTransferMinElapsedNS + 1
	check(false)
	facts.ClosedBulkProgress = true
	check(true)
	s.Progress.IdleWindows = 1
	check(false)
	s.Progress.IdleWindows = 0
	s.Progress.ElapsedNS = closedBulkMaxElapsedNS + 1
	check(false)
}

func TestScopedBusyDownloadRetryDoesNotReauthenticateHistory(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := newCurrentScopedCollectionWithStore(t, store, true)
	flow := c.opened(t, "terminal-retry", 0, nil)
	c.key = flow.private.key
	for i, down := range []int64{318659, 1015044, 6863084} {
		scopedTransferWindow(t, c.f.learner, flow, c.f.clock, int64(i+1), time.Second, down)
	}
	facts := scopedTransferNextFacts(flow, c.f.clock, 4, 207*time.Millisecond, 141716)
	facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
	facts.ClosedDownloadActivity = true
	facts.DownloadBytes, facts.UploadBytes = uint64(facts.Windows[0].DownloadEndBytes), uint64(facts.Windows[0].UploadEndBytes)
	witness := &enhancementLearningTestWitness{lease: c.f.lease, current: true, facts: facts}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	store.coreState.gcClock = func() time.Time {
		cancel()
		return time.Now()
	}
	_, err = c.f.learner.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{witness})
	store.coreState.gcClock = nil
	if e := c.entry(); err == nil || flow.TerminalSettled() || e.transfer == nil || e.transferAuthenticated || e.bulkActivity != nil {
		t.Fatal("interrupted commit retained live authority", err)
	}
	result, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err != nil || result.Accepted != 1 || !flow.TerminalSettled() {
		t.Fatal("original terminal did not settle", err)
	}
	if e := c.entry(); e.transferAuthenticated || e.bulkActivity == nil || e.bulkActivity.attempt != facts.AttemptID {
		t.Fatal("retry lost fresh activity or revived old history")
	}
	rank, ticket := c.prepare(t)
	if h := ticket.Health(); rank.Plan.ReasonCode != routing.RoutePlanReasonTransferCollection ||
		h.Trial != nil || h.TransferComparison != nil || h.TransferCollectionPreference == nil {
		t.Fatal("fresh transfer did not receive a bounded hold", rank.Plan.ReasonCode)
	}
	c.f.clock.Add(10000)
	c.newDNS(t, c.f.query.DNSContextID)
	_, expired := c.prepare(t)
	if h := expired.Health(); h.Trial != nil || h.TransferComparison != nil || h.TransferCollectionPreference != nil {
		t.Fatal("withdrawn samples survived expiry of the fresh hint")
	}
}

func TestScopedBusyDownloadUsesBoundedCollectionWithoutTrial(t *testing.T) {
	for _, mode := range []string{"busy", "alternate", "expired", "slow", "idle", "burst"} {
		t.Run(mode, func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f := newSelectionFixtureWithGrant(t, store, "bandwidth_first", true, false)
			defer f.svc.Close()
			f.query.Target.Identity.Value = "download.customer.com"
			f.query.SpeedDestination.Family = "ipv4"
			for i := range f.query.Candidates {
				f.query.Candidates[i].SemanticSHA256 = speedPriorHash(i)
			}
			speedTestCollection(t, &f, speedPriorHash("same underlay"))
			now := f.clock.Add(10)
			branch := f.admission.facts.CandidateChains[0]
			if mode == "alternate" {
				branch = f.admission.facts.CandidateChains[1]
			}
			facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: branch.CandidateIdentity,
				AttemptID: "early-download", Kind: "transport_opened", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now,
				StartedUnixNS: now * 1000000, ObservedUnixNS: now * 1000000, NativeChain: branch.NativeChain,
				AdapterChain: branch.NativeChain.Metadata().AdapterChain}
			flow, err := f.learner.AdmitEstablishedFlow(&scopedTransferTestAdmission{lease: f.lease, live: true, facts: facts})
			if err != nil {
				t.Fatal(err)
			}
			first, second := int64(3<<20), int64(3<<20)
			switch mode {
			case "slow":
				first, second = 64<<10, 128<<10
			case "idle":
				second = 0
			case "burst":
				first, second = 5<<20, 32<<10
			}
			scopedTransferWindow(t, f.learner, flow, f.clock, 1, time.Second, first)
			scopedTransferWindow(t, f.learner, flow, f.clock, 2, time.Second, second)
			if mode == "expired" {
				f.clock.Add(10000)
			}
			r, ticket := f.prepare(t)
			h := ticket.Health()
			wantHold := mode == "busy" || mode == "alternate"
			if (h.TransferCollectionPreference != nil) != wantHold || h.TransferComparison != nil || h.Trial != nil ||
				len(r.OrderedCandidateIdentities) < 2 || r.OrderedCandidateIdentities[0] != facts.CandidateIdentity {
				t.Fatal("partial body gained transfer authority or changed the normal order")
			}
			_, claim := ticket.ClaimTLSHelloRace(t.Context(), tlsHelloTestCandidates(ticket))
			if (claim == nil) != wantHold || (r.Plan.ReasonCode == routing.RoutePlanReasonTransferCollection) != wantHold {
				t.Fatal("unexpected race suppression", mode)
			}
			if wantHold {
				if !ticket.Current() || ticket.private.until > h.TransferCollectionPreference.ValidUntilUnixMS {
					t.Fatal("unbounded collection ticket")
				}
				b := f.lease.Binding()
				page := &RuntimeTargetEvidencePage{ProfileID: b.ProfileID, ConfigurationRevision: b.ConfigurationRevision, TransferControl: &RuntimeTargetTransferControl{}}
				payload := transferControlPayloadForTest(page, f.query.Target.Identity, true)
				at := time.UnixMilli(f.clock.Load())
				cmd := mutationRequestForTest(t, at, 937012, CoreMutationSetRuntimeTargetTransferPaused, payload)
				out, err := f.svc.executeCoreMutationAt(t.Context(), cmd, at)
				if err != nil || out.State != MutationStateCommitted || ticket.Current() {
					t.Fatal("collection ticket remained usable after pause", err)
				}
			}
		})
	}
}

func TestScopedTransferAlternateFirstCanStillCompareOriginal(t *testing.T) {
	for _, direct := range []bool{true, false} {
		t.Run(fmt.Sprintf("direct-baseline-%t", direct), func(t *testing.T) {
			c := newCurrentScopedCollection(t, direct)
			// A latency winner can be the first connection that carries a body.
			c.stream(t, "first-alternate", 1, nil, 128<<10)
			until := c.entry().transfer.Decision.ValidUntilUnixMS
			c.newDNS(t, c.f.query.DNSContextID)
			for i := range 3 {
				rank, ticket := c.prepare(t)
				h := ticket.Health()
				if h.TransferCollectionPreference == nil || h.Trial != nil || h.TransferComparison != nil ||
					rank.OrderedCandidateIdentities[0] != c.f.query.OriginalCandidateIdentity {
					t.Fatalf("download %d could not collect original baseline", i+1)
				}
				c.stream(t, fmt.Sprintf("original-%d", i), 0, nil, 64<<10)
			}
			_, ticket := c.prepare(t)
			trial := ticket.Health().Trial
			if trial == nil || trial.Metadata().MaxNewConnections != 3 || trial.Metadata().MaxConcurrentConnections != 1 {
				t.Fatal("missing or expanded trial allowance")
			}
			c.newDNS(t, c.f.query.DNSContextID)
			// A passive stream between tagged streams cannot count against
			// the challenger or be promoted as one of its measurements.
			c.stream(t, "trial-1", 1, trial, 512<<10)
			c.stream(t, "ordinary-alternate", 1, nil, 128<<10)
			c.stream(t, "trial-2", 1, trial, 512<<10)
			_, partial := c.prepare(t)
			if h := partial.Health(); h.TransferComparison != nil || h.TransferTrialPreference == nil || h.Trial != trial {
				t.Fatal("ordinary download counted toward the trial or changed its allowance")
			}
			c.newDNS(t, c.f.query.DNSContextID)
			c.stream(t, "trial-3", 1, trial, 512<<10)
			rank, done := c.prepare(t)
			cmp := done.Health().TransferComparison
			if cmp == nil || cmp.BaselineSamples != 3 || cmp.CandidateSamples != 3 ||
				cmp.CandidateLowerBPS != 512<<10 || cmp.BaselineUpperBPS != 64<<10 ||
				rank.OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity ||
				c.entry().transfer.Decision.ValidUntilUnixMS != until {
				t.Fatalf("missing clean six-stream comparison within original lifetime: %+v", cmp)
			}
		})
	}
}

func TestScopedTransferAlternateFirstDoesNotReviveFailedOriginal(t *testing.T) {
	c := newCurrentScopedCollection(t, true)
	c.stream(t, "successful-fallback", 1, nil, 128<<10)
	for i := range 2 {
		enhancementLearningIngest(t, c.f.learner, c.f.lease, c.f.query, c.f.clock, fmt.Sprintf("failure-%d", i),
			c.f.query.OriginalCandidateIdentity, "adapter_error", "connection_refused")
	}
	rank, ticket := c.prepare(t)
	if rank.OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity || ticket.Health().Trial != nil {
		t.Fatal("collection preference displaced the healthy fallback")
	}
}

func TestScopedTransferAlternateFirstRetainsMismatchedIdentity(t *testing.T) {
	f := newLegacyPositiveScopedTransfer(t, nil, true)
	f.stream(t, "alternate", 1, nil, "198.51.100.2", false, nil, 128<<10)
	for i := range 3 {
		f.stream(t, fmt.Sprintf("original-%d", i), 0, nil, "198.51.100.1", false, nil, 64<<10)
	}
	trial := f.health(t).Trial
	if trial == nil {
		t.Fatal("original baseline did not qualify")
	}
	for i := range 3 {
		f.stream(t, fmt.Sprintf("trial-%d", i), 1, trial, "198.51.100.1", false, nil, 512<<10)
	}
	if f.health(t).TransferComparison != nil {
		t.Fatal("a different requested address was silently removed from the cohort")
	}
}
