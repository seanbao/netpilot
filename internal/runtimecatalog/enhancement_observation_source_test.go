package runtimecatalog

import (
	"context"
	"errors"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestTrustedObservationSourceUsesRetainedActualPortNotMetadataRenewal(t *testing.T) {
	f, ref := executionSourceFixture(t)
	if e := f.r.ValidateRuntimeEnhancementObservationSource(context.Background(), ref); !errors.Is(e, appservice.ErrRuntimeEnhancementExecution) {
		t.Fatal("missing trusted actual source facet accepted", e)
	}
	calls := 0
	f.r.port.ObservationSourceValidate = func(ctx context.Context, actual appservice.RuntimeEnhancementExecutionSourceReference) error {
		calls++
		if actual.Publication != ref.Publication {
			return appservice.ErrRuntimeCatalogSource
		}
		return ctx.Err()
	}
	f.r.port.Owner = func() (string, error) { t.Fatal("observation read owner JSON"); return "", nil }
	f.r.port.Validate = func(string) (string, error) { t.Fatal("observation refreshed catalog"); return "", nil }
	f.r.port.InspectionBegin = func(string) (string, error) { t.Fatal("observation refreshed graph"); return "", nil }
	f.r.capture = nil
	f.r.enhancementCapture = nil
	if e := f.r.ValidateRuntimeEnhancementObservationSource(context.Background(), ref); e != nil || calls != 1 {
		t.Fatal("expired short capture blocked actual source validation", e, calls)
	}
	changed := ref
	changed.Publication.NativeEpoch++
	if e := f.r.ValidateRuntimeEnhancementObservationSource(context.Background(), changed); !errors.Is(e, appservice.ErrRuntimeCatalogSource) || calls != 2 {
		t.Fatal("changed actual native source survived", e, calls)
	}
}
