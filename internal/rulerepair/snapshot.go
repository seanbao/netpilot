package rulerepair

import (
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
)

type Truth string

const (
	Matches      Truth = "matches"
	DoesNotMatch Truth = "does_not_match"
	Unknown      Truth = "unknown"
)

// Predicate is an owner-projected, bounded expression from the installed rule
// objects. Opaque represents unsupported UID, inbound, geodata or compounds;
// this package does not guess their semantics from a textual rule payload.
// Provider refers to an explicitly versioned, projected provider below.
type Predicate struct {
	Kind     string      `json:"kind"` // domain, domain_suffix, ip_cidr, port, network, all, any, not, provider, match, opaque
	Value    string      `json:"value,omitempty"`
	Children []Predicate `json:"children,omitempty"`
}

type Provider struct {
	Name            string    `json:"name"`
	ContentRevision string    `json:"content_revision"`
	Predicate       Predicate `json:"predicate"`
}

type Rule struct {
	Fingerprint string    `json:"fingerprint"`
	Source      string    `json:"source"` // owner identity, not a provider URL
	Path        string    `json:"path"`
	Disposition string    `json:"disposition"` // route, reject, managed
	Predicate   Predicate `json:"predicate"`
}

type SnapshotInput struct {
	ProfileID             string `json:"profile_id"`
	ConfigurationRevision string `json:"configuration_revision"`
	ArtifactSHA256        string `json:"artifact_sha256"`
	// CapturedRulesRevision comes from the installed rule owner; it covers rule
	// order and native semantics, including those projected as opaque here.
	CapturedRulesRevision string     `json:"captured_rules_revision"`
	Rules                 []Rule     `json:"rules"`
	Providers             []Provider `json:"providers"`
}

type Snapshot struct {
	input             SnapshotInput
	identity          string
	providers         map[string]Provider
	persistentBinding string
}

func FreezeSnapshot(input SnapshotInput) (*Snapshot, error) {
	if !token(input.ProfileID, 256) || !validHash(input.ConfigurationRevision) || !validHash(input.ArtifactSHA256) || !validHash(input.CapturedRulesRevision) || len(input.Rules) == 0 || len(input.Rules) > MaxRules || len(input.Providers) > MaxProviders {
		return nil, ErrInput
	}
	// Validate depth before copying: caller-supplied pathological nesting cannot
	// consume the JSON encoder's stack or turn a read into unbounded work.
	nodes := 0
	for _, r := range input.Rules {
		if !validHash(r.Fingerprint) || !token(r.Source, 256) || !token(r.Path, 512) || (r.Disposition != "route" && r.Disposition != "reject" && r.Disposition != "managed") || !validPredicate(r.Predicate, 0, &nodes, false) {
			return nil, ErrInput
		}
	}
	for _, p := range input.Providers {
		if !token(p.Name, 256) || !validHash(p.ContentRevision) || !validPredicate(p.Predicate, 0, &nodes, true) {
			return nil, ErrInput
		}
	}
	input = clone(input)
	sort.Slice(input.Providers, func(i, j int) bool { return input.Providers[i].Name < input.Providers[j].Name })
	providers := make(map[string]Provider, len(input.Providers))
	for _, p := range input.Providers {
		if _, exists := providers[p.Name]; exists {
			return nil, ErrInput
		}
		providers[p.Name] = p
	}
	// Missing dependencies are retained as unknown for read-only explanation;
	// they can never be silently treated as an empty (nonmatching) rule set.
	s := &Snapshot{input: input, providers: providers}
	s.identity = contentHash(struct {
		Domain string
		Input  SnapshotInput
	}{"netpilot-rule-repair-snapshot-v1", input})
	s.persistentBinding = persistentSourceBindingFromInput(input)
	return s, nil
}

func (s *Snapshot) Identity() string {
	if s == nil {
		return ""
	}
	return s.identity
}
func (s *Snapshot) Input() SnapshotInput {
	if s == nil {
		return SnapshotInput{}
	}
	return clone(s.input)
}

func validPredicate(p Predicate, depth int, nodes *int, inProvider bool) bool {
	*nodes++
	if depth > 8 || *nodes > MaxPredicateNodes || len(p.Children) > 64 || len(p.Value) > 512 {
		return false
	}
	switch p.Kind {
	case "all", "any":
		if p.Value != "" || len(p.Children) < 2 {
			return false
		}
	case "not":
		if p.Value != "" || len(p.Children) != 1 {
			return false
		}
	case "match", "opaque":
		return p.Value == "" && len(p.Children) == 0
	case "provider":
		return !inProvider && token(p.Value, 256) && len(p.Children) == 0
	case "domain", "domain_suffix":
		return len(p.Children) == 0 && routing.ValidateTargetIdentity(routing.TargetIdentity{Kind: routing.TargetDomain, Value: p.Value, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}) == nil
	case "ip_cidr":
		n, err := netip.ParsePrefix(p.Value)
		return len(p.Children) == 0 && err == nil && !n.Addr().Is4In6() && n.Masked().String() == p.Value
	case "port":
		n, err := strconv.ParseUint(p.Value, 10, 16)
		return len(p.Children) == 0 && err == nil && n > 0 && strconv.FormatUint(n, 10) == p.Value
	case "network":
		return len(p.Children) == 0 && (p.Value == "tcp" || p.Value == "udp")
	default:
		return false
	}
	for _, child := range p.Children {
		if !validPredicate(child, depth+1, nodes, inProvider) {
			return false
		}
	}
	return true
}

func (s *Snapshot) evaluate(p Predicate, t Target) Truth {
	known := func(b bool) Truth {
		if b {
			return Matches
		}
		return DoesNotMatch
	}
	switch p.Kind {
	case "domain":
		return known(t.Identity.Kind == routing.TargetDomain && t.Identity.Value == p.Value)
	case "domain_suffix":
		return known(t.Identity.Kind == routing.TargetDomain && (t.Identity.Value == p.Value || strings.HasSuffix(t.Identity.Value, "."+p.Value)))
	case "ip_cidr":
		n, _ := netip.ParsePrefix(p.Value)
		a, _ := netip.ParseAddr(t.Address)
		return known(n.Contains(a))
	case "port":
		return known(strconv.Itoa(int(t.Identity.Port)) == p.Value)
	case "network":
		return known(string(t.Identity.Protocol) == p.Value)
	case "match":
		return Matches
	case "provider":
		if value, ok := s.providers[p.Value]; ok {
			return s.evaluate(value.Predicate, t)
		}
		return Unknown
	case "not":
		v := s.evaluate(p.Children[0], t)
		if v == Unknown {
			return Unknown
		}
		return known(v == DoesNotMatch)
	case "all", "any":
		// Do not shortcut past opaque conditions. A mathematically decisive
		// subexpression cannot establish the native compound's side effects.
		values := make([]Truth, len(p.Children))
		for i, c := range p.Children {
			values[i] = s.evaluate(c, t)
			if values[i] == Unknown {
				return Unknown
			}
		}
		for _, v := range values {
			if p.Kind == "all" && v == DoesNotMatch {
				return DoesNotMatch
			}
			if p.Kind == "any" && v == Matches {
				return Matches
			}
		}
		return known(p.Kind == "all")
	default:
		return Unknown
	}
}

type ShadowRow struct {
	Index           int    `json:"index"`
	Fingerprint     string `json:"fingerprint"`
	Path            string `json:"path"`
	PredicateResult Truth  `json:"predicate_result"`
	// Always false: later native rules were not run. PredicateResult is a
	// bounded counterfactual over the frozen projection, never actual matching.
	Executed bool `json:"executed"`
}

type PriorityAnalysis struct {
	MatchedIndex       int         `json:"matched_index"`
	MatchedFingerprint string      `json:"matched_fingerprint"`
	Later              []ShadowRow `json:"later"`
	Complete           bool        `json:"complete"`
}

// AnalyzePriority starts from an actual native match. It stops at the first
// unknown later condition; a UI cannot jump over that barrier to advertise a
// later direct rule as the rule which would certainly have applied.
func (s *Snapshot) AnalyzePriority(context Context, target Target, index int, fingerprint string) (PriorityAnalysis, error) {
	if s == nil || !context.valid() || context.SnapshotIdentity != s.identity {
		return PriorityAnalysis{}, ErrFence
	}
	if !target.valid() || index < 0 || index >= len(s.input.Rules) || s.input.Rules[index].Fingerprint != fingerprint {
		return PriorityAnalysis{}, ErrInput
	}
	if s.evaluate(s.input.Rules[index].Predicate, target) == DoesNotMatch {
		return PriorityAnalysis{}, ErrFence
	}
	a := PriorityAnalysis{MatchedIndex: index, MatchedFingerprint: fingerprint, Later: []ShadowRow{}, Complete: true}
	for i := index + 1; i < len(s.input.Rules); i++ {
		r := s.input.Rules[i]
		value := s.evaluate(r.Predicate, target)
		a.Later = append(a.Later, ShadowRow{Index: i, Fingerprint: r.Fingerprint, Path: r.Path, PredicateResult: value})
		if value == Unknown {
			a.Complete = false
			break
		}
	}
	return a, nil
}
