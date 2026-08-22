package rulerepair

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func persistentFixture(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	input := f.snapshot.Input()
	input.Providers[1].Predicate.Value = "8.8.8.0/24"
	s, err := FreezeSnapshot(input)
	if err != nil {
		t.Fatal(err)
	}
	f.snapshot = s
	f.authority.Context.SnapshotIdentity = s.Identity()
	failure := f.failure.input
	failure.Context = f.authority.Context
	failure.Target.Address = "8.8.8.8"
	f.failure, err = FreezeFailure(s, failure, testNow)
	if err != nil {
		t.Fatal(err)
	}
	f.input.Grant.Context, f.input.Grant.Target = failure.Context, failure.Target
	f.input.Original.Context, f.input.Original.Target = failure.Context, failure.Target
	f.input.Alternative.Context, f.input.Alternative.Target = failure.Context, failure.Target
	return f
}

func persistentPreview(t *testing.T, f fixture, scope PersistentRepairScope) *PersistentRepairProposal {
	t.Helper()
	p, err := PreviewPersistentRepair(f.snapshot, f.proposal(t), f.authority, scope, testNow)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func exactPersistentScope(t *testing.T, f fixture) PersistentRepairScope {
	t.Helper()
	s, err := ExactPersistentRepairScope(f.failure.input.Target)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func persistentRecord(t *testing.T, f fixture, scope PersistentRepairScope) PersistentRepairRecord {
	t.Helper()
	p := persistentPreview(t, f, scope)
	r, err := p.Commit(f.snapshot, f.authority, p.View().IdentitySHA256, "prr1:"+strings.Repeat("a", 32), 1, true, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidatePersistentRepairRecord(r); err != nil {
		t.Fatal(err)
	}
	return r
}
func persistentMatch(f fixture) PersistentRepairMatchInput {
	t := f.failure.input.Target
	return PersistentRepairMatchInput{RuleIndex: f.failure.input.RuleIndex, RuleFingerprint: f.failure.input.RuleFingerprint,
		OriginalPath: f.failure.input.OriginalPath, Authority: f.authority,
		Target: routing.TargetInput{Hostname: t.Identity.Value, DestinationIP: t.Address, Port: t.Identity.Port,
			Protocol: t.Identity.Protocol, Family: t.Identity.Family, Source: routing.TargetSourceExplicit,
			Confidence: routing.TargetConfidenceObserved, NowUnixMS: testNow}}
}

func TestPersistentRepairSeparatesReviewExpiryFromDurableDirective(t *testing.T) {
	f := persistentFixture(t)
	r := persistentRecord(t, f, exactPersistentScope(t, f))
	if r.Reviewed.ScopeExpanded || r.Reviewed.BusinessCompletion != "unconfirmed" || !r.Reviewed.NewConnectionsOnly {
		t.Fatal(r)
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodePersistentRepairRecord(encoded)
	if err != nil || !reflect.DeepEqual(restored, r) {
		t.Fatalf("durable roundtrip: %v", err)
	}
	// An unchanged runtime restart supplies a NEW current owner/artifact/DNS.
	// Historical verification is not extended; the separately saved rule remains.
	input := f.snapshot.Input()
	input.ArtifactSHA256 = sha("e")
	s, err := FreezeSnapshot(input)
	if err != nil {
		t.Fatal(err)
	}
	m := persistentMatch(f)
	m.Authority.Context = Context{SnapshotIdentity: s.Identity(), OwnerEpoch: "new-owner", NetworkContextID: "new-network", DNSContextID: "new-dns"}
	m.Target.NowUnixMS = testNow + 7*24*60*60*1000
	if got, err := MatchPersistentRepair(restored, s, m); err != nil || got != Matches {
		t.Fatalf("revalidated unchanged source: %s %v", got, err)
	}
}

func TestPersistentRepairExactScopeAndCurrentMapping(t *testing.T) {
	f := persistentFixture(t)
	r := persistentRecord(t, f, exactPersistentScope(t, f))
	if got, err := MatchPersistentRepair(r, f.snapshot, persistentMatch(f)); err != nil || got != Matches {
		t.Fatalf("original target: %s %v", got, err)
	}
	for name, change := range map[string]func(*PersistentRepairMatchInput){
		"shared-ip-other-domain":   func(m *PersistentRepairMatchInput) { m.Target.Hostname = "other.downloads.example" },
		"other-address":            func(m *PersistentRepairMatchInput) { m.Target.DestinationIP = "8.8.8.9" },
		"other-port":               func(m *PersistentRepairMatchInput) { m.Target.Port = 8443 },
		"udp-quic":                 func(m *PersistentRepairMatchInput) { m.Target.Protocol = routing.TargetUDP },
		"ip-only":                  func(m *PersistentRepairMatchInput) { m.Target.Hostname = ""; m.Target.Source = routing.TargetSourceIP },
		"private-after-resolution": func(m *PersistentRepairMatchInput) { m.Target.DestinationIP = "10.0.0.8" },
		"synthetic-actual-address": func(m *PersistentRepairMatchInput) { m.ActualAddressIsFake = true },
		"expired-dns": func(m *PersistentRepairMatchInput) {
			m.Target.Source = routing.TargetSourceDNS
			m.Target.DNSValidUntilUnixMS = testNow - 1
		},
		"conflicting-mapping":      func(m *PersistentRepairMatchInput) { m.Target.MappingConflicted = true },
		"different-original-match": func(m *PersistentRepairMatchInput) { m.RuleIndex = 1; m.RuleFingerprint = sha("5") },
		"current-path-forbidden":   func(m *PersistentRepairMatchInput) { m.Authority.ForbiddenPaths = []string{"DIRECT"} },
		"current-no-path":          func(m *PersistentRepairMatchInput) { m.Authority.AllowedPaths = nil },
		"current-locked":           func(m *PersistentRepairMatchInput) { m.Authority.CanOverrideConcreteRule = false },
		"stale-owner-context":      func(m *PersistentRepairMatchInput) { m.Authority.Context.SnapshotIdentity = sha("9") },
		"clock-regression":         func(m *PersistentRepairMatchInput) { m.Target.NowUnixMS = testNow - 1 },
	} {
		t.Run(name, func(t *testing.T) {
			m := persistentMatch(f)
			change(&m)
			if got, err := MatchPersistentRepair(r, f.snapshot, m); err == nil && got == Matches {
				t.Fatal("ineligible flow matched")
			}
		})
	}
}

func TestPersistentRepairExpandedConjunctionRequiresReviewAndDependencies(t *testing.T) {
	f := persistentFixture(t)
	scope := PersistentRepairScope{DomainSuffixes: []string{"downloads.example"}, AddressProviders: []string{"existing-cidrs"}}
	p := persistentPreview(t, f, scope)
	if !p.View().ScopeExpanded {
		t.Fatal("expanded scope hidden")
	}
	id := "prr1:" + strings.Repeat("a", 32)
	if _, err := p.Commit(f.snapshot, f.authority, p.View().IdentitySHA256, id, 1, false, testNow); !errors.Is(err, ErrDenied) {
		t.Fatalf("no independent expansion review: %v", err)
	}
	r, err := p.Commit(f.snapshot, f.authority, p.View().IdentitySHA256, id, 1, true, testNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		host, ip string
		want     Truth
	}{
		{"other.downloads.example", "8.8.8.9", Matches},
		{"other.example", "8.8.8.9", DoesNotMatch},
		{"other.downloads.example", "9.9.9.9", DoesNotMatch},
	} {
		m := persistentMatch(f)
		m.Target.Hostname = tc.host
		m.Target.DestinationIP = tc.ip
		got, err := MatchPersistentRepair(r, f.snapshot, m)
		if err != nil || got != tc.want {
			t.Fatalf("%s/%s: %s %v", tc.host, tc.ip, got, err)
		}
	}
	// A domain provider does not become an IP set even if it matches this host.
	for _, name := range []string{"missing-cidrs", "download-domains"} {
		scope.AddressProviders = []string{name}
		if _, err := PreviewPersistentRepair(f.snapshot, f.proposal(t), f.authority, scope, testNow); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("unsupported dependency %s: %v", name, err)
		}
	}
}

func TestPersistentRepairVersionChangesRequireFreshReview(t *testing.T) {
	f := persistentFixture(t)
	r := persistentRecord(t, f, exactPersistentScope(t, f))
	for name, change := range map[string]func(*SnapshotInput){
		"subscription":               func(s *SnapshotInput) { s.ConfigurationRevision = sha("a") },
		"original-rule-fingerprint":  func(s *SnapshotInput) { s.Rules[0].Fingerprint = sha("b") },
		"rule-order":                 func(s *SnapshotInput) { s.Rules[0], s.Rules[1] = s.Rules[1], s.Rules[0] },
		"native-opaque-revision":     func(s *SnapshotInput) { s.CapturedRulesRevision = sha("c") },
		"same-name-provider-content": func(s *SnapshotInput) { s.Providers[0].ContentRevision = sha("d") },
		"missing-provider":           func(s *SnapshotInput) { s.Providers = s.Providers[:1] },
		"reject-rule":                func(s *SnapshotInput) { s.Rules[0].Disposition = "reject"; s.Rules[0].Path = "REJECT" },
		"managed-rule":               func(s *SnapshotInput) { s.Rules[0].Disposition = "managed" },
	} {
		t.Run(name, func(t *testing.T) {
			in := f.snapshot.Input()
			change(&in)
			s, err := FreezeSnapshot(in)
			if err != nil {
				t.Fatal(err)
			}
			m := persistentMatch(f)
			m.Authority.Context.SnapshotIdentity = s.Identity()
			if _, err = MatchPersistentRepair(r, s, m); !errors.Is(err, ErrPersistentRepairNeedsReview) {
				t.Fatalf("old record reused: %v", err)
			}
		})
	}
}

func TestPersistentRepairImmutableReviewAndExpiredApproval(t *testing.T) {
	f := persistentFixture(t)
	scope := exactPersistentScope(t, f)
	p := persistentPreview(t, f, scope)
	before := p.View()
	scope.Domains[0] = "elsewhere.example"
	view := p.View()
	view.Scope.Domains[0] = "elsewhere.example"
	if !reflect.DeepEqual(p.View(), before) {
		t.Fatal("draft changed frozen review")
	}
	for _, tc := range []struct {
		name, identity string
		when           int64
		want           error
	}{
		{"old-review", sha("a"), testNow, ErrFence},
		{"expired", before.IdentitySHA256, before.ReviewUntilUnixMS, ErrExpired},
		{"clock", before.IdentitySHA256, testNow - 1, ErrExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := p.Commit(f.snapshot, f.authority, tc.identity, "prr1:"+strings.Repeat("a", 32), 1, false, tc.when); !errors.Is(err, tc.want) {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestPersistentRepairRejectsMalformedOrUnverifiedScope(t *testing.T) {
	f := persistentFixture(t)
	for name, change := range map[string]func(*PersistentRepairScope){
		"empty-domains":       func(s *PersistentRepairScope) { s.Domains = nil },
		"empty-addresses":     func(s *PersistentRepairScope) { s.AddressPrefixes = nil },
		"duplicates":          func(s *PersistentRepairScope) { s.Domains = append(s.Domains, s.Domains[0]) },
		"too-many":            func(s *PersistentRepairScope) { s.Domains = make([]string, MaxPersistentRepairDomains+1) },
		"suffix-only-tld":     func(s *PersistentRepairScope) { s.DomainSuffixes = []string{"com"} },
		"noncanonical-domain": func(s *PersistentRepairScope) { s.Domains = []string{"CDN.downloads.example"} },
		"wrong-target":        func(s *PersistentRepairScope) { s.Domains = []string{"other.example"} },
		"wrong-address":       func(s *PersistentRepairScope) { s.AddressPrefixes = []string{"9.9.9.9/32"} },
		"noncanonical-cidr":   func(s *PersistentRepairScope) { s.AddressPrefixes = []string{"8.8.8.8/24"} },
	} {
		t.Run(name, func(t *testing.T) {
			scope := exactPersistentScope(t, f)
			change(&scope)
			if _, err := PreviewPersistentRepair(f.snapshot, f.proposal(t), f.authority, scope, testNow); err == nil {
				t.Fatal("malformed/unsupported scope accepted")
			}
		})
	}
	r := persistentRecord(t, f, exactPersistentScope(t, f))
	encoded, _ := json.Marshal(r)
	duplicate := []byte(strings.Replace(string(encoded), `"schema_version":1`, `"schema_version":1,"schema_version":1`, 1))
	if _, err := DecodePersistentRepairRecord(duplicate); err == nil {
		t.Fatal("duplicate field in otherwise valid record accepted")
	}
	for _, bad := range [][]byte{append(append([]byte{}, encoded...), []byte(" {}")...), []byte(`{"schema_version":1,"schema_version":1}`), []byte(strings.Replace(string(encoded), `"schema_version":1`, `"schema_version":2`, 1)), []byte(strings.Replace(string(encoded), `"business_completion":"unconfirmed"`, `"business_completion":"completed"`, 1))} {
		if _, err := DecodePersistentRepairRecord(bad); err == nil {
			t.Fatal("invalid persistent record accepted")
		}
	}
}
