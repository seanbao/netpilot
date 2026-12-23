package mihomo

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Real parser/native publication and retained host TUN fixture, but not an
// Android device, elapsed lease expiry, confirmed grant or scoped traffic.
func nativeExecutionSourceFixture(t *testing.T) (enhancementGrantNativeFixture, appservice.RuntimeEnhancementExecutionSourceReference) {
	t.Helper()
	f := newEnhancementGrantNativeFixture(t)
	_ = enhancementGrantNativePreview(t, f)
	operations.Lock()
	catalogID := currentRouteAuthorityRead.header.CaptureID
	operations.Unlock()
	if _, err := BeginRouteNativeInspectionReadJSON(catalogID); err != nil {
		t.Fatal("explicit execution metadata acquisition", err)
	}
	operations.Lock()
	h := currentRouteNativeInspection.header
	operations.Unlock()
	return f, appservice.RuntimeEnhancementExecutionSourceReference{CatalogCaptureID: h.CatalogCaptureID, CaptureID: h.CaptureID,
		Publication: appservice.RuntimeCatalogPublication{OwnerEpoch: h.OwnerEpoch, ArtifactSHA256: h.LoadedArtifactSHA256,
			NativeEpoch: h.Source.NativeEpoch, RuleRevision: h.Source.RuleRevision, ProxyRevision: h.Source.ProxyRevision},
		IssuedAtUnixMS: h.IssuedAtUnixMS, ValidUntilUnixMS: h.ValidUntilUnixMS}
}

func TestEnhancementExecutionSourceBoundedWaitRechecksActualSource(t *testing.T) {
	for _, lockName := range []string{"operations", "state"} {
		for _, mode := range []string{"released", "source_ABA", "cancelled", "deadline"} {
			t.Run(lockName+"/"+mode, func(t *testing.T) {
				f, ref := nativeExecutionSourceFixture(t)
				lock, release := operations.Lock, operations.Unlock
				if lockName == "state" {
					lock, release = state.mu.Lock, state.mu.Unlock
				}
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
				defer cancel()
				ctx = appservice.RuntimeEnhancementExecutionSourceWaitContext(ctx)
				lock()
				var once sync.Once
				unlock := func() { once.Do(release) }
				defer unlock()
				started := time.Now()
				if mode != "deadline" {
					time.AfterFunc(2*time.Millisecond, func() {
						if mode == "source_ABA" {
							f.inner.ForceSet("DIRECT")
							f.inner.ForceSet("local-proxy")
						}
						if mode == "cancelled" {
							cancel()
						} else {
							unlock()
						}
					})
				}
				err := ValidateRuntimeEnhancementExecutionSource(ctx, ref)
				if mode == "released" {
					if err != nil || time.Since(started) < 2*time.Millisecond {
						t.Fatal("genuine bounded source wait did not recover", err, time.Since(started))
					}
				} else if err == nil {
					t.Fatal("source wait accepted changed/cancelled/expired authority")
				}
				if mode == "cancelled" && !errors.Is(err, context.Canceled) || mode == "deadline" && !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal("original context error was replaced", err)
				}
			})
		}
	}
}

func TestEnhancementExecutionSourceActualNativeExactReferenceAndContention(t *testing.T) {
	_, ref := nativeExecutionSourceFixture(t)
	if err := ValidateRuntimeEnhancementExecutionSource(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"capture", "parent", "owner", "artifact", "source", "issuance", "deadline"} {
		t.Run(name, func(t *testing.T) {
			foreign := ref
			switch name {
			case "capture":
				foreign.CaptureID += "0"
			case "parent":
				foreign.CatalogCaptureID += "0"
			case "owner":
				foreign.Publication.OwnerEpoch += "0"
			case "artifact":
				foreign.Publication.ArtifactSHA256 += "0"
			case "source":
				foreign.Publication.NativeEpoch++
			case "issuance":
				foreign.IssuedAtUnixMS++
			case "deadline":
				foreign.ValidUntilUnixMS++
			}
			if err := ValidateRuntimeEnhancementExecutionSource(context.Background(), foreign); err == nil {
				t.Fatal("foreign reference accepted")
			}
		})
	}
	operations.Lock()
	before := time.Now()
	err := ValidateRuntimeEnhancementExecutionSource(context.Background(), ref)
	operations.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) || time.Since(before) >= time.Second {
		t.Fatal("operations contention blocked source fence", err)
	}
	ordinary, finishOrdinary := context.WithTimeout(context.Background(), time.Second)
	operations.Lock()
	err = ValidateRuntimeEnhancementExecutionSource(ordinary, ref)
	operations.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) || ordinary.Err() != nil {
		t.Fatal("a deadline alone enabled waiting without explicit caller intent", err)
	}
	finishOrdinary()
	state.mu.Lock()
	err = ValidateRuntimeEnhancementExecutionSource(context.Background(), ref)
	state.mu.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("state contention not control-cancelled", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ValidateRuntimeEnhancementExecutionSource(ctx, ref); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := ValidateRuntimeEnhancementExecutionSource(context.Background(), ref); err != nil {
		t.Fatal("contention/cancellation retired healthy native read", err)
	}
}

func TestEnhancementExecutionSourceActualNativeManualSourceABACannotRevive(t *testing.T) {
	f, ref := nativeExecutionSourceFixture(t)
	f.inner.ForceSet("DIRECT")
	if err := ValidateRuntimeEnhancementExecutionSource(context.Background(), ref); err == nil {
		t.Fatal("source switch accepted")
	}
	f.inner.ForceSet("local-proxy")
	if err := ValidateRuntimeEnhancementExecutionSource(context.Background(), ref); err == nil {
		t.Fatal("equal final source names revived exact native reference")
	}
}
