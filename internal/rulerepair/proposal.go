package rulerepair

import (
	"net/netip"
	"slices"
	"strconv"

	"github.com/seanbao/netpilot/internal/routing"
)

// RepairAuthority is separately supplied by the current policy owner. A
// diagnostic-only grant cannot populate it or widen its allowed paths. Explicit
// rejection and managed rules are always excluded even if an allow list errs.
type RepairAuthority struct {
	Context                 Context  `json:"context"`
	CanOverrideConcreteRule bool     `json:"can_override_concrete_rule"`
	AllowedPaths            []string `json:"allowed_paths"`
	ForbiddenPaths          []string `json:"forbidden_paths"`
}

type ProposalView struct {
	Identity                string    `json:"identity"`
	ProfileID               string    `json:"profile_id"`
	ConfigurationRevision   string    `json:"configuration_revision"`
	Context                 Context   `json:"context"`
	Target                  Target    `json:"target"`
	Predicate               Predicate `json:"predicate"`
	Path                    string    `json:"path"`
	InsertBeforeIndex       int       `json:"insert_before_index"`
	InsertBeforeFingerprint string    `json:"insert_before_fingerprint"`
	FailureIdentity         string    `json:"failure_identity"`
	ComparisonIdentity      string    `json:"comparison_identity"`
	VerifiedLayer           string    `json:"verified_layer"`
	CreatedUnixMS           int64     `json:"created_unix_ms"`
	ExpiresUnixMS           int64     `json:"expires_unix_ms"`
	StorageClass            string    `json:"storage_class"` // temporary_target_exception
	Status                  string    `json:"status"`        // suggested, never applied
	NewConnectionsOnly      bool      `json:"new_connections_only"`
	BusinessCompletion      string    `json:"business_completion"` // unconfirmed
}

type Proposal struct {
	view       ProposalView
	failure    *Failure
	comparison *Comparison
}

func NewProposal(s *Snapshot, failure *Failure, comparison *Comparison, authority RepairAuthority, nowMS, lifetimeMS int64) (*Proposal, error) {
	if s == nil || failure == nil || comparison == nil || comparison.failureIdentity != failure.identity {
		return nil, ErrEvidence
	}
	f := failure.input
	if authority.Context != f.Context || authority.Context.SnapshotIdentity != s.identity {
		return nil, ErrFence
	}
	if !canRepair(s, f, comparison.input.Grant.AlternativePath, authority) {
		return nil, ErrDenied
	}
	if nowMS < f.ObservedUnixMS || nowMS >= comparison.input.Grant.ExpiresUnixMS || nowMS-f.ObservedUnixMS > EvidenceLifetimeMS || nowMS < comparison.input.Alternative.FinishedUnixMS || nowMS < comparison.input.Original.FinishedUnixMS {
		return nil, ErrExpired
	}
	if lifetimeMS <= 0 || lifetimeMS > MaxRepairLifetimeMS {
		return nil, ErrInput
	}
	if nowMS > (1<<63-1)-lifetimeMS {
		return nil, ErrInput
	}
	// Precise conjunction cannot be down-converted to today's domain-only
	// RuleOverlay model. The application must use typed temporary storage and
	// an executor supporting every predicate and the insertion/revision fence.
	predicate := exactPredicate(f.Target)
	view := ProposalView{ProfileID: s.input.ProfileID, ConfigurationRevision: s.input.ConfigurationRevision, Context: f.Context, Target: f.Target, Predicate: predicate,
		Path: comparison.input.Grant.AlternativePath, InsertBeforeIndex: f.RuleIndex, InsertBeforeFingerprint: f.RuleFingerprint, FailureIdentity: failure.identity, ComparisonIdentity: comparison.identity, VerifiedLayer: comparison.verifiedLayer,
		CreatedUnixMS: nowMS, ExpiresUnixMS: nowMS + lifetimeMS, StorageClass: "temporary_target_exception", Status: "suggested", NewConnectionsOnly: true, BusinessCompletion: "unconfirmed"}
	view.Identity = proposalIdentity(view)
	return &Proposal{view: view, failure: failure, comparison: comparison}, nil
}

func exactPredicate(t Target) Predicate {
	a, _ := netip.ParseAddr(t.Address)
	children := []Predicate{}
	if t.Identity.Kind == routing.TargetDomain {
		children = append(children, Predicate{Kind: "domain", Value: t.Identity.Value})
	}
	children = append(children, Predicate{Kind: "ip_cidr", Value: netip.PrefixFrom(a, a.BitLen()).String()}, Predicate{Kind: "port", Value: strconv.Itoa(int(t.Identity.Port))}, Predicate{Kind: "network", Value: string(t.Identity.Protocol)})
	return Predicate{Kind: "all", Children: children}
}

func canRepair(s *Snapshot, f FailureInput, path string, a RepairAuthority) bool {
	if !a.CanOverrideConcreteRule || !safePath(path) || len(a.AllowedPaths) > 64 || len(a.ForbiddenPaths) > 64 || !slices.Contains(a.AllowedPaths, path) || slices.Contains(a.ForbiddenPaths, path) {
		return false
	}
	r := s.input.Rules[f.RuleIndex]
	if r.Disposition != "route" || !safePath(r.Path) || r.Predicate.Kind == "match" {
		return false
	}
	// An opaque matched expression is actual evidence for explanation but not
	// enough to generate a new rule. Missing/unknown provider dependencies block
	// application instead of assuming their conditions or lifetime semantics.
	return s.evaluate(r.Predicate, f.Target) == Matches
}

func proposalIdentity(view ProposalView) string {
	view.Identity = ""
	return contentHash(struct {
		Domain string
		View   ProposalView
	}{"netpilot-exact-rule-repair-proposal-v1", view})
}

func (p *Proposal) View() ProposalView {
	if p == nil {
		return ProposalView{}
	}
	return clone(p.view)
}

// ValidateForApply is a final in-transaction precondition, not a mutation. The
// owner must repeat it in the same serialized commit which persists an exact
// exception, its expiry, original policy and MutationRef receipt. A provider
// content change invalidates the snapshot even when config revision is stable.
// The exact reviewed identity is required; stale row numbers cannot be reused.
func (p *Proposal) ValidateForApply(s *Snapshot, current Context, authority RepairAuthority, reviewedIdentity string, nowMS int64) (ProposalView, error) {
	if p == nil || s == nil {
		return ProposalView{}, ErrInput
	}
	if current != p.view.Context || current.SnapshotIdentity != s.identity || authority.Context != current {
		return ProposalView{}, ErrFence
	}
	if reviewedIdentity != p.view.Identity || proposalIdentity(p.view) != p.view.Identity {
		return ProposalView{}, ErrFence
	}
	if nowMS < p.view.CreatedUnixMS || nowMS >= p.view.ExpiresUnixMS || nowMS >= p.comparison.input.Grant.ExpiresUnixMS || nowMS-p.failure.input.ObservedUnixMS > EvidenceLifetimeMS {
		return ProposalView{}, ErrExpired
	}
	if !canRepair(s, p.failure.input, p.view.Path, authority) {
		return ProposalView{}, ErrDenied
	}
	if p.view.InsertBeforeIndex >= len(s.input.Rules) || s.input.Rules[p.view.InsertBeforeIndex].Fingerprint != p.view.InsertBeforeFingerprint {
		return ProposalView{}, ErrFence
	}
	return p.View(), nil
}
