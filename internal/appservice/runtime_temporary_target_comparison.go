package appservice

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Join the retained business observation, independently issued snapshot and native
// completed comparison. Preview and commit both do this; a hash or old preview
// alone never authorizes a domain/address conjunction.
func joinRuntimeTargetComparisonLocked(ctx context.Context, store *stateStore, resolved *RuntimeTemporaryTargetRouteContextResult,
	identity string, selected routing.BoundPathRef, reader RuntimeTemporaryTargetRouteAuthorityReader, clock func() time.Time) error {
	port, ok := reader.(RuntimeTargetComparisonReader)
	if !ok || !validConfigurationRevision(identity) {
		return ErrRuntimeTemporaryTargetRouteObservation
	}
	proof, err := port.ReadRuntimeTargetComparison(ctx, resolved.NativeAuthority, identity)
	if err != nil {
		return err
	}
	if routing.ValidateFixedAddressComparison(proof) != nil || proof.IdentitySHA256 != identity ||
		proof.Source != resolved.Authority.Source || proof.CatalogIdentitySHA256 != resolved.Authority.CatalogIdentitySHA256 ||
		proof.DNSCapture != routing.TargetComparisonDNSCapture(resolved.NativeAuthority.DNSCapture) || proof.Rule != resolved.Rule || proof.SelectedPath != selected ||
		proof.Target != resolved.Observation.Target {
		return ErrRuntimeTemporaryTargetRouteObservation
	}
	now := clock().UnixMilli()
	event, _, err := runtimeTemporaryTargetObservedPair(runtimeTargetCommittedLearning(store), resolved.Observation, now)
	if err != nil || !runtimeTargetComparisonMatchesObservedStage(event, proof) || event.CandidateAdapter != event.OriginalAdapter ||
		event.DestinationIP != proof.DestinationIP || event.ObservedUnixNS/1_000_000 > proof.StartedAtUnixMS ||
		now < proof.VerifiedAtUnixMS || now >= proof.ValidUntilUnixMS {
		return ErrRuntimeTemporaryTargetRouteObservation
	}
	issued := false
	for _, ticket := range store.runtimeCatalogIssued {
		if ticket.Result.BaselineSnapshot.ContentSHA256 == proof.SnapshotIdentitySHA256 && ticket.Result.BaselineSnapshot.Generation == proof.SnapshotGeneration &&
			ticket.Result.CatalogIdentitySHA256 == proof.CatalogIdentitySHA256 && ticket.Context.Catalog.Source == proof.Source &&
			ticket.Context.Network == resolved.Context.Network && ticket.IssuedAtUnixMS <= proof.StartedAtUnixMS && ticket.ValidUntilUnixMS > proof.VerifiedAtUnixMS {
			issued = true
			break
		}
	}
	if !issued {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	if err := reader.ValidateRuntimeTemporaryTargetRouteDestination(ctx, resolved.NativeAuthority, proof.DestinationIP); err != nil {
		return err
	}
	if err := reader.ValidateRuntimeTemporaryTargetRouteAuthority(ctx, resolved.NativeAuthority); err != nil {
		return err
	}
	completed := clock().UnixMilli()
	if err := runtimeTargetClockLocked(store, completed); err != nil {
		return err
	}
	if completed >= proof.ValidUntilUnixMS || completed >= resolved.SourceValidUntilUnixMS {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	resolved.MatchScope = routing.TemporaryTargetMatchScope{DomainAndVerifiedAddresses: &routing.TemporaryTargetDomainAddresses{
		Target: proof.Target, Addresses: []routing.TemporaryTargetVerifiedAddress{{Address: proof.DestinationIP, VerificationIdentitySHA256: identity,
			VerifiedAtUnixMS: proof.VerifiedAtUnixMS, ValidUntilUnixMS: proof.ValidUntilUnixMS}}}}
	resolved.SourceValidUntilUnixMS = min(resolved.SourceValidUntilUnixMS, proof.ValidUntilUnixMS)
	return ctx.Err()
}

func runtimeTargetComparisonMatchesObservedStage(event RuntimeTargetEvent, proof routing.FixedAddressComparison) bool {
	if event.CancellationReason != "" || event.ContextState == "cancelled" {
		return false
	}
	if event.DialOutcome == "failed" {
		return true
	}
	// A returned business connection establishes only the adapter layer. The
	// separately authorized fixed-address check must itself reproduce a TLS or
	// HTTP failure. Neither idle traffic nor the business bytes prove that layer
	// failed; do not relabel the retained observation or feed manual checks into
	// learning. A new adapter failure is not a reproduction of this later stage.
	return event.DialOutcome == "returned_connection" && event.Disposition == "winner" && len(proof.Original.Layers) >= 2 &&
		proof.Original.Layers[0] == (routing.TargetVerificationLayer{Name: "adapter", Outcome: "returned_connection"})
}
