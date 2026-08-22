package mihomo

import (
	"net/netip"
	"strconv"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Internal read-only projection. It is intentionally not exported through
// gomobile or a typed operation until an application owner supplies its exact
// profile/configuration/artifact lease. It grants no repair authority.
type ruleRepairProjection struct {
	snapshot       *rulerepair.Snapshot
	nativeRevision string
	native         tunnel.RuleRepairSnapshot
}

func captureRuleRepairProjection(profileID, configurationRevision, artifactSHA256 string) (*ruleRepairProjection, error) {
	native, err := tunnel.CaptureRuleRepairSnapshot()
	if err != nil {
		return nil, err
	}
	return projectRuleRepairSnapshot(native, profileID, configurationRevision, artifactSHA256)
}

func projectRuleRepairSnapshot(native tunnel.RuleRepairSnapshot, profileID, configurationRevision, artifactSHA256 string) (*ruleRepairProjection, error) {
	if native.Mode != "rule" {
		return nil, rulerepair.ErrUnsupported
	}
	input := rulerepair.SnapshotInput{ProfileID: profileID, ConfigurationRevision: configurationRevision, ArtifactSHA256: artifactSHA256, CapturedRulesRevision: native.Revision}
	budget := 8192
	for index, row := range native.Rules {
		if row.Index != index {
			return nil, rulerepair.ErrFence
		}
		predicate := projectInspectedPredicate(row.Inspection, &budget)
		disposition := row.AdapterDisposition
		switch disposition {
		case "missing":
			predicate = neverRule()
			disposition = "managed"
		case "managed":
			predicate = rulerepair.Predicate{Kind: "opaque"}
		case "route", "reject":
			if row.SupportsUDPKnown && !row.SupportsUDP {
				predicate = groupPredicates("all", []rulerepair.Predicate{predicate, {Kind: "network", Value: "tcp"}})
			}
		default:
			return nil, rulerepair.ErrUnsupported
		}
		input.Rules = append(input.Rules, rulerepair.Rule{Fingerprint: row.Fingerprint, Source: "mihomo:installed_top_level_rules", Path: row.OriginalAdapter, Disposition: disposition, Predicate: predicate})
	}
	for _, provider := range native.Providers {
		if provider.ContentRevision == "" {
			continue
		} // missing version remains an unresolved provider, never an empty set
		predicate := rulerepair.Predicate{Kind: "opaque"}
		if provider.UnknownReason == "" {
			children := make([]rulerepair.Predicate, 0, len(provider.Rules))
			for _, rule := range provider.Rules {
				children = append(children, projectInspectedPredicate(rule, &budget))
			}
			predicate = groupPredicates("any", children)
		}
		input.Providers = append(input.Providers, rulerepair.Provider{Name: provider.Name, ContentRevision: provider.ContentRevision, Predicate: predicate})
	}
	snapshot, err := rulerepair.FreezeSnapshot(input)
	if err != nil {
		return nil, err
	}
	return &ruleRepairProjection{snapshot: snapshot, nativeRevision: native.Revision, native: native}, nil
}

func neverRule() rulerepair.Predicate {
	return rulerepair.Predicate{Kind: "not", Children: []rulerepair.Predicate{{Kind: "match"}}}
}

func groupPredicates(kind string, children []rulerepair.Predicate) rulerepair.Predicate {
	if len(children) == 0 {
		if kind == "all" {
			return rulerepair.Predicate{Kind: "match"}
		}
		return neverRule()
	}
	if len(children) == 1 {
		return children[0]
	}
	if len(children) > 64 {
		groups := make([]rulerepair.Predicate, 0, (len(children)+63)/64)
		for start := 0; start < len(children); start += 64 {
			end := min(start+64, len(children))
			groups = append(groups, groupPredicates(kind, children[start:end]))
		}
		return groupPredicates(kind, groups)
	}
	return rulerepair.Predicate{Kind: kind, Children: children}
}

func projectInspectedPredicate(view C.RuleInspection, budget *int) rulerepair.Predicate {
	opaque := rulerepair.Predicate{Kind: "opaque"}
	if view.Disabled {
		return neverRule()
	}
	if *budget <= 0 {
		return opaque
	}
	*budget--
	if len(view.Flags) > 0 {
		return opaque
	}
	switch view.Kind {
	case "domain", "domain_suffix":
		if routing.ValidateTargetIdentity(routing.TargetIdentity{Kind: routing.TargetDomain, Value: view.Value, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}) != nil {
			return opaque
		}
	case "ip_cidr":
		p, err := netip.ParsePrefix(view.Value)
		if err != nil || p.Addr().Is4In6() || p.Masked().String() != view.Value {
			return opaque
		}
	case "port":
		p, err := strconv.ParseUint(view.Value, 10, 16)
		if err != nil || p == 0 || strconv.FormatUint(p, 10) != view.Value {
			return opaque
		}
	case "network":
		if view.Value != "tcp" && view.Value != "udp" {
			return opaque
		}
	case "provider":
		if view.Value == "" {
			return opaque
		}
	case "match":
		return rulerepair.Predicate{Kind: "match"}
	case "all", "any":
		children := make([]rulerepair.Predicate, 0, len(view.Children))
		for _, child := range view.Children {
			children = append(children, projectInspectedPredicate(child, budget))
		}
		return groupPredicates(view.Kind, children)
	case "not":
		if len(view.Children) != 1 {
			return opaque
		}
		return rulerepair.Predicate{Kind: "not", Children: []rulerepair.Predicate{projectInspectedPredicate(view.Children[0], budget)}}
	default:
		return opaque
	}
	return rulerepair.Predicate{Kind: view.Kind, Value: view.Value}
}

// ruleHitAssociation links identity only. Existing RouteResolution v1 has no
// capture revision/provider versions, so even a unique fingerprint is never
// promoted to a repair-grade RuleIndex or a FreezeFailure input. Duplicate
// identities retain every actual array position instead of inventing a winner.
type ruleHitAssociation struct {
	Status           string
	CandidateIndices []int
	RuleFingerprint  string
	RepairEligible   bool
	Reason           string
}

func (p *ruleRepairProjection) associateRuleHit(resolution tunnel.RouteResolution) ruleHitAssociation {
	out := ruleHitAssociation{Status: "unassociated", RuleFingerprint: resolution.RuleFingerprint, Reason: "native_snapshot_revision_missing"}
	if p == nil || resolution.SchemaVersion != tunnel.RouteResolutionSchemaVersion || resolution.Mode != p.native.Mode || resolution.Kind != tunnel.RouteResolutionConcreteRule {
		return out
	}
	for _, row := range p.native.Rules {
		if row.Fingerprint == resolution.RuleFingerprint && row.OriginalAdapter == resolution.OriginalAdapter && row.Inspection.Type == resolution.RuleType {
			out.CandidateIndices = append(out.CandidateIndices, row.Index)
		}
	}
	if len(out.CandidateIndices) == 1 {
		out.Status = "rule_identity_only"
	} else if len(out.CandidateIndices) > 1 {
		out.Status = "ambiguous_rule_identity"
	}
	return out
}

func (p *ruleRepairProjection) currentNativeDefinitions() bool {
	if p == nil {
		return false
	}
	current, err := tunnel.CaptureRuleRepairSnapshot()
	return err == nil && p.native.Current() && current.Revision == p.nativeRevision
}
