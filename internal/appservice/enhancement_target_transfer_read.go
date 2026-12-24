package appservice

import (
	"context"
	"encoding/json"
	"slices"
	"sort"

	"github.com/seanbao/netpilot/internal/routing"
)

type RuntimeEnhancementTargetPathCandidate struct {
	Path              routing.BoundPathRef
	CandidateIdentity string
}

// Source is detached, record-bound metadata copied from the stored exact
// learning key. BindingOrdinal is not a guessed native RuleIndex. Publication
// exposes epochs/artifact hashes, never private runtime or execution tokens.
type RuntimeEnhancementTargetCacheSource struct {
	ConfigurationRevision, CatalogIdentitySHA256, RecordSHA256, ScopeSHA256 string
	RuleSpace, RuleFingerprint, OriginalAdapter                             string
	BindingOrdinal                                                          uint32
	NetworkContextID, DNSContextID                                          string
	Publication                                                             RuntimeCatalogPublication
}

// CandidateIdentity is an opaque native branch key, NOT a YAML node name.
// AdapterChain/RequestedAddress are actual observed sample facts only; absence
// or inconsistent identity is unknown, never a global name lookup.
type RuntimeEnhancementTargetTransferPathSummary struct {
	IdentityKind, CandidateIdentity, Direction string
	SampleCount, TrialSampleCount              uint32
	LowerBytesPerSecond, UpperBytesPerSecond   uint64
	FirstObservedUnixMS, LastObservedUnixMS    int64
	MinSampleDurationMS, MaxSampleDurationMS   uint64
	ConsistentIdentity                         bool
	AdapterChain                               []string
	RequestedAddress                           string
	DestinationIsFakeIP                        bool
}

type RuntimeEnhancementTargetTransferTrialSummary struct {
	IdentitySHA256, DecisionTrialIdentitySHA256, BaselineIdentity, CandidateIdentity string
	IssuedAtUnixMS, ValidUntilUnixMS                                                 int64
	MaxNewConnections, MaxConcurrentConnections, DialTimeoutMS                       uint32
}

type RuntimeEnhancementTargetTransferWithdrawal struct {
	ReasonCode, AttemptID, ComparisonIdentitySHA256 string
	ObservedAtUnixMS                                int64
}

type RuntimeEnhancementTargetTransferContinuationCohort struct {
	Source           string
	SealedGeneration uint32
	Path             RuntimeEnhancementTargetTransferPathSummary
}

type RuntimeEnhancementTargetTransferContinuation struct {
	Generation                                                           uint32
	Phase, CurrentComparisonIdentitySHA256, RequestedDestinationRelation string
	FirstRetiredAtUnixMS, ValidUntilUnixMS, ComparisonValidUntilUnixMS   int64
	Latest                                                               []RuntimeEnhancementTargetTransferContinuationCohort
	Pending                                                              []RuntimeEnhancementTargetTransferPathSummary
	LastWithdrawalIdentitySHA256                                         string
	LastWithdrawalGeneration                                             uint32
	LastWithdrawalAtUnixMS                                               int64
}

// RankBasis is the real Rank Plan.ReasonCode, not a remapped semantic label.
// Rank intent and the actual pre-business attempt lane are different facts.
// RankBasis never claims the selected actor actually ran: an ordered fallback,
// trial restoration or failed reservation is separately identified below.
type RuntimeEnhancementTargetSelectionFacts struct {
	RankBasis, ActualAttemptLane, SelectedCandidateIdentity string
	ComparisonIdentitySHA256, TrialIdentitySHA256           string
}

// These detached adoption facts come only from the existing authenticated
// native outcome queue. Stage is the original native Kind: adapter_error,
// adapter_return, transport_opened, transport_progress or transport_closed;
// none is TLS, HTTP, file completion or application success.
type RuntimeEnhancementTargetTransferAdoption struct {
	AttemptID, Stage, CandidateIdentity string
	ObservedAtUnixMS                    int64
	Selection                           RuntimeEnhancementTargetSelectionFacts
	AdapterChain                        []string
	UploadBytes, DownloadBytes          uint64
}

// Unknown is nil, not false/zero. The actual native registry owns used/active/
// remaining; issued ceilings and historical sample counts cannot derive them.
type RuntimeEnhancementTargetTransferCurrent struct {
	SourceCurrent, PermissionCurrent, ReceiptCustodyCurrent *bool
	ObservedAtUnixMS                                        int64
	Trial                                                   *RuntimeEnhancementTrialBudgetObservation
	pageChains                                              []RuntimeEnhancementTargetChainPageObservation
	// An expired account can prove its last socket closed without granting a new dial.
	contradictedInactiveTrial string
	expiredInactiveTrial      string
	expiredTrialUsed          uint32
}

type RuntimeEnhancementTrialBudgetObservation struct {
	IdentitySHA256                                           string
	ObservedAtUnixMS                                         int64
	UsedConnections, ActiveConnections, RemainingConnections *uint32
	Retired                                                  *bool
}

type RuntimeEnhancementTargetTransferEvidence struct {
	State, ComparisonIdentitySHA256, RequestedDestinationRelation string
	CreatedAtUnixMS, ValidUntilUnixMS                             int64
	HistoricalOnly                                                bool
	Paths, ReviewPaths                                            []RuntimeEnhancementTargetTransferPathSummary
	Trial                                                         *RuntimeEnhancementTargetTransferTrialSummary
	Withdrawal                                                    *RuntimeEnhancementTargetTransferWithdrawal
	ReviewContinuation                                            *RuntimeEnhancementTargetTransferContinuation
	Adoptions                                                     []RuntimeEnhancementTargetTransferAdoption
	Current                                                       *RuntimeEnhancementTargetTransferCurrent
}

// References below select existing scoped custody in a trusted in-process
// native reader. They are not an external control surface. The opaque Trial
// pointer cannot be constructed by DTO/JSON and is required for budget custody.
type RuntimeEnhancementTargetTransferCurrentRequest struct {
	CandidateWindow                                                             uint16
	ProfileID, RecordID, RecordSHA256, ScopeSHA256, CatalogIdentitySHA256       string
	Target                                                                      routing.TargetIdentity
	RuleSpace, RuleFingerprint, OriginalAdapter, NetworkContextID, DNSContextID string
	BindingOrdinal                                                              uint32
	Publication                                                                 RuntimeCatalogPublication
	ComparisonIdentitySHA256, TrialIdentitySHA256                               string
	Trial                                                                       *RuntimeEnhancementTransferTrial
	SampleChains                                                                []RuntimeEnhancementTargetChainPageRequest
}

type RuntimeEnhancementTargetTransferCurrentObservation struct {
	SourceCurrent    *bool
	ObservedAtUnixMS int64
	Trial            *RuntimeEnhancementTrialBudgetObservation
	SampleChains     []RuntimeEnhancementTargetChainPageObservation
}

const RuntimeEnhancementTargetChainPageLimit = 256

// PAGE-only opaque observation inputs. These are original retained handles,
// not serialized identities or a new execution/learning authority.
type RuntimeEnhancementTargetChainPageRequest struct {
	Custody  RuntimeEnhancementTargetNativeChainCustody
	Metadata RuntimeEnhancementTargetNativeChainMetadata
}

// PageCurrent can only withdraw a callback's positive observation. True never
// substitutes for that original known source/chain result or grants anything.
type RuntimeEnhancementTargetChainPageFence interface{ PageCurrent() bool }

type RuntimeEnhancementTargetChainPageObservation struct {
	Custody  RuntimeEnhancementTargetNativeChainCustody
	Metadata RuntimeEnhancementTargetNativeChainMetadata
	Current  *bool
	Fence    RuntimeEnhancementTargetChainPageFence
}

func (RuntimeEnhancementTargetChainPageRequest) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTargetChainPageRequest) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}
func (RuntimeEnhancementTargetChainPageObservation) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTargetChainPageObservation) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}

// The list is stable, deduplicated by original pointer AND captured metadata.
// Missing/overflow handles remain unknown, never borrowed from a namesake.
func scopedPageChainRequests(live runtimeEnhancementTargetLearningEntry) []RuntimeEnhancementTargetChainPageRequest {
	var result []RuntimeEnhancementTargetChainPageRequest
	add := func(capture runtimeScopedNativeChainCapture) {
		if capture.custody == nil || !scopedNativeChainMetadataValid(capture.metadata) {
			return
		}
		for _, row := range result {
			if sameScopedNativeChainCustody(row.Custody, capture.custody) && sameScopedSelectionChainMetadata(row.Metadata, capture.metadata) {
				return
			}
		}
		if len(result) < RuntimeEnhancementTargetChainPageLimit {
			result = append(result, RuntimeEnhancementTargetChainPageRequest{Custody: capture.custody, Metadata: cloneScopedNativeChainMetadata(capture.metadata)})
		}
	}
	for _, sample := range live.proxySetups {
		add(sample.chain)
	}
	for _, sample := range live.responseStarts {
		add(sample.chain)
	}
	keys := make([]string, 0, len(live.chainCaptures))
	for key := range live.chainCaptures {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		add(live.chainCaptures[key])
	}
	return result
}

func scopedPageChainObservations(requested []RuntimeEnhancementTargetChainPageRequest, observed []RuntimeEnhancementTargetChainPageObservation) []RuntimeEnhancementTargetChainPageObservation {
	if len(observed) > RuntimeEnhancementTargetChainPageLimit {
		return nil
	}
	var result []RuntimeEnhancementTargetChainPageObservation
	for _, expected := range requested {
		matches := 0
		var selected RuntimeEnhancementTargetChainPageObservation
		for _, row := range observed {
			if sameScopedNativeChainCustody(expected.Custody, row.Custody) && sameScopedSelectionChainMetadata(expected.Metadata, row.Metadata) {
				matches++
				selected = row
			}
		}
		if matches != 1 {
			continue
		}
		selected.Metadata = cloneScopedNativeChainMetadata(selected.Metadata)
		if selected.Current != nil {
			value := *selected.Current
			selected.Current = &value
		}
		result = append(result, selected)
	}
	return result
}

func scopedPageChainCurrent(current *RuntimeEnhancementTargetTransferCurrent, capture runtimeScopedNativeChainCapture) (value *bool) {
	defer func() {
		if recover() != nil {
			value = nil
		}
	}()
	if current == nil || capture.custody == nil {
		return nil
	}
	for _, observed := range current.pageChains {
		if !sameScopedNativeChainCustody(observed.Custody, capture.custody) || !sameScopedSelectionChainMetadata(observed.Metadata, capture.metadata) {
			continue
		}
		if observed.Current == nil {
			return nil
		}
		if !*observed.Current {
			copy := false
			return &copy // A known negative never needs a positive fence.
		}
		if observed.Fence == nil || !observed.Fence.PageCurrent() {
			return nil // Deny-only; a true fence cannot invent a known result.
		}
		copy := *observed.Current
		return &copy
	}
	return nil
}

func scopedPageMergeCurrent(source, chain *bool) *bool {
	if source != nil && !*source || chain != nil && !*chain {
		value := false
		return &value
	}
	if source == nil || chain == nil {
		return nil
	}
	value := true
	return &value
}

func scopedPageRecheckCurrent(current *RuntimeEnhancementTargetTransferCurrent, samples []runtimeScopedNativeChainCapture, source *bool) *bool {
	for _, sample := range samples {
		source = scopedPageMergeCurrent(source, scopedPageChainCurrent(current, sample))
	}
	return source
}

// Read is bounded and pure: no allocation, reserve/register/prune, Current()
// that mutates clocks/custody, renewal, disk, network, or a second event channel.
// Unknown/contended native state returns nil facets, never zero invented credit.
type RuntimeEnhancementTargetTransferCurrentReader interface {
	ReadRuntimeEnhancementTargetTransferCurrent(context.Context, RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error)
}

func (RuntimeEnhancementTargetTransferCurrentRequest) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTargetTransferCurrentRequest) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}

func scopedTransferReadSource(key runtimeEnhancementLearningKey) RuntimeEnhancementTargetCacheSource {
	return RuntimeEnhancementTargetCacheSource{ConfigurationRevision: key.Scope.ConfigurationRevision, CatalogIdentitySHA256: key.Scope.CatalogIdentitySHA256,
		RecordSHA256: key.Scope.RecordSHA256, ScopeSHA256: key.Scope.ScopeSHA256, RuleSpace: key.RuleSpace, RuleFingerprint: key.RuleFingerprint,
		OriginalAdapter: key.OriginalAdapter, BindingOrdinal: key.BindingOrdinal, NetworkContextID: key.Scope.Network.OpaqueID, DNSContextID: key.DNSContextID, Publication: key.Scope.Publication}
}

func scopedTransferReadCandidate(entry runtimeEnhancementTargetCacheStoredEntry, path routing.BoundPathRef) (routing.ScopedNativeRankCandidate, bool) {
	for _, candidate := range entry.Candidates {
		p, err := routing.ScopedNativeCandidatePath(entry.Snapshot.Scope.Profile, path.GraphGeneration, candidate)
		if err == nil && p == path {
			return candidate, true
		}
	}
	return routing.ScopedNativeRankCandidate{}, false
}

func scopedTransferReadPath(entry runtimeEnhancementTargetCacheStoredEntry, p RuntimeTargetTransferPathSummary) RuntimeEnhancementTargetTransferPathSummary {
	candidate, ok := scopedTransferReadCandidate(entry, p.Path)
	v := RuntimeEnhancementTargetTransferPathSummary{IdentityKind: "scoped_branch", SampleCount: p.SampleCount, TrialSampleCount: p.TrialSampleCount,
		LowerBytesPerSecond: p.LowerBytesPerSecond, UpperBytesPerSecond: p.UpperBytesPerSecond, FirstObservedUnixMS: p.FirstObservedUnixMS,
		LastObservedUnixMS: p.LastObservedUnixMS, MinSampleDurationMS: p.MinSampleDurationMS, MaxSampleDurationMS: p.MaxSampleDurationMS,
		ConsistentIdentity: p.ConsistentIdentity, AdapterChain: slices.Clone(p.AdapterChain), RequestedAddress: p.RequestedAddress, DestinationIsFakeIP: p.DestinationIsFakeIP}
	if ok {
		v.CandidateIdentity, v.Direction = candidate.Identity, candidate.Direction
	}
	if !v.ConsistentIdentity {
		// Statistics remain history; do not label a mixed path cohort with the
		// first sample's actual node/address. Individual stored samples remain.
		v.AdapterChain, v.RequestedAddress, v.DestinationIsFakeIP = []string{}, "", false
	}
	return v
}

// A content reference to the retained comparison, never a capability. Its
// source/key and original cohort/statistics are stable; current/read time is
// deliberately absent, and no renewal or mutation is performed to compute it.
func scopedTransferComparisonIdentity(key runtimeEnhancementLearningKey, item runtimeTransferDecision, comparison *routing.TargetTransferComparison) string {
	if comparison == nil {
		return ""
	}
	data, err := json.Marshal(struct {
		Domain               string
		Key                  runtimeEnhancementLearningKey
		Comparison           routing.TargetTransferComparison
		TrialIdentity        string
		ContinuationIdentity string
	}{Domain: "netpilot/scoped-transfer-comparison-reference/v1", Key: key, Comparison: *comparison,
		TrialIdentity: func() string {
			if item.Trial != nil {
				return item.Trial.IdentitySHA256
			}
			return ""
		}(),
		ContinuationIdentity: func() string {
			if item.ReviewContinuation != nil {
				return item.ReviewContinuation.CurrentComparisonIdentitySHA256
			}
			return ""
		}()})
	if err != nil {
		return ""
	}
	return "sha256:" + sha256Hex(data)
}

func scopedTransferReadEvidence(entry runtimeEnhancementTargetCacheStoredEntry, now int64) *RuntimeEnhancementTargetTransferEvidence {
	if entry.UDPTransfer != nil {
		return udpTransferReadEvidence(entry, now)
	}
	if entry.Transfer == nil {
		if len(entry.Adoptions) == 0 {
			return nil
		}
		return &RuntimeEnhancementTargetTransferEvidence{State: "no_qualified_samples", CreatedAtUnixMS: entry.Adoptions[0].ObservedAtUnixMS,
			ValidUntilUnixMS: scopedCacheDiagnosticUntil(entry), HistoricalOnly: true, Paths: []RuntimeEnhancementTargetTransferPathSummary{},
			ReviewPaths: []RuntimeEnhancementTargetTransferPathSummary{}, Adoptions: cloneScopedAdoptions(entry.Adoptions)}
	}
	d := entry.Transfer.Decision
	p := projectRuntimeTransferDecision(d, now)
	v := &RuntimeEnhancementTargetTransferEvidence{State: p.State, CreatedAtUnixMS: p.CreatedAtUnixMS, ValidUntilUnixMS: p.ValidUntilUnixMS,
		RequestedDestinationRelation: p.RequestedDestinationRelation, HistoricalOnly: true, Paths: []RuntimeEnhancementTargetTransferPathSummary{},
		ReviewPaths: []RuntimeEnhancementTargetTransferPathSummary{}, Adoptions: cloneScopedAdoptions(entry.Adoptions)}
	for _, path := range p.Paths {
		v.Paths = append(v.Paths, scopedTransferReadPath(entry, path))
	}
	if len(entry.Transfer.CompletedRounds) > 0 {
		// Include the real retained samples from earlier rounds without
		// counting shared incumbent copies as new independent streams.
		seen := map[string]bool{}
		var samples []runtimeTransferSample
		for _, round := range entry.Transfer.CompletedRounds {
			for _, sample := range round.Decision.Samples {
				if round.Decision.CohortInvalidatedBy != nil && round.Decision.Trial != nil && sample.Path == round.Decision.Trial.Candidate {
					continue
				}
				if !seen[sample.StreamSHA256] {
					seen[sample.StreamSHA256] = true
					samples = append(samples, sample)
				}
			}
		}
		for _, sample := range d.Samples {
			if !seen[sample.StreamSHA256] {
				samples = append(samples, sample)
			}
		}
		v.Paths = nil
		for _, path := range runtimeTransferPathSummaries(samples, d.Trial) {
			v.Paths = append(v.Paths, scopedTransferReadPath(entry, path))
		}
	}
	for _, path := range p.ReviewPaths {
		v.ReviewPaths = append(v.ReviewPaths, scopedTransferReadPath(entry, path))
	}
	if d.Trial != nil && d.Baseline != nil {
		baseline, _ := scopedTransferReadCandidate(entry, *d.Baseline)
		candidate, _ := scopedTransferReadCandidate(entry, d.Trial.Candidate)
		v.Trial = &RuntimeEnhancementTargetTransferTrialSummary{IdentitySHA256: entry.Transfer.OpaqueIdentitySHA256, DecisionTrialIdentitySHA256: d.Trial.IdentitySHA256,
			BaselineIdentity: baseline.Identity, CandidateIdentity: candidate.Identity, IssuedAtUnixMS: d.Trial.IssuedAtUnixMS, ValidUntilUnixMS: d.Trial.ValidUntilUnixMS,
			MaxNewConnections: d.Trial.MaxNewConnections, MaxConcurrentConnections: d.Trial.MaxConcurrentConnections, DialTimeoutMS: d.Trial.DialTimeoutMS}
		if v.State == "collecting" {
			if now >= d.Trial.ValidUntilUnixMS {
				v.State = "trial_expired"
			} else {
				v.State = "trial_issued"
			}
		}
	}
	if entry.Transfer.DialStoppedAtUnixMS != 0 {
		v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: entry.Transfer.DialStopKind, AttemptID: entry.Transfer.DialStopAttemptID, ObservedAtUnixMS: entry.Transfer.DialStoppedAtUnixMS}
		if v.State != "expired" {
			v.State, v.RequestedDestinationRelation = "trial_stopped", ""
		}
	} else if d.TrialStoppedBy != nil {
		v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: "early_progress_budget", ObservedAtUnixMS: d.TrialStoppedBy.StoppedAtUnixMS}
	} else if len(entry.Transfer.ChainRetirements) != 0 {
		r := entry.Transfer.ChainRetirements[0]
		v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: "actual_path_changed", AttemptID: r.AttemptID, ComparisonIdentitySHA256: r.ComparisonIdentitySHA256, ObservedAtUnixMS: r.ObservedAtUnixMS}
		if v.State != "expired" {
			v.State, v.RequestedDestinationRelation = "incomparable", ""
		}
	} else if changed := entry.Transfer.IdentityChangedBy; changed != nil {
		v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: "actual_path_changed", ObservedAtUnixMS: changed.Sample.ObservedUnixNS / 1_000_000}
		if v.State != "expired" {
			v.State, v.RequestedDestinationRelation = "incomparable", ""
		}
	} else if d.PathInvalidatedBy != nil {
		v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: "actual_path_changed", ObservedAtUnixMS: d.PathInvalidatedBy.ObservedAtUnixMS}
	} else if d.CohortInvalidatedBy != nil {
		v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: "contrary_active_progress", ObservedAtUnixMS: d.CohortInvalidatedBy.InvalidatedAtUnixMS}
	} else if d.ReviewInvalidatedBy != nil {
		v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: "review_path_changed", ObservedAtUnixMS: d.ReviewInvalidatedBy.Sample.ObservedUnixNS / 1_000_000}
	} else if d.RetiredAtUnixMS != 0 {
		v.Withdrawal = &RuntimeEnhancementTargetTransferWithdrawal{ReasonCode: "rate_advantage_lost", ObservedAtUnixMS: d.RetiredAtUnixMS}
	}
	if c := p.ReviewContinuation; c != nil {
		v.ReviewContinuation = &RuntimeEnhancementTargetTransferContinuation{Generation: c.Generation, Phase: c.Phase,
			CurrentComparisonIdentitySHA256: c.CurrentComparisonIdentitySHA256, RequestedDestinationRelation: c.RequestedDestinationRelation,
			FirstRetiredAtUnixMS: c.FirstRetiredAtUnixMS, ValidUntilUnixMS: c.ValidUntilUnixMS, ComparisonValidUntilUnixMS: c.ComparisonValidUntilUnixMS,
			Latest: []RuntimeEnhancementTargetTransferContinuationCohort{}, Pending: []RuntimeEnhancementTargetTransferPathSummary{},
			LastWithdrawalIdentitySHA256: c.LastWithdrawalIdentitySHA256, LastWithdrawalGeneration: c.LastWithdrawalGeneration, LastWithdrawalAtUnixMS: c.LastWithdrawalAtUnixMS}
		for _, cohort := range c.Latest {
			v.ReviewContinuation.Latest = append(v.ReviewContinuation.Latest, RuntimeEnhancementTargetTransferContinuationCohort{Source: cohort.Source, SealedGeneration: cohort.SealedGeneration, Path: scopedTransferReadPath(entry, cohort.Path)})
		}
		for _, pending := range c.Pending {
			v.ReviewContinuation.Pending = append(v.ReviewContinuation.Pending, scopedTransferReadPath(entry, pending))
		}
	}
	if entry.Transfer.IdentityChangedBy == nil && entry.Transfer.DialStoppedAtUnixMS == 0 && len(entry.Transfer.ChainRetirements) == 0 {
		decision, comparison := scopedTransferSelectedComparison(entry.Transfer, now)
		v.ComparisonIdentitySHA256 = scopedTransferComparisonIdentity(entry.Key, decision, comparison)
		if comparison != nil {
			v.RequestedDestinationRelation = map[routing.RequestedDestinationRelation]string{routing.TransferSameRequestedDestination: "same", routing.TransferChangedRequestedDestination: "changed", routing.TransferOriginUnobserved: "unobserved"}[comparison.RequestedDestinationRelation]
		}
	}
	return v
}

func cloneScopedAdoptions(values []RuntimeEnhancementTargetTransferAdoption) []RuntimeEnhancementTargetTransferAdoption {
	if len(values) == 0 {
		return nil
	} // Preserve Schema29's omitted empty raw shape and stable CAS/replay bytes.
	result := append([]RuntimeEnhancementTargetTransferAdoption{}, values...)
	for i := range result {
		result[i].AdapterChain = slices.Clone(result[i].AdapterChain)
	}
	return result
}

// The same frozen five-minute diagnostic budget as ordinary target evidence,
// independent of the much shorter execution/DNS window. These detached facts
// never enter the reducer or a health/trial constructor. Only a genuinely new
// admitted outcome advances its own original observation time.
func scopedAdoptionHistoryUntil(values []RuntimeEnhancementTargetTransferAdoption) int64 {
	ttl := routing.DefaultTargetEvidenceLimits().TTLMS
	until := int64(0)
	for _, value := range values {
		if value.ObservedAtUnixMS > 0 && value.ObservedAtUnixMS <= (1<<63-1)-ttl {
			until = max(until, value.ObservedAtUnixMS+ttl)
		}
	}
	return until
}

func (v RuntimeEnhancementTargetTransferAdoption) retainedAt(now int64) bool {
	ttl := routing.DefaultTargetEvidenceLimits().TTLMS
	return v.ObservedAtUnixMS > 0 && v.ObservedAtUnixMS <= now && v.ObservedAtUnixMS <= (1<<63-1)-ttl && v.ObservedAtUnixMS+ttl > now
}

func scopedAdoptionsAt(values []RuntimeEnhancementTargetTransferAdoption, now int64) []RuntimeEnhancementTargetTransferAdoption {
	kept := cloneScopedAdoptions(values)
	result := kept[:0]
	for _, value := range kept {
		if value.retainedAt(now) {
			result = append(result, value)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func scopedTransferAdoptions(previous []RuntimeEnhancementTargetTransferAdoption, facts RuntimeEnhancementTargetOutcome) []RuntimeEnhancementTargetTransferAdoption {
	if facts.Selection == nil || !validScopedSelection(*facts.Selection) || !validScopedAdoptionStage(facts.Kind) {
		return previous
	}
	value := RuntimeEnhancementTargetTransferAdoption{AttemptID: facts.AttemptID, Stage: facts.Kind, CandidateIdentity: facts.CandidateIdentity,
		ObservedAtUnixMS: facts.ObservedAtUnixMS, Selection: *facts.Selection, AdapterChain: slices.Clone(facts.AdapterChain), UploadBytes: facts.UploadBytes, DownloadBytes: facts.DownloadBytes}
	if len(facts.Windows) != 0 {
		w := facts.Windows[len(facts.Windows)-1]
		if w.UploadEndBytes < 0 || w.DownloadEndBytes < 0 {
			return previous
		}
		value.UploadBytes, value.DownloadBytes = uint64(w.UploadEndBytes), uint64(w.DownloadEndBytes)
	}
	if value.Selection.ComparisonIdentitySHA256 != "" && (value.Selection.ActualAttemptLane != "rank_selected" || value.CandidateIdentity != value.Selection.SelectedCandidateIdentity) {
		return previous
	}
	next := cloneScopedAdoptions(previous)
	for i, old := range next {
		if old.AttemptID != value.AttemptID {
			continue
		}
		if value.ObservedAtUnixMS < old.ObservedAtUnixMS || value.UploadBytes < old.UploadBytes || value.DownloadBytes < old.DownloadBytes ||
			old.CandidateIdentity != value.CandidateIdentity || old.Selection != value.Selection || !scopedAdoptionStageAdvances(old.Stage, value.Stage) {
			return previous
		}
		next[i] = value
		sort.Slice(next, func(i, j int) bool {
			if next[i].ObservedAtUnixMS != next[j].ObservedAtUnixMS {
				return next[i].ObservedAtUnixMS < next[j].ObservedAtUnixMS
			}
			return next[i].AttemptID < next[j].AttemptID
		})
		return next
	}
	next = append(next, value)
	sort.Slice(next, func(i, j int) bool {
		if next[i].ObservedAtUnixMS != next[j].ObservedAtUnixMS {
			return next[i].ObservedAtUnixMS < next[j].ObservedAtUnixMS
		}
		return next[i].AttemptID < next[j].AttemptID
	})
	if len(next) > 16 {
		next = next[len(next)-16:]
	}
	return next
}

func validScopedAdoptionStage(stage string) bool {
	switch stage {
	case "adapter_error", "adapter_return", "transport_opened", "transport_progress", "transport_closed":
		return true
	}
	return false
}

// Actual callback ordering, not lexical stage ordering. A pre-business adapter
// error is terminal for this exact attempt; a new retry needs a new native
// attempt ID. A returned adapter cannot later become a pre-business error, and
// zero-byte opened/progress events still outrank late adapter-return callbacks.
func scopedAdoptionStageAdvances(previous, next string) bool {
	if previous == next {
		return true
	}
	if previous == "adapter_error" || previous == "transport_closed" || next == "adapter_error" {
		return false
	}
	order := func(s string) int {
		switch s {
		case "adapter_return":
			return 1
		case "transport_opened":
			return 2
		case "transport_progress":
			return 3
		case "transport_closed":
			return 4
		}
		return 0
	}
	return order(previous) > 0 && order(next) > order(previous)
}

func validScopedSelection(v RuntimeEnhancementTargetSelectionFacts) bool {
	if !runtimeCatalogBoundedText(v.SelectedCandidateIdentity, 256) || v.ComparisonIdentitySHA256 != "" && !validConfigurationRevision(v.ComparisonIdentitySHA256) ||
		v.TrialIdentitySHA256 != "" && !validConfigurationRevision(v.TrialIdentitySHA256) {
		return false
	}
	if v.ComparisonIdentitySHA256 != "" && v.RankBasis != string(routing.RoutePlanReasonTargetTransfer) && v.RankBasis != string(routing.RoutePlanReasonTransferConsistency) && v.RankBasis != string(routing.RoutePlanReasonTransferBaselineRetained) {
		return false
	}
	switch routing.RoutePlanReasonCode(v.RankBasis) {
	case routing.RoutePlanReasonShortExploration, routing.RoutePlanReasonPostHelloReply, routing.RoutePlanReasonInteractionHistory, routing.RoutePlanReasonFixedPath, routing.RoutePlanReasonOnlyEligible, routing.RoutePlanReasonWeightedScore,
		routing.RoutePlanReasonPreferenceTieBreak, routing.RoutePlanReasonPreviousHysteresis, routing.RoutePlanReasonOriginalPreferred,
		routing.RoutePlanReasonTargetTransfer, routing.RoutePlanReasonTransferConsistency, routing.RoutePlanReasonTransferBaselineRetained, routing.RoutePlanReasonTransferTrial, routing.RoutePlanReasonTransferCollection, routing.RoutePlanReasonTransferTrialEnded:
	default:
		return false
	}
	switch v.ActualAttemptLane {
	case "tcp_connect_race":
		return v.RankBasis == string(routing.RoutePlanReasonOriginalPreferred) && v.ComparisonIdentitySHA256 == "" && v.TrialIdentitySHA256 == ""
	case "tls_hello_race":
		return v.ComparisonIdentitySHA256 == "" && v.TrialIdentitySHA256 == ""
	case "rank_selected", "ordered_prebusiness_fallback", "trial_candidate", "trial_restore_baseline":
		return true
	}
	return false
}

func validateScopedAdoptions(entry runtimeEnhancementTargetCacheStoredEntry) error {
	if len(entry.Adoptions) > 16 {
		return ErrRuntimeEnhancementTargetLearning
	}
	seen := map[string]bool{}
	for _, value := range entry.Adoptions {
		if !runtimeCatalogBoundedText(value.AttemptID, 256) || seen[value.AttemptID] || !validScopedAdoptionStage(value.Stage) || !validScopedSelection(value.Selection) ||
			value.ObservedAtUnixMS <= 0 || value.ObservedAtUnixMS > entry.LastUsedUnixMS || len(value.AdapterChain) > 8 {
			return ErrRuntimeEnhancementTargetLearning
		}
		seen[value.AttemptID] = true
		actual, selected := false, false
		for _, candidate := range entry.Candidates {
			actual = actual || candidate.Identity == value.CandidateIdentity
			selected = selected || candidate.Identity == value.Selection.SelectedCandidateIdentity
		}
		if !actual || !selected || value.Selection.ComparisonIdentitySHA256 != "" && (value.Selection.ActualAttemptLane != "rank_selected" || value.CandidateIdentity != value.Selection.SelectedCandidateIdentity) {
			return ErrRuntimeEnhancementTargetLearning
		}
		for _, name := range value.AdapterChain {
			if !runtimeCatalogBoundedText(name, 256) {
				return ErrRuntimeEnhancementTargetLearning
			}
		}
	}
	return nil
}

// Caller holds the Core read lock. Permission uses private Core custody only;
// native source/budget facts require the independent exact trusted reader.
// Never call a Core lease's Current() here (it writes a clock and re-enters this
// lock). A missing/contended facet is unknown, never inferred success/zero.
type runtimeScopedTransferReadSnapshot struct {
	permission                                                            bool
	accepted                                                              *runtimeCatalogAccepted
	live                                                                  runtimeEnhancementTargetLearningEntry
	anchor                                                                enhancementGrantCommittedAnchor
	anchorPresent                                                         bool
	collectionEpoch                                                       uint64
	slotEpoch                                                             uint64
	recordRevision                                                        uint64
	recordIdentity, recordConfiguration, profileContent, profileReference string
	recordExpiry                                                          int64
}

func captureScopedTransferReadSnapshotLocked(store *stateStore, key runtimeEnhancementLearningKey, now int64) runtimeScopedTransferReadSnapshot {
	snapshot := runtimeScopedTransferReadSnapshot{accepted: store.runtimeCatalogAccepted}
	if store.state.EnhancementGrants != nil {
		snapshot.collectionEpoch = store.state.EnhancementGrants.Epoch
	}
	if profile, ok := store.state.Profiles[key.Scope.ProfileID]; ok {
		snapshot.profileReference = profile.ContentRef.ContentSHA256
		if profile.Profile != nil {
			snapshot.profileContent = profile.Profile.ContentSHA256
		}
	}
	if slot, ok := enhancementRuntimeSlotLocked(store, key.Scope.ProfileID, key.Scope.RecordID); ok {
		snapshot.slotEpoch, snapshot.recordRevision, snapshot.recordIdentity, snapshot.recordConfiguration, snapshot.recordExpiry = slot.Revision, slot.Record.Revision, slot.Record.IdentitySHA256, slot.Record.Source.ConfigurationRevision, slot.Record.ExpiresAtUnixMS
	}
	if anchor, ok := store.enhancementGrantCommitted[key.Scope.RecordID]; ok && store.lifecycle == stateLifecycleOpen && !store.durabilityUncertain {
		snapshot.anchorPresent = true
		snapshot.anchor = anchor
		snapshot.anchor.Roots = slices.Clone(anchor.Roots)
		slot, valid := enhancementRuntimeAnchorCurrentLocked(store, anchor)
		snapshot.permission = valid && anchor.ProfileID == key.Scope.ProfileID && anchor.RecordSHA256 == key.Scope.RecordSHA256 && anchor.ScopeSHA256 == key.Scope.ScopeSHA256 &&
			anchor.ConfigurationRevision == key.Scope.ConfigurationRevision && anchor.Publication == key.Scope.Publication && store.state.EnhancementGrants.Epoch == key.Scope.CollectionEpoch && slot.Revision == key.Scope.SlotEpoch &&
			(slot.Record.ExpiresAtUnixMS == 0 || now < slot.Record.ExpiresAtUnixMS)
	}
	if store.scopedEnhancementLearning != nil {
		if view := store.scopedEnhancementLearning.view.Load(); view != nil {
			snapshot.live = view.entries[key]
		}
	}
	return snapshot
}

func scopedTransferReadAuthorityEqual(a, b runtimeScopedTransferReadSnapshot) bool {
	return a.permission == b.permission && a.accepted == b.accepted && a.anchorPresent == b.anchorPresent &&
		a.collectionEpoch == b.collectionEpoch && a.slotEpoch == b.slotEpoch && a.recordRevision == b.recordRevision &&
		a.recordIdentity == b.recordIdentity && a.recordConfiguration == b.recordConfiguration && a.recordExpiry == b.recordExpiry &&
		a.profileContent == b.profileContent && a.profileReference == b.profileReference &&
		(!a.anchorPresent || runtimeEnhancementExecutionAnchorMatches(a.anchor, b.anchor))
}

func readScopedTransferCurrentLocked(ctx context.Context, store *stateStore, entry runtimeEnhancementTargetCacheStoredEntry, now int64) *RuntimeEnhancementTargetTransferCurrent {
	return readScopedTransferCurrentSnapshot(ctx, captureScopedTransferReadSnapshotLocked(store, entry.Key, now), entry, now)
}

// A query captures compact Core permission/source custody while locked and
// invokes this bounded native read only after releasing Core's mutation lock.
func readScopedTransferCurrentSnapshot(ctx context.Context, snapshot runtimeScopedTransferReadSnapshot, entry runtimeEnhancementTargetCacheStoredEntry, now int64) *RuntimeEnhancementTargetTransferCurrent {
	return readScopedTransferCurrentMode(ctx, snapshot, entry, now, false)
}

// Only public PAGE projection consumes source-only sample observations. The
// exploration/control callers above retain their original full chain check.
func readScopedTransferCurrentPageSnapshot(ctx context.Context, snapshot runtimeScopedTransferReadSnapshot, entry runtimeEnhancementTargetCacheStoredEntry, now int64) *RuntimeEnhancementTargetTransferCurrent {
	return readScopedTransferCurrentMode(ctx, snapshot, entry, now, true)
}

func readScopedTransferCurrentMode(ctx context.Context, snapshot runtimeScopedTransferReadSnapshot, entry runtimeEnhancementTargetCacheStoredEntry, now int64, pageOnly bool) *RuntimeEnhancementTargetTransferCurrent {
	key := entry.Key
	v := &RuntimeEnhancementTargetTransferCurrent{ObservedAtUnixMS: now}
	permission := snapshot.permission
	v.PermissionCurrent = &permission
	live, accepted := snapshot.live, snapshot.accepted
	if accepted == nil || accepted.Publication != key.Scope.Publication || accepted.Catalog.IdentitySHA256 != key.Scope.CatalogIdentitySHA256 {
		return v
	}
	reader, ok := accepted.Reader.(RuntimeEnhancementTargetTransferCurrentReader)
	if !ok || ctx.Err() != nil {
		return v
	}
	req := RuntimeEnhancementTargetTransferCurrentRequest{CandidateWindow: key.CandidateWindow, ProfileID: key.Scope.ProfileID, RecordID: key.Scope.RecordID, RecordSHA256: key.Scope.RecordSHA256, ScopeSHA256: key.Scope.ScopeSHA256,
		CatalogIdentitySHA256: key.Scope.CatalogIdentitySHA256, Target: key.Target, RuleSpace: key.RuleSpace, RuleFingerprint: key.RuleFingerprint, BindingOrdinal: key.BindingOrdinal,
		OriginalAdapter: key.OriginalAdapter, NetworkContextID: key.Scope.Network.OpaqueID, DNSContextID: key.DNSContextID, Publication: key.Scope.Publication, Trial: live.trial}
	if pageOnly {
		req.SampleChains = scopedPageChainRequests(live)
	}
	if entry.Transfer != nil {
		req.TrialIdentitySHA256 = entry.Transfer.OpaqueIdentitySHA256
		decision, comparison := scopedTransferSelectedComparison(entry.Transfer, now)
		req.ComparisonIdentitySHA256 = scopedTransferComparisonIdentity(key, decision, comparison)
	}
	readCtx, cancel := context.WithTimeout(ctx, runtimeEnhancementExecutionCheckBudget)
	defer cancel()
	observed, err := reader.ReadRuntimeEnhancementTargetTransferCurrent(readCtx, req)
	if err != nil || readCtx.Err() != nil || observed.ObservedAtUnixMS <= 0 || observed.ObservedAtUnixMS > now+1000 || now-observed.ObservedAtUnixMS > 1000 {
		return v
	}
	if observed.SourceCurrent != nil {
		value := *observed.SourceCurrent
		v.SourceCurrent = &value
	}
	if pageOnly {
		v.pageChains = scopedPageChainObservations(req.SampleChains, observed.SampleChains)
	}
	if v.SourceCurrent != nil && *v.SourceCurrent && permission {
		suspended := live.trial != nil && live.trial.private != nil && live.trial.private.suspended.Load()
		known := true
		chainsCurrent := &known
		chainWithdrawn := scopedTransferChainWithdrawn(live)
		invalidated := chainWithdrawn
		if !invalidated {
			if pageOnly {
				for _, capture := range live.chainCaptures {
					chainsCurrent = scopedPageMergeCurrent(chainsCurrent, scopedPageChainCurrent(v, capture))
				}
			} else {
				value := scopedTransferNativeChainCustodyCurrent(live)
				chainsCurrent = &value
			}
			invalidated = chainsCurrent != nil && !*chainsCurrent
		}
		if !invalidated && live.transfer != nil {
			invalidated = live.transfer.IdentityChangedBy != nil || live.transfer.Decision.PathInvalidatedBy != nil || live.transfer.Decision.CohortInvalidatedBy != nil || live.transfer.Decision.ReviewInvalidatedBy != nil
		}
		// A pending trial can have only DIRECT baseline samples when its
		// authorized automatic backup changes. Withhold live credit if the
		// original generation cannot be reconfirmed; retain raw history.
		if !invalidated && key.AutomaticGroupSHA256 != "" && live.automaticGroupCurrent != nil && !live.automaticGroupCurrent(ctx) {
			chainsCurrent = nil
		}
		comparisonBlocked := !scopedComparisonWriteCurrent(live)
		retired := live.transfer != nil && live.transfer.Decision.RetiredAtUnixMS != 0
		authenticated := live.transferAuthenticated
		if entry.Key.Target.Protocol == routing.TargetUDP {
			authenticated = live.udpTransfer != nil && len(live.speedSamples) != 0 && live.udpTransfer.until() > now
		}
		custody := live.nativeAuthenticated && authenticated && (!suspended || retired) && !comparisonBlocked && !invalidated
		if !custody || chainsCurrent != nil {
			v.ReceiptCustodyCurrent = &custody
		}
		// An observed, spent native account can retire a contradictory challenger
		// without restoring its revoked speed evidence or exposing usable credit.
		if req.Trial == nil || observed.Trial == nil {
			return v
		}
		m, budget := req.Trial.Metadata(), *observed.Trial
		if m.IdentitySHA256 != req.TrialIdentitySHA256 || budget.IdentitySHA256 != m.IdentitySHA256 {
			return v
		}
		fresh := budget.ObservedAtUnixMS > 0 && budget.ObservedAtUnixMS <= now+1000 && now-budget.ObservedAtUnixMS <= 1000
		expired := now >= m.ValidUntilUnixMS && budget.ObservedAtUnixMS >= m.ValidUntilUnixMS
		spent := scopedTrialAccountSpent(budget, m.MaxNewConnections)
		if !pageOnly && fresh && spent && budget.ObservedAtUnixMS >= m.IssuedAtUnixMS &&
			(*budget.UsedConnections == m.MaxNewConnections || expired) && scopedCandidateContradicted(live.transfer) &&
			live.transfer.OpaqueIdentitySHA256 == m.IdentitySHA256 && now < live.transfer.ExplorationUntilUnixMS {
			chainsLive := !chainWithdrawn && chainsCurrent != nil && *chainsCurrent
			if chainsLive && live.nativeAuthenticated && live.transferAuthenticated && !comparisonBlocked &&
				(key.AutomaticGroupSHA256 == "" || live.automaticGroupCurrent != nil && live.automaticGroupCurrent(ctx)) {
				v.contradictedInactiveTrial = m.IdentitySHA256
			}
		}
		registryRetired := budget.Retired != nil && *budget.Retired
		if (!suspended && !invalidated && chainsCurrent != nil && *chainsCurrent && scopedTransferTrialUnstopped(live.transfer)) || registryRetired {
			valid := fresh && now >= m.IssuedAtUnixMS
			if budget.UsedConnections != nil {
				valid = valid && *budget.UsedConnections <= m.MaxNewConnections
			}
			if budget.ActiveConnections != nil {
				valid = valid && *budget.ActiveConnections <= m.MaxConcurrentConnections
			}
			if budget.RemainingConnections != nil {
				valid = valid && *budget.RemainingConnections <= m.MaxNewConnections
			}
			if budget.UsedConnections != nil && budget.RemainingConnections != nil {
				valid = valid && *budget.RemainingConnections <= m.MaxNewConnections-*budget.UsedConnections
			}
			if valid && custody && expired && spent && !*budget.Retired {
				v.expiredInactiveTrial = budget.IdentitySHA256
				v.expiredTrialUsed = *budget.UsedConnections
			}
			if valid && now < m.ValidUntilUnixMS {
				copyCount := func(p *uint32) *uint32 {
					if p == nil {
						return nil
					}
					x := *p
					return &x
				}
				budget.UsedConnections, budget.ActiveConnections, budget.RemainingConnections = copyCount(budget.UsedConnections), copyCount(budget.ActiveConnections), copyCount(budget.RemainingConnections)
				if budget.Retired != nil {
					retired := *budget.Retired
					budget.Retired = &retired
				}
				v.Trial = &budget
			}
		}
	}
	return v
}

// Unknown counts and never-used accounts cannot release another allowance.
func scopedTrialAccountSpent(b RuntimeEnhancementTrialBudgetObservation, max uint32) bool {
	return b.Retired != nil && b.UsedConnections != nil && *b.UsedConnections > 0 && *b.UsedConnections <= max &&
		b.ActiveConnections != nil && *b.ActiveConnections == 0 && b.RemainingConnections != nil && *b.RemainingConnections == 0
}

type RuntimeEnhancementTLSHelloRace struct {
	PrimaryCandidateIdentity, SecondaryCandidateIdentity, WinnerCandidateIdentity, WinnerAttemptID string
	ClientHelloToServerHelloUS                                                                     uint64
	ObservedAtUnixMS                                                                               int64
	UnansweredLeadMS                                                                               int64 `json:"-"` // Start offset of the later dial.
	PeerWaitLowerBoundMS                                                                           int64 `json:"-"` // From the still silent dial to the winner's complete ServerHello. Zero if unknown.
}

func retainTLSHelloRace(e runtimeEnhancementTargetLearningEntry, k runtimeEnhancementLearningKey, w RuntimeEnhancementTargetOutcomeWitness, f RuntimeEnhancementTargetOutcome, now int64) runtimeEnhancementTargetLearningEntry {
	source, ok := w.(interface {
		TargetTLSHelloRace() (RuntimeEnhancementTLSHelloRace, *RuntimeEnhancementTargetSelectionTicket)
	})
	if !ok || k.Target.Protocol != routing.TargetTCP {
		return e
	}
	r, t := source.TargetTLSHelloRace()
	backup := k.OriginalAdapter == "DIRECT" && len(e.candidates) > 1 && len(e.candidates) <= len(e.tlsComparedAt)
	retry := false
	if t == nil && backup {
		if participant, ok := w.(interface {
			TargetTLSHelloRetry() (RuntimeEnhancementTLSHelloRace, *RuntimeEnhancementTargetSelectionTicket)
		}); ok {
			r, t = participant.TargetTLSHelloRetry()
			retry = true
		}
	}
	if t == nil || t.private == nil {
		return e
	}
	p := t.private
	// The wire receipt describes the two competing sockets, in rank order.
	// A replacement can only participate within the prefix actually claimed.
	ids := p.ranked.OrderedCandidateIdentities[:p.raceCandidates.Load()]
	first, second := slices.Index(ids, r.PrimaryCandidateIdentity), slices.Index(ids, r.SecondaryCandidateIdentity)
	if p.lease != w.Lease() || p.key != k || first < 0 || second <= first ||
		r.WinnerCandidateIdentity != f.CandidateIdentity || r.WinnerCandidateIdentity != ids[first] && r.WinnerCandidateIdentity != ids[second] ||
		r.WinnerAttemptID != f.AttemptID || r.ObservedAtUnixMS < f.StartedAtUnixMS || r.ObservedAtUnixMS < p.issued || r.ObservedAtUnixMS >= p.until || r.ObservedAtUnixMS > now ||
		(r.ClientHelloToServerHelloUS == 0) != retry || r.ClientHelloToServerHelloUS > 6_000_000 || e.lastTLSHelloRace != nil && r.ObservedAtUnixMS <= e.lastTLSHelloRace.ObservedAtUnixMS {
		return e
	}
	// A cancellation cannot supply an actual loser RTT or a failure. Only
	// an original pair has a meaningful start offset. The two rounded-down
	// component durations cannot exceed their combined interval.
	if r.PeerWaitLowerBoundMS != 0 && (retry || first != 0 || second != 1 || r.WinnerCandidateIdentity != ids[1] ||
		r.UnansweredLeadMS <= 0 || r.UnansweredLeadMS > r.PeerWaitLowerBoundMS ||
		r.PeerWaitLowerBoundMS-r.UnansweredLeadMS < int64(r.ClientHelloToServerHelloUS/1000) ||
		r.PeerWaitLowerBoundMS > 6000 || r.PeerWaitLowerBoundMS > r.ObservedAtUnixMS-p.issued+1) {
		return e
	}
	// Only the two competing sockets count. Participation alone says
	// nothing about health. A later win clears the losing bit, including
	// when that winner is needed again after a change in traffic.
	if len(e.candidates) <= len(e.tlsComparedAt) && r.ObservedAtUnixMS > slices.Max(e.tlsComparedAt[:]) {
		e.backupSerial = 0
		for i, c := range e.candidates {
			if backup && c.Direction == "proxy" && !canRaceBackup(p.captures[c.Identity]) {
				e.backupSerial |= 1 << uint(i)
			}
			if c.Identity != r.PrimaryCandidateIdentity && c.Identity != r.SecondaryCandidateIdentity {
				continue
			}
			bit := uint8(1) << uint(i)
			if retry || c.Identity == r.WinnerCandidateIdentity {
				e.tlsLost &^= bit
				e.tlsRepeatLoss &^= bit
			} else {
				if !e.lostCoverageRace(i, 0, r.ObservedAtUnixMS) {
					e.tlsRepeatLoss &^= bit
				} else if e.tlsComparedAt[i] < p.issued {
					e.tlsRepeatLoss |= bit
				}
				e.tlsLost |= bit
			}
			if r.ObservedAtUnixMS-e.tlsComparedAt[i] >= shortSlowRetryMS {
				e.backupRounds[i] = 0
			}
			if e.backupRounds[i] < shortExplorationSamples {
				e.backupRounds[i]++
			}
			e.tlsComparedAt[i] = r.ObservedAtUnixMS
		}
	}
	// Multiple phases of the same socket may carry the same participation
	// record. Never turn a retry into a latency sample or a cache winner.
	if retry {
		return e
	}
	e.lastTLSHelloRace = &r
	if first == 0 && second == 1 {
		e.observeSiblingOpening(k, f.Query, p, r, now)
	}
	if first == 0 && second == 1 && r.WinnerCandidateIdentity == ids[1] && r.UnansweredLeadMS > 0 {
		e.observeDelayedWinner(r, p, f.Query.Target.DNSValidUntilUnixMS, now)
	}
	// Only the claimed native race can bind a parallel winner to its observed chain.
	if len(f.AdapterChain) > 0 && (f.Kind == "adapter_return" || f.Kind == "transport_opened") {
		f.Selection = &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(p.ranked.Plan.ReasonCode),
			ActualAttemptLane: "tls_hello_race", SelectedCandidateIdentity: r.WinnerCandidateIdentity}
		e.adopt(f)
	}
	return e
}
