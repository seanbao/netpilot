package mihomo

import (
	"context"
	"errors"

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
	session *routeNativeInspectionSession // protected by the existing operations lock
	began   bool                          // one acquisition, never a review renewal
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
	operations.Lock()
	defer operations.Unlock()
	if r.began {
		return "", errRouteAuthorityReadStale
	}
	r.began = true
	s, err := captureRouteNativeInspectionLocked(catalogID)
	if err != nil {
		return "", err
	}
	r.session = s
	return s.encoded, nil
}

func (r *nativeEnhancementReviewReader) page(captureID string, offset int32) (string, error) {
	if !dnsPublicationTokenPattern.MatchString(captureID) || offset < 0 {
		return "", errors.New("invalid native inspection page request")
	}
	operations.Lock()
	defer operations.Unlock()
	s := r.session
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
	operations.Lock()
	defer operations.Unlock()
	s := r.session
	if s == nil || s.header.CaptureID != captureID || s.header.CatalogCaptureID != catalogID || !s.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	return s.encoded, nil
}

func (r *nativeEnhancementReviewReader) readTarget(ctx context.Context, req appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
	if ctx == nil || ctx.Err() != nil || !operations.TryLock() {
		return appservice.RuntimeEnhancementTargetCapture{}, errRouteAuthorityReadStale
	}
	defer operations.Unlock()
	capture, err := nativeTargetCaptureForSessionLocked(ctx, r.session, req)
	capture.Rule.Dependencies = append([]routing.RouteCatalogDependency{}, capture.Rule.Dependencies...)
	return capture, err
}

func (r *nativeEnhancementReviewReader) validateTarget(ctx context.Context, capture appservice.RuntimeEnhancementTargetCapture) error {
	if ctx == nil || ctx.Err() != nil || !operations.TryLock() {
		return errRouteAuthorityReadStale
	}
	defer operations.Unlock()
	return validateNativeTargetCaptureForSessionLocked(ctx, r.session, capture)
}
