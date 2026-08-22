package rulerepair

import (
	"reflect"
	"testing"
)

func TestPortableRepairInputRetainsEditingScopeWithoutAuthority(t *testing.T) {
	f := persistentFixture(t)
	scope := exactPersistentScope(t, f)
	scope.DomainSuffixes = []string{"example.com"}
	scope.AddressProviders = []string{"missing address provider"}
	v, err := NewPersistentRepairInput(f.failure.input.Target, scope, "missing proxy group", "disabled")
	if err != nil {
		t.Fatal(err)
	}
	// Missing runtime resources are retained as editing data, not treated as a
	// verified source. The actual later preview must resolve current resources.
	copy := ClonePersistentRepairInputs([]PersistentRepairInput{v})
	if !reflect.DeepEqual(copy[0], v) {
		t.Fatal("editing metadata changed")
	}
	copy[0].Scope.Domains[0] = "changed.example"
	if reflect.DeepEqual(copy[0], v) || ValidatePersistentRepairInput(copy[0]) == nil {
		t.Fatal("mutable or unbound copied input")
	}
	for _, change := range []string{"reject", "local", "unsorted", "no_domain", "no_address", "state"} {
		t.Run(change, func(t *testing.T) {
			bad := ClonePersistentRepairInputs([]PersistentRepairInput{v})[0]
			switch change {
			case "reject":
				bad.Path = "REJECT"
			case "local":
				bad.Target.Address = "127.0.0.1"
			case "unsorted":
				bad.Scope.Domains = []string{"z.example", "a.example"}
			case "no_domain":
				bad.Scope.Domains, bad.Scope.DomainSuffixes = nil, nil
			case "no_address":
				bad.Scope.AddressPrefixes, bad.Scope.AddressProviders = nil, nil
			case "state":
				bad.PreviousState = "confirmed_active"
			}
			bad.IdentitySHA256 = persistentRepairInputIdentity(bad)
			if ValidatePersistentRepairInput(bad) == nil {
				t.Fatal("invalid input accepted despite a recomputed hash")
			}
		})
	}
}
