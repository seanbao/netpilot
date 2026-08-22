package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"sort"
	"strings"
)

const (
	PersistentTargetRouteSchemaVersion       = 2
	MaxPersistentTargetRoutes                = 64
	MaxPersistentTargetCollectionBytes       = 768 * 1024
	MaxPersistentTargetExecutionMS     int64 = 120_000
)

var ErrPersistentTargetRoute = errors.New("persistent target execution is invalid or its authority changed")

// A typed execution projection, independent of the historical diagnostic
// evidence. Actual committed membership is owned by Core; hashes identify
// content and do not authenticate caller-supplied records or source snapshots.
type PersistentTargetRouteScope struct {
	Domains          []string `json:"domains"`
	DomainSuffixes   []string `json:"domain_suffixes"`
	AddressPrefixes  []string `json:"address_prefixes"`
	AddressProviders []string `json:"address_providers"`
}

type PersistentTargetRouteExecution struct {
	RecordID             string                        `json:"record_id"`
	RecordRevision       uint64                        `json:"record_revision"`
	ActivationRevision   uint64                        `json:"activation_revision"`
	RecordIdentitySHA256 string                        `json:"record_identity_sha256"`
	SavedAtUnixMS        int64                         `json:"saved_at_unix_ms"`
	SourceBindingSHA256  string                        `json:"source_binding_sha256"`
	Scope                PersistentTargetRouteScope    `json:"scope"`
	VerifiedTarget       TargetIdentity                `json:"verified_target"`
	VerifiedAddress      string                        `json:"verified_address"`
	Authority            TemporaryTargetRouteAuthority `json:"authority"`
	SelectedPath         BoundPathRef                  `json:"selected_path"`
	IssuedAtUnixMS       int64                         `json:"issued_at_unix_ms"`
	ValidUntilUnixMS     int64                         `json:"valid_until_unix_ms"`
	IdentitySHA256       string                        `json:"identity_sha256"`
}

type PersistentTargetRouteCollection struct {
	SchemaVersion         uint32                           `json:"schema_version"`
	Epoch                 uint64                           `json:"epoch"`
	Source                RouteCatalogSource               `json:"source"`
	CatalogIdentitySHA256 string                           `json:"catalog_identity_sha256"`
	Network               NetworkContext                   `json:"network"`
	Entries               []PersistentTargetRouteExecution `json:"entries"`
	IdentitySHA256        string                           `json:"identity_sha256"`
}

func ValidatePersistentTargetScopeShape(scope PersistentTargetRouteScope) error {
	if len(scope.Domains)+len(scope.DomainSuffixes) == 0 || len(scope.Domains)+len(scope.DomainSuffixes) > 16 ||
		len(scope.AddressPrefixes)+len(scope.AddressProviders) == 0 || len(scope.AddressPrefixes) > 32 || len(scope.AddressProviders) > 8 {
		return ErrPersistentTargetRoute
	}
	for _, field := range [][]string{scope.Domains, scope.DomainSuffixes, scope.AddressPrefixes, scope.AddressProviders} {
		if field == nil || !slices.IsSorted(field) || len(slices.Compact(slices.Clone(field))) != len(field) {
			return ErrPersistentTargetRoute
		}
	}
	for _, domain := range append(slices.Clone(scope.Domains), scope.DomainSuffixes...) {
		if ValidateTargetIdentity(TargetIdentity{Kind: TargetDomain, Value: domain, Port: 443, Protocol: TargetTCP, Family: TargetFamilyAny}) != nil ||
			domain == "local" || domain == "localhost" || strings.HasSuffix(domain, ".local") || strings.HasSuffix(domain, ".localhost") {
			return ErrPersistentTargetRoute
		}
	}
	for _, suffix := range scope.DomainSuffixes {
		if !strings.Contains(suffix, ".") {
			return ErrPersistentTargetRoute
		}
	}
	for _, value := range scope.AddressPrefixes {
		prefix, err := netip.ParsePrefix(value)
		if err != nil || prefix.Addr().Is4In6() || prefix.Addr().Zone() != "" || prefix.Masked().String() != value {
			return ErrPersistentTargetRoute
		}
	}
	for _, value := range scope.AddressProviders {
		if value == "" || len(value) > 256 || strings.TrimSpace(value) != value {
			return ErrPersistentTargetRoute
		}
		for _, r := range value {
			if r < 32 || r == 127 {
				return ErrPersistentTargetRoute
			}
		}
	}
	return nil
}

func persistentExecutionIdentity(v PersistentTargetRouteExecution) (string, error) {
	v.IdentitySHA256 = ""
	return routeCatalogDigest("netpilot/persistent-target-execution/v2", v)
}

func BuildPersistentTargetRouteExecution(ctx TemporaryTargetRouteContext, v PersistentTargetRouteExecution) (PersistentTargetRouteExecution, error) {
	if v.ActivationRevision == 0 {
		v.ActivationRevision = v.RecordRevision
	}
	authority, err := BuildTemporaryTargetRouteAuthority(ctx, v.Authority.Rule)
	if err != nil || authority != v.Authority || ctx.NowUnixMS != v.IssuedAtUnixMS || ctx.Constraint.Class != RuleConstraintAdaptive ||
		!slices.Contains(ctx.Constraint.AllowedPaths, v.SelectedPath) || slices.Contains(ctx.Constraint.ForbiddenPaths, v.SelectedPath) || slices.Contains(ctx.Policy.ForbiddenPaths, v.SelectedPath) {
		return PersistentTargetRouteExecution{}, ErrPersistentTargetRoute
	}
	v.IdentitySHA256, err = persistentExecutionIdentity(v)
	if err != nil {
		return PersistentTargetRouteExecution{}, err
	}
	if err := ValidatePersistentTargetRouteExecution(v); err != nil {
		return PersistentTargetRouteExecution{}, err
	}
	b, _ := json.Marshal(v)
	var out PersistentTargetRouteExecution
	if err := json.Unmarshal(b, &out); err != nil {
		return out, err
	}
	return out, nil
}

func ValidatePersistentTargetRouteExecution(v PersistentTargetRouteExecution) error {
	if len(v.RecordID) != 37 || !strings.HasPrefix(v.RecordID, "prr1:") || v.RecordID == "prr1:"+strings.Repeat("0", 32) || !validSHA256("sha256:"+v.RecordID[5:]+strings.Repeat("0", 32)) ||
		v.RecordRevision == 0 || v.ActivationRevision < v.RecordRevision || !validSHA256(v.RecordIdentitySHA256) || !validSHA256(v.SourceBindingSHA256) || v.SavedAtUnixMS <= 0 || v.IssuedAtUnixMS < v.SavedAtUnixMS ||
		v.ValidUntilUnixMS <= v.IssuedAtUnixMS || v.ValidUntilUnixMS-v.IssuedAtUnixMS > MaxPersistentTargetExecutionMS ||
		validateTemporaryTargetAuthority(v.Authority) != nil || v.Authority.Rule.RuleSpace != "main" || v.Authority.Rule.ResolutionKind != RuleResolutionConcreteRule ||
		ValidatePersistentTargetScopeShape(v.Scope) != nil || v.VerifiedTarget.Kind != TargetDomain || ValidateTargetIdentity(v.VerifiedTarget) != nil ||
		!validRouteCatalogPath(v.SelectedPath, v.Authority.Source.Profile, v.Authority.GraphGeneration) {
		return ErrPersistentTargetRoute
	}
	a, public := PublicTargetAddress(v.VerifiedAddress)
	if !public || !temporaryTargetFamilyMatches(v.VerifiedTarget.Family, a) {
		return ErrPersistentTargetRoute
	}
	identity, err := persistentExecutionIdentity(v)
	if err != nil || identity != v.IdentitySHA256 {
		return ErrPersistentTargetRoute
	}
	return nil
}

func persistentCollectionIdentity(v PersistentTargetRouteCollection) (string, error) {
	v.IdentitySHA256 = ""
	return routeCatalogDigest("netpilot/persistent-target-collection/v2", v)
}

func BuildPersistentTargetRouteCollection(v PersistentTargetRouteCollection) (PersistentTargetRouteCollection, error) {
	if len(v.Entries) > MaxPersistentTargetRoutes {
		return PersistentTargetRouteCollection{}, ErrPersistentTargetRoute
	}
	v.SchemaVersion = PersistentTargetRouteSchemaVersion
	v.Entries = append([]PersistentTargetRouteExecution{}, v.Entries...)
	sort.Slice(v.Entries, func(i, j int) bool { return v.Entries[i].RecordRevision > v.Entries[j].RecordRevision })
	var err error
	v.IdentitySHA256, err = persistentCollectionIdentity(v)
	if err != nil {
		return PersistentTargetRouteCollection{}, err
	}
	b, err := CanonicalPersistentTargetRouteCollectionBytes(v)
	if err != nil {
		return PersistentTargetRouteCollection{}, err
	}
	var out PersistentTargetRouteCollection
	if err := json.Unmarshal(b, &out); err != nil {
		return out, err
	}
	return out, nil
}

func CanonicalPersistentTargetRouteCollectionBytes(v PersistentTargetRouteCollection) ([]byte, error) {
	if v.SchemaVersion != PersistentTargetRouteSchemaVersion || v.Epoch == 0 || v.Entries == nil || len(v.Entries) > MaxPersistentTargetRoutes ||
		ValidateRouteCatalogSource(v.Source) != nil || !validNetworkContext(v.Network) || !validSHA256(v.CatalogIdentitySHA256) {
		return nil, ErrPersistentTargetRoute
	}
	ids := map[string]bool{}
	for i, entry := range v.Entries {
		if ValidatePersistentTargetRouteExecution(entry) != nil || entry.ActivationRevision > v.Epoch || ids[entry.RecordID] || i > 0 && entry.RecordRevision >= v.Entries[i-1].RecordRevision ||
			entry.Authority.Source != v.Source || entry.Authority.Network != v.Network || entry.Authority.CatalogIdentitySHA256 != v.CatalogIdentitySHA256 {
			return nil, ErrPersistentTargetRoute
		}
		ids[entry.RecordID] = true
	}
	id, err := persistentCollectionIdentity(v)
	if err != nil || id != v.IdentitySHA256 {
		return nil, ErrPersistentTargetRoute
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) > MaxPersistentTargetCollectionBytes {
		return nil, ErrPersistentTargetRoute
	}
	return b, nil
}

// Under one native owner, a revoked/removed ID can only be replaced by a newly
// committed record revision. Publication refresh can renew an execution lease,
// but cannot invent membership or erase a previously observed collection epoch.
func ValidatePersistentTargetSuccessor(before, after PersistentTargetRouteCollection) error {
	if _, err := CanonicalPersistentTargetRouteCollectionBytes(before); err != nil {
		return err
	}
	if _, err := CanonicalPersistentTargetRouteCollectionBytes(after); err != nil {
		return err
	}
	if before.Source.OwnerEpoch != after.Source.OwnerEpoch {
		return nil
	}
	if after.Epoch < before.Epoch {
		return ErrPersistentTargetRoute
	}
	prior := map[string]PersistentTargetRouteExecution{}
	for _, entry := range before.Entries {
		prior[entry.RecordID] = entry
	}
	for _, entry := range after.Entries {
		old, ok := prior[entry.RecordID]
		if !ok && entry.ActivationRevision <= before.Epoch {
			return ErrPersistentTargetRoute
		}
		if ok && (entry.ActivationRevision < old.ActivationRevision || entry.ActivationRevision != old.ActivationRevision && entry.ActivationRevision <= before.Epoch) {
			return ErrPersistentTargetRoute
		}
		if ok {
			if old.Authority.Rule != entry.Authority.Rule || old.Authority.Source.Profile != entry.Authority.Source.Profile || old.Authority.Source.ConfigurationRevision != entry.Authority.Source.ConfigurationRevision ||
				old.RecordRevision != entry.RecordRevision || old.RecordIdentitySHA256 != entry.RecordIdentitySHA256 || old.SourceBindingSHA256 != entry.SourceBindingSHA256 ||
				old.SavedAtUnixMS != entry.SavedAtUnixMS || old.VerifiedTarget != entry.VerifiedTarget || old.VerifiedAddress != entry.VerifiedAddress || old.SelectedPath != entry.SelectedPath {
				return ErrPersistentTargetRoute
			}
			a, _ := json.Marshal(old.Scope)
			b, _ := json.Marshal(entry.Scope)
			if !bytes.Equal(a, b) {
				return ErrPersistentTargetRoute
			}
		}
	}
	if after.Epoch == before.Epoch && len(before.Entries) != len(after.Entries) {
		return ErrPersistentTargetRoute
	}
	return nil
}
