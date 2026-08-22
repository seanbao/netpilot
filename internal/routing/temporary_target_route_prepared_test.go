package routing

import (
	"strings"
	"sync"
	"testing"
)

func prepareTemporaryTargetFixture(t testing.TB, raw TemporaryTargetRouteCollection) PreparedTemporaryTargetRouteCollection {
	t.Helper()
	p, err := PrepareTemporaryTargetRouteCollection(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTemporaryTargetPreparedCollectionOwnsInputAndExposesOnlyValueHandles(t *testing.T) {
	input, _ := temporaryTargetFixture(t)
	input = temporaryTargetConjunction(input, "8.8.8.8")
	r, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	e := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+1000)
	raw := temporaryTargetCollection(t, r.Authority, 1, e)
	p := prepareTemporaryTargetFixture(t, raw)
	flow := temporaryTargetFlow(r, r.CreatedAtUnixMS+1)
	handle, ok := p.Select(flow)
	if !ok {
		t.Fatal("no matching current handle")
	}
	if handle.RecordID() != r.RecordID || handle.RecordRevision() != r.Revision || handle.RecordIdentitySHA256() != r.IdentitySHA256 || handle.SelectedPath() != r.SelectedPath ||
		handle.IdentitySHA256() != e.IdentitySHA256 || handle.ValidUntilUnixMS() != e.ValidUntilUnixMS || handle.RecordExpiresAtUnixMS() != r.ExpiresAtUnixMS ||
		p.Epoch() != raw.Epoch || p.IdentitySHA256() != raw.IdentitySHA256 || p.RecordCount() != 1 {
		t.Fatal("handle lost immutable facts")
	}
	raw.Entries[0].Record.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "1.1.1.1"
	raw.Entries[0].Record.Authority.Source.NativeEpoch++
	raw.Entries[0].Record.SelectedPath.Name = "malicious"
	copyPath := handle.SelectedPath()
	copyPath.Name = "another"
	copyAuthority := handle.Authority()
	copyAuthority.Source.NativeEpoch++
	copySource := p.Source()
	copySource.NativeEpoch++
	copyNetwork := p.Network()
	copyNetwork.Generation++
	if !p.Allows(handle, flow) {
		t.Fatal("caller changed prepared storage through a DTO/value alias")
	}
	if p.Allows(PreparedTemporaryTargetRouteExecution{}, flow) {
		t.Fatal("zero handle granted authority")
	}
	if (PreparedTemporaryTargetRouteCollection{}).Allows(handle, flow) {
		t.Fatal("zero collection granted authority")
	}
	otherAddress := flow
	otherAddress.Target.DestinationIP = "1.1.1.1"
	if _, ok := p.Select(otherAddress); ok {
		t.Fatal("caller changed prepared address filter")
	}
	// Concurrent selectors read only owned content, even while the caller
	// changes its original DTO after installation (race detector regression).
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				if !p.Allows(handle, flow) {
					t.Error("immutable selection changed")
					return
				}
			}
		}()
	}
	for i := 0; i < 100; i++ {
		raw.Entries[0].Record.MatchScope.DomainAndVerifiedAddresses.Addresses[0].Address = "9.9.9.9"
	}
	wg.Wait()
}

func TestTemporaryTargetPreparedRefreshRevokeReplaceAndOtherTargets(t *testing.T) {
	input, r := temporaryTargetFixture(t)
	old := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+1000)
	p := prepareTemporaryTargetFixture(t, temporaryTargetCollection(t, r.Authority, 1, old))
	flow := temporaryTargetFlow(r, r.CreatedAtUnixMS+500)
	saved, ok := p.Select(flow)
	if !ok {
		t.Fatal("no saved handle")
	}
	fresh := temporaryTargetExecution(t, r, r.CreatedAtUnixMS+100, r.CreatedAtUnixMS+5000)
	q := prepareTemporaryTargetFixture(t, temporaryTargetCollection(t, r.Authority, 1, fresh))
	if err := p.ValidateSuccessor(q); err != nil {
		t.Fatal(err)
	}
	if !q.Allows(saved, flow) {
		t.Fatal("normal projection refresh revoked an unchanged record")
	}
	later := temporaryTargetFlow(r, r.CreatedAtUnixMS+1000)
	if q.Allows(saved, later) {
		t.Fatal("normal refresh extended saved execution deadline")
	}
	newHandle, ok := q.Select(later)
	if !ok || !q.Allows(newHandle, later) {
		t.Fatal("new projection unusable within record deadline")
	}

	input.RecordID = "ttr1:" + strings.Repeat("2", 32)
	input.MatchScope.ExactTarget.Value = "other.example.com"
	other, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	oe := temporaryTargetExecution(t, other, other.CreatedAtUnixMS, other.CreatedAtUnixMS+5000)
	withOther := prepareTemporaryTargetFixture(t, temporaryTargetCollection(t, r.Authority, 2, fresh, oe))
	if err := q.ValidateSuccessor(withOther); err != nil {
		t.Fatal(err)
	}
	if !withOther.Allows(saved, flow) {
		t.Fatal("unrelated target addition revoked current handle")
	}
	revoked := prepareTemporaryTargetFixture(t, temporaryTargetCollection(t, r.Authority, 3, oe))
	if err := withOther.ValidateSuccessor(revoked); err != nil {
		t.Fatal(err)
	}
	if revoked.Allows(saved, flow) {
		t.Fatal("revoked record still allowed old in-flight selection")
	}
	if err := revoked.ValidateSuccessor(q); err == nil {
		t.Fatal("old snapshot epoch resurrected revoked record")
	}
	if _, ok := revoked.Select(flow); ok {
		t.Fatal("revoke left a matching current selection")
	}

	replacementInput, _ := temporaryTargetFixture(t)
	replacementInput.Revision = 2
	replacementInput.SelectedPath = replacementInput.Rule.OriginalPath
	replacement, err := BuildTemporaryTargetRouteRecord(replacementInput)
	if err != nil {
		t.Fatal(err)
	}
	re := temporaryTargetExecution(t, replacement, replacement.CreatedAtUnixMS, replacement.CreatedAtUnixMS+5000)
	replaced := prepareTemporaryTargetFixture(t, temporaryTargetCollection(t, r.Authority, 2, re))
	if err := q.ValidateSuccessor(replaced); err != nil {
		t.Fatal(err)
	}
	if replaced.Allows(saved, flow) {
		t.Fatal("replaced same-ID record admitted old revision")
	}
}

func TestTemporaryTargetPreparedRejectsForeignCollectionSourceAndCurrentFlow(t *testing.T) {
	input, r := temporaryTargetFixture(t)
	e := temporaryTargetExecution(t, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+1000)
	p := prepareTemporaryTargetFixture(t, temporaryTargetCollection(t, r.Authority, 1, e))
	flow := temporaryTargetFlow(r, r.CreatedAtUnixMS+1)
	h, ok := p.Select(flow)
	if !ok {
		t.Fatal("no handle")
	}
	input.Context.Network.Generation++
	foreign, err := BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	fe := temporaryTargetExecution(t, foreign, foreign.CreatedAtUnixMS, foreign.CreatedAtUnixMS+1000)
	q := prepareTemporaryTargetFixture(t, temporaryTargetCollection(t, foreign.Authority, 2, fe))
	if err := p.ValidateSuccessor(q); err == nil {
		t.Fatal("implicitly adopted a new network authority")
	}
	foreignFlow := temporaryTargetFlow(foreign, foreign.CreatedAtUnixMS+1)
	if q.Allows(h, foreignFlow) || q.Allows(h, flow) {
		t.Fatal("foreign collection accepted saved execution")
	}
	for _, mutate := range []func(*TemporaryTargetRouteMatchInput){
		func(f *TemporaryTargetRouteMatchInput) { f.Target.Hostname = "same-ip-other.example.com" },
		func(f *TemporaryTargetRouteMatchInput) { f.Target.Port++ },
		func(f *TemporaryTargetRouteMatchInput) { f.Authority.Rule.RuleIndex++ },
		func(f *TemporaryTargetRouteMatchInput) { f.Target.MappingConflicted = true },
		func(f *TemporaryTargetRouteMatchInput) { f.Target.DNSValidUntilUnixMS = f.NowUnixMS },
		func(f *TemporaryTargetRouteMatchInput) {
			f.NowUnixMS = r.ExpiresAtUnixMS
			f.Target.NowUnixMS = f.NowUnixMS
		},
		func(f *TemporaryTargetRouteMatchInput) {
			f.OriginalDestinationIP = "192.168.1.2"
			f.OriginalDestinationIsFakeIP = true
		},
	} {
		bad := flow
		mutate(&bad)
		if p.Allows(h, bad) {
			t.Fatal("current-flow predicate bypass")
		}
		if _, ok := p.Select(bad); ok {
			t.Fatal("selector admitted mismatched flow")
		}
	}
}

func BenchmarkTemporaryTargetPreparedAllows(b *testing.B) {
	_, r := temporaryTargetFixture(b)
	e := temporaryTargetExecution(b, r, r.CreatedAtUnixMS, r.CreatedAtUnixMS+1000)
	p := prepareTemporaryTargetFixture(b, temporaryTargetCollection(b, r.Authority, 1, e))
	flow := temporaryTargetFlow(r, r.CreatedAtUnixMS+1)
	h, ok := p.Select(flow)
	if !ok {
		b.Fatal("no handle")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !p.Allows(h, flow) {
			b.Fatal("lost handle")
		}
	}
}
