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

func requireGrantReadReason(t *testing.T, err, sentinel error, reason string) {
	t.Helper()
	var classified *enhancementGrantReadRejection
	if !errors.Is(err, sentinel) || !errors.As(err, &classified) || err.Error() != classified.cause.Error() || EnhancementGrantReadRejectionFieldSuffix(err) != reason {
		t.Fatalf("actual rejection lost original sentinel/message or safe reason: got %v/%q, want %v/%q", err, EnhancementGrantReadRejectionFieldSuffix(err), sentinel, reason)
	}
}

type grantReasonCaptureReader struct {
	*enhancementReviewTestReader
	alter func(*RuntimeEnhancementCapture)
}

// The two real validator interface paths share the original native source, but
// select different existing production rejection stages.
type grantReasonBindingValidationReader struct {
	*enhancementReviewTestReader
	captured *RuntimeEnhancementCapture
}

func (r *grantReasonBindingValidationReader) ReadRuntimeEnhancementCapture(ctx context.Context, parent string, publication RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	capture, err := r.enhancementReviewTestReader.ReadRuntimeEnhancementCapture(ctx, parent, publication)
	if err == nil {
		frozen := cloneEnhancementReviewCapture(capture)
		r.captured = &frozen
	}
	return capture, err
}

func (r *grantReasonBindingValidationReader) ValidateRuntimeEnhancementCaptureBinding(ctx context.Context, capture RuntimeEnhancementCapture) error {
	// Match the real reader's binding contract, not normalized/trimmed graph
	// slices: internal/runtimecatalog/enhancement_reader.go:283-293.
	current := r.captured
	if current == nil || capture.SchemaVersion != current.SchemaVersion || capture.CaptureID != current.CaptureID ||
		capture.CatalogCaptureID != current.CatalogCaptureID || capture.Publication != current.Publication ||
		capture.IssuedAtUnixMS != current.IssuedAtUnixMS || capture.ValidUntilUnixMS != current.ValidUntilUnixMS ||
		capture.SemanticSHA256 != current.SemanticSHA256 || capture.ObjectCount != current.ObjectCount || capture.Complete != current.Complete {
		return ErrRuntimeCatalogSource
	}
	return r.ValidateRuntimeEnhancementCapture(ctx, capture.CaptureID, capture.CatalogCaptureID, capture.Publication)
}

func TestEnhancementGrantLeaseNativeValidationStagesAreClassifiedFromActualGuards(t *testing.T) {
	for _, binding := range []bool{false, true} {
		t.Run(map[bool]string{false: "capture_validation_declined", true: "capture_binding_validation_declined"}[binding], func(t *testing.T) {
			svc, q, reader, now := enhancementReviewTestFixture(t, nil)
			var bindingReader *grantReasonBindingValidationReader
			if binding {
				bindingReader = &grantReasonBindingValidationReader{enhancementReviewTestReader: reader}
				svc.stateStore().runtimeCatalogAccepted.Reader = bindingReader
			}
			review, err := svc.previewEnhancementGroupGrant(context.Background(), q, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			store := svc.stateStore()
			lease := store.enhancementGrantPreviews[review.ReviewID]
			if binding {
				if err := bindingReader.ValidateRuntimeEnhancementCaptureBinding(context.Background(), lease.Capture); err != nil {
					t.Fatal("actual fixture capture must first pass the real header binding contract", err)
				}
			} else if err := reader.ValidateRuntimeEnhancementCapture(context.Background(), lease.Capture.CaptureID, lease.Capture.CatalogCaptureID, lease.Capture.Publication); err != nil {
				t.Fatal("actual fixture capture must first pass original source validation", err)
			}
			reader.graphValid = false // The original trusted source now declines.
			before := reader.graphValidations
			err = validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, now.Add(time.Millisecond))
			stage := "capture_validation_declined"
			if binding {
				stage = "capture_binding_validation_declined"
			}
			requireGrantReadReason(t, err, ErrRuntimeCatalogSource, "review.lease."+stage)
			if reader.graphValidations != before+1 || len(store.enhancementGrantPreviews) != 0 {
				t.Fatal("reason changed original validation count or rejected-lease consumption")
			}
		})
	}
}

func (r *grantReasonCaptureReader) ReadRuntimeEnhancementCapture(ctx context.Context, parent string, publication RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	capture, err := r.enhancementReviewTestReader.ReadRuntimeEnhancementCapture(ctx, parent, publication)
	if err == nil {
		r.alter(&capture)
	}
	return capture, err
}

func TestEnhancementGrantCatalogReferenceOriginalComparisonsHaveSafeReasons(t *testing.T) {
	for _, reason := range []string{"state_version", "configuration", "owner", "artifact", "source"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, reader, now := enhancementReviewTestFixture(t, nil)
			req := RuntimeCatalogAdmissionRequest{ProfileID: q.ProfileID, ExpectedStateVersion: q.ExpectedStateVersion,
				ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch,
				ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: now.UnixMilli()}
			before, version := cloneStateFile(svc.stateStore().state), svc.stateStore().versionLocked()
			want := ErrRuntimeCatalogFence
			switch reason {
			case "state_version":
				req.ExpectedStateVersion.Generation++
			case "configuration":
				req.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("0", 64)
			case "owner":
				req.ExpectedOwnerEpoch = "rm1:" + strings.Repeat("0", 32) + ":2"
			case "artifact":
				req.ExpectedArtifactSHA256 = "sha256:" + strings.Repeat("0", 64)
			case "source":
				reader.valid = false
				want = ErrRuntimeCatalogSource
			}
			_, found, err := svc.ReadEnhancementGrantCatalogReference(context.Background(), req)
			if found {
				t.Fatal("rejected source became a retained read")
			}
			requireGrantReadReason(t, err, want, "catalog_reference."+reason)
			if !reflect.DeepEqual(before, svc.stateStore().state) || svc.stateStore().versionLocked() != version {
				t.Fatal("reason changed the original durable rejection behavior")
			}
		})
	}
}

func TestEnhancementGroupChoicesActualSourceAndCaptureRejectionsHaveReasons(t *testing.T) {
	for _, reason := range []string{"state_version", "configuration", "catalog", "native_source", "capture_shape", "capture_count", "capture_publication", "capture_clock", "capture_expired", "group_binding", "page_offset", "native_validation", "parent_validation"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, reader, _ := enhancementReviewTestFixture(t, nil)
			req := EnhancementGroupChoicesRequest{ProfileID: q.ProfileID, ExpectedStateVersion: q.ExpectedStateVersion,
				ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySHA256, Limit: 1}
			want := ErrEnhancementGrantReview
			wantReason := reason
			switch reason {
			case "state_version":
				req.ExpectedStateVersion.Generation++
			case "configuration":
				req.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("0", 64)
			case "catalog":
				req.CatalogIdentitySHA256 = "sha256:" + strings.Repeat("0", 64)
				want = ErrRuntimeCatalogFence
			case "native_source":
				reader.graphValid = false
				want = ErrRuntimeCatalogSource
			case "capture_shape":
				reader.graph.Complete = false
			case "capture_count":
				reader.graph.ObjectCount++
				wantReason = "capture_shape"
			case "capture_publication":
				svc.stateStore().runtimeCatalogAccepted.Reader = &grantReasonCaptureReader{enhancementReviewTestReader: reader,
					alter: func(c *RuntimeEnhancementCapture) { c.Publication.NativeEpoch++ }}
			case "capture_clock":
				reader.graph.IssuedAtUnixMS = time.Now().Add(time.Minute).UnixMilli()
				reader.graph.ValidUntilUnixMS = reader.graph.IssuedAtUnixMS + 30_000
			case "capture_expired":
				reader.graph.IssuedAtUnixMS = time.Now().Add(-2 * time.Second).UnixMilli()
				reader.graph.ValidUntilUnixMS = reader.graph.IssuedAtUnixMS + 1
			case "group_binding":
				reader.graph.Roots = append(reader.graph.Roots, reader.graph.Roots[0])
			case "page_offset":
				req.Offset = 2
			case "native_validation":
				reader.graphChangeAt = 1
				want = ErrRuntimeCatalogSource
			case "parent_validation":
				reader.onRead = func() { reader.valid = false }
				want = ErrRuntimeCatalogSource
			}
			before, version := cloneStateFile(svc.stateStore().state), svc.stateStore().versionLocked()
			result, err := svc.ReadEnhancementGroupChoices(context.Background(), req)
			requireGrantReadReason(t, err, want, "choices."+wantReason)
			if len(result.Choices) != 0 || len(svc.stateStore().enhancementGrantPreviews) != 0 || len(svc.stateStore().enhancementGrantCommitted) != 0 ||
				!reflect.DeepEqual(before, svc.stateStore().state) || svc.stateStore().versionLocked() != version {
				t.Fatal("classified rejection created choices/consent or changed durable state")
			}
		})
	}
}

func TestRuntimeCatalogAdmissionOriginalPostCaptureFencesHaveSafeReasons(t *testing.T) {
	for _, reason := range []string{"state_version", "configuration", "policy", "artifact"} {
		t.Run(reason, func(t *testing.T) {
			svc, _, reader, req := runtimeCatalogTestFixture(t)
			switch reason {
			case "state_version":
				// A real unrelated profile save advances global Core generation.
				if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "unrelated-reason.yaml", Content: "mode: rule\nrules:\n  - MATCH,DIRECT\n"}); err != nil {
					t.Fatal(err)
				}
			case "configuration":
				req.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("0", 64)
			case "policy":
				upsertRuntimePolicyForTest(t, svc, req.ProfileID, model.RuntimePolicy{Enabled: false, CandidatePaths: []model.PathRef{{Type: "direct"}}, Strategy: "balanced"})
				config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
				req.ExpectedStateVersion = config.StateVersion
				req.ExpectedConfigurationRevision = config.ConfigurationRevision
			case "artifact":
				svc.stateStore().runtimeCatalogAccepted = nil
				svc.stateStore().runtimeArtifactIssued = nil
			}
			before, version := cloneStateFile(svc.stateStore().state), svc.stateStore().versionLocked()
			accepted := svc.stateStore().runtimeCatalogAccepted
			_, err := svc.AdmitRuntimeRouteCatalog(context.Background(), req, reader)
			requireGrantReadReason(t, err, ErrRuntimeCatalogFence, "catalog_admission."+reason)
			if !reflect.DeepEqual(before, svc.stateStore().state) || svc.stateStore().versionLocked() != version || svc.stateStore().runtimeCatalogAccepted != accepted {
				t.Fatal("new reason bypassed the original post-capture fence")
			}
		})
	}
}

func TestEnhancementGrantReadRejectionUnknownAndCancellationStayUnclassified(t *testing.T) {
	svc, q, _, _ := enhancementReviewTestFixture(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, cancelled := svc.ReadEnhancementGroupChoices(ctx, EnhancementGroupChoicesRequest{ProfileID: q.ProfileID,
		ExpectedStateVersion: q.ExpectedStateVersion, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: q.CatalogIdentitySHA256, Limit: 1})
	if cancelled != context.Canceled || EnhancementGrantReadRejectionFieldSuffix(cancelled) != "" {
		t.Fatal("cancelled original read changed")
	}
	for _, err := range []error{context.Canceled, context.DeadlineExceeded, errors.New("opaque private provider failure")} {
		if got := withEnhancementGrantReadRejection(err, "choices.native_source"); got != err || EnhancementGrantReadRejectionFieldSuffix(got) != "" {
			t.Fatal("unclassified error gained a fabricated branch")
		}
	}
	// Unsafe data cannot enter a FieldViolation even through an internal caller.
	err := withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "profile_id=https://private.invalid/")
	if err != ErrEnhancementGrantReview || EnhancementGrantReadRejectionFieldSuffix(err) != "" {
		t.Fatal("unsafe reason escaped fixed whitelist")
	}
}
