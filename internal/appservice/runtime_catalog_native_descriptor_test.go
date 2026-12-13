package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestRuntimeCatalogSnapshotReferenceRetainsExactCustodyAndRejectsReplacement(t *testing.T) {
	svc, plans, reader, request := runtimeCatalogTestFixture(t)
	request.ExpectedOwnerEpoch = "" // Snapshot owner comes only from retained native validation.
	store := svc.stateStore()
	before := store.runtimeCatalogAccepted
	validations := reader.validations
	result, ref, err := svc.ReadRuntimeCatalogSnapshotReference(t.Context(), request)
	if err != nil || ref == nil || result.Catalog.IdentitySHA256 != plans.CatalogIdentitySHA256 ||
		store.runtimeCatalogAccepted != before || reader.validations <= validations {
		t.Fatal("current source was recaptured or not independently validated", err)
	}
	result.Catalog.Source.OwnerEpoch = "caller mutation"
	if err := ref.Validate(t.Context(), result.SourceStateVersion); err != nil || store.runtimeCatalogAccepted.Catalog.Source.OwnerEpoch == "caller mutation" {
		t.Fatal("read metadata aliased source or final current custody failed", err)
	}
	// A failed replacement thaws this same store, not a new authority/capture.
	wasClosed, err := store.freezeForReplacement()
	if err != nil || wasClosed {
		t.Fatal("replacement freeze fixture", err)
	}
	if err := ref.Validate(t.Context(), result.SourceStateVersion); !errors.Is(err, ErrServiceReinitializing) {
		t.Fatal("frozen store still supplied current custody", err)
	}
	store.thawReplacement(wasClosed)
	if err := ref.Validate(t.Context(), result.SourceStateVersion); err != nil || store.runtimeCatalogAccepted != before {
		t.Fatal("failed replacement thaw changed original authority", err)
	}
	// Same semantic catalog and version, but a genuine new admitted read. The
	// original private fence must not validate whichever catalog happens to be current.
	oldCapture := before.CaptureID
	reader.capture.CaptureID = strings.Repeat("2", 32)
	freshRequest := request
	freshRequest.ExpectedOwnerEpoch = reader.capture.Publication.OwnerEpoch
	fresh, err := svc.AdmitRuntimeRouteCatalog(t.Context(), freshRequest, reader)
	if err != nil || fresh.Catalog.IdentitySHA256 != plans.CatalogIdentitySHA256 || fresh.SourceStateVersion != result.SourceStateVersion {
		t.Fatal("same-publication actual read fixture changed semantic identity or version", err)
	}
	if err := ref.Validate(t.Context(), fresh.SourceStateVersion); err == nil || before.CaptureID != oldCapture {
		t.Fatal("equal-identity replacement revived original private capture", err)
	}
}

func TestSelectorChangeWithdrawsOnlyTheSupersededPublication(t *testing.T) {
	svc, _, reader, req := runtimeCatalogTestFixture(t)
	req.ExpectedOwnerEpoch = ""
	result, ref, err := svc.ReadRuntimeCatalogSnapshotReference(t.Context(), req)
	if err != nil || ref == nil {
		t.Fatal("missing retained snapshot", err)
	}
	store := svc.stateStore()
	original := reader.capture.Publication
	other := original
	other.NativeEpoch++
	store.enhancementGrantCommitted = map[string]enhancementGrantCommittedAnchor{
		"old": {Publication: original}, "other": {Publication: other},
	}
	if err := svc.ApplyRuntimeSelectorChange(func() (RuntimeCatalogPublication, RuntimeCatalogPublication, error) {
		return other, RuntimeCatalogPublication{}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ref.Validate(t.Context(), result.SourceStateVersion); err != nil || len(store.enhancementGrantCommitted) != 2 {
		t.Fatal("change to another publication revoked current custody", err)
	}
	if err := svc.ApplyRuntimeSelectorChange(func() (RuntimeCatalogPublication, RuntimeCatalogPublication, error) {
		return original, RuntimeCatalogPublication{}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ref.Validate(t.Context(), result.SourceStateVersion); !errors.Is(err, ErrRuntimeCatalogFence) ||
		store.runtimeCatalogAccepted != nil || store.runtimeCatalogIssued != nil || len(store.enhancementGrantCommitted) != 1 ||
		store.enhancementGrantCommitted["other"].Publication != other {
		t.Fatal("selector change did not retire the exact catalog, issued plans and consent anchors", err)
	}
}

func TestRuntimeCatalogSnapshotReferenceFailureDoesNotBecomeFreshAdmission(t *testing.T) {
	for _, mode := range []string{"absent", "different_profile", "different_content", "different_configuration", "different_artifact", "stale_caller", "owner_supplied", "source_lost", "cancelled", "closed", "frozen", "final_closed", "final_frozen", "final_source_lost", "final_version_changed"} {
		t.Run(mode, func(t *testing.T) {
			svc, _, reader, request := runtimeCatalogTestFixture(t)
			request.ExpectedOwnerEpoch = ""
			store := svc.stateStore()
			before := store.runtimeCatalogAccepted
			ctx := t.Context()
			notApplicable := false
			switch mode {
			case "absent":
				store.runtimeCatalogAccepted = nil
				notApplicable = true
			case "different_profile", "different_content", "different_configuration", "different_artifact":
				copy := *before
				copy.Catalog = cloneRuntimeCatalog(before.Catalog)
				store.runtimeCatalogAccepted = &copy
				switch mode {
				case "different_profile":
					copy.Catalog.Source.Profile.ID = "other"
				case "different_content":
					copy.Catalog.Source.Profile.ContentSHA256 = "sha256:" + strings.Repeat("e", 64)
				case "different_configuration":
					copy.Catalog.Source.ConfigurationRevision = "sha256:" + strings.Repeat("e", 64)
				case "different_artifact":
					copy.Publication.ArtifactSHA256 = "sha256:" + strings.Repeat("e", 64)
				}
				notApplicable = true
			case "stale_caller":
				request.ExpectedStateVersion.Generation++
			case "owner_supplied":
				request.ExpectedOwnerEpoch = before.Publication.OwnerEpoch
			case "source_lost":
				reader.valid = false
			case "closed":
				if err := svc.Close(); err != nil {
					t.Fatal(err)
				}
			case "frozen":
				if _, err := store.freezeForReplacement(); err != nil {
					t.Fatal(err)
				}
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}
			_, ref, err := svc.ReadRuntimeCatalogSnapshotReference(ctx, request)
			if notApplicable {
				if err != nil || ref != nil {
					t.Fatal("different source was reused or rejected as a matching source", err)
				}
				return
			}
			if strings.HasPrefix(mode, "final_") {
				if err != nil || ref == nil {
					t.Fatal("final fence fixture entry", err)
				}
				version := request.ExpectedStateVersion
				if mode == "final_closed" {
					if err := svc.Close(); err != nil {
						t.Fatal(err)
					}
				} else if mode == "final_frozen" {
					if _, err := store.freezeForReplacement(); err != nil {
						t.Fatal(err)
					}
				} else if mode == "final_source_lost" {
					reader.valid = false
				} else {
					version.Generation++
				}
				if err := ref.Validate(ctx, version); err == nil {
					t.Fatal("final changed source or version accepted")
				}
				return
			}
			if err == nil || ref != nil {
				t.Fatal("invalid current source returned admission permission", err)
			}
			if mode == "cancelled" && (!errors.Is(err, context.Canceled) || store.runtimeCatalogAccepted != before) {
				t.Fatal("caller cancellation consumed retained native custody", err)
			}
			if mode == "source_lost" && store.runtimeCatalogAccepted != nil {
				t.Fatal("classified native source loss did not withdraw custody")
			}
			if mode != "source_lost" && !reflect.DeepEqual(before, store.runtimeCatalogAccepted) {
				t.Fatal("invalid caller mutated current source")
			}
		})
	}
}

func TestRuntimeCatalogAcceptedNativeDescriptorRowsAreDefensiveCopies(t *testing.T) {
	rows := []RuntimeCatalogNativeRule{{BindingOrdinal: 2, RuleIndex: 1, RuleKind: "SubRules", RuleValue: "actual predicate", RuleDescriptorKnown: true,
		Dependencies: []routing.RouteCatalogDependency{{Name: "provider", Available: true}}}}
	cloned := cloneRuntimeCatalogNativeRules(rows)
	rows[0].RuleValue, rows[0].Dependencies[0].Name = "caller mutation", "caller provider"
	if cloned[0].BindingOrdinal != 2 || cloned[0].RuleIndex != 1 || cloned[0].RuleValue != "actual predicate" || cloned[0].Dependencies[0].Name != "provider" {
		t.Fatal("native occurrence or private copied descriptor changed")
	}
	cloned[0].Dependencies[0].Name = "retained mutation"
	if rows[0].Dependencies[0].Name != "caller provider" {
		t.Fatal("private native dependencies alias reader storage")
	}
}
