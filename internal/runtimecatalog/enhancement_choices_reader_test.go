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

func TestTrustedEnhancementChoicesExpiredChildGetsNewMetadataOnly(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	old, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	parent := *f.r.capture
	oldCopy := cloneEnhancementCapture(old)
	f.expired = true
	stageEnhancementRefresh(f, strings.Repeat("2", 32), 31_000)
	clock := func() time.Time { return time.UnixMilli(old.ValidUntilUnixMS) }
	fresh, err := f.r.readEnhancementChoicesCapture(t.Context(), old.CatalogCaptureID, old.Publication, clock)
	if err != nil || f.begins != 2 || fresh.CaptureID == old.CaptureID || fresh.CatalogCaptureID != old.CatalogCaptureID ||
		fresh.Publication != old.Publication || fresh.IssuedAtUnixMS != old.IssuedAtUnixMS+31_000 || fresh.ValidUntilUnixMS != old.ValidUntilUnixMS+31_000 ||
		!reflect.DeepEqual(parent, *f.r.capture) || !reflect.DeepEqual(old, oldCopy) {
		t.Fatal("new choices failed to reacquire the same-parent child without modifying old metadata", fresh, err, f.begins)
	}
	if err := f.r.ValidateRuntimeEnhancementCaptureBinding(t.Context(), old); !errors.Is(err, appservice.ErrRuntimeCatalogSource) {
		t.Fatal("replaced old exact review/capture reference remained valid", err)
	}
	if err := f.r.ValidateRuntimeEnhancementCapture(t.Context(), old.CaptureID, old.CatalogCaptureID, old.Publication); !errors.Is(err, appservice.ErrRuntimeCatalogSource) {
		t.Fatal("query/validation revived an old capture", err)
	}
	read, err := f.read()
	if err != nil || !reflect.DeepEqual(read, fresh) || f.begins != 2 {
		t.Fatal("ordinary reading renewed or replaced the fresh child", read, err, f.begins)
	}
}

func TestTrustedEnhancementChoicesOnlyRefreshesKnownNaturalExpiry(t *testing.T) {
	for _, name := range []string{"before_deadline", "cancelled", "changed_parent", "replaced_slot_before_deadline", "live_child"} {
		t.Run(name, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			old, err := f.read()
			if err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			now := old.IssuedAtUnixMS + 1
			f.expired = name != "live_child"
			stageEnhancementRefresh(f, strings.Repeat("2", 32), 31_000)
			switch name {
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx, now = cancelled, old.ValidUntilUnixMS
			case "changed_parent":
				*f.owner += " "
				now = old.ValidUntilUnixMS
			case "replaced_slot_before_deadline":
				f.header.CaptureID = strings.Repeat("3", 32)
				f.encode()
			}
			got, err := f.r.readEnhancementChoicesCapture(ctx, old.CatalogCaptureID, old.Publication, func() time.Time { return time.UnixMilli(now) })
			if f.begins != 1 || !reflect.DeepEqual(old, *f.r.enhancementCapture) {
				t.Fatal("non-expiry read changed the retained child", got, err, f.begins)
			}
			if name == "live_child" {
				if err != nil || !reflect.DeepEqual(got, old) {
					t.Fatal("live child was needlessly replaced", got, err)
				}
			} else if name == "cancelled" {
				if !errors.Is(err, context.Canceled) {
					t.Fatal("cancelled read changed its original error", err)
				}
			} else if !errors.Is(err, appservice.ErrRuntimeCatalogSource) {
				t.Fatal("non-expiry source failure was repaired", err)
			}
		})
	}
}

func TestTrustedEnhancementChoicesFailedRefreshRetiresOldChild(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	old, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	f.expired = true
	f.r.port.InspectionBegin = func(string) (string, error) {
		f.begins++
		return "", appservice.ErrRuntimeCatalogSource
	}
	_, err = f.r.readEnhancementChoicesCapture(t.Context(), old.CatalogCaptureID, old.Publication, func() time.Time { return time.UnixMilli(old.ValidUntilUnixMS) })
	if !errors.Is(err, appservice.ErrRuntimeCatalogSource) || f.begins != 2 || f.r.enhancementCapture != nil || f.r.enhancementIssuedFloor != old.IssuedAtUnixMS {
		t.Fatal("failed acquisition retained a revivable old child", err, f.begins)
	}
	if err := f.r.ValidateRuntimeEnhancementCaptureBinding(t.Context(), old); !errors.Is(err, appservice.ErrRuntimeCatalogSource) || f.begins != 2 {
		t.Fatal("old validation acquired replacement metadata after failed refresh", err)
	}
}
