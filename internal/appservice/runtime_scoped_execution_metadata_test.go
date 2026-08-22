package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// Trusted-reader composition only: no actual Native/Android installation.
type scopedMetadataTestReader struct {
	*enhancementRuntimeTestReader
	during func()
}

func (r *scopedMetadataTestReader) RefreshRuntimeEnhancementCapture(ctx context.Context, id string, pub RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	value, err := r.enhancementRuntimeTestReader.RefreshRuntimeEnhancementCapture(ctx, id, pub)
	if r.during != nil {
		r.during()
	}
	return value, err
}

func scopedMetadataFixture(t *testing.T) (*Service, string, *scopedMetadataTestReader, time.Time) {
	t.Helper()
	svc, request, base, now := enhancementRuntimeTestFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, request, now, 875311)
	reader := &scopedMetadataTestReader{enhancementRuntimeTestReader: base}
	svc.stateStore().runtimeCatalogAccepted.Reader = reader
	now = now.Add(2 * time.Millisecond)
	reader.fresh = cloneEnhancementReviewCapture(reader.graph)
	reader.fresh.CaptureID = strings.Repeat("b", 32)
	reader.fresh.IssuedAtUnixMS = now.UnixMilli()
	reader.fresh.ValidUntilUnixMS = now.Add(30 * time.Second).UnixMilli()
	return svc, request.ProfileID, reader, now
}

func TestScopedExecutionMetadataRefreshUsesOriginalAcceptedReaderOnceWithoutChangingConsent(t *testing.T) {
	svc, profile, reader, now := scopedMetadataFixture(t)
	store := svc.stateStore()
	before, version := cloneStateFile(store.state), store.versionLocked()
	anchors := len(store.enhancementGrantCommitted)
	accepted := store.runtimeCatalogAccepted
	reads, checks := reader.graphReads, reader.exactChecks
	reader.during = func() {
		if !store.mu.TryLock() {
			t.Fatal("explicit Native metadata refresh ran under Core mutex")
		}
		store.mu.Unlock()
	}
	if err := svc.refreshRuntimeScopedExecutionMetadata(t.Context(), profile, accepted.CaptureID, accepted.Publication, func() time.Time { return now }); err != nil {
		t.Fatal(err)
	}
	if reader.refreshes != 1 || reader.graphReads != reads || reader.exactChecks-checks != 2 ||
		store.runtimeCatalogAccepted != accepted || store.versionLocked() != version || !reflect.DeepEqual(before, store.state) ||
		len(store.enhancementGrantCommitted) != anchors {
		t.Fatal("refresh recaptured per record, admitted a catalog, issued consent or changed durable state", reader.refreshes, reader.graphReads, reader.exactChecks)
	}
}

func TestScopedExecutionMetadataRefreshRejectsWrongSourceMissingPortAndInvalidFreshCapture(t *testing.T) {
	for _, scenario := range []string{"profile", "catalog", "publication", "missing-refresher", "typed-nil", "parent-source", "producer-error", "stale-issuance", "wide-window", "expired", "wrong-child-parent", "wrong-child-publication", "incomplete", "exact-binding"} {
		t.Run(scenario, func(t *testing.T) {
			svc, profile, reader, now := scopedMetadataFixture(t)
			store := svc.stateStore()
			accepted := store.runtimeCatalogAccepted
			id, pub := accepted.CaptureID, accepted.Publication
			switch scenario {
			case "profile":
				profile = "unknown-profile"
			case "catalog":
				id = "foreign-catalog"
			case "publication":
				pub.NativeEpoch++
			case "missing-refresher":
				accepted.Reader = reader.enhancementReviewTestReader
			case "typed-nil":
				accepted.Reader = (*scopedMetadataTestReader)(nil)
			case "parent-source":
				reader.valid = false
			case "producer-error":
				reader.refreshError = errors.New("explicit refresh failed")
			case "stale-issuance":
				reader.fresh.IssuedAtUnixMS--
			case "wide-window":
				reader.fresh.ValidUntilUnixMS++
			case "expired":
				reader.fresh.ValidUntilUnixMS = now.UnixMilli()
			case "wrong-child-parent":
				reader.fresh.CatalogCaptureID = "foreign-catalog"
			case "wrong-child-publication":
				reader.fresh.Publication.NativeEpoch++
			case "incomplete":
				reader.fresh.Complete = false
			case "exact-binding":
				reader.exactError = ErrRuntimeCatalogSource
			}
			before, version := cloneStateFile(store.state), store.versionLocked()
			anchors := len(store.enhancementGrantCommitted)
			if err := svc.refreshRuntimeScopedExecutionMetadata(t.Context(), profile, id, pub, func() time.Time { return now }); err == nil {
				t.Fatal("invalid or unsupported metadata source was accepted")
			}
			if reader.refreshes > 1 || !reflect.DeepEqual(before, store.state) || store.versionLocked() != version ||
				len(store.enhancementGrantCommitted) != anchors {
				t.Fatal("failed refresh retried, revoked consent or changed durable records")
			}
		})
	}
}

func TestScopedExecutionMetadataRefreshRefusesCancellationOrConcurrentCustodyAndClockChange(t *testing.T) {
	for _, scenario := range []string{"cancel-before", "cancel-after", "accepted-replaced", "reader-replaced", "generation-rollback", "lineage", "clock-floor", "clock-epoch", "clock-rollback"} {
		t.Run(scenario, func(t *testing.T) {
			svc, profile, reader, now := scopedMetadataFixture(t)
			store := svc.stateStore()
			accepted := store.runtimeCatalogAccepted
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if scenario == "cancel-before" {
				cancel()
			}
			clock := now
			reader.during = func() {
				switch scenario {
				case "cancel-after":
					cancel()
				case "accepted-replaced":
					replacement := *accepted
					store.runtimeCatalogAccepted = &replacement
				case "reader-replaced":
					accepted.Reader = reader.enhancementRuntimeTestReader
				case "generation-rollback":
					store.version.Generation--
				case "lineage":
					store.version.Lineage = "s1:" + strings.Repeat("f", 32)
				case "clock-floor":
					store.enhancementRuntimeClockUnixMS = now.Add(time.Millisecond).UnixMilli()
				case "clock-epoch":
					store.runtimeAuthority.clockEpoch.Add(1)
				case "clock-rollback":
					clock = now.Add(-time.Millisecond)
				}
			}
			before := cloneStateFile(store.state)
			anchors := len(store.enhancementGrantCommitted)
			if err := svc.refreshRuntimeScopedExecutionMetadata(ctx, profile, accepted.CaptureID, accepted.Publication, func() time.Time { return clock }); err == nil {
				t.Fatal("changed or cancelled custody accepted refreshed metadata")
			}
			if reader.refreshes > 1 || !reflect.DeepEqual(before, store.state) || len(store.enhancementGrantCommitted) != anchors {
				t.Fatal("unknown refresh changed saved consent or records")
			}
			if scenario == "cancel-before" && reader.refreshes != 0 {
				t.Fatal("cancelled request invoked the metadata producer")
			}
		})
	}
}

func TestScopedExecutionMetadataRefreshAllowsActualDiagnosticTelemetryGenerationWithoutIssuingAuthority(t *testing.T) {
	svc, profile, reader, now := scopedMetadataFixture(t)
	store := svc.stateStore()
	accepted, version := store.runtimeCatalogAccepted, store.versionLocked()
	grants := cloneStateFile(store.state).EnhancementGrants
	var expected stateFile
	reader.during = func() {
		result, err := reportMetricSamplesWithEvidenceAtForTest(svc, t.Context(), model.ReportMetricSampleRequest{
			ProfileID: profile, EvidenceBatchID: "renewal-metadata-diagnostic-generation",
			Samples: []model.MetricSample{{ID: "renewal-one-diagnostic", MatchKind: "DOMAIN", MatchValue: "diagnostic.example",
				Path: model.PathRef{Type: "proxy_group", Name: "AUTO"}, Success: false, FailureReason: "timeout", RecordedAt: now.Unix()}},
		}, now)
		if err != nil || result.AcceptedCount != 1 || result.RuntimeConfig.StateVersion.Generation <= version.Generation {
			t.Fatal("actual diagnostic telemetry did not advance only the evidence generation", result, err)
		}
		expected = cloneStateFile(store.state)
	}
	if err := svc.refreshRuntimeScopedExecutionMetadata(t.Context(), profile, accepted.CaptureID, accepted.Publication, func() time.Time { return now }); err != nil {
		t.Fatal("unrelated committed diagnostic generation blocked the exact native source", err)
	}
	if store.versionLocked().Lineage != version.Lineage || store.versionLocked().Generation <= version.Generation || reader.refreshes != 1 ||
		!reflect.DeepEqual(store.state, expected) || !reflect.DeepEqual(store.state.EnhancementGrants, grants) {
		t.Fatal("metadata refresh hid telemetry changes or changed explicit consent")
	}
}

func TestScopedExecutionMetadataRefreshCannotReissueAnActuallyRevokedGrant(t *testing.T) {
	svc, profile, reader, now := scopedMetadataFixture(t)
	store := svc.stateStore()
	accepted := store.runtimeCatalogAccepted
	old := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	clock := now
	reader.during = func() {
		at := now.Add(time.Millisecond)
		command := mutationRequestForTest(t, at, 875312, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{
			ProfileID: profile, RecordID: old.ID, ExpectedRecordRevision: old.Revision, ExpectedRecordSHA256: old.IdentitySHA256,
			ExpectedCollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage),
			ExpectedSlotRevision:       enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, profile, store.state.EnhancementGrants.Slots[0].ScopeSHA256),
		})
		out, err := svc.executeCoreMutationAt(t.Context(), command, at)
		if err != nil || out == nil || out.State != MutationStateCommitted {
			t.Fatal("actual revoke failed", out, err)
		}
		clock = now.Add(2 * time.Millisecond)
	}
	if err := svc.refreshRuntimeScopedExecutionMetadata(t.Context(), profile, accepted.CaptureID, accepted.Publication, func() time.Time { return clock }); err != nil {
		t.Fatal("a metadata-only read unexpectedly claimed a grant mutation", err)
	}
	request := enhancementRuntimeTestRequest(t, svc, EnhancementGroupGrantReviewRequest{ProfileID: profile, CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256}, old.ID)
	if lease, err := svc.issueRuntimeEnhancementExecution(t.Context(), request, func() time.Time { return clock }); err == nil || lease != nil ||
		len(store.enhancementGrantCommitted) != 0 || store.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantRevoked {
		t.Fatal("metadata refresh minted execution authority after an actual committed revoke", lease, err)
	}
}
