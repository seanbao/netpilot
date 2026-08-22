package runtimecatalog

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestTrustedReaderUnavailableSlotDoesNotClaimParentChangeOrRecapture(t *testing.T) {
	for _, boundary := range []string{"slot-only", "owner-changed", "owner-unavailable", "cancelled"} {
		t.Run(boundary, func(t *testing.T) {
			r, owner, _, _, begins := readerFixture(t)
			capture, err := r.ReadRuntimeRouteCatalog(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			originalOwner := r.port.Owner
			r.port.Validate = func(string) (string, error) {
				switch boundary {
				case "owner-changed":
					*owner = strings.Replace(*owner, strings.Repeat("a", 32), strings.Repeat("b", 32), 1)
				case "owner-unavailable":
					r.port.Owner = func() (string, error) { return "", errors.New("withdrawn native owner") }
				case "cancelled":
					cancel()
				}
				return "", appservice.ErrRuntimeCatalogReadUnavailable
			}
			err = r.ValidateRuntimeRouteCatalog(ctx, capture.CaptureID, capture.Publication)
			want := appservice.ErrRuntimeCatalogReadUnavailable
			if boundary == "owner-changed" || boundary == "owner-unavailable" {
				want = appservice.ErrRuntimeCatalogSource
			}
			if boundary == "cancelled" {
				want = context.Canceled
			}
			if !errors.Is(err, want) || *begins != 1 || r.capture.CaptureID != capture.CaptureID {
				t.Fatal("unavailable slot was reissued or incorrectly classified", boundary, err, *begins)
			}
			r.port.Owner = originalOwner
		})
	}
}
