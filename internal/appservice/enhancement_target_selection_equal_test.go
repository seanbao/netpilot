package appservice

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func selectionEqualTestQuery() RuntimeEnhancementTargetQuery {
	return RuntimeEnhancementTargetQuery{
		Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{
			Kind: "domain", Value: "example.invalid", Port: 443, Protocol: "tcp", Family: "ipv4"},
			Source: "dns", Confidence: "corroborated", DNSValidUntilUnixMS: 2000},
		DNSContextID: "dns-1", RuleSpace: "config", RuleFingerprint: "rule-1", OriginalAdapter: "original",
		BindingOrdinal: 2, OriginalCandidateIdentity: "native-a",
		Candidates: []routing.ScopedNativeRankCandidate{{Identity: "native-a", Direction: "direct"}, {Identity: "native-b", Direction: "proxy"}},
	}
}

func selectionEqualTestMetadata() RuntimeEnhancementTargetNativeChainMetadata {
	return RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"leaf", "group"},
		Generations: []RuntimeEnhancementNativeChainGeneration{{ObjectIdentity: "group-a", ChildIdentity: "leaf-a", Generation: 1},
			{ObjectIdentity: "group-b", ChildIdentity: "leaf-b", Generation: 2}}}
}

func TestScopedSelectionTypedQueryEqualityEveryField(t *testing.T) {
	mutations := map[string]func(*RuntimeEnhancementTargetQuery){
		"speed-alias":         func(q *RuntimeEnhancementTargetQuery) { q.SpeedDestination.TerminalCNAME = "edge.example" },
		"speed-family":        func(q *RuntimeEnhancementTargetQuery) { q.SpeedDestination.Family = "ipv4" },
		"speed-origin":        func(q *RuntimeEnhancementTargetQuery) { q.SpeedDestination.OriginAddress = "8.8.8.8" },
		"speed-fake":          func(q *RuntimeEnhancementTargetQuery) { q.SpeedDestination.FakeIP = true },
		"target-kind":         func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Kind = "ipv4" },
		"target-value":        func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Value = "other.invalid" },
		"target-port":         func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Port++ },
		"target-protocol":     func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Protocol = "udp" },
		"target-family":       func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Family = "ipv6" },
		"target-source":       func(q *RuntimeEnhancementTargetQuery) { q.Target.Source = "ip" },
		"target-confidence":   func(q *RuntimeEnhancementTargetQuery) { q.Target.Confidence = "other" },
		"target-dns-deadline": func(q *RuntimeEnhancementTargetQuery) { q.Target.DNSValidUntilUnixMS++ },
		"dns-context":         func(q *RuntimeEnhancementTargetQuery) { q.DNSContextID += "-other" },
		"rule-space":          func(q *RuntimeEnhancementTargetQuery) { q.RuleSpace += "-other" },
		"rule-fingerprint":    func(q *RuntimeEnhancementTargetQuery) { q.RuleFingerprint += "-other" },
		"rule-provider-semantic": func(q *RuntimeEnhancementTargetQuery) {
			q.RuleProviderSemanticSHA256 = "sha256:" + strings.Repeat("b", 64)
		},
		"original-adapter":   func(q *RuntimeEnhancementTargetQuery) { q.OriginalAdapter += "-other" },
		"automatic-group":    func(q *RuntimeEnhancementTargetQuery) { q.AutomaticGroupSHA256 = "sha256:" + strings.Repeat("a", 64) },
		"candidate-window":   func(q *RuntimeEnhancementTargetQuery) { q.CandidateWindow++ },
		"binding-ordinal":    func(q *RuntimeEnhancementTargetQuery) { q.BindingOrdinal++ },
		"original-candidate": func(q *RuntimeEnhancementTargetQuery) { q.OriginalCandidateIdentity += "-other" },
		"candidate-identity": func(q *RuntimeEnhancementTargetQuery) { q.Candidates[0].Identity += "-other" },
		"candidate-semantic": func(q *RuntimeEnhancementTargetQuery) {
			q.Candidates[0].SemanticSHA256 = "sha256:" + strings.Repeat("a", 64)
		},
		"candidate-direction": func(q *RuntimeEnhancementTargetQuery) { q.Candidates[0].Direction = "proxy" },
		"candidate-order": func(q *RuntimeEnhancementTargetQuery) {
			q.Candidates[0], q.Candidates[1] = q.Candidates[1], q.Candidates[0]
		},
		"candidate-count": func(q *RuntimeEnhancementTargetQuery) { q.Candidates = q.Candidates[:1] },
		"candidate-nil":   func(q *RuntimeEnhancementTargetQuery) { q.Candidates = nil },
		"candidate-empty": func(q *RuntimeEnhancementTargetQuery) { q.Candidates = []routing.ScopedNativeRankCandidate{} },
	}
	base := selectionEqualTestQuery()
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			other := base
			other.Candidates = slices.Clone(base.Candidates)
			mutate(&other)
			if reflect.DeepEqual(base, other) || sameScopedSelectionQuery(base, other) || sameScopedSelectionQuery(other, base) {
				t.Fatal("changed Query field was accepted")
			}
		})
	}
	values := []RuntimeEnhancementTargetQuery{{}, {Candidates: []routing.ScopedNativeRankCandidate{}}, base}
	detached := base
	detached.Candidates = slices.Clone(base.Candidates)
	values = append(values, detached)
	for i, a := range values {
		for j, b := range values {
			if got, want := sameScopedSelectionQuery(a, b), reflect.DeepEqual(a, b); got != want {
				t.Fatalf("Query oracle pair %d/%d: got %v want %v", i, j, got, want)
			}
		}
	}
}

func TestScopedSelectionTypedMetadataEqualityEveryField(t *testing.T) {
	mutations := map[string]func(*RuntimeEnhancementTargetNativeChainMetadata){
		"adapter": func(m *RuntimeEnhancementTargetNativeChainMetadata) { m.AdapterChain[0] += "-other" },
		"adapter-order": func(m *RuntimeEnhancementTargetNativeChainMetadata) {
			m.AdapterChain[0], m.AdapterChain[1] = m.AdapterChain[1], m.AdapterChain[0]
		},
		"adapter-count": func(m *RuntimeEnhancementTargetNativeChainMetadata) { m.AdapterChain = m.AdapterChain[:1] },
		"object":        func(m *RuntimeEnhancementTargetNativeChainMetadata) { m.Generations[0].ObjectIdentity += "-other" },
		"child":         func(m *RuntimeEnhancementTargetNativeChainMetadata) { m.Generations[0].ChildIdentity += "-other" },
		"generation":    func(m *RuntimeEnhancementTargetNativeChainMetadata) { m.Generations[0].Generation++ },
		"generation-order": func(m *RuntimeEnhancementTargetNativeChainMetadata) {
			m.Generations[0], m.Generations[1] = m.Generations[1], m.Generations[0]
		},
		"generation-count": func(m *RuntimeEnhancementTargetNativeChainMetadata) { m.Generations = m.Generations[:1] },
	}
	base := selectionEqualTestMetadata()
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			other := RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: slices.Clone(base.AdapterChain), Generations: slices.Clone(base.Generations)}
			mutate(&other)
			if reflect.DeepEqual(base, other) || sameScopedSelectionChainMetadata(base, other) || sameScopedSelectionChainMetadata(other, base) {
				t.Fatal("changed Metadata field was accepted")
			}
		})
	}
	values := []RuntimeEnhancementTargetNativeChainMetadata{{}, {AdapterChain: []string{}},
		{Generations: []RuntimeEnhancementNativeChainGeneration{}}, {AdapterChain: []string{}, Generations: []RuntimeEnhancementNativeChainGeneration{}},
		base, {AdapterChain: slices.Clone(base.AdapterChain), Generations: slices.Clone(base.Generations)}}
	for i, a := range values {
		for j, b := range values {
			if got, want := sameScopedSelectionChainMetadata(a, b), reflect.DeepEqual(a, b); got != want {
				t.Fatalf("Metadata oracle pair %d/%d: got %v want %v", i, j, got, want)
			}
		}
	}
}

type selectionEqualTestCustody struct {
	metadata  RuntimeEnhancementTargetNativeChainMetadata
	reads     int
	panicRead bool
}

func (*selectionEqualTestCustody) NativeCurrent() bool { return true }
func (c *selectionEqualTestCustody) Metadata() RuntimeEnhancementTargetNativeChainMetadata {
	c.reads++
	if c.panicRead {
		panic("metadata unavailable")
	}
	return c.metadata
}

func TestScopedSelectionTypedAdmissionPreservesExactCustody(t *testing.T) {
	one := &selectionEqualTestCustody{metadata: selectionEqualTestMetadata()}
	other := &selectionEqualTestCustody{metadata: selectionEqualTestMetadata()}
	if !reflect.DeepEqual(one, other) {
		t.Fatal("test needs deep-equal but distinct genuine-shaped pointers")
	}
	base := RuntimeEnhancementTargetSelectionAdmissionFacts{Query: selectionEqualTestQuery(),
		CandidateChains: []RuntimeEnhancementTargetSelectionCandidate{{CandidateIdentity: "native-a", NativeChain: one}, {CandidateIdentity: "native-b", NativeChain: one}}}
	mutations := map[string]func(*RuntimeEnhancementTargetSelectionAdmissionFacts){
		"initial":         func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) { f.QUICInitial = "quic_v2_initial" },
		"peer":            func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) { f.QUICAddress = "8.8.4.4" },
		"custody-pointer": func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) { f.CandidateChains[0].NativeChain = other },
		"custody-nil":     func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) { f.CandidateChains[0].NativeChain = nil },
		"custody-typed-nil": func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) {
			f.CandidateChains[0].NativeChain = (*selectionEqualTestCustody)(nil)
		},
		"candidate-identity": func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) {
			f.CandidateChains[0].CandidateIdentity += "-other"
		},
		"candidate-order": func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) {
			f.CandidateChains[0], f.CandidateChains[1] = f.CandidateChains[1], f.CandidateChains[0]
		},
		"candidate-count": func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) { f.CandidateChains = f.CandidateChains[:1] },
		"query":           func(f *RuntimeEnhancementTargetSelectionAdmissionFacts) { f.Query.Target.Identity.Port++ },
	}
	if !selectionAdmissionMatches(base, cloneSelectionAdmission(base)) {
		t.Fatal("detached facts retaining exact custody must match")
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			changed := cloneSelectionAdmission(base)
			mutate(&changed)
			if selectionAdmissionMatches(base, changed) || selectionAdmissionMatches(changed, base) {
				t.Fatal("changed original admission was accepted")
			}
		})
	}
	// Preserve the old CandidateChains contract: this part used length and
	// exact per-element custody, not DeepEqual of the whole facts struct.
	if !selectionAdmissionMatches(RuntimeEnhancementTargetSelectionAdmissionFacts{}, RuntimeEnhancementTargetSelectionAdmissionFacts{
		CandidateChains: []RuntimeEnhancementTargetSelectionCandidate{}}) {
		t.Fatal("empty CandidateChains semantics changed")
	}
}

func TestScopedSelectionTypedCaptureReadsOriginalMetadataEachCall(t *testing.T) {
	custody := &selectionEqualTestCustody{metadata: selectionEqualTestMetadata()}
	capture := runtimeScopedNativeChainCapture{custody: custody, metadata: selectionEqualTestMetadata()}
	if selectionCaptureChanged(capture) || custody.reads != 1 {
		t.Fatal("first check must read original Metadata once")
	}
	custody.metadata.Generations[0].Generation++
	if !selectionCaptureChanged(capture) || custody.reads != 2 {
		t.Fatal("second check must observe changed Metadata, not a cached result")
	}
	custody.panicRead = true
	if !selectionCaptureChanged(capture) || custody.reads != 3 {
		t.Fatal("Metadata panic must retain original fail-closed recovery")
	}
}

func TestScopedSelectionTypedCurrentCaptureDoesNotCacheMetadata(t *testing.T) {
	custody := &selectionEqualTestCustody{metadata: selectionEqualTestMetadata()}
	capture := runtimeScopedNativeChainCapture{custody: custody, metadata: selectionEqualTestMetadata()}
	if !scopedNativeChainCaptureCurrent(capture) || custody.reads != 1 {
		t.Fatal("current capture must read original Metadata exactly once")
	}
	custody.metadata.Generations[0].Generation++
	if scopedNativeChainCaptureCurrent(capture) || custody.reads != 2 {
		t.Fatal("fresh changed generation must be rejected without cached success")
	}
	custody.panicRead = true
	if scopedNativeChainCaptureCurrent(capture) || custody.reads != 3 {
		t.Fatal("metadata panic must remain unknown/fail-closed")
	}
}

func TestScopedSelectionTypedEqualitySchemaShape(t *testing.T) {
	// Deliberately spell out each compared schema. Adding a field to any row
	// requires revisiting the typed comparison/oracle instead of silently
	// comparing only its old fields.
	cases := []struct{ actual, expected any }{
		{RuntimeSpeedPriorDestination{}, struct {
			TerminalCNAME, OriginAddress, Family string
			FakeIP                               bool
		}{}},
		{RuntimeEnhancementTargetQuery{}, struct {
			AutomaticGroupSHA256                                      string
			CandidateWindow                                           uint16
			SpeedDestination                                          RuntimeSpeedPriorDestination `json:"-"`
			RuleProviderSemanticSHA256                                string
			Target                                                    routing.TargetDescriptor
			DNSContextID, RuleSpace, RuleFingerprint, OriginalAdapter string
			BindingOrdinal                                            uint32
			Candidates                                                []routing.ScopedNativeRankCandidate
			OriginalCandidateIdentity                                 string
		}{}},
		{routing.TargetDescriptor{}, struct {
			Identity            routing.TargetIdentity
			Source              routing.TargetSource
			Confidence          routing.TargetConfidence
			DNSValidUntilUnixMS int64
		}{}},
		{routing.TargetIdentity{}, struct {
			Kind     routing.TargetKind
			Value    string
			Port     uint16
			Protocol routing.TargetProtocol
			Family   routing.TargetAddressFamily
		}{}},
		{routing.ScopedNativeRankCandidate{}, struct{ Identity, Direction, SemanticSHA256 string }{}},
		{RuntimeEnhancementTargetNativeChainMetadata{}, struct {
			AdapterChain []string
			Generations  []RuntimeEnhancementNativeChainGeneration
		}{}},
		{RuntimeEnhancementNativeChainGeneration{}, struct {
			ObjectIdentity, ChildIdentity string
			Generation                    uint64
		}{}},
		{RuntimeEnhancementTargetSelectionAdmissionFacts{}, struct {
			QUICInitial     string `json:"-"`
			QUICAddress     string `json:"-"`
			Query           RuntimeEnhancementTargetQuery
			CandidateChains []RuntimeEnhancementTargetSelectionCandidate
		}{}},
		{RuntimeEnhancementTargetSelectionCandidate{}, struct {
			CandidateIdentity string
			NativeChain       RuntimeEnhancementTargetNativeChainCustody
		}{}},
	}
	for _, tc := range cases {
		actual, expected := reflect.TypeOf(tc.actual), reflect.TypeOf(tc.expected)
		if actual.NumField() != expected.NumField() {
			t.Fatalf("%s schema changed: %d fields, expected %d", actual, actual.NumField(), expected.NumField())
		}
		for i := 0; i < actual.NumField(); i++ {
			a, b := actual.Field(i), expected.Field(i)
			if a.Name != b.Name || a.Type != b.Type {
				t.Fatalf("%s field %d schema changed: %s/%s, expected %s/%s", actual, i, a.Name, a.Type, b.Name, b.Type)
			}
		}
	}
}

func TestSealedAdoptionMatchesAllOriginalFields(t *testing.T) {
	original := RuntimeEnhancementTargetTransferAdoption{
		AttemptID: "attempt", Stage: "transport_closed", CandidateIdentity: "path-A",
		ObservedAtUnixMS: 1234, UploadBytes: 23, DownloadBytes: 120, AdapterChain: []string{"egress", "review"},
		Selection: RuntimeEnhancementTargetSelectionFacts{RankBasis: "fallback", ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: "path-A"},
	}
	for _, chain := range [][]string{nil, {}, original.AdapterChain} {
		original.AdapterChain = chain
		h := &runtimeCompletedPassiveHealth{adoptions: []RuntimeEnhancementTargetTransferAdoption{original}}
		other := original
		other.AdapterChain = slices.Clone(chain)
		if !h.retainedAdoption(&other) {
			t.Fatal("exact detached record was rejected")
		}
		fields := reflect.ValueOf(&other).Elem()
		for i := 0; i < fields.NumField(); i++ {
			other = original
			field := fields.Field(i)
			switch field.Kind() {
			case reflect.String:
				field.SetString(field.String() + "-other")
			case reflect.Uint64:
				field.SetUint(field.Uint() + 1)
			case reflect.Int64:
				field.SetInt(field.Int() + 1)
			case reflect.Struct:
				other.Selection.ComparisonIdentitySHA256 = "changed"
			case reflect.Slice:
				if chain == nil {
					other.AdapterChain = []string{}
				} else if len(chain) == 0 {
					other.AdapterChain = nil
				} else {
					other.AdapterChain = []string{"review", "egress"}
				}
			default:
				t.Fatalf("field %s needs an equality case", fields.Type().Field(i).Name)
			}
			if reflect.DeepEqual(original, other) || h.retainedAdoption(&other) {
				t.Fatalf("accepted changed field %s", fields.Type().Field(i).Name)
			}
		}
	}
}

func TestPassiveCheckpointKeepsOnlyExactRetainedEvents(t *testing.T) {
	key := routing.TargetEvidenceKey{Level: routing.TargetEvidenceDial}
	base := routing.TargetObservation{Key: key, AttemptID: "old", RequestID: "old", Outcome: routing.TargetEvidenceFailure, ValidUntilUnixMS: 1100}
	changed := base
	changed.ValidUntilUnixMS++
	extra := base
	extra.AttemptID, extra.RequestID = "new", "new"
	unconfirmed := extra
	unconfirmed.Outcome = routing.TargetEvidenceUnknown
	snap := func(events ...routing.TargetObservation) routing.TargetEvidenceSnapshot {
		return routing.TargetEvidenceSnapshot{Records: []routing.TargetEvidenceRecord{{Key: key, Events: events}}}
	}
	entry := runtimeEnhancementTargetLearningEntry{snapshot: snap(changed, base, extra, unconfirmed),
		completedPassive: &runtimeCompletedPassiveHealth{snapshot: snap(base)}}
	sealed := sealCompletedPassiveHealth(entry, "new", nil, 1000)
	if len(sealed.snapshot.Records) != 1 || !slices.Equal(sealed.snapshot.Records[0].Events, []routing.TargetObservation{base, extra}) {
		t.Fatal("retained a changed or unauthorized event")
	}
	sealed.snapshot.Records[0].Events[0].RequestID = "edited"
	if entry.snapshot.Records[0].Events[1] != base || entry.completedPassive.snapshot.Records[0].Events[0] != base {
		t.Fatal("a checkpoint aliases the source ledger")
	}
}
