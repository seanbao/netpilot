package runtimecatalog

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

func executionSourceFixture(t *testing.T) (*enhancementReaderFixture, appservice.RuntimeEnhancementExecutionSourceReference) {
	t.Helper()
	f := newEnhancementReaderFixture(t)
	read, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	return f, appservice.RuntimeEnhancementExecutionSourceReference{CatalogCaptureID: read.CatalogCaptureID, CaptureID: read.CaptureID,
		Publication: read.Publication, IssuedAtUnixMS: read.IssuedAtUnixMS, ValidUntilUnixMS: read.ValidUntilUnixMS}
}

func TestTrustedExecutionSourceBoundedWaitRechecksReferenceAndCancellation(t *testing.T) {
	for _, mode := range []string{"released", "replaced", "cancelled", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			f, ref := executionSourceFixture(t)
			calls := 0
			f.r.port.ExecutionSourceValidate = func(ctx context.Context, actual appservice.RuntimeEnhancementExecutionSourceReference) error {
				calls++
				if actual != ref {
					t.Fatal("bounded wait changed the exact original reference")
				}
				return ctx.Err()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
			defer cancel()
			ctx = appservice.RuntimeEnhancementExecutionSourceWaitContext(ctx)
			f.r.mu.Lock()
			var once sync.Once
			unlock := func() { once.Do(f.r.mu.Unlock) }
			defer unlock()
			started := time.Now()
			if mode != "deadline" {
				time.AfterFunc(2*time.Millisecond, func() {
					if mode == "replaced" {
						f.r.enhancementCapture.CaptureID += "foreign"
					}
					if mode == "cancelled" {
						cancel()
					} else {
						unlock()
					}
				})
			}
			err := f.r.ValidateRuntimeEnhancementExecutionSource(ctx, ref)
			if mode == "released" {
				if err != nil || calls != 1 || time.Since(started) < 2*time.Millisecond {
					t.Fatal("original bounded source wait failed", err, calls, time.Since(started))
				}
			} else if err == nil || calls != 0 {
				t.Fatal("wait accepted a changed/cancelled/expired reference", err, calls)
			}
			if mode == "cancelled" && !errors.Is(err, context.Canceled) || mode == "deadline" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("original context error was replaced", err)
			}
		})
	}
}

func TestTrustedExecutionSourceUsesOnlyExactPrivateReferenceAndPurePort(t *testing.T) {
	f, ref := executionSourceFixture(t)
	calls := 0
	f.r.port.ExecutionSourceValidate = func(ctx context.Context, actual appservice.RuntimeEnhancementExecutionSourceReference) error {
		calls++
		if actual != ref {
			t.Fatal("changed reference reached trusted port")
		}
		return ctx.Err()
	}
	// An execution check must never serialize/read a page or acquire/refresh an owner.
	f.r.port.Owner = func() (string, error) { t.Fatal("execution read owner JSON"); return "", nil }
	f.r.port.Validate = func(string) (string, error) { t.Fatal("execution read catalog JSON"); return "", nil }
	f.r.port.InspectionValidate = func(string, string) (string, error) { t.Fatal("execution read graph JSON"); return "", nil }
	f.r.port.InspectionBegin = func(string) (string, error) { t.Fatal("execution refreshed graph"); return "", nil }
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(context.Background(), ref); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	for _, name := range []string{"parent", "capture", "source", "issuance", "deadline"} {
		t.Run(name, func(t *testing.T) {
			foreign := ref
			switch name {
			case "parent":
				foreign.CatalogCaptureID += "0"
			case "capture":
				foreign.CaptureID += "0"
			case "source":
				foreign.Publication.NativeEpoch++
			case "issuance":
				foreign.IssuedAtUnixMS++
			case "deadline":
				foreign.ValidUntilUnixMS++
			}
			if err := f.r.ValidateRuntimeEnhancementExecutionSource(context.Background(), foreign); !errors.Is(err, appservice.ErrRuntimeCatalogSource) || calls != 1 {
				t.Fatal(err, calls)
			}
		})
	}
	f.r.port.ExecutionSourceValidate = nil
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(context.Background(), ref); !errors.Is(err, appservice.ErrRuntimeCatalogSource) {
		t.Fatal("missing pure source facet accepted", err)
	}
}

func TestTrustedExecutionSourceContentionAndCancellationDoNotWaitOrConsumeRead(t *testing.T) {
	f, ref := executionSourceFixture(t)
	calls := 0
	f.r.port.ExecutionSourceValidate = func(ctx context.Context, _ appservice.RuntimeEnhancementExecutionSourceReference) error {
		calls++
		return ctx.Err()
	}
	f.r.mu.Lock()
	before := time.Now()
	err := f.r.ValidateRuntimeEnhancementExecutionSource(context.Background(), ref)
	f.r.mu.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) || time.Since(before) >= time.Second || calls != 0 {
		t.Fatal("contended execution waited/acquired transport", err, calls)
	}
	ordinary, finishOrdinary := context.WithTimeout(context.Background(), time.Second)
	f.r.mu.Lock()
	err = f.r.ValidateRuntimeEnhancementExecutionSource(ordinary, ref)
	f.r.mu.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) || ordinary.Err() != nil || calls != 0 {
		t.Fatal("a deadline alone enabled waiting without the explicit caller intent", err, calls)
	}
	finishOrdinary()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(ctx, ref); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatal(err, calls)
	}
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(context.Background(), ref); err != nil || calls != 1 {
		t.Fatal("control cancellation consumed current reference", err)
	}
	f.r.port.ExecutionSourceValidate = func(ctx context.Context, _ appservice.RuntimeEnhancementExecutionSourceReference) error {
		cancel()
		return nil
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(ctx, ref); !errors.Is(err, context.Canceled) {
		t.Fatal("late cancellation accepted", err)
	}
}

func TestTrustedExecutionSourceRetainsOnlyInstalledPrivateChildAfterCacheReplacement(t *testing.T) {
	for _, absent := range []bool{false, true} {
		t.Run(map[bool]string{false: "new-child", true: "missing-child"}[absent], func(t *testing.T) {
			f, original := executionSourceFixture(t)
			ordinary, retained := 0, 0
			f.r.port.ExecutionSourceValidate = func(context.Context, appservice.RuntimeEnhancementExecutionSourceReference) error {
				ordinary++
				return nil
			}
			f.r.port.RetainedExecutionSourceValidate = func(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
				retained++
				if ref != original {
					return appservice.ErrRuntimeCatalogSource
				}
				return ctx.Err()
			}
			if absent {
				f.r.enhancementCapture, f.r.enhancementCatalogID = nil, ""
			} else {
				f.r.enhancementCapture.CaptureID += "-new-read"
			}
			if err := f.r.ValidateRuntimeEnhancementExecutionSource(t.Context(), original); err != nil || retained != 1 || ordinary != 0 {
				t.Fatal("installed-only source did not receive the exact old private tuple", err, ordinary, retained)
			}
			if err := f.r.ValidateRuntimeEnhancementCapture(t.Context(), original.CaptureID, original.CatalogCaptureID, original.Publication); err == nil {
				t.Fatal("retained execution source revived a public read token")
			}
			foreign := original
			foreign.ValidUntilUnixMS++
			if err := f.r.ValidateRuntimeEnhancementExecutionSource(t.Context(), foreign); err == nil || ordinary != 0 {
				t.Fatal("retained source renewed the original deadline", err)
			}
			before := retained
			foreign = original
			foreign.Publication.NativeEpoch++
			if err := f.r.ValidateRuntimeEnhancementExecutionSource(t.Context(), foreign); err == nil || retained != before {
				t.Fatal("another parent publication reached the retained-source port", err)
			}
			f.r.port.ExecutionSourceValidate = nil
			if err := f.r.ValidateRuntimeEnhancementExecutionSource(t.Context(), original); err == nil || retained != before {
				t.Fatal("missing original source capability fell back to retained metadata", err)
			}
		})
	}
}

func TestTrustedExecutionSourceNeverFallsBackOnCurrentFailureOrRetainedUnknown(t *testing.T) {
	f, original := executionSourceFixture(t)
	retained := 0
	f.r.port.ExecutionSourceValidate = func(context.Context, appservice.RuntimeEnhancementExecutionSourceReference) error {
		return appservice.ErrRuntimeCatalogSource
	}
	f.r.port.RetainedExecutionSourceValidate = func(context.Context, appservice.RuntimeEnhancementExecutionSourceReference) error {
		retained++
		return nil
	}
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(t.Context(), original); !errors.Is(err, appservice.ErrRuntimeCatalogSource) || retained != 0 {
		t.Fatal("a current-source failure borrowed an installed cohort", err, retained)
	}
	f.r.enhancementCapture.CaptureID += "-new-read"
	f.r.port.RetainedExecutionSourceValidate = func(context.Context, appservice.RuntimeEnhancementExecutionSourceReference) error {
		return context.DeadlineExceeded
	}
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(t.Context(), original); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("unknown installed source was promoted to current", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	f.r.port.RetainedExecutionSourceValidate = func(context.Context, appservice.RuntimeEnhancementExecutionSourceReference) error {
		cancel()
		return nil
	}
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(ctx, original); !errors.Is(err, context.Canceled) {
		t.Fatal("retained source ignored late cancellation", err)
	}
}

func TestExecutionSourceConcurrentReadsStillFenceReplacement(t *testing.T) {
	f, ref := executionSourceFixture(t)
	entered, release := make(chan struct{}, 2), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	f.r.port.ExecutionSourceValidate = func(ctx context.Context, actual appservice.RuntimeEnhancementExecutionSourceReference) error {
		if actual != ref {
			return appservice.ErrRuntimeCatalogSource
		}
		entered <- struct{}{}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	result := make(chan error, 2)
	for range 2 {
		go func() { result <- f.r.ValidateRuntimeEnhancementExecutionSource(ctx, ref) }()
		select {
		case <-entered:
		case err := <-result:
			t.Fatal("non-mutating validation serialized or skipped", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if f.r.mu.TryLock() {
		f.r.mu.Unlock()
		t.Fatal("capture writer crossed a live native read")
	}
	unblock()
	for range 2 {
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
	f.r.mu.Lock()
	f.r.enhancementCapture.CaptureID += "-replaced"
	f.r.mu.Unlock()
	if err := f.r.ValidateRuntimeEnhancementExecutionSource(ctx, ref); !errors.Is(err, appservice.ErrRuntimeCatalogSource) {
		t.Fatal("source accepted after replacement", err)
	}
}

func TestCatalogReadsDoNotExcludeSamePublicationExecution(t *testing.T) {
	for _, name := range []string{"parent", "child", "choices", "validate-parent", "validate-child", "binding"} {
		t.Run(name, func(t *testing.T) {
			f, ref := executionSourceFixture(t)
			child := cloneEnhancementCapture(*f.r.enhancementCapture)
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			start, release := make(chan struct{}), make(chan struct{})
			f.r.port.ExecutionSourceValidate = func(ctx context.Context, actual appservice.RuntimeEnhancementExecutionSourceReference) error {
				if actual != ref {
					return appservice.ErrRuntimeCatalogSource
				}
				close(start)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			verified := make(chan error, 1)
			go func() { verified <- f.r.ValidateRuntimeEnhancementExecutionSource(ctx, ref) }()
			select {
			case <-start:
			case <-ctx.Done():
				t.Fatal("reader did not enter")
			}
			done := make(chan error, 1)
			go func() {
				var err error
				switch name {
				case "parent":
					_, err = f.r.ReadRuntimeRouteCatalog(ctx)
				case "child":
					_, err = f.read()
				case "choices":
					_, err = f.r.ReadRuntimeEnhancementChoicesCapture(ctx, ref.CatalogCaptureID, ref.Publication)
				case "validate-parent":
					err = f.r.ValidateRuntimeRouteCatalog(ctx, ref.CatalogCaptureID, ref.Publication)
				case "validate-child":
					err = f.r.ValidateRuntimeEnhancementCapture(ctx, ref.CaptureID, ref.CatalogCaptureID, ref.Publication)
				case "binding":
					err = f.r.ValidateRuntimeEnhancementCaptureBinding(ctx, child)
				}
				done <- err
			}()
			select {
			case err := <-done:
				close(release)
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(200 * time.Millisecond):
				close(release)
				<-done
				t.Error("non-mutating request queued for exclusive access to the identical publication")
			}
			if err := <-verified; err != nil {
				t.Fatal(err)
			}
		})
	}
}
