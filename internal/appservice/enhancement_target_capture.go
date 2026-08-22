package appservice

import (
	"context"
	"reflect"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// A public request selects an already observed native match. It supplies no
// rule ordinal, UID, DNS assertion, original adapter, or synthetic metadata.
type EnhancementTargetGrantReviewRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
	ObservationReference          string
	Target                        routing.TargetIdentity
	Permissions                   EnhancementGrantPermissionIntent
}

type RuntimeEnhancementTargetCaptureRequest struct {
	CatalogCaptureID, EnhancementCaptureID string
	Publication                            RuntimeCatalogPublication
	ObservationReference                   string
	Target                                 routing.TargetIdentity
}

// Detached facts from a private actual-match handle. This DTO is neither
// evidence authority nor an execution capability. The trusted reader must
// retain and validate the native-only handle that produced every field.
type RuntimeEnhancementTargetCapture struct {
	SchemaVersion                          uint32
	CaptureID                              string
	CatalogCaptureID, EnhancementCaptureID string
	Publication                            RuntimeCatalogPublication
	ObservationReference                   string
	IssuedAtUnixMS, ValidUntilUnixMS       int64
	Complete                               bool
	Target                                 routing.TargetDescriptor
	DNSContextID                           string
	Rule                                   RuntimeCatalogNativeRule
}

// This optional in-process port reads a retained real first-match occurrence,
// not a caller's rule assertion. It must never resolve DNS, find a process,
// unwrap a group, probe, dial, invoke a selector, or rematch synthetic metadata.
// Validate joins the exact native handle, parent source, owner and actual DNS/
// network custody; comparing caller-supplied strings is not validation.
type RuntimeEnhancementTargetCaptureReader interface {
	ReadRuntimeEnhancementTargetCapture(context.Context, RuntimeEnhancementTargetCaptureRequest) (RuntimeEnhancementTargetCapture, error)
	ValidateRuntimeEnhancementTargetCapture(context.Context, RuntimeEnhancementTargetCapture) error
}

func (s *Service) PreviewEnhancementTargetGrant(ctx context.Context, req EnhancementTargetGrantReviewRequest) (EnhancementGrantReview, error) {
	return s.previewEnhancementTargetGrant(ctx, req, time.Now)
}

func (s *Service) previewEnhancementTargetGrant(ctx context.Context, req EnhancementTargetGrantReviewRequest, clock func() time.Time) (EnhancementGrantReview, error) {
	return s.previewEnhancementGrant(ctx, enhancementGrantReviewRequest{ProfileID: req.ProfileID,
		ExpectedStateVersion: req.ExpectedStateVersion, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: req.CatalogIdentitySHA256, Kind: "target", Target: req.Target,
		ObservationReference: req.ObservationReference, Permissions: req.Permissions}, clock)
}

func enhancementScopeRule(scope model.EnhancementGrantScope) *model.EnhancementGrantRuleBinding {
	if scope.Kind == "rule" && scope.Rule != nil {
		return scope.Rule
	}
	if scope.Kind == "target" && scope.Target != nil {
		return &scope.Target.Rule
	}
	return nil
}

func enhancementScopeTarget(scope model.EnhancementGrantScope) (routing.TargetIdentity, bool) {
	if scope.Kind != "target" || scope.Target == nil {
		return routing.TargetIdentity{}, false
	}
	t := scope.Target
	identity := routing.TargetIdentity{Kind: routing.TargetKind(t.Kind), Value: t.Value, Port: t.Port,
		Protocol: routing.TargetProtocol(t.Protocol), Family: routing.TargetAddressFamily(t.Family)}
	return identity, routing.ValidateTargetIdentity(identity) == nil
}

func enhancementTargetBinding(target routing.TargetIdentity, rule model.EnhancementGrantRuleBinding) *model.EnhancementGrantTargetBinding {
	return &model.EnhancementGrantTargetBinding{Kind: string(target.Kind), Value: target.Value, Port: target.Port,
		Protocol: string(target.Protocol), Family: string(target.Family), Rule: rule}
}

func cloneEnhancementTargetCapture(c *RuntimeEnhancementTargetCapture) *RuntimeEnhancementTargetCapture {
	if c == nil {
		return nil
	}
	cloned := *c
	cloned.Rule = *cloneEnhancementReviewNativeRule(&c.Rule)
	return &cloned
}

func enhancementTargetCaptureCurrent(c RuntimeEnhancementTargetCapture, target routing.TargetIdentity, reference string,
	parent RuntimeEnhancementCapture, now int64) bool {
	if c.SchemaVersion != 1 || !c.Complete || !runtimeCatalogBoundedText(c.CaptureID, 256) ||
		c.ObservationReference != reference || c.CatalogCaptureID != parent.CatalogCaptureID || c.EnhancementCaptureID != parent.CaptureID ||
		c.Publication != parent.Publication || c.IssuedAtUnixMS < parent.IssuedAtUnixMS || c.ValidUntilUnixMS > parent.ValidUntilUnixMS ||
		c.IssuedAtUnixMS <= 0 || c.ValidUntilUnixMS <= c.IssuedAtUnixMS || c.ValidUntilUnixMS-c.IssuedAtUnixMS > 30_000 ||
		now < c.IssuedAtUnixMS || now >= c.ValidUntilUnixMS || c.Target.Identity != target ||
		routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: &target}) != nil ||
		!runtimeCatalogBoundedText(c.DNSContextID, 256) || c.Target.DNSValidUntilUnixMS < 0 ||
		c.Target.DNSValidUntilUnixMS != 0 && (now >= c.Target.DNSValidUntilUnixMS || c.ValidUntilUnixMS > c.Target.DNSValidUntilUnixMS) {
		return false
	}
	d := c.Target
	if target.Kind != routing.TargetDomain {
		return d.Source == routing.TargetSourceIP && d.Confidence == routing.TargetConfidenceObserved && d.DNSValidUntilUnixMS == 0
	}
	switch d.Source {
	case routing.TargetSourceExplicit, routing.TargetSourceSniffed:
		return d.Confidence == routing.TargetConfidenceObserved || d.Confidence == routing.TargetConfidenceCorroborated
	case routing.TargetSourceDNS:
		return d.DNSValidUntilUnixMS > now && (d.Confidence == routing.TargetConfidenceObserved || d.Confidence == routing.TargetConfidenceCorroborated)
	case routing.TargetSourceFakeIP:
		return d.Confidence == routing.TargetConfidenceCurrentMapping && d.DNSValidUntilUnixMS == 0
	case routing.TargetSourceHosts:
		return d.DNSValidUntilUnixMS == 0 && (d.Confidence == routing.TargetConfidenceCurrentMapping ||
			d.Confidence == routing.TargetConfidenceObserved || d.Confidence == routing.TargetConfidenceCorroborated) ||
			d.DNSValidUntilUnixMS > now && d.Confidence == routing.TargetConfidenceCorroborated
	default:
		return false
	}
}

func validateEnhancementTargetReviewLocked(ctx context.Context, store *stateStore, lease enhancementGrantReviewLease, now time.Time) error {
	target, valid := enhancementScopeTarget(lease.Scope)
	if !valid || lease.TargetCapture == nil || lease.NativeRule == nil ||
		!enhancementTargetCaptureCurrent(*lease.TargetCapture, target, lease.TargetCapture.ObservationReference, lease.Capture, now.UnixMilli()) ||
		!reflect.DeepEqual(lease.TargetCapture.Rule, *lease.NativeRule) {
		return ErrEnhancementGrantReview
	}
	reader, ok := lease.Reader.(RuntimeEnhancementTargetCaptureReader)
	if !ok {
		return ErrRuntimeCatalogSource
	}
	return reader.ValidateRuntimeEnhancementTargetCapture(ctx, *cloneEnhancementTargetCapture(lease.TargetCapture))
}
