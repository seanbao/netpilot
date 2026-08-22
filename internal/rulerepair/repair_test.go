package rulerepair

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

const testNow int64 = 1_800_000_000_000

func sha(c string) string { return "sha256:" + strings.Repeat(c, 64) }
func raw(c string) string { return strings.Repeat(c, 64) }

type fixture struct {
	snapshot  *Snapshot
	failure   *Failure
	input     ComparisonInput
	authority RepairAuthority
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	s, err := FreezeSnapshot(SnapshotInput{ProfileID: "fixture-profile", ConfigurationRevision: sha("1"), ArtifactSHA256: sha("2"), CapturedRulesRevision: sha("3"), Rules: []Rule{
		{Fingerprint: sha("4"), Source: "imported", Path: "Proxy", Disposition: "route", Predicate: Predicate{Kind: "provider", Value: "download-domains"}},
		{Fingerprint: sha("5"), Source: "imported", Path: "DIRECT", Disposition: "route", Predicate: Predicate{Kind: "provider", Value: "existing-cidrs"}},
		{Fingerprint: sha("6"), Source: "imported", Path: "Proxy", Disposition: "route", Predicate: Predicate{Kind: "match"}},
	}, Providers: []Provider{
		{Name: "download-domains", ContentRevision: sha("7"), Predicate: Predicate{Kind: "domain_suffix", Value: "downloads.example"}},
		{Name: "existing-cidrs", ContentRevision: sha("8"), Predicate: Predicate{Kind: "ip_cidr", Value: "192.0.2.0/24"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	target := Target{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "cdn.downloads.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv4}, Address: "192.0.2.42"}
	context := Context{SnapshotIdentity: s.Identity(), OwnerEpoch: "owner-1", NetworkContextID: "wifi-1", DNSContextID: "dns-epoch-1"}
	f, err := FreezeFailure(s, FailureInput{ReceiptID: "actual-flow-1", Context: context, Target: target, HostSource: routing.TargetSourceExplicit, HostConfidence: routing.TargetConfidenceObserved, RuleIndex: 0, RuleFingerprint: sha("4"), OriginalPath: "Proxy", FinalNode: "FixtureNode", Inbound: "tun", ObservedUnixMS: testNow - 1000, Signal: TLSFailure}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	g := DiagnosticGrant{ID: "single-use-grant-1", Purpose: "diagnostic_only", Context: context, Target: target, OriginalRuleFingerprint: sha("4"), OriginalPath: "Proxy", AlternativePath: "DIRECT", IssuedUnixMS: testNow - 900, ExpiresUnixMS: testNow + 60_000, MaxDurationMS: 15000, MaxReadBytes: targetverify.MaxReadBytes, MaxWrittenBytes: targetverify.MaxWriteBytes}
	original := VerificationInput{ReceiptID: "verify-original", GrantID: g.ID, Context: context, Target: target, Name: target.Identity.Value, Resolution: "pinned_address", StartedUnixMS: testNow - 500, FinishedUnixMS: testNow - 300, Result: targetverify.Result{Path: "Proxy", Target: target.Identity, ContextValid: true, ElapsedMS: 200, ReadBytes: 1024, WrittenBytes: 128, Layers: []targetverify.Layer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "failed", Failure: "network_error"}}}}
	alternative := clone(original)
	alternative.ReceiptID = "verify-alternative"
	alternative.Result.Path = "DIRECT"
	alternative.Result.Layers = []targetverify.Layer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "verified"}}
	alternative.Result.CertificateSHA256 = raw("a")
	return fixture{s, f, ComparisonInput{Grant: g, Original: original, Alternative: alternative}, RepairAuthority{Context: context, CanOverrideConcreteRule: true, AllowedPaths: []string{"DIRECT"}}}
}

func (f fixture) comparison(t *testing.T) *Comparison {
	t.Helper()
	c, err := FreezeComparison(f.snapshot, f.failure, f.input, testNow)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func (f fixture) proposal(t *testing.T) *Proposal {
	t.Helper()
	p, err := NewProposal(f.snapshot, f.failure, f.comparison(t), f.authority, testNow, 60_000)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConcreteRuleRecoveryProducesExactTemporarySuggestion(t *testing.T) {
	f := newFixture(t)
	p := f.proposal(t)
	v := p.View()
	if v.Status != "suggested" || v.BusinessCompletion != "unconfirmed" || v.VerifiedLayer != "tls" || v.StorageClass != "temporary_target_exception" || !v.NewConnectionsOnly {
		t.Fatalf("misstated result: %+v", v)
	}
	if v.InsertBeforeIndex != 0 || v.InsertBeforeFingerprint != f.failure.input.RuleFingerprint || v.FailureIdentity != f.failure.Identity() || v.ComparisonIdentity == "" {
		t.Fatalf("missing anchor or provenance: %+v", v)
	}
	if v.ExpiresUnixMS != testNow+60_000 || v.Path != "DIRECT" {
		t.Fatalf("incorrect temporary scope: %+v", v)
	}
	if _, err := p.ValidateForApply(f.snapshot, f.authority.Context, f.authority, v.Identity, testNow); err != nil {
		t.Fatal(err)
	}
	// The current rule does match; the later address rule is a counterfactual,
	// not an executed rule or proof that the VPN already recovered.
	a, err := f.snapshot.AnalyzePriority(f.authority.Context, f.failure.input.Target, 0, sha("4"))
	if err != nil || !a.Complete || len(a.Later) != 2 || a.Later[0].PredicateResult != Matches || a.Later[0].Executed || a.Later[0].Path != "DIRECT" {
		t.Fatalf("analysis: %+v, %v", a, err)
	}
}

func TestRepairCannotAffectSharedIPOtherDomainsPortsOrProtocols(t *testing.T) {
	f := newFixture(t)
	v := f.proposal(t).View()
	target := f.failure.input.Target
	if got := f.snapshot.evaluate(v.Predicate, target); got != Matches {
		t.Fatalf("target missed: %s", got)
	}
	cases := []struct {
		name   string
		mutate func(*Target)
	}{
		{"shared_ip_other_domain", func(t *Target) { t.Identity.Value = "other.downloads.example" }},
		{"parent_domain", func(t *Target) { t.Identity.Value = "downloads.example" }},
		{"different_ip", func(t *Target) { t.Address = "192.0.2.43" }},
		{"other_port", func(t *Target) { t.Identity.Port = 8443 }},
		{"udp_or_quic", func(t *Target) { t.Identity.Protocol = routing.TargetUDP }},
		{"literal_ip", func(t *Target) { t.Identity.Kind = routing.TargetIPv4; t.Identity.Value = t.Address }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			other := target
			tc.mutate(&other)
			if got := f.snapshot.evaluate(v.Predicate, other); got != DoesNotMatch {
				t.Fatalf("widened exception: %s", got)
			}
		})
	}
}

func TestImmutableEvidenceAndReviewCopies(t *testing.T) {
	f := newFixture(t)
	c := f.comparison(t)
	p, err := NewProposal(f.snapshot, f.failure, c, f.authority, testNow, 60_000)
	if err != nil {
		t.Fatal(err)
	}
	before := p.View()
	f.input.Alternative.Result.Layers[1].Outcome = "failed"
	input := c.Input()
	input.Grant.AlternativePath = "other"
	input.Alternative.Result.Layers[1].Outcome = "failed"
	view := p.View()
	view.Predicate.Children[0].Value = "example"
	view.Path = "other"
	snapshot := f.snapshot.Input()
	snapshot.Rules[0].Path = "other"
	snapshot.Providers[0].Predicate.Value = "example"
	if !reflect.DeepEqual(before, p.View()) || c.Input().Alternative.Result.Layers[1].Outcome != "verified" || f.snapshot.Input().Rules[0].Path != "Proxy" {
		t.Fatal("caller mutation changed frozen evidence")
	}
}

func TestComparisonRejectsConfoundedOrInsufficientEvidence(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ComparisonInput)
	}{
		{"different_address", func(c *ComparisonInput) { c.Alternative.Target.Address = "192.0.2.43" }},
		{"different_domain", func(c *ComparisonInput) { c.Alternative.Target.Identity.Value = "api.downloads.example" }},
		{"different_sni", func(c *ComparisonInput) { c.Alternative.Name = "api.downloads.example" }},
		{"dns_also_changed", func(c *ComparisonInput) { c.Alternative.Resolution = "normal_resolver" }},
		{"network_changed", func(c *ComparisonInput) { c.Alternative.Context.NetworkContextID = "mobile-2" }},
		{"owner_changed", func(c *ComparisonInput) { c.Alternative.Context.OwnerEpoch = "owner-2" }},
		{"dns_epoch_changed", func(c *ComparisonInput) { c.Alternative.Context.DNSContextID = "dns-epoch-2" }},
		{"wrong_actual_path", func(c *ComparisonInput) { c.Alternative.Result.Path = "OtherProxy" }},
		{"no_grant", func(c *ComparisonInput) { c.Grant.ID = "" }},
		{"wrong_grant_purpose", func(c *ComparisonInput) { c.Grant.Purpose = "route" }},
		{"expired_grant", func(c *ComparisonInput) { c.Grant.ExpiresUnixMS = testNow }},
		{"old_check_new_grant", func(c *ComparisonInput) { c.Original.StartedUnixMS = c.Grant.IssuedUnixMS - 1 }},
		{"same_receipt_twice", func(c *ComparisonInput) { c.Alternative.ReceiptID = c.Original.ReceiptID }},
		{"healthy_original", func(c *ComparisonInput) {
			c.Original.Result.Layers = clone(c.Alternative.Result.Layers)
			c.Original.Result.CertificateSHA256 = raw("b")
		}},
		{"timeout_not_proven_failure", func(c *ComparisonInput) { c.Original.Result.Layers[1].Failure = "timeout" }},
		{"cancellation_not_failure", func(c *ComparisonInput) { c.Original.Result.Layers[1].Failure = "canceled" }},
		{"adapter_return_is_not_recovery", func(c *ComparisonInput) {
			c.Alternative.Result.Layers = c.Alternative.Result.Layers[:1]
			c.Alternative.Result.CertificateSHA256 = ""
		}},
		{"alternative_failed", func(c *ComparisonInput) {
			c.Alternative.Result.Layers[1] = targetverify.Layer{Name: "tls", Outcome: "failed", Failure: "certificate_invalid"}
			c.Alternative.Result.CertificateSHA256 = ""
		}},
		{"context_invalid", func(c *ComparisonInput) { c.Alternative.Result.ContextValid = false }},
		{"unverified_certificate", func(c *ComparisonInput) { c.Alternative.Result.CertificateSHA256 = "" }},
		{"byte_budget_exceeded", func(c *ComparisonInput) { c.Alternative.Result.ReadBytes = c.Grant.MaxReadBytes + 1 }},
		{"duplicate_layer", func(c *ComparisonInput) {
			c.Alternative.Result.Layers = append(c.Alternative.Result.Layers, c.Alternative.Result.Layers[1])
		}},
		{"skip_adapter", func(c *ComparisonInput) { c.Alternative.Result.Layers = c.Alternative.Result.Layers[1:] }},
		{"different_protocol", func(c *ComparisonInput) { c.Alternative.Result.Target.Protocol = routing.TargetUDP }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mutate(&f.input)
			if _, err := FreezeComparison(f.snapshot, f.failure, f.input, testNow); err == nil {
				t.Fatal("accepted invalid comparison")
			}
		})
	}
}

func TestIdleAndUserReportRemainUnproven(t *testing.T) {
	for _, signal := range []Signal{NoProgressObserved, UserReportedStall} {
		t.Run(string(signal), func(t *testing.T) {
			f := newFixture(t)
			in := f.failure.Input()
			in.Signal = signal
			in.ReadBytes = 100_000
			observed, err := FreezeFailure(f.snapshot, in, testNow)
			if err != nil {
				t.Fatal(err)
			}
			if observed.ProvenFailure() {
				t.Fatal("byte inactivity became proven failure")
			}
			f.failure = observed
			// User reports may open a check, but do not replace its failed original.
			f.input.Original.Result = clone(f.input.Alternative.Result)
			f.input.Original.Result.Path = "Proxy"
			if _, err := FreezeComparison(f.snapshot, observed, f.input, testNow); !errors.Is(err, ErrEvidence) {
				t.Fatalf("report substituted for failed check: %v", err)
			}
		})
	}
}

func withHTTP(f *fixture) {
	c := targetverify.HTTPContract{Path: "/controlled-body", StatusCode: 200, BodySHA256: raw("b"), BodyLimit: 1024}
	c.ID = targetverify.ContractID(f.failure.input.Target.Identity, c)
	f.input.HTTPContract = &c
	for _, v := range []*VerificationInput{&f.input.Original, &f.input.Alternative} {
		v.Result.Layers = []targetverify.Layer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "verified"}, {Name: "http", Outcome: "verified"}}
		v.Result.CertificateSHA256 = raw("a")
		v.Result.HTTPContractID = c.ID
		v.Result.HTTPStatus = 200
		v.Result.BodyComplete = true
		v.Result.BodyBytes = 128
		v.Result.BodySHA256 = c.BodySHA256
	}
	f.input.Original.Result.HTTPStatus = 404
	f.input.Original.Result.BodySHA256 = raw("c")
	f.input.Original.Result.Layers[2] = targetverify.Layer{Name: "http", Outcome: "failed", Failure: "contract_mismatch"}
}

func TestHTTPNeedsCompleteContractAndNeverClaimsAppDownload(t *testing.T) {
	f := newFixture(t)
	withHTTP(&f)
	p := f.proposal(t)
	if v := p.View(); v.VerifiedLayer != "http" || v.BusinessCompletion != "unconfirmed" {
		t.Fatalf("claim: %+v", v)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*ComparisonInput)
	}{
		{"root_404", func(c *ComparisonInput) { c.Alternative.Result.HTTPStatus = 404 }},
		{"first_byte_only", func(c *ComparisonInput) { c.Alternative.Result.BodyComplete = false }},
		{"wrong_content", func(c *ComparisonInput) { c.Alternative.Result.BodySHA256 = raw("d") }},
		{"different_contract", func(c *ComparisonInput) { c.Alternative.Result.HTTPContractID = raw("e") }},
		{"tls_only_cannot_fix_http", func(c *ComparisonInput) {
			c.Alternative.Result.Layers = c.Alternative.Result.Layers[:2]
			c.Alternative.Result.HTTPContractID = ""
			c.Alternative.Result.HTTPStatus = 0
			c.Alternative.Result.BodyComplete = false
			c.Alternative.Result.BodySHA256 = ""
			c.Alternative.Result.BodyBytes = 0
		}},
		{"cookie_like_path", func(c *ComparisonInput) {
			c.HTTPContract.Path = "/controlled-body?token=secret"
			c.HTTPContract.ID = targetverify.ContractID(c.Grant.Target.Identity, *c.HTTPContract)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			local := clone(f.input)
			tc.mutate(&local)
			if _, err := FreezeComparison(f.snapshot, f.failure, local, testNow); err == nil {
				t.Fatal("accepted incomplete HTTP proof")
			}
		})
	}
}

func TestApplyRequiresSeparateAuthorityFreshProviderAndExactReview(t *testing.T) {
	f := newFixture(t)
	p := f.proposal(t)
	for _, tc := range []struct {
		name   string
		mutate func(*RepairAuthority)
	}{
		{"diagnostic_grant_is_not_repair_grant", func(a *RepairAuthority) { a.CanOverrideConcreteRule = false }},
		{"direct_not_authorized", func(a *RepairAuthority) { a.AllowedPaths = []string{"Proxy"} }},
		{"explicit_forbidden_wins", func(a *RepairAuthority) { a.ForbiddenPaths = []string{"DIRECT"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := clone(f.authority)
			tc.mutate(&a)
			if _, err := p.ValidateForApply(f.snapshot, a.Context, a, p.View().Identity, testNow); !errors.Is(err, ErrDenied) {
				t.Fatalf("authorization: %v", err)
			}
		})
	}
	if _, err := p.ValidateForApply(f.snapshot, f.authority.Context, f.authority, sha("0"), testNow); !errors.Is(err, ErrFence) {
		t.Fatalf("wrong review: %v", err)
	}
	for _, field := range []string{"configuration", "provider", "rule_order", "artifact", "rule_native_semantics"} {
		t.Run(field, func(t *testing.T) {
			in := f.snapshot.Input()
			switch field {
			case "configuration":
				in.ConfigurationRevision = sha("a")
			case "provider":
				in.Providers[0].ContentRevision = sha("a")
			case "rule_order":
				in.Rules[0], in.Rules[1] = in.Rules[1], in.Rules[0]
			case "artifact":
				in.ArtifactSHA256 = sha("a")
			case "rule_native_semantics":
				in.CapturedRulesRevision = sha("a")
			}
			s, err := FreezeSnapshot(in)
			if err != nil {
				t.Fatal(err)
			}
			if s.Identity() == f.snapshot.Identity() {
				t.Fatal("revision lost from identity")
			}
			context := f.authority.Context
			context.SnapshotIdentity = s.Identity()
			a := f.authority
			a.Context = context
			if _, err := p.ValidateForApply(s, context, a, p.View().Identity, testNow); !errors.Is(err, ErrFence) {
				t.Fatalf("stale preview accepted: %v", err)
			}
		})
	}
	if _, err := p.ValidateForApply(f.snapshot, f.authority.Context, f.authority, p.View().Identity, testNow+60_000); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired: %v", err)
	}
}

func TestOpaqueAndMissingProviderStopShadowExplanation(t *testing.T) {
	for _, kind := range []string{"opaque", "missing_provider", "compound_unknown"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			in := f.snapshot.Input()
			p := Predicate{Kind: "opaque"}
			if kind == "missing_provider" {
				p = Predicate{Kind: "provider", Value: "not-in-config"}
			}
			if kind == "compound_unknown" {
				p = Predicate{Kind: "all", Children: []Predicate{{Kind: "domain", Value: "unrelated.example"}, {Kind: "opaque"}}}
			}
			in.Rules[1].Predicate = p
			s, err := FreezeSnapshot(in)
			if err != nil {
				t.Fatal(err)
			}
			ctx := f.authority.Context
			ctx.SnapshotIdentity = s.Identity()
			a, err := s.AnalyzePriority(ctx, f.failure.input.Target, 0, sha("4"))
			if err != nil {
				t.Fatal(err)
			}
			if a.Complete || len(a.Later) != 1 || a.Later[0].PredicateResult != Unknown {
				t.Fatalf("jumped unknown condition: %+v", a)
			}
		})
	}
}

func TestUnknownMatchedDependencyCannotBecomeRepair(t *testing.T) {
	f := newFixture(t)
	in := f.snapshot.Input()
	in.Providers = nil
	s, err := FreezeSnapshot(in)
	if err != nil {
		t.Fatal(err)
	}
	ctx := f.authority.Context
	ctx.SnapshotIdentity = s.Identity()
	failureInput := f.failure.Input()
	failureInput.Context = ctx
	failure, err := FreezeFailure(s, failureInput, testNow)
	if err != nil {
		t.Fatal(err)
	}
	f.input.Grant.Context = ctx
	f.input.Original.Context = ctx
	f.input.Alternative.Context = ctx
	c, err := FreezeComparison(s, failure, f.input, testNow)
	if err != nil {
		t.Fatal(err)
	}
	a := f.authority
	a.Context = ctx
	if _, err := NewProposal(s, failure, c, a, testNow, 60_000); !errors.Is(err, ErrDenied) {
		t.Fatalf("missing provider dependency allowed repair: %v", err)
	}
}

func TestRejectAndManagedRulesCannotBeBypassed(t *testing.T) {
	for _, disposition := range []string{"reject", "managed"} {
		t.Run(disposition, func(t *testing.T) {
			f := newFixture(t)
			in := f.snapshot.Input()
			in.Rules[0].Disposition = disposition
			s, err := FreezeSnapshot(in)
			if err != nil {
				t.Fatal(err)
			}
			ctx := f.authority.Context
			ctx.SnapshotIdentity = s.Identity()
			fi := f.failure.Input()
			fi.Context = ctx
			failure, err := FreezeFailure(s, fi, testNow)
			if err != nil {
				t.Fatal(err)
			}
			f.input.Grant.Context = ctx
			f.input.Original.Context = ctx
			f.input.Alternative.Context = ctx
			if _, err := FreezeComparison(s, failure, f.input, testNow); !errors.Is(err, ErrDenied) {
				t.Fatalf("bypassed %s: %v", disposition, err)
			}
		})
	}
}

func TestApplicationAssociationIsExplicitAndUnknownIsPreserved(t *testing.T) {
	f := newFixture(t)
	if f.failure.Input().Application.Source != "" {
		t.Fatal("invented application")
	}
	for _, app := range []ApplicationIdentity{{UID: 12345, Package: "com.example.app"}, {Source: "timing", UID: 12345, Package: "com.example.app"}, {Source: "native_uid_lookup", Package: "com.example.app"}, {Source: "native_uid_lookup", UID: 12345, Package: "https://example/?token=secret"}} {
		in := f.failure.Input()
		in.Application = app
		if _, err := FreezeFailure(f.snapshot, in, testNow); err == nil {
			t.Fatalf("accepted inferred app: %+v", app)
		}
	}
	in := f.failure.Input()
	in.Application = ApplicationIdentity{Source: "native_uid_lookup", UID: 10013, Package: "com.android.providers.downloads"}
	got, err := FreezeFailure(f.snapshot, in, testNow)
	if err != nil || got.Input().Application != in.Application {
		t.Fatalf("download component identity: %v", err)
	}
}

func TestSnapshotBoundsAndCanonicalProviders(t *testing.T) {
	f := newFixture(t)
	in := f.snapshot.Input()
	in.Providers[0], in.Providers[1] = in.Providers[1], in.Providers[0]
	same, err := FreezeSnapshot(in)
	if err != nil || same.Identity() != f.snapshot.Identity() {
		t.Fatal("unordered provider map changed identity")
	}
	for _, tc := range []struct {
		name   string
		mutate func(*SnapshotInput)
	}{
		{"too_many_rules", func(s *SnapshotInput) { s.Rules = make([]Rule, MaxRules+1) }},
		{"duplicate_provider", func(s *SnapshotInput) { s.Providers = append(s.Providers, s.Providers[0]) }},
		{"unversioned_provider", func(s *SnapshotInput) { s.Providers[0].ContentRevision = "URL-is-unchanged" }},
		{"recursive_provider", func(s *SnapshotInput) {
			s.Providers[0].Predicate = Predicate{Kind: "provider", Value: s.Providers[0].Name}
		}},
		{"unknown_kind_not_opaque", func(s *SnapshotInput) { s.Rules[0].Predicate.Kind = "guess_uid" }},
		{"depth_budget", func(s *SnapshotInput) {
			p := Predicate{Kind: "match"}
			for range 12 {
				p = Predicate{Kind: "not", Children: []Predicate{p}}
			}
			s.Rules[0].Predicate = p
		}},
		{"node_budget", func(s *SnapshotInput) {
			p := Predicate{Kind: "any"}
			for range 64 {
				p.Children = append(p.Children, Predicate{Kind: "match"})
			}
			for range 300 {
				s.Rules = append(s.Rules, Rule{Fingerprint: sha("4"), Source: "imported", Path: "Proxy", Disposition: "route", Predicate: p})
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := f.snapshot.Input()
			tc.mutate(&s)
			if _, err := FreezeSnapshot(s); err == nil {
				t.Fatal("accepted invalid snapshot")
			}
		})
	}
}

func TestLiteralIPv6TargetRemainsSingleAddress(t *testing.T) {
	f := newFixture(t)
	target := Target{Identity: routing.TargetIdentity{Kind: routing.TargetIPv6, Value: "2001:db8::42", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv6}, Address: "2001:db8::42"}
	if !target.valid() {
		t.Fatal("valid IPv6 rejected")
	}
	p := exactPredicate(target)
	if p.Children[0].Value != "2001:db8::42/128" {
		t.Fatalf("widened IPv6: %+v", p)
	}
	for _, address := range []string{"2001:db8::42", "2001:db8::43"} {
		other := target
		other.Address = address
		other.Identity.Value = address
		got := f.snapshot.evaluate(p, other)
		want := DoesNotMatch
		if address == target.Address {
			want = Matches
		}
		if got != want {
			t.Fatalf("%s: got %s want %s", address, got, want)
		}
	}
}

func ExampleSnapshot_AnalyzePriority() {
	// Callers supply an actual rule-index/fingerprint from the runtime owner;
	// this example only shows the public distinction in returned row semantics.
	row := ShadowRow{Index: 12, Path: "DIRECT", PredicateResult: Matches, Executed: false}
	fmt.Printf("later rule: %s; executed: %t\n", row.PredicateResult, row.Executed)
	// Output: later rule: matches; executed: false
}
