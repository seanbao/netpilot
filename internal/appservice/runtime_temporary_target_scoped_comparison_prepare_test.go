package appservice

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// The trusted-port fixture represents an actually completed comparison from
// 43s ago. The original observation's 30s window is already over; its exact
// timestamps are retained, not replaced by the new preparation's clock.
func ageScopedComparisonFixture(p *temporaryScopedComparisonTestPort) {
	now := time.Now().UnixMilli()
	p.facts.OriginalObservedAtUnixMS = now - 45_000
	p.facts.ObservationValidUntilUnixMS = now - 15_000
	p.facts.Observation.StartedAtUnixMS = now - 44_999
	p.facts.Observation.SettledAtUnixMS = now - 44_998
	p.comparison.facts.StartedAtUnixMS = now - 44_000
	p.comparison.facts.VerifiedAtUnixMS = now - 43_000
	p.comparison.facts.ValidUntilUnixMS = now + 77_000
	p.comparison.facts.IdentitySHA256, _ = RuntimeTemporaryTargetScopedComparisonIdentity(p.comparison.facts)
}

func TestScopedTemporaryComparisonRepreparesAfterObservationExpiryWithoutCallerScopedDTO(t *testing.T) {
	svc, req, p := temporaryScopedComparisonFixture(t, true)
	ageScopedComparisonFixture(p)
	old := p.facts
	p.onPrepare = func() { t.Fatal("proof preview tried the expired ordinary observation prepare") }
	req.Context.Scoped = nil
	preview, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), req, p)
	if err != nil || preview.Scoped == nil || p.prepareCalls != 1 {
		t.Fatal("actual proof did not back fresh preparation", err, preview, p.prepareCalls)
	}
	fresh := preview.Scoped.Source
	if fresh.Observation != old.Observation || fresh.OriginalObservedAtUnixMS != old.OriginalObservedAtUnixMS ||
		fresh.ObservationValidUntilUnixMS != old.ObservationValidUntilUnixMS || fresh.Target != old.Target ||
		fresh.IssuedAtUnixMS <= old.ObservationValidUntilUnixMS || fresh.ValidUntilUnixMS > fresh.IssuedAtUnixMS+30_000 ||
		fresh.ValidUntilUnixMS > p.comparison.facts.ValidUntilUnixMS || preview.ValidUntilUnixMS > fresh.ValidUntilUnixMS ||
		preview.Scoped.SelectedCandidate.CandidateReference != req.SelectedCandidateReference ||
		len(preview.Scoped.VerifiedAddresses) != 1 {
		t.Fatal("fresh permit rewrote historical provenance or widened its short budget", preview)
	}
	if _, out := temporaryScopedApply(t, svc, preview, 899001); out.State != MutationStateCommitted {
		t.Fatal("exact confirmed short preview did not commit", out)
	}
}

func TestScopedTemporaryComparisonHistoricalDNSIsNotRenewed(t *testing.T) {
	svc, req, p := temporaryScopedComparisonFixture(t, false)
	ageScopedComparisonFixture(p)
	p.facts.Target.Source = routing.TargetSourceDNS
	p.facts.Target.Confidence = routing.TargetConfidenceObserved
	p.facts.Target.DNSValidUntilUnixMS = p.comparison.facts.VerifiedAtUnixMS + 500
	oldDNS := p.facts.Target.DNSValidUntilUnixMS
	req.Context.Scoped = nil
	preview, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), req, p)
	if err != nil || preview.Scoped.Source.Target.DNSValidUntilUnixMS != oldDNS ||
		preview.Scoped.Source.ValidUntilUnixMS <= oldDNS {
		t.Fatal("historical DNS was renewed or confused with the new native permit", err, preview)
	}
	// A trusted producer declining the CURRENT mapping/source cannot be
	// bypassed by either the historical address or still-readable proof.
	p.current = false
	if _, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), req, p); err == nil {
		t.Fatal("historical proof replaced a missing current native mapping")
	}
}

func TestScopedTemporaryComparisonReprepareRejectsUnknownExpiredAndChangedAuthority(t *testing.T) {
	for _, reason := range []string{"unknown-reference", "selected", "identity", "expired-proof", "source", "expired-original-at-verification", "expired-DNS-at-verification", "foreign-profile", "old-record-revision", "future-state", "clock-rollback", "revoked-grant"} {
		t.Run(reason, func(t *testing.T) {
			svc, req, p := temporaryScopedComparisonFixture(t, false)
			ageScopedComparisonFixture(p)
			now := time.Now()
			clock := func() time.Time { return now }
			switch reason {
			case "unknown-reference":
				req.ComparisonReference = "unknown-comparison"
			case "selected":
				req.SelectedCandidateReference = p.facts.OriginalCandidateReference
			case "identity":
				p.comparison.facts.IdentitySHA256 = "sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
			case "expired-proof":
				p.comparison.facts.ValidUntilUnixMS = now.UnixMilli() - 1
				p.comparison.facts.IdentitySHA256, _ = RuntimeTemporaryTargetScopedComparisonIdentity(p.comparison.facts)
			case "source":
				p.comparison.current = false
			case "expired-original-at-verification":
				p.comparison.facts.StartedAtUnixMS = now.UnixMilli() - 2
				p.comparison.facts.VerifiedAtUnixMS = now.UnixMilli() - 1
				p.comparison.facts.ValidUntilUnixMS = now.UnixMilli() + 1000
				p.comparison.facts.IdentitySHA256, _ = RuntimeTemporaryTargetScopedComparisonIdentity(p.comparison.facts)
			case "expired-DNS-at-verification":
				p.facts.Target.Source = routing.TargetSourceDNS
				p.facts.Target.DNSValidUntilUnixMS = p.comparison.facts.VerifiedAtUnixMS - 1
			case "foreign-profile":
				req.Context.ProfileID = "foreign-profile"
			case "old-record-revision":
				req.Context.Scoped.GrantRecordRevision++
			case "future-state":
				req.Context.Scoped.ExpectedStateVersion.Generation++
			case "clock-rollback":
				regress := false
				clock = func() time.Time {
					if regress {
						return now.Add(-time.Millisecond)
					}
					return now
				}
				p.onComparisonPrepare = func() { regress = true }
			case "revoked-grant":
				store := svc.stateStore()
				slot := store.state.EnhancementGrants.Slots[0]
				command := mutationRequestForTest(t, time.Now(), 899002, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{
					ProfileID: req.Context.ProfileID, RecordID: slot.Record.ID, ExpectedRecordRevision: slot.Record.Revision,
					ExpectedRecordSHA256:       slot.Record.IdentitySHA256,
					ExpectedCollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage),
					ExpectedSlotRevision:       enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, slot.ProfileID, slot.ScopeSHA256)})
				out, err := svc.ExecuteCoreMutation(t.Context(), command)
				if err != nil || out.State != MutationStateCommitted {
					t.Fatal(out, err)
				}
				now = time.Now()
			}
			if _, err := svc.previewRuntimeScopedTemporaryTargetRoute(t.Context(), req, p, clock); err == nil {
				t.Fatal("stale/forged/changed proof issued a preview")
			}
			if len(svc.stateStore().runtimeTemporaryTargetPreviews) != 0 {
				t.Fatal("rejected proof left an applyable preview")
			}
		})
	}
}

func TestScopedTemporaryExpiredObservationWithoutProofKeepsOriginalRejection(t *testing.T) {
	svc, req, p := temporaryScopedComparisonFixture(t, false)
	ageScopedComparisonFixture(p)
	req.ComparisonReference = ""
	if _, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), req, p); err == nil || p.prepareCalls != 0 {
		t.Fatal("ordinary preparation inherited proof-only age rules")
	}
}

func TestScopedPersistentComparisonPreviewAfterOriginalObservationExpiry(t *testing.T) {
	svc, req, p := persistentScopedFixture(t)
	ageScopedComparisonFixture(p.temporaryScopedComparisonTestPort)
	req.Context.Scoped = nil
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, p)
	if err != nil || preview.Scoped == nil || !preview.Scoped.NewConnectionsOnly ||
		preview.ValidUntilUnixMS > time.Now().Add(30*time.Second).UnixMilli() {
		t.Fatal("persistent review still required an expired original observation", err, preview)
	}
	yes := true
	if out := persistentScopedApply(t, svc, preview, &yes, false, false, 899003); out.State != MutationStateCommitted {
		t.Fatal("independent persistent consent did not commit", out)
	}
}

func TestScopedTemporarySavedRecordRebindsPastProofReadingExpiryWithoutRenewingDirective(t *testing.T) {
	svc, req, p := temporaryScopedComparisonFixture(t, false)
	preview, err := svc.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), req, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, out := temporaryScopedApply(t, svc, preview, 899004); out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	store := svc.stateStore()
	owned := store.state.RuntimeTemporaryTargetRoutes.Records[0]
	before := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	at := time.UnixMilli(p.comparison.facts.ValidUntilUnixMS + 1)
	reader := store.runtimeCatalogAccepted.Reader.(*enhancementExecutionTestReader)
	reader.graph.CaptureID += "-fresh"
	reader.graph.IssuedAtUnixMS, reader.graph.ValidUntilUnixMS = at.UnixMilli(), at.Add(30*time.Second).UnixMilli()
	p.now = func() time.Time { return at }
	p.comparison.current = false // No new preview or comparison can be issued.
	r := owned.Scoped
	execution := RuntimeTemporaryTargetScopedExecutionRequest{ProfileID: r.ProfileID, RecordID: r.RecordID,
		ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.IdentitySHA256,
		ExpectedSlotRevision: runtimeTemporaryTargetSlotRevision(store.state.RuntimeTemporaryTargetRoutes, store.version.Lineage, r.ProfileID, r.Source.Source.Target.Identity),
		ExpectedStateVersion: store.versionLocked(), ExpectedConfigurationRevision: r.Source.Grant.ConfigurationRevision,
		CatalogIdentitySHA256: r.Source.Grant.CatalogIdentitySHA256, ObservationReference: r.Source.Source.ObservationReference}
	lease, err := svc.prepareRuntimeScopedTemporaryTargetExecution(t.Context(), execution, p, func() time.Time { return at })
	if err != nil || lease == nil || !lease.Current() || p.recordPrepareCalls != 1 ||
		lease.ValidUntilUnixMS() > at.Add(30*time.Second).UnixMilli() || lease.ValidUntilUnixMS() <= p.comparison.facts.ValidUntilUnixMS ||
		!reflect.DeepEqual(lease.Record(), owned.Scoped) || !reflect.DeepEqual(before, store.state.RuntimeTemporaryTargetRoutes) {
		t.Fatal("saved custody was lost, proof renewed, or directive rewritten", err, lease, "native prepares", p.recordPrepareCalls, "current grant", p.grant.Current())
	}
	if (&RuntimeTemporaryTargetScopedRecordAuthority{}).Current() {
		t.Fatal("literal record DTO minted authority")
	}
	if _, err := json.Marshal(RuntimeTemporaryTargetScopedRecordAuthority{}); err == nil {
		t.Fatal("record authority became transport data")
	}
	at = time.UnixMilli(r.ExpiresAtUnixMS)
	if lease.Current() {
		t.Fatal("original directive expiry was extended")
	}
	if _, err := svc.prepareRuntimeScopedTemporaryTargetExecution(t.Context(), execution, p, func() time.Time { return at }); err == nil {
		t.Fatal("expired original slot was rebound")
	}
}
