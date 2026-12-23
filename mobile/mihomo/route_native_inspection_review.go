package mihomo

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// Function fields are a trusted Go composition port, not gomobile methods or a
// serialized execution capability. Each factory owns just one private session.
type EnhancementReviewNativePort struct {
	InspectionBegin       func(string) (string, error)
	InspectionPage        func(string, int32) (string, error)
	InspectionValidate    func(string, string) (string, error)
	TargetCaptureRead     func(context.Context, appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error)
	TargetCaptureValidate func(context.Context, appservice.RuntimeEnhancementTargetCapture) error
}

type nativeEnhancementReviewReader struct {
	session atomic.Pointer[routeNativeInspectionSession]
	began   atomic.Bool // one private acquisition, never a review renewal
}

// NewEnhancementReviewNativePort allocates no native snapshot until Begin. A
// preview cannot replace the global child used by choices or installed actors.
func NewEnhancementReviewNativePort() EnhancementReviewNativePort {
	port, _ := newEnhancementReviewNativePort()
	return port
}

func newEnhancementReviewNativePort() (EnhancementReviewNativePort, *nativeEnhancementReviewReader) {
	r := &nativeEnhancementReviewReader{}
	return EnhancementReviewNativePort{
		InspectionBegin: r.begin, InspectionPage: r.page, InspectionValidate: r.validate,
		TargetCaptureRead: r.readTarget, TargetCaptureValidate: r.validateTarget,
	}, r
}

func (r *nativeEnhancementReviewReader) begin(catalogID string) (string, error) {
	if !dnsPublicationTokenPattern.MatchString(catalogID) {
		return "", errors.New("invalid native inspection catalog identity")
	}
	if !r.began.CompareAndSwap(false, true) {
		return "", errRouteAuthorityReadStale
	}
	s, err := prepareRouteNativeInspection(catalogID)
	if err != nil {
		return "", err
	}
	operations.RLock()
	defer operations.RUnlock()
	if !s.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	r.session.Store(s)
	return s.encoded, nil
}

func (r *nativeEnhancementReviewReader) page(captureID string, offset int32) (string, error) {
	if !dnsPublicationTokenPattern.MatchString(captureID) || offset < 0 {
		return "", errors.New("invalid native inspection page request")
	}
	operations.RLock()
	defer operations.RUnlock()
	s := r.session.Load()
	if s == nil || s.header.CaptureID != captureID || !s.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	page, ok := s.pages[uint32(offset)]
	if !ok {
		return "", errors.New("offset is not a captured native inspection page boundary")
	}
	return page, nil
}

func (r *nativeEnhancementReviewReader) validate(captureID, catalogID string) (string, error) {
	if !dnsPublicationTokenPattern.MatchString(captureID) || !dnsPublicationTokenPattern.MatchString(catalogID) {
		return "", errors.New("invalid native inspection identity")
	}
	operations.RLock()
	defer operations.RUnlock()
	s := r.session.Load()
	if s == nil || s.header.CaptureID != captureID || s.header.CatalogCaptureID != catalogID || !s.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	return s.encoded, nil
}

func (r *nativeEnhancementReviewReader) readTarget(ctx context.Context, req appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
	if ctx == nil || ctx.Err() != nil || !operations.TryRLock() {
		return appservice.RuntimeEnhancementTargetCapture{}, errRouteAuthorityReadStale
	}
	defer operations.RUnlock()
	capture, err := nativeTargetCaptureForSessionLocked(ctx, r.session.Load(), req)
	capture.Rule.Dependencies = append([]routing.RouteCatalogDependency{}, capture.Rule.Dependencies...)
	return capture, err
}

func (r *nativeEnhancementReviewReader) validateTarget(ctx context.Context, capture appservice.RuntimeEnhancementTargetCapture) error {
	if ctx == nil || ctx.Err() != nil || !operations.TryRLock() {
		return errRouteAuthorityReadStale
	}
	defer operations.RUnlock()
	return validateNativeTargetCaptureForSessionLocked(ctx, r.session.Load(), capture)
}
