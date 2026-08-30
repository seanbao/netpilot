package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
)

// A completed, separately authorized native comparison. No legacy snapshot,
// graph, policy, candidate PathRef or old learning epoch is fabricated here.
type RuntimeTemporaryTargetScopedComparisonFacts struct {
	IdentitySHA256                                         string
	ComparisonReference, ManualAuthorizationReference      string
	ObservationReference, AttemptReference                 string
	GrantRecordID, GrantRecordSHA256, GrantSlotRevision    string
	Publication                                            RuntimeCatalogPublication
	Target                                                 routing.TargetIdentity
	Rule                                                   RuntimeCatalogNativeRule
	NetworkContextID, DNSContextID                         string
	OriginalCandidateReference, SelectedCandidateReference string
	DestinationIP                                          string
	Original, Selected                                     routing.TargetVerificationResult
	HTTP                                                   *routing.TargetVerificationHTTPContract
	StartedAtUnixMS, VerifiedAtUnixMS, ValidUntilUnixMS    int64
}

// Content identity only, not a grant or completed-job witness.
func RuntimeTemporaryTargetScopedComparisonIdentity(f RuntimeTemporaryTargetScopedComparisonFacts) (string, error) {
	f.IdentitySHA256 = ""
	encoded, err := json.Marshal(f)
	if err != nil || len(encoded) > routing.MaxComparisonBytes {
		return "", ErrRuntimeTemporaryTargetRouteObservation
	}
	return "sha256:" + sha256Hex(append([]byte("netpilot/scoped-fixed-address-comparison/v1\x00"), encoded...)), nil
}

type RuntimeTemporaryTargetScopedComparisonWitness interface {
	NativeCurrent() bool
	Facts() RuntimeTemporaryTargetScopedComparisonFacts
}

// Read is ledger-only. It must retain the actual consent/job/path custody and
// must never start, refresh, retry or replace a probe while resolving a preview.
type RuntimeTemporaryTargetScopedComparisonReader interface {
	ReadRuntimeTemporaryTargetScopedComparison(context.Context, string) (RuntimeTemporaryTargetScopedComparisonWitness, error)
}

func temporaryScopedComparisonCurrent(w RuntimeTemporaryTargetScopedComparisonWitness) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return w != nil && w.NativeCurrent()
}
func temporaryScopedComparisonValid(f RuntimeTemporaryTargetScopedComparisonFacts, source RuntimeTemporaryTargetScopedContext, reference, selected string, now int64) bool {
	b, actual := source.Grant, source.Source
	identity, err := RuntimeTemporaryTargetScopedComparisonIdentity(f)
	if err != nil || identity != f.IdentitySHA256 || f.ComparisonReference != reference || !runtimeCatalogBoundedText(reference, 256) || !runtimeCatalogBoundedText(f.ManualAuthorizationReference, 256) ||
		f.ObservationReference != actual.ObservationReference || f.AttemptReference != actual.Observation.AttemptReference ||
		f.GrantRecordID != b.RecordID || f.GrantRecordSHA256 != b.RecordSHA256 || f.GrantSlotRevision != b.SlotRevision ||
		f.Publication != actual.Publication || f.Target != actual.Target.Identity || f.Target.Kind != routing.TargetDomain || f.Target.Protocol != routing.TargetTCP ||
		!reflect.DeepEqual(f.Rule, actual.Rule) || f.NetworkContextID != actual.NetworkContextID || f.DNSContextID != actual.DNSContextID ||
		f.OriginalCandidateReference != actual.OriginalCandidateReference || f.SelectedCandidateReference != selected || selected == actual.OriginalCandidateReference ||
		f.DestinationIP != actual.Observation.DestinationIP || f.StartedAtUnixMS < actual.Observation.SettledAtUnixMS ||
		f.VerifiedAtUnixMS < f.StartedAtUnixMS || f.VerifiedAtUnixMS-f.StartedAtUnixMS > 15_000 ||
		f.ValidUntilUnixMS <= f.VerifiedAtUnixMS || f.ValidUntilUnixMS-f.VerifiedAtUnixMS > 120_000 || now < f.VerifiedAtUnixMS || now >= f.ValidUntilUnixMS {
		return false
	}
	if address, valid := routing.PublicTargetAddress(f.DestinationIP); !valid || f.Target.Family == routing.TargetFamilyIPv4 && !address.Is4() || f.Target.Family == routing.TargetFamilyIPv6 && !address.Is6() {
		return false
	}
	for _, row := range []routing.TargetVerificationResult{f.Original, f.Selected} {
		if !row.ContextValid || row.Target != f.Target || row.ElapsedMS < 0 || row.ElapsedMS > 15_000 || row.ReadBytes < 0 || row.ReadBytes > routing.TargetVerificationMaxReadBytes ||
			row.WrittenBytes < 0 || row.WrittenBytes > routing.TargetVerificationMaxWriteBytes || row.BodyBytes < 0 || row.BodyBytes > routing.TargetVerificationMaxBodyBytes+1 ||
			row.NegotiatedALPN != "" || row.QUICHandshakeMS != 0 {
			return false
		}
	}
	// These paths are the actual native branch references used by the job, not
	// YAML names manufactured to satisfy legacy BoundPathRef validation.
	if f.Original.Path != actual.OriginalCandidateReference || f.Selected.Path != selected {
		return false
	}
	failed := f.Original.Layers
	if len(failed) < 1 || len(failed) > 3 || failed[len(failed)-1].Outcome != "failed" || failed[len(failed)-1].Failure == "" {
		return false
	}
	for i, layer := range failed {
		if layer.Name != []string{"adapter", "tls", "http"}[i] || i < len(failed)-1 && layer != temporaryScopedComparisonSuccessfulLayer(i) || len(layer.Failure) > 64 {
			return false
		}
	}
	last := failed[len(failed)-1]
	if last.Failure != "transport_failed" && !(last.Name == "tls" && last.Failure == "certificate_invalid") && !(last.Name == "http" && last.Failure == "contract_mismatch") {
		return false
	}
	if actual.Observation.DialOutcome != "failed" {
		if actual.Observation.DialOutcome != "returned_connection" || len(failed) < 2 || failed[0] != temporaryScopedComparisonSuccessfulLayer(0) {
			return false
		}
	}
	count := 2
	if f.HTTP != nil {
		count = 3
		if routing.ValidateTargetVerificationContract(f.Target, *f.HTTP) != nil || f.Selected.HTTPContractID != f.HTTP.ID || !f.Selected.BodyComplete ||
			f.Selected.BodySHA256 != f.HTTP.BodySHA256 || f.Selected.HTTPStatus != f.HTTP.StatusCode || f.Selected.BodyBytes > f.HTTP.BodyLimit {
			return false
		}
	} else if len(failed) > 2 || f.Selected.BodyComplete || f.Selected.HTTPContractID != "" || f.Selected.HTTPStatus != 0 || f.Selected.BodyBytes != 0 || f.Selected.BodySHA256 != "" {
		return false
	}
	if !validSHA256(f.Selected.CertificateSHA256) || strings.HasPrefix(f.Selected.CertificateSHA256, "sha256:") || len(f.Selected.Layers) != count {
		return false
	}
	for i, layer := range f.Selected.Layers {
		if layer != temporaryScopedComparisonSuccessfulLayer(i) {
			return false
		}
	}
	return true
}
func temporaryScopedComparisonSuccessfulLayer(index int) routing.TargetVerificationLayer {
	if index == 0 {
		return routing.TargetVerificationLayer{Name: "adapter", Outcome: "returned_connection"}
	}
	return routing.TargetVerificationLayer{Name: []string{"adapter", "tls", "http"}[index], Outcome: "verified"}
}
