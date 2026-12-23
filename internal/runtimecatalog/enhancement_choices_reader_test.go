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

func TestEnhancementConcurrentExpiredChoicesShareExactRefresh(t *testing.T) {
	for _, disposition := range []string{"success", "failed", "cancelled", "different_parent"} {
		t.Run(disposition, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			old, err := f.read()
			if err != nil {
				t.Fatal(err)
			}
			f.expired = true
			stageEnhancementRefresh(f, strings.Repeat("2", 32), 31_000)
			if disposition == "failed" {
				f.r.port.InspectionBegin = func(string) (string, error) { f.begins++; return "", appservice.ErrRuntimeCatalogSource }
			}
			// Every caller has inspected the exact expired publication before
			// any one can issue. No stale expiry may refresh a second child.
			const n = 12
			arrived, release := make(chan struct{}, n), make(chan struct{})
			done := make(chan error, n)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			for range n {
				go func() {
					fresh, err := f.r.readEnhancementChoicesCapture(ctx, old.CatalogCaptureID, old.Publication, func() time.Time {
						arrived <- struct{}{}
						select {
						case <-release:
						case <-ctx.Done():
						}
						return time.UnixMilli(old.ValidUntilUnixMS)
					})
					if err == nil && (fresh.CaptureID != strings.Repeat("2", 32) || fresh.IssuedAtUnixMS != old.IssuedAtUnixMS+31000) {
						err = errors.New("read a different publication")
					}
					done <- err
				}()
			}
			for range n {
				select {
				case <-arrived:
				case <-ctx.Done():
					t.Fatal("failed to observe original expiry concurrently")
				}
			}
			if disposition == "cancelled" {
				cancel()
			}
			if disposition == "different_parent" {
				*f.owner += " "
			}
			close(release)
			for range n {
				err := <-done
				switch disposition {
				case "success":
					if err != nil {
						t.Fatal(err)
					}
				case "cancelled":
					if !errors.Is(err, context.Canceled) {
						t.Fatal("cancel lost", err)
					}
				default:
					if !errors.Is(err, appservice.ErrRuntimeCatalogSource) {
						t.Fatal("invalid source authorized", err)
					}
				}
			}
			want := 2
			if disposition == "cancelled" || disposition == "different_parent" {
				want = 1
			}
			if f.begins != want {
				t.Fatalf("%d new acquisitions", f.begins-1)
			}
		})
	}
}

func TestEnhancementSetupReserveIsLimitedToNewAdmission(t *testing.T) {
	const lead = 9 * time.Second
	for _, test := range []struct {
		name      string
		remaining time.Duration
		replace   bool
	}{{"fresh", lead + time.Millisecond, false}, {"due", lead, true}, {"too_short", 3500 * time.Millisecond, true}} {
		t.Run(test.name, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			old, err := f.read()
			if err != nil {
				t.Fatal(err)
			}
			now := time.UnixMilli(old.ValidUntilUnixMS).Add(-test.remaining)
			current := func() time.Time { return now }
			stageEnhancementRefresh(f, strings.Repeat("2", 32), now.UnixMilli()-old.IssuedAtUnixMS)
			unchanged, err := f.r.readEnhancementChoicesCapture(t.Context(), old.CatalogCaptureID, old.Publication, current)
			if err != nil || !reflect.DeepEqual(old, unchanged) || f.begins != 1 {
				t.Fatal("choice read replaced a live child", err)
			}
			read := func() (appservice.RuntimeEnhancementCapture, bool, error) {
				return f.r.readEnhancementAdmissionCapture(t.Context(), old.CatalogCaptureID, old.Publication, lead, current)
			}
			got, early, err := read()
			if err != nil || early != test.replace || (got.CaptureID != old.CaptureID) != test.replace || got.CatalogCaptureID != old.CatalogCaptureID || got.Publication != old.Publication || now.Add(lead).UnixMilli() >= got.ValidUntilUnixMS {
				t.Fatal("wrong activation metadata", early, err)
			}
			n := f.begins
			again, early, err := read()
			if early || err != nil || !reflect.DeepEqual(got, again) || n != f.begins || n > 2 {
				t.Fatal("warm read refreshed unnecessarily", n, f.begins, err)
			}
		})
	}
}

func TestEnhancementSetupReserveRejectsInvalidOwnerClockAndCancelledRead(t *testing.T) {
	for _, kind := range []string{"catalog", "clock", "cancel", "acquisition"} {
		t.Run(kind, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			old, err := f.read()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			now := time.UnixMilli(old.ValidUntilUnixMS - 2000)
			stageEnhancementRefresh(f, strings.Repeat("2", 32), now.UnixMilli()-old.IssuedAtUnixMS)
			switch kind {
			case "catalog":
				*f.owner += " "
			case "clock":
				now = time.UnixMilli(old.IssuedAtUnixMS - 1)
			case "cancel":
				cancel()
			case "acquisition":
				f.r.port.InspectionBegin = func(string) (string, error) { f.begins++; return "", appservice.ErrRuntimeCatalogSource }
			}
			capture, early, err := f.r.readEnhancementAdmissionCapture(ctx, old.CatalogCaptureID, old.Publication, 9*time.Second, func() time.Time { return now })
			if err == nil || early || capture.CaptureID != "" {
				t.Fatal("admission revived an invalid source", kind, err)
			}
			if kind == "acquisition" {
				if f.begins != 2 || f.r.enhancementCapture != nil {
					t.Fatal("failed recapture retried or left the old child usable")
				}
			} else if f.begins != 1 {
				t.Fatal("acquired under a different owner or time", kind)
			}
		})
	}
}

func TestEnhancementSetupParallelReadersRefreshOneShortCapture(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	old, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(old.ValidUntilUnixMS - 3500)
	stageEnhancementRefresh(f, strings.Repeat("2", 32), now.UnixMilli()-old.IssuedAtUnixMS)
	const n = 32
	ready, release, done := make(chan struct{}, n), make(chan struct{}), make(chan error, n)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	for range n {
		go func() {
			got, replaced, err := f.r.readEnhancementAdmissionCapture(ctx, old.CatalogCaptureID, old.Publication, 9*time.Second, func() time.Time {
				ready <- struct{}{}
				select {
				case <-release:
				case <-ctx.Done():
				}
				return now
			})
			if err == nil && (!replaced || got.CaptureID != strings.Repeat("2", 32) || got.IssuedAtUnixMS != now.UnixMilli()) {
				err = errors.New("concurrent admission used unrelated metadata")
			}
			done <- err
		}()
	}
	for range n {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	close(release)
	for range n {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if f.begins != 2 {
		t.Fatal("same capture refreshed multiple times", f.begins)
	}
}
