package appservice

import "errors"

// enhancementGrantReadRejection retains a classification from the ORIGINAL
// comparison. It does not retain inputs, inspect state or change a sentinel's
// message/identity through errors.Is. Unknown errors/reasons remain untouched.
type enhancementGrantReadRejection struct {
	cause  error
	reason string
}

func (e *enhancementGrantReadRejection) Error() string { return e.cause.Error() }
func (e *enhancementGrantReadRejection) Unwrap() error { return e.cause }

func withEnhancementGrantReadRejection(err error, reason string) error {
	if err == nil || !knownEnhancementGrantReadRejectionReason(reason) ||
		!errors.Is(err, ErrEnhancementGrantReview) && !errors.Is(err, ErrEnhancementGrantState) &&
			!errors.Is(err, ErrRuntimeCatalogFence) && !errors.Is(err, ErrRuntimeCatalogSource) {
		return err
	}
	if EnhancementGrantReadRejectionFieldSuffix(err) != "" {
		return err // Preserve a more precise original nested comparison.
	}
	return &enhancementGrantReadRejection{cause: err, reason: reason}
}

// EnhancementGrantReadRejectionFieldSuffix returns only a fixed safe field path,
// never profile IDs, names, URLs, generations, native content or permission data.
// Absence means unclassified; callers must not invent a cause from a message.
func EnhancementGrantReadRejectionFieldSuffix(err error) string {
	var classified *enhancementGrantReadRejection
	if errors.As(err, &classified) && knownEnhancementGrantReadRejectionReason(classified.reason) {
		return classified.reason
	}
	return ""
}

func knownEnhancementGrantReadRejectionReason(reason string) bool {
	switch reason {
	case "catalog_reference.state_version", "catalog_reference.configuration", "catalog_reference.owner",
		"catalog_reference.artifact", "catalog_reference.source", "catalog_admission.state_version",
		"catalog_admission.configuration", "catalog_admission.artifact", "catalog_admission.policy",
		"choices.state_version", "choices.configuration", "choices.catalog", "choices.capture_shape",
		"choices.capture_publication", "choices.capture_clock", "choices.capture_expired", "choices.native_source",
		"choices.native_validation", "choices.parent_validation", "choices.group_binding", "choices.page_offset",
		"review.state_version", "review.capacity", "review.clock", "review.state_absent", "review.configuration",
		"review.catalog", "review.native_source", "review.capture_shape", "review.capture_publication",
		"review.capture_clock", "review.capture_expired", "review.group_binding", "review.background_scope", "review.imported_pending":
		return true
	case "review.lease.capture_validation_declined", "review.lease.capture_binding_validation_declined", "review.lease.catalog_absent", "review.lease.catalog_capture_changed", "review.lease.catalog_publication_changed", "review.lease.collection_changed", "review.lease.configuration_changed", "review.lease.configuration_lookup_declined", "review.lease.context_after_source", "review.lease.context_before_source", "review.lease.enhancement_reader_absent", "review.lease.grant_clock_rollback", "review.lease.grant_state_absent", "review.lease.group_binding_changed", "review.lease.group_lookup_declined", "review.lease.group_native_rule_present", "review.lease.lineage_changed", "review.lease.native_rule_changed", "review.lease.other_group_binding_changed", "review.lease.other_group_lookup_declined", "review.lease.permissions_changed", "review.lease.reader_absent", "review.lease.retained_review_changed", "review.lease.review_absent", "review.lease.review_clock_rollback", "review.lease.review_digest_changed", "review.lease.review_time_invalid", "review.lease.route_catalog_validation_declined", "review.lease.rule_binding_changed", "review.lease.rule_lookup_declined", "review.lease.rule_native_rule_absent", "review.lease.scope_changed", "review.lease.scope_digest_changed", "review.lease.scope_unsupported", "review.lease.slot_changed", "review.lease.target_capture_unexpected", "review.lease.target_validation_declined":
		return true
	}
	return false
}
