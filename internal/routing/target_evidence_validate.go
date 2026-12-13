package routing

import "slices"

// ValidateTargetEvidenceSnapshot validates retained raw evidence, not its
// derived summaries. Call ReduceTargetEvidence after loading persisted JSON;
// lookup also recomputes the requested summary instead of trusting disk state.
func ValidateTargetEvidenceSnapshot(snapshot TargetEvidenceSnapshot, scope TargetEvidenceScope,
	scopeEpoch uint64, nowUnixMS int64) error {
	if nowUnixMS <= 0 || snapshot.ObservedAtUnixMS <= 0 || nowUnixMS < snapshot.ObservedAtUnixMS {
		return ErrTargetEvidenceClock
	}
	if snapshot.SchemaVersion != TargetEvidenceSchemaVersion || scopeEpoch == 0 ||
		snapshot.ScopeEpoch != scopeEpoch || snapshot.Scope != scope || !validTargetEvidenceScope(scope) {
		return ErrTargetEvidenceFence
	}
	limits := snapshot.Limits
	if limits.MaxEntries == 0 || limits.MaxEntries > MaxTargetEvidenceEntries ||
		limits.EventsPerEntry == 0 || limits.EventsPerEntry > MaxTargetEvidencePerEntry ||
		limits.TTLMS <= 0 || limits.TTLMS > 300_000 || limits.CooldownMS <= 0 || limits.CooldownMS > 30_000 ||
		limits.FailureThreshold == 0 || limits.FailureThreshold > limits.EventsPerEntry {
		return ErrInvalidTargetEvidence
	}
	if len(snapshot.Paths) == 0 || len(snapshot.Paths) > MaxPolicyPaths ||
		len(snapshot.Leases) > int(limits.MaxEntries) || len(snapshot.Records) > int(limits.MaxEntries)*int(limits.EventsPerEntry) {
		return ErrTargetEvidenceCapacity
	}
	paths := make(map[BoundPathRef]struct{}, len(snapshot.Paths))
	for _, path := range snapshot.Paths {
		if path.ProfileID != scope.Profile.ID || path.ProfileContentSHA256 != scope.Profile.ContentSHA256 ||
			path.GraphGeneration == 0 || path.GraphGeneration != snapshot.Paths[0].GraphGeneration ||
			!validPathTypeAndName(path.Type, path.Name) {
			return ErrTargetEvidenceFence
		}
		if _, exists := paths[path]; exists {
			return ErrInvalidTargetEvidence
		}
		paths[path] = struct{}{}
	}
	leases := make(map[TargetIdentity]TargetEvidenceLease, len(snapshot.Leases))
	for _, lease := range snapshot.Leases {
		if err := ValidateTargetIdentity(lease.Target); err != nil {
			return err
		}
		if lease.Epoch == 0 || lease.Epoch > snapshot.NextTargetEpoch || lease.IssuedAtUnixMS <= 0 ||
			lease.IssuedAtUnixMS > lease.LastUsedUnixMS || lease.LastUsedUnixMS > snapshot.ObservedAtUnixMS {
			return ErrTargetEvidenceFence
		}
		if _, exists := leases[lease.Target]; exists {
			return ErrInvalidTargetEvidence
		}
		leases[lease.Target] = lease
	}
	keys := make(map[TargetEvidenceKey]struct{}, len(snapshot.Records))
	pairCounts := make(map[targetEvidencePair]int)
	pairWatermarks := make(map[targetEvidencePair]int64)
	type receiptIdentity struct{ request, attempt, level, contract string }
	receipts := make(map[receiptIdentity]struct{})
	for _, record := range snapshot.Records {
		lease, exists := leases[record.Key.Target]
		if !exists || lease.Epoch != record.TargetEpoch || record.DiscardThroughUnixMS < 0 ||
			record.DiscardThroughUnixMS > snapshot.ObservedAtUnixMS {
			return ErrTargetEvidenceFence
		}
		if _, exists := keys[record.Key]; exists {
			return ErrInvalidTargetEvidence
		}
		keys[record.Key] = struct{}{}
		pair := targetEvidencePairOf(record.Key)
		if watermark, exists := pairWatermarks[pair]; exists && watermark != record.DiscardThroughUnixMS {
			return ErrTargetEvidenceFence
		}
		pairWatermarks[pair] = record.DiscardThroughUnixMS
		pairCounts[pair] += max(1, len(record.Events))
		if len(pairCounts) > int(limits.MaxEntries) || pairCounts[pair] > int(limits.EventsPerEntry) {
			return ErrTargetEvidenceCapacity
		}
		if len(record.Events) > int(limits.EventsPerEntry) {
			return ErrTargetEvidenceCapacity
		}
		if err := validateTargetEvidenceKey(snapshot, record.Key); err != nil {
			return err
		}
		for i, event := range record.Events {
			if event.Key != record.Key || targetObservationEpoch(event) != record.TargetEpoch ||
				(i > 0 && compareTargetObservation(record.Events[i-1], event) >= 0) {
				return ErrInvalidTargetEvidence
			}
			if err := validateTargetObservation(snapshot, event, snapshot.ObservedAtUnixMS); err != nil {
				return err
			}
			identity := receiptIdentity{event.RequestID, event.AttemptID, string(event.Key.Level), event.Key.VerificationID}
			if _, duplicate := receipts[identity]; duplicate {
				return ErrInvalidTargetEvidence
			}
			receipts[identity] = struct{}{}
		}
	}
	return nil
}

func validTargetEvidenceScope(scope TargetEvidenceScope) bool {
	return validProfileIdentity(scope.Profile.ID, scope.Profile.ContentSHA256) && validSHA256(scope.ConfigurationRevision) &&
		validSHA256(scope.PolicySHA256) && validSHA256(scope.PathGraphSHA256) &&
		validOpaqueContextID(scope.NetworkContextID) && validOpaqueContextID(scope.DNSContextID)
}

func validateTargetObservation(snapshot TargetEvidenceSnapshot, event TargetObservation, nowUnixMS int64) error {
	lease, exists := targetEvidenceLease(snapshot, event.Key.Target)
	if !exists || event.Scope != snapshot.Scope || event.ScopeEpoch != snapshot.ScopeEpoch ||
		targetObservationEpoch(event) != lease.Epoch || event.Target.Identity != event.Key.Target {
		return ErrTargetEvidenceFence
	}
	if event.TargetEpoch == 0 {
		admission := event.CoreAdmission
		if admission.TargetEpoch == 0 || admission.AdmittedAtUnixMS < event.ObservedAtUnixMS ||
			admission.AdmittedAtUnixMS > snapshot.ObservedAtUnixMS || lease.IssuedAtUnixMS > admission.AdmittedAtUnixMS ||
			admission.SourcePlanGeneration != event.PlanGeneration || admission.SourcePlanIdentitySHA256 != event.PlanIdentitySHA256 {
			return ErrTargetEvidenceFence
		}
	} else if event.CoreAdmission != (TargetColdAdmission{}) || event.StartedAtUnixMS < lease.IssuedAtUnixMS {
		return ErrTargetEvidenceFence
	}
	if err := validateTargetEvidenceKey(snapshot, event.Key); err != nil {
		return err
	}
	if event.StartedAtUnixMS <= 0 || event.ObservedAtUnixMS < event.StartedAtUnixMS || event.ObservedAtUnixMS > nowUnixMS ||
		event.ValidUntilUnixMS <= event.ObservedAtUnixMS ||
		event.ValidUntilUnixMS > saturatedAddInt64(event.ObservedAtUnixMS, snapshot.Limits.TTLMS) ||
		!validTargetReceiptID(event.RequestID) || !validTargetReceiptID(event.AttemptID) ||
		!validSHA256(event.ArtifactSHA256) || event.ConfidenceBPS > PolicyWeightScale ||
		event.LatencyMS > 120_000 || event.Key.Level != TargetEvidenceDNS && event.PlanGeneration == 0 {
		return ErrInvalidTargetEvidence
	}
	if event.PlanGeneration > 0 && !validSHA256(event.PlanIdentitySHA256) ||
		event.PlanGeneration == 0 && event.PlanIdentitySHA256 != "" {
		return ErrInvalidTargetEvidence
	}
	if err := validateTargetDescriptor(event.Target, event.ObservedAtUnixMS, event.ValidUntilUnixMS); err != nil {
		return err
	}
	switch event.Source {
	case TargetEvidencePassive:
		if event.Key.Level != TargetEvidenceDNS && event.Key.Level != TargetEvidenceDial && event.Key.Level != TargetEvidenceBidirectional {
			return ErrInvalidTargetEvidence
		}
	case TargetEvidenceActiveProbe:
		if event.Key.Level == TargetEvidenceApplication {
			return ErrInvalidTargetEvidence
		}
	case TargetEvidenceAppFeedback:
	default:
		return ErrInvalidTargetEvidence
	}
	switch event.Outcome {
	case TargetEvidenceSuccess:
		if event.FailureCode != "" || event.ConfidenceBPS == 0 {
			return ErrInvalidTargetEvidence
		}
	case TargetEvidenceFailure:
		allowed := validTargetFailureCode(event.Key.Level, event.FailureCode)
		if event.FailureCode == TargetFailureZeroDownloadStall || event.FailureCode == TargetFailureTCPResponseTimeout {
			allowed = allowed && event.Key.Target.Protocol == TargetTCP && event.Source == TargetEvidencePassive
		}
		if event.FailureCode == TargetFailureQUICInitialTimeout {
			allowed = event.Key.Level == TargetEvidenceDial && event.Key.Target.Protocol == TargetUDP &&
				event.TargetEpoch == 0 && event.Source == TargetEvidencePassive && event.LatencyMS == 0
		}
		if event.ConfidenceBPS == 0 || !allowed {
			return ErrInvalidTargetEvidence
		}
	case TargetEvidenceUnknown, TargetEvidenceCancelled:
		if event.FailureCode != "" || event.ConfidenceBPS != 0 {
			return ErrInvalidTargetEvidence
		}
	default:
		return ErrInvalidTargetEvidence
	}
	return nil
}

func validateTargetEvidenceKey(snapshot TargetEvidenceSnapshot, key TargetEvidenceKey) error {
	if err := ValidateTargetIdentity(key.Target); err != nil {
		return err
	}
	if !slices.Contains(snapshot.Paths, key.Path) {
		return ErrTargetEvidenceFence
	}
	switch key.Level {
	case TargetEvidenceDial, TargetEvidenceBidirectional:
		if key.VerificationID != "" {
			return ErrInvalidTargetEvidence
		}
	case TargetEvidenceDNS, TargetEvidenceTLS, TargetEvidenceHTTP, TargetEvidenceApplication:
		if !validTargetReceiptID(key.VerificationID) {
			return ErrInvalidTargetEvidence
		}
	default:
		return ErrInvalidTargetEvidence
	}
	return nil
}

func validTargetReceiptID(value string) bool {
	if !validOpaqueContextID(value) {
		return false
	}
	for _, character := range value {
		if !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == ':' || character == '_' || character == '-' || character == '.') {
			return false
		}
	}
	return true
}

func validateTargetDescriptor(target TargetDescriptor, observedAt, validUntil int64) error {
	if err := ValidateTargetIdentity(target.Identity); err != nil {
		return err
	}
	if target.Confidence != TargetConfidenceObserved && target.Confidence != TargetConfidenceCorroborated && target.Confidence != TargetConfidenceCurrentMapping {
		return ErrInvalidTargetEvidence
	}
	if target.Confidence == TargetConfidenceCurrentMapping && target.Source != TargetSourceFakeIP && target.Source != TargetSourceHosts {
		return ErrInvalidTargetEvidence
	}
	if target.Identity.Kind != TargetDomain {
		if target.Source != TargetSourceIP || target.DNSValidUntilUnixMS != 0 {
			return ErrInvalidTargetEvidence
		}
		return nil
	}
	switch target.Source {
	case TargetSourceExplicit, TargetSourceSniffed:
		if target.DNSValidUntilUnixMS < 0 {
			return ErrInvalidTargetEvidence
		}
	case TargetSourceDNS:
		if target.DNSValidUntilUnixMS <= observedAt {
			return ErrTargetEvidenceFence
		}
	case TargetSourceFakeIP:
		if target.Confidence != TargetConfidenceCurrentMapping || target.DNSValidUntilUnixMS != 0 {
			return ErrInvalidTargetEvidence
		}
	case TargetSourceHosts:
		if target.DNSValidUntilUnixMS < 0 || target.DNSValidUntilUnixMS > 0 && target.Confidence != TargetConfidenceCorroborated {
			return ErrInvalidTargetEvidence
		}
		if target.DNSValidUntilUnixMS > 0 && target.DNSValidUntilUnixMS <= observedAt {
			return ErrTargetEvidenceFence
		}
	default:
		return ErrInvalidTargetEvidence
	}
	if target.DNSValidUntilUnixMS > 0 && validUntil > target.DNSValidUntilUnixMS {
		return ErrTargetEvidenceFence
	}
	return nil
}

func validTargetFailureCode(level TargetEvidenceLevel, code string) bool {
	switch level {
	case TargetEvidenceDNS:
		return code == "no_records" || code == "dns_timeout" || code == "dns_error" || code == "mapping_expired" || code == "mapping_conflict"
	case TargetEvidenceDial:
		return code == "dial_refused" || code == "dial_timeout" || code == "dial_error" || code == "proxy_connect_rejected"
	case TargetEvidenceBidirectional:
		return code == TargetFailureZeroDownloadStall || code == TargetFailureTCPResponseTimeout
	case TargetEvidenceTLS:
		return code == "tls_handshake" || code == "tls_identity" || code == "tls_timeout"
	case TargetEvidenceHTTP:
		return code == "http_contract" || code == "http_timeout" || code == "http_transport"
	case TargetEvidenceApplication:
		return code == "application_failure"
	default:
		return false
	}
}
