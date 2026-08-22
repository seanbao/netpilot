package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Public Admit/Preview/Confirm/collection are the production constructors.
// These witnesses are trusted Native-port mocks, not serialized source fields
// or evidence that a real proxy emitted an HTTPConnectError. Successful facts
// retain the actual Core.AdmitEstablishedFlow result; no literal flow is used.
func scopedConnectWitness(t *testing.T, f *scopedCatalogMigrationFixture, ordinal uint32,
	id string, candidate int, kind, errorKind string) *enhancementLearningTestWitness {
	t.Helper()
	q, lease := f.queries[ordinal], f.leases[ordinal]
	now := time.Now().UnixMilli()
	chain := scopedChainCustodyForTest(q.Candidates[candidate].Identity, 1)
	facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[candidate].Identity,
		AttemptID: id, Kind: kind, ErrorKind: errorKind, StartedAtUnixMS: now, ObservedAtUnixMS: now,
		NativeChain: chain}
	if kind == "transport_closed" {
		opened := cloneScopedTransferFacts(facts)
		opened.Kind, opened.StartedUnixNS, opened.ObservedUnixNS = "transport_opened", now*1_000_000, now*1_000_000
		opened.AdapterChain = chain.Metadata().AdapterChain
		opened.RequestedAddress = "203.0.113.20"
		admission := &scopedTransferTestAdmission{lease: lease, live: true, facts: opened}
		flow, err := f.learner.AdmitEstablishedFlow(admission)
		if err != nil || flow == nil || !flow.Current() {
			t.Fatal("successful branch lacked genuine original Core flow admission", err)
		}
		facts = cloneScopedTransferFacts(opened)
		facts.Kind, facts.Flow = "transport_closed", flow
		facts.ObservedUnixNS = time.Now().UnixNano()
		facts.ObservedAtUnixMS = facts.ObservedUnixNS / 1_000_000
		facts.UploadBytes, facts.DownloadBytes = 7, 11
		facts.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, StartedUnixNS: opened.StartedUnixNS,
			ObservedUnixNS: facts.ObservedUnixNS, ElapsedNS: facts.ObservedUnixNS - opened.StartedUnixNS,
			UploadEndBytes: 7, DownloadEndBytes: 11, Terminal: true}}
	}
	return &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
}

func scopedConnectOriginalPositive(t *testing.T) {
	t.Helper()
	f := scopedCatalogMigrationNew(t, nil, 0, 2)
	before := cloneStateFile(f.svc.stateStore().state)
	configBefore := runtimeConfigForMutationTest(t, f.svc, f.profile)
	witnesses := []RuntimeEnhancementTargetOutcomeWitness{
		scopedConnectWitness(t, f, 0, "connect:a:1", 0, "adapter_error", "proxy_connect_rejected"),
		scopedConnectWitness(t, f, 0, "connect:a:2", 0, "adapter_error", "proxy_connect_rejected"),
		scopedConnectWitness(t, f, 0, "connect:a:3", 1, "transport_closed", ""),
		scopedConnectWitness(t, f, 2, "connect:c:1", 0, "transport_closed", ""),
	}
	got, err := f.learner.Ingest(context.Background(), witnesses)
	if err != nil || got.Accepted != 4 || got.Ignored != 0 {
		t.Fatal("two typed CONNECT denials and two actual Core-flow receipts were not admitted", got, err)
	}
	after := f.svc.stateStore().state
	if !reflect.DeepEqual(before.MetricSamples, after.MetricSamples) || !reflect.DeepEqual(before.DecisionCache, after.DecisionCache) ||
		!reflect.DeepEqual(before.Profiles, after.Profiles) || !reflect.DeepEqual(before.RuleOverlays, after.RuleOverlays) ||
		runtimeConfigForMutationTest(t, f.svc, f.profile).ConfigurationRevision != configBefore.ConfigurationRevision {
		t.Fatal("target CONNECT failure changed global health, original rules or configuration")
	}
	cache, err := f.svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(cache.Entries) != 2 {
		t.Fatal("actual exact rule/target pairs became missing or Cartesian", cache, err)
	}
	var records, events, failures, successes, unknown int
	type targetPath struct {
		entryID string
		path    routing.BoundPathRef
	}
	pairs, attempts := map[targetPath]bool{}, map[string]bool{}
	for _, entry := range cache.Entries {
		ordinal := entry.Source.BindingOrdinal
		q, ok := f.queries[ordinal]
		if !ok || entry.Target != q.Target.Identity || entry.RecordID != f.leases[ordinal].Binding().RecordID || entry.Source.RuleFingerprint != q.RuleFingerprint {
			t.Fatal("CONNECT facts crossed original target/rule/grant", entry)
		}
		originalPath, err := routing.ScopedNativeCandidatePath(f.collection.Planning().Profile, f.collection.Planning().Generation, q.Candidates[0])
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range entry.Evidence.Records {
			records++
			pairs[targetPath{entry.ID, record.Key.Path}] = true
			for _, event := range record.Events {
				events++
				attempts[event.RequestID] = true
				switch event.Outcome {
				case routing.TargetEvidenceSuccess:
					successes++
					if event.Key.Level != routing.TargetEvidenceBidirectional || event.ConfidenceBPS != 8500 ||
						event.AttemptID != event.RequestID+":1" || (ordinal == 0 && event.RequestID != "connect:a:3") || (ordinal == 2 && event.RequestID != "connect:c:1") {
						t.Fatal("actual closed exchange was relabeled dial/TLS/HTTP/business success", event)
					}
				case routing.TargetEvidenceUnknown:
					unknown++
					if ordinal != 2 || event.AttemptID != "connect:c:1" || event.Key.Level != routing.TargetEvidenceDial || event.ConfidenceBPS != 0 || event.FailureCode != "" {
						t.Fatal("actual returned flow invented an extra attempt or promoted its unknown adapter stage", event)
					}
				}
				if event.Outcome == routing.TargetEvidenceFailure {
					failures++
					if ordinal != 0 || event.Key.Level != routing.TargetEvidenceDial || event.FailureCode != "proxy_connect_rejected" || event.ConfidenceBPS != 10_000 ||
						entry.Target.Value != "a.example" || event.Key.Path != originalPath {
						t.Fatal("explicit CONNECT denial escaped exact dial-only target/branch", event)
					}
				}
			}
			if ordinal == 0 && record.Key.Path == originalPath &&
				(record.Summary.State != routing.TargetEvidenceCooling || record.Summary.FailureCount != 2) {
				t.Fatal("two typed CONNECT rejections did not cool the exact a-target original branch", record)
			}
		}
	}
	// Three distinct target/path pairs remain sparse. The genuine c flow also
	// retains its adapter-return UNKNOWN before its separate bidirectional
	// success, so the current layer-separated projection has exactly four rows.
	if len(pairs) != 3 || records != 4 || len(attempts) != 4 || events != 5 || failures != 2 || successes != 2 || unknown != 1 {
		t.Fatal("expected three target/path pairs, four original attempts, four truthful layer rows (five stage facts), two CONNECT failures and two exchanges", len(pairs), len(attempts), records, events, failures, successes, unknown)
	}
	_, a := f.rank(t, 0)
	_, c := f.rank(t, 2)
	if a.OrderedCandidateIdentities[0] != f.queries[0].Candidates[1].Identity || a.Plan.Primary.Type != routing.PathTypeDirect ||
		c.OrderedCandidateIdentities[0] != f.queries[2].Candidates[0].Identity {
		t.Fatal("next canonical Rank failed target-local DIRECT recovery or penalized healthy c-target proxy", a, c)
	}
	// Current ACK accepted counts are not new samples. Original immutable facts,
	// event/lease counts and deadlines must survive exact replay unchanged.
	prior := cloneRuntimeEnhancementTargetCacheState(after.RuntimeScopedTargetCache)
	if _, err := f.learner.Ingest(context.Background(), witnesses); err != nil {
		t.Fatal("exact original native fact replay failed", err)
	}
	next := after.RuntimeScopedTargetCache
	if len(next.Entries) != len(prior.Entries) {
		t.Fatal("replay created an additional target pair")
	}
	for i := range prior.Entries {
		old, current := prior.Entries[i].Snapshot, next.Entries[i].Snapshot
		if !reflect.DeepEqual(old.Records, current.Records) || !reflect.DeepEqual(old.Leases, current.Leases) || old.ScopeEpoch != current.ScopeEpoch {
			t.Fatal("exact replay renewed original evidence, epoch or deadline")
		}
	}
}

func TestScopedConnectClassifierGenericAdapterErrorsStayUnknownAndDoNotMintFailure(t *testing.T) {
	f := scopedCatalogMigrationNew(t, nil, 0)
	witnesses := []RuntimeEnhancementTargetOutcomeWitness{}
	for _, label := range []string{"auth-407", "method-405", "ordinary-http-503-text", "caller-cancel", "deadline"} {
		// The Core-facing structured value is UNKNOWN dial_error. These labels
		// do not authenticate an HTTP status; only the vendor actual error gate
		// can prove that 407/405/ordinary HTTP/cancellation map here.
		witnesses = append(witnesses, scopedConnectWitness(t, f, 0, label, 0, "adapter_error", "dial_error"))
	}
	got, err := f.learner.Ingest(context.Background(), witnesses)
	if err != nil || got.Accepted != len(witnesses) || got.Ignored != 0 {
		t.Fatal("unknown original scoped adapter facts were lost", got, err)
	}
	view, err := f.svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(view.Entries) != 1 || len(view.Entries[0].Evidence.Records) != 1 {
		t.Fatal("unknown outcomes lost bounded truthful history", view, err)
	}
	record := view.Entries[0].Evidence.Records[0]
	if record.Key.Level != routing.TargetEvidenceDial || record.Summary.State != routing.TargetEvidenceUnconfirmed || record.Summary.UnknownCount != uint16(len(witnesses)) ||
		record.Summary.FailureCount != 0 || record.Summary.SuccessCount != 0 {
		t.Fatal("ambiguous typed adapter outcomes learned failure, success, TLS or HTTP", record)
	}
}
