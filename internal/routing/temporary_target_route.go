package routing

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"slices"
	"strings"
)

const (
	TemporaryTargetRouteSchemaVersion      uint32 = 1
	DefaultTemporaryTargetRouteSeconds     uint32 = 15 * 60
	MaxTemporaryTargetRouteLifetimeMS      int64  = 30 * 60 * 1000
	MaxTemporaryTargetRoutes                      = 16
	MaxTemporaryTargetVerifiedAddresses           = 8
	MaxTemporaryTargetRouteBytes                  = 16 * 1024
	MaxTemporaryTargetRouteCollectionBytes        = 256 * 1024
)

var (
	ErrInvalidTemporaryTargetRoute  = errors.New("temporary target route: invalid input")
	ErrTemporaryTargetRouteFence    = errors.New("temporary target route: authority or identity differs")
	ErrTemporaryTargetRouteExpired  = errors.New("temporary target route: outside absolute validity")
	ErrTemporaryTargetRouteConflict = errors.New("temporary target route: duplicate or overlapping scope")
	ErrTemporaryTargetRouteCapacity = errors.New("temporary target route: capacity exceeded")
)

type TemporaryTargetRouteMode string

const TemporaryTargetExclusivePath TemporaryTargetRouteMode = "exclusive_path"

// Exactly one arm must be present. Domain/address conjunction is deliberately
// distinct from a domain target: neither an IP-only flow nor another domain
// sharing the address may stand in for it.
type TemporaryTargetMatchScope struct {
	ExactTarget                *TargetIdentity                 `json:"exact_target,omitempty"`
	DomainAndVerifiedAddresses *TemporaryTargetDomainAddresses `json:"domain_and_verified_addresses,omitempty"`
}

type TemporaryTargetDomainAddresses struct {
	Target    TargetIdentity                   `json:"target"`
	Addresses []TemporaryTargetVerifiedAddress `json:"addresses"`
}

// A hash binds a retained verification reference; it does not authenticate it.
// Core must independently join each reference to this exact source, target,
// selected path and actual address. The pure model performs no I/O or probing.
type TemporaryTargetVerifiedAddress struct {
	Address                    string `json:"address"`
	VerificationIdentitySHA256 string `json:"verification_identity_sha256"`
	VerifiedAtUnixMS           int64  `json:"verified_at_unix_ms"`
	// Admission-time validity of historical verification, not the lifetime of
	// the directive or a replacement for EACH flow's current DNS provenance.
	ValidUntilUnixMS int64 `json:"valid_until_unix_ms"`
}

type TemporaryTargetRuleBinding struct {
	RuleSpace       string             `json:"rule_space"`
	RuleIndex       uint32             `json:"rule_index"`
	RuleIndexKnown  bool               `json:"rule_index_known"`
	RuleFingerprint string             `json:"rule_fingerprint"`
	ResolutionKind  RuleResolutionKind `json:"resolution_kind"`
	OriginalPath    BoundPathRef       `json:"original_path"`
}

// All fields are values. Learning scope/target epochs intentionally do not
// occur here: clearing learning must not create, revoke or renew a directive.
type TemporaryTargetRouteAuthority struct {
	Source                RouteCatalogSource         `json:"source"`
	CatalogIdentitySHA256 string                     `json:"catalog_identity_sha256"`
	GraphSHA256           string                     `json:"graph_sha256"`
	GraphGeneration       uint64                     `json:"graph_generation"`
	PolicySHA256          string                     `json:"policy_sha256"`
	Network               NetworkContext             `json:"network"`
	Rule                  TemporaryTargetRuleBinding `json:"rule"`
	ConstraintSHA256      string                     `json:"constraint_sha256"`
}

// Context is supplied by the trusted Core/native composition, never by an
// editable request body. Validation is not proof of native publication/issuance.
type TemporaryTargetRouteContext struct {
	Graph      PathGraph
	Policy     CanonicalPolicySpec
	Catalog    RouteCatalog
	Network    NetworkContext
	Constraint RuleConstraint
	NowUnixMS  int64
}

// Record is immutable directive content. Revocation/expiry tombstones belong
// to the durable owner; their active projection is a versioned collection.
type TemporaryTargetRouteRecord struct {
	SchemaVersion   uint32                        `json:"schema_version"`
	RecordID        string                        `json:"record_id"`
	Revision        uint64                        `json:"revision"`
	Authority       TemporaryTargetRouteAuthority `json:"authority"`
	MatchScope      TemporaryTargetMatchScope     `json:"match_scope"`
	SelectedPath    BoundPathRef                  `json:"selected_path"`
	Mode            TemporaryTargetRouteMode      `json:"mode"`
	CreatedAtUnixMS int64                         `json:"created_at_unix_ms"`
	ExpiresAtUnixMS int64                         `json:"expires_at_unix_ms"`
	IdentitySHA256  string                        `json:"identity_sha256"`
}

type TemporaryTargetRouteBuildInput struct {
	Context         TemporaryTargetRouteContext
	RecordID        string
	Revision        uint64
	Rule            TemporaryTargetRuleBinding
	MatchScope      TemporaryTargetMatchScope
	SelectedPath    BoundPathRef
	DurationSeconds uint32 // zero chooses 15 minutes; otherwise 5, 15 or 30 minutes.
}

type TemporaryTargetRouteExecution struct {
	SchemaVersion    uint32                     `json:"schema_version"`
	Record           TemporaryTargetRouteRecord `json:"record"`
	IssuedAtUnixMS   int64                      `json:"issued_at_unix_ms"`
	ValidUntilUnixMS int64                      `json:"valid_until_unix_ms"`
	IdentitySHA256   string                     `json:"identity_sha256"`
}

// Empty collections still carry an epoch and digest. Native installation must
// validate transitions and atomically publish them; every new attempt must
// check membership against that CURRENT collection, not its saved copy.
type TemporaryTargetRouteCollection struct {
	SchemaVersion         uint32                          `json:"schema_version"`
	Epoch                 uint64                          `json:"epoch"`
	Source                RouteCatalogSource              `json:"source"`
	CatalogIdentitySHA256 string                          `json:"catalog_identity_sha256"`
	Network               NetworkContext                  `json:"network"`
	Entries               []TemporaryTargetRouteExecution `json:"entries"`
	IdentitySHA256        string                          `json:"identity_sha256"`
}

type TemporaryTargetRouteCollectionInput struct {
	Epoch                 uint64
	Source                RouteCatalogSource
	CatalogIdentitySHA256 string
	Network               NetworkContext
	Entries               []TemporaryTargetRouteExecution
}

type TemporaryTargetRouteMatchInput struct {
	Authority TemporaryTargetRouteAuthority
	// DestinationIP is the CURRENT actual destination, never substituted with
	// the original fake-IP by a learning-target helper. Preserve host provenance.
	Target TargetInput
	// Target.DestinationIsFakeIP describes the original inbound mapping. This
	// separate flag describes the CURRENT DestinationIP after any resolution.
	ActualDestinationIsFakeIP   bool
	OriginalDestinationIP       string
	OriginalDestinationIsFakeIP bool
	NowUnixMS                   int64
}

func TemporaryTargetRouteLifetimeMS(seconds uint32) (int64, error) {
	if seconds == 0 {
		seconds = DefaultTemporaryTargetRouteSeconds
	}
	if seconds != 5*60 && seconds != 15*60 && seconds != 30*60 {
		return 0, ErrInvalidTemporaryTargetRoute
	}
	return int64(seconds) * 1000, nil
}

func BuildTemporaryTargetRouteAuthority(ctx TemporaryTargetRouteContext, binding TemporaryTargetRuleBinding) (TemporaryTargetRouteAuthority, error) {
	if err := ValidateRouteCatalog(ctx.Graph, ctx.Catalog); err != nil {
		return TemporaryTargetRouteAuthority{}, err
	}
	if err := ValidateRuleConstraint(ctx.Graph, ctx.Policy, ctx.Constraint); err != nil {
		return TemporaryTargetRouteAuthority{}, err
	}
	if ctx.NowUnixMS <= 0 || ctx.Policy.EnforcementMode != RouteEnforcementEnforce ||
		!validNetworkContext(ctx.Network) || !binding.RuleIndexKnown ||
		ctx.Constraint.MatchedRuleFingerprint != binding.RuleFingerprint || ctx.Constraint.OriginalPath != binding.OriginalPath {
		return TemporaryTargetRouteAuthority{}, ErrTemporaryTargetRouteFence
	}
	graph, err := PathGraphSHA256(ctx.Graph)
	if err != nil {
		return TemporaryTargetRouteAuthority{}, err
	}
	policy, err := CanonicalPolicySHA256(ctx.Policy)
	if err != nil {
		return TemporaryTargetRouteAuthority{}, err
	}
	constraint, err := routeCatalogDigest("netpilot/temporary-target-constraint/v1", ctx.Constraint)
	if err != nil {
		return TemporaryTargetRouteAuthority{}, err
	}
	if ctx.Network.PolicySHA256 != policy || ctx.Network.ProfileContentSHA256 != ctx.Graph.ProfileIdentity.ContentSHA256 {
		return TemporaryTargetRouteAuthority{}, ErrTemporaryTargetRouteFence
	}
	found := false
	for _, row := range ctx.Catalog.Rules {
		if row.RuleSpace == binding.RuleSpace && row.RuleIndex == binding.RuleIndex && row.RuleFingerprint == binding.RuleFingerprint &&
			row.ResolutionKind == binding.ResolutionKind && routeCatalogRuleBindable(row) && *row.OriginalPath == binding.OriginalPath {
			found = true
			break
		}
	}
	if !found || !temporaryConstraintSourceMatches(ctx.Constraint, binding.ResolutionKind) {
		return TemporaryTargetRouteAuthority{}, ErrTemporaryTargetRouteFence
	}
	a := TemporaryTargetRouteAuthority{Source: ctx.Catalog.Source, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256,
		GraphSHA256: graph, GraphGeneration: ctx.Graph.Generation, PolicySHA256: policy, Network: ctx.Network, Rule: binding, ConstraintSHA256: constraint}
	if err := validateTemporaryTargetAuthority(a); err != nil {
		return TemporaryTargetRouteAuthority{}, err
	}
	return a, nil
}

func BuildTemporaryTargetRouteRecord(input TemporaryTargetRouteBuildInput) (TemporaryTargetRouteRecord, error) {
	lifetime, err := TemporaryTargetRouteLifetimeMS(input.DurationSeconds)
	if err != nil || input.Context.NowUnixMS <= 0 || input.Context.NowUnixMS > math.MaxInt64-lifetime {
		return TemporaryTargetRouteRecord{}, ErrInvalidTemporaryTargetRoute
	}
	authority, err := BuildTemporaryTargetRouteAuthority(input.Context, input.Rule)
	if err != nil {
		return TemporaryTargetRouteRecord{}, err
	}
	r := TemporaryTargetRouteRecord{SchemaVersion: TemporaryTargetRouteSchemaVersion, RecordID: input.RecordID, Revision: input.Revision,
		Authority: authority, MatchScope: CloneTemporaryTargetScope(input.MatchScope), SelectedPath: input.SelectedPath, Mode: TemporaryTargetExclusivePath,
		CreatedAtUnixMS: input.Context.NowUnixMS, ExpiresAtUnixMS: input.Context.NowUnixMS + lifetime}
	if r.MatchScope.DomainAndVerifiedAddresses != nil {
		slices.SortFunc(r.MatchScope.DomainAndVerifiedAddresses.Addresses, func(a, b TemporaryTargetVerifiedAddress) int { return strings.Compare(a.Address, b.Address) })
	}
	if err := validateTemporaryTargetRecordShape(r); err != nil {
		return TemporaryTargetRouteRecord{}, err
	}
	r.IdentitySHA256, err = temporaryTargetRecordDigest(r)
	if err != nil {
		return TemporaryTargetRouteRecord{}, err
	}
	if err := ValidateTemporaryTargetRouteRecord(input.Context, r); err != nil {
		return TemporaryTargetRouteRecord{}, err
	}
	return r, nil
}

func ValidateTemporaryTargetRouteRecord(ctx TemporaryTargetRouteContext, record TemporaryTargetRouteRecord) error {
	if _, err := CanonicalTemporaryTargetRouteRecordBytes(record); err != nil {
		return err
	}
	authority, err := BuildTemporaryTargetRouteAuthority(ctx, record.Authority.Rule)
	if err != nil {
		return err
	}
	if authority != record.Authority || !slices.Contains(ctx.Constraint.AllowedPaths, record.SelectedPath) ||
		slices.Contains(ctx.Constraint.ForbiddenPaths, record.SelectedPath) || slices.Contains(ctx.Policy.ForbiddenPaths, record.SelectedPath) {
		return ErrTemporaryTargetRouteFence
	}
	if ctx.NowUnixMS < record.CreatedAtUnixMS || ctx.NowUnixMS >= record.ExpiresAtUnixMS {
		return ErrTemporaryTargetRouteExpired
	}
	return nil
}

func CanonicalTemporaryTargetRouteRecordBytes(record TemporaryTargetRouteRecord) ([]byte, error) {
	if err := validateTemporaryTargetRecordShape(record); err != nil {
		return nil, err
	}
	digest, err := temporaryTargetRecordDigest(record)
	if err != nil {
		return nil, err
	}
	if record.IdentitySHA256 != digest {
		return nil, ErrTemporaryTargetRouteFence
	}
	return temporaryTargetEncode(record, MaxTemporaryTargetRouteBytes)
}

func ParseCanonicalTemporaryTargetRouteRecord(encoded []byte) (TemporaryTargetRouteRecord, error) {
	var r TemporaryTargetRouteRecord
	if err := decodeRouteCatalogJSON(encoded, MaxTemporaryTargetRouteBytes, &r); err != nil {
		return r, err
	}
	b, err := CanonicalTemporaryTargetRouteRecordBytes(r)
	if err != nil {
		return TemporaryTargetRouteRecord{}, err
	}
	if !bytes.Equal(b, encoded) {
		return TemporaryTargetRouteRecord{}, ErrInvalidTemporaryTargetRoute
	}
	return r, nil
}

func BuildTemporaryTargetRouteExecution(record TemporaryTargetRouteRecord, issuedAtUnixMS, validUntilUnixMS int64) (TemporaryTargetRouteExecution, error) {
	encoded, err := CanonicalTemporaryTargetRouteRecordBytes(record)
	if err != nil {
		return TemporaryTargetRouteExecution{}, err
	}
	owned, err := ParseCanonicalTemporaryTargetRouteRecord(encoded)
	if err != nil {
		return TemporaryTargetRouteExecution{}, err
	}
	e := TemporaryTargetRouteExecution{SchemaVersion: TemporaryTargetRouteSchemaVersion, Record: owned, IssuedAtUnixMS: issuedAtUnixMS, ValidUntilUnixMS: validUntilUnixMS}
	if err := validateTemporaryTargetExecutionShape(e); err != nil {
		return TemporaryTargetRouteExecution{}, err
	}
	e.IdentitySHA256, err = temporaryTargetExecutionDigest(e)
	return e, err
}

func CanonicalTemporaryTargetRouteExecutionBytes(e TemporaryTargetRouteExecution) ([]byte, error) {
	if err := validateTemporaryTargetExecutionShape(e); err != nil {
		return nil, err
	}
	digest, err := temporaryTargetExecutionDigest(e)
	if err != nil {
		return nil, err
	}
	if e.IdentitySHA256 != digest {
		return nil, ErrTemporaryTargetRouteFence
	}
	return temporaryTargetEncode(e, MaxTemporaryTargetRouteBytes)
}

func ParseCanonicalTemporaryTargetRouteExecution(encoded []byte) (TemporaryTargetRouteExecution, error) {
	var e TemporaryTargetRouteExecution
	if err := decodeRouteCatalogJSON(encoded, MaxTemporaryTargetRouteBytes, &e); err != nil {
		return e, err
	}
	b, err := CanonicalTemporaryTargetRouteExecutionBytes(e)
	if err != nil {
		return TemporaryTargetRouteExecution{}, err
	}
	if !bytes.Equal(b, encoded) {
		return TemporaryTargetRouteExecution{}, ErrInvalidTemporaryTargetRoute
	}
	return e, nil
}

func BuildTemporaryTargetRouteCollection(input TemporaryTargetRouteCollectionInput) (TemporaryTargetRouteCollection, error) {
	if len(input.Entries) > MaxTemporaryTargetRoutes {
		return TemporaryTargetRouteCollection{}, ErrTemporaryTargetRouteCapacity
	}
	c := TemporaryTargetRouteCollection{SchemaVersion: TemporaryTargetRouteSchemaVersion, Epoch: input.Epoch, Source: input.Source,
		CatalogIdentitySHA256: input.CatalogIdentitySHA256, Network: input.Network, Entries: make([]TemporaryTargetRouteExecution, 0, len(input.Entries))}
	for _, entry := range input.Entries {
		encoded, err := CanonicalTemporaryTargetRouteExecutionBytes(entry)
		if err != nil {
			return TemporaryTargetRouteCollection{}, err
		}
		owned, err := ParseCanonicalTemporaryTargetRouteExecution(encoded)
		if err != nil {
			return TemporaryTargetRouteCollection{}, err
		}
		c.Entries = append(c.Entries, owned)
	}
	slices.SortFunc(c.Entries, func(a, b TemporaryTargetRouteExecution) int {
		return strings.Compare(a.Record.RecordID, b.Record.RecordID)
	})
	if err := validateTemporaryTargetCollectionShape(c); err != nil {
		return TemporaryTargetRouteCollection{}, err
	}
	var err error
	c.IdentitySHA256, err = temporaryTargetCollectionDigest(c)
	if err != nil {
		return TemporaryTargetRouteCollection{}, err
	}
	if _, err := CanonicalTemporaryTargetRouteCollectionBytes(c); err != nil {
		return TemporaryTargetRouteCollection{}, err
	}
	return c, nil
}

func CanonicalTemporaryTargetRouteCollectionBytes(c TemporaryTargetRouteCollection) ([]byte, error) {
	if err := validateTemporaryTargetCollectionShape(c); err != nil {
		return nil, err
	}
	digest, err := temporaryTargetCollectionDigest(c)
	if err != nil {
		return nil, err
	}
	if c.IdentitySHA256 != digest {
		return nil, ErrTemporaryTargetRouteFence
	}
	return temporaryTargetEncode(c, MaxTemporaryTargetRouteCollectionBytes)
}

func ParseCanonicalTemporaryTargetRouteCollection(encoded []byte) (TemporaryTargetRouteCollection, error) {
	var c TemporaryTargetRouteCollection
	if err := decodeRouteCatalogJSON(encoded, MaxTemporaryTargetRouteCollectionBytes, &c); err != nil {
		return c, err
	}
	b, err := CanonicalTemporaryTargetRouteCollectionBytes(c)
	if err != nil {
		return TemporaryTargetRouteCollection{}, err
	}
	if !bytes.Equal(b, encoded) {
		return TemporaryTargetRouteCollection{}, ErrInvalidTemporaryTargetRoute
	}
	return c, nil
}

// Scope/source changes require a fresh native owner-controlled installation,
// not this same-source transition. Same epoch requires the same immutable
// record set; execution windows may be refreshed within each original lease.
func ValidateTemporaryTargetRouteCollectionTransition(previous, next TemporaryTargetRouteCollection) error {
	if _, err := CanonicalTemporaryTargetRouteCollectionBytes(previous); err != nil {
		return err
	}
	if _, err := CanonicalTemporaryTargetRouteCollectionBytes(next); err != nil {
		return err
	}
	if previous.Source != next.Source || previous.CatalogIdentitySHA256 != next.CatalogIdentitySHA256 || previous.Network != next.Network ||
		next.Epoch < previous.Epoch || next.Epoch == previous.Epoch && next.IdentitySHA256 != previous.IdentitySHA256 {
		return ErrTemporaryTargetRouteFence
	}
	// Existing record revisions cannot be rewritten or have their deadline
	// renewed by a mere execution/snapshot refresh.
	for _, old := range previous.Entries {
		for _, fresh := range next.Entries {
			if old.Record.RecordID == fresh.Record.RecordID && (fresh.Record.Revision < old.Record.Revision ||
				fresh.Record.Revision == old.Record.Revision && fresh.Record.IdentitySHA256 != old.Record.IdentitySHA256) {
				return ErrTemporaryTargetRouteFence
			}
		}
	}
	return nil
}

// Match is the fully validating raw-value API, not the native hot path. Native
// installation prepares an immutable collection once and uses Select/Allows.
// Match checks saved execution content against CURRENT record membership.
// The owner must supply a current native authority and immutable flow metadata
// at EVERY new attempt, and still check actual group unwrap/UDP capability.
// A miss grants no fallback: the caller resumes its current ordinary policy.
func MatchTemporaryTargetRouteExecution(current TemporaryTargetRouteCollection, saved TemporaryTargetRouteExecution, input TemporaryTargetRouteMatchInput) (bool, error) {
	if _, err := CanonicalTemporaryTargetRouteCollectionBytes(current); err != nil {
		return false, err
	}
	if _, err := CanonicalTemporaryTargetRouteExecutionBytes(saved); err != nil {
		return false, err
	}
	if err := validateTemporaryTargetAuthority(input.Authority); err != nil {
		return false, err
	}
	if input.NowUnixMS <= 0 || input.Target.NowUnixMS != input.NowUnixMS {
		return false, ErrInvalidTemporaryTargetRoute
	}
	if input.NowUnixMS < saved.IssuedAtUnixMS || input.NowUnixMS >= saved.ValidUntilUnixMS {
		return false, nil
	}
	if input.Authority.Source != current.Source || input.Authority.CatalogIdentitySHA256 != current.CatalogIdentitySHA256 || input.Authority.Network != current.Network {
		return false, nil
	}
	for _, entry := range current.Entries {
		if entry.Record.RecordID != saved.Record.RecordID || entry.Record.Revision != saved.Record.Revision ||
			entry.Record.IdentitySHA256 != saved.Record.IdentitySHA256 {
			continue
		}
		if entry.Record.Authority != input.Authority || input.NowUnixMS < entry.IssuedAtUnixMS || input.NowUnixMS >= entry.ValidUntilUnixMS ||
			input.NowUnixMS < entry.Record.CreatedAtUnixMS || input.NowUnixMS >= entry.Record.ExpiresAtUnixMS {
			return false, nil
		}
		return matchTemporaryTargetScope(entry.Record.MatchScope, input), nil
	}
	return false, nil
}

func TemporaryTargetMatchScopeSHA256(scope TemporaryTargetMatchScope) (string, error) {
	if err := validateTemporaryTargetScope(scope); err != nil {
		return "", err
	}
	return routeCatalogDigest("netpilot/temporary-target-match-scope/v1", scope)
}

func ValidateTemporaryTargetMatchScope(scope TemporaryTargetMatchScope) error {
	return validateTemporaryTargetScope(scope)
}

// MatchTemporaryTargetRouteScope checks only target/address provenance and
// conjunction semantics. It does not grant source, record or issuance authority;
// callers must independently validate those before admitting an observation.
func MatchTemporaryTargetRouteScope(scope TemporaryTargetMatchScope, input TemporaryTargetRouteMatchInput) bool {
	return validateTemporaryTargetScope(scope) == nil && matchTemporaryTargetScope(scope, input)
}

func ValidateTemporaryTargetRouteExecution(ctx TemporaryTargetRouteContext, execution TemporaryTargetRouteExecution) error {
	if _, err := CanonicalTemporaryTargetRouteExecutionBytes(execution); err != nil {
		return err
	}
	if err := ValidateTemporaryTargetRouteRecord(ctx, execution.Record); err != nil {
		return err
	}
	if ctx.NowUnixMS < execution.IssuedAtUnixMS || ctx.NowUnixMS >= execution.ValidUntilUnixMS {
		return ErrTemporaryTargetRouteExpired
	}
	return nil
}

func TemporaryTargetRouteAuthoritySHA256(authority TemporaryTargetRouteAuthority) (string, error) {
	if err := validateTemporaryTargetAuthority(authority); err != nil {
		return "", err
	}
	return routeCatalogDigest("netpilot/temporary-target-authority/v1", authority)
}

func temporaryConstraintSourceMatches(c RuleConstraint, kind RuleResolutionKind) bool {
	switch c.Source {
	case RuleConstraintSourceImportedRule:
		return kind == RuleResolutionConcreteRule
	case RuleConstraintSourceProfileFallback:
		return kind == RuleResolutionProfileFallback
	case RuleConstraintSourceFixedOverlay, RuleConstraintSourceSelectedRule:
		return kind == RuleResolutionConcreteRule
	default:
		return false
	}
}

func validateTemporaryTargetAuthority(a TemporaryTargetRouteAuthority) error {
	if err := ValidateRouteCatalogSource(a.Source); err != nil {
		return err
	}
	if !validSHA256(a.CatalogIdentitySHA256) || !validSHA256(a.GraphSHA256) || !validSHA256(a.PolicySHA256) || !validSHA256(a.ConstraintSHA256) ||
		!validNetworkContext(a.Network) || a.Network.PolicySHA256 != a.PolicySHA256 || a.Network.ProfileContentSHA256 != a.Source.Profile.ContentSHA256 ||
		!a.Rule.RuleIndexKnown || !validRouteCatalogSpace(a.Rule.RuleSpace) || !validSHA256(a.Rule.RuleFingerprint) ||
		(a.Rule.ResolutionKind != RuleResolutionConcreteRule && a.Rule.ResolutionKind != RuleResolutionProfileFallback) ||
		!validRouteCatalogPath(a.Rule.OriginalPath, a.Source.Profile, a.GraphGeneration) {
		return ErrInvalidTemporaryTargetRoute
	}
	return nil
}

func validateTemporaryTargetScope(scope TemporaryTargetMatchScope) error {
	if (scope.ExactTarget == nil) == (scope.DomainAndVerifiedAddresses == nil) {
		return ErrInvalidTemporaryTargetRoute
	}
	target := temporaryTargetScopeTarget(scope)
	if err := ValidateTargetIdentity(target); err != nil {
		return err
	}
	if target.Kind == TargetDomain {
		host := target.Value
		if host == "localhost" || host == "local" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
			return ErrInvalidTemporaryTargetRoute
		}
	} else if _, ok := PublicTargetAddress(target.Value); !ok {
		return ErrInvalidTemporaryTargetRoute
	}
	if domain := scope.DomainAndVerifiedAddresses; domain != nil {
		if target.Kind != TargetDomain || len(domain.Addresses) == 0 || len(domain.Addresses) > MaxTemporaryTargetVerifiedAddresses {
			return ErrInvalidTemporaryTargetRoute
		}
		previous := ""
		for _, proof := range domain.Addresses {
			address, ok := PublicTargetAddress(proof.Address)
			if !ok || proof.Address <= previous || !temporaryTargetFamilyMatches(target.Family, address) || !validSHA256(proof.VerificationIdentitySHA256) ||
				proof.VerifiedAtUnixMS <= 0 || proof.ValidUntilUnixMS <= proof.VerifiedAtUnixMS {
				return ErrInvalidTemporaryTargetRoute
			}
			previous = proof.Address
		}
	}
	return nil
}

func validateTemporaryTargetRecordShape(r TemporaryTargetRouteRecord) error {
	if r.SchemaVersion != TemporaryTargetRouteSchemaVersion || !validTemporaryTargetRecordID(r.RecordID) || r.Revision == 0 || r.Mode != TemporaryTargetExclusivePath {
		return ErrInvalidTemporaryTargetRoute
	}
	if err := validateTemporaryTargetAuthority(r.Authority); err != nil {
		return err
	}
	if err := validateTemporaryTargetScope(r.MatchScope); err != nil {
		return err
	}
	if !validRouteCatalogPath(r.SelectedPath, r.Authority.Source.Profile, r.Authority.GraphGeneration) {
		return ErrTemporaryTargetRouteFence
	}
	if r.CreatedAtUnixMS <= 0 || r.ExpiresAtUnixMS <= r.CreatedAtUnixMS || r.ExpiresAtUnixMS-r.CreatedAtUnixMS > MaxTemporaryTargetRouteLifetimeMS {
		return ErrTemporaryTargetRouteExpired
	}
	lifetime := r.ExpiresAtUnixMS - r.CreatedAtUnixMS
	if lifetime != 5*60*1000 && lifetime != 15*60*1000 && lifetime != 30*60*1000 {
		return ErrTemporaryTargetRouteExpired
	}
	if domain := r.MatchScope.DomainAndVerifiedAddresses; domain != nil {
		for _, proof := range domain.Addresses {
			if proof.VerifiedAtUnixMS > r.CreatedAtUnixMS || proof.ValidUntilUnixMS <= r.CreatedAtUnixMS {
				return ErrTemporaryTargetRouteExpired
			}
		}
	}
	return nil
}

func validateTemporaryTargetExecutionShape(e TemporaryTargetRouteExecution) error {
	if e.SchemaVersion != TemporaryTargetRouteSchemaVersion {
		return ErrInvalidTemporaryTargetRoute
	}
	if _, err := CanonicalTemporaryTargetRouteRecordBytes(e.Record); err != nil {
		return err
	}
	if e.IssuedAtUnixMS < e.Record.CreatedAtUnixMS || e.ValidUntilUnixMS <= e.IssuedAtUnixMS || e.ValidUntilUnixMS > e.Record.ExpiresAtUnixMS {
		return ErrTemporaryTargetRouteExpired
	}
	return nil
}

func validateTemporaryTargetCollectionShape(c TemporaryTargetRouteCollection) error {
	if c.SchemaVersion != TemporaryTargetRouteSchemaVersion || c.Epoch == 0 || c.Entries == nil || !validSHA256(c.CatalogIdentitySHA256) ||
		!validNetworkContext(c.Network) || c.Network.ProfileContentSHA256 != c.Source.Profile.ContentSHA256 {
		return ErrInvalidTemporaryTargetRoute
	}
	if err := ValidateRouteCatalogSource(c.Source); err != nil {
		return err
	}
	if len(c.Entries) > MaxTemporaryTargetRoutes {
		return ErrTemporaryTargetRouteCapacity
	}
	for i, entry := range c.Entries {
		if _, err := CanonicalTemporaryTargetRouteExecutionBytes(entry); err != nil {
			return err
		}
		if entry.Record.Authority.Source != c.Source || entry.Record.Authority.CatalogIdentitySHA256 != c.CatalogIdentitySHA256 || entry.Record.Authority.Network != c.Network {
			return ErrTemporaryTargetRouteFence
		}
		if i > 0 && c.Entries[i-1].Record.RecordID >= entry.Record.RecordID {
			return ErrTemporaryTargetRouteConflict
		}
		for _, other := range c.Entries[:i] {
			if entry.Record.Authority.Rule == other.Record.Authority.Rule && temporaryTargetScopesOverlap(entry.Record.MatchScope, other.Record.MatchScope) {
				return ErrTemporaryTargetRouteConflict
			}
		}
	}
	return nil
}

func matchTemporaryTargetScope(scope TemporaryTargetMatchScope, input TemporaryTargetRouteMatchInput) bool {
	descriptor, actual, ok := temporaryTargetFlowIdentity(input)
	return ok && temporaryTargetScopeMatchesIdentity(scope, descriptor.Identity, actual)
}

func temporaryTargetFlowIdentity(input TemporaryTargetRouteMatchInput) (TargetDescriptor, netip.Addr, bool) {
	if input.NowUnixMS <= 0 || input.Target.NowUnixMS != input.NowUnixMS || input.Target.DestinationIsFakeIP != input.OriginalDestinationIsFakeIP {
		return TargetDescriptor{}, netip.Addr{}, false
	}
	if input.ActualDestinationIsFakeIP {
		return TargetDescriptor{}, netip.Addr{}, false
	}
	actual, ok := PublicTargetAddress(input.Target.DestinationIP)
	if !ok {
		return TargetDescriptor{}, netip.Addr{}, false
	}
	if input.OriginalDestinationIsFakeIP && input.OriginalDestinationIP == "" {
		return TargetDescriptor{}, netip.Addr{}, false
	}
	if input.OriginalDestinationIP != "" && !input.OriginalDestinationIsFakeIP {
		if _, ok := PublicTargetAddress(input.OriginalDestinationIP); !ok {
			return TargetDescriptor{}, netip.Addr{}, false
		}
	}
	descriptor, err := NormalizeTarget(input.Target)
	if err != nil {
		return TargetDescriptor{}, netip.Addr{}, false
	}
	if descriptor.Identity.Kind == TargetDomain && descriptor.DNSValidUntilUnixMS > 0 && descriptor.DNSValidUntilUnixMS <= input.NowUnixMS {
		return TargetDescriptor{}, netip.Addr{}, false
	}
	return descriptor, actual, true
}

func temporaryTargetScopeMatchesIdentity(scope TemporaryTargetMatchScope, identity TargetIdentity, actual netip.Addr) bool {
	target := temporaryTargetScopeTarget(scope)
	if identity != target || !temporaryTargetFamilyMatches(target.Family, actual) {
		return false
	}
	if target.Kind != TargetDomain && target.Value != actual.String() {
		return false
	}
	if domain := scope.DomainAndVerifiedAddresses; domain != nil {
		return slices.ContainsFunc(domain.Addresses, func(proof TemporaryTargetVerifiedAddress) bool { return proof.Address == actual.String() })
	}
	return true
}

func temporaryTargetScopesOverlap(a, b TemporaryTargetMatchScope) bool {
	if temporaryTargetScopeTarget(a) != temporaryTargetScopeTarget(b) {
		return false
	}
	if a.ExactTarget != nil || b.ExactTarget != nil {
		return true
	}
	for _, x := range a.DomainAndVerifiedAddresses.Addresses {
		for _, y := range b.DomainAndVerifiedAddresses.Addresses {
			if x.Address == y.Address {
				return true
			}
		}
	}
	return false
}

func temporaryTargetScopeTarget(scope TemporaryTargetMatchScope) TargetIdentity {
	if scope.ExactTarget != nil {
		return *scope.ExactTarget
	}
	if scope.DomainAndVerifiedAddresses != nil {
		return scope.DomainAndVerifiedAddresses.Target
	}
	return TargetIdentity{}
}

// CloneTemporaryTargetScope detaches the exact target and any verified addresses.
func CloneTemporaryTargetScope(scope TemporaryTargetMatchScope) TemporaryTargetMatchScope {
	if scope.ExactTarget != nil {
		target := *scope.ExactTarget
		scope.ExactTarget = &target
	}
	if scope.DomainAndVerifiedAddresses != nil {
		value := *scope.DomainAndVerifiedAddresses
		value.Addresses = slices.Clone(value.Addresses)
		scope.DomainAndVerifiedAddresses = &value
	}
	return scope
}

func validTemporaryTargetRecordID(value string) bool {
	if len(value) != 37 || !strings.HasPrefix(value, "ttr1:") || value != strings.ToLower(value) {
		return false
	}
	decoded, err := hex.DecodeString(value[5:])
	if err != nil {
		return false
	}
	for _, b := range decoded {
		if b != 0 {
			return true
		}
	}
	return false
}

func temporaryTargetFamilyMatches(f TargetAddressFamily, a netip.Addr) bool {
	return f == TargetFamilyAny || f == TargetFamilyIPv4 && a.Is4() || f == TargetFamilyIPv6 && a.Is6()
}

// PublicTargetAddress classifies canonical public addresses conservatively.
// It is not proof that an IP is reachable.
// Native must additionally flag its configurable synthetic pool; the common
// benchmark fake-IP range and non-public/documentation space are denied here.
func PublicTargetAddress(value string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(value)
	if err != nil || a.Zone() != "" || a.Is4In6() || a.String() != value || !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return netip.Addr{}, false
	}
	for _, prefix := range temporaryNonPublicPrefixes {
		if prefix.Contains(a) {
			return netip.Addr{}, false
		}
	}
	return a, true
}

var temporaryNonPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001:db8::/32"),
}

func temporaryTargetRecordDigest(r TemporaryTargetRouteRecord) (string, error) {
	r.IdentitySHA256 = ""
	return routeCatalogDigest("netpilot/temporary-target-record/v1", r)
}
func temporaryTargetExecutionDigest(e TemporaryTargetRouteExecution) (string, error) {
	e.IdentitySHA256 = ""
	return routeCatalogDigest("netpilot/temporary-target-execution/v1", e)
}
func temporaryTargetCollectionDigest(c TemporaryTargetRouteCollection) (string, error) {
	type recordRef struct {
		RecordID       string `json:"record_id"`
		Revision       uint64 `json:"revision"`
		IdentitySHA256 string `json:"identity_sha256"`
	}
	refs := make([]recordRef, 0, len(c.Entries))
	for _, entry := range c.Entries {
		refs = append(refs, recordRef{entry.Record.RecordID, entry.Record.Revision, entry.Record.IdentitySHA256})
	}
	return routeCatalogDigest("netpilot/temporary-target-collection/v1", struct {
		SchemaVersion         uint32             `json:"schema_version"`
		Epoch                 uint64             `json:"epoch"`
		Source                RouteCatalogSource `json:"source"`
		CatalogIdentitySHA256 string             `json:"catalog_identity_sha256"`
		Network               NetworkContext     `json:"network"`
		Records               []recordRef        `json:"records"`
	}{c.SchemaVersion, c.Epoch, c.Source, c.CatalogIdentitySHA256, c.Network, refs})
}
func temporaryTargetEncode(v any, limit int) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, fmt.Errorf("%w: %d bytes", ErrTemporaryTargetRouteCapacity, len(b))
	}
	return b, nil
}
