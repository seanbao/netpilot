package runtimecatalog

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestTrustedEnhancementReviewReaderOwnsPrivateFreshCapture(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	old, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	private := newEnhancementReaderFixture(t)
	private.header.CaptureID = strings.Repeat("4", 32)
	private.header.IssuedAtUnixMS += 27_000
	private.header.ValidUntilUnixMS += 27_000
	private.encode()
	factories, targetReads, targetValidations, globalChoices := 0, 0, 0, 0
	f.r.port.TargetChoicesRead = func(context.Context, appservice.RuntimeEnhancementTargetChoicesCaptureRequest) ([]appservice.RuntimeEnhancementTargetCapture, error) {
		globalChoices++
		return nil, nil
	}
	f.r.port.NewEnhancementReviewPort = func() EnhancementReviewNativePort {
		factories++
		return EnhancementReviewNativePort{InspectionBegin: private.r.port.InspectionBegin,
			InspectionPage: private.r.port.InspectionPage, InspectionValidate: private.r.port.InspectionValidate,
			TargetCaptureRead: func(context.Context, appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
				targetReads++
				return appservice.RuntimeEnhancementTargetCapture{EnhancementCaptureID: private.header.CaptureID}, nil
			}, TargetCaptureValidate: func(context.Context, appservice.RuntimeEnhancementTargetCapture) error {
				targetValidations++
				return nil
			}}
	}
	source, err := f.r.NewRuntimeEnhancementReviewReader(t.Context(), old.CatalogCaptureID, old.Publication)
	if err != nil || factories != 1 || private.begins != 0 || f.begins != 1 {
		t.Fatal("private reader construction acquired or replaced execution metadata", source, err)
	}
	r := source.(*nativeRuntimeCatalogReader)
	fresh, err := r.ReadRuntimeEnhancementCapture(t.Context(), old.CatalogCaptureID, old.Publication)
	if err != nil || fresh.CaptureID == old.CaptureID || fresh.IssuedAtUnixMS != old.IssuedAtUnixMS+27_000 ||
		fresh.ValidUntilUnixMS-fresh.IssuedAtUnixMS != 30_000 || private.begins != 1 || f.begins != 1 ||
		r == f.r || r.enhancementCapture == f.r.enhancementCapture || r.capture == f.r.capture ||
		!reflect.DeepEqual(old, *f.r.enhancementCapture) {
		t.Fatal("fresh review reused the almost-expired execution capture or changed its fixed deadline", fresh, err)
	}
	if err := f.r.ValidateRuntimeEnhancementCaptureBinding(t.Context(), old); err != nil {
		t.Fatal("review acquisition invalidated the original execution reader", err)
	}
	if err := r.ValidateRuntimeEnhancementCaptureBinding(t.Context(), fresh); err != nil {
		t.Fatal("private exact reference did not validate independently", err)
	}
	if err := r.ValidateRuntimeEnhancementCaptureBinding(t.Context(), old); err == nil {
		t.Fatal("private reader accepted an execution capture as its own")
	}
	if _, err := r.ReadRuntimeEnhancementTargetCapture(t.Context(), appservice.RuntimeEnhancementTargetCaptureRequest{}); err != nil || targetReads != 1 {
		t.Fatal("private TARGET capture was disabled or used a global port", err)
	}
	if err := r.ValidateRuntimeEnhancementTargetCapture(t.Context(), appservice.RuntimeEnhancementTargetCapture{}); err != nil || targetValidations != 1 {
		t.Fatal("private TARGET validation did not use its own port", err)
	}
	if r.RuntimeEnhancementTargetReviewSupported() {
		t.Fatal("a private review reader advertised the global TARGET choices capability")
	}
	if _, err := r.ReadRuntimeEnhancementTargetChoices(t.Context(), appservice.RuntimeEnhancementTargetChoicesCaptureRequest{}); err == nil || globalChoices != 0 {
		t.Fatal("a private review read global TARGET choices", err)
	}
	if _, err := r.NewRuntimeEnhancementReviewReader(t.Context(), old.CatalogCaptureID, old.Publication); err == nil || factories != 1 {
		t.Fatal("a retained private reader minted another read window", err)
	}
	again, err := f.r.readEnhancementChoicesCapture(t.Context(), old.CatalogCaptureID, old.Publication,
		func() time.Time { return time.UnixMilli(old.IssuedAtUnixMS + 29_000) })
	if err != nil || !reflect.DeepEqual(again, old) || f.begins != 1 || factories != 1 {
		t.Fatal("new review changed ordinary live-child choices semantics", again, err)
	}
}

func TestTrustedEnhancementReviewReaderRejectsIncompleteOrForeignFactory(t *testing.T) {
	for _, reason := range []string{"missing_factory", "incomplete_private_port", "missing_private_target", "foreign_parent", "foreign_owner", "cancelled", "parent_changes_in_factory"} {
		t.Run(reason, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			old, err := f.read()
			if err != nil {
				t.Fatal(err)
			}
			factories := 0
			f.r.port.NewEnhancementReviewPort = func() EnhancementReviewNativePort {
				factories++
				if reason == "parent_changes_in_factory" {
					*f.owner += " "
				}
				private := EnhancementReviewNativePort{InspectionBegin: f.r.port.InspectionBegin,
					InspectionPage: f.r.port.InspectionPage, InspectionValidate: f.r.port.InspectionValidate}
				if reason == "incomplete_private_port" {
					private.InspectionValidate = nil
				}
				return private
			}
			catalog, publication, ctx := old.CatalogCaptureID, old.Publication, t.Context()
			switch reason {
			case "missing_factory":
				f.r.port.NewEnhancementReviewPort = nil
			case "missing_private_target":
				f.r.port.TargetCaptureValidate = func(context.Context, appservice.RuntimeEnhancementTargetCapture) error { return nil }
			case "foreign_parent":
				catalog = strings.Repeat("9", 32)
			case "foreign_owner":
				publication.OwnerEpoch += ":foreign"
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}
			if _, err := f.r.NewRuntimeEnhancementReviewReader(ctx, catalog, publication); err == nil {
				t.Fatal("unsupported or changed private source was accepted")
			}
			wantFactories := 0
			if reason == "incomplete_private_port" || reason == "missing_private_target" || reason == "parent_changes_in_factory" {
				wantFactories = 1
			}
			if factories != wantFactories || f.begins != 1 || !reflect.DeepEqual(old, *f.r.enhancementCapture) {
				t.Fatal("failed private factory touched the original capture or read an untrusted child")
			}
		})
	}
}

// These private transport fixtures prove lease/reference retirement, not native
// proxy provenance, confirmed execution, successful traffic or Android behavior.
func stageEnhancementRefresh(f *enhancementReaderFixture, id string, advance int64) {
	f.r.port.InspectionBegin = func(parent string) (string, error) {
		f.begins++
		if parent != f.parent.CaptureID {
			return "", appservice.ErrRuntimeCatalogSource
		}
		f.header.CaptureID = id
		f.header.IssuedAtUnixMS += advance
		f.header.ValidUntilUnixMS += advance
		f.expired = false
		f.encode()
		return f.raw, nil
	}
}

func TestTrustedEnhancementExplicitRefreshRetiresOldFixedLease(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	old, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	f.expired = true
	if _, err := f.read(); err == nil || f.begins != 1 {
		t.Fatal("ordinary read silently renewed expired observation", err, f.begins)
	}
	stageEnhancementRefresh(f, strings.Repeat("2", 32), 31_000)
	fresh, err := f.r.RefreshRuntimeEnhancementCapture(context.Background(), old.CatalogCaptureID, old.Publication)
	if err != nil || fresh.CaptureID == old.CaptureID || fresh.CatalogCaptureID != old.CatalogCaptureID ||
		fresh.Publication != old.Publication || fresh.IssuedAtUnixMS != old.IssuedAtUnixMS+31_000 ||
		fresh.ValidUntilUnixMS != old.ValidUntilUnixMS+31_000 || f.begins != 2 {
		t.Fatal("explicit refresh lost original source or native fixed lifetime", err, fresh, f.begins)
	}
	if err := f.r.ValidateRuntimeEnhancementCaptureBinding(context.Background(), old); err == nil {
		t.Fatal("old exact reference survived refresh")
	}
	if err := f.r.ValidateRuntimeEnhancementCapture(context.Background(), old.CaptureID, old.CatalogCaptureID, old.Publication); err == nil {
		t.Fatal("old capture ID survived refresh")
	}
	if err := f.r.ValidateRuntimeEnhancementCaptureBinding(context.Background(), fresh); err != nil {
		t.Fatal(err)
	}
	fresh.Objects[0].EffectiveMembers[0] = "caller-edit"
	fresh.Roots[0].Name = "caller-edit"
	again, err := f.read()
	if err != nil || !reflect.DeepEqual(again.Objects, old.Objects) || !reflect.DeepEqual(again.Roots, old.Roots) ||
		again.ValidUntilUnixMS != old.ValidUntilUnixMS+31_000 || f.begins != 2 {
		t.Fatal("read aliased refreshed graph or extended its native deadline", err)
	}
}

func TestTrustedEnhancementRefreshFailureCannotResurrectRetiredReference(t *testing.T) {
	cases := map[string]func(*enhancementReaderFixture){
		"same_id":        func(f *enhancementReaderFixture) { stageEnhancementRefresh(f, f.header.CaptureID, 1) },
		"same_issuance":  func(f *enhancementReaderFixture) { stageEnhancementRefresh(f, strings.Repeat("2", 32), 0) },
		"clock_rollback": func(f *enhancementReaderFixture) { stageEnhancementRefresh(f, strings.Repeat("2", 32), -1) },
		"begin_error": func(f *enhancementReaderFixture) {
			f.r.port.InspectionBegin = func(string) (string, error) {
				f.begins++
				return "", appservice.ErrRuntimeCatalogSource
			}
		},
		"malformed_graph": func(f *enhancementReaderFixture) {
			stageEnhancementRefresh(f, strings.Repeat("2", 32), 1)
			begin := f.r.port.InspectionBegin
			f.r.port.InspectionBegin = func(id string) (string, error) {
				if _, err := begin(id); err != nil {
					return "", err
				}
				f.rows[0].EffectiveMembers[0] = "n999"
				f.encode()
				return f.raw, nil
			}
		},
		"source_change_during_pages": func(f *enhancementReaderFixture) {
			stageEnhancementRefresh(f, strings.Repeat("2", 32), 1)
			page := f.r.port.InspectionPage
			f.r.port.InspectionPage = func(id string, offset int32) (string, error) {
				raw, err := page(id, offset)
				*f.owner = strings.Replace(*f.owner, `"native_runtime_token":"`+strings.Repeat("c", 32)+`"`, `"native_runtime_token":"`+strings.Repeat("d", 32)+`"`, 1)
				return raw, err
			}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			old, err := f.read()
			if err != nil {
				t.Fatal(err)
			}
			header, rows, owner := f.header, cloneEnhancementCapture(old).Objects, *f.owner
			mutate(f)
			if _, err := f.r.RefreshRuntimeEnhancementCapture(context.Background(), old.CatalogCaptureID, old.Publication); err == nil {
				t.Fatal("invalid refresh accepted")
			}
			if f.r.enhancementCapture != nil || f.begins != 2 {
				t.Fatal("failed acquisition retained old private reference", f.begins)
			}
			// Restoring every old wire fact must not restore the retired lease.
			f.header, f.rows, *f.owner, f.expired = header, rows, owner, false
			f.encode()
			f.r.port.InspectionBegin = func(string) (string, error) { f.begins++; return f.raw, nil }
			if _, err := f.read(); err == nil {
				t.Fatal("old issuance resurrected after failed acquisition")
			}
			if err := f.r.ValidateRuntimeEnhancementCaptureBinding(context.Background(), old); err == nil {
				t.Fatal("old exact reference resurrected")
			}
		})
	}
}

func TestTrustedEnhancementForeignRefreshDoesNotRetireCurrentLease(t *testing.T) {
	for _, name := range []string{"foreign_parent", "foreign_publication", "cancelled_before"} {
		t.Run(name, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			old, err := f.read()
			if err != nil {
				t.Fatal(err)
			}
			parent, pub, ctx := old.CatalogCaptureID, old.Publication, context.Background()
			switch name {
			case "foreign_parent":
				parent = strings.Repeat("9", 32)
			case "foreign_publication":
				pub.NativeEpoch++
			case "cancelled_before":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}
			if _, err := f.r.RefreshRuntimeEnhancementCapture(ctx, parent, pub); err == nil || f.begins != 1 {
				t.Fatal("foreign/cancelled request acquired new metadata", err)
			}
			if err := f.r.ValidateRuntimeEnhancementCaptureBinding(context.Background(), old); err != nil {
				t.Fatal("unrelated request retired current lease", err)
			}
		})
	}
}

func TestTrustedEnhancementRefreshCancellationRetiresInFlightAcquisition(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	old, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	stageEnhancementRefresh(f, strings.Repeat("2", 32), 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	page := f.r.port.InspectionPage
	f.r.port.InspectionPage = func(id string, offset int32) (string, error) {
		raw, err := page(id, offset)
		cancel()
		return raw, err
	}
	if _, err := f.r.RefreshRuntimeEnhancementCapture(ctx, old.CatalogCaptureID, old.Publication); !errors.Is(err, context.Canceled) {
		t.Fatal("page cancellation not propagated", err)
	}
	if f.r.enhancementCapture != nil || f.r.ValidateRuntimeEnhancementCaptureBinding(context.Background(), old) == nil {
		t.Fatal("cancelled acquisition left a live prior reference")
	}
}

func TestTrustedEnhancementExactReferenceRejectsCaptureIDABA(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	old, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	stageEnhancementRefresh(f, strings.Repeat("2", 32), 1)
	if _, err := f.r.RefreshRuntimeEnhancementCapture(context.Background(), old.CatalogCaptureID, old.Publication); err != nil {
		t.Fatal(err)
	}
	stageEnhancementRefresh(f, old.CaptureID, 1)
	current, err := f.r.RefreshRuntimeEnhancementCapture(context.Background(), old.CatalogCaptureID, old.Publication)
	if err != nil || current.IssuedAtUnixMS != old.IssuedAtUnixMS+2 {
		t.Fatal("ABA fixture did not produce a distinct forward native lease", err)
	}
	if err := f.r.ValidateRuntimeEnhancementCapture(context.Background(), old.CaptureID, old.CatalogCaptureID, old.Publication); err != nil {
		t.Fatal("fixture should demonstrate why ID-only validation is insufficient", err)
	}
	if err := f.r.ValidateRuntimeEnhancementCaptureBinding(context.Background(), old); err == nil {
		t.Fatal("old exact reference accepted despite different native issuance/deadline")
	}
	if err := f.r.ValidateRuntimeEnhancementCaptureBinding(context.Background(), current); err != nil {
		t.Fatal(err)
	}
}

func TestTrustedEnhancementExactReferenceRejectsAlteredScalars(t *testing.T) {
	cases := map[string]func(*appservice.RuntimeEnhancementCapture){
		"schema":   func(c *appservice.RuntimeEnhancementCapture) { c.SchemaVersion++ },
		"id":       func(c *appservice.RuntimeEnhancementCapture) { c.CaptureID = strings.Repeat("9", 32) },
		"parent":   func(c *appservice.RuntimeEnhancementCapture) { c.CatalogCaptureID = strings.Repeat("9", 32) },
		"source":   func(c *appservice.RuntimeEnhancementCapture) { c.Publication.NativeEpoch++ },
		"issuance": func(c *appservice.RuntimeEnhancementCapture) { c.IssuedAtUnixMS++ },
		"deadline": func(c *appservice.RuntimeEnhancementCapture) { c.ValidUntilUnixMS++ },
		"semantic": func(c *appservice.RuntimeEnhancementCapture) { c.SemanticSHA256 = "sha256:" + strings.Repeat("9", 64) },
		"count":    func(c *appservice.RuntimeEnhancementCapture) { c.ObjectCount++ },
		"complete": func(c *appservice.RuntimeEnhancementCapture) { c.Complete = false },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			capture, err := f.read()
			if err != nil {
				t.Fatal(err)
			}
			mutate(&capture)
			if err := f.r.ValidateRuntimeEnhancementCaptureBinding(context.Background(), capture); err == nil {
				t.Fatal("altered exact reference accepted")
			}
		})
	}
}
