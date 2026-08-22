package mihomo

import (
	"context"
	"crypto/sha256"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// A real publicly confirmed session supplies all authority facets unchanged.
// Only its first genuine original error observation is scheduled under the
// actual queue mutex. No fake Current, Claim/reset, clone or business retry.
// This refused-original/SOCKS-fallback transport proves the queue protocol;
// it does not substitute for the separate real HTTP502/DIRECT or phone path.
type scopedClaimBeforeQueuePermit struct {
	*ScopedEnhancementExecution
	mu                    sync.Mutex
	originalError         *tunnel.RouteScopedTCPOutcome
	errorCallbacks        int
	queueBusyDropObserved bool
}

func (p *scopedClaimBeforeQueuePermit) ObserveRouteScopedTCPOutcome(outcome *tunnel.RouteScopedTCPOutcome) {
	if outcome.Facts().Kind != "adapter_error" {
		p.ScopedEnhancementExecution.ObserveRouteScopedTCPOutcome(outcome)
		return
	}
	p.mu.Lock()
	p.errorCallbacks++
	first := p.originalError == nil
	if first {
		p.originalError = outcome
	}
	p.mu.Unlock()
	if !first {
		p.ScopedEnhancementExecution.ObserveRouteScopedTCPOutcome(outcome)
		return
	}
	before := scopedTCPOutcomeQueue.dropped.Load()
	scopedTCPOutcomeQueue.mu.Lock()
	func() {
		defer scopedTCPOutcomeQueue.mu.Unlock()
		p.ScopedEnhancementExecution.ObserveRouteScopedTCPOutcome(outcome)
	}()
	p.mu.Lock()
	p.queueBusyDropObserved = scopedTCPOutcomeQueue.dropped.Load() == before+1
	p.mu.Unlock()
}

func TestScopedClaimBeforeQueueBusyMustAllowSameOriginalFailureDelivery(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61195)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil {
		t.Fatal(err)
	}
	collection, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), collection, nil); err != nil {
		t.Fatal(err)
	}
	set := installedScopedEnhancements.Load()
	if set == nil || len(set.sessions) != 1 {
		t.Fatal("actual installed session missing")
	}
	session := set.sessions[0]
	permit := &scopedClaimBeforeQueuePermit{ScopedEnhancementExecution: session}
	for network, lane := range session.networks {
		for index, branch := range lane.branches {
			recipe := branch.execution.RecipeObjectReferences()
			prepared, err := tunnel.PrepareRouteScopedExecution(t.Context(), permit, session.native.inspection, recipe)
			if err != nil || prepared == nil || prepared.CandidateIdentity() != branch.execution.CandidateIdentity() || prepared.Direction() != branch.execution.Direction() || prepared.Original() != branch.execution.Original() || prepared.RecipeObjectReferences() != recipe {
				t.Fatal("genuine delegated actor changed authority/recipe", err)
			}
			lane.branches[index].execution = prepared
		}
		session.networks[network] = lane
	}
	source := ruleauthority.Read()
	body, metadata, err := scopedTCPExchange(t, "scope.example")
	if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 {
		t.Fatal("one actual original failure and complete fallback body", err, len(body), socks.tcpConnects.Load())
	}
	permit.mu.Lock()
	original := permit.originalError
	callbacks, busyDrop := permit.errorCallbacks, permit.queueBusyDropObserved
	permit.mu.Unlock()
	if original == nil || callbacks != 1 || !busyDrop {
		t.Fatal("fresh original error did not reach actual queue-busy boundary", original != nil, callbacks, busyDrop)
	}
	facts := original.Facts()
	if facts.Kind != "adapter_error" || facts.ErrorKind != "connection_refused" || facts.UploadBytes != 0 || facts.DownloadBytes != 0 || original.EstablishedFlow() != nil {
		t.Fatal("actual original non-flow error custody changed")
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	var terminal *ScopedEnhancementTCPOutcome
	for _, w := range rows {
		if w.Facts().Kind == "adapter_error" {
			t.Fatal("busy queue already contained claimed original error")
		}
		if w.Facts().Kind == "transport_closed" {
			value, ok := w.(*ScopedEnhancementTCPOutcome)
			if !ok || terminal != nil {
				t.Fatal("actual fallback terminal ambiguous")
			}
			terminal = value
		}
	}
	if terminal == nil || terminal.Facts().DownloadBytes < uint64(len(body)) {
		t.Fatal("remaining genuine fallback terminal missing")
	}
	result, err := learner.Ingest(t.Context(), rows)
	if err != nil || result.Accepted != len(rows) || result.Ignored != 0 || !terminal.Facts().Flow.TerminalSettled() {
		t.Fatal("remaining real fallback receipts did not durably settle", result, err)
	}
	before := original.Facts()
	// Retry telemetry delivery of the SAME actual private receipt after queue
	// release. Never reset/clone its claim or replay the business request.
	session.ObserveRouteScopedTCPOutcome(original)
	retried := DrainScopedEnhancementTCPOutcomes(64)
	var delivered *ScopedEnhancementTCPOutcome
	for _, w := range retried {
		if w.Facts().Kind == "adapter_error" {
			value, ok := w.(*ScopedEnhancementTCPOutcome)
			if !ok || delivered != nil || value.native != original {
				t.Fatal("retry substituted or duplicated original Native receipt")
			}
			delivered = value
		}
	}
	if delivered == nil {
		t.Fatal("queue-busy claim consumed original failure before successful enqueue; same raw receipt could not be delivered")
	}
	if !reflect.DeepEqual(before, original.Facts()) {
		t.Fatal("delivery retry rewrote original facts/time/selection")
	}
	result, err = learner.Ingest(t.Context(), retried)
	if err != nil || result.Accepted != len(retried) || result.Ignored != 0 || delivered.TargetObservationPending() {
		t.Fatal("same original delivered failure was not durably ACKed", result, err)
	}
	session.ObserveRouteScopedTCPOutcome(original)
	if duplicate := DrainScopedEnhancementTCPOutcomes(64); len(duplicate) != 0 {
		t.Fatal("third identical raw observation created duplicate receipts", len(duplicate))
	}
	query := delivered.Facts().Query
	read, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile.ID, Target: &query.Target.Identity, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(read.Entries) != 1 || read.Entries[0].Transfer == nil {
		t.Fatal("original source persisted read model missing", err, len(read.Entries))
	}
	failureCount, errorAdoptions := 0, 0
	for _, record := range read.Entries[0].Evidence.Records {
		if record.Key.Level == "dial" {
			failureCount += int(record.Summary.FailureCount)
		}
	}
	for _, adoption := range read.Entries[0].Transfer.Adoptions {
		if adoption.AttemptID == facts.AttemptID && adoption.Stage == "adapter_error" {
			errorAdoptions++
		}
	}
	if failureCount != 1 || errorAdoptions != 1 || ruleauthority.Read() != source || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("original failure settlement inflated or changed authority/source", failureCount, errorAdoptions)
	}
}
