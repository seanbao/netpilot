package dnsevidence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const MaxRecords = 256
const MaxBatch = 128
const RetentionMS int64 = 300_000

var ErrInvalid = errors.New("invalid native DNS evidence")
var ErrClock = errors.New("native DNS evidence clock differs")
var opaque = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
var ownerPattern = regexp.MustCompile(`^rm1:([0-9a-f]{32}):([1-9][0-9]{0,18})$`)
var capturePattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var hashPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// ContextIDs derives a versioned DNS diagnostic context from actual underlay
// generations. This identity is independent of adaptive-routing target scopes.
func ContextIDs(androidGeneration, networkGeneration, dnsEpoch uint64) (string, string, error) {
	if androidGeneration == 0 || androidGeneration > math.MaxInt64 || networkGeneration == 0 || networkGeneration > math.MaxInt64 || dnsEpoch == 0 || dnsEpoch > math.MaxInt64 {
		return "", "", errors.New("invalid DNS context generations")
	}
	network := "dns-network-v1:" + strconv.FormatUint(androidGeneration, 10) + ":" + strconv.FormatUint(networkGeneration, 10)
	return network, network + ":dns:" + strconv.FormatUint(dnsEpoch, 10), nil
}

func ValidCapture(c Capture) bool {
	owner := ownerPattern.FindStringSubmatch(c.OwnerEpoch)
	if len(owner) != 3 || owner[1] == strings.Repeat("0", 32) {
		return false
	}
	if generation, err := strconv.ParseUint(owner[2], 10, 63); err != nil || generation == 0 {
		return false
	}
	network, dns, contextErr := ContextIDs(c.AndroidNetworkGeneration, c.NetworkGeneration, c.DNSEpoch)
	return capturePattern.MatchString(c.CaptureID) && c.CaptureID != strings.Repeat("0", 32) && hashPattern.MatchString(c.ArtifactSHA256) && c.AndroidNetworkGeneration > 0 && c.NetworkGeneration > 0 && c.DNSEpoch > 0 && contextErr == nil && c.NetworkContextID == network && c.DNSContextID == dns
}

// ValidateEvent validates shape only. An unbound source is a legal diagnostic
// event shape so an authenticated reporter can obtain a terminal rejection.
func ValidateEvent(e Event) error {
	if e.SchemaVersion != 1 || !opaque.MatchString(e.OperationID) || len(e.OperationID) > 64 || len(e.ParentOperationID) > 64 || len(e.Addresses) > 16 || e.StartedUnixNS <= 0 || e.ObservedUnixNS < e.StartedUnixNS || e.EndedUnixNS < 0 || e.ElapsedNS < 0 || e.DNSValidUntilUnixMS < 0 || e.CacheValidUntilUnixMS < 0 || e.ResponseCode < -1 || e.ResponseCode > 4095 || e.AnswerCount < 0 || e.AnswerCount > 65535 {
		return ErrInvalid
	}
	if e.ParentOperationID != "" && !opaque.MatchString(e.ParentOperationID) {
		return ErrInvalid
	}
	if e.Capture != (Capture{}) && !ValidCapture(e.Capture) {
		return ErrInvalid
	}
	if e.Stage != "started" && e.Stage != "completed" {
		return ErrInvalid
	}
	if e.Stage == "started" && (e.EndedUnixNS != 0 || e.ElapsedNS != 0 || e.Outcome != "pending") || e.Stage == "completed" && (e.EndedUnixNS < e.StartedUnixNS || e.EndedUnixNS > e.ObservedUnixNS) {
		return ErrInvalid
	}
	switch e.Phase {
	case "dns_exchange", "dns_upstream", "pre_match_mapping", "pre_match_resolve", "pre_match_sniff", "dns_recovery":
	default:
		return ErrInvalid
	}
	for _, value := range []string{e.Host, e.HostSource, e.HostConfidence, e.OriginalIP, e.DestinationIP, e.Transport, e.CorrelationKind, e.CorrelationKey, e.ResolverKind, e.CacheState, e.Outcome, e.FailureKind, e.ContextState, e.RecoveryID, e.RecoveryTriggerOperationID, e.RecoveryCandidateID} {
		if len(value) > 253 || strings.Contains(value, "://") || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return ErrInvalid
		}
	}
	if e.Host != "" && (e.Host != strings.ToLower(e.Host) || strings.HasSuffix(e.Host, ".") || strings.ContainsAny(e.Host, "/@?#\\ ")) {
		return ErrInvalid
	}
	for _, address := range append([]string{e.OriginalIP, e.DestinationIP}, e.Addresses...) {
		if address == "" {
			continue
		}
		ip, err := netip.ParseAddr(address)
		if err != nil || ip.Zone() != "" || ip.Unmap().String() != address {
			return ErrInvalid
		}
	}
	if e.RecoveryID != "" || e.RecoveryTriggerOperationID != "" || e.RecoveryCandidateID != "" {
		if !opaque.MatchString(e.RecoveryID) || !opaque.MatchString(e.RecoveryTriggerOperationID) || e.RecoveryCandidateID != "configured_default" {
			return ErrInvalid
		}
	}
	if e.ResponseTTLKnown && (len(e.Addresses) == 0 || e.AddressesOmitted) {
		return ErrInvalid
	}
	return nil
}

// Apply returns a detached prospective snapshot. The caller must commit it and
// the receipts atomically before acknowledging native delivery. It does not
// mutate routing health, choose an exit, schedule recovery or issue DNS queries.
func Apply(previous Snapshot, scope Scope, events []Event, now int64) (Result, error) {
	if now <= 0 || previous.ObservedAtUnixMS > now {
		return Result{}, ErrClock
	}
	if !opaque.MatchString(scope.ProfileID) || !hashPattern.MatchString(scope.ConfigurationRevision) || !ValidCapture(scope.Capture) || len(events) > MaxBatch {
		return Result{}, ErrInvalid
	}
	if err := ValidateSnapshot(previous); err != nil {
		return Result{}, err
	}
	for _, e := range events {
		if err := ValidateEvent(e); err != nil {
			return Result{}, err
		}
	}
	result := Result{Snapshot: cloneSnapshot(previous), Receipts: make([]Receipt, 0, len(events))}
	for _, event := range events {
		receipt := Receipt{OperationID: event.OperationID, Stage: event.Stage, Disposition: "rejected"}
		switch {
		case event.Capture.OwnerEpoch != scope.Capture.OwnerEpoch:
			receipt.Reason = "source_owner_mismatch"
		case event.Capture != scope.Capture:
			receipt.Reason = "source_capture_mismatch"
		case event.ObservedUnixNS/1_000_000 > now+1_000:
			receipt.Reason = "future_observation"
		case event.ObservedUnixNS/1_000_000 < now-RetentionMS:
			receipt.Reason = "expired_observation"
		case event.Stage != "completed":
			receipt.Disposition, receipt.Reason = "ignored", "intermediate_stage"
		default:
			encoded, _ := json.Marshal(event)
			sum := sha256.Sum256(encoded)
			digest := hex.EncodeToString(sum[:])
			found := -1
			for i, record := range result.Snapshot.Records {
				if record.Event.OperationID == event.OperationID && record.Event.Stage == event.Stage {
					found = i
					break
				}
			}
			if found >= 0 {
				if result.Snapshot.Records[found].ReportScope != scope {
					receipt.Reason = "event_scope_conflict"
				} else if result.Snapshot.Records[found].ContentSHA256 == digest {
					receipt.Disposition, receipt.Reason = "duplicate", "already_retained"
				} else {
					receipt.Reason = "event_content_conflict"
				}
			} else {
				retained := result.Snapshot.Records[:0]
				for _, record := range result.Snapshot.Records {
					if record.Event.ObservedUnixNS/1_000_000 >= now-RetentionMS {
						retained = append(retained, record)
					}
				}
				result.Snapshot.Records = retained
				if len(retained) >= MaxRecords {
					receipt.Reason = "evidence_capacity"
				} else {
					copyEvent := event
					copyEvent.Addresses = append([]string(nil), event.Addresses...)
					result.Snapshot.SchemaVersion = 1
					result.Snapshot.Records = append(retained, Record{ReportScope: scope, Event: copyEvent, ContentSHA256: digest, EvidenceClass: evidenceClass(event), RetainedAtUnixMS: now})
					result.Snapshot.ObservedAtUnixMS = now
					receipt.Disposition, receipt.Reason = "accepted", "native_dns_fact"
					result.Changed = true
				}
			}
		}
		switch receipt.Disposition {
		case "accepted":
			result.Accepted++
		case "duplicate":
			result.Duplicate++
		case "ignored":
			result.Ignored++
		default:
			result.Rejected++
		}
		result.Receipts = append(result.Receipts, receipt)
	}
	return result, nil
}

func ValidateSnapshot(snapshot Snapshot) error {
	if snapshot.SchemaVersion == 0 && snapshot.ObservedAtUnixMS == 0 && len(snapshot.Records) == 0 {
		return nil
	}
	if snapshot.SchemaVersion != 1 || snapshot.ObservedAtUnixMS <= 0 || len(snapshot.Records) > MaxRecords {
		return ErrInvalid
	}
	seen := make(map[string]bool, len(snapshot.Records))
	for _, record := range snapshot.Records {
		key := record.Event.OperationID + ":" + record.Event.Stage
		if !opaque.MatchString(record.ReportScope.ProfileID) || !hashPattern.MatchString(record.ReportScope.ConfigurationRevision) || !ValidCapture(record.ReportScope.Capture) || ValidateEvent(record.Event) != nil || record.Event.Stage != "completed" || record.Event.Capture != record.ReportScope.Capture || record.RetainedAtUnixMS <= 0 || record.RetainedAtUnixMS > snapshot.ObservedAtUnixMS || seen[key] || record.EvidenceClass != evidenceClass(record.Event) {
			return ErrInvalid
		}
		encoded, _ := json.Marshal(record.Event)
		sum := sha256.Sum256(encoded)
		if record.ContentSHA256 != hex.EncodeToString(sum[:]) {
			return ErrInvalid
		}
		seen[key] = true
	}
	return nil
}
func evidenceClass(event Event) string {
	switch event.Phase {
	case "dns_upstream":
		return "upstream_api_call"
	case "dns_exchange":
		return "configured_resolver_result"
	case "pre_match_mapping":
		return "mapping_check"
	case "pre_match_resolve":
		return "pre_match_resolution"
	case "pre_match_sniff":
		return "sniffed_hostname"
	default:
		return "recovery_action"
	}
}
func cloneSnapshot(snapshot Snapshot) Snapshot {
	snapshot.Records = append([]Record(nil), snapshot.Records...)
	for i := range snapshot.Records {
		snapshot.Records[i].Event.Addresses = append([]string(nil), snapshot.Records[i].Event.Addresses...)
	}
	return snapshot
}
