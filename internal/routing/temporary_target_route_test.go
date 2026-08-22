package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func temporaryTargetFixture(t testing.TB) (TemporaryTargetRouteBuildInput, TemporaryTargetRouteRecord) {
	t.Helper()
	graph, policy, catalog := routeCatalogFixture(t)
	policy.EnforcementMode = RouteEnforcementEnforce
	network := rankNetwork(t, graph, policy)
	network.AndroidNetworkGeneration, network.DNSEpoch, network.RouteEpoch = 4, 3, 2
	var row RouteCatalogRule
	for _, candidate := range catalog.Rules {
		if candidate.RuleSpace == "main" && candidate.RuleIndex == 0 {
			row = candidate
			break
		}
	}
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{Graph: graph, Policy: policy,
		Evidence: RuleResolutionEvidence{MatchedRuleFingerprint: row.RuleFingerprint, Kind: row.ResolutionKind, OriginalPath: *row.OriginalPath}})
	if err != nil {
		t.Fatal(err)
	}
	target := TargetIdentity{Kind: TargetDomain, Value: "download.example.com", Port: 443, Protocol: TargetTCP, Family: TargetFamilyIPv4}
	input := TemporaryTargetRouteBuildInput{Context: TemporaryTargetRouteContext{Graph: graph, Policy: policy, Catalog: catalog, Network: network, Constraint: constraint, NowUnixMS: 1_000_000},
		RecordID: "ttr1:" + strings.Repeat("1", 32), Revision: 1, Rule: TemporaryTargetRuleBinding{RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true,
			RuleFingerprint: row.RuleFingerprint, ResolutionKind: row.ResolutionKind, OriginalPath: *row.OriginalPath},
		MatchScope: TemporaryTargetMatchScope{ExactTarget: &target}, SelectedPath: findBoundPath(t, policy.AllowedPaths, PathTypeDirect, "")}
	record, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	return input, record
}

func temporaryTargetConjunction(input TemporaryTargetRouteBuildInput, addresses ...string) TemporaryTargetRouteBuildInput {
	target := *input.MatchScope.ExactTarget
	proofs := make([]TemporaryTargetVerifiedAddress, 0, len(addresses))
	for _, address := range addresses {
		proofs = append(proofs, TemporaryTargetVerifiedAddress{Address: address,
			VerificationIdentitySHA256: routeCatalogTestHash("a"), VerifiedAtUnixMS: input.Context.NowUnixMS - 100, ValidUntilUnixMS: input.Context.NowUnixMS + 500})
	}
	input.MatchScope = TemporaryTargetMatchScope{DomainAndVerifiedAddresses: &TemporaryTargetDomainAddresses{Target: target, Addresses: proofs}}
	return input
}

func temporaryTargetExecution(t testing.TB, record TemporaryTargetRouteRecord, issued, until int64) TemporaryTargetRouteExecution {
	t.Helper()
	e, err := BuildTemporaryTargetRouteExecution(record, issued, until)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func temporaryTargetCollection(t testing.TB, authority TemporaryTargetRouteAuthority, epoch uint64, entries ...TemporaryTargetRouteExecution) TemporaryTargetRouteCollection {
	t.Helper()
	c, err := BuildTemporaryTargetRouteCollection(TemporaryTargetRouteCollectionInput{Epoch: epoch, Source: authority.Source,
		CatalogIdentitySHA256: authority.CatalogIdentitySHA256, Network: authority.Network, Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func temporaryTargetFlow(record TemporaryTargetRouteRecord, now int64) TemporaryTargetRouteMatchInput {
	target := temporaryTargetScopeTarget(record.MatchScope)
	return TemporaryTargetRouteMatchInput{Authority: record.Authority, NowUnixMS: now, Target: TargetInput{Hostname: target.Value, DestinationIP: "8.8.8.8",
		Port: target.Port, Protocol: target.Protocol, Family: target.Family, Source: TargetSourceDNS, Confidence: TargetConfidenceCorroborated, DNSValidUntilUnixMS: now + 10_000, NowUnixMS: now}}
}

func assertTemporaryMatch(t testing.TB, current TemporaryTargetRouteCollection, saved TemporaryTargetRouteExecution, input TemporaryTargetRouteMatchInput, want bool) {
	t.Helper()
	got, err := MatchTemporaryTargetRouteExecution(current, saved, input)
	if err != nil || got != want {
		t.Fatalf("match=%v want=%v err=%v", got, want, err)
	}
}

func TestTemporaryTargetRecordIsIndependentAndOwnsItsContent(t *testing.T) {
	input, record := temporaryTargetFixture(t)
	if record.ExpiresAtUnixMS-record.CreatedAtUnixMS != 15*60*1000 || record.Mode != TemporaryTargetExclusivePath || record.SelectedPath.Type != PathTypeDirect {
		t.Fatal("default directive differs")
	}
	encoded, err := CanonicalTemporaryTargetRouteRecordBytes(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"learning_scope", "target_epoch", "fallback", "secondary"} {
		if bytes.Contains(encoded, []byte(forbidden)) {
			t.Fatalf("record borrowed %s", forbidden)
		}
	}
	parsed, err := ParseCanonicalTemporaryTargetRouteRecord(encoded)
	if err != nil || !reflect.DeepEqual(parsed, record) {
		t.Fatalf("roundtrip: %v", err)
	}
	input.MatchScope.ExactTarget.Value = "another.example.com"
	parsed.MatchScope.ExactTarget.Value = "third.example.com"
	if record.MatchScope.ExactTarget.Value != "download.example.com" {
		t.Fatal("caller mutated immutable record")
	}
	if err := ValidateTemporaryTargetRouteRecord(input.Context, record); err != nil {
		t.Fatal(err)
	}

	groupInput, _ := temporaryTargetFixture(t)
	groupInput.SelectedPath = groupInput.Rule.OriginalPath
	group, err := BuildTemporaryTargetRouteRecord(groupInput)
	if err != nil {
		t.Fatal(err)
	}
	if group.SelectedPath.Type != PathTypeProxyGroup || group.SelectedPath.Name != "AUTO" || group.IdentitySHA256 == record.IdentitySHA256 {
		t.Fatal("group was flattened or identity lost selected entry")
	}
}

func TestTemporaryTargetLifetimeIsAbsoluteBoundedAndNotRenewedByRead(t *testing.T) {
	input, _ := temporaryTargetFixture(t)
	for _, seconds := range []uint32{0, 300, 900, 1800} {
		input.DurationSeconds = seconds
		r, err := BuildTemporaryTargetRouteRecord(input)
		if err != nil {
			t.Fatal(err)
		}
		ctx := input.Context
		ctx.NowUnixMS = r.ExpiresAtUnixMS - 1
		if err := ValidateTemporaryTargetRouteRecord(ctx, r); err != nil {
			t.Fatalf("lease ended early: %v", err)
		}
		ctx.NowUnixMS++
		if !errors.Is(ValidateTemporaryTargetRouteRecord(ctx, r), ErrTemporaryTargetRouteExpired) {
			t.Fatal("expiry inclusive")
		}
		ctx.NowUnixMS = r.CreatedAtUnixMS - 1
		if !errors.Is(ValidateTemporaryTargetRouteRecord(ctx, r), ErrTemporaryTargetRouteExpired) {
			t.Fatal("clock rollback admitted")
		}
	}
	for _, seconds := range []uint32{1, 299, 301, 899, 901, 1799, 1801, 3600, math.MaxUint32} {
		input.DurationSeconds = seconds
		if _, err := BuildTemporaryTargetRouteRecord(input); err == nil {
			t.Fatalf("accepted duration %d", seconds)
		}
	}
	input.DurationSeconds = 900
	input.Context.NowUnixMS = math.MaxInt64 - 1
	if _, err := BuildTemporaryTargetRouteRecord(input); err == nil {
		t.Fatal("overflowing absolute deadline")
	}
}

func TestTemporaryTargetAuthorityJoinsActualCatalogAndCoreConstraint(t *testing.T) {
	input, record := temporaryTargetFixture(t)
	// These are meaningful independently-valid fence substitutions, not just a
	// broken content hash: each record is rehashed before current-context check.
	cases := map[string]func(*TemporaryTargetRouteRecord){
		"owner": func(r *TemporaryTargetRouteRecord) {
			r.Authority.Source.OwnerEpoch = "rm1:" + strings.Repeat("c", 32) + ":1"
		},
		"artifact": func(r *TemporaryTargetRouteRecord) { r.Authority.Source.ArtifactSHA256 = routeCatalogTestHash("1") },
		"config": func(r *TemporaryTargetRouteRecord) {
			r.Authority.Source.ConfigurationRevision = routeCatalogTestHash("2")
		},
		"catalog":           func(r *TemporaryTargetRouteRecord) { r.Authority.CatalogIdentitySHA256 = routeCatalogTestHash("3") },
		"native_epoch":      func(r *TemporaryTargetRouteRecord) { r.Authority.Source.NativeEpoch++ },
		"rule_provider":     func(r *TemporaryTargetRouteRecord) { r.Authority.Source.RuleRevision = routeCatalogTestHash("4") },
		"proxy_provider":    func(r *TemporaryTargetRouteRecord) { r.Authority.Source.ProxyRevision = routeCatalogTestHash("5") },
		"network":           func(r *TemporaryTargetRouteRecord) { r.Authority.Network.Generation++ },
		"android_network":   func(r *TemporaryTargetRouteRecord) { r.Authority.Network.AndroidNetworkGeneration++ },
		"dns":               func(r *TemporaryTargetRouteRecord) { r.Authority.Network.DNSEpoch++ },
		"route_epoch":       func(r *TemporaryTargetRouteRecord) { r.Authority.Network.RouteEpoch++ },
		"actual_row":        func(r *TemporaryTargetRouteRecord) { r.Authority.Rule.RuleIndex = 1 },
		"rule_space":        func(r *TemporaryTargetRouteRecord) { r.Authority.Rule.RuleSpace = "sub:other" },
		"unknown_row_zero":  func(r *TemporaryTargetRouteRecord) { r.Authority.Rule.RuleIndexKnown = false },
		"wrong_fingerprint": func(r *TemporaryTargetRouteRecord) { r.Authority.Rule.RuleFingerprint = routeCatalogTestHash("7") },
		"wrong_original":    func(r *TemporaryTargetRouteRecord) { r.Authority.Rule.OriginalPath = r.SelectedPath },
		"graph_sha":         func(r *TemporaryTargetRouteRecord) { r.Authority.GraphSHA256 = routeCatalogTestHash("8") },
		"constraint_sha":    func(r *TemporaryTargetRouteRecord) { r.Authority.ConstraintSHA256 = routeCatalogTestHash("9") },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			bad := record
			change(&bad)
			bad.IdentitySHA256, _ = temporaryTargetRecordDigest(bad)
			if err := ValidateTemporaryTargetRouteRecord(input.Context, bad); err == nil {
				t.Fatal("accepted foreign authority")
			}
		})
	}
	for _, change := range []func(*TemporaryTargetRouteBuildInput){
		func(i *TemporaryTargetRouteBuildInput) { i.SelectedPath.GraphGeneration++ },
		func(i *TemporaryTargetRouteBuildInput) { i.SelectedPath.ProfileID = "other" },
		func(i *TemporaryTargetRouteBuildInput) { i.SelectedPath.Name = "REJECT" },
		func(i *TemporaryTargetRouteBuildInput) {
			i.Rule.RuleIndex = 2
			i.Rule.RuleFingerprint = routeCatalogTestHash("6")
		},
	} {
		bad := input
		change(&bad)
		if _, err := BuildTemporaryTargetRouteRecord(bad); err == nil {
			t.Fatal("accepted unbound path or rejected row")
		}
	}
}

func TestTemporaryTargetPreservesFixedAndSelectedCandidateFences(t *testing.T) {
	input, _ := temporaryTargetFixture(t)
	fixed := input.Rule.OriginalPath
	resolve := func(selected SelectedRuleConstraint) RuleConstraint {
		c, err := ResolveRuleConstraint(RuleConstraintResolutionInput{Graph: input.Context.Graph, Policy: input.Context.Policy,
			Evidence: RuleResolutionEvidence{MatchedRuleFingerprint: input.Rule.RuleFingerprint, Kind: input.Rule.ResolutionKind, OriginalPath: input.Rule.OriginalPath}, SelectedRule: &selected})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	input.Context.Constraint = resolve(SelectedRuleConstraint{MatchedRuleFingerprint: input.Rule.RuleFingerprint, FixedPath: &fixed})
	if _, err := BuildTemporaryTargetRouteRecord(input); err == nil {
		t.Fatal("temporary DIRECT bypassed fixed group")
	}
	input.SelectedPath = fixed
	if _, err := BuildTemporaryTargetRouteRecord(input); err != nil {
		t.Fatalf("same fixed entry rejected: %v", err)
	}
	direct := findBoundPath(t, input.Context.Policy.AllowedPaths, PathTypeDirect, "")
	input.Context.Constraint = resolve(SelectedRuleConstraint{MatchedRuleFingerprint: input.Rule.RuleFingerprint, CandidatePaths: []BoundPathRef{direct}, ForbiddenPaths: []BoundPathRef{}})
	if _, err := BuildTemporaryTargetRouteRecord(input); err == nil {
		t.Fatal("temporary group bypassed selected-only DIRECT")
	}
	input.SelectedPath = direct
	if _, err := BuildTemporaryTargetRouteRecord(input); err != nil {
		t.Fatal(err)
	}
}

func TestTemporaryTargetOneofAndVerifiedAddressReferencesAreStrict(t *testing.T) {
	input, _ := temporaryTargetFixture(t)
	input = temporaryTargetConjunction(input, "8.8.8.8", "1.1.1.1")
	r, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	if r.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address != "1.1.1.1" {
		t.Fatal("address set not canonical")
	}
	input.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "4.4.4.4"
	if r.MatchScope.DomainAndVerifiedAddresses.Addresses[1].Address != "8.8.8.8" {
		t.Fatal("caller aliased proof set")
	}
	cases := map[string]func(*TemporaryTargetRouteBuildInput){
		"empty": func(i *TemporaryTargetRouteBuildInput) { i.MatchScope = TemporaryTargetMatchScope{} },
		"both": func(i *TemporaryTargetRouteBuildInput) {
			target := i.MatchScope.DomainAndVerifiedAddresses.Target
			i.MatchScope.ExactTarget = &target
		},
		"ip_only": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Target.Kind = TargetIPv4
			i.MatchScope.DomainAndVerifiedAddresses.Target.Value = "8.8.8.8"
		},
		"empty_addresses": func(i *TemporaryTargetRouteBuildInput) { i.MatchScope.DomainAndVerifiedAddresses.Addresses = nil },
		"duplicate_address": func(i *TemporaryTargetRouteBuildInput) {
			a := i.MatchScope.DomainAndVerifiedAddresses
			i.MatchScope.DomainAndVerifiedAddresses.Addresses = append(a.Addresses, a.Addresses[0])
		},
		"private": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "192.168.1.2"
		},
		"fake": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "198.18.0.4"
		},
		"cgnat": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "100.64.0.1"
		},
		"mapped_v4": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "::ffff:8.8.8.8"
		},
		"wrong_family": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "2606:4700:4700::1111"
		},
		"no_verification": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses[0].VerificationIdentitySHA256 = ""
		},
		"expired_verification_at_create": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses[0].ValidUntilUnixMS = i.Context.NowUnixMS
		},
		"future_verification": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses[0].VerifiedAtUnixMS = i.Context.NowUnixMS + 1
		},
		"too_many": func(i *TemporaryTargetRouteBuildInput) {
			i.MatchScope.DomainAndVerifiedAddresses.Addresses = make([]TemporaryTargetVerifiedAddress, 9)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			bad, _ := temporaryTargetFixture(t)
			bad = temporaryTargetConjunction(bad, "8.8.8.8")
			change(&bad)
			if _, err := BuildTemporaryTargetRouteRecord(bad); err == nil {
				t.Fatal("invalid scope accepted")
			}
		})
	}
}

func TestTemporaryTargetMatchesOnlyExactDomainAddressPortProtocolFamily(t *testing.T) {
	input, _ := temporaryTargetFixture(t)
	input = temporaryTargetConjunction(input, "8.8.8.8")
	r, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	e := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+10_000)
	c := temporaryTargetCollection(t, r.Authority, 1, e)
	flow := temporaryTargetFlow(r, r.CreatedAtUnixMS+100)
	assertTemporaryMatch(t, c, e, flow, true)
	changes := map[string]func(*TemporaryTargetRouteMatchInput){
		"shared_IP_other_domain": func(f *TemporaryTargetRouteMatchInput) { f.Target.Hostname = "other.example.com" },
		"IP_only_same_address": func(f *TemporaryTargetRouteMatchInput) {
			f.Target.Hostname = ""
			f.Target.Source = TargetSourceIP
			f.Target.DNSValidUntilUnixMS = 0
		},
		"same_domain_other_address": func(f *TemporaryTargetRouteMatchInput) { f.Target.DestinationIP = "1.1.1.1" },
		"port":                      func(f *TemporaryTargetRouteMatchInput) { f.Target.Port = 8443 },
		"UDP":                       func(f *TemporaryTargetRouteMatchInput) { f.Target.Protocol = TargetUDP },
		"family":                    func(f *TemporaryTargetRouteMatchInput) { f.Target.Family = TargetFamilyAny },
		"expired_DNS":               func(f *TemporaryTargetRouteMatchInput) { f.Target.DNSValidUntilUnixMS = f.NowUnixMS },
		"expired_sniffed_DNS_context": func(f *TemporaryTargetRouteMatchInput) {
			f.Target.Source = TargetSourceSniffed
			f.Target.DNSValidUntilUnixMS = f.NowUnixMS
		},
		"expired_explicit_DNS_context": func(f *TemporaryTargetRouteMatchInput) {
			f.Target.Source = TargetSourceExplicit
			f.Target.DNSValidUntilUnixMS = f.NowUnixMS
		},
		"conflicted_mapping":        func(f *TemporaryTargetRouteMatchInput) { f.Target.MappingConflicted = true },
		"unknown_actual_IP":         func(f *TemporaryTargetRouteMatchInput) { f.Target.DestinationIP = "" },
		"configured_synthetic_pool": func(f *TemporaryTargetRouteMatchInput) { f.ActualDestinationIsFakeIP = true },
		"synthetic_benchmark":       func(f *TemporaryTargetRouteMatchInput) { f.Target.DestinationIP = "198.18.0.4" },
		"late_private_hosts": func(f *TemporaryTargetRouteMatchInput) {
			f.Target.DestinationIP = "10.1.2.3"
			f.Target.Source = TargetSourceHosts
		},
		"original_private":      func(f *TemporaryTargetRouteMatchInput) { f.OriginalDestinationIP = "192.168.1.3" },
		"localhost":             func(f *TemporaryTargetRouteMatchInput) { f.Target.Hostname = "localhost" },
		"different_actual_rule": func(f *TemporaryTargetRouteMatchInput) { f.Authority.Rule.RuleIndex++ },
		"different_owner": func(f *TemporaryTargetRouteMatchInput) {
			f.Authority.Source.OwnerEpoch = "rm1:" + strings.Repeat("c", 32) + ":1"
		},
		"provider_replaced": func(f *TemporaryTargetRouteMatchInput) { f.Authority.Source.ProxyRevision = routeCatalogTestHash("2") },
		"different_network": func(f *TemporaryTargetRouteMatchInput) { f.Authority.Network.Generation++ },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) { bad := flow; change(&bad); assertTemporaryMatch(t, c, e, bad, false) })
	}
	// The original synthetic IP is NOT the actual current IP: a legitimate
	// current fake-IP mapping to this public address remains usable.
	fake := flow
	fake.Target.Source = TargetSourceFakeIP
	fake.Target.Confidence = TargetConfidenceCurrentMapping
	fake.Target.DestinationIsFakeIP = true
	fake.Target.DNSValidUntilUnixMS = 0
	fake.OriginalDestinationIP = "198.18.0.4"
	fake.OriginalDestinationIsFakeIP = true
	assertTemporaryMatch(t, c, e, fake, true)
	fake.Target.DestinationIP = "192.168.1.2"
	assertTemporaryMatch(t, c, e, fake, false)
	// F12 explicitly has a different scope: same domain, another legal address.
	exactInput, exact := temporaryTargetFixture(t)
	_ = exactInput
	ee := temporaryTargetExecution(t, exact, exact.CreatedAtUnixMS, exact.CreatedAtUnixMS+10_000)
	ec := temporaryTargetCollection(t, exact.Authority, 1, ee)
	otherAddress := temporaryTargetFlow(exact, exact.CreatedAtUnixMS+100)
	otherAddress.Target.DestinationIP = "1.1.1.1"
	assertTemporaryMatch(t, ec, ee, otherAddress, true)
}

func TestTemporaryTargetIPv6ConjunctionAndIPIdentityRemainDistinct(t *testing.T) {
	input, _ := temporaryTargetFixture(t)
	input.MatchScope.ExactTarget.Family = TargetFamilyIPv6
	input = temporaryTargetConjunction(input, "2606:4700:4700::1111")
	r, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	e := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+10_000)
	c := temporaryTargetCollection(t, r.Authority, 1, e)
	f := temporaryTargetFlow(r, r.CreatedAtUnixMS+1)
	f.Target.DestinationIP = "2606:4700:4700::1111"
	assertTemporaryMatch(t, c, e, f, true)
	f.Target.DestinationIP = "2606:4700:4700::1001"
	assertTemporaryMatch(t, c, e, f, false)
	input, _ = temporaryTargetFixture(t)
	*input.MatchScope.ExactTarget = TargetIdentity{Kind: TargetIPv4, Value: "8.8.8.8", Port: 443, Protocol: TargetTCP, Family: TargetFamilyIPv4}
	r, err = BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	e = temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+10_000)
	c = temporaryTargetCollection(t, r.Authority, 1, e)
	f = temporaryTargetFlow(r, r.CreatedAtUnixMS+1)
	f.Target.Hostname = ""
	f.Target.Source = TargetSourceIP
	f.Target.DNSValidUntilUnixMS = 0
	assertTemporaryMatch(t, c, e, f, true)
	f.Target.Hostname = "download.example.com"
	f.Target.Source = TargetSourceDNS
	f.Target.DNSValidUntilUnixMS = f.NowUnixMS + 1000
	assertTemporaryMatch(t, c, e, f, false)
}

func TestTemporaryTargetProjectionRefreshDoesNotRenewSavedAttemptOrRevokeUnchangedRecord(t *testing.T) {
	input, r := temporaryTargetFixture(t)
	old := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+1000)
	before := temporaryTargetCollection(t, r.Authority, 1, old)
	fresh := temporaryTargetExecution(t, r, r.CreatedAtUnixMS+100, r.CreatedAtUnixMS+5000)
	after := temporaryTargetCollection(t, r.Authority, 1, fresh)
	if before.IdentitySHA256 != after.IdentitySHA256 || old.IdentitySHA256 == fresh.IdentitySHA256 {
		t.Fatal("durable set and per-issuance identity conflated")
	}
	if err := ValidateTemporaryTargetRouteCollectionTransition(before, after); err != nil {
		t.Fatal(err)
	}
	assertTemporaryMatch(t, after, old, temporaryTargetFlow(r, r.CreatedAtUnixMS+500), true)
	assertTemporaryMatch(t, after, old, temporaryTargetFlow(r, r.CreatedAtUnixMS+1000), false)
	assertTemporaryMatch(t, after, fresh, temporaryTargetFlow(r, r.CreatedAtUnixMS+1000), true)
	if _, err := BuildTemporaryTargetRouteExecution(r, r.CreatedAtUnixMS+1, r.ExpiresAtUnixMS+1); err == nil {
		t.Fatal("refresh renewed absolute record lease")
	}
	input.RecordID = "ttr1:" + strings.Repeat("2", 32)
	input.MatchScope.ExactTarget.Value = "another.example.com"
	other, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	otherExecution := temporaryTargetExecution(t, other, other.CreatedAtUnixMS, other.CreatedAtUnixMS+5000)
	withOther := temporaryTargetCollection(t, r.Authority, 2, fresh, otherExecution)
	if err := ValidateTemporaryTargetRouteCollectionTransition(after, withOther); err != nil {
		t.Fatal(err)
	}
	assertTemporaryMatch(t, withOther, old, temporaryTargetFlow(r, r.CreatedAtUnixMS+500), true)
	// Removing the other target must likewise leave this record usable.
	withoutOther := temporaryTargetCollection(t, r.Authority, 3, fresh)
	assertTemporaryMatch(t, withoutOther, old, temporaryTargetFlow(r, r.CreatedAtUnixMS+500), true)
}

func TestTemporaryTargetRevokeReplaceExpiryAndRollbackInvalidateSavedExecution(t *testing.T) {
	input, r := temporaryTargetFixture(t)
	e := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.ExpiresAtUnixMS)
	old := temporaryTargetCollection(t, r.Authority, 1, e)
	revoked := temporaryTargetCollection(t, r.Authority, 2)
	if err := ValidateTemporaryTargetRouteCollectionTransition(old, revoked); err != nil {
		t.Fatal(err)
	}
	assertTemporaryMatch(t, revoked, e, temporaryTargetFlow(r, r.CreatedAtUnixMS+1), false)
	if err := ValidateTemporaryTargetRouteCollectionTransition(revoked, old); err == nil {
		t.Fatal("old snapshot reinstalled after revoke")
	}
	input.Revision++
	input.SelectedPath = input.Rule.OriginalPath
	replacement, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	re := temporaryTargetExecution(t, replacement, replacement.CreatedAtUnixMS, replacement.ExpiresAtUnixMS)
	next := temporaryTargetCollection(t, r.Authority, 2, re)
	if err := ValidateTemporaryTargetRouteCollectionTransition(old, next); err != nil {
		t.Fatal(err)
	}
	assertTemporaryMatch(t, next, e, temporaryTargetFlow(r, r.CreatedAtUnixMS+1), false)
	assertTemporaryMatch(t, next, re, temporaryTargetFlow(replacement, replacement.CreatedAtUnixMS+1), true)
	assertTemporaryMatch(t, old, e, temporaryTargetFlow(r, r.ExpiresAtUnixMS), false)
	assertTemporaryMatch(t, old, e, temporaryTargetFlow(r, r.CreatedAtUnixMS-1), false)
	sameEpochChanged := temporaryTargetCollection(t, r.Authority, 1, re)
	if err := ValidateTemporaryTargetRouteCollectionTransition(old, sameEpochChanged); err == nil {
		t.Fatal("same epoch changed record set")
	}
	input.Revision = 1
	unversioned, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	unversionedExecution := temporaryTargetExecution(t, unversioned, unversioned.CreatedAtUnixMS, unversioned.ExpiresAtUnixMS)
	unversionedCollection := temporaryTargetCollection(t, r.Authority, 2, unversionedExecution)
	if err := ValidateTemporaryTargetRouteCollectionTransition(old, unversionedCollection); err == nil {
		t.Fatal("higher collection epoch rewrote same record revision")
	}
}

func TestTemporaryTargetCollectionRejectsOverlapsDuplicatesAndOverflowWithoutDropping(t *testing.T) {
	input, r := temporaryTargetFixture(t)
	e := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+5000)
	base := TemporaryTargetRouteCollectionInput{Epoch: 1, Source: r.Authority.Source, CatalogIdentitySHA256: r.Authority.CatalogIdentitySHA256, Network: r.Authority.Network}
	base.Entries = []TemporaryTargetRouteExecution{e, e}
	if _, err := BuildTemporaryTargetRouteCollection(base); !errors.Is(err, ErrTemporaryTargetRouteConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	input.RecordID = "ttr1:" + strings.Repeat("2", 32)
	input = temporaryTargetConjunction(input, "8.8.8.8")
	conj, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	ce := temporaryTargetExecution(t, conj, conj.CreatedAtUnixMS, conj.CreatedAtUnixMS+5000)
	base.Entries = []TemporaryTargetRouteExecution{e, ce}
	if _, err := BuildTemporaryTargetRouteCollection(base); !errors.Is(err, ErrTemporaryTargetRouteConflict) {
		t.Fatalf("exact/conjunction overlap: %v", err)
	}
	input.RecordID = "ttr1:" + strings.Repeat("3", 32)
	input.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "1.1.1.1"
	disjoint, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	de := temporaryTargetExecution(t, disjoint, disjoint.CreatedAtUnixMS, disjoint.CreatedAtUnixMS+5000)
	base.Entries = []TemporaryTargetRouteExecution{de, ce}
	collection, err := BuildTemporaryTargetRouteCollection(base)
	if err != nil {
		t.Fatalf("disjoint address conjunctions conflict: %v", err)
	}
	if len(collection.Entries) != 2 {
		t.Fatal("dropped entry")
	}
	base.Entries = make([]TemporaryTargetRouteExecution, MaxTemporaryTargetRoutes+1)
	if _, err := BuildTemporaryTargetRouteCollection(base); !errors.Is(err, ErrTemporaryTargetRouteCapacity) {
		t.Fatalf("capacity: %v", err)
	}
	base.Entries = nil
	for n := 1; n <= MaxTemporaryTargetRoutes; n++ {
		one, _ := temporaryTargetFixture(t)
		one.RecordID = fmt.Sprintf("ttr1:%032x", n)
		one.MatchScope.ExactTarget.Value = fmt.Sprintf("target%d.example.com", n)
		record, err := BuildTemporaryTargetRouteRecord(one)
		if err != nil {
			t.Fatal(err)
		}
		base.Entries = append(base.Entries, temporaryTargetExecution(t, record, record.CreatedAtUnixMS, record.CreatedAtUnixMS+5000))
	}
	full, err := BuildTemporaryTargetRouteCollection(base)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Entries) != MaxTemporaryTargetRoutes {
		t.Fatal("valid capacity boundary truncated")
	}
	foreign := base
	foreign.Source.NativeEpoch++
	if _, err := BuildTemporaryTargetRouteCollection(foreign); !errors.Is(err, ErrTemporaryTargetRouteFence) {
		t.Fatalf("mixed source collection: %v", err)
	}
}

func TestTemporaryTargetHistoricalProofAdmissionDoesNotReplaceCurrentDNSAuthority(t *testing.T) {
	input, _ := temporaryTargetFixture(t)
	input = temporaryTargetConjunction(input, "8.8.8.8")
	r, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	e := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+5000)
	c := temporaryTargetCollection(t, r.Authority, 1, e)
	// The user's approved static address set remains, although the original
	// verification is now historical. THIS flow has independent fresh DNS.
	fresh := temporaryTargetFlow(r, r.CreatedAtUnixMS+700)
	assertTemporaryMatch(t, c, e, fresh, true)
	stale := fresh
	stale.Target.DNSValidUntilUnixMS = r.CreatedAtUnixMS + 500
	assertTemporaryMatch(t, c, e, stale, false)
	input.Context.NowUnixMS = fresh.NowUnixMS
	if _, err := BuildTemporaryTargetRouteRecord(input); !errors.Is(err, ErrTemporaryTargetRouteExpired) {
		t.Fatalf("expired proof reused for new approval: %v", err)
	}
}

func TestTemporaryTargetCanonicalJSONRejectsTamperingAndRetainsNoAliases(t *testing.T) {
	input, _ := temporaryTargetFixture(t)
	input = temporaryTargetConjunction(input, "8.8.8.8")
	r, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	e := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+5000)
	c := temporaryTargetCollection(t, r.Authority, 1, e)
	b, err := CanonicalTemporaryTargetRouteCollectionBytes(c)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalTemporaryTargetRouteCollection(b)
	if err != nil || !reflect.DeepEqual(parsed, c) {
		t.Fatalf("collection roundtrip: %v", err)
	}
	for name, raw := range map[string][]byte{
		"trailing":        append(append([]byte{}, b...), []byte("{}")...),
		"whitespace":      append([]byte(" "), b...),
		"unknown":         bytes.Replace(b, []byte(`"epoch":1`), []byte(`"epoch":1,"fallback":"DIRECT"`), 1),
		"duplicate_field": bytes.Replace(b, []byte(`"epoch":1`), []byte(`"epoch":1,"epoch":1`), 1),
		"wrong_deadline":  bytes.Replace(b, []byte(`"valid_until_unix_ms":1005000`), []byte(`"valid_until_unix_ms":1006000`), 1),
		"bad_identity":    bytes.Replace(b, []byte(`"revision":1`), []byte(`"revision":2`), 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseCanonicalTemporaryTargetRouteCollection(raw); err == nil {
				t.Fatal("accepted invalid canonical content")
			}
		})
	}
	r.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "1.1.1.1"
	e.Record.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "4.4.4.4"
	parsed.Entries[0].Record.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "9.9.9.9"
	after, err := CanonicalTemporaryTargetRouteCollectionBytes(c)
	if err != nil || !bytes.Equal(after, b) {
		t.Fatal("input/decode aliases changed current collection")
	}
	var object map[string]any
	if err := json.Unmarshal(b, &object); err != nil {
		t.Fatal(err)
	}
	if len(b) > MaxTemporaryTargetRouteCollectionBytes {
		t.Fatal("exceeded collection wire budget")
	}
}
