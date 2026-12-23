package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestScopedPageChainControlReadKeepsOriginalFullCheckAndSingleCallback(t *testing.T) {
	// Public Core consent is real; the chain/facet below is a trusted-port
	// negative control, not proof of a Native socket or an executable actor.
	svc, learner, lease, query, base, clock := enhancementLearningFixture(t)
	key, ok := learner.private.key(lease, query, clock.Load())
	if !ok {
		t.Fatal("normal Core source key missing")
	}
	store := svc.stateStore()
	store.mu.Lock()
	snapshot := captureScopedTransferReadSnapshotLocked(store, key, clock.Load())
	store.mu.Unlock()
	custody := &pageChainPanicCustody{}
	capture := runtimeScopedNativeChainCapture{custody: custody, metadata: custody.Metadata()}
	snapshot.live.chainCaptures = map[string]runtimeScopedNativeChainCapture{"original": capture}
	reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: base, clock: clock.Load}
	accepted := *snapshot.accepted
	accepted.Reader = reader
	snapshot.accepted = &accepted // Detached read model only, never live authority.
	yes := true
	fence := &pageChainTestFence{}
	fence.current.Store(true)
	pageMode := false
	callbacks := 0
	reader.read = func(_ context.Context, request RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		callbacks++
		if request.Publication != key.Scope.Publication || request.RecordSHA256 != key.Scope.RecordSHA256 || request.Trial != nil {
			t.Fatal("original source/query pointer contract changed")
		}
		if !pageMode && len(request.SampleChains) != 0 || pageMode && (len(request.SampleChains) != 1 || request.SampleChains[0].Custody != custody) {
			t.Fatal("PAGE observations leaked into control request", pageMode)
		}
		result := RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: clock.Load()}
		if pageMode {
			result.SampleChains = []RuntimeEnhancementTargetChainPageObservation{{Custody: custody, Metadata: custody.Metadata(), Current: &yes, Fence: fence}}
		}
		return result, nil
	}
	entry := runtimeEnhancementTargetCacheStoredEntry{Key: key}
	control := readScopedTransferCurrentSnapshot(t.Context(), snapshot, entry, clock.Load())
	if callbacks != 1 || custody.calls.Load() != 1 || control.SourceCurrent == nil || !*control.SourceCurrent || control.Trial != nil {
		t.Fatal("control no longer asks its original full check/callback", callbacks, custody.calls.Load())
	}
	pageMode = true
	page := readScopedTransferCurrentPageSnapshot(t.Context(), snapshot, entry, clock.Load())
	if callbacks != 2 || custody.calls.Load() != 1 || page.SourceCurrent == nil || !*page.SourceCurrent || page.Trial != nil {
		t.Fatal("PAGE repeated full check or changed source/budget", callbacks, custody.calls.Load())
	}
}

// Trusted-port PAGE projection controls only; actual strong refs, source and
// ABA are proved separately by the Native socket integration tests.
type pageChainPanicCustody struct{ calls atomic.Int32 }

func (c *pageChainPanicCustody) NativeCurrent() bool {
	c.calls.Add(1)
	panic("PAGE must not call the full Current facet")
}
func (*pageChainPanicCustody) Metadata() RuntimeEnhancementTargetNativeChainMetadata {
	return RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"page-unit-peer"}}
}

type pageChainTestFence struct{ current atomic.Bool }

func (f *pageChainTestFence) PageCurrent() bool { return f.current.Load() }

// Explicit supported trusted-test Native facet, not a production fallback.
// Each requested private handle/metadata is checked independently of the
// overall SourceCurrent scalar. Unknown custody types remain unknown.
type scopedPageTrustedTestFence struct {
	custody  *scopedChainTestCustody
	metadata RuntimeEnhancementTargetNativeChainMetadata
}

func (f *scopedPageTrustedTestFence) PageCurrent() bool {
	return f.custody.current.Load() && sameScopedSelectionChainMetadata(f.metadata, f.custody.Metadata())
}

func scopedPageTrustedTestObservations(requested []RuntimeEnhancementTargetChainPageRequest) []RuntimeEnhancementTargetChainPageObservation {
	var result []RuntimeEnhancementTargetChainPageObservation
	for _, request := range requested {
		row := RuntimeEnhancementTargetChainPageObservation{Custody: request.Custody, Metadata: cloneScopedNativeChainMetadata(request.Metadata)}
		if custody, ok := request.Custody.(*scopedChainTestCustody); ok && sameScopedSelectionChainMetadata(request.Metadata, custody.Metadata()) {
			value := custody.current.Load() // This mock has an explicit known change.
			row.Current = &value
			row.Fence = &scopedPageTrustedTestFence{custody: custody, metadata: cloneScopedNativeChainMetadata(request.Metadata)}
		}
		result = append(result, row)
	}
	return result
}

func TestScopedPageChainExactOpaqueTriStateDoesNotCallFullCurrent(t *testing.T) {
	custody := &pageChainPanicCustody{}
	foreign := &pageChainPanicCustody{}
	metadata := custody.Metadata()
	capture := runtimeScopedNativeChainCapture{custody: custody, metadata: metadata}
	requests := scopedPageChainRequests(runtimeEnhancementTargetLearningEntry{proxySetups: []runtimeScopedProxySetup{{chain: capture}, {chain: capture}},
		responseStarts: []runtimeScopedResponseStart{{chain: capture}}})
	if len(requests) != 1 || requests[0].Custody != custody || !reflect.DeepEqual(requests[0].Metadata, metadata) {
		t.Fatal("PAGE inputs did not deduplicate exact original handle/metadata")
	}
	fence := &pageChainTestFence{}
	fence.current.Store(true)
	yes := true
	for _, mode := range []string{"known", "known-false", "missing", "unknown", "foreign", "metadata", "duplicate", "no-fence"} {
		t.Run(mode, func(t *testing.T) {
			row := RuntimeEnhancementTargetChainPageObservation{Custody: custody, Metadata: metadata, Current: &yes, Fence: fence}
			observed := []RuntimeEnhancementTargetChainPageObservation{row}
			switch mode {
			case "known-false":
				value := false
				observed[0].Current, observed[0].Fence = &value, nil
			case "missing":
				observed = nil
			case "unknown":
				observed[0].Current = nil
			case "foreign":
				observed[0].Custody = foreign
			case "metadata":
				observed[0].Metadata = RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"other-peer"}}
			case "duplicate":
				observed = append(observed, row)
			case "no-fence":
				observed[0].Fence = nil
			}
			current := &RuntimeEnhancementTargetTransferCurrent{SourceCurrent: &yes, pageChains: scopedPageChainObservations(requests, observed)}
			value := scopedPageChainCurrent(current, capture)
			if mode == "known" {
				if value == nil || !*value {
					t.Fatal("original known observation was lost")
				}
			} else if mode == "known-false" {
				if value == nil || *value {
					t.Fatal("known negative required a positive fence")
				}
			} else if value != nil {
				t.Fatal("missing/foreign/unknown observation became known", mode)
			}
		})
	}
	if custody.calls.Load() != 0 || foreign.calls.Load() != 0 {
		t.Fatal("PAGE invoked full NativeCurrent")
	}
	for _, value := range []any{requests[0], RuntimeEnhancementTargetChainPageObservation{Custody: custody, Metadata: metadata, Current: &yes, Fence: fence}} {
		if _, err := json.Marshal(value); err == nil {
			t.Fatal("opaque PAGE input/result became JSON credential")
		}
	}
}

func TestScopedPageChainThreeSamplesExpiryDenyFenceAndRankFullCurrentSeparate(t *testing.T) {
	custody := &pageChainPanicCustody{}
	metadata := custody.Metadata()
	capture := runtimeScopedNativeChainCapture{custody: custody, metadata: metadata}
	fence := &pageChainTestFence{}
	fence.current.Store(true)
	yes := true
	current := &RuntimeEnhancementTargetTransferCurrent{SourceCurrent: &yes, PermissionCurrent: &yes,
		pageChains: []RuntimeEnhancementTargetChainPageObservation{{Custody: custody, Metadata: metadata, Current: &yes, Fence: fence}}}
	live := runtimeEnhancementTargetLearningEntry{}
	for i := 0; i < 3; i++ {
		live.proxySetups = append(live.proxySetups, runtimeScopedProxySetup{CandidateIdentity: "candidate", ObservedAtUnixMS: 10, ValidUntilUnixMS: 30, chain: capture})
		live.responseStarts = append(live.responseStarts, runtimeScopedResponseStart{CandidateIdentity: "candidate", ObservedAtUnixMS: 10, ValidUntilUnixMS: 30, chain: capture})
	}
	if len(scopedProxySetupPageSamples(live, "candidate", 20, true, current)) != 3 || len(scopedResponseStartPageSamples(live, "candidate", 20, true, current)) != 3 || custody.calls.Load() != 0 {
		t.Fatal("three original PAGE samples were withdrawn or full Current invoked")
	}
	if len(scopedProxySetupPageSamples(live, "candidate", 30, true, current)) != 0 || len(scopedResponseStartPageSamples(live, "candidate", 30, true, current)) != 0 {
		t.Fatal("PAGE renewed original sample expiry")
	}
	fence.current.Store(false)
	if scopedPageChainCurrent(current, capture) != nil || scopedPageRecheckCurrent(current, []runtimeScopedNativeChainCapture{capture}, &yes) != nil ||
		len(scopedProxySetupPageSamples(live, "candidate", 20, true, current)) != 3 || len(scopedResponseStartPageSamples(live, "candidate", 20, true, current)) != 3 {
		t.Fatal("deny-only post-return fence revived a known callback result")
	}
	if len(scopedProxySetupPageSamples(live, "candidate", 30, true, current)) != 0 || len(scopedResponseStartPageSamples(live, "candidate", 30, true, current)) != 0 {
		t.Fatal("unknown chain pooled expired samples into timely PAGE median")
	}
	no := false
	current.pageChains[0].Current = &no
	if len(scopedProxySetupPageSamples(live, "candidate", 20, true, current)) != 0 || len(scopedResponseStartPageSamples(live, "candidate", 20, true, current)) != 0 {
		t.Fatal("known changed chain remained a live PAGE sample")
	}
	if custody.calls.Load() != 0 {
		t.Fatal("post-return PAGE invoked full Current")
	}
	// Existing allocation/Rank sample selection retains the original facet.
	for i := range live.proxySetups {
		if live.proxySetups[i].currentFor("candidate", 20) {
			t.Fatal("proxy timing reused a PAGE authorization")
		}
	}
	if len(scopedResponseStartSamples(live, "candidate", 20, true)) != 0 || custody.calls.Load() != 6 {
		t.Fatal("PAGE change weakened original Rank Current calls", custody.calls.Load())
	}
}

func TestScopedPageChainPublicReturnStripsOnlyPrivateHandlesBeforeFrozenClone(t *testing.T) {
	custody := &pageChainPanicCustody{}
	capture := runtimeScopedNativeChainCapture{custody: custody, metadata: custody.Metadata()}
	fence := &pageChainTestFence{}
	fence.current.Store(true)
	yes := true
	liveSamples := []runtimeScopedNativeChainCapture{capture}
	result := RuntimeEnhancementTargetCacheReadResult{CacheRevision: "unchanged", Entries: []RuntimeEnhancementTargetCacheEntry{{
		SetupPriors: []RuntimeEnhancementProxySetupPrior{{SampleCount: 3, WaitingP50MS: 42, ValidUntilUnixMS: 30,
			SourceCurrent: &yes, PermissionCurrent: &yes, EligibleForRank: &yes, pageSamples: liveSamples}},
		ResponseStartPriors: []RuntimeEnhancementResponseStartPrior{{SampleCount: 3, WaitingP50MS: 42, ValidUntilUnixMS: 30,
			SourceCurrent: &yes, PermissionCurrent: &yes, EligibleForRank: &yes, pageSamples: liveSamples}},
		Transfer: &RuntimeEnhancementTargetTransferEvidence{Current: &RuntimeEnhancementTargetTransferCurrent{ObservedAtUnixMS: 20,
			SourceCurrent: &yes, PermissionCurrent: &yes, ReceiptCustodyCurrent: &yes,
			pageChains: []RuntimeEnhancementTargetChainPageObservation{{Custody: custody, Metadata: custody.Metadata(), Current: &yes, Fence: fence}}}},
	}}}
	before, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	// Mirrors the unnamed public-return path: Entries share the detached DTO
	// backing array, so the deferred scrub also clears the returned copy.
	returned := func(value RuntimeEnhancementTargetCacheReadResult) RuntimeEnhancementTargetCacheReadResult {
		defer stripScopedCacheReadPageHandles(&value)
		return value
	}(result)
	entry := returned.Entries[0]
	if entry.SetupPriors[0].pageSamples != nil || entry.ResponseStartPriors[0].pageSamples != nil || entry.Transfer.Current.pageChains != nil {
		t.Fatal("private PAGE references escaped public DTO return")
	}
	after, err := json.Marshal(returned)
	if err != nil || string(before) != string(after) {
		t.Fatal("stripping private references changed public JSON/current/measurement fields", err)
	}
	var frozen RuntimeEnhancementTargetCacheReadResult
	if err := json.Unmarshal(after, &frozen); err != nil || !reflect.DeepEqual(returned, frozen) {
		t.Fatal("private references broke exact frozen DTO clone", err)
	}
	if len(liveSamples) != 1 || liveSamples[0].custody != custody || custody.calls.Load() != 0 {
		t.Fatal("public DTO stripping touched live custody or invoked NativeCurrent")
	}
	empty := RuntimeEnhancementTargetCacheReadResult{}
	stripScopedCacheReadPageHandles(&empty)
	if !reflect.DeepEqual(empty, RuntimeEnhancementTargetCacheReadResult{}) {
		t.Fatal("empty return changed")
	}
}
