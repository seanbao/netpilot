package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// This fixture models fresh native metadata around retained actual-match facts.
// It changes read references only: observation times, target, DNS and rule remain
// original. Natural native expiry itself is covered by the reader/composition tests.
type enhancementTargetChoicesRefreshTestReader struct {
	*enhancementTargetReviewTestReader
	choiceReads int
	missing     bool
}

func (r *enhancementTargetChoicesRefreshTestReader) ReadRuntimeEnhancementChoicesCapture(ctx context.Context, catalogID string, pub RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	r.choiceReads++
	if err := r.ValidateRuntimeRouteCatalog(ctx, catalogID, pub); err != nil {
		return RuntimeEnhancementCapture{}, err
	}
	capture, err := r.RefreshRuntimeEnhancementCapture(ctx, catalogID, pub)
	if err != nil {
		return RuntimeEnhancementCapture{}, err
	}
	r.capture.EnhancementCaptureID = capture.CaptureID
	r.capture.CaptureID = "fresh-" + r.capture.CaptureID
	r.capture.ObservationReference = "fresh-" + r.capture.ObservationReference
	for i := range r.choices {
		r.choices[i].EnhancementCaptureID = capture.CaptureID
		r.choices[i].CaptureID = "fresh-" + r.choices[i].CaptureID
		r.choices[i].ObservationReference = "fresh-" + r.choices[i].ObservationReference
	}
	if r.missing {
		r.choices = nil
	}
	return capture, nil
}

func (r *enhancementTargetChoicesRefreshTestReader) ReadRuntimeEnhancementTargetCapture(ctx context.Context, req RuntimeEnhancementTargetCaptureRequest) (RuntimeEnhancementTargetCapture, error) {
	if r.missing {
		return RuntimeEnhancementTargetCapture{}, ErrRuntimeCatalogSource
	}
	return r.enhancementTargetReviewTestReader.ReadRuntimeEnhancementTargetCapture(ctx, req)
}

func TestEnhancementTargetChoicesFreshFirstPageAndFencedReads(t *testing.T) {
	for _, name := range []string{"fresh_first_page", "revision_fenced_first_page", "continuation", "missing_target"} {
		t.Run(name, func(t *testing.T) {
			svc, q, base, now := enhancementTargetReviewFixture(t, nil)
			t.Cleanup(func() { _ = svc.Close() })
			second := *cloneEnhancementTargetCapture(&base.capture)
			second.CaptureID, second.ObservationReference = "native-target-capture-2", "actual-observed-match-2"
			second.Rule = base.runtimeCatalogTestReader.capture.Rules[2]
			base.choices = append(base.choices, second)
			request := EnhancementTargetChoicesRequest{ProfileID: q.ProfileID, ExpectedStateVersion: q.ExpectedStateVersion,
				ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySHA256, Limit: 1, Target: &q.Target}
			clock := func() time.Time { return now.Add(time.Millisecond) }
			original, err := svc.readEnhancementTargetChoices(t.Context(), request, clock)
			if err != nil || original.TotalChoices != 2 || len(original.Choices) != 1 || original.NextOffset != 1 {
				t.Fatal("fixture did not provide a real continuation and original native provenance", original, err)
			}
			oldTarget := *cloneEnhancementTargetCapture(&base.capture)
			reader := &enhancementTargetChoicesRefreshTestReader{enhancementTargetReviewTestReader: base, missing: name == "missing_target"}
			store := svc.stateStore()
			parent := store.runtimeCatalogAccepted
			parent.Reader = reader
			reader.fresh = cloneEnhancementReviewCapture(reader.graph)
			reader.fresh.CaptureID = strings.Repeat("3", 32)
			reader.fresh.IssuedAtUnixMS, reader.fresh.ValidUntilUnixMS = now.UnixMilli(), now.Add(30*time.Second).UnixMilli()
			reader.readError = ErrRuntimeCatalogSource
			if name == "revision_fenced_first_page" || name == "continuation" {
				request.ExpectedChoicesRevision = &original.ChoicesRevision
				if name == "continuation" {
					request.Offset = 1
				}
			}
			before, version := cloneStateFile(store.state), store.versionLocked()
			got, err := svc.readEnhancementTargetChoices(t.Context(), request, clock)
			if name == "revision_fenced_first_page" || name == "continuation" {
				if !errors.Is(err, ErrRuntimeCatalogSource) || reader.choiceReads != 0 || reader.refreshes != 0 || !reflect.DeepEqual(oldTarget, reader.capture) {
					t.Fatal("revision-fenced read refreshed or rebound the old target", got, err, reader.choiceReads, reader.refreshes)
				}
			} else {
				if err != nil || reader.choiceReads != 1 || reader.refreshes != 1 || got.ChoicesRevision == original.ChoicesRevision {
					t.Fatal("new first page did not explicitly acquire fresh target choices", got, err, reader.choiceReads, reader.refreshes)
				}
				if name == "missing_target" {
					if got.TotalChoices != 0 || len(got.Choices) != 0 {
						t.Fatal("missing native match was silently restored from old choices", got)
					}
					if _, err := svc.previewEnhancementTargetGrant(t.Context(), q, clock); err == nil {
						t.Fatal("old observation handle became reviewable after its target disappeared")
					}
				} else if got.TotalChoices != 2 || len(got.Choices) != 1 ||
					got.Choices[0].ObservationReference == oldTarget.ObservationReference ||
					got.Choices[0].Target != oldTarget.Target.Identity || got.Choices[0].IssuedAtUnixMS != oldTarget.IssuedAtUnixMS ||
					got.Choices[0].ValidUntilUnixMS != oldTarget.ValidUntilUnixMS || !reflect.DeepEqual(got.Choices[0].NativeRule, oldTarget.Rule) ||
					reader.capture.DNSContextID != oldTarget.DNSContextID || reader.capture.Publication != oldTarget.Publication {
					t.Fatal("metadata refresh renewed observation deadlines or altered native target/DNS/rule provenance", got)
				}
			}
			if store.runtimeCatalogAccepted != parent || store.versionLocked() != version || !reflect.DeepEqual(before, store.state) ||
				len(store.enhancementGrantPreviews) != 0 || len(store.enhancementGrantCommitted) != 0 {
				t.Fatal("choices mutated parent, user/grant/learning state or created permission")
			}
		})
	}
}
