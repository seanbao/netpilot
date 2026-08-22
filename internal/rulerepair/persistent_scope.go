package rulerepair

import (
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
)

// PersistentRepairScope is (domains OR suffixes) AND (addresses OR address
// providers) AND the original port/protocol. Empty groups never mean MATCH.
// Widening is an explicit reviewed input, not inferred from shared addresses.
type PersistentRepairScope = routing.PersistentTargetRouteScope

const (
	MaxPersistentRepairDomains   = 16
	MaxPersistentRepairAddresses = 32
	MaxPersistentRepairProviders = 8
)

func ExactPersistentRepairScope(target Target) (PersistentRepairScope, error) {
	address, ok := routing.PublicTargetAddress(target.Address)
	if !target.valid() || !ok || target.Identity.Kind != routing.TargetDomain || localRepairDomain(target.Identity.Value) {
		return PersistentRepairScope{}, ErrInput
	}
	return PersistentRepairScope{Domains: []string{target.Identity.Value}, DomainSuffixes: []string{},
		AddressPrefixes: []string{netip.PrefixFrom(address, address.BitLen()).String()}, AddressProviders: []string{}}, nil
}

func localRepairDomain(host string) bool {
	return host == "localhost" || host == "local" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local")
}

// canonicalRepairScope validates before copying to bound work even for an
// untrusted draft. Host normalization belongs in the editor, not in approval.
func canonicalRepairScope(input PersistentRepairScope) (PersistentRepairScope, error) {
	if len(input.Domains)+len(input.DomainSuffixes) == 0 || len(input.Domains)+len(input.DomainSuffixes) > MaxPersistentRepairDomains ||
		len(input.AddressPrefixes)+len(input.AddressProviders) == 0 || len(input.AddressPrefixes) > MaxPersistentRepairAddresses || len(input.AddressProviders) > MaxPersistentRepairProviders {
		return PersistentRepairScope{}, ErrInput
	}
	for _, domain := range append(slices.Clone(input.Domains), input.DomainSuffixes...) {
		if localRepairDomain(domain) || routing.ValidateTargetIdentity(routing.TargetIdentity{Kind: routing.TargetDomain, Value: domain, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}) != nil {
			return PersistentRepairScope{}, ErrInput
		}
	}
	for _, suffix := range input.DomainSuffixes {
		if !strings.Contains(suffix, ".") {
			return PersistentRepairScope{}, ErrInput
		}
	}
	for _, value := range input.AddressPrefixes {
		prefix, err := netip.ParsePrefix(value)
		if err != nil || prefix.Addr().Is4In6() || prefix.Addr().Zone() != "" || prefix.Masked().String() != value {
			return PersistentRepairScope{}, ErrInput
		}
	}
	for _, name := range input.AddressProviders {
		if !token(name, 256) {
			return PersistentRepairScope{}, ErrInput
		}
	}
	result := input
	for _, field := range []*[]string{&result.Domains, &result.DomainSuffixes, &result.AddressPrefixes, &result.AddressProviders} {
		*field = append([]string{}, (*field)...)
		slices.Sort(*field)
		if len(slices.Compact(slices.Clone(*field))) != len(*field) {
			return PersistentRepairScope{}, ErrInput
		}
	}
	return result, nil
}

func scopePredicate(s *Snapshot, scope PersistentRepairScope, target Target) (Predicate, error) {
	if s == nil || !target.valid() || target.Identity.Kind != routing.TargetDomain {
		return Predicate{}, ErrInput
	}
	domains, addresses := []Predicate{}, []Predicate{}
	for _, value := range scope.Domains {
		domains = append(domains, Predicate{Kind: "domain", Value: value})
	}
	for _, value := range scope.DomainSuffixes {
		domains = append(domains, Predicate{Kind: "domain_suffix", Value: value})
	}
	for _, value := range scope.AddressPrefixes {
		addresses = append(addresses, Predicate{Kind: "ip_cidr", Value: value})
	}
	for _, name := range scope.AddressProviders {
		provider, ok := s.providers[name]
		if !ok || !addressOnlyProvider(provider.Predicate) {
			return Predicate{}, ErrUnsupported
		}
		addresses = append(addresses, Predicate{Kind: "provider", Value: name})
	}
	union := func(rows []Predicate) Predicate {
		if len(rows) == 1 {
			return rows[0]
		}
		return Predicate{Kind: "any", Children: rows}
	}
	predicate := Predicate{Kind: "all", Children: []Predicate{union(domains), union(addresses),
		{Kind: "port", Value: strconv.Itoa(int(target.Identity.Port))}, {Kind: "network", Value: string(target.Identity.Protocol)}}}
	if s.evaluate(predicate, target) != Matches {
		return Predicate{}, ErrEvidence
	}
	return predicate, nil
}

func addressOnlyProvider(p Predicate) bool {
	switch p.Kind {
	case "ip_cidr":
		return true // Snapshot has already validated prefixes and budgets.
	case "any", "all":
		for _, child := range p.Children {
			if !addressOnlyProvider(child) {
				return false
			}
		}
		return len(p.Children) > 0
	default:
		// Domain/classical, opaque, negative and unknown provider conditions
		// cannot be presented as an address set. Never assume a missing set.
		return false
	}
}

func samePersistentScope(a, b PersistentRepairScope) bool { return reflect.DeepEqual(a, b) }
